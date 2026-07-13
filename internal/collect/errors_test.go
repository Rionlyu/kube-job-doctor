package collect

import (
	"context"
	"errors"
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
