package collect

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/rest"
)

func TestCheckKueueAPI(t *testing.T) {
	required := []metav1.APIResource{
		{Name: "workloads"},
		{Name: "localqueues"},
		{Name: "clusterqueues"},
		{Name: "resourceflavors"},
		{Name: "admissionchecks"},
	}
	tests := []struct {
		name      string
		resources []metav1.APIResource
		wantErr   bool
	}{
		{"complete", required, false},
		{"missing resource", required[:4], true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			metadata := &fakeServerMetadataReader{resources: &metav1.APIResourceList{
				GroupVersion: kueueGroupVersion,
				APIResources: test.resources,
			}}
			reader := &clientReader{metadata: metadata}
			err := reader.CheckKueueAPI(context.Background())
			if test.wantErr {
				if err == nil || !isKind(err, ErrorAPIUnavailable) {
					t.Fatalf("CheckKueueAPI() error = %v", err)
				}
			} else if err != nil {
				t.Fatalf("CheckKueueAPI() error = %v", err)
			}
		})
	}
}

func TestCheckKueueAPIHonorsCanceledContext(t *testing.T) {
	reader := &clientReader{metadata: &fakeServerMetadataReader{}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := reader.CheckKueueAPI(ctx); err != context.Canceled {
		t.Fatalf("CheckKueueAPI() error = %v", err)
	}
}

func TestCheckKueueAPIClassifiesForbiddenWithSuggestion(t *testing.T) {
	metadata := &fakeServerMetadataReader{resourcesErr: apierrors.NewForbidden(
		schema.GroupResource{Group: "kueue.x-k8s.io", Resource: "workloads"},
		"", errors.New("denied"),
	)}
	reader := &clientReader{metadata: metadata}
	err := reader.CheckKueueAPI(context.Background())
	if !isKind(err, ErrorForbidden) {
		t.Fatalf("CheckKueueAPI() error = %v, want forbidden", err)
	}
	var collectionError *Error
	if !errors.As(err, &collectionError) || collectionError.SuggestedCommand == "" {
		t.Fatalf("CheckKueueAPI() did not include an RBAC check: %v", err)
	}
}

func TestRESTMetadataReadsFixedEndpoints(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/apis/kueue.x-k8s.io/v1beta2":
			_, _ = fmt.Fprint(writer, `{"apiVersion":"v1","groupVersion":"kueue.x-k8s.io/v1beta2","kind":"APIResourceList","resources":[{"name":"workloads"},{"name":"localqueues"},{"name":"clusterqueues"},{"name":"resourceflavors"},{"name":"admissionchecks"}]}`)
		case "/version":
			_, _ = fmt.Fprint(writer, `{"gitVersion":"v1.36.1"}`)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	reader, err := NewReader(&rest.Config{Host: server.URL}, "v0.1.0")
	if err != nil {
		t.Fatalf("NewReader() error = %v", err)
	}
	if err := reader.CheckKueueAPI(context.Background()); err != nil {
		t.Fatalf("CheckKueueAPI() error = %v", err)
	}
	version, err := reader.ServerVersion(context.Background())
	if err != nil || version != "v1.36.1" {
		t.Fatalf("ServerVersion() = %q, %v", version, err)
	}
}

func TestRESTMetadataRequestIsCanceledInFlight(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		close(started)
		<-request.Context().Done()
	}))
	defer server.Close()

	reader, err := NewReader(&rest.Config{Host: server.URL}, "v0.1.0")
	if err != nil {
		t.Fatalf("NewReader() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- reader.CheckKueueAPI(ctx)
	}()
	select {
	case <-started:
		cancel()
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("metadata request did not start")
	}
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) || !isKind(err, ErrorCanceled) {
			t.Fatalf("CheckKueueAPI() error = %v, want canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("metadata request did not observe cancellation")
	}
}

func TestRESTServerVersionRequestIsCanceledInFlight(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		close(started)
		<-request.Context().Done()
	}))
	defer server.Close()

	reader, err := NewReader(&rest.Config{Host: server.URL}, "v0.1.0")
	if err != nil {
		t.Fatalf("NewReader() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := reader.ServerVersion(ctx)
		result <- err
	}()
	select {
	case <-started:
		cancel()
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("version request did not start")
	}
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("ServerVersion() error = %v, want canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("version request did not observe cancellation")
	}
}

func TestNewReaderRejectsNilConfig(t *testing.T) {
	if _, err := NewReader(nil, "v0.1.0"); err == nil {
		t.Fatal("NewReader() unexpectedly succeeded")
	}
}

type fakeServerMetadataReader struct {
	resources    *metav1.APIResourceList
	resourcesErr error
	version      string
	versionErr   error
}

func (reader *fakeServerMetadataReader) ServerResourcesForGroupVersion(
	context.Context,
	string,
) (*metav1.APIResourceList, error) {
	return reader.resources, reader.resourcesErr
}

func (reader *fakeServerMetadataReader) ServerVersion(context.Context) (string, error) {
	return reader.version, reader.versionErr
}
