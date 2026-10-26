package supervisor

import (
	"log/slog"
	"os"
	"path/filepath"
)

// Development with Docker Desktop (Windows, macOS): unix sockets do not
// cross into its VM, so the relay speaks TCP on 127.0.0.1 instead. Only
// with --allow-rootful, never in the package (docs/supervisor.md,
// "Entwicklung mit Docker Desktop").
const (
	// devRelayPairs is how many pairs of ports --dev-relay-ports reserves:
	// h = B+2k is the surface of a module, h+1 its way back to the core.
	devRelayPairs   = 100
	minDevRelayBase = 1024
	maxDevRelayBase = 65536 - 2*devRelayPairs
)

// devRelayPortOK reports whether h is one of the ports of the surface in
// the range from base: base+2k with 0 ≤ k < devRelayPairs.
func devRelayPortOK(base, h int) bool {
	return base != 0 && h >= base && h < base+2*devRelayPairs && (h-base)%2 == 0
}

// checkRelayPort checks relay_port of an install job: required exactly
// for a module with ingress when serve runs with --dev-relay-ports (base),
// and then one of its ports; never otherwise.
func checkRelayPort(base int, ingress bool, port *int) bool {
	if base == 0 || !ingress {
		return port == nil
	}
	return port != nil && devRelayPortOK(base, *port)
}

// useRelayBinary checks the file of --relay-binary like the own binary
// and makes env take it for the relay image.
func useRelayBinary(env *Env, path string) error {
	abs, err := filepath.Abs(path)
	if err == nil {
		_, err = os.Stat(abs)
	}
	if err != nil {
		return usagef("--relay-binary %q: %v", path, err)
	}
	env.Executable = func() (string, error) { return abs, nil }
	_, err = checkRelayBinary(*env)
	return err
}

// warnDevelopment writes the one warning of the development flags.
func warnDevelopment(log *slog.Logger, attrs ...any) {
	log.Warn("development only: the relays of the modules use TCP on 127.0.0.1 or a relay binary of their own; never use this in production", attrs...)
}
