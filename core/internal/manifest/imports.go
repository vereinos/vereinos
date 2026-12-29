package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ImportsContract is the lowest contract a manifest with provides.imports
// must declare, so an older core skips the module instead of refusing the
// whole catalog.
const ImportsContract = 3

// Types of a field of provides.imports. Another type needs a new contract.
const (
	// ImportText is text of at most ImportField.TextLimit characters.
	ImportText = "text"
	// ImportDate is a date, always sent as YYYY-MM-DD.
	ImportDate = "date"
	// ImportMember is a member: the file names it by number or name, the
	// core finds it and the module only gets its pseudonym.
	ImportMember = "member"
)

// Limits of provides.imports.
const (
	MaxImportKinds   = 10
	MaxImportFields  = 30
	MaxImportHeaders = 10
	MaxImportUnique  = 3
	// MaxImportTextLen is the most max_length may allow,
	// DefaultImportTextLen what applies without it.
	MaxImportTextLen     = 1000
	DefaultImportTextLen = 200

	maxImportNameLen        = 60
	maxImportDescriptionLen = 200
	maxImportHeaderLen      = 100
)

// ImportKind is one list of provides.imports: what the import service of
// the core may send the module (POST /vos/import/{kind}/check and /save,
// sdk/pflicht-endpunkte.md).
type ImportKind struct {
	Kind        string            `json:"kind"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description,omitempty"`
	// Right is the right of provides.rights an import needs.
	Right string `json:"right"`
	// After are lists of the module that should be imported before.
	After  []string      `json:"after,omitempty"`
	Fields []ImportField `json:"fields"`
	// Unique are the fields that together tell an entry from all others.
	Unique []string `json:"unique"`
}

// ImportField is one field of an import list.
type ImportField struct {
	Key  string            `json:"key"`
	Name map[string]string `json:"name"`
	// Description helps the importing person: what belongs in the field.
	Description map[string]string `json:"description,omitempty"`
	Type        string            `json:"type"`
	Required    bool              `json:"required,omitempty"`
	// MaxLength is only for ImportText; read it with TextLimit.
	MaxLength *int `json:"max_length,omitempty"`
	// Headers are usual column names, for ImportMember those of the name.
	Headers []string `json:"headers,omitempty"`
	// NumberHeaders are usual column names of the membership number, only
	// for ImportMember.
	NumberHeaders []string `json:"number_headers,omitempty"`
}

// TextLimit is the most characters a cell of an ImportText field may have.
func (f ImportField) TextLimit() int {
	if f.MaxLength == nil {
		return DefaultImportTextLen
	}
	return *f.MaxLength
}

// ImportKind returns the list of provides.imports named kind.
func (m *Manifest) ImportKind(kind string) (ImportKind, bool) {
	i := slices.IndexFunc(m.Provides.Imports, func(k ImportKind) bool { return k.Kind == kind })
	if i < 0 {
		return ImportKind{}, false
	}
	return m.Provides.Imports[i], true
}

// HasMemberField reports whether k has a field of type ImportMember.
func (k ImportKind) HasMemberField() bool {
	return slices.ContainsFunc(k.Fields, func(f ImportField) bool { return f.Type == ImportMember })
}

// HasMemberImport reports whether a list of provides.imports has a field
// of type ImportMember. Such a module gets pseudonyms of members, so it
// takes part in their erasure and access report (erasure_member_modules,
// migration 0058).
func (m *Manifest) HasMemberImport() bool {
	return slices.ContainsFunc(m.Provides.Imports, ImportKind.HasMemberField)
}

