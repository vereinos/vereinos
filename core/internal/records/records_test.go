package records

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"vereinos.org/vereinos/sdk/vosconform"
)

func TestCoreKeepsTheContract(t *testing.T) {
	b, err := json.Marshal(Core)
	if err != nil {
		t.Fatal(err)
	}
	if err := vosconform.Validate(vosconform.RecordsV2, b); err != nil {
		t.Fatalf("records.Core: %v", err)
	}
	seen := map[string]bool{}
	for _, r := range Core.Records {
		if seen[r.ID] {
			t.Errorf("id %q twice", r.ID)
		}
		seen[r.ID] = true
	}
	for _, id := range []string{"members", "accounts", "audit_log", "backups", "member_directory", "member_register", "role_directory", "data_exports", "erasures", "controller", AIRecordID, "department_memberships", "group_members"} {
		if !seen[id] {
			t.Errorf("record %q missing", id)
		}
	}
}

// TestCoreV2Fields: every record of the core gives both arrays of v2,
// the transfers to the USA are those of push (DPF and standard
// contractual clauses) and of the sign-in with Google or Microsoft, and no
// other record has one.
func TestCoreV2Fields(t *testing.T) {
	if Core.TOMs == nil {
		t.Error("records.Core.TOMs is nil")
	}
	want := map[string][]string{
		"push_subscriptions":  {SafeguardAdequacy, SafeguardDerogation},
		"external_identities": {SafeguardAdequacy},
	}
	for _, r := range Core.Records {
		if r.RecipientCategories == nil || r.ThirdCountryTransfers == nil {
			t.Errorf("%s: categories %v, transfers %v", r.ID, r.RecipientCategories, r.ThirdCountryTransfers)
			continue
		}
		safeguards, ok := want[r.ID]
		if !ok {
			if len(r.ThirdCountryTransfers) != 0 {
				t.Errorf("%s: transfers %+v", r.ID, r.ThirdCountryTransfers)
			}
			continue
		}
		if !slices.Contains(r.RecipientCategories, CategoryThirdParty) {
			t.Errorf("%s: categories %v, want third_party", r.ID, r.RecipientCategories)
		}
		delete(want, r.ID)
		if len(r.ThirdCountryTransfers) != len(safeguards) {
			t.Errorf("%s: %d transfers, want %d", r.ID, len(r.ThirdCountryTransfers), len(safeguards))
			continue
		}
		for i, tr := range r.ThirdCountryTransfers {
			if tr.Country != "US" || tr.Safeguard != safeguards[i] {
				t.Errorf("%s: transfer %+v, want US/%s", r.ID, tr, safeguards[i])
			}
			for _, tx := range []Text{tr.Recipient, tr.Details} {
				if tx.De == "" || tx.En == "" || tx.De == tx.En {
					t.Errorf("%s: transfer text %+v", r.ID, tx)
				}
			}
		}
	}
	for id := range want {
		t.Errorf("record %q missing", id)
	}
}

// TestCoreCategories pins the categories that follow from the texts of
// Recipients: none, only the account itself or encrypted copies give none.
func TestCoreCategories(t *testing.T) {
	want := map[string][]string{
		"members":                {CategoryInternal},
		"inbox_prompts":          {},
		"notifications":          {},
		"push_queue":             {},
		"backups":                {},
		"mail":                   {CategoryProcessor},
		"controller":             {CategoryInternal, CategoryAuthority},
		"erasures":               {CategoryInternal},
		AIRecordID:               {},
		"department_memberships": {CategoryInternal},
		"group_members":          {CategoryInternal},
		"core_restore":           {},
	}
	for _, r := range Core.Records {
		if w, ok := want[r.ID]; ok && !slices.Equal(r.RecipientCategories, w) {
			t.Errorf("%s: categories %v, want %v", r.ID, r.RecipientCategories, w)
		}
	}
}

