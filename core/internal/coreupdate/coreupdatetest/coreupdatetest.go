// Package coreupdatetest serves signed releases of the core over https
// for tests, and sets up a coreupdate.Manager for them. Only tests import
// it.
package coreupdatetest

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/vereinos/vereinos/core/internal/coreupdate"
	"github.com/vereinos/vereinos/core/internal/sshsig/sshsigtest"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

// Arch is the architecture of the releases.
const Arch = "amd64"

// Releases is an https server with releases of the core, signed by Key.
type Releases struct {
	Srv *httptest.Server
	Key ed25519.PrivateKey
	// Signers is an allowed_signers file with the line of Key.
	Signers string

	mu    sync.Mutex
	files map[string][]byte
	gets  []string
}

// NewReleases serves a release for every version, signed by a new key.
func NewReleases(t testing.TB, versions ...string) *Releases {
	t.Helper()
	priv, line := sshsigtest.NewKey(t)
	r := &Releases{Key: priv, files: map[string][]byte{}}
	r.Signers = filepath.Join(t.TempDir(), "allowed_signers")
	if err := os.WriteFile(r.Signers, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, v := range versions {
		r.Put(t, v, priv, updateproto.Namespace)
	}
	r.Srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		data, ok := r.files[req.URL.Path]
		r.gets = append(r.gets, req.URL.Path)
		r.mu.Unlock()
		if !ok {
			http.NotFound(w, req)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(r.Srv.Close)
	return r
}

// Deb is the content of the package of version.
func Deb(version string) []byte { return []byte("debian package of vereinos " + version) }

// Put serves the release version, signed by key for namespace.
func (r *Releases) Put(t testing.TB, version string, key ed25519.PrivateKey, namespace string) {
	t.Helper()
	deb := Deb(version)
	sum := sha256.Sum256(deb)
	sums := []byte(hex.EncodeToString(sum[:]) + "  " + updateproto.DebName(version, Arch) + "\n")
	r.Set("/v"+version+"/"+updateproto.SumsFile, sums)
	r.Set("/v"+version+"/"+updateproto.SigFile, sshsigtest.Sign(t, key, namespace, "sha512", sums))
	r.Set("/v"+version+"/"+updateproto.DebName(version, Arch), deb)
}

// Set serves data at path; nil removes it.
func (r *Releases) Set(path string, data []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if data == nil {
		delete(r.files, path)
		return
	}
	r.files[path] = data
}

// Gets are the paths asked for so far.
func (r *Releases) Gets() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.gets...)
}

// Options are the options of a manager on these releases with its own
// directories and an installed vos-upgrade: data directory, state
// directory and updater are temporary.
func (r *Releases) Options(t testing.TB) coreupdate.Options {
	t.Helper()
	data, state := t.TempDir(), t.TempDir()
	updater := filepath.Join(t.TempDir(), "vos-upgrade")
	if err := os.WriteFile(updater, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return coreupdate.Options{DataDir: data, PackageDataDir: data, StateDir: state, Updater: updater, Signers: r.Signers,
		Recipients: filepath.Join(state, "no-recipients"), ReleaseURL: strings.TrimRight(r.Srv.URL, "/"), Arch: Arch,
		Fetch: coreupdate.HTTPSFetcher(r.Srv.Client())}
}