// validateImports checks provides.imports.
func (m *Manifest) validateImports(fail func(format string, args ...any)) {
	kinds := m.Provides.Imports
	if kinds == nil {
		return
	}
	if m.ContractNumber() < ImportsContract {
		fail("provides.imports: needs \"contract\": %d or higher", ImportsContract)
	}
	if len(kinds) == 0 || len(kinds) > MaxImportKinds {
		fail("provides.imports: 1–%d lists, got %d", MaxImportKinds, len(kinds))
	}
	seen := make(map[string]bool, len(kinds))
	names := map[[2]string]bool{}
	for _, k := range kinds {
		at := fmt.Sprintf("provides.imports: list %q", k.Kind)
		switch {
		case !ExportKeyPattern.MatchString(k.Kind):
			fail("%s: 1–32 characters, lowercase letters, digits and underscores, starting with a letter", at)
		case seen[k.Kind]:
			fail("%s is listed twice", at)
		}
		seen[k.Kind] = true
		validateImportText(fail, at, "name", k.Name, maxImportNameLen)
		for _, lang := range []string{"de", "en"} {
			key := [2]string{lang, ColumnKey(k.Name[lang])}
			if key[1] != "" && names[key] {
				fail("%s: the name %q in %q is used by two lists (upper and lower case count as the same)", at, k.Name[lang], lang)
			}
			names[key] = true
		}
		if k.Description != nil {
			validateImportText(fail, at, "description", k.Description, maxImportDescriptionLen)
		}
		if !slices.Contains(m.Provides.Rights, k.Right) {
			fail("%s: right %q is not in provides.rights", at, k.Right)
		}
		validateImportFields(fail, at, k)
	}
	m.validateImportOrder(fail)
}

// ColumnKey is how column names are compared, by the validation and by the
// import service: without the spaces around them and whatever their case.
func ColumnKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// validateImportColumns makes sure every column of a file can belong to
// one field only: the names of the fields are the columns of the template,
// so no field may have the name of another one, in either language, as its
// name or among its column names. headers may repeat the field's own name;
// number_headers may not, there it means the name of the member.
func validateImportColumns(fail func(format string, args ...any), at string, fields []ImportField) {
	owner := map[string]int{}
	for i, f := range fields {
		for _, lang := range []string{"de", "en"} {
			key := ColumnKey(f.Name[lang])
			if key == "" {
				continue
			}
			if o, taken := owner[key]; taken && o != i {
				fail("%s: field %q: the name %q is also the name of field %q (upper and lower case count as the same)", at, f.Key, f.Name[lang], fields[o].Key)
				continue
			}
			owner[key] = i
		}
	}
	for i, f := range fields {
		for _, h := range f.Headers {
			if o, taken := owner[ColumnKey(h)]; taken && o != i {
				fail("%s: field %q: headers: column name %q is the name of field %q", at, f.Key, h, fields[o].Key)
			}
		}
		for _, h := range f.NumberHeaders {
			if o, taken := owner[ColumnKey(h)]; taken {
				fail("%s: field %q: number_headers: column name %q is the name of field %q", at, f.Key, h, fields[o].Key)
			}
		}
	}
}

