// Package stand is the "Stand" of an installation: core version and
// schema, configuration, modules, role definitions and the club
// structure (departments, fee types, groups with their rule and the roles
// bound to them) as one deterministic JSON file without secrets or
// personal data, and the difference of two of them (docs/stand.md). It uses only the standard
// library and imports no other core package, so the CLI vos may use it.
package stand

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Format names the version of the file format Encode writes.
const Format = "vereinos-stand/2"

// FormatV1 is the format before the club structure; Decode reads it with
// no departments and no groups.
const FormatV1 = "vereinos-stand/1"

// Limits of the club structure in a file, as the core keeps them
// (migrations 0040, 0043 and 0044). A test in package main of vos-core
// keeps them equal to those of the services.
const (
	MaxDepartments = 200
	MaxDepth       = 5
	MaxFeeTypes    = 20
	MaxGroups      = 200
	MaxRuleLines   = 20
	MaxGroupRoles  = 10
)

// Kinds of a Group.
const (
	KindManual = "manual"
	KindRule   = "rule"
)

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
	// Departments and Groups are the club structure, matched by key,
	// never with an internal id or a person.
	Departments []Department `json:"departments"`
	Groups      []Group      `json:"groups"`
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

// Department is a node of the tree of departments. Parent is the key of
// the department above, "" at the top.
type Department struct {
	Key      string    `json:"key"`
	Name     string    `json:"name"`
	Parent   string    `json:"parent"`
	FeeTypes []FeeType `json:"fee_types"`
}

// FeeType is a fee type of a department; its key is unique within the
// department.
type FeeType struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Group is a group of members by its definition: a manual group has no
// rule, and who is in it never goes into a stand. Roles are the ids of
// the roles bound to the group.
type Group struct {
	Key   string     `json:"key"`
	Name  string     `json:"name"`
	Kind  string     `json:"kind"`
	Rule  []RuleLine `json:"rule"`
	Roles []string   `json:"roles"`
}

// RuleLine is a line of the rule of a group: the members of the department
// (with Subtree also of its sub-departments) and, unless FeeType is "",
// with that fee type of the department. Both are keys.
type RuleLine struct {
	Department string `json:"department"`
	Subtree    bool   `json:"subtree"`
	FeeType    string `json:"fee_type"`
}

func compareLines(a, b RuleLine) int {
	return cmp.Or(strings.Compare(a.Department, b.Department), strings.Compare(a.FeeType, b.FeeType), compareBool(a.Subtree, b.Subtree))
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	}
	return 1
}

// normalize returns a copy of s with format set, lists sorted and no nil
// where the file has an object or a list; Modules stays nil.
func normalize(s Stand) Stand {
	out := Stand{Format: Format, Core: s.Core, Config: map[string]string{}, Roles: []Role{}, Departments: []Department{}, Groups: []Group{}}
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
	for _, d := range s.Departments {
		d.FeeTypes = slices.Clone(d.FeeTypes)
		if d.FeeTypes == nil {
			d.FeeTypes = []FeeType{}
		}
		slices.SortFunc(d.FeeTypes, func(a, b FeeType) int { return strings.Compare(a.Key, b.Key) })
		out.Departments = append(out.Departments, d)
	}
	slices.SortFunc(out.Departments, func(a, b Department) int { return strings.Compare(a.Key, b.Key) })
	for _, g := range s.Groups {
		g.Rule = slices.Clone(g.Rule)
		if g.Rule == nil {
			g.Rule = []RuleLine{}
		}
		slices.SortFunc(g.Rule, compareLines)
		g.Roles = slices.Compact(slices.Sorted(slices.Values(g.Roles)))
		if g.Roles == nil {
			g.Roles = []string{}
		}
		out.Groups = append(out.Groups, g)
	}
	slices.SortFunc(out.Groups, func(a, b Group) int { return strings.Compare(a.Key, b.Key) })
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
	return escapeControls(buf.Bytes())
}

// escapeControls replaces every control character from U+007F on (Cc)
// and every format character (Cf) in JSON output by its \u escape.
// encoding/json escapes only U+0000 to U+001F, so C1 controls such as
// U+009B (CSI), DEL and bidi overrides such as U+202E would otherwise
// reach the terminal of whoever reads a stand or a diff, and could hide
// or reorder lines there. A raw character below U+0020 in the output is
// JSON whitespace, never part of a string, so it stays.
func escapeControls(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		if r >= 0x7f && (unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r)) {
			if r > 0xffff {
				r1, r2 := utf16.EncodeRune(r)
				out = fmt.Appendf(out, `\u%04x\u%04x`, r1, r2)
			} else {
				out = fmt.Appendf(out, `\u%04x`, r)
			}
		} else {
			out = append(out, b[:n]...)
		}
		b = b[n:]
	}
	return out
}

// Errors of Decode.
var (
	ErrTooLarge = fmt.Errorf("stand: the file is larger than %d bytes", MaxSize)
	ErrFormat   = fmt.Errorf("stand: not a %s file", Format)
)

// Decode reads a file Encode wrote, or one of FormatV1 without
// departments and groups. It refuses files larger than MaxSize, another
// format, unknown fields, trailing data, invalid configuration keys,
// lists with an invalid or repeated id or key and a club structure
// checkStructure refuses.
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
	if head.Format != Format && head.Format != FormatV1 {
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
			return Stand{}, fmt.Errorf("stand: configuration key %q is not valid", k)
		}
	}
	roleIDs := make([]string, len(s.Roles))
	for i, r := range s.Roles {
		roleIDs[i] = r.ID
	}
	if err := uniqueIDs("role", roleIDs); err != nil {
		return Stand{}, err
	}
	if head.Format == FormatV1 && (len(s.Departments) > 0 || len(s.Groups) > 0) {
		return Stand{}, fmt.Errorf("stand: a %s file has no departments and no groups", FormatV1)
	}
	if err := checkStructure(s); err != nil {
		return Stand{}, err
	}
	return normalize(s), nil
}

