package supervisor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"vereinos.org/vereinos/core/internal/sshsig"
)

// Endpoints of the publishers the administration enters in the browser
// (docs/supervisor-schnittstelle.md, "Kataloge Dritter").
const (
	PublishersPath = "/v1/publishers"
	CatalogsPath   = "/v1/catalogs"
)

// Sources of a publisher in GET /v1/publishers.
const (
	// SourceBrowser: entered through the core, kept in <dir>/publishers.
	SourceBrowser = "browser"
	// SourceServer: a line of /etc/vereinos/allowed_signers.
	SourceServer = "server"
)

const (
	// maxPublisherBody bounds POST /v1/publishers and a stored key file.
	maxPublisherBody = 2 << 10
	// maxStoredPublishers is how many publishers the browser may enter.
	maxStoredPublishers = 20
	// maxCatalogUpload bounds POST /v1/catalogs/{p}: a catalog, its
	// signature and the multipart framing.
	maxCatalogUpload = maxSignedCatalog + 8<<10
	// keyAlgo is the only key type a publisher may have.
	keyAlgo = "ssh-ed25519"
)

// publishersDir holds <publisher>.json per publisher entered in the browser.
func publishersDir(dir string) string { return filepath.Join(dir, "publishers") }

// storedPublisherPath is the key file of publisher p in the publishers
// directory stored.
func storedPublisherPath(stored, p string) string { return filepath.Join(stored, p+".json") }

// storedPublisher is <dir>/publishers/<p>.json and the body of POST
// /v1/publishers.
type storedPublisher struct {
	Publisher string `json:"publisher"`
	Key       string `json:"key"`
}

// publisherKeySigner checks key, exactly one line "ssh-ed25519 <base64>"
// without comment, and returns it as a signer for publisher p only: its
// principal is p, its namespace vereinos-catalog-<p>. So it never signs
// for vereinos or another publisher.
func publisherKeySigner(p, key string) (sshsig.Signer, bool) {
	f := strings.Fields(key)
	if !validPublisher(p) || len(f) != 2 || f[0] != keyAlgo || key != f[0]+" "+f[1] {
		return sshsig.Signer{}, false
	}
	signers, problems := parsePublisherSigners([]byte(p + ` namespaces="` + publisherNamespace(p) + `" ` + key))
	if len(signers) != 1 || len(problems) != 0 {
		return sshsig.Signer{}, false
	}
	return signers[0], true
}

// readStoredPublisher reads the key of publisher p in the publishers
// directory stored like a file of the catalog (no symlink, owner, mode);
// ok is false without one.
func readStoredPublisher(stored, p string) (s sshsig.Signer, ok bool, err error) {
	path := storedPublisherPath(stored, p)
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return sshsig.Signer{}, false, nil
	}
	fi, err := os.Lstat(stored)
	if err != nil {
		return sshsig.Signer{}, false, fmt.Errorf("%w: publishers: directory unreadable", sshsig.ErrSignature)
	}
	if problem := catalogProblem(fi, true); problem != "" {
		return sshsig.Signer{}, false, fmt.Errorf("%w: publishers: %s", sshsig.ErrSignature, problem)
	}
	raw, problem := readCatalogFile(path, maxPublisherBody)
	if problem != "" {
		return sshsig.Signer{}, false, fmt.Errorf("%w: publishers: %s", sshsig.ErrSignature, problem)
	}
	var sp storedPublisher
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&sp); err != nil || sp.Publisher != p {
		return sshsig.Signer{}, false, fmt.Errorf("%w: publishers: %s.json is not of the expected form", sshsig.ErrSignature, p)
	}
	s, ok = publisherKeySigner(p, sp.Key)
	if !ok {
		return sshsig.Signer{}, false, fmt.Errorf("%w: publishers: %s.json has no usable key", sshsig.ErrSignature, p)
	}
	return s, true, nil
}

// publisherSignersOf are the keys that may sign the catalog of publisher
// p: the lines of the administration and the key entered in the browser.
// Without either the error of the file of the administration counts.
func publisherSignersOf(files signerFiles, p string, log *slog.Logger) ([]sshsig.Signer, error) {
	etc, etcErr := readSigners(files.publishers, parsePublisherSigners, log)
	if files.stored == "" {
		return etc, etcErr
	}
	s, ok, err := readStoredPublisher(files.stored, p)
	switch {
	case err != nil && etcErr == nil:
		return etc, nil
	case err != nil:
		return nil, err
	case !ok:
		return etc, etcErr
	}
	return append(etc, s), nil
}