// TestDocRoundTrip: an answer of v2 keeps its empty arrays through Doc,
// one of v1 gains none.
func TestDocRoundTrip(t *testing.T) {
	const tx = `{"de":"Text","en":"text"}`
	rec := `{"id":"a","storage":"notes","purpose":` + tx + `,"data_categories":` + tx + `,"data_subjects":` + tx +
		`,"legal_basis":` + tx + `,"retention":` + tx + `,"retention_days":null,"recipients":` + tx
	for _, body := range []string{
		`{"contract":"vos-records.v1","module":"chat","records":[` + rec + `}]}`,
		`{"contract":"vos-records.v2","module":"chat","toms":[],"records":[` + rec + `,"recipient_categories":[],"third_country_transfers":[]}]}`,
		`{"contract":"vos-records.v2","module":"chat","toms":[` + tx + `],"records":[` + rec + `,"recipient_categories":["internal","core"],"third_country_transfers":[{"country":"GB","recipient":` + tx + `,"safeguard":"adequacy","details":` + tx + `}]}]}`,
	} {
		var d Doc
		if err := json.Unmarshal([]byte(body), &d); err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != body {
			t.Errorf("round trip\n got %s\nwant %s", b, body)
		}
	}
}

func TestTextIn(t *testing.T) {
	tx := Text{De: "Hallo", En: "Hello"}
	for _, c := range []struct{ lang, want string }{{"de", "Hallo"}, {"en", "Hello"}, {"fr", "Hallo"}, {"", "Hallo"}} {
		if got := tx.In(c.lang); got != c.want {
			t.Errorf("In(%q) = %q, want %q", c.lang, got, c.want)
		}
	}
}

// The texts of the records stay in both languages and differ, so the
// English page never shows German by mistake.
func TestCoreTextsInBothLanguages(t *testing.T) {
	for _, r := range Core.Records {
		for _, tx := range []Text{r.Purpose, r.DataCategories, r.DataSubjects, r.LegalBasis, r.Retention, r.Recipients} {
			if tx.De == "" || tx.En == "" || tx.De == tx.En {
				t.Errorf("%s: text %+v", r.ID, tx)
			}
		}
	}
}

// TestPushConsentProof: the devices of push name the proof of consent
// (version and time), with the retention of the device.
func TestPushConsentProof(t *testing.T) {
	for _, r := range Core.Records {
		if r.ID != "push_subscriptions" {
			continue
		}
		if !strings.Contains(r.DataCategories.De, "Fassung und Zeitpunkt der Einwilligung") ||
			!strings.Contains(r.DataCategories.En, "version and time of the consent") {
			t.Fatalf("data categories %+v", r.DataCategories)
		}
		return
	}
	t.Fatal("record push_subscriptions missing")
}

// The memberships in departments: purpose under § 195 BGB, the note on
// Art. 9 GDPR and the audit log that links member and department, in
// German and English (docs/datenschutz/abteilungen.md).
func TestDepartmentMemberships(t *testing.T) {
	var r *Record
	for i := range Core.Records {
		if Core.Records[i].ID == "department_memberships" {
			r = &Core.Records[i]
		}
	}
	if r == nil {
		t.Fatal("record missing")
	}
	for _, c := range []struct {
		lang string
		want []string
	}{
		{"de", []string{"§ 195 BGB", "Art. 9 DSGVO", "Prüfprotokoll"}},
		{"en", []string{"§ 195 BGB", "Art. 9 GDPR", "audit log"}},
	} {
		text := strings.Join([]string{r.Purpose.In(c.lang), r.DataCategories.In(c.lang), r.LegalBasis.In(c.lang), r.Retention.In(c.lang)}, " ")
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s: %q missing", c.lang, w)
			}
		}
	}
	if !strings.Contains(r.LegalBasis.De, "lit. b") || r.Storage != "department_memberships" {
		t.Errorf("legal basis %q, storage %q", r.LegalBasis.De, r.Storage)
	}
}

