package api

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/chat/internal/files"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
)

// Limits of files. The core's ingress takes at most 10 MiB and 30 s per
// request (docs/ingress.md), so uploads come in pieces, after tus.
const (
	ChunkBytes            = 2 << 20   // what the client sends per piece
	MaxChunk              = 4 << 20   // what the server takes per piece
	MaxThumbnail          = 256 << 10 // preview image the browser makes
	MaxFileName           = 255       // bytes
	MaxUploadRequests     = 16        // upload requests at a time, whole module
	MaxUploadRequestsEach = 2         // upload requests at a time, per account
	DefaultMaxFileBytes   = 25 << 20
	DefaultQuotaBytes     = 5120 << 20
)

// uploadSlots bound the upload requests running at a time, overall and
// per account, and let only one request work on an upload.
type uploadSlots struct {
	mu    sync.Mutex
	total int
	per   map[string]int
	busy  map[int64]bool
}

func newUploadSlots() *uploadSlots {
	return &uploadSlots{per: map[string]int{}, busy: map[int64]bool{}}
}

func (s *uploadSlots) acquire(subject string, id int64) (release func(), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.total >= MaxUploadRequests || s.per[subject] >= MaxUploadRequestsEach || s.busy[id] {
		return nil, false
	}
	s.total++
	s.per[subject]++
	s.busy[id] = true
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.total--
		if s.per[subject]--; s.per[subject] == 0 {
			delete(s.per, subject)
		}
		delete(s.busy, id)
	}, true
}

// upload is write for the binary requests of an upload: Origin, session
// and rate limit as there, but application/octet-stream and no JSON size
// limit (each handler sets its own).
func (a *API) upload(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.opts.ModuleURL == "" || r.Header.Get("Origin") != a.opts.ModuleURL {
			writeError(w, http.StatusForbidden, "origin_not_allowed")
			return
		}
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/octet-stream" {
			writeError(w, http.StatusForbidden, "octet_stream_required")
			return
		}
		subject, ok := a.auth.Subject(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "not_signed_in")
			return
		}
		if !a.limit.allow(subject) {
			w.Header().Set("Retry-After", "1")
			writeError(w, http.StatusTooManyRequests, "rate_limited")
			return
		}
		id, ok := pathID(r)
		if !ok {
			writeError(w, http.StatusNotFound, "not_found")
			return
		}
		release, ok := a.slots.acquire(subject, id)
		if !ok {
			w.Header().Set("Retry-After", "1")
			writeError(w, http.StatusTooManyRequests, "too_many_requests")
			return
		}
		defer release()
		h(w, r, subject)
	})
}

// cleanName makes the file name to store: valid UTF-8 without control
// characters (else ok = false), / and \ replaced, bidirectional controls
// too (they make "gpj.exe" look like "exe.jpg"), at most MaxFileName
// bytes (cut in front of the extension), "datei" if nothing is left.
func cleanName(s string) (string, bool) {
	if !utf8.ValidString(s) {
		return "", false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || unicode.Is(unicode.Bidi_Control, r) {
			return '_'
		}
		return r
	}, s))
	if len(s) > MaxFileName {
		ext := ""
		if i := strings.LastIndexByte(s, '.'); i > 0 && len(s)-i <= 16 {
			ext = s[i:]
		}
		base := s[:MaxFileName-len(ext)]
		for !utf8.ValidString(base) {
			base = base[:len(base)-1]
		}
		s = base + ext
	}
	if s == "" {
		s = "datei"
	}
	return s, true
}

func (a *API) createUpload(w http.ResponseWriter, r *http.Request, subject string) {
	conv, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var in struct {
		Name string `json:"name"`
		Size *int64 `json:"size"`
	}
	if !decode(w, r, &in) {
		return
	}
	switch {
	case in.Size == nil || *in.Size < 0:
		writeError(w, http.StatusBadRequest, "invalid_size")
		return
	case *in.Size > a.opts.MaxFileBytes:
		writeError(w, http.StatusRequestEntityTooLarge, "file_too_large")
		return
	}
	name, ok := cleanName(in.Name)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_name")
		return
	}
	id, err := a.store.CreateUpload(r.Context(), subject, conv, name, *in.Size, a.opts.QuotaBytes, a.opts.Now())
	if err != nil {
		storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": id, "chunk_bytes": ChunkBytes})
}

// discard drops an upload that cannot go on, with its temporary file.
func (a *API) discard(r *http.Request, subject string, id int64) {
	if err := a.store.CancelUpload(r.Context(), subject, id); err != nil && !errors.Is(err, store.ErrNotFound) {
		slog.ErrorContext(r.Context(), "api: discard upload", "err", err)
	}
	if err := a.opts.Files.RemoveTemp(id); err != nil {
		slog.ErrorContext(r.Context(), "api: discard upload", "err", err)
	}
}

