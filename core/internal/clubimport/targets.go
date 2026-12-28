package clubimport

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/sdk/vostable"
)

// Target fields.
const (
	FieldGivenName    = "given_name"
	FieldFamilyName   = "family_name"
	FieldJoinedOn     = "joined_on"
	FieldLeftOn       = "left_on"
	FieldStatus       = "status"
	FieldDepartment   = "department"
	FieldFeeType      = "fee_type"
	FieldMemberNumber = members.FieldMemberNumber
	FieldEmail        = members.FieldEmail
	FieldPhone        = members.FieldPhone
	FieldStreet       = members.FieldStreet
	FieldPostalCode   = members.FieldPostalCode
	FieldCity         = members.FieldCity
	FieldCountry      = members.FieldCountry
	FieldID           = "id"
)

// Target is a field a column can map to. Suggest and the check of a
// mapping take the list as a parameter, so an import of other data brings
// its own.
type Target struct {
	Key string
	// Synonyms are the normalized column headers the field is suggested for.
	Synonyms []string
	// Required: an import needs a column for it.
	Required bool
}

// MemberTargets are the target fields of the member list in the order of
// the UI. joined_on is not required: rows without a date take the one of
// Answers.
var MemberTargets = []Target{
	{Key: FieldGivenName, Required: true, Synonyms: []string{"givenname", "vorname", "vornamen", "rufname", "firstname", "forename", "first"}},
	{Key: FieldFamilyName, Required: true, Synonyms: []string{"familyname", "nachname", "familienname", "name", "zuname", "lastname", "surname", "last"}},
	{Key: FieldJoinedOn, Synonyms: []string{"joinedon", "eintritt", "eintrittsdatum", "eintrittam", "beitritt", "beitrittsdatum", "mitgliedseit", "joined", "joindate", "membersince"}},
	{Key: FieldLeftOn, Synonyms: []string{"lefton", "austritt", "austrittsdatum", "austrittam", "ausgetretenam", "left", "leavedate"}},
	{Key: FieldStatus, Synonyms: []string{"status", "mitgliedsstatus"}},
	{Key: FieldDepartment, Synonyms: []string{"department", "abteilung", "sparte", "section"}},
	{Key: FieldFeeType, Synonyms: []string{"feetype", "beitragsart", "beitragsgruppe", "tarif"}},
	{Key: FieldMemberNumber, Synonyms: []string{"membernumber", "mitgliedsnummer", "mitgliedsnr", "mitgliednummer", "mitgliednr", "mitgliedernummer", "mgnr", "membershipnumber", "memberno"}},
	{Key: FieldEmail, Synonyms: []string{"email", "emailadresse", "mail", "mailadresse", "emailaddress"}},
	{Key: FieldPhone, Synonyms: []string{"phone", "telefon", "telefonnummer", "telefonnr", "tel", "festnetz", "rufnummer", "mobil", "mobilnummer", "mobiltelefon", "handy", "handynummer", "phonenumber", "telephone", "mobile"}},
	{Key: FieldStreet, Synonyms: []string{"street", "straße", "strasse", "straßehausnummer", "strassehausnummer", "straßeundhausnummer", "strasseundhausnummer", "straßenr", "strassenr", "adresse", "anschrift", "address", "streetaddress"}},
	{Key: FieldPostalCode, Synonyms: []string{"postalcode", "plz", "postleitzahl", "postcode", "zip", "zipcode"}},
	{Key: FieldCity, Synonyms: []string{"city", "ort", "wohnort", "stadt", "town"}},
	{Key: FieldCountry, Synonyms: []string{"country", "land", "staat"}},
	{Key: FieldID, Synonyms: []string{"id", "mitgliedsid", "memberid", "vereinoskennung"}},
}

// Fields are the keys of MemberTargets.
var Fields = keys(MemberTargets)

func keys(targets []Target) []string {
	out := make([]string, len(targets))
	for i, t := range targets {
		out[i] = t.Key
	}
	return out
}

// KnownHeader reports whether h is one of the headers Suggest knows for a
// field of the member list.
func KnownHeader(h string) bool {
	n := normalize(h)
	return slices.ContainsFunc(MemberTargets, func(t Target) bool { return slices.Contains(t.Synonyms, n) })
}

// normalize lowers a header and keeps only letters and digits.
func normalize(h string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(h) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Mapping maps a target field to the header of its column. A field
// without a column is not in it.
type Mapping map[string]string

// Suggest maps every target to the leftmost header that is one of its
// synonyms and not yet taken. It is deterministic: the same header gives
// the same mapping.
func Suggest(targets []Target, header []string) Mapping {
	m := Mapping{}
	taken := make([]bool, len(header))
	for _, t := range targets {
		for i, h := range header {
			if !taken[i] && h != "" && slices.Contains(t.Synonyms, normalize(h)) {
				m[t.Key] = h
				taken[i] = true
				break
			}
		}
	}
	return m
}

// check returns the codes per field of a mapping that names a field not in
// targets, a header of more than vostable.MaxHeader characters or one
// header twice. With header it also needs every header to be one of the
// file.
func (m Mapping) check(targets []Target, header []string) map[string]string {
	fields := map[string]string{}
	used := map[string]string{}
	known := keys(targets)
	for f, h := range m {
		switch {
		case !slices.Contains(known, f):
			fields["mapping"] = CodeUnknown
		case h == "" || !utf8.ValidString(h) || utf8.RuneCountInString(h) > vostable.MaxHeader:
			fields[f] = CodeInvalid
		case header != nil && !slices.Contains(header, h):
			fields[f] = CodeUnknown
		case used[h] != "":
			fields[f] = CodeRepeated
			fields[used[h]] = CodeRepeated
		default:
			used[h] = f
		}
	}
	return fields
}

// missing returns the required targets without a column.
func (m Mapping) missing(targets []Target) []string {
	out := []string{}
	for _, t := range targets {
		if t.Required && m[t.Key] == "" {
			out = append(out, t.Key)
		}
	}
	return out
}

// mapped returns the fields of m in the order of targets.
func (m Mapping) mapped(targets []Target) []string {
	var out []string
	for _, t := range targets {
		if m[t.Key] != "" {
			out = append(out, t.Key)
		}
	}
	return out
}
