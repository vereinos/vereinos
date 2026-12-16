package api

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/files"
	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Limits of receipts (E8). The ingress of the core takes at most 10 MiB
// per request (docs/ingress.md); 10 MB of file and the multipart frame
// stay below.
const (
	DefaultMaxFileBytes = 10_000_000
	DefaultOwnerQuota   = 250_000_000
	DefaultModuleQuota  = 5_000_000_000
	DefaultMinFreeBytes = 512 << 20
	// MaxUploadsEach is how many uploads of one person run at a time.
	MaxUploadsEach = 2
	// MaxFileName is the longest name of a receipt, in characters.
	MaxFileName = 200
	// multipartFrame is what the request may hold beyond the file: the
	// boundaries and headers of the parts.
	multipartFrame = 64 << 10
	// uploadTime is how long the body of an upload may take on a slow
	// line; the server's ReadTimeout is for everything else.
	uploadTime = 5 * time.Minute
	// answerTime is how long the answer of an upload may take after it.
	answerTime = 30 * time.Second
)

// UploadLimits bound receipts; tests set them small.
type UploadLimits struct {
	MaxFileBytes int64
	OwnerQuota   int64
	ModuleQuota  int64
	MinFreeBytes uint64
	// FreeBytes tells the free space in the volume; nil asks the volume
	// of Files. ok false skips the check.
	FreeBytes func() (free uint64, ok bool, err error)
}

func (l UploadLimits) withDefaults(dir *files.Dir) UploadLimits {
	if l.MaxFileBytes == 0 {
		l.MaxFileBytes = DefaultMaxFileBytes
	}
	if l.OwnerQuota == 0 {
		l.OwnerQuota = DefaultOwnerQuota
	}
	if l.ModuleQuota == 0 {
		l.ModuleQuota = DefaultModuleQuota
	}
	if l.MinFreeBytes == 0 {
		l.MinFreeBytes = DefaultMinFreeBytes
	}
	if l.FreeBytes == nil && dir != nil {
		l.FreeBytes = dir.FreeBytes
	}
	return l
}

// attachmentTargets are the targets with receipt routes in 3d.
var attachmentTargets = []struct{ kind, path string }{
	{store.TargetMovement, "/api/inventory/movements/{id}/attachments"},
	{store.TargetLot, "/api/honey/lots/{id}/attachments"},
}

// uploadSlots bound the uploads of one person running at a time.
type uploadSlots struct {
	mu  sync.Mutex
	per map[string]int
}

func newUploadSlots() *uploadSlots { return &uploadSlots{per: map[string]int{}} }

func (s *uploadSlots) acquire(sub string) (release func(), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.per[sub] >= MaxUploadsEach {
		return nil, false
	}
	s.per[sub]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.per[sub]--; s.per[sub] == 0 {
			delete(s.per, sub)
		}
	}, true
}

// attachmentJSON is a receipt as the API shows it.
type attachmentJSON struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Size      int64  `json:"size"`
	Protected bool   `json:"protected"`
	CreatedAt string `json:"createdAt"`
}

func attachmentOut(a store.Attachment) attachmentJSON {
	return attachmentJSON{ID: a.ID, Name: a.Name, Type: a.Type, Size: a.Size, Protected: a.Protected, CreatedAt: store.FormatTime(a.CreatedAt)}
}

// Codes of the answers about receipts; the UI picks its text by them.
const (
	codeFilesNotConfigured = "files_not_configured"
	codeQuotaExceeded      = "quota_exceeded"
	codeTooLarge           = "file_too_large"
	codeUnsupportedType    = "unsupported_type"
	codeTooManyUploads     = "too_many_uploads"
	codeStorageFull        = "storage_full"
	codeInvalidName        = "invalid_name"
	codeAttachmentLimit    = "attachment_limit"
	codeProtected          = "attachment_protected"
)