func (a *API) putChunk(w http.ResponseWriter, r *http.Request, subject string) {
	id, _ := pathID(r)
	offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil || offset < 0 {
		writeError(w, http.StatusBadRequest, "invalid_offset")
		return
	}
	u, err := a.store.Upload(r.Context(), subject, id)
	if err != nil {
		storeError(w, r, err)
		return
	}
	if u.Complete || offset != u.Received {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "offset_mismatch", "received": u.Received})
		return
	}
	limit := min(MaxChunk, u.Size-u.Received)
	if r.ContentLength > limit {
		a.discard(r, subject, id)
		writeError(w, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	n, err := a.opts.Files.WriteAt(id, offset, http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		var werr *files.WriteError
		switch {
		case errors.As(err, &tooLarge):
			a.discard(r, subject, id)
			writeError(w, http.StatusRequestEntityTooLarge, "too_large")
		case errors.Is(err, syscall.ENOSPC):
			a.discard(r, subject, id)
			writeError(w, http.StatusInsufficientStorage, "storage_full")
		case errors.As(err, &werr):
			slog.ErrorContext(r.Context(), "api: write upload", "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
		default:
			// The request broke off; the client goes on from received.
			writeError(w, http.StatusBadRequest, "upload_interrupted")
		}
		return
	}
	received := offset + n
	if received < u.Size {
		if err := a.store.SetReceived(r.Context(), subject, id, offset, received); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				// Cancelled meanwhile.
				_ = a.opts.Files.RemoveTemp(id)
			}
			storeError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int64{"received": received})
		return
	}
	a.complete(w, r, subject, u)
}

// complete hashes and sniffs the finished upload, puts its content in
// place and records it.
func (a *API) complete(w http.ResponseWriter, r *http.Request, subject string, u store.Upload) {
	tmp := a.opts.Files.TempPath(u.ID)
	c, err := files.Inspect(tmp)
	if err != nil {
		slog.ErrorContext(r.Context(), "api: inspect upload", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if c.Size != u.Size {
		a.discard(r, subject, u.ID)
		slog.ErrorContext(r.Context(), "api: upload has the wrong size")
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	var att store.Attachment
	err = a.opts.Files.Keep(r.Context(), a.store, tmp, c.SHA256, func() error {
		var err error
		att, err = a.store.CompleteUpload(r.Context(), subject, u.ID, store.Blob{SHA256: c.SHA256, Size: c.Size}, c.Type, c.Image, a.opts.Now())
		return err
	})
	if err != nil {
		if errors.Is(err, syscall.ENOSPC) {
			a.discard(r, subject, u.ID)
			writeError(w, http.StatusInsufficientStorage, "storage_full")
			return
		}
		storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"attachment": att})
}

func (a *API) putThumbnail(w http.ResponseWriter, r *http.Request, subject string) {
	id, _ := pathID(r)
	u, err := a.store.Upload(r.Context(), subject, id)
	switch {
	case err != nil:
		storeError(w, r, err)
		return
	case !u.Complete:
		writeError(w, http.StatusConflict, "upload_incomplete")
		return
	case !u.Image:
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_type")
		return
	case r.ContentLength > MaxThumbnail:
		writeError(w, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxThumbnail))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large")
			return
		}
		writeError(w, http.StatusBadRequest, "upload_interrupted")
		return
	}
	// Only a JPEG, PNG or WebP whose size the header tells; the size goes
	// out with the attachment, so the history keeps the place for it.
	width, height, ok := files.PreviewSize(raw)
	if !ok {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_type")
		return
	}
	tmp, err := a.opts.Files.WriteTemp(raw)
	if err != nil {
		if errors.Is(err, syscall.ENOSPC) {
			writeError(w, http.StatusInsufficientStorage, "storage_full")
			return
		}
		slog.ErrorContext(r.Context(), "api: write thumbnail", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	sum := sha256.Sum256(raw)
	p := store.Preview{Blob: store.Blob{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(raw))}, Width: width, Height: height}
	err = a.opts.Files.Keep(r.Context(), a.store, tmp, p.SHA256, func() error {
		return a.store.SetThumbnail(r.Context(), subject, id, p, a.opts.QuotaBytes, a.opts.Now())
	})
	if err != nil {
		if errors.Is(err, syscall.ENOSPC) {
			writeError(w, http.StatusInsufficientStorage, "storage_full")
			return
		}
		storeError(w, r, err)
		return
	}
	a.collect(r) // a replaced preview
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) deleteUpload(w http.ResponseWriter, r *http.Request, subject string) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err := a.store.CancelUpload(r.Context(), subject, id); err != nil {
		storeError(w, r, err)
		return
	}
	if err := a.opts.Files.RemoveTemp(id); err != nil {
		slog.ErrorContext(r.Context(), "api: cancel upload", "err", err)
	}
	a.collect(r)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// collect deletes contents no longer used; a failure only delays that to
// the next run of the retention.
func (a *API) collect(r *http.Request) {
	if _, err := a.opts.Files.Collect(r.Context(), a.store); err != nil {
		slog.ErrorContext(r.Context(), "api: collect files", "err", err)
	}
}

func (a *API) getFile(thumbnail bool) handler {
	return func(w http.ResponseWriter, r *http.Request, subject string) {
		id, ok := pathID(r)
		if !ok {
			writeError(w, http.StatusNotFound, "not_found")
			return
		}
		f, err := a.store.File(r.Context(), subject, id)
		if err != nil {
			storeError(w, r, err)
			return
		}
		sum := f.SHA256
		if thumbnail {
			sum = f.Thumb
		}
		if sum == "" {
			writeError(w, http.StatusNotFound, "not_found")
			return
		}
		err = a.opts.Files.Serve(w, r, files.Download{ID: f.ID, SHA256: sum, Name: f.Name, Thumbnail: thumbnail})
		if err != nil {
			slog.ErrorContext(r.Context(), "api: serve file", "err", err)
			writeError(w, http.StatusNotFound, "not_found")
		}
	}
}
