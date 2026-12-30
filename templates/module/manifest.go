// Package beispiel holds the manifest of the module for its program.
// go:embed cannot reach a folder above its own, so this file lies next to
// module.json.
package beispiel

import _ "embed"

// Manifest is module.json: what the program checks an import against is
// what the club agreed to.
//
//go:embed module.json
var Manifest []byte