// attachmentFail answers the errors of receipts and passes the rest to
// fail. Nothing of the file (name, hash, path) goes to the log.
func (s *server) attachmentFail(w http.ResponseWriter, r *http.Request, err error) {
	var tooLarge *http.MaxBytesError
	var write *files.WriteError
	switch {
	case errors.Is(err, store.ErrQuotaExceeded):
		writeError(w, http.StatusRequestEntityTooLarge, codeQuotaExceeded)
	case errors.Is(err, files.ErrTooLarge), errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, codeTooLarge)
	case errors.Is(err, files.ErrUnsupported):
		writeError(w, http.StatusUnsupportedMediaType, codeUnsupportedType)
	case errors.Is(err, store.ErrAttachmentLimit):
		writeError(w, http.StatusConflict, codeAttachmentLimit)
	case errors.Is(err, store.ErrAttachmentProtected):
		writeError(w, http.StatusConflict, codeProtected)
	case errors.Is(err, syscall.ENOSPC):
		writeError(w, http.StatusInsufficientStorage, codeStorageFull)
	case errors.As(err, &write):
		s.log.ErrorContext(r.Context(), "receipt: writing failed", "err", err)
		writeError(w, http.StatusInternalServerError, "Internal Server Error")
	default:
		s.fail(w, r, err)
	}
}

// validName checks the name of a receipt: 1 to MaxFileName characters of
// valid UTF-8 without control and bidirectional characters (they make
// "gpj.exe" look like "exe.jpg").
func validName(name string) bool {
	if !utf8.ValidString(name) || strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > MaxFileName {
		return false
	}
	for _, c := range name {
		if unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c) || c == '\u2028' || c == '\u2029' {
			return false
		}
	}
	return true
}

// isMultipart reports whether r has a multipart/form-data body.
func isMultipart(r *http.Request) bool {
	t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && t == "multipart/form-data"
}

