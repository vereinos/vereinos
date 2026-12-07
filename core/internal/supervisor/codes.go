package supervisor

import (
	"context"
	"errors"
	"strings"
)

// Codes of a failed job (GET /v1/jobs). They are the only thing serve
// tells about an error: the message, with its paths, goes to the log.
const (
	CodeLocked             = "locked"
	CodeDockerUnavailable  = "docker_unavailable"
	CodeRootful            = "rootful"
	CodePullFailed         = "pull_failed"
	CodeImageNotFound      = "image_not_found"
	CodeNotPinned          = "not_pinned"
	CodeDigestMismatch     = "digest_mismatch"
	CodeUpdateNotSupported = "update_not_supported"
	CodeForeignObject      = "foreign_object"
	CodeStartTimeout       = "start_timeout"
	CodeNotInstalled       = "not_installed"
	// CodeUpdating: an update of the module is unfinished or waits for
	// its backup to be restored.
	CodeUpdating = "updating"
	// CodeNoRecipients: a backup needs the recipients file, which is
	// missing or holds no key (vos-core backup keygen).
	CodeNoRecipients = "no_recipients"
	// CodeRecipientsUnreadable: the supervisor may not read the
	// recipients file (sudo chmod 644 /etc/vereinos/backup-recipients.txt).
	CodeRecipientsUnreadable = "recipients_unreadable"
	CodeInterrupted          = "interrupted"
	CodeFailed               = "failed"
	// Codes of the check before a transport: the catalog does not offer
	// the version asked for, the version is not newer than the installed
	// one, or the update changes what needs the consent of the
	// administration.
	CodeCatalogDiffers  = "catalog_differs"
	CodeNotNewer        = "not_newer"
	CodeConsentRequired = "consent_required"
	// CodeUpdateUnsupported: the update changes what no update can,
	// consent or not: the database, or a surface (ingress) that comes or
	// goes.
	CodeUpdateUnsupported = "update_unsupported"
	// CodePublisherDiffers: the catalog offers a module from another
	// publisher than the one in its state.json, or than the one its kept
	// data belongs to (secrets/<id>/publisher).
	CodePublisherDiffers = "publisher_differs"
	// CodeDataKeyChanged: secrets/<id>/data_key holds another key than
	// the one the core sent; it is never overwritten.
	CodeDataKeyChanged = "data_key_changed"
	// CodeNoRollback: a rollback finds no update to take back: none
	// interrupted, none succeeded within the last 7 days, or the old
	// version waits for its backup (restore_pending).
	CodeNoRollback = "no_rollback"
	// CodeRollbackDiffers: the rollback would go back to another version
	// than the request names.
	CodeRollbackDiffers = "rollback_differs"
)

// JobCodes lists every code a failed job can have.
var JobCodes = []string{
	CodeLocked, CodeDockerUnavailable, CodeRootful, CodePullFailed, CodeImageNotFound, CodeNotPinned,
	CodeDigestMismatch, CodeUpdateNotSupported, CodeForeignObject, CodeStartTimeout, CodeNotInstalled, CodeUpdating, CodeNoRecipients, CodeRecipientsUnreadable, CodeInterrupted, CodeFailed,
	CodeCatalogDiffers, CodeNotNewer, CodeConsentRequired, CodeUpdateUnsupported, CodePublisherDiffers, CodeDataKeyChanged,
	CodeNoRollback, CodeRollbackDiffers,
}

// imageMissing are parts of the messages a registry answers with when the
// image or its tag does not exist (OCI distribution MANIFEST_UNKNOWN,
// NAME_UNKNOWN, DENIED); Docker passes them on only as text. A bare
// "not found" would also match network and file errors.
var imageMissing = []string{
	"manifest unknown", "name unknown", "not found: manifest", "pull access denied", "repository does not exist",
}

// pullCode returns the code of a failed pull of a module's image: a
// missing version is not a problem of the server's connection.
func pullCode(err error) string {
	if err == nil {
		return CodePullFailed
	}
	msg := strings.ToLower(err.Error())
	for _, s := range imageMissing {
		if strings.Contains(msg, s) {
			return CodeImageNotFound
		}
	}
	return CodePullFailed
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
