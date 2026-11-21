package api

// The contribution of the module to the record of processing activities
// (Art. 30 GDPR), in vos-records.v2. docs/datenschutz/beitraege.md says the
// same in German; a test keeps both in step.

// i18n is a text in German and English.
type i18n struct {
	De string `json:"de"`
	En string `json:"en"`
}

// record is one processing of personal data.
type record struct {
	ID string `json:"id"`
	// Storage is a table of the database or "memory".
	Storage    string `json:"storage"`
	Purpose    i18n   `json:"purpose"`
	Categories i18n   `json:"data_categories"`
	Subjects   i18n   `json:"data_subjects"`
	LegalBasis i18n   `json:"legal_basis"`
	Retention  i18n   `json:"retention"`
	// RetentionDays is the fixed period, 0 for less than a day; nil when
	// the end depends on an event.
	RetentionDays         *int       `json:"retention_days"`
	Recipients            i18n       `json:"recipients"`
	RecipientCategories   []string   `json:"recipient_categories"`
	ThirdCountryTransfers []struct{} `json:"third_country_transfers"`
}

// toms are the measures of the module on top of the core's.
var toms = []i18n{
	{
		De: "Das Modul läuft ohne Internetzugang (egress: false) und erreicht nur den Kern über den Rückweg.",
		En: "The module runs without internet access (egress: false) and reaches only the core over the back channel.",
	},
	{
		De: "Mitglieder kennt das Modul nur unter ihrem Pseudonym für dieses Modul; Namen aus dem Mitgliederregister liest es nicht ein und speichert sie nicht.",
		En: "The module knows members only by their pseudonym for this module; it neither reads in nor stores names from the member register.",
	},
	{
		De: "Von einem Nachweis für eine Ermäßigung speichert das Modul nur das Datum der Prüfung, nie den Nachweis selbst.",
		En: "Of a proof for a reduction the module stores only the day it was checked, never the proof itself.",
	},
}

var (
	members = i18n{
		De: "Mitglieder des Vereins (auch ohne Konto)",
		En: "Members of the club (also without an account)",
	}
	accounts = i18n{
		De: "Konten mit dem Recht beitraege.verwalten (Kassenwartin, Kassenwart)",
		En: "Accounts with the right beitraege.verwalten (treasurer)",
	}
	feePurpose = i18n{
		De: "Beitragsberechnung: Ermäßigungen und Zahler der Mitgliedsbeiträge",
		En: "Calculating fees: reductions and payers of membership fees",
	}
	contract = i18n{
		De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft im Verein, Beitragsordnung)",
		En: "Art. 6(1)(b) GDPR (membership of the club, fee rules)",
	}
	withMember = i18n{
		De: "Bis die Kassenwartin den Eintrag löscht oder der Kern das Mitglied löscht (/vos/erase mit subject_kind=member, Art. 17 DSGVO)",
		En: "Until the treasurer deletes the entry or the core erases the member (/vos/erase with subject_kind=member, Art. 17 GDPR)",
	}
	treasurers = i18n{
		De: "Konten mit dem Recht beitraege.lesen im Verein (Kassenwartin, Vorstand); Auskunft über /vos/export",
		En: "Accounts with the right beitraege.lesen in the club (treasurer, board); access requests through /vos/export",
	}
	nobody = i18n{De: "Niemand", En: "Nobody"}
)

func days(n int) *int { return &n }

var processing = []record{
	{
		ID: "member_reductions", Storage: "member_reductions", Purpose: feePurpose, Subjects: members, LegalBasis: contract,
		Retention: withMember, Recipients: treasurers, RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Categories: i18n{
			De: "Pseudonym des Mitglieds, Ermäßigung (Name, Prozent oder Betrag), gültig von/bis, Datum „Nachweis geprüft am“ (ohne den Nachweis)",
			En: "Pseudonym of the member, reduction (name, percent or amount), valid from/to, day the proof was checked (without the proof)",
		},
	},
	{
		ID: "payers", Storage: "payers", Purpose: feePurpose, Subjects: members, LegalBasis: contract,
		Retention: i18n{
			De: withMember.De + "; ist das gelöschte Mitglied Zahler anderer, wird nur der Verweis bei ihnen geleert",
			En: withMember.En + "; if the erased member pays for others, only the reference at their rows is cleared",
		},
		Recipients: treasurers, RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Categories: i18n{
			De: "Pseudonym des Mitglieds, Pseudonym des zahlenden Mitglieds (oder selbst), Zahlweg (Lastschrift, Überweisung)",
			En: "Pseudonym of the member, pseudonym of the paying member (or self), method (direct debit, transfer)",
		},
	},
	{
		ID: "payers_updated_by", Storage: "payers", Subjects: accounts, Recipients: treasurers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Nachvollziehbarkeit: wer den Zahler eines Mitglieds zuletzt geändert hat",
			En: "Accountability: who last changed the payer of a member",
		},
		Categories: i18n{
			De: "Pseudonyme Kennung des Kontos (sub), das die Zeile zuletzt geändert hat",
			En: "Pseudonymous identifier of the account (sub) that last changed the row",
		},
		LegalBasis: i18n{
			De: "Art. 6 Abs. 1 lit. f DSGVO (berechtigtes Interesse des Vereins an nachvollziehbarer Kassenführung)",
			En: "Art. 6(1)(f) GDPR (legitimate interest of the club in traceable bookkeeping)",
		},
		Retention: i18n{
			De: "Bis zur nächsten Änderung der Zeile, mit der Zeile, oder bis der Kern das Konto löscht (/vos/erase, Art. 17 DSGVO)",
			En: "Until the row changes again, with the row, or until the core erases the account (/vos/erase, Art. 17 GDPR)",
		},
	},
	{
		ID: "register_cache", Storage: "memory", Subjects: members, LegalBasis: contract,
		Recipients: nobody, RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Prüfen, ob ein Pseudonym beim Speichern einer Ermäßigung oder eines Zahlers ein Mitglied des Vereins ist",
			En: "Checking that a pseudonym is a member of the club when a reduction or payer is saved",
		},
		Categories: i18n{
			De: "Pseudonyme aller Mitglieder aus dem Mitgliederregister des Kerns (core.register.read), ohne Namen, Daten und Nummern",
			En: "Pseudonyms of all members from the member register of the core (core.register.read), without names, dates and numbers",
		},
		Retention: i18n{
			De: "Nur im Arbeitsspeicher; ersetzt bei jedem Abruf (bei Bedarf, höchstens alle 30 Sekunden), verworfen beim Neustart",
			En: "In memory only; replaced at every fetch (when needed, at most every 30 seconds), dropped on restart",
		},
	},
	{
		ID: "sessions", Storage: "memory", Subjects: i18n{De: "Konten, die sich am Modul anmelden", En: "Accounts that sign in to the module"}, LegalBasis: contract, RetentionDays: days(0),
		Recipients: nobody, RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Anmeldung über den Kern (OIDC) und Prüfung der Rechte",
			En: "Sign-in through the core (OIDC) and checking rights",
		},
		Categories: i18n{
			De: "Pseudonyme Kennung, Anzeigename und Rechte des Kontos, nur im Arbeitsspeicher",
			En: "Pseudonymous identifier, display name and rights of the account, in memory only",
		},
		Retention: i18n{
			De: "Höchstens 60 Minuten, bei Abmeldung, Löschung des Kontos oder Neustart sofort",
			En: "At most 60 minutes, at once on sign-out, erasure of the account or restart",
		},
	},
}
