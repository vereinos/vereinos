package stand

import (
	"bytes"
	"cmp"
	"encoding/json"
	"slices"
	"strings"
)

// Op is the kind of a Change.
type Op int

const (
	// Changed means both stands have Path, with other values.
	Changed Op = iota
	// Removed means only the first stand has Path.
	Removed
	// Added means only the second stand has Path.
	Added
)

// Change is one difference of two stands. Old and New are JSON values;
// Removed has only Old, Added only New.
type Change struct {
	Op       Op
	Path     string
	Old, New string
}

// String is the line vos stand diff prints for c.
func (c Change) String() string {
	switch c.Op {
	case Removed:
		return "- " + c.Path + ": " + c.Old
	case Added:
		return "+ " + c.Path + ": " + c.New
	}
	return "~ " + c.Path + ": " + c.Old + " -> " + c.New
}

// Diff returns what differs between a and b, sorted by path: core.version,
// config.<key>, modules.<id>.version, roles.<id>.rights,
// departments.<key>.name, departments.<key>.fee_types.<key>,
// groups.<key>.rule, groups.<key>.roles and so on. A module, role,
// department, fee type or group only on one side is one change with its
// whole entry; a right added to or removed from a role and a role bound
// to or unbound from a group is one change each; a changed rule is one
// change with the whole rule.
func Diff(a, b Stand) []Change {
	a, b = normalize(a), normalize(b)
	var d differ
	d.value("core.version", a.Core.Version, b.Core.Version)
	d.value("core.schema", a.Core.Schema, b.Core.Schema)
	diffMaps(&d, "config.", a.Config, b.Config, func(p, x, y string) { d.value(p, x, y) })

	if (a.Modules == nil) != (b.Modules == nil) {
		// null: the core had no supervisor and does not know its modules.
		d.value("modules", moduleIDs(a.Modules), moduleIDs(b.Modules))
	}
	diffMaps(&d, "modules.", byID(a.Modules, moduleID), byID(b.Modules, moduleID), func(p string, x, y Module) {
		d.value(p+".version", x.Version, y.Version)
		d.value(p+".digest", x.Digest, y.Digest)
	})
	diffMaps(&d, "roles.", byID(a.Roles, roleID), byID(b.Roles, roleID), func(p string, x, y Role) {
		d.value(p+".name", x.Name, y.Name)
		d.value(p+".builtin", x.Builtin, y.Builtin)
		inX, inY := set(x.Rights), set(y.Rights)
		for _, r := range x.Rights {
			if !inY[r] {
				d.add(Change{Op: Removed, Path: p + ".rights", Old: js(r)})
			}
		}
		for _, r := range y.Rights {
			if !inX[r] {
				d.add(Change{Op: Added, Path: p + ".rights", New: js(r)})
			}
		}
	})
	diffMaps(&d, "departments.", byID(a.Departments, departmentKey), byID(b.Departments, departmentKey), func(p string, x, y Department) {
		d.value(p+".name", x.Name, y.Name)
		d.value(p+".parent", x.Parent, y.Parent)
		diffMaps(&d, p+".fee_types.", byID(x.FeeTypes, feeTypeKey), byID(y.FeeTypes, feeTypeKey), func(p string, x, y FeeType) {
			d.value(p+".name", x.Name, y.Name)
		})
	})
	diffMaps(&d, "groups.", byID(a.Groups, groupKey), byID(b.Groups, groupKey), func(p string, x, y Group) {
		d.value(p+".name", x.Name, y.Name)
		d.value(p+".kind", x.Kind, y.Kind)
		d.value(p+".rule", x.Rule, y.Rule)
		inX, inY := set(x.Roles), set(y.Roles)
		for _, r := range x.Roles {
			if !inY[r] {
				d.add(Change{Op: Removed, Path: p + ".roles", Old: js(r)})
			}
		}
		for _, r := range y.Roles {
			if !inX[r] {
				d.add(Change{Op: Added, Path: p + ".roles", New: js(r)})
			}
		}
	})
	slices.SortFunc(d.out, func(x, y Change) int {
		return cmp.Or(cmp.Compare(x.Path, y.Path), cmp.Compare(x.Op, y.Op), cmp.Compare(x.Old, y.Old), cmp.Compare(x.New, y.New))
	})
	return d.out
}

type differ struct{ out []Change }

func (d *differ) add(c Change) { d.out = append(d.out, c) }

func (d *differ) value(path string, x, y any) {
	if ox, oy := js(x), js(y); ox != oy {
		d.add(Change{Op: Changed, Path: path, Old: ox, New: oy})
	}
}

// diffMaps reports the keys only in a or only in b with their whole
// value and calls both for the keys in both.
func diffMaps[V any](d *differ, prefix string, a, b map[string]V, both func(path string, x, y V)) {
	for k, x := range a {
		if y, ok := b[k]; ok {
			both(prefix+k, x, y)
		} else {
			d.add(Change{Op: Removed, Path: prefix + k, Old: js(x)})
		}
	}
	for k, y := range b {
		if _, ok := a[k]; !ok {
			d.add(Change{Op: Added, Path: prefix + k, New: js(y)})
		}
	}
}

func moduleID(m Module) string          { return m.ID }
func roleID(r Role) string              { return r.ID }
func departmentKey(d Department) string { return d.Key }
func feeTypeKey(f FeeType) string       { return f.Key }
func groupKey(g Group) string           { return g.Key }

// moduleIDs returns the ids of list, nil for nil.
func moduleIDs(list []Module) []string {
	if list == nil {
		return nil
	}
	ids := []string{}
	for _, m := range list {
		ids = append(ids, m.ID)
	}
	return ids
}

func set(list []string) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, v := range list {
		m[v] = true
	}
	return m
}

func byID[V any](list []V, id func(V) string) map[string]V {
	m := make(map[string]V, len(list))
	for _, v := range list {
		m[id(v)] = v
	}
	return m
}

// js renders v as compact JSON; a module, role, department, fee type or
// group without its id or key, which the path already names.
func js(v any) string {
	switch v := v.(type) {
	case Module:
		return js(struct {
			Version string `json:"version"`
			Digest  string `json:"digest"`
		}{v.Version, v.Digest})
	case Role:
		return js(struct {
			Name    string   `json:"name"`
			Builtin bool     `json:"builtin"`
			Rights  []string `json:"rights"`
		}{v.Name, v.Builtin, v.Rights})
	case Department:
		return js(struct {
			Name     string    `json:"name"`
			Parent   string    `json:"parent"`
			FeeTypes []FeeType `json:"fee_types"`
		}{v.Name, v.Parent, v.FeeTypes})
	case FeeType:
		return js(struct {
			Name string `json:"name"`
		}{v.Name})
	case Group:
		return js(struct {
			Name  string     `json:"name"`
			Kind  string     `json:"kind"`
			Rule  []RuleLine `json:"rule"`
			Roles []string   `json:"roles"`
		}{v.Name, v.Kind, v.Rule, v.Roles})
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic("stand: " + err.Error())
	}
	return strings.TrimSuffix(string(escapeControls(buf.Bytes())), "\n")
}

// Quote returns s as a JSON string with every control and format
// character escaped, as Diff shows values: safe to print to a terminal,
// for a role name from a file.
func Quote(s string) string { return js(s) }
