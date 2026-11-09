// Package stand is the "Stand" of an installation: core version and
// schema, configuration, modules and role definitions as one
// deterministic JSON file without secrets or personal data, and the
// difference of two of them (docs/stand.md). It uses only the standard
// library and imports no other core package, so the CLI vos may use it.
package stand

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
)

// Format names the version of the file format.
const Format = "vereinos-stand/1"

// MaxSize is the largest file Decode accepts.
const MaxSize = 1 << 20

// Stand is the state of one installation.
type Stand struct {
	Format string `json:"format"`
	Core   Core   `json:"core"`
	// Config holds the values of the configuration keys the core lets
	// into a stand, by key.
	Config map[string]string `json:"config"`
	// Modules is nil when no supervisor is connected: then the core does
	// not know which modules run.
	Modules []Module `json:"modules"`
	Roles   []Role   `json:"roles"`
}

// Core is the version of the core and of its database.
type Core struct {
	Version string `json:"version"`
	// Schema is the number of the last applied migration.
	Schema int `json:"schema"`
}

// Module is one module installed through the supervisor.
type Module struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	// Digest is the digest of the module's image ("sha256:…"), "" when
	// the supervisor does not know it.
	Digest string `json:"digest"`
}

// Role is the definition of a role, never who holds it.
type Role struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Builtin bool     `json:"builtin"`
	Rights  []string `json:"rights"`
}

// normalize returns a copy of s with format set, lists sorted and no nil
// where the file has an object or a list; Modules stays nil.
func normalize(s Stand) Stand {
	out := Stand{Format: Format, Core: s.Core, Config: map[string]string{}, Roles: []Role{}}
	for k, v := range s.Config {
		out.Config[k] = v
	}
	if s.Modules != nil {
		out.Modules = slices.Clone(s.Modules)
		slices.SortFunc(out.Modules, func(a, b Module) int { return strings.Compare(a.ID, b.ID) })
	}
	for _, r := range s.Roles {
		r.Rights = slices.Compact(slices.Sorted(slices.Values(r.Rights)))
		if r.Rights == nil {
			r.Rights = []string{}
		}
		out.Roles = append(out.Roles, r)
	}
	slices.SortFunc(out.Roles, func(a, b Role) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// Encode returns s as the file: lists sorted by id, rights sorted, object
// keys sorted, indented by two spaces, with a final line break. The same
// state always gives the same bytes. s is not changed.
func Encode(s Stand) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(normalize(s)); err != nil {
		// Strings, numbers and booleans only: encoding cannot fail.
		panic(fmt.Sprintf("stand: encode: %v", err))
	}
	return buf.Bytes()
}

// Errors of Decode.
var (
	ErrTooLarge = fmt.Errorf("stand: the file is larger than %d bytes", MaxSize)
	ErrFormat   = fmt.Errorf("stand: not a %s file", Format)
)

// Decode reads a file Encode wrote. It refuses files larger than MaxSize,
// another format, unknown fields, trailing data, invalid configuration
// keys and lists with an invalid or repeated id.
func Decode(data []byte) (Stand, error) {
	if len(data) > MaxSize {
		return Stand{}, ErrTooLarge
	}
	var head struct {
		Format string `json:"format"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return Stand{}, fmt.Errorf("stand: %w", err)
	}
	if head.Format != Format {
		return Stand{}, ErrFormat
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var s Stand
	if err := dec.Decode(&s); err != nil {
		return Stand{}, fmt.Errorf("stand: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Stand{}, errors.New("stand: data after the end of the file")
	}
	modIDs := make([]string, len(s.Modules))
	for i, m := range s.Modules {
		modIDs[i] = m.ID
	}
	if err := uniqueIDs("module", modIDs); err != nil {
		return Stand{}, err
	}
	for k := range s.Config {
		if !namePattern.MatchString(k) {
			return Stand{}, errors.New("stand: a configuration key is not valid")
		}
	}
	roleIDs := make([]string, len(s.Roles))
	for i, r := range s.Roles {
		roleIDs[i] = r.ID
	}
	if err := uniqueIDs("role", roleIDs); err != nil {
		return Stand{}, err
	}
	return normalize(s), nil
}

// namePattern is what ids and configuration keys look like; it keeps the
// paths of Diff unambiguous (no dots) and free of control characters.
var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func uniqueIDs(kind string, ids []string) error {
	seen := map[string]bool{}
	for _, id := range ids {
		switch {
		case !namePattern.MatchString(id):
			return fmt.Errorf("stand: a %s with an invalid id", kind)
		case seen[id]:
			return fmt.Errorf("stand: %s %q appears twice", kind, id)
		}
		seen[id] = true
	}
	return nil
}
