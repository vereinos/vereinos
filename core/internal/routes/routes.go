// Package routes is an http.ServeMux that remembers the patterns it was
// given. A test derives its cases from every route the core registered,
// not from a list kept by hand: the guest allowlist (auth.GuestRoutes)
// must hold for routes added later as well.
package routes

import (
	"net/http"
	"slices"
	"sync"
)

var (
	mu       sync.Mutex
	patterns = map[string]bool{}
)

// Mux is an http.ServeMux whose Handle and HandleFunc record the pattern.
type Mux struct {
	*http.ServeMux
}

// NewMux returns an empty Mux.
func NewMux() *Mux { return &Mux{ServeMux: http.NewServeMux()} }

// Handle registers h for pattern, as http.ServeMux.Handle does.
func (m *Mux) Handle(pattern string, h http.Handler) {
	Record(pattern)
	m.ServeMux.Handle(pattern, h)
}

// HandleFunc registers f for pattern, as http.ServeMux.HandleFunc does.
func (m *Mux) HandleFunc(pattern string, f func(http.ResponseWriter, *http.Request)) {
	Record(pattern)
	m.ServeMux.HandleFunc(pattern, f)
}

// Record remembers a pattern registered elsewhere (a mount of package
// server).
func Record(pattern string) {
	mu.Lock()
	patterns[pattern] = true
	mu.Unlock()
}

// Patterns returns every pattern registered so far in this process,
// sorted.
func Patterns() []string {
	mu.Lock()
	defer mu.Unlock()
	out := make([]string, 0, len(patterns))
	for p := range patterns {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}
