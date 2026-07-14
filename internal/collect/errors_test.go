package collect

import (
	"context"
	"errors"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestClassify(t *testing.T) {
	resource := schema.GroupResource{Group: "batch", Resource: "jobs"}
	tests := []struct {
		name string
		err  error
		kind ErrorKind
	}{
		{"not found", apierrors.NewNotFound(resource, "job"), ErrorNotFound},
		{"forbidden", apierrors.NewForbidden(resource, "job", errors.New("denied")), ErrorForbidden},
		{"timeout", apierrors.NewTimeoutError("slow", 1), ErrorTimeout},
		{"canceled", context.Canceled, ErrorCanceled},
		{"deadline", context.DeadlineExceeded, ErrorTimeout},
		{"other", errors.New("broken"), ErrorOther},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := classify("get", "Job", test.err)
			if !isKind(got, test.kind) {
				t.Fatalf("classify() = %v, want %q", got, test.kind)
			}
			if !errors.Is(got, test.err) {
				t.Fatalf("classification did not preserve cause: %v", got)
			}
		})
	}
}

func TestClassifyReadAddsSafeRBACSuggestionOnlyForForbidden(t *testing.T) {
	resource := schema.GroupResource{Group: "batch", Resource: "jobs"}
	forbidden := apierrors.NewForbidden(resource, "train-42", errors.New("denied"))
	err := classifyRead("get", "Job research/train-42", "jobs.batch", "research", forbidden)
	var collectionError *Error
	if !errors.As(err, &collectionError) {
		t.Fatalf("classifyRead() error = %T, want *Error", err)
	}
	want := "kubectl auth can-i -n research -- get jobs.batch"
	if collectionError.SuggestedCommand != want {
		t.Fatalf("suggested command = %q, want %q", collectionError.SuggestedCommand, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error does not include safe suggestion: %v", err)
	}

	listErr := classifyRead("list", "Pods in research", "pods", "research", forbidden)
	if !errors.As(listErr, &collectionError) {
		t.Fatalf("classifyRead(list) error = %T, want *Error", listErr)
	}
	wantList := "kubectl auth can-i -n research -- list pods"
	if collectionError.SuggestedCommand != wantList {
		t.Fatalf("list suggested command = %q, want %q", collectionError.SuggestedCommand, wantList)
	}

	other := classifyRead("get", "Job research/train-42", "jobs.batch", "research", errors.New("broken"))
	if errors.As(other, &collectionError) && collectionError.SuggestedCommand != "" {
		t.Fatalf("non-forbidden error has suggestion %q", collectionError.SuggestedCommand)
	}
}
