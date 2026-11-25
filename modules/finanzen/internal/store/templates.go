package store

// The templates of categories (Prüfpunkt R5 in docs/datenschutz/finanzen.md).
// A key means the same in every template and never changes:
// vos-ledger.v1 names it as category_hint.
const (
	TemplateSport   = "SPORT"
	TemplateCulture = "CULTURE"
	TemplateSupport = "SUPPORT"
	TemplateEmpty   = "EMPTY"
)

// The directions of a category.
const (
	DirIn   = "IN"
	DirOut  = "OUT"
	DirBoth = "BOTH"
)

// CatalogEntry is a category of the templates.
type CatalogEntry struct {
	Key, NameDe, NameEn string
	Direction, Area     string
	// TaxableTurnover counts for the limit of § 19 UStG, SportEvent for
	// the one of § 67a AO.
	TaxableTurnover, SportEvent bool
}

// Catalog is every category of the templates, in the order of R5.
var Catalog = []CatalogEntry{
	{"membership_fees", "Mitgliedsbeiträge, Aufnahmegebühren", "Membership fees, admission fees", DirIn, "IDEELL", false, false},
	{"donations", "Spenden", "Donations", DirIn, "IDEELL", false, false},
	{"grants", "Zuschüsse (Stadt, Land, Verbände)", "Grants (town, state, associations)", DirIn, "IDEELL", false, false},
	{"interest", "Zinsen", "Interest", DirIn, "VV", false, false},
	{"rental_income", "Vermietung, Verpachtung", "Rental and lease income", DirIn, "VV", false, false},
	{"sponsoring_passive", "Sponsoring ohne Werbeleistung (Namensnennung)", "Sponsoring without advertising (naming only)", DirIn, "VV", true, false},
	{"advertising", "Werbung (Bande, Trikot, Programmheft)", "Advertising (boards, shirts, programme)", DirIn, "WGB", true, false},
	{"sport_admission", "Eintritt Sportveranstaltungen", "Admission to sports events", DirIn, "ZB", true, true},
	{"entry_fees", "Startgelder, Teilnehmergebühren", "Entry and participation fees", DirIn, "ZB", false, true},
	{"course_fees", "Sportkurse (auch Nichtmitglieder)", "Sports courses (non-members too)", DirIn, "ZB", false, true},
	{"music_lessons", "Unterricht, Kurse", "Lessons, courses", DirIn, "ZB", false, false},
	{"event_admission", "Eintritt Konzerte, Aufführungen", "Admission to concerts, performances", DirIn, "ZB", true, false},
	{"performance_fees", "Auftritte bei fremden Veranstaltungen", "Performances at events of others", DirIn, "WGB", true, false},
	{"bar_sales", "Theke, Speisen, Getränke", "Bar, food, drinks", DirIn, "WGB", true, false},
	{"festival_income", "Feste, Basare (Eintritt, Verkauf)", "Festivals, bazaars (admission, sales)", DirIn, "WGB", true, false},
	{"trainer_fees", "Übungsleiter, Trainer, Dirigent", "Instructors, coaches, conductor", DirOut, "IDEELL", false, false},
	{"equipment", "Sportbetrieb bzw. Noten, Instrumente, Geräte", "Sports operations or sheet music, instruments, equipment", DirOut, "IDEELL", false, false},
	{"association_fees", "Verbandsbeiträge", "Association fees", DirOut, "IDEELL", false, false},
	{"event_costs", "Veranstaltungskosten (Saalmiete, GEMA)", "Event costs (hall rent, GEMA)", DirOut, "ZB", false, false},
	{"forwarding", "Weiterleitung an die geförderte Einrichtung (§ 58 Nr. 1 AO)", "Forwarding to the supported body (§ 58 no. 1 AO)", DirOut, "IDEELL", false, false},
	{"projects", "Projekte, Anschaffungen für den Förderzweck", "Projects, purchases for the supported purpose", DirOut, "IDEELL", false, false},
	{"purchases", "Einkauf Theke und Feste", "Purchases for bar and festivals", DirOut, "WGB", false, false},
	{"insurance", "Versicherungen", "Insurance", DirOut, "IDEELL", false, false},
	{"bank_fees", "Kontoführung, Bankgebühren", "Account and bank fees", DirOut, "IDEELL", false, false},
	{"other_expenses", "Verwaltung, Sonstiges", "Administration, other", DirOut, "IDEELL", false, false},
	{"cash_difference", "Kassendifferenz", "Cash difference", DirBoth, "IDEELL", false, false},
}

// Templates are the keys of the categories of each template.
var Templates = map[string][]string{
	TemplateSport: {
		"membership_fees", "donations", "grants", "interest", "rental_income", "sponsoring_passive", "advertising",
		"sport_admission", "entry_fees", "course_fees", "bar_sales", "festival_income",
		"trainer_fees", "equipment", "association_fees", "purchases", "insurance", "bank_fees", "other_expenses", "cash_difference",
	},
	TemplateCulture: {
		"membership_fees", "donations", "grants", "interest", "rental_income", "advertising",
		"music_lessons", "event_admission", "performance_fees", "bar_sales", "festival_income",
		"trainer_fees", "equipment", "association_fees", "event_costs", "purchases", "insurance", "bank_fees", "other_expenses", "cash_difference",
	},
	TemplateSupport: {
		"membership_fees", "donations", "interest", "sponsoring_passive", "festival_income",
		"forwarding", "projects", "purchases", "insurance", "bank_fees", "other_expenses", "cash_difference",
	},
	TemplateEmpty: {},
}

// catalogEntry returns the entry of key.
func catalogEntry(key string) (CatalogEntry, bool) {
	for _, c := range Catalog {
		if c.Key == key {
			return c, true
		}
	}
	return CatalogEntry{}, false
}