// listAttachments is GET …/{id}/attachments: the metadata of the receipts
// of the movement or lot, oldest first.
func (s *server) listAttachments(kind string) func(http.ResponseWriter, *http.Request, *session.Session) {
	return func(w http.ResponseWriter, r *http.Request, sess *session.Session) {
		list, err := s.Store.Attachments(r.Context(), store.Owner(sess.Sub), kind, r.PathValue("id"))
		if err != nil {
			s.attachmentFail(w, r, err)
			return
		}
		out := make([]attachmentJSON, 0, len(list))
		for _, a := range list {
			out = append(out, attachmentOut(a))
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// getAttachment is GET …/{id}/attachments/{attId}: the file itself.
func (s *server) getAttachment(kind string) func(http.ResponseWriter, *http.Request, *session.Session) {
	return func(w http.ResponseWriter, r *http.Request, sess *session.Session) {
		if s.Files == nil {
			writeError(w, http.StatusServiceUnavailable, codeFilesNotConfigured)
			return
		}
		a, err := s.Store.Attachment(r.Context(), store.Owner(sess.Sub), kind, r.PathValue("id"), r.PathValue("attId"))
		if err == nil {
			err = s.Files.Serve(w, r, files.Download{ID: a.ID, SHA256: a.SHA256, Name: a.Name})
		}
		if errors.Is(err, files.ErrMissing) {
			s.log.ErrorContext(r.Context(), "receipt: content missing")
			err = store.ErrNotFound
		}
		if err != nil {
			s.attachmentFail(w, r, err)
		}
	}
}

// deleteAttachment is DELETE …/{id}/attachments/{attId}; a protected
// receipt is 409 attachment_protected. The file goes after the commit
// (apiWith collects).
func (s *server) deleteAttachment(kind string) func(http.ResponseWriter, *http.Request, *session.Session) {
	return func(w http.ResponseWriter, r *http.Request, sess *session.Session) {
		if err := s.Store.DeleteAttachment(r.Context(), store.Owner(sess.Sub), kind, r.PathValue("id"), r.PathValue("attId")); err != nil {
			s.attachmentFail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// uploadAttachment is POST …/{id}/attachments with multipart/form-data
// and one part "file": the receipt, its name from the part. Checked in
// this order: at most MaxUploadsEach at a time (429), the target (404),
// the free space (507), the name (400), size (413) and type sniffed from
// the content (415) while it streams to a temporary file, then target,
// number of receipts and quotas in the commit (404, 409, 413).
func (s *server) uploadAttachment(kind string) func(http.ResponseWriter, *http.Request, *session.Session) {
	return func(w http.ResponseWriter, r *http.Request, sess *session.Session) {
		if s.Files == nil {
			writeError(w, http.StatusServiceUnavailable, codeFilesNotConfigured)
			return
		}
		release, ok := s.slots.acquire(sess.Sub)
		if !ok {
			w.Header().Set("Retry-After", "1")
			writeError(w, http.StatusTooManyRequests, codeTooManyUploads)
			return
		}
		defer release()
		actor, target := store.Owner(sess.Sub), r.PathValue("id")
		if err := s.Store.AttachmentTarget(r.Context(), actor, kind, target); err != nil {
			s.attachmentFail(w, r, err)
			return
		}
		if s.Uploads.FreeBytes != nil {
			free, ok, err := s.Uploads.FreeBytes()
			if err != nil {
				s.log.ErrorContext(r.Context(), "receipt: free space unknown", "err", err)
			}
			if err == nil && ok && free < s.Uploads.MinFreeBytes {
				writeError(w, http.StatusInsufficientStorage, codeStorageFull)
				return
			}
		}
		// A slow line may take longer than the ReadTimeout of the server;
		// the WriteTimeout runs from the end of the headers, so without
		// the second deadline the answer of a long upload would be lost.
		rc := http.NewResponseController(w)
		_ = rc.SetReadDeadline(time.Now().Add(uploadTime))
		_ = rc.SetWriteDeadline(time.Now().Add(uploadTime + answerTime))
		r.Body = http.MaxBytesReader(w, r.Body, s.Uploads.MaxFileBytes+multipartFrame)
		tmp, name, err := s.receive(r)
		if err != nil {
			s.attachmentFail(w, r, err)
			return
		}
		var a store.Attachment
		err = s.Files.Keep(r.Context(), s.Store, tmp.Path, tmp.SHA256, func() error {
			var err error
			a, err = s.Store.CreateAttachment(r.Context(), actor, kind, target,
				store.Attachment{SHA256: tmp.SHA256, Name: name, Type: tmp.Type, Size: tmp.Size},
				store.AttachmentQuota{Owner: s.Uploads.OwnerQuota, Module: s.Uploads.ModuleQuota})
			return err
		})
		if err != nil {
			s.attachmentFail(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, attachmentOut(a))
	}
}

// receive reads the part "file" of the upload into a temporary file and
// returns it with its checked name; any other part before it is a 400.
func (s *server) receive(r *http.Request) (files.Temp, string, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return files.Temp{}, "", badRequest("body must be multipart/form-data")
	}
	part, err := mr.NextPart()
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return files.Temp{}, "", err
		}
		return files.Temp{}, "", badRequest("the part file is missing")
	}
	defer part.Close()
	if part.FormName() != "file" {
		return files.Temp{}, "", badRequest("the part file is missing")
	}
	name := part.FileName()
	if !validName(name) {
		return files.Temp{}, "", badRequest(codeInvalidName)
	}
	tmp, err := s.Files.Receive(part, s.Uploads.MaxFileBytes)
	if err != nil {
		var tooLarge *http.MaxBytesError
		var write *files.WriteError
		if !errors.As(err, &tooLarge) && !errors.As(err, &write) && !errors.Is(err, files.ErrTooLarge) &&
			!errors.Is(err, files.ErrUnsupported) {
			// The request ended early or was no valid multipart.
			return files.Temp{}, "", badRequest("the upload was cut short")
		}
		return files.Temp{}, "", err
	}
	return tmp, name, nil
}

// collectFiles deletes the files of receipts that went with a write
// request: a movement, lot, filling, apiary or hive can take receipts
// along through the triggers, so every successful write ends with it (a
// failed one removed nothing; the hourly run catches any rest). It costs
// one read while nothing went.
func (s *server) collectFiles(ctx context.Context) {
	if s.Files == nil {
		return
	}
	if _, err := s.Files.Collect(context.WithoutCancel(ctx), s.Store); err != nil {
		s.log.ErrorContext(ctx, "receipts: deleting unused files failed", "err", err)
	}
}

// exportFile is GET /vos/export/files/{id}?subject=: the content of a
// receipt of the subject, held ones included; any other is 404.
func (s *server) exportFile(w http.ResponseWriter, r *http.Request) {
	sub, ok := subject(w, r)
	if !ok {
		return
	}
	if s.Files == nil {
		vosError(w, http.StatusNotFound, "not_found")
		return
	}
	a, err := s.Store.ExportAttachment(r.Context(), sub, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		vosError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		s.vosFail(w, r, err)
		return
	}
	if err := s.Files.Serve(w, r, files.Download{ID: a.ID, SHA256: a.SHA256, Name: a.Name}); err != nil {
		s.log.ErrorContext(r.Context(), "export file failed", "err", err)
		vosError(w, http.StatusNotFound, "not_found")
	}
}
