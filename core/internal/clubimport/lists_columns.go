package clubimport

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/xlsx"
	"vereinos.org/vereinos/sdk/vostable"
)

// The names of the columns of a list: which the core suggests a field for,
// and those of the template. Both use memberColumn, so a filled template is
// always suggested completely.

var languages = []string{"de", "en"}

// memberPart is a column of a member field besides the whole name.
type memberPart struct {
	target func(key string) string
	// name follows the name of the field in the template, by language.
	name map[string]string
	// generic are names that count alone in a list with one member field.
	generic []string
}

var (
	numberPart = memberPart{numberTarget, map[string]string{"de": "Mitgliedsnummer", "en": "Membership number"}, []string{"Mitgliedsnummer", "Membership number"}}
	givenPart  = memberPart{givenTarget, map[string]string{"de": "Vorname", "en": "Given name"}, []string{"Vorname", "Given name", "First name"}}
	familyPart = memberPart{familyTarget, map[string]string{"de": "Nachname", "en": "Family name"}, []string{"Nachname", "Family name", "Last name"}}
)

// columnOwners maps every column name of the manifest to its target.
func columnOwners(k manifest.ImportKind) map[string]string {
	out := map[string]string{}
	for _, t := range listTargets(k) {
		for _, n := range t.Synonyms {
			out[manifest.ColumnKey(n)] = t.Key
		}
	}
	return out
}

// free reports whether the manifest leaves the column name to the target
// of p at f: nobody has it, or p itself, or the whole name of f, which two
// columns for its parts replace.
func (p memberPart) free(owners map[string]string, f manifest.ImportField, name string) bool {
	owner := owners[manifest.ColumnKey(name)]
	return owner == "" || owner == p.target(f.Key) || owner == nameTarget(f.Key) && p.target(f.Key) != numberTarget(f.Key)
}

// memberColumn is the name of the column for p of the member field f in the
// template: "Halter Vorname", with an addition if the manifest gives that
// name to another field.
func memberColumn(owners map[string]string, f manifest.ImportField, p memberPart, lang string) string {
	base := f.Name[lang] + " " + p.name[lang]
	add := map[string]string{"de": "Mitglied", "en": "member"}[lang]
	name := base
	for i := 2; !p.free(owners, f, name); i++ {
		name = fmt.Sprintf("%s (%s)", base, add)
		add = fmt.Sprintf("%s %d", map[string]string{"de": "Mitglied", "en": "member"}[lang], i)
	}
	return name
}

// suggestList suggests a column for the targets of k, as the contract
// compares names (manifest.ColumnKey) and always the leftmost: first by the
// names of the manifest, then for member fields by the names of the
// template, and with a single member field also by "Vorname", "Nachname" and
// "Mitgliedsnummer" alone. Two columns for the parts of a name replace the
// one for the whole name; one alone is not suggested. Without membership
// numbers in the club their columns are left out.
func suggestList(k manifest.ImportKind, header []string, numbers bool) Mapping {
	m := Mapping{}
	taken := make([]string, len(header))
	// find returns the leftmost column with one of names that is not taken,
	// or only by the target instead; -1 without.
	find := func(names []string, instead string) int {
		return slices.IndexFunc(header, func(h string) bool {
			key := manifest.ColumnKey(h)
			by := taken[slices.Index(header, h)]
			return key != "" && (by == "" || by == instead) && slices.ContainsFunc(names, func(n string) bool { return manifest.ColumnKey(n) == key })
		})
	}
	set := func(target string, i int) { m[target], taken[i] = header[i], target }

	for _, t := range listTargets(k) {
		if !numbers && strings.HasSuffix(t.Key, numberTarget("")) {
			continue
		}
		if i := find(t.Synonyms, ""); i >= 0 {
			set(t.Key, i)
		}
	}

	owners := columnOwners(k)
	fields := slices.DeleteFunc(slices.Clone(k.Fields), func(f manifest.ImportField) bool { return f.Type != manifest.ImportMember })
	for _, f := range fields {
		column := func(p memberPart, instead string) int {
			var names []string
			for _, lang := range languages {
				names = append(names, memberColumn(owners, f, p, lang))
			}
			if i := find(names, instead); i >= 0 || len(fields) > 1 {
				return i
			}
			return find(slices.DeleteFunc(slices.Clone(p.generic), func(n string) bool { return !p.free(owners, f, n) }), instead)
		}
		if numbers && m[numberTarget(f.Key)] == "" {
			if i := column(numberPart, ""); i >= 0 {
				set(numberTarget(f.Key), i)
			}
		}
		whole := nameTarget(f.Key)
		given, family := column(givenPart, whole), column(familyPart, whole)
		if given >= 0 && family < 0 && len(fields) == 1 && familyPart.free(owners, f, "Name") {
			family = find([]string{"Name"}, whole)
		}
		if given < 0 || family < 0 || given == family {
			continue
		}
		if i := slices.Index(taken, whole); i >= 0 {
			delete(m, whole)
			taken[i] = ""
		}
		set(givenTarget(f.Key), given)
		set(familyTarget(f.Key), family)
	}
	return m
}

// templateHeader are the columns of the template of k: one per field, for a
// member given and family name and, with numbers, the membership number. A
// list with so many members that this is more than a file may have
// (vostable.MaxColumns) gets fewer columns for each of them: the whole name
// instead of two parts, then without the number. The contract allows 30
// fields, so one column per field always fits.
func templateHeader(k manifest.ImportKind, lang string, numbers bool) []string {
	parts := []memberPart{givenPart, familyPart}
	if numbers {
		parts = append([]memberPart{numberPart}, parts...)
	}
	header := templateColumns(k, lang, parts, false)
	if len(header) > vostable.MaxColumns && numbers {
		header = templateColumns(k, lang, []memberPart{numberPart}, true)
	}
	if len(header) > vostable.MaxColumns {
		header = templateColumns(k, lang, nil, true)
	}
	return header
}

// templateColumns are the columns of the fields of k, for a member one for
// each of parts and, with whole, one for the whole name, called like the
// field.
func templateColumns(k manifest.ImportKind, lang string, parts []memberPart, whole bool) []string {
	owners := columnOwners(k)
	var out []string
	for _, f := range k.Fields {
		if f.Type != manifest.ImportMember {
			out = append(out, f.Name[lang])
			continue
		}
		for _, p := range parts {
			out = append(out, memberColumn(owners, f, p, lang))
		}
		if whole {
			out = append(out, f.Name[lang])
		}
	}
	return out
}

// listTemplate is the table of k to fill in: an XLSX file with the header
// only, all columns as text.
func (s *Service) listTemplate(ctx context.Context, k manifest.ImportKind, lang string) ([]byte, error) {
	cfg, err := s.members.Fields(ctx)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	w := xlsx.NewWriter(&b, sheetName(k.Kind))
	w.TextColumns = true
	if err := w.Begin(templateHeader(k, lang, cfg.Has(members.FieldMemberNumber))); err != nil {
		return nil, fmt.Errorf("clubimport: template: %w", err)
	}
	if err := w.End(); err != nil {
		return nil, fmt.Errorf("clubimport: template: %w", err)
	}
	return b.Bytes(), nil
}

// sheetName is kind cut to what a spreadsheet allows; a kind is ASCII.
func sheetName(kind string) string { return kind[:min(len(kind), 31)] }