// The members of groups: purpose, the note on Art. 9 GDPR, that rule
// groups store nothing and the audit log, in German and English
// (docs/datenschutz/gruppen.md).
func TestGroupMembers(t *testing.T) {
	var r *Record
	for i := range Core.Records {
		if Core.Records[i].ID == "group_members" {
			r = &Core.Records[i]
		}
	}
	if r == nil {
		t.Fatal("record missing")
	}
	for _, c := range []struct {
		lang string
		want []string
	}{
		{"de", []string{"Art. 9 DSGVO", "Regelgruppen speichern keine Personendaten", "Prüfprotokoll", "löscht sofort", "lit. b, soweit", "Art. 21"}},
		{"en", []string{"Art. 9 GDPR", "Rule groups store no personal data", "audit log", "at once", "(b) where", "Art. 21"}},
	} {
		text := strings.Join([]string{r.Purpose.In(c.lang), r.DataCategories.In(c.lang), r.Retention.In(c.lang), r.LegalBasis.In(c.lang)}, " ")
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s: %q missing", c.lang, w)
			}
		}
	}
	if r.Storage != "group_members" || r.RetentionDays != nil {
		t.Errorf("storage %q, retention days %v", r.Storage, r.RetentionDays)
	}
	// The record of processing activities in the docs says the same.
	doc, err := os.ReadFile("../../../docs/datenschutz/gruppen.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), "**Rechtsgrundlage:** "+r.LegalBasis.De) {
		t.Errorf("docs/datenschutz/gruppen.md does not have the legal basis %q", r.LegalBasis.De)
	}
}

// Helpers and guests (docs/datenschutz/gaeste.md): the periods and the
// device label, and what modules with core.helpers.read receive, in
// German and English.
func TestHelpers(t *testing.T) {
	for _, r := range Core.Records {
		if r.ID != "helpers" {
			continue
		}
		for lang, want := range map[string][]string{
			"de": {"7 Tage", "24 Stunden", "180 Tage", "Gerätebezeichnung", "lit. b", "lit. f", "core.helpers.read", "zwischen Mitgliedern", "Gast-Rechte", "vos_guest"},
			"en": {"7 days", "24 hours", "180 days", "device label", "(b)", "(f)", "core.helpers.read", "between members", "guest rights", "vos_guest"},
		} {
			text := strings.Join([]string{r.Purpose.In(lang), r.DataCategories.In(lang), r.LegalBasis.In(lang), r.Retention.In(lang), r.Recipients.In(lang)}, " ")
			for _, w := range want {
				if !strings.Contains(text, w) {
					t.Errorf("%s: %q missing", lang, w)
				}
			}
		}
		return
	}
	t.Fatal("record helpers missing")
}

