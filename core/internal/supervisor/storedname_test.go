package supervisor

import (
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

// A module.json stored before the label rules of the role editor still
// gives the module a name: the module ID instead of the refused one.
func TestStoredNameFallsBackToID(t *testing.T) {
	dir := t.TempDir()
	raw := `{"id":"imkerei","version":"2026.10.0","name":{"en":"Verein‮ (Kern)"},"image":"codeberg.org/oerm/vereinos-imkerei","permissions":[],"provides":{"rights":[]},"resources":{"memory_mb":64,"cpu":0.5}}`
	if err := os.MkdirAll(filepath.Dir(manifestPath(dir, "imkerei")), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath(dir, "imkerei"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got := storedName(dir, "imkerei", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if want := map[string]string{"en": "imkerei"}; !maps.Equal(got, want) {
		t.Fatalf("storedName = %v, want %v", got, want)
	}
}
