package modcall

import "time"

const (
	// SetupPath is the optional endpoint GET /vos/setup of a module with
	// provides.setup: the state of its setup wizard, without subject.
	SetupPath = "/vos/setup"
	// MaxSetupAnswer is the largest answer of SetupPath.
	MaxSetupAnswer = 4 << 10
	// SetupTimeout is how long the core waits for SetupPath; the desk
	// never waits for it, it reads a cache (package modsetup).
	SetupTimeout = 8 * time.Second
)
