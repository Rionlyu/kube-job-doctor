package collect

import (
	"context"
	"errors"
	"fmt"
	"net"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

// ErrorKind is a stable operational collection error category.
type ErrorKind string

const (
	ErrorNotFound       ErrorKind = "not-found"
	ErrorForbidden      ErrorKind = "forbidden"
	ErrorAPIUnavailable ErrorKind = "api-unavailable"
	ErrorTimeout        ErrorKind = "timeout"
	ErrorCanceled       ErrorKind = "canceled"
	ErrorOther          ErrorKind = "other"
)

// Error describes a failed live read. It is not a workload diagnosis.
type Error struct {
	Kind      ErrorKind
	Operation string
	Resource  string
	Err       error
}

func (e *Error) Error() string {
	if e.Resource == "" {
		return fmt.Sprintf("%s: %v", e.Operation, e.Err)
	}
	return fmt.Sprintf("%s %s: %v", e.Operation, e.Resource, e.Err)
}

// Unwrap preserves the Kubernetes or context error.
func (e *Error) Unwrap() error {
	return e.Err
}

func classify(operation, resource string, err error) error {
	if err == nil {
		return nil
	}
	kind := ErrorOther
	var netErr net.Error
	switch {
	case errors.Is(err, context.Canceled):
		kind = ErrorCanceled
	case errors.Is(err, context.DeadlineExceeded), apierrors.IsTimeout(err), apierrors.IsServerTimeout(err):
		kind = ErrorTimeout
	case apierrors.IsForbidden(err), apierrors.IsUnauthorized(err):
		kind = ErrorForbidden
	case apierrors.IsNotFound(err):
		kind = ErrorNotFound
	case errors.As(err, &netErr) && netErr.Timeout():
		kind = ErrorTimeout
	}
	return &Error{Kind: kind, Operation: operation, Resource: resource, Err: err}
}

func apiUnavailable(err error) error {
	return &Error{
		Kind:      ErrorAPIUnavailable,
		Operation: "discover",
		Resource:  "kueue.x-k8s.io/v1beta2",
		Err:       err,
	}
}

func isKind(err error, kind ErrorKind) bool {
	var collectionError *Error
	return errors.As(err, &collectionError) && collectionError.Kind == kind
}
