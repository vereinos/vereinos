package api

import (
	"fmt"

	"codeberg.org/oerm/vereinos/modules/beitraege/internal/store"
)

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

	membersAndWriters = i18n{
		De: members.De + "; Konten, die Posten und Zahlungen erfassen (Kassenwartin, Kassenwart)",
		En: members.En + "; accounts that enter charges and payments (treasurer)",
	}
	receipts = i18n{
		De: "Art. 6 Abs. 1 lit. c DSGVO mit § 147 AO (Aufbewahrung von Buchungsbelegen)",
		En: "Art. 6(1)(c) GDPR with § 147 AO (keeping accounting receipts)",
	}
	// retainReceipts states the rule of store.RetainUntil; the number of
	// years comes from store.RetainYears (Prüfpunkt R6).
	retainReceipts = i18n{
		De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach dem spätesten Datum aus Erstellung und Fälligkeit (Zahlung: Zahltag) liegt; "+
			"ein Schlüssel aus Mitglied, Beitragsart und Zeitraum wird erst gelöscht, wenn alle seine Posten und Zahlungen abgelaufen sind. "+
			"Löscht der Kern das Mitglied vorher, wird es gesperrt statt gelöscht (Art. 17 Abs. 3 lit. b, Art. 18 DSGVO)", store.RetainYears),
		En: fmt.Sprintf("Until December 31st of the year %d years after the latest of creation and due day (payment: day paid); "+
			"a key of member, fee type and period goes only once all its charges and payments have expired. "+
			"If the core erases the member before, the member is held instead (Art. 17(3)(b), Art. 18 GDPR)", store.RetainYears),
	}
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
		Recipients: treasurers, RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Prüfen, ob ein Pseudonym beim Speichern einer Ermäßigung oder eines Zahlers ein Mitglied des Vereins ist, und vor einer Sollstellung, ob der Kern die Pseudonyme mit Sollposten noch kennt; Namen und Mitgliedsnummern auf den Seiten des Moduls anzeigen (Sollliste, Ermäßigungen, Zahler)",
			En: "Checking that a pseudonym is a member of the club when a reduction or payer is saved, and before a charge run that the core still knows the pseudonyms with charges; showing names and member numbers on the pages of the module (charges, reductions, payers)",
		},
		Categories: i18n{
			De: "Pseudonyme, Vor- und Nachnamen und Mitgliedsnummern aller Mitglieder aus dem Mitgliederregister des Kerns (core.register.read), ohne Ein- und Austrittsdatum und Konto",
			En: "Pseudonyms, given and family names and member numbers of all members from the member register of the core (core.register.read), without the days of joining and leaving and the account",
		},
		Retention: i18n{
			De: "Nur im Arbeitsspeicher; ersetzt bei jedem Abruf (bei Bedarf, höchstens alle 30 Sekunden); ist der Kern nicht erreichbar oder antwortet mit 5xx, höchstens 15 Minuten nach dem letzten erfolgreichen Abruf weiter angezeigt, danach und bei jeder anderen Fehlerantwort (etwa 401, 403) verworfen; verworfen beim Neustart",
			En: "In memory only; replaced at every fetch (when needed, at most every 30 seconds); while the core cannot be reached or answers 5xx, still shown for at most 15 minutes after the last successful fetch, dropped after that and on any other error answer (such as 401, 403); dropped on restart",
		},
	},
	{
		ID: "charges", Storage: "charges", Subjects: membersAndWriters, LegalBasis: receipts, Retention: retainReceipts,
		Recipients: treasurers, RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Sollstellung: was ein Mitglied je Beitragsart und Zeitraum schuldet, mit Storno und Korrektur als eigene Belege",
			En: "Charges: what a member owes per fee type and period, with cancellations and corrections as receipts of their own",
		},
		Categories: i18n{
			De: "Pseudonym des Mitglieds, Beitragsart, Abteilung, Zeitraum, Revision, Fälligkeit, Grundbetrag, Kopie der Ermäßigung, Betrag, Verweis auf den stornierten Posten, pseudonyme Kennung des Kontos, das den Posten angelegt hat (created_by_sub), Zeitpunkt",
			En: "Pseudonym of the member, fee type, department, period, revision, due day, base amount, copy of the reduction, amount, reference to the cancelled charge, pseudonymous identifier of the account that wrote it (created_by_sub), time",
		},
	},
	{
		ID: "payments", Storage: "payments", Subjects: membersAndWriters, LegalBasis: receipts, Retention: retainReceipts,
		Recipients: treasurers, RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Zahlungseingang von Hand (Überweisung, bar, sonstiges), Verrechnung und Erstattung zu einem Sollposten",
			En: "Payments entered by hand (transfer, cash, other), offsets and refunds for a charge",
		},
		Categories: i18n{
			De: "Sollposten (und damit Pseudonym des Mitglieds), Betrag, Zahltag, Zahlweg, Notiz (höchstens 200 Zeichen), pseudonyme Kennung des Kontos, das die Zahlung erfasst hat (created_by_sub), Zeitpunkt",
			En: "Charge (and so the pseudonym of the member), amount, day paid, method, note (at most 200 characters), pseudonymous identifier of the account that entered it (created_by_sub), time",
		},
	},
	{
		ID: "member_holds", Storage: "member_holds", Subjects: members, LegalBasis: receipts,
		Recipients: treasurers, RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Sperre eines vom Kern gelöschten Mitglieds, dessen Sollposten und Zahlungen aufbewahrt werden: keine neuen Posten und keine Korrektur, nur Aufbewahrung und Abwicklung der Kasse",
			En: "Hold of a member erased by the core whose charges and payments are kept: no new charges and no corrections, only keeping and settling the books",
		},
		Categories: i18n{
			De: "Pseudonym des Mitglieds, Zeitpunkt der Sperre",
			En: "Pseudonym of the member, time of the hold",
		},
		Retention: i18n{
			De: "Bis der Fristlauf den letzten Sollposten des Mitglieds gelöscht hat",
			En: "Until the daily purge has deleted the last charge of the member",
		},
	},
	{
		ID: "memberships_read", Storage: "memory", Subjects: members, LegalBasis: contract, RetentionDays: days(0),
		Recipients: nobody, RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Sollstellung: welche Mitglieder in einem Zeitraum welche Beitragsart haben, mit Eintritt und Austritt",
			En: "Charge runs: which members have which fee type in a period, with start and end",
		},
		Categories: i18n{
			De: "Zugehörigkeiten aus dem Kern (core.memberships.read): Pseudonym des Mitglieds, Abteilung, Beitragsart, Beginn und Ende",
			En: "Memberships from the core (core.memberships.read): pseudonym of the member, department, fee type, start and end",
		},
		Retention: i18n{
			De: "Nur im Arbeitsspeicher und nur während der Vorschau oder des Laufs einer Sollstellung",
			En: "In memory only, and only during the preview or the run of charges",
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
			De: "Pseudonyme Kennung und Rechte des Kontos, nur im Arbeitsspeicher",
			En: "Pseudonymous identifier and rights of the account, in memory only",
		},
		Retention: i18n{
			De: "Höchstens 60 Minuten, bei Abmeldung, Löschung des Kontos oder Neustart sofort",
			En: "At most 60 minutes, at once on sign-out, erasure of the account or restart",
		},
	},
}
