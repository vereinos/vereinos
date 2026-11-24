package api

import (
	"fmt"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/retention"
)

// The contribution of the module to the record of processing activities
// (Art. 30 GDPR), in vos-records.v2. docs/datenschutz/spenden.md says the
// same in German; a test keeps both in step. Periods come from package
// retention, so a change after Prüfpunkt R13 is one constant there.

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
	// the end depends on an event or on the calendar.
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
		De: "Beim Start prüft das Modul, ob der Datenschlüssel des Kerns (aus core.key) derselbe ist wie beim ersten Start. Sobald es Anschriften externer Spender (ab S1b) und Doppel der Zuwendungsbestätigungen (ab S2a) erhebt, verschlüsselt es sie mit AES-256-GCM; der Schlüssel ist aus dem Datenschlüssel abgeleitet und liegt nicht im Volume oder Backup des Moduls. Gegen einen übernommenen Server schützt das nicht.",
		En: "At the start the module checks that the data key of the core (from core.key) is the one of its first start. Once it collects addresses of external donors (from S1b) and copies of donation receipts (from S2a), it encrypts them with AES-256-GCM; the key is derived from the data key and lies neither in the volume nor in the backup of the module. It does not protect against a server taken over.",
	},
	{
		De: "Das Modul speichert keine Steuer-ID, keine E-Mail-Adressen und keine Namen von Mitgliedern. Das Rollenverzeichnis des Kerns liest es nur, um die Rolle für Benachrichtigungen zu prüfen, und behält nichts davon.",
		En: "The module stores no tax ID, no e-mail addresses and no names of members. It reads the role directory of the core only to check the role for notifications and keeps nothing of it.",
	},
	{
		De: "Das Prüfprotokoll enthält keine Inhalte (keine Namen, Anschriften, Beträge); die Datenbank verhindert jede Änderung daran und ein Löschen vor Ablauf der Frist.",
		En: "The audit log holds no contents (no names, addresses, amounts); the database refuses any change to it and a deletion before the end of its period.",
	},
}

var (
	accounts = i18n{
		De: "Konten mit dem Recht spenden.einrichten (Kassenwartin, Vorstand)",
		En: "Accounts with the right spenden.einrichten (treasurer, board)",
	}
	readers = i18n{
		De: "Konten mit dem Recht spenden.lesen im Verein (Kassenwartin, Vorstand, Kassenprüfung); Auskunft über /vos/export",
		En: "Accounts with the right spenden.lesen in the club (treasurer, board, auditors); access requests through /vos/export",
	}
	readersAndOffice = i18n{
		De: readers.De + "; das Finanzamt auf Anforderung",
		En: readers.En + "; the tax office on request",
	}
	legalObligation = i18n{
		De: "Art. 6 Abs. 1 lit. c DSGVO mit § 50 EStDV (Zuwendungsbestätigung, Aufzeichnung und Aufbewahrung)",
		En: "Art. 6(1)(c) GDPR with § 50 EStDV (donation receipt, records and keeping them)",
	}
	legitimateInterest = i18n{
		De: "Art. 6 Abs. 1 lit. f DSGVO (berechtigtes Interesse des Vereins an nachvollziehbarer Kassenführung)",
		En: "Art. 6(1)(f) GDPR (legitimate interest of the club in traceable bookkeeping)",
	}
	donors = i18n{
		De: "Spenderinnen und Spender (Mitglieder und Externe)",
		En: "Donors (members and external)",
	}
	// later marks a record of data the module does not hold yet.
	later = i18n{
		De: " (noch nicht erhoben; kommt mit einer späteren Version des Moduls)",
		En: " (not collected yet; comes with a later version of the module)",
	}
)

func days(n int) *int { return &n }

// announced appends the note of later to a purpose.
func announced(purpose i18n) i18n {
	return i18n{De: purpose.De + later.De, En: purpose.En + later.En}
}

