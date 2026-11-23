// Package offsitetest is a WebDAV folder in memory for tests of the copy
// off-site (package offsite and vos-core backup offsite).
package offsitetest

import (
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Server is a WebDAV folder in memory below Dir, with basic
// authentication of User and Password.
type Server struct {
	Srv      *httptest.Server
	Dir      string
	User     string
	Password string

	mu    sync.Mutex
	files map[string][]byte
	ops   []string

	// Fail answers the next request of a method with this status;
	// AbortPut cuts the connection of the next PUT after half of its body;
	// WrongSize makes PROPFIND Depth 0 report one byte more. Set them
	// before a request starts.
	Fail      map[string]int
	AbortPut  bool
	WrongSize bool
}

// New starts a server that ends with the test.
func New(t testing.TB) *Server {
	f := &Server{Dir: "/dav/backups/", User: "verein", Password: "s3cr3t-Pa55-unique", files: map[string][]byte{}, Fail: map[string]int{}}
	f.Srv = httptest.NewTLSServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Srv.Close)
	return f
}

// URL is the folder.
func (f *Server) URL() string { return f.Srv.URL + f.Dir }

// RootCAs trusts the certificate of the server.
func (f *Server) RootCAs() *x509.CertPool {
	return f.Srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
}

// File returns the content of name and whether it exists.
func (f *Server) File(name string) ([]byte, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.files[name]
	return data, ok
}

// Remove removes name.
func (f *Server) Remove(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.files, name)
}

// Put stores name.
func (f *Server) Put(name string, data string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[name] = []byte(data)
}

// Names returns the stored names, sorted.
func (f *Server) Names() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for n := range f.files {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// TakeOps returns "METHOD name" of every request since the last call.
func (f *Server) TakeOps() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	ops := f.ops
	f.ops = nil
	return ops
}

func (f *Server) name(r *http.Request) (string, bool) {
	rest, ok := strings.CutPrefix(r.URL.Path, f.Dir)
	if !ok && r.URL.Path+"/" == f.Dir {
		return "", true
	}
	return rest, ok && !strings.Contains(rest, "/")
}

func (f *Server) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	if u, p, ok := r.BasicAuth(); ok && u == f.User && p == f.Password {
	} else {
		f.mu.Unlock()
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	name, ok := f.name(r)
	f.ops = append(f.ops, r.Method+" "+name)
	if st, bad := f.Fail[r.Method]; bad {
		delete(f.Fail, r.Method)
		f.mu.Unlock()
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(st)
		return
	}
	abort := r.Method == http.MethodPut && f.AbortPut
	if abort {
		f.AbortPut = false
	}
	f.mu.Unlock()
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	switch r.Method {
	case "PROPFIND":
		f.propfind(w, r, name)
	case http.MethodPut:
		if abort {
			half := make([]byte, r.ContentLength/2)
			_, _ = io.ReadFull(r.Body, half)
			f.Put(name, string(half))
			conn, _, err := http.NewResponseController(w).Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		data, err := io.ReadAll(r.Body)
		if err != nil {
			return
		}
		f.Put(name, string(data))
		w.WriteHeader(http.StatusCreated)
	case "MOVE":
		u, err := url.Parse(r.Header.Get("Destination"))
		to, ok2 := "", false
		if err == nil {
			to, ok2 = strings.CutPrefix(u.Path, f.Dir)
		}
		f.mu.Lock()
		data, have := f.files[name]
		_, exists := f.files[to]
		// RFC 4918 9.9.3: without "Overwrite: F" the server replaces.
		conflict := exists && r.Header.Get("Overwrite") == "F"
		if have && ok2 && !conflict {
			f.files[to] = data
			delete(f.files, name)
		}
		f.mu.Unlock()
		switch {
		case !have || !ok2:
			w.WriteHeader(http.StatusNotFound)
		case conflict:
			w.WriteHeader(http.StatusPreconditionFailed)
		default:
			w.WriteHeader(http.StatusCreated)
		}
	case http.MethodGet:
		data, have := f.File(name)
		if !have {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
	case http.MethodDelete:
		f.mu.Lock()
		_, have := f.files[name]
		delete(f.files, name)
		f.mu.Unlock()
		if !have {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (f *Server) propfind(w http.ResponseWriter, r *http.Request, name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:">`)
	entry := func(href string, size int, dir bool) {
		rt := ""
		if dir {
			rt = "<d:collection/>"
		}
		fmt.Fprintf(&b, `<d:response><d:href>%s</d:href><d:propstat><d:prop><d:resourcetype>%s</d:resourcetype>`, href, rt)
		if !dir {
			fmt.Fprintf(&b, `<d:getcontentlength>%d</d:getcontentlength>`, size)
		}
		b.WriteString(`</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`)
	}
	if name != "" {
		data, ok := f.files[name]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		size := len(data)
		if f.WrongSize {
			size++
		}
		entry(f.Dir+url.PathEscape(name), size, false)
	} else {
		entry(f.Dir, 0, true)
		if r.Header.Get("Depth") == "1" {
			for n, data := range f.files {
				entry(path.Join(f.Dir, url.PathEscape(n)), len(data), false)
			}
			entry(f.Dir+"sub/", 0, true)
		}
	}
	b.WriteString(`</d:multistatus>`)
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = io.WriteString(w, b.String())
}
