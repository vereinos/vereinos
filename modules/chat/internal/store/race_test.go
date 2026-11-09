//go:build race

package store

// raceEnabled: the race detector slows queries down several times, so
// timing limits are only logged.
const raceEnabled = true
