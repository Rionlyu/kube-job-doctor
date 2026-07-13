package cli

import (
	"errors"
	"fmt"
)

const (
	exitSuccess     = 0
	exitOperational = 1
	exitUsage       = 2
)

type commandError struct {
	code int
	err  error
}

func (e *commandError) Error() string {
	return e.err.Error()
}

func (e *commandError) Unwrap() error {
	return e.err
}

func usageErrorf(format string, values ...any) error {
	return &commandError{code: exitUsage, err: fmt.Errorf(format, values...)}
}

func usageError(err error) error {
	if err == nil {
		return nil
	}
	return &commandError{code: exitUsage, err: err}
}

func operationalError(operation string, err error) error {
	if err == nil {
		return nil
	}
	return &commandError{
		code: exitOperational,
		err:  fmt.Errorf("%s: %w", operation, err),
	}
}

func errorExitCode(err error) int {
	var typed *commandError
	if errors.As(err, &typed) {
		return typed.code
	}
	return exitUsage
}