func validateImportFields(fail func(format string, args ...any), at string, k ImportKind) {
	if len(k.Fields) == 0 || len(k.Fields) > MaxImportFields {
		fail("%s: 1–%d fields, got %d", at, MaxImportFields, len(k.Fields))
	}
	required := make(map[string]bool, len(k.Fields))
	headers := map[string]bool{}
	checkHeaders := func(at, field string, list []string) {
		if list == nil {
			return
		}
		if len(list) == 0 || len(list) > MaxImportHeaders {
			fail("%s: %s: 1–%d column names, got %d", at, field, MaxImportHeaders, len(list))
		}
		for _, h := range list {
			if !validLabel(h, maxImportHeaderLen) {
				fail("%s: %s: a column name must have 1–%d characters, not only spaces, and no control or format characters", at, field, maxImportHeaderLen)
			}
			key := ColumnKey(h)
			if headers[key] {
				fail("%s: %s: column name %q is used twice in the list (upper and lower case count as the same)", at, field, h)
			}
			headers[key] = true
		}
	}
	for _, f := range k.Fields {
		at := fmt.Sprintf("%s: field %q", at, f.Key)
		_, twice := required[f.Key]
		switch {
		case !ExportKeyPattern.MatchString(f.Key):
			fail("%s: 1–32 characters, lowercase letters, digits and underscores, starting with a letter", at)
		case twice:
			fail("%s is listed twice", at)
		}
		required[f.Key] = f.Required
		validateImportText(fail, at, "name", f.Name, maxImportNameLen)
		if f.Description != nil {
			validateImportText(fail, at, "description", f.Description, maxImportDescriptionLen)
		}
		switch f.Type {
		case ImportText, ImportDate, ImportMember:
		default:
			fail("%s: unknown type %q (known: text, date, member)", at, f.Type)
		}
		if f.MaxLength != nil {
			if f.Type != ImportText {
				fail("%s: max_length is only for type text", at)
			} else if *f.MaxLength < 1 || *f.MaxLength > MaxImportTextLen {
				fail("%s: max_length %d: must be 1–%d", at, *f.MaxLength, MaxImportTextLen)
			}
		}
		if f.NumberHeaders != nil && f.Type != ImportMember {
			fail("%s: number_headers is only for type member", at)
		}
		checkHeaders(at, "headers", f.Headers)
		checkHeaders(at, "number_headers", f.NumberHeaders)
	}
	validateImportColumns(fail, at, k.Fields)
	if len(k.Unique) == 0 || len(k.Unique) > MaxImportUnique {
		fail("%s: unique: 1–%d fields, got %d", at, MaxImportUnique, len(k.Unique))
	}
	for i, u := range k.Unique {
		req, known := required[u]
		switch {
		case !known:
			fail("%s: unique: %q is not in fields", at, u)
		case slices.Contains(k.Unique[:i], u):
			fail("%s: unique: %q is listed twice", at, u)
		case !req:
			fail("%s: unique: field %q must be required", at, u)
		}
	}
}

// validateImportText wants text in de and en of 1–maxLen characters each
// (see validLabel) and no other language.
func validateImportText(fail func(format string, args ...any), at, field string, text map[string]string, maxLen int) {
	for _, lang := range []string{"de", "en"} {
		if _, ok := text[lang]; !ok {
			fail("%s: a %s in %q is required", at, field, lang)
		}
	}
	for _, lang := range slices.Sorted(maps.Keys(text)) {
		switch {
		case lang != "de" && lang != "en":
			fail("%s: %s in %q: only de and en", at, field, lang)
		case !validLabel(text[lang], maxLen):
			fail("%s: the %s in %q must have 1–%d characters, not only spaces, and no control or format characters", at, field, lang, maxLen)
		}
	}
}

// validateImportOrder checks after of every list: other lists of the
// module, each once, without a cycle.
func (m *Manifest) validateImportOrder(fail func(format string, args ...any)) {
	after := make(map[string][]string, len(m.Provides.Imports))
	for _, k := range m.Provides.Imports {
		after[k.Kind] = k.After
	}
	for _, k := range m.Provides.Imports {
		at := fmt.Sprintf("provides.imports: list %q: after", k.Kind)
		if k.After != nil && len(k.After) == 0 {
			fail("%s: leave the field out instead of an empty list", at)
		}
		for i, a := range k.After {
			_, known := after[a]
			switch {
			case a == k.Kind:
				fail("%s names the list itself", at)
			case !known:
				fail("%s: %q is not in provides.imports", at, a)
			case slices.Contains(k.After[:i], a):
				fail("%s: %q is listed twice", at, a)
			}
		}
	}
	// Take away lists whose predecessors are all gone; what stays is on a
	// cycle or behind one. A list naming itself was reported above.
	for changed := true; changed; {
		changed = false
		for kind, list := range after {
			if !slices.ContainsFunc(list, func(a string) bool { _, open := after[a]; return open && a != kind }) {
				delete(after, kind)
				changed = true
			}
		}
	}
	if len(after) > 0 {
		fail("provides.imports: after forms a cycle (%s)", strings.Join(slices.Sorted(maps.Keys(after)), ", "))
	}
}
