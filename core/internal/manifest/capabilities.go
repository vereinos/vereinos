package manifest

import "slices"

// Capabilities a module may ask for in its manifest (capabilities,
// contract 2): each lifts one rule of the ceiling of the ingress, and
// only with the consent of the administration (docs/modul-faehigkeiten.md).
const (
	// CapabilityOffline lets the module run a service worker, which builds
	// its pages without the CSP of the module and the ceiling.
	CapabilityOffline = "offline"
	// CapabilityWasm adds 'wasm-unsafe-eval' to the ceiling, for
	// WebAssembly (PDF.js with JPEG 2000, map libraries).
	CapabilityWasm = "wasm"
)

// CapabilityNames are the capabilities a manifest may name, in this order.
var CapabilityNames = []string{CapabilityOffline, CapabilityWasm}

// CapabilitiesContract is the lowest contract a manifest with
// capabilities must declare, so an older core skips the module instead of
// running it without them.
const CapabilitiesContract = 2

// ValidCapability reports whether c is one of CapabilityNames.
func ValidCapability(c string) bool { return slices.Contains(CapabilityNames, c) }

// validateCapabilities checks capabilities: a present list has known
// capabilities, each once, and the manifest declares contract 2 or
// higher.
func (m *Manifest) validateCapabilities(fail func(format string, args ...any)) {
	if m.Capabilities == nil {
		return
	}
	if m.ContractNumber() < CapabilitiesContract {
		fail("capabilities: needs \"contract\": %d or higher", CapabilitiesContract)
	}
	if len(m.Capabilities) == 0 {
		fail("capabilities: leave the field out instead of an empty list")
	}
	seen := map[string]bool{}
	for _, c := range m.Capabilities {
		switch {
		case !ValidCapability(c):
			fail("capabilities: unknown capability %q (known: offline, wasm)", c)
		case seen[c]:
			fail("capabilities: %q is listed twice", c)
		}
		seen[c] = true
	}
}