var processing = []record{
	{
		ID: "signer_name", Storage: "settings", LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Unterzeichnerin oder Unterzeichner der Zuwendungsbestätigungen (Pflichtangabe im amtlichen Muster)",
			En: "Signatory of the donation receipts (required by the official form)",
		},
		Categories: i18n{De: "Name", En: "Name"},
		Subjects:   i18n{De: "Unterzeichnende Person des Vereins (meist Vorstand)", En: "Signatory of the club (usually the board)"},
		Retention: i18n{
			De: "Bis die Einstellungen mit einem anderen Namen gespeichert werden; in ausgestellten Bestätigungen so lange wie deren Doppel",
			En: "Until the settings are saved with another name; in issued receipts as long as their copies",
		},
	},
	{
		ID: "settings_updated_by", Storage: "settings", Subjects: accounts, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Nachvollziehen, welches Konto die Vereinsdaten zuletzt gespeichert hat",
			En: "Tracing which account saved the club data last",
		},
		Categories: i18n{De: "Pseudonyme Kennung des Kontos (sub), Zeitpunkt", En: "Pseudonymous identifier of the account (sub), time"},
		Retention: i18n{
			De: "Bis ein anderes Konto die Vereinsdaten speichert oder der Kern das Konto löscht (/vos/erase, Art. 17 DSGVO)",
			En: "Until another account saves the club data or the core erases the account (/vos/erase, Art. 17 GDPR)",
		},
	},
	{
		ID: "exemptions_created_by", Storage: "exemptions", Subjects: accounts, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Nachvollziehen, welches Konto einen Bescheid des Finanzamts (Freistellungsbescheid, Anlage zum Körperschaftsteuerbescheid, Feststellung nach § 60a AO) eingetragen hat",
			En: "Tracing which account entered a notice of the tax office (exemption notice, annex to the corporate tax notice, finding under § 60a AO)",
		},
		Categories: i18n{De: "Pseudonyme Kennung des Kontos (sub)", En: "Pseudonymous identifier of the account (sub)"},
		Retention: i18n{
			De: "Bis der Bescheid gelöscht wird oder der Kern das Konto löscht (/vos/erase, Art. 17 DSGVO)",
			En: "Until the notice is deleted or the core erases the account (/vos/erase, Art. 17 GDPR)",
		},
	},
	{
		ID: "audit", Storage: "audit", Subjects: accounts, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Prüfprotokoll: wer wann Bescheide eingetragen oder gelöscht und wer die Vereinsdaten gespeichert hat (Kassenprüfung)",
			En: "Audit log: who entered or deleted notices and who saved the club data, and when (audit of the books)",
		},
		Categories: i18n{
			De: "Zeitpunkt, pseudonyme Kennung des Kontos (sub), Aktion, Kennung des Bescheids, Art der Änderung; keine Inhalte",
			En: "Time, pseudonymous identifier of the account (sub), action, identifier of the notice, kind of change; no contents",
		},
		Retention: i18n{
			De: fmt.Sprintf("%d Jahre nach dem Eintrag, taggenau; die Datenbank verhindert jede Änderung und ein früheres Löschen. Löscht der Kern das Konto, bleibt sub bis dahin (Prüfpunkt R13)", retention.AuditYears),
			En: fmt.Sprintf("%d years after the entry, to the day; the database refuses any change and an earlier deletion. If the core erases the account, sub stays until then (Prüfpunkt R13)", retention.AuditYears),
		},
	},
	{
		ID: "role_directory", Storage: "memory", Subjects: i18n{De: "Inhaber von Rollen im Verein", En: "Holders of roles in the club"},
		LegalBasis: legitimateInterest, Recipients: i18n{De: "Niemand", En: "Nobody"}, RetentionDays: days(0),
		RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Prüfen, ob die Rolle für Benachrichtigungen im Verein besteht, beim Speichern der Vereinsdaten",
			En: "Checking that the role for notifications exists in the club when the club data are saved",
		},
		Categories: i18n{
			De: "Kennungen der Rollen; Namen und pseudonyme Kennungen der Inhaber kommen mit der Antwort des Kerns und werden sofort verworfen",
			En: "Identifiers of the roles; names and pseudonymous identifiers of the holders come with the answer of the core and are dropped at once",
		},
		Retention: i18n{De: "Nur für die Dauer der Anfrage", En: "Only for the duration of the request"},
	},
	{
		ID: "donors", Storage: "donors", Subjects: donors, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: []struct{}{},
		Purpose: announced(i18n{
			De: "Spender erfassen, um Zuwendungen zuzuordnen und zu bestätigen",
			En: "Entering donors to assign and confirm donations",
		}),
		Categories: i18n{
			De: "Mitglieder: Pseudonym; Externe: Name, Anschrift (verschlüsselt), Prüfwert für den Dubletten-Hinweis",
			En: "Members: pseudonym; external donors: name, address (encrypted), check value for the duplicate hint",
		},
		Retention: i18n{
			De: fmt.Sprintf("Externe ohne Zuwendung %d Jahr ab Erfassung, taggenau; mit Zuwendungen bis zum spätesten Fristende ihrer Zuwendungen (Prüfpunkt R13)", retention.DonorYears),
			En: fmt.Sprintf("External donors without donations %d year from entry, to the day; with donations until the latest end of the periods of their donations (Prüfpunkt R13)", retention.DonorYears),
		},
	},
	{
		ID: "donations", Storage: "donations", Subjects: donors, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: []struct{}{},
		Purpose: announced(i18n{
			De: "Aufzeichnung der Zuwendungen (§ 50 Abs. 7 EStDV)",
			En: "Records of donations (§ 50 Abs. 7 EStDV)",
		}),
		Categories: i18n{
			De: "Spender, Tag des Eingangs, Betrag oder Wert, Art, Zweckbindung",
			En: "Donor, day received, amount or value, kind, earmark",
		},
		Retention: i18n{
			De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach dem Eingang liegt; eine bestätigte Zuwendung so lange wie das Doppel ihrer Bestätigung, wenn das länger ist (Prüfpunkt R13)", retention.DonationYears),
			En: fmt.Sprintf("Until December 31st of the year %d years after receipt; a confirmed donation as long as the copy of its receipt if that is longer (Prüfpunkt R13)", retention.DonationYears),
		},
	},
	{
		ID: "receipts", Storage: "receipts", Subjects: donors, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: []struct{}{},
		Purpose: announced(i18n{
			De: "Doppel der ausgestellten Zuwendungsbestätigungen aufbewahren (§ 50 Abs. 7 EStDV)",
			En: "Keeping copies of the donation receipts issued (§ 50 Abs. 7 EStDV)",
		}),
		Categories: i18n{
			De: "Nummer, Name und Anschrift des Spenders, Beträge, Tage, Bescheid (verschlüsselt)",
			En: "Number, name and address of the donor, amounts, days, notice (encrypted)",
		},
		Retention: i18n{
			De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach der Ausstellung liegt, auch nach Löschung des Spenders (Art. 17 Abs. 3 lit. b DSGVO; Entscheidung E3, Prüfpunkt R13)", retention.ReceiptYears),
			En: fmt.Sprintf("Until December 31st of the year %d years after issue, also after the erasure of the donor (Art. 17(3)(b) GDPR; decision E3, Prüfpunkt R13)", retention.ReceiptYears),
		},
	},
	{
		ID: "simple_proofs", Storage: "simple_proofs", Subjects: donors, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: []struct{}{},
		Purpose: announced(i18n{
			De: "Doppel des vereinfachten Zuwendungsnachweises bis 300 € aufbewahren (§ 50 Abs. 4 EStDV)",
			En: "Keeping copies of the simplified proof of donation up to 300 € (§ 50 Abs. 4 EStDV)",
		}),
		Categories: i18n{
			De: "Name des Spenders, Betrag, Tag, Zweck (verschlüsselt)",
			En: "Name of the donor, amount, day, purpose (encrypted)",
		},
		Retention: i18n{
			De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach der Ausstellung liegt (Entscheidung E3, Prüfpunkt R13)", retention.ReceiptYears),
			En: fmt.Sprintf("Until December 31st of the year %d years after issue (decision E3, Prüfpunkt R13)", retention.ReceiptYears),
		},
	},
}
