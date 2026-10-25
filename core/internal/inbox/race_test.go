package inbox

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// The same content as an expired document, delivered while the purge
// removes that document: the stored file must survive for the new one.
func TestDedupDuringPurge(t *testing.T) {
	e := newEnv(t)
	e.now = time.Date(2015, 3, 1, 9, 0, 0, 0, time.UTC)
	e.person(true)
	content := pdf("Satzung")
	old := e.deliver(map[string]any{"key": "satzung-2015"}, content)
	// Years later the old document is due and its file is old.
	past := time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, f := range e.files() {
		if err := os.Chtimes(filepath.Join(e.dir, f), past, past); err != nil {
			t.Fatal(err)
		}
	}
	e.now = time.Date(2019, 1, 1, 1, 0, 0, 0, time.UTC)

	done := make(chan error, 1)
	e.s.afterCommit = func() {
		e.s.afterCommit = nil
		go func() {
			_, err := e.s.Purge(context.Background())
			done <- err
		}()
		// Wait until the purge removed the old document, then give it
		// time to sweep the files.
		deadline := time.Now().Add(5 * time.Second)
		for e.count(`SELECT count(*) FROM inbox_documents WHERE id = ?`, old) != 0 {
			if time.Now().After(deadline) {
				t.Error("the purge did not remove the old document")
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(100 * time.Millisecond)
	}
	doc := e.deliver(map[string]any{"key": "satzung-2019"}, content)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if files := e.files(); len(files) != 1 {
		t.Fatalf("files = %v, want the shared one", files)
	}
	r := e.get(AdminPrefix+"/documents/"+doc+"/file", e.account(""), string(Manage))
	if r.status != http.StatusOK || !bytes.Equal(r.raw, content) {
		t.Fatalf("new document: %d", r.status)
	}
	if rep := e.verify(); rep.Break != nil {
		t.Fatalf("verify: %+v", rep.Break)
	}
}

// A stored file that no longer matches its hash is replaced by a new
// upload of the same content.
func TestDedupReplacesDamagedFile(t *testing.T) {
	e := newEnv(t)
	e.person(true)
	content := pdf("Einladung")
	first := e.deliver(nil, content)
	files := e.files()
	if len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
	path := filepath.Join(e.dir, files[0])
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pdf("kaputt"), 0o600); err != nil {
		t.Fatal(err)
	}
	board := e.account("")
	if r := e.get(AdminPrefix+"/documents/"+first+"/file", board, string(Manage)); r.status != http.StatusInternalServerError {
		t.Fatalf("damaged file: %d", r.status)
	}
	e.deliver(map[string]any{"key": "mv-2027-b"}, content)
	if r := e.get(AdminPrefix+"/documents/"+first+"/file", board, string(Manage)); r.status != http.StatusOK || !bytes.Equal(r.raw, content) {
		t.Fatalf("after the new upload: %d", r.status)
	}
	sha := strings.TrimSuffix(files[0], ".pdf")
	if logs := e.logs.String(); !strings.Contains(logs, "replaced by the upload") || !strings.Contains(logs, "sha256="+sha) {
		t.Fatalf("replacement not logged with the hash: %s", logs)
	}

	// The damaged file is kept, read-only, for the board.
	damaged := filepath.Join(e.dir, damagedDir)
	if info, err := os.Stat(damaged); err != nil || !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o700) {
		t.Fatalf("damaged directory: %v, %v", info, err)
	}
	kept, err := os.ReadDir(damaged)
	if err != nil || len(kept) != 1 {
		t.Fatalf("damaged files = %v, %v", kept, err)
	}
	name := kept[0].Name()
	if !strings.HasPrefix(name, sha+"-") || !strings.HasSuffix(name, ".pdf") {
		t.Fatalf("damaged file name %q", name)
	}
	keptPath := filepath.Join(damaged, name)
	if got, err := os.ReadFile(keptPath); err != nil || !bytes.Equal(got, pdf("kaputt")) {
		t.Fatalf("damaged content lost: %v", err)
	}
	info, err := os.Stat(keptPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := os.FileMode(0o400); runtime.GOOS != "windows" && info.Mode().Perm() != want {
		t.Fatalf("damaged file mode %v", info.Mode().Perm())
	}
	if info.Mode().Perm()&0o200 != 0 {
		t.Fatalf("damaged file is writable: %v", info.Mode().Perm())
	}
	if rep := e.verify(); rep.Break != nil {
		t.Fatalf("verify: %+v", rep.Break)
	}

	// Neither the purge nor verify removes it, however old it is.
	past := e.now.Add(-48 * time.Hour)
	if err := os.Chtimes(keptPath, past, past); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.Purge(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keptPath); err != nil {
		t.Fatalf("purge removed the damaged file: %v", err)
	}
}

// A stored file whose time cannot be renewed still serves a delivery of
// the same content; the lock already protects it from the purge.
func TestDedupTouchFails(t *testing.T) {
	e := newEnv(t)
	e.person(true)
	content := pdf("Satzung")
	e.deliver(nil, content)
	e.s.touch = func(string, time.Time, time.Time) error { return os.ErrPermission }
	doc := e.deliver(map[string]any{"key": "satzung-2"}, content)
	if files := e.files(); len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
	r := e.get(AdminPrefix+"/documents/"+doc+"/file", e.account(""), string(Manage))
	if r.status != http.StatusOK || !bytes.Equal(r.raw, content) {
		t.Fatalf("second document: %d", r.status)
	}
	if !strings.Contains(e.logs.String(), "could not renew the time") {
		t.Fatal("failure not logged")
	}
}

// A send cut off by shutting down counts no attempt and keeps the row due.
func TestOutboxShutdownNoAttempt(t *testing.T) {
	e := newEnv(t)
	member, _ := e.person(true)
	d := e.deliveryOf(e.deliver(nil, pdf("x")), member)
	ctx, cancel := context.WithCancel(t.Context())
	e.send.during = cancel
	e.send.fail = context.Canceled
	if n, err := e.s.SendHints(ctx); err != nil || n != 0 {
		t.Fatalf("SendHints = %d, %v", n, err)
	}
	var attempts int
	var next string
	if err := e.st.DB().QueryRow(`SELECT attempts, next_at FROM inbox_outbox WHERE delivery_id = ?`, d).Scan(&attempts, &next); err != nil {
		t.Fatal(err)
	}
	if attempts != 0 || next > formatTime(e.now) {
		t.Fatalf("attempts %d, next %s", attempts, next)
	}
	e.send.during, e.send.fail = nil, nil
	if n, err := e.s.SendHints(t.Context()); err != nil || n != 1 {
		t.Fatalf("after the restart = %d, %v", n, err)
	}
}

// Deliveries with the same key at the same time store one document.
func TestConcurrentDeliverSameKey(t *testing.T) {
	e := newEnv(t)
	e.person(true)
	e.person(false)
	const n = 6
	ids := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ids[i], errs[i] = e.s.Deliver(context.Background(), Input{Source: "verwaltung", Kind: "invitation",
				Title: map[string]string{"de": "Einladung"}, Filename: "Einladung.pdf", Key: "mv-2027", AllActive: true},
				bytes.NewReader(pdf("Einladung")))
		}()
	}
	wg.Wait()
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("deliver %d: %v", i, errs[i])
		}
		if ids[i] != ids[0] {
			t.Fatalf("IDs differ: %v", ids)
		}
	}
	if docs, deliveries := e.count(`SELECT count(*) FROM inbox_documents`), e.count(`SELECT count(*) FROM inbox_deliveries`); docs != 1 || deliveries != 2 {
		t.Fatalf("documents %d, deliveries %d", docs, deliveries)
	}
	if files := e.files(); len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
	if rep := e.verify(); rep.Break != nil {
		t.Fatalf("verify: %+v", rep.Break)
	}
}

// Two downloads at the same time record opened once.
func TestConcurrentOpen(t *testing.T) {
	e := newEnv(t)
	member, account := e.person(true)
	content := pdf("Einladung")
	d := e.deliveryOf(e.deliver(nil, content), member)
	h := e.handler()
	const n = 2
	codes := make([]int, n)
	bodies := make([][]byte, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("GET", Prefix+"/"+d+"/file", nil)
			req.Header.Set("X-Test-Account", account)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			codes[i], bodies[i] = rec.Code, rec.Body.Bytes()
		}()
	}
	wg.Wait()
	for i := range n {
		if codes[i] != http.StatusOK || !bytes.Equal(bodies[i], content) {
			t.Fatalf("download %d: %d", i, codes[i])
		}
	}
	if got := e.events(d, EventOpened); got != 1 {
		t.Fatalf("opened events = %d, want 1", got)
	}
	if rep := e.verify(); rep.Break != nil {
		t.Fatalf("verify: %+v", rep.Break)
	}
}