func TestMemberFields(t *testing.T) {
	ids := func(recs []Record) []string {
		out := []string{}
		for _, r := range recs {
			out = append(out, r.ID)
		}
		return out
	}
	cases := []struct {
		fields []string
		want   []string
	}{
		{nil, []string{}},
		{[]string{"nickname"}, []string{}},
		{[]string{"birth_date", "city", "postal_code", "email"}, []string{"member_email", "member_address", "member_birth_date"}},
		{[]string{"member_number", "email", "phone", "street", "postal_code", "city", "country", "birth_date"},
			[]string{"member_number", "member_email", "member_phone", "member_address", "member_birth_date"}},
	}
	for _, tc := range cases {
		if got := ids(MemberFields(tc.fields)); !slices.Equal(got, tc.want) {
			t.Errorf("MemberFields(%v) = %v, want %v", tc.fields, got, tc.want)
		}
	}
	all := MemberFields([]string{"member_number", "email", "phone", "street", "birth_date"})
	doc := WithMemberFields(Core, all)
	if doc == Core || len(Core.Records) == len(doc.Records) {
		t.Fatal("Core changed or not copied")
	}
	got := ids(doc.Records)
	at := slices.Index(got, "members")
	if !slices.Equal(got[at+1:at+6], ids(all)) {
		t.Fatalf("records %v", got)
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := vosconform.Validate(vosconform.RecordsV2, b); err != nil {
		t.Fatalf("with member fields: %v", err)
	}
	if slices.ContainsFunc(Core.Records, func(r Record) bool { return slices.Contains(ids(all), r.ID) }) {
		t.Fatal("records.Core holds member fields")
	}
	for _, r := range all {
		if r.Purpose.De == "" || r.Purpose.En == "" || r.Retention.En == "" || r.DataCategories.En == "" {
			t.Errorf("%s: texts missing", r.ID)
		}
	}
	if WithMemberFields(Core, nil) != Core {
		t.Fatal("no fields must keep the doc")
	}
	empty := &Doc{Records: []Record{{ID: "x"}}}
	if got := ids(WithMemberFields(empty, all[:1]).Records); !slices.Equal(got, []string{"member_number", "x"}) {
		t.Fatalf("without members: %v", got)
	}
}

// The mail record names invitations as purpose and the provider of the
// club's mailbox as recipient (K5-i).
func TestMailRecord(t *testing.T) {
	for _, r := range Core.Records {
		if r.ID != "mail" {
			continue
		}
		if !strings.Contains(r.Purpose.De, "Einladung") || !strings.Contains(r.Purpose.En, "invitation") ||
			!strings.Contains(r.Recipients.De, "Anbieter des Vereinspostfachs") || !strings.Contains(r.Recipients.En, "provider of the club's mailbox") ||
			!strings.Contains(r.DataCategories.De, "invite.mail") {
			t.Fatalf("mail record %+v", r)
		}
		return
	}
	t.Fatal("no mail record")
}

// The record of module mail lists the kinds of each module with
// core.mail.send below its purpose; the purpose and records.Core stay.
func TestWithMailKinds(t *testing.T) {
	if got := WithMailKinds(Core, nil); got != Core {
		t.Fatal("without modules the doc is not Core")
	}
	before := mailRecord(t, Core)
	doc := WithMailKinds(Core, []MailModule{
		{Name: Text{De: "Beiträge", En: "Fees"}, Kinds: []Text{{De: "Vorabankündigung", En: "Pre-notification"}, {De: "Zahlungserinnerung", En: "Payment reminder"}}},
		{Name: Text{De: "Imkerei", En: "Beekeeping"}},
	})
	got := mailRecord(t, doc)
	if got.Purpose != before.Purpose {
		t.Errorf("purpose = %+v, want %+v", got.Purpose, before.Purpose)
	}
	want := []Text{
		{De: "Beiträge: Vorabankündigung, Zahlungserinnerung", En: "Fees: Pre-notification, Payment reminder"},
		{De: "Imkerei: keine angemeldete Mailart (allgemeine Mitteilungen)", En: "Beekeeping: no declared kind of mail (general notices)"},
	}
	if !slices.Equal(got.PurposeItems, want) {
		t.Errorf("items = %+v", got.PurposeItems)
	}
	if after := mailRecord(t, Core); after.PurposeItems != nil || after.Purpose != before.Purpose {
		t.Fatal("records.Core changed")
	}
	for _, r := range doc.Records {
		if r.ID != MailModuleID && r.PurposeItems != nil {
			t.Errorf("record %s has items", r.ID)
		}
	}
	// Without mail modules the field is left out.
	b, err := json.Marshal(Core)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "purpose_items") {
		t.Error("purpose_items without mail modules")
	}
	// Apart from purpose_items, a core extension, the doc stays vos-records.v2.
	b, err = json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"purpose_items":[{"de":"Beiträge`) {
		t.Errorf("JSON lacks purpose_items: %s", b)
	}
	plain := *doc
	plain.Records = slices.Clone(doc.Records)
	for i := range plain.Records {
		plain.Records[i].PurposeItems = nil
	}
	if b, err = json.Marshal(&plain); err != nil {
		t.Fatal(err)
	}
	if err := vosconform.Validate(vosconform.RecordsV2, b); err != nil {
		t.Fatal(err)
	}
}

func mailRecord(t *testing.T, d *Doc) Record {
	t.Helper()
	for _, r := range d.Records {
		if r.ID == MailModuleID {
			return r
		}
	}
	t.Fatalf("record %s missing", MailModuleID)
	return Record{}
}

// The postal address for modules (docs/datenschutz/rueckweg-mitglieder.md):
// purpose, legal basis, recipients and "not stored" in de and en; the
// consent rows have a record of their own. The ID is not member_address,
// which the optional field of the member form has; that one names the
// modules as recipients now.
func TestMemberAddress(t *testing.T) {
	var r, consents *Record
	for i := range Core.Records {
		switch Core.Records[i].ID {
		case "module_member_address":
			r = &Core.Records[i]
		case "module_address_consents":
			consents = &Core.Records[i]
		}
	}
	if r == nil || consents == nil {
		t.Fatal("record missing")
	}
	for _, c := range []struct {
		lang string
		want map[string][]string
	}{
		{"de", map[string][]string{
			"purpose":    {"Zuwendungsbestätigungen und andere Belege über Module"},
			"legal":      {"Art. 6 Abs. 1 lit. c DSGVO", "§ 10b EStG", "§ 50 EStDV"},
			"recipients": {"core.register.address", "Zustimmung"},
			"retention":  {"nicht gespeichert", "Prüfprotokoll"},
			"data":       {"Straße, PLZ, Ort und Land", "höchstens 100"},
		}},
		{"en", map[string][]string{
			"purpose":    {"Donation receipts and other documents through the modules"},
			"legal":      {"Art. 6(1)(c) GDPR", "§ 10b EStG", "§ 50 EStDV"},
			"recipients": {"core.register.address", "consent"},
			"retention":  {"Not stored", "audit log"},
			"data":       {"street, postal code, city and country", "at most 100"},
		}},
	} {
		got := map[string]string{"purpose": r.Purpose.In(c.lang), "legal": r.LegalBasis.In(c.lang), "recipients": r.Recipients.In(c.lang),
			"retention": r.Retention.In(c.lang), "data": r.DataCategories.In(c.lang)}
		for field, words := range c.want {
			for _, w := range words {
				if !strings.Contains(got[field], w) {
					t.Errorf("%s %s: %q missing in %q", c.lang, field, w, got[field])
				}
			}
		}
	}
	if r.Storage != "memory" || r.RetentionDays == nil || *r.RetentionDays != 0 || !slices.Equal(r.RecipientCategories, []string{CategoryInternal}) {
		t.Errorf("storage %q, days %v, categories %v", r.Storage, r.RetentionDays, r.RecipientCategories)
	}
	for _, f := range MemberFields([]string{"street"}) {
		if !strings.Contains(f.Recipients.De, "core.register.address") || !strings.Contains(f.Recipients.En, "core.register.address") {
			t.Errorf("field record %s: recipients %+v", f.ID, f.Recipients)
		}
	}
	if consents.Storage != "module_address_consents" || len(consents.RecipientCategories) != 0 {
		t.Errorf("consents: storage %q, categories %v", consents.Storage, consents.RecipientCategories)
	}
}

// The grants of capabilities (migration 0057) have a record: the table,
// no recipients, and what goes when.
func TestCapabilityGrantsRecord(t *testing.T) {
	i := slices.IndexFunc(Core.Records, func(r Record) bool { return r.ID == "module_capability_grants" })
	if i < 0 {
		t.Fatal("record missing")
	}
	r := Core.Records[i]
	if r.Storage != "module_capability_grants" || len(r.RecipientCategories) != 0 || len(r.ThirdCountryTransfers) != 0 {
		t.Fatalf("record %+v", r)
	}
	for _, w := range []string{"Offline-Betrieb", "WebAssembly"} {
		if !strings.Contains(r.Purpose.De, w) {
			t.Errorf("purpose de: %q missing", w)
		}
	}
	for _, w := range []string{"Ausschalten", "Entfernen", "Herausgebers", "nicht mehr aus dem Katalog", "scheitert"} {
		if !strings.Contains(r.Retention.De, w) {
			t.Errorf("retention de: %q missing", w)
		}
	}
	for _, w := range []string{"switched off", "removed", "publisher changes", "no longer comes from", "fails"} {
		if !strings.Contains(r.Retention.En, w) {
			t.Errorf("retention en: %q missing", w)
		}
	}
}