// namePattern is what ids and configuration keys look like; it keeps the
// paths of Diff unambiguous (no dots) and free of control characters.
var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// keyPattern is what a key of a department, fee type or group looks like
// (migrations 0040 and 0043); like namePattern it has no dots.
var keyPattern = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// IsKey reports whether k is a valid key of a department, fee type or
// group; it is then safe in a command line.
func IsKey(k string) bool { return keyPattern.MatchString(k) }

// checkStructure refuses departments and groups the core would not take:
// an invalid or repeated key, a parent not in the file, a cycle, more
// than MaxDepartments departments or MaxDepth levels, more than
// MaxFeeTypes fee types in a department, more than MaxGroups groups, a
// kind other than manual or rule, a manual group with a rule, a rule
// group without lines or with more than MaxRuleLines, a line that names a
// department or fee type not in the file, a fee type together with
// subtree, a line twice, and more than MaxGroupRoles roles or an invalid
// or repeated role id on a group.
func checkStructure(s Stand) error {
	if len(s.Departments) > MaxDepartments {
		return fmt.Errorf("stand: more than %d departments", MaxDepartments)
	}
	depts := map[string]Department{}
	for _, d := range s.Departments {
		switch {
		case !keyPattern.MatchString(d.Key):
			return fmt.Errorf("stand: department key %q is not valid", d.Key)
		case depts[d.Key].Key != "":
			return fmt.Errorf("stand: department %q appears twice", d.Key)
		case len(d.FeeTypes) > MaxFeeTypes:
			return fmt.Errorf("stand: department %q has more than %d fee types", d.Key, MaxFeeTypes)
		}
		fees := map[string]bool{}
		for _, f := range d.FeeTypes {
			switch {
			case !keyPattern.MatchString(f.Key):
				return fmt.Errorf("stand: fee type key %q of department %q is not valid", f.Key, d.Key)
			case fees[f.Key]:
				return fmt.Errorf("stand: fee type %q of department %q appears twice", f.Key, d.Key)
			}
			fees[f.Key] = true
		}
		depts[d.Key] = d
	}
	for _, d := range s.Departments {
		if d.Parent != "" && depts[d.Parent].Key == "" {
			return fmt.Errorf("stand: the parent %q of department %q is not in the file", d.Parent, d.Key)
		}
		if n := depth(depts, d.Key); n < 0 {
			return fmt.Errorf("stand: department %q lies in a cycle", d.Key)
		} else if n > MaxDepth {
			return fmt.Errorf("stand: department %q lies deeper than %d levels", d.Key, MaxDepth)
		}
	}
	if len(s.Groups) > MaxGroups {
		return fmt.Errorf("stand: more than %d groups", MaxGroups)
	}
	groups := map[string]bool{}
	for _, g := range s.Groups {
		switch {
		case !keyPattern.MatchString(g.Key):
			return fmt.Errorf("stand: group key %q is not valid", g.Key)
		case groups[g.Key]:
			return fmt.Errorf("stand: group %q appears twice", g.Key)
		case g.Kind != KindManual && g.Kind != KindRule:
			return fmt.Errorf("stand: group %q has an unknown kind", g.Key)
		case g.Kind == KindManual && len(g.Rule) > 0:
			return fmt.Errorf("stand: the manual group %q has a rule", g.Key)
		case g.Kind == KindRule && (len(g.Rule) == 0 || len(g.Rule) > MaxRuleLines):
			return fmt.Errorf("stand: the rule of group %q needs 1 to %d lines", g.Key, MaxRuleLines)
		case len(g.Roles) > MaxGroupRoles:
			return fmt.Errorf("stand: group %q gives more than %d roles", g.Key, MaxGroupRoles)
		}
		groups[g.Key] = true
		for i, l := range g.Rule {
			d, ok := depts[l.Department]
			switch {
			case !ok:
				return fmt.Errorf("stand: the rule of group %q names department %q, which is not in the file", g.Key, l.Department)
			case l.FeeType != "" && !slices.ContainsFunc(d.FeeTypes, func(f FeeType) bool { return f.Key == l.FeeType }):
				return fmt.Errorf("stand: the rule of group %q names fee type %q, which department %q does not have", g.Key, l.FeeType, l.Department)
			case l.FeeType != "" && l.Subtree:
				return fmt.Errorf("stand: the rule of group %q has a fee type with sub-departments", g.Key)
			case slices.Contains(g.Rule[:i], l):
				return fmt.Errorf("stand: the rule of group %q has a line twice", g.Key)
			}
		}
		for i, r := range g.Roles {
			switch {
			case !namePattern.MatchString(r):
				return fmt.Errorf("stand: group %q names role id %q, which is not valid", g.Key, r)
			case slices.Contains(g.Roles[:i], r):
				return fmt.Errorf("stand: group %q names role %q twice", g.Key, r)
			}
		}
	}
	return nil
}

// depth is 1 for a department at the top of depts, -1 in a cycle.
func depth(depts map[string]Department, key string) int {
	n := 0
	for key != "" {
		n++
		if n > len(depts) {
			return -1
		}
		key = depts[key].Parent
	}
	return n
}

func uniqueIDs(kind string, ids []string) error {
	seen := map[string]bool{}
	for _, id := range ids {
		switch {
		case !namePattern.MatchString(id):
			return fmt.Errorf("stand: %s id %q is not valid", kind, id)
		case seen[id]:
			return fmt.Errorf("stand: %s %q appears twice", kind, id)
		}
		seen[id] = true
	}
	return nil
}