// serverPublishers reads the publishers of /etc/vereinos/allowed_signers
// with the fingerprint of their first key; a missing or unusable file
// has none.
func serverPublishers(path string) map[string]string {
	out := map[string]string{}
	if _, err := os.Lstat(path); err != nil {
		return out
	}
	raw, problem := readCatalogFile(path, sshsig.MaxSignersFile)
	if problem != "" {
		return out
	}
	signers, _ := parsePublisherSigners(raw)
	for _, s := range signers {
		if _, ok := out[s.Principals[0]]; !ok {
			out[s.Principals[0]] = ssh.FingerprintSHA256(s.Key)
		}
	}
	return out
}

// storedPublishers lists the names of the key files in stored; a
// missing directory has none.
func storedPublishers(stored string) ([]string, error) {
	entries, err := os.ReadDir(stored)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if p, ok := strings.CutSuffix(e.Name(), ".json"); ok && validPublisher(p) {
			out = append(out, p)
		}
	}
	return out, nil
}

// Publisher is an entry of GET /v1/publishers: its key by fingerprint
// only, issued of its valid catalog ("" without one) and the fingerprint
// of the replacement key its catalog announced ("" without one; always ""
// for a publisher of the server).
type Publisher struct {
	Publisher              string `json:"publisher"`
	Source                 string `json:"source"`
	Fingerprint            string `json:"fingerprint"`
	Issued                 string `json:"issued"`
	ReplacementFingerprint string `json:"replacement_fingerprint"`
}

// publishersHandler answers GET, POST and DELETE /v1/publishers and POST
// /v1/catalogs/{p}. mu keeps two changes from crossing.
type publishersHandler struct {
	// dir is the state directory, files the trust anchors (stored is
	// publishersDir(dir)).
	dir   string
	files signerFiles
	now   func() time.Time
	log   *slog.Logger

	mu sync.Mutex
}

func newPublishersHandler(src catalogSource, now func() time.Time, log *slog.Logger) *publishersHandler {
	return &publishersHandler{dir: src.state, files: src.signers, now: now, log: log}
}

func (h *publishersHandler) list(w http.ResponseWriter, _ *http.Request) {
	server := serverPublishers(h.files.publishers)
	stored, err := storedPublishers(h.files.stored)
	if err != nil {
		h.log.Error("reading the publishers failed", "err", err)
		writeStatusError(w, http.StatusInternalServerError, "internal")
		return
	}
	out := []Publisher{}
	for p, fp := range server {
		out = append(out, Publisher{Publisher: p, Source: SourceServer, Fingerprint: fp})
	}
	for _, p := range stored {
		if _, ok := server[p]; ok {
			continue
		}
		s, ok, err := readStoredPublisher(h.files.stored, p)
		if err != nil || !ok {
			if catalogLogs.changed("publisher file "+p, filesStamp(storedPublisherPath(h.files.stored, p))) {
				h.log.Warn("publishers: key file left out", "publisher", p, "problem", fmt.Sprint(err))
			}
			continue
		}
		e := Publisher{Publisher: p, Source: SourceBrowser, Fingerprint: ssh.FingerprintSHA256(s.Key)}
		if _, r, ok, err := readReplacement(h.files.stored, p); err != nil {
			if catalogLogs.changed("publisher replacement "+p, filesStamp(storedReplacementPath(h.files.stored, p))) {
				h.log.Warn("publishers: replacement key file left out", "publisher", p, "problem", err.Error())
			}
		} else if ok && ssh.FingerprintSHA256(r.Key) != e.Fingerprint {
			e.ReplacementFingerprint = ssh.FingerprintSHA256(r.Key)
		}
		out = append(out, e)
	}
	for i := range out {
		if c, err := loadSignedCatalog(catalogDirOf(h.dir, out[i].Publisher), out[i].Publisher, h.files, h.log); err == nil && c != nil {
			out[i].Issued = c.issued
		}
	}
	slices.SortFunc(out, func(a, b Publisher) int { return strings.Compare(a.Publisher, b.Publisher) })
	writeStatusJSON(w, http.StatusOK, struct {
		Publishers []Publisher `json:"publishers"`
	}{out})
}

