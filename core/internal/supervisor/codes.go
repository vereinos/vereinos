package supervisor

import (
	"context"
	"errors"
)

// Codes of a failed job (GET /v1/jobs). They are the only thing serve
// tells about an error: the message, with its paths, goes to the log.
const (
	CodeLocked             = "locked"
	CodeDockerUnavailable  = "docker_unavailable"
	CodeRootful            = "rootful"
	CodePullFailed         = "pull_failed"
	CodeUpdateNotSupported = "update_not_supported"
	CodeForeignObject      = "foreign_object"
	CodeStartTimeout       = "start_timeout"
	CodeNotInstalled       = "not_installed"
	CodeInterrupted        = "interrupted"
	CodeFailed             = "failed"
)

// JobCodes lists every code a failed job can have.
var JobCodes = []string{
	CodeLocked, CodeDockerUnavailable, CodeRootful, CodePullFailed, CodeUpdateNotSupported,
	CodeForeignObject, CodeStartTimeout, CodeNotInstalled, CodeInterrupted, CodeFailed,
}

// codeError gives an error the code a job reports for it. Message and
// exit code of the CLI stay those of the wrapped error.
type codeError struct {
	code string
	err  error
}

func (e *codeError) Error() string { return e.err.Error() }
func (e *codeError) Unwrap() error { return e.err }

func withCode(code string, err error) error { return &codeError{code: code, err: err} }

// jobCode returns the code of err, the error of a job run under ctx.
func jobCode(ctx context.Context, err error) string {
	var ce *codeError
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return CodeInterrupted
	case errors.Is(err, errLocked):
		return CodeLocked
	case errors.As(err, &ce):
		return ce.code
	}
	return CodeFailed
}
