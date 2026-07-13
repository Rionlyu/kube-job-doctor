package collect

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	fakediscovery "k8s.io/client-go/discovery/fake"
	kubetesting "k8s.io/client-go/testing"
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
			fake := &fakediscovery.FakeDiscovery{Fake: &kubetesting.Fake{}}
			fake.Resources = []*metav1.APIResourceList{{
				GroupVersion: kueueGroupVersion,
				APIResources: test.resources,
			}}
			reader := &clientReader{discovery: fake}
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
	fake := &fakediscovery.FakeDiscovery{Fake: &kubetesting.Fake{}}
	fake.Resources = []*metav1.APIResourceList{}
	reader := &clientReader{discovery: fake}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := reader.CheckKueueAPI(ctx); err != context.Canceled {
		t.Fatalf("CheckKueueAPI() error = %v", err)
	}
}

func TestNewReaderRejectsNilConfig(t *testing.T) {
	if _, err := NewReader(nil, "v0.1.0"); err == nil {
		t.Fatal("NewReader() unexpectedly succeeded")
	}
}
