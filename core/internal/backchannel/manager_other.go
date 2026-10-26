//go:build !unix

package backchannel

import "errors"

// Manager does nothing without Unix sockets: modules run on Linux, and
// with Docker Desktop the core uses the back channel over TCP (NewTCP).
type Manager struct{}

// New returns a Manager that serves no module.
func New(opts Options) (*Manager, error) {
	if opts.Dir == "" || opts.Handler == nil {
		return nil, errors.New("backchannel: a directory and a handler are required")
	}
	return &Manager{}, nil
}

// Sync does nothing.
func (*Manager) Sync([]string) {}

// Close does nothing.
func (*Manager) Close() error { return nil }