func (h *publishersHandler) add(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPublisherBody))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeStatusError(w, http.StatusRequestEntityTooLarge, "too_large")
		} else {
			writeStatusError(w, http.StatusBadRequest, "invalid_request")
		}
		return
	}
	var in struct {
		Publisher *string `json:"publisher"`
		Key       *string `json:"key"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Publisher == nil || in.Key == nil {
		writeStatusError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeStatusError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	p := *in.Publisher
	if !validPublisher(p) {
		writeStatusError(w, http.StatusBadRequest, "invalid_publisher")
		return
	}
	s, ok := publisherKeySigner(p, *in.Key)
	if !ok {
		writeStatusError(w, http.StatusBadRequest, "invalid_key")
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := serverPublishers(h.files.publishers)[p]; ok {
		writeStatusError(w, http.StatusConflict, "publisher_exists")
		return
	}
	stored, err := storedPublishers(h.files.stored)
	if err != nil {
		h.log.Error("reading the publishers failed", "err", err)
		writeStatusError(w, http.StatusInternalServerError, "internal")
		return
	}
	switch {
	case slices.Contains(stored, p):
		writeStatusError(w, http.StatusConflict, "publisher_exists")
		return
	case len(stored) >= maxStoredPublishers:
		writeStatusError(w, http.StatusConflict, "too_many_publishers")
		return
	}
	if err := h.store(p, *in.Key); err != nil {
		h.log.Error("storing a publisher failed", "publisher", p, "err", err)
		writeStatusError(w, http.StatusInternalServerError, "internal")
		return
	}
	fp := ssh.FingerprintSHA256(s.Key)
	h.log.Info("publisher added", "publisher", p, "key", fp)
	writeStatusJSON(w, http.StatusCreated, Publisher{Publisher: p, Source: SourceBrowser, Fingerprint: fp})
}

// store writes the key file of p. A catalog and a replacement key left
// from an earlier publisher of that name go first: neither was signed or
// announced for this key, and the issued of the catalog would refuse the
// first catalog of the new one.
func (h *publishersHandler) store(p, key string) error {
	for _, d := range []string{h.dir, h.files.stored} {
		if err := ensurePrivateDir(d); err != nil {
			return err
		}
	}
	if err := removeCatalogDir(catalogDirOf(h.dir, p)); err != nil {
		return err
	}
	if err := removeReplacement(h.files.stored, p); err != nil {
		return err
	}
	return writeStoredPublisher(h.files.stored, p, key)
}

// writeStoredPublisher writes <p>.json with key in the form the
// supervisor of 2026.12.5 reads, too.
func writeStoredPublisher(stored, p, key string) error {
	data, err := json.Marshal(storedPublisher{Publisher: p, Key: key})
	if err != nil {
		return err
	}
	return writeFileAtomic(storedPublisherPath(stored, p), append(data, '\n'))
}

// removeCatalogDir deletes the catalog folder sdir of a publisher under
// the lock an import takes: `vos-supervisor catalog import` on the server
// runs outside the socket and its mutex.
func removeCatalogDir(sdir string) (err error) {
	if _, err := os.Lstat(sdir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	unlock, err := lock(sdir)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(sdir)
	if err != nil {
		return errors.Join(err, unlock())
	}
	for _, e := range entries {
		if e.Name() == lockName {
			continue
		}
		if err := os.RemoveAll(filepath.Join(sdir, e.Name())); err != nil {
			return errors.Join(err, unlock())
		}
	}
	if err := unlock(); err != nil {
		return err
	}
	return os.Remove(sdir)
}

func (h *publishersHandler) remove(w http.ResponseWriter, p string) {
	if !validPublisher(p) {
		writeStatusError(w, http.StatusBadRequest, "invalid_publisher")
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := serverPublishers(h.files.publishers)[p]; ok {
		writeStatusError(w, http.StatusConflict, "server_managed")
		return
	}
	path := storedPublisherPath(h.files.stored, p)
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		writeStatusError(w, http.StatusNotFound, "not_found")
		return
	}
	// The key first: without it the catalog no longer verifies, even if
	// removing the catalog fails.
	if err := os.Remove(path); err != nil {
		h.log.Error("removing a publisher failed", "publisher", p, "err", err)
		writeStatusError(w, http.StatusInternalServerError, "internal")
		return
	}
	if err := removeReplacement(h.files.stored, p); err != nil {
		h.log.Error("removing the replacement key of a publisher failed", "publisher", p, "err", err)
		writeStatusError(w, http.StatusInternalServerError, "internal")
		return
	}
	if err := removeCatalogDir(catalogDirOf(h.dir, p)); err != nil {
		h.log.Error("removing the catalog of a publisher failed", "publisher", p, "err", err)
		writeStatusError(w, http.StatusInternalServerError, "internal")
		return
	}
	h.log.Info("publisher removed", "publisher", p)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// Parts of POST /v1/catalogs/{p} (multipart/form-data).
const (
	CatalogPart   = "catalog"
	SignaturePart = "signature"
)

// importCatalog answers POST /v1/catalogs/{p}: the checks of catalog
// import for the catalog of publisher p, never one of vereinos. On every
// error nothing changes.
func (h *publishersHandler) importCatalog(w http.ResponseWriter, r *http.Request, p string) {
	if !validPublisher(p) {
		writeStatusError(w, http.StatusBadRequest, "invalid_publisher")
		return
	}
	raw, sig, status, code := readCatalogUpload(w, r)
	if code != "" {
		writeStatusError(w, status, code)
		return
	}
	// Checked before the signature: the publisher says which trust
	// anchor counts, and here only that of p may.
	if got, err := peekPublisher(raw); err != nil || got != p {
		writeStatusError(w, http.StatusBadRequest, "invalid_catalog")
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	c, err := importSignedCatalog(h.dir, h.files, raw, sig, h.now(), h.log)
	var refused *importRefusal
	switch {
	case err == nil:
	case errors.Is(err, errNotNewer):
		writeStatusError(w, http.StatusConflict, "not_newer")
		return
	case errors.As(err, &refused) && errors.Is(err, sshsig.ErrSignature):
		h.log.Warn("catalog of a publisher refused", "publisher", p, "problem", err.Error())
		writeStatusError(w, http.StatusBadRequest, "invalid_signature")
		return
	case errors.As(err, &refused):
		h.log.Warn("catalog of a publisher refused", "publisher", p, "problem", err.Error())
		writeStatusError(w, http.StatusBadRequest, "invalid_catalog")
		return
	case errors.Is(err, errLocked):
		writeStatusError(w, http.StatusConflict, "busy")
		return
	case errors.Is(err, errReplacementFile):
		h.log.Error("importing the catalog of a publisher failed; remove the publisher and add it again", "publisher", p, "problem", err.Error())
		writeStatusError(w, http.StatusInternalServerError, "internal")
		return
	default:
		h.log.Error("importing the catalog of a publisher failed", "publisher", p, "err", err)
		writeStatusError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeStatusJSON(w, http.StatusOK, struct {
		Publisher   string `json:"publisher"`
		Issued      string `json:"issued"`
		Modules     int    `json:"modules"`
		Rotated     bool   `json:"rotated"`
		Fingerprint string `json:"fingerprint"`
	}{c.publisher, c.issued, len(c.entries), c.rotated, c.fingerprint})
}

// readCatalogUpload reads the parts catalog and signature, each once and
// nothing else; code is "" when they are fine.
func readCatalogUpload(w http.ResponseWriter, r *http.Request) (raw, sig []byte, status int, code string) {
	r.Body = http.MaxBytesReader(w, r.Body, maxCatalogUpload)
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, nil, http.StatusBadRequest, "invalid_request"
	}
	limits := map[string]int64{CatalogPart: maxSignedCatalog, SignaturePart: sshsig.MaxSignatureFile}
	got := map[string][]byte{}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			status, code := uploadError(err)
			return nil, nil, status, code
		}
		name := part.FormName()
		limit, known := limits[name]
		if _, twice := got[name]; !known || twice {
			return nil, nil, http.StatusBadRequest, "invalid_request"
		}
		data, err := io.ReadAll(io.LimitReader(part, limit+1))
		if err != nil {
			status, code := uploadError(err)
			return nil, nil, status, code
		}
		if int64(len(data)) > limit {
			return nil, nil, http.StatusRequestEntityTooLarge, "too_large"
		}
		got[name] = data
	}
	if got[CatalogPart] == nil || got[SignaturePart] == nil {
		return nil, nil, http.StatusBadRequest, "invalid_request"
	}
	return got[CatalogPart], got[SignaturePart], 0, ""
}

func uploadError(err error) (int, string) {
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		return http.StatusRequestEntityTooLarge, "too_large"
	}
	return http.StatusBadRequest, "invalid_request"
}
