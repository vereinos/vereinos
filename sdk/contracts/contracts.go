// Package contracts holds the JSON Schemas of the module contracts. The
// package lives next to the schemas because go:embed only reaches its own
// directory.
package contracts

import "embed"

// FS holds every <name>.v<n>.json of this directory.
//
//go:embed *.json
var FS embed.FS
