package retention

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/chat/internal/events"
	"vereinos.org/vereinos/modules/chat/internal/files"
	"vereinos.org/vereinos/modules/chat/internal/store"
	"vereinos.org/vereinos/modules/chat/internal/store/storetest"
)

func TestOnceAndRun(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, storetest.Migrated(t, filepath.Join(t.TempDir(), store.FileName)))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	old := now.Add(-31 * 24 * time.Hour)
	if err := st.SignIn(ctx, "a", store.HashToken("a"), old, old.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	g, err := st.CreateGroup(ctx, "a", "g", "", nil, old, store.KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.PostMessage(ctx, "a", g.ID, "old", 0, old); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.PostMessage(ctx, "a", g.ID, "young", 0, now.Add(-29*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	hub := events.NewHub(events.Options{})
	defer hub.Close()
	dir, err := files.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	hub.Publish(events.MessageCreated, map[string]string{"body": "old"}, []string{"a"})
	// 60 days: only the expired session goes, no message: the buffer stays.
	if c := Once(ctx, st, hub, dir, 60, now); c.Sessions != 1 || c.Messages != 0 || c.Conversations != 0 || hub.BufferedBytes() == 0 {
		t.Fatalf("counts %+v, buffer %d", c, hub.BufferedBytes())
	}
	// 30 days: the old message goes, the rest stays, and the buffer
	// forgets the old message.
	if c := Once(ctx, st, hub, dir, 30, now); c.Messages != 1 || c.Sessions != 0 || c.Conversations != 0 || c.Accounts != 0 {
		t.Fatalf("counts %+v", c)
	}
	if b := hub.BufferedBytes(); b != 0 {
		t.Fatalf("buffer keeps %d bytes after the purge", b)
	}

	// Run purges at once, tells deleted and stops with its context.
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	var deleted atomic.Int32
	go func() {
		Run(rctx, st, hub, dir, 1, func() time.Time { return now }, func() { deleted.Add(1) })
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		msgs, err := st.Messages(ctx, "a", g.ID, store.Page{Limit: 10})
		if errors.Is(err, store.ErrNotFound) || (err == nil && len(msgs) == 0) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Run did not purge: %v %v", msgs, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
	if deleted.Load() != 1 {
		t.Fatalf("deleted called %d times, want 1", deleted.Load())
	}
}

// TestFiles: the retention takes attachments of expired messages,
// unsent uploads after an hour, contents no row uses, and files without
// row; nothing that is still used.
func TestFiles(t *testing.T) {
	ctx := context.Background()
	data := t.TempDir()
	st, err := store.Open(ctx, storetest.Migrated(t, filepath.Join(data, store.FileName)))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	dir, err := files.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	hub := events.NewHub(events.Options{})
	defer hub.Close()
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	old := now.Add(-31 * 24 * time.Hour)
	if err := st.SignIn(ctx, "a", store.HashToken("a"), old, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	g, err := st.CreateGroup(ctx, "a", "g", "", nil, old, store.KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	blobPath := func(content string) string {
		s := sha256.Sum256([]byte(content))
		sum := hex.EncodeToString(s[:])
		return filepath.Join(data, "files", sum[:2], sum)
	}
	// put stores content as upload of a, created at, complete if asked.
	put := func(content string, at time.Time, complete bool) int64 {
		t.Helper()
		id, err := st.CreateUpload(ctx, "a", g.ID, "x", int64(len(content)), 1<<40, at)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dir.WriteAt(id, 0, strings.NewReader(content)); err != nil {
			t.Fatal(err)
		}
		if !complete {
			return id
		}
		c, err := files.Inspect(dir.TempPath(id))
		if err != nil {
			t.Fatal(err)
		}
		if err := dir.Keep(ctx, st, dir.TempPath(id), c.SHA256, func() error {
			_, err := st.CompleteUpload(ctx, "a", id, store.Blob{SHA256: c.SHA256, Size: c.Size}, c.Type, c.Image, at)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	send := func(at time.Time, ids ...int64) store.Message {
		t.Helper()
		m, _, err := st.PostMessage(ctx, "a", g.ID, "", 0, at, ids...)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	send(old, put("alte Datei", old, true))
	young := send(now.Add(-time.Hour), put("junge Datei", now.Add(-2*time.Hour), true))
	deleted := send(now, put("gelöschte Datei", now, true))
	if _, _, _, err := st.DeleteMessage(ctx, "a", deleted.ID, now); err != nil {
		t.Fatal(err)
	}
	openUpload := put("offen", now.Add(-61*time.Minute), false)
	put("fertig, nicht gesendet", now.Add(-61*time.Minute), true)
	put("frisch", now.Add(-10*time.Minute), true)
	fresh := put("frisch offen", now.Add(-10*time.Minute), false)
	orphan := blobPath("ohne Zeile")
	if err := os.MkdirAll(filepath.Dir(orphan), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(orphan, []byte("ohne Zeile"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(orphan, now.Add(-2*time.Hour), now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}

	c := Once(ctx, st, hub, dir, 30, now)
	if c.Messages != 1 || c.Uploads != 2 || c.Blobs != 3 || c.Swept != 2 {
		t.Fatalf("counts %+v", c)
	}
	for content, want := range map[string]bool{
		"alte Datei": false, "gelöschte Datei": false, "fertig, nicht gesendet": false, "ohne Zeile": false,
		"junge Datei": true, "frisch": true,
	} {
		if _, err := os.Stat(blobPath(content)); (err == nil) != want {
			t.Errorf("%q on disk: %v", content, err == nil)
		}
	}
	for id, want := range map[int64]bool{openUpload: false, fresh: true} {
		if _, err := os.Stat(dir.TempPath(id)); (err == nil) != want {
			t.Errorf("temporary file of %d: %v", id, err == nil)
		}
	}
	msgs, err := st.Messages(ctx, "a", g.ID, store.Page{Limit: 10})
	if err != nil || len(msgs) != 2 || msgs[0].ID != young.ID || len(msgs[0].Attachments) != 1 || len(msgs[1].Attachments) != 0 {
		t.Fatalf("messages %+v %v", msgs, err)
	}
	// A second run finds nothing.
	if c := Once(ctx, st, hub, dir, 30, now); c.Total() != 0 || c.Blobs != 0 || c.Swept != 0 {
		t.Fatalf("second run %+v", c)
	}
}
