package collect

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/Rionlyu/kube-job-doctor/internal/safecommand"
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
	Kind             ErrorKind
	Operation        string
	Resource         string
	SuggestedCommand string
	Err              error
}

func (e *Error) Error() string {
	var message string
	if e.Resource == "" {
		message = fmt.Sprintf("%s: %v", e.Operation, e.Err)
	} else {
		message = fmt.Sprintf("%s %s: %v", e.Operation, e.Resource, e.Err)
	}
	if e.SuggestedCommand != "" {
		message += "; check access with: " + e.SuggestedCommand
	}
	return message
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

func classifyRead(operation, displayResource, accessResource, namespace string, err error) error {
	classified := classify(operation, displayResource, err)
	var collectionError *Error
	if errors.As(classified, &collectionError) && collectionError.Kind == ErrorForbidden {
		collectionError.SuggestedCommand = authCanIRead(operation, accessResource, namespace)
	}
	return classified
}

func authCanIRead(operation, resource, namespace string) string {
	verb := "get"
	if operation == "list" {
		verb = "list"
	}
	arguments := []string{"kubectl", "auth", "can-i"}
	if namespace != "" {
		arguments = append(arguments, "-n", namespace)
	}
	arguments = append(arguments, "--", verb, resource)
	return safecommand.Join(arguments...)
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
