package api

import (
	"fmt"

	"github.com/vereinos/vereinos/modules/spenden/internal/retention"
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
		De: "Beim Start prüft das Modul, ob der Datenschlüssel des Kerns (aus core.key) derselbe ist wie beim ersten Start. Anschriften externer Spender, die Angaben zu Sachspenden und die Doppel der Zuwendungsbestätigungen samt Name und Anschrift des Empfängers verschlüsselt es mit AES-256-GCM, gebunden an ihre Zeile. Die Schlüssel sind aus dem Datenschlüssel abgeleitet und liegen nicht im Volume oder Backup des Moduls; ohne sie lassen sich weder Anschriften noch Doppel öffnen noch der Prüfwert für den Dubletten-Hinweis nachrechnen. Bestätigungen stellt das Modul deshalb erst aus, wenn die Einrichtung ein Kern-Backup mit core.key bestätigt hat. Gegen einen übernommenen Server schützt das nicht.",
		En: "At the start the module checks that the data key of the core (from core.key) is the one of its first start. It encrypts addresses of external donors, the details of gifts in kind and the copies of donation receipts with name and address of the recipient with AES-256-GCM, bound to their row. The keys are derived from the data key and lie neither in the volume nor in the backup of the module; without them neither addresses nor copies can be opened nor the check value of the duplicate hint be recomputed. The module therefore issues receipts only once the setup has confirmed a backup of the core with core.key. It does not protect against a server taken over.",
	},
	{
		De: "Jedes Doppel trägt den SHA-256 seines Inhalts und den der vorigen Bestätigung desselben Jahres (Hash-Kette); die Datenbank verhindert jede Änderung und ein Löschen vor Ablauf der Frist. Eine fehlende oder veränderte Bestätigung fällt bei der Prüfung der Kette auf.",
		En: "Every copy carries the SHA-256 of its content and that of the receipt before it in the same year (hash chain); the database refuses any change and a deletion before the end of the period. A missing or changed receipt shows when the chain is checked.",
	},
	{
		De: "Das Modul speichert keine Steuer-ID, keine E-Mail-Adressen, keine Geburtsdaten und keine Namen von Mitgliedern, von Mitgliedern nur das Pseudonym. Das Funktionsverzeichnis des Kerns liest es nur, um die Funktion für Benachrichtigungen zu prüfen, und behält nichts davon. Namen und Mitgliedsnummern aus dem Mitgliederregister hält es höchstens 15 Minuten im Arbeitsspeicher.",
		En: "The module stores no tax ID, no e-mail addresses, no dates of birth and no names of members, of members only the pseudonym. It reads the role directory of the core only to check the role for notifications and keeps nothing of it. It keeps names and member numbers from the member register in memory for at most 15 minutes.",
	},
	{
		De: "Das Prüfprotokoll enthält keine Inhalte (keine Namen, Anschriften, Beträge); die Datenbank verhindert jede Änderung daran und ein Löschen vor Ablauf der Frist.",
		En: "The audit log holds no contents (no names, addresses, amounts); the database refuses any change to it and a deletion before the end of its period.",
	},
}

var (
	accounts = i18n{
		De: "Zugänge mit dem Recht spenden.einrichten (Kassenwartin, Vorstand)",
		En: "Accounts with the right spenden.einrichten (treasurer, board)",
	}
	managers = i18n{
		De: "Zugänge mit dem Recht spenden.verwalten (Kassenwartin)",
		En: "Accounts with the right spenden.verwalten (treasurer)",
	}
	staff = i18n{
		De: "Zugänge mit den Rechten spenden.einrichten, spenden.verwalten oder spenden.bestaetigen (Kassenwartin, Vorstand)",
		En: "Accounts with the rights spenden.einrichten, spenden.verwalten or spenden.bestaetigen (treasurer, board)",
	}
	readers = i18n{
		De: "Zugänge mit dem Recht spenden.lesen im Verein (Kassenwartin, Vorstand, Kassenprüfung); Auskunft über /vos/export",
		En: "Accounts with the right spenden.lesen in the club (treasurer, board, auditors); access requests through /vos/export",
	}
	// noReaders is for data that no route of the module shows: who saved,
	// entered, imported or issued something, and the audit log.
	noReaders = i18n{
		De: "Im Verein niemand über das Modul; Auskunft über /vos/export",
		En: "Nobody in the club through the module; access requests through /vos/export",
	}
	readersAndOffice = i18n{
		De: readers.De + "; das Finanzamt auf Anforderung",
		En: readers.En + "; the tax office on request",
	}
	legalObligation = i18n{
		De: "Art. 6 Abs. 1 lit. c DSGVO mit § 50 EStDV (Zuwendungsbestätigung, Aufzeichnung und Aufbewahrung)",
		En: "Art. 6(1)(c) GDPR with § 50 EStDV (donation receipt, records and keeping them)",
	}
	bookkeeping = i18n{
		De: "Art. 6 Abs. 1 lit. c DSGVO mit § 63 Abs. 3 AO (ordnungsgemäße Aufzeichnung der Einnahmen und Ausgaben)",
		En: "Art. 6(1)(c) GDPR with § 63(3) AO (proper records of income and expenditure)",
	}
	legitimateInterest = i18n{
		De: "Art. 6 Abs. 1 lit. f DSGVO (berechtigtes Interesse des Vereins an nachvollziehbarer Kassenführung)",
		En: "Art. 6(1)(f) GDPR (legitimate interest of the club in traceable bookkeeping)",
	}
	donors = i18n{
		De: "Spenderinnen und Spender (Mitglieder und Externe)",
		En: "Donors (members and external)",
	}
)

func days(n int) *int { return &n }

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
		ID: "settings_updated_by", Storage: "settings", Subjects: accounts, LegalBasis: legitimateInterest, Recipients: noReaders,
		RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Nachvollziehen, welcher Zugang die Vereinsdaten zuletzt gespeichert hat",
			En: "Tracing which account saved the club data last",
		},
		Categories: i18n{De: "Pseudonyme Kennung des Zugangs (sub), Zeitpunkt", En: "Pseudonymous identifier of the account (sub), time"},
		Retention: i18n{
			De: "Bis ein anderer Zugang die Vereinsdaten speichert oder der Kern den Zugang löscht (/vos/erase, Art. 17 DSGVO)",
			En: "Until another account saves the club data or the core erases the account (/vos/erase, Art. 17 GDPR)",
		},
	},
	{
		ID: "exemptions_created_by", Storage: "exemptions", Subjects: accounts, LegalBasis: legitimateInterest, Recipients: noReaders,
		RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Nachvollziehen, welcher Zugang einen Bescheid des Finanzamts (Freistellungsbescheid, Anlage zum Körperschaftsteuerbescheid, Feststellung nach § 60a AO) eingetragen hat",
			En: "Tracing which account entered a notice of the tax office (exemption notice, annex to the corporate tax notice, finding under § 60a AO)",
		},
		Categories: i18n{De: "Pseudonyme Kennung des Zugangs (sub)", En: "Pseudonymous identifier of the account (sub)"},
		Retention: i18n{
			De: "Bis der Bescheid gelöscht wird oder der Kern den Zugang löscht (/vos/erase, Art. 17 DSGVO)",
			En: "Until the notice is deleted or the core erases the account (/vos/erase, Art. 17 GDPR)",
		},
	},
	{
		ID: "audit", Storage: "audit", Subjects: staff, LegalBasis: legitimateInterest, Recipients: noReaders,
		RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Prüfprotokoll: wer wann Bescheide, Spender und Zuwendungen eingetragen, geändert, storniert oder gelöscht, die volle Anschrift eines Spenders angesehen, Anschriften von Mitgliedern beim Kern abgerufen, Bestätigungen und vereinfachte Nachweise ausgestellt, gedruckt oder widerrufen, Nummern nach einer Wiederherstellung bestätigt und die Vereinsdaten gespeichert hat (Kassenprüfung), welches Mitglied wann die Abschrift einer eigenen Bestätigung abgerufen hat und wann der Kern den Hinweis „Bestätigung liegt bereit“ übernommen hat",
			En: "Audit log: who entered, changed, cancelled or deleted notices, donors and donations, viewed the full address of a donor, read addresses of members from the core, issued, printed or revoked receipts and simplified proofs, confirmed the numbers after a restore and saved the club data, and when (audit of the books), which member viewed the copy of their own receipt, and when, and when the core took the notice \"receipt ready\"",
		},
		Categories: i18n{
			De: "Zeitpunkt, pseudonyme Kennung des Zugangs (sub), Aktion, Kennung des Bescheids, Spenders, der Zuwendung, Bestätigung oder des Nachweises, Art der Änderung, bei Abrufen von Anschriften deren Anzahl; keine Inhalte",
			En: "Time, pseudonymous identifier of the account (sub), action, identifier of the notice, donor, donation, receipt or proof, kind of change, for reads of addresses their number; no contents",
		},
		Retention: i18n{
			De: fmt.Sprintf("%d Jahre nach dem Eintrag, taggenau; die Datenbank verhindert jede Änderung und ein früheres Löschen. Löscht der Kern den Zugang, bleibt sub bis dahin (Prüfpunkt R13)", retention.AuditYears),
			En: fmt.Sprintf("%d years after the entry, to the day; the database refuses any change and an earlier deletion. If the core erases the account, sub stays until then (Prüfpunkt R13)", retention.AuditYears),
		},
	},
	{
		ID: "role_directory", Storage: "memory", Subjects: i18n{De: "Inhaber von Funktionen im Verein", En: "Holders of roles in the club"},
		LegalBasis: legitimateInterest, Recipients: i18n{De: "Niemand", En: "Nobody"}, RetentionDays: days(0),
		RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Prüfen, ob die Funktion für Benachrichtigungen im Verein besteht, beim Speichern der Vereinsdaten",
			En: "Checking that the role for notifications exists in the club when the club data are saved",
		},
		Categories: i18n{
			De: "Kennungen der Funktionen; Namen und pseudonyme Kennungen der Inhaber kommen mit der Antwort des Kerns und werden sofort verworfen",
			En: "Identifiers of the roles; names and pseudonymous identifiers of the holders come with the answer of the core and are dropped at once",
		},
		Retention: i18n{De: "Nur für die Dauer der Anfrage", En: "Only for the duration of the request"},
	},
	{
		ID: "donors", Storage: "donors", Subjects: donors, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Spender erfassen, um Zuwendungen zuzuordnen und zu bestätigen",
			En: "Entering donors to assign and confirm donations",
		},
		Categories: i18n{
			De: "Mitglieder: nur Pseudonym; Externe: Name im Klartext, Anschrift (Straße, Postleitzahl, Ort, Land) verschlüsselt, Prüfwert für den Dubletten-Hinweis; Sperrvermerk",
			En: "Members: pseudonym only; external donors: name in plain text, address (street, postcode, city, country) encrypted, check value for the duplicate hint; restriction mark",
		},
		Retention: i18n{
			De: fmt.Sprintf("Spender ohne Zuwendung %d Jahr ab Erfassung, taggenau; mit Zuwendungen bis zum spätesten Fristende ihrer Zuwendungen (Prüfpunkt R13). Löscht der Kern ein Mitglied mit Zuwendungen, wird es bis dahin gesperrt (Art. 18 DSGVO, Art. 17 Abs. 3 lit. b DSGVO)", retention.DonorYears),
			En: fmt.Sprintf("Donors without donations %d year from entry, to the day; with donations until the latest end of the periods of their donations (Prüfpunkt R13). If the core erases a member with donations, it is restricted until then (Art. 18 GDPR, Art. 17(3)(b) GDPR)", retention.DonorYears),
		},
	},
	{
		ID: "donations", Storage: "donations", Subjects: donors, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Aufzeichnung der Zuwendungen (§ 50 Abs. 7 EStDV)",
			En: "Records of donations (§ 50 Abs. 7 EStDV)",
		},
		Categories: i18n{
			De: "Spender, Tag des Eingangs, Betrag, Zahlungsweg, Zweckbindung, Antworten zu Gegenleistung und Pflichtzahlung, Storno mit Grund",
			En: "Donor, day received, amount, payment method, earmark, answers on consideration and obligatory payment, cancellation with reason",
		},
		Retention: i18n{
			De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach dem Eingang liegt; eine bestätigte Zuwendung so lange wie das Doppel ihrer Bestätigung, wenn das länger ist (Prüfpunkt R13)", retention.DonationYears),
			En: fmt.Sprintf("Until December 31st of the year %d years after receipt; a confirmed donation as long as the copy of its receipt if that is longer (Prüfpunkt R13)", retention.DonationYears),
		},
	},
	{
		ID: "in_kind_details", Storage: "in_kind_details", Subjects: donors, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Aufzeichnung der Grundlagen für den Wert einer Sachspende (§ 50 Abs. 7 EStDV) und ihre Bestätigung nach dem Muster für Sachzuwendungen",
			En: "Records of the basis of the value of a gift in kind (§ 50 Abs. 7 EStDV) and its receipt after the form for gifts in kind",
		},
		Categories: i18n{
			De: "Bezeichnung, Alter, Zustand und Notiz zur Wertermittlung verschlüsselt (können Rückschlüsse auf die Person erlauben, etwa auf Gesundheit); Herkunft (Privat- oder Betriebsvermögen), Besitz unter einem Jahr, Kaufpreis, Grundlage der Wertermittlung, ob Unterlagen vorliegen, Bestätigung „keine Zeit oder Nutzung“ im Klartext",
			En: "Description, age, condition and note on the valuation encrypted (may allow conclusions about the person, e.g. on health); origin (private or business assets), held for less than a year, purchase price, basis of the valuation, whether documents are at hand, confirmation \"no time or use\" in plain text",
		},
		Retention: i18n{
			De: fmt.Sprintf("Wie ihre Zuwendung: bis zum 31.12. des Jahres, das %d Jahre nach dem Eingang liegt; bestätigt so lange wie das Doppel der Bestätigung, wenn das länger ist (Prüfpunkt R13)", retention.DonationYears),
			En: fmt.Sprintf("As its donation: until December 31st of the year %d years after receipt; once confirmed as long as the copy of the receipt if that is longer (Prüfpunkt R13)", retention.DonationYears),
		},
	},
	{
		ID: "donors_created_by", Storage: "donors", Subjects: managers, LegalBasis: legitimateInterest, Recipients: noReaders,
		RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Nachvollziehen, welcher Zugang einen Spender erfasst hat",
			En: "Tracing which account entered a donor",
		},
		Categories: i18n{De: "Pseudonyme Kennung des Zugangs (sub)", En: "Pseudonymous identifier of the account (sub)"},
		Retention: i18n{
			De: "So lange wie der Spender, oder bis der Kern den Zugang löscht (/vos/erase, Art. 17 DSGVO)",
			En: "As long as the donor, or until the core erases the account (/vos/erase, Art. 17 GDPR)",
		},
	},
	{
		ID: "donations_created_by", Storage: "donations", Subjects: managers, LegalBasis: legitimateInterest, Recipients: noReaders,
		RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Nachvollziehen, welcher Zugang eine Zuwendung oder ein Storno erfasst hat",
			En: "Tracing which account entered a donation or a cancellation",
		},
		Categories: i18n{De: "Pseudonyme Kennung des Zugangs (sub)", En: "Pseudonymous identifier of the account (sub)"},
		Retention: i18n{
			De: "So lange wie die Zuwendung, oder bis der Kern den Zugang löscht (/vos/erase, Art. 17 DSGVO)",
			En: "As long as the donation, or until the core erases the account (/vos/erase, Art. 17 GDPR)",
		},
	},
	{
		ID: "imports", Storage: "imports", Subjects: managers, LegalBasis: legitimateInterest, Recipients: noReaders,
		RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Doppelimport verhindern: dieselbe CSV-Datei nicht zweimal übernehmen; nachvollziehen, welcher Zugang wann Zuwendungen importiert hat",
			En: "Preventing a double import: not taking the same CSV file twice; tracing which account imported donations and when",
		},
		Categories: i18n{
			De: "Prüfsumme (SHA-256) der Datei, Anzahl der Zeilen, pseudonyme Kennung des Zugangs (sub), Zeitpunkt; die Datei selbst wird nicht gespeichert",
			En: "Checksum (SHA-256) of the file, number of rows, pseudonymous identifier of the account (sub), time; the file itself is not stored",
		},
		Retention: i18n{
			De: "Solange Zuwendungen des Imports bestehen; die Kennung des Zugangs bis der Kern den Zugang löscht (/vos/erase, Art. 17 DSGVO)",
			En: "As long as donations of the import exist; the identifier of the account until the core erases the account (/vos/erase, Art. 17 GDPR)",
		},
	},
	{
		ID: "member_register", Storage: "memory", Subjects: i18n{De: "Mitglieder des Vereins", En: "Members of the club"},
		LegalBasis: legitimateInterest, Recipients: managers, RetentionDays: days(0),
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Prüfen, ob ein Pseudonym zu einem Mitglied gehört, Namen und Mitgliedsnummer zur Auswahl als Spender anzeigen, den Zugang einer Sitzung seinem Mitglied zuordnen (Auskunft an das Mitglied über eigene Zuwendungen, „Meine Spenden“) und prüfen, ob ein Mitglied einen Zugang hat (Hinweis per E-Mail)",
			En: "Checking that a pseudonym belongs to a member, showing names and member number for choosing a donor, matching the account of a session to its member (information to the member about their own donations, \"My donations\") and checking that a member has an account (notice by mail)",
		},
		Categories: i18n{
			De: "Pseudonym, Vor- und Familienname, Mitgliedsnummer, pseudonyme Kennung des Zugangs (sub); Ein- und Austritt werden beim Lesen verworfen",
			En: "Pseudonym, given and family name, member number, pseudonymous identifier of the account (sub); joining and leaving are dropped while reading",
		},
		Retention: i18n{
			De: "Nur im Arbeitsspeicher, höchstens 15 Minuten nach der letzten Antwort des Kerns; nie in der Datenbank oder im Log",
			En: "In memory only, at most 15 minutes after the last answer of the core; never in the database or the log",
		},
	},
	{
		ID: "receipts", Storage: "receipts", Subjects: donors, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Doppel der ausgestellten Zuwendungsbestätigungen aufbewahren (§ 50 Abs. 7 EStDV)",
			En: "Keeping copies of the donation receipts issued (§ 50 Abs. 7 EStDV)",
		},
		Categories: i18n{
			De: "Doppel: die ausgestellte Seite mit Name und Anschrift des Empfängers, Betrag, Tag der Zuwendungen und Bescheid (verschlüsselt); Nummer, Art, Spender, Betrag, Tag der Ausstellung, Zuwendungen der Bestätigung, Herkunft der Anschrift, Widerruf mit Grund, Ersatzbezug, Zeitpunkte der Ausgabe (receipt_prints) und Hash-Kette im Klartext",
			En: "Copy: the page issued with name and address of the recipient, amount, days of the donations and notice (encrypted); number, kind, donor, amount, day of issue, donations of the receipt, source of the address, revocation with reason, replacement, times of output (receipt_prints) and hash chain in plain text",
		},
		Retention: i18n{
			De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach der Ausstellung liegt, auch nach Löschung des Spenders (Art. 17 Abs. 3 lit. b DSGVO; Entscheidung E3, Prüfpunkt R13)", retention.ReceiptYears),
			En: fmt.Sprintf("Until December 31st of the year %d years after issue, also after the erasure of the donor (Art. 17(3)(b) GDPR; decision E3, Prüfpunkt R13)", retention.ReceiptYears),
		},
	},
	{
		ID: "receipts_issued_by", Storage: "receipts", Subjects: i18n{De: "Zugänge mit dem Recht spenden.bestaetigen (Kassenwartin)", En: "Accounts with the right spenden.bestaetigen (treasurer)"},
		LegalBasis: legitimateInterest, Recipients: noReaders, RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Nachvollziehen, welcher Zugang eine Bestätigung ausgestellt und nach einer Wiederherstellung die nächsten Nummern festgelegt hat (number_floors)",
			En: "Tracing which account issued a receipt and set the next numbers after a restore (number_floors)",
		},
		Categories: i18n{De: "Pseudonyme Kennung des Zugangs (sub), Zeitpunkt", En: "Pseudonymous identifier of the account (sub), time"},
		Retention: i18n{
			De: "So lange wie die Bestätigung bzw. die Nummern ihres Jahres, oder bis der Kern den Zugang löscht (/vos/erase, Art. 17 DSGVO)",
			En: "As long as the receipt or the numbers of its year, or until the core erases the account (/vos/erase, Art. 17 GDPR)",
		},
	},
	{
		ID: "simple_proofs", Storage: "simple_proofs", Subjects: donors, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Vereinfachter Nachweis: Doppel des Belegs zum vereinfachten Zuwendungsnachweis bis 300 € aufbewahren (§ 50 Abs. 4 EStDV)",
			En: "Simplified proof: keeping copies of the receipt of the simplified proof of donation up to 300 € (§ 50 Abs. 4 EStDV)",
		},
		Categories: i18n{
			De: "Doppel: Name des Spenders, Betrag, Tag der Zuwendung und Bescheid (verschlüsselt); Zuwendung, Tag der Ausstellung und Prüfwert im Klartext; pseudonyme Kennung des ausstellenden Zugangs (sub)",
			En: "Copy: name of the donor, amount, day of the donation and notice (encrypted); donation, day of issue and check value in plain text; pseudonymous identifier of the issuing account (sub)",
		},
		Retention: i18n{
			De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach der Ausstellung liegt, auch nach Löschung des Spenders (Art. 17 Abs. 3 lit. b DSGVO; Entscheidung E3, Prüfpunkt R13); die Kennung des Zugangs bis der Kern den Zugang löscht", retention.ReceiptYears),
			En: fmt.Sprintf("Until December 31st of the year %d years after issue, also after the erasure of the donor (Art. 17(3)(b) GDPR; decision E3, Prüfpunkt R13); the identifier of the account until the core erases the account", retention.ReceiptYears),
		},
	},
	{
		ID: "receipt_mails", Storage: "receipt_mails", Subjects: i18n{De: "Mitglieder des Vereins mit Zugang, die gespendet haben", En: "Members of the club with an account who donated"},
		LegalBasis: i18n{
			De: "Art. 6 Abs. 1 lit. b DSGVO (Zuwendungsverhältnis, Bestätigung nach § 50 EStDV); der Verein schaltet den Hinweis ein",
			En: "Art. 6(1)(b) GDPR (relationship of the donation, receipt under § 50 EStDV); the club switches the notice on",
		},
		Recipients: i18n{
			De: "Der Kern (core.mail.send), der die Mail über das Postfach des Vereins an die Adresse des Zugangs schickt; das Modul kennt die Adresse nicht",
			En: "The core (core.mail.send), which sends the mail over the club's mailbox to the address of the account; the module does not know the address",
		},
		RecipientCategories: []string{"core"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Hinweis an das Mitglied, dass eine Bestätigung bereitliegt (E-Mail ohne Betrag, Nummer und Namen, mit Link auf „Meine Spenden“)",
			En: "Telling the member that a receipt is ready (mail without amount, number and name, with a link to \"My donations\")",
		},
		Categories: i18n{
			De: "Bezug auf die Bestätigung, Stand des Versands (wartet, übergeben, gescheitert, übersprungen) mit Grund, Kennung der Nachricht beim Kern, Anzahl der Versuche, Zeitpunkte; das Pseudonym nur beim Aufruf des Kerns, nie gespeichert oder im Log",
			En: "Reference to the receipt, state of sending (waiting, handed over, failed, skipped) with reason, identifier of the message at the core, number of tries, times; the pseudonym only in the call of the core, never stored or logged",
		},
		Retention: i18n{
			De: fmt.Sprintf("Wie die Bestätigung: bis zum 31.12. des Jahres, das %d Jahre nach der Ausstellung liegt; löscht der Kern das Mitglied, sofort", retention.ReceiptYears),
			En: fmt.Sprintf("As the receipt: until December 31st of the year %d years after issue; at once if the core erases the member", retention.ReceiptYears),
		},
	},
	{
		ID: "ledger_feed", Storage: "ledger_feed", Subjects: donors, LegalBasis: bookkeeping,
		Recipients: i18n{
			De: "Die Vereinskasse (Modul finanzen) über den Kern (core.ledger.read), dort Zugänge mit Rechten in finanzen",
			En: "The club's cash book (module finanzen) through the core (core.ledger.read), there accounts with rights in finanzen",
		},
		RecipientCategories: []string{"internal", "core"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Buchungsvorschläge für das Kassenbuch: Tagessummen der Geldspenden und Rückzahlungen, damit sie nicht ein zweites Mal eingetippt werden",
			En: "Booking suggestions for the cash book: day totals of money donations and refunds, so they are not typed in a second time",
		},
		Categories: i18n{
			De: "Tag, Art (ohne Zweckbindung oder zweckgebunden, Spende oder Rückzahlung), Zahlungsweg, Summe und Anzahl, mit jeder Änderung als neue Revision; kein Spender, kein Pseudonym, keine Kennung einer Zuwendung, kein Zweck. Bei nur einer Spende am Tag und Zahlungsweg ist die Summe deren Betrag; aus aufeinanderfolgenden Revisionen eines Tages ergeben sich die Beträge einzeln erfasster und stornierter Spenden. Alle Einträge sind daher pseudonyme personenbezogene Daten",
			En: "Day, kind (unrestricted or earmarked, donation or refund), payment method, total and number, with every change as a new revision; no donor, no pseudonym, no identifier of a donation, no purpose. With only one donation on a day and payment method the total is its amount; consecutive revisions of a day show the amounts of donations entered or cancelled one by one. All entries are therefore pseudonymous personal data",
		},
		Retention: i18n{
			De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach dem Tag des Eintrags liegt; die Datenbank verhindert jede Änderung und ein früheres Löschen. Die Vereinskasse hält ihre eigene Kopie nach ihrer Frist", retention.DonationYears),
			En: fmt.Sprintf("Until December 31st of the year %d years after the day of the entry; the database refuses any change and an earlier deletion. The cash book keeps its own copy for its own period", retention.DonationYears),
		},
	},
	{
		ID: "member_address", Storage: "memory", Subjects: i18n{De: "Mitglieder des Vereins, die gespendet haben", En: "Members of the club who donated"},
		LegalBasis: legalObligation, Recipients: i18n{De: "Zugänge mit dem Recht spenden.bestaetigen (Kassenwartin)", En: "Accounts with the right spenden.bestaetigen (treasurer)"},
		RetentionDays: days(0), RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Anschrift eines Mitglieds aus dem Kern (core.register.address) für seine Zuwendungsbestätigung",
			En: "Address of a member from the core (core.register.address) for its donation receipt",
		},
		Categories: i18n{
			De: "Straße, Postleitzahl, Ort, Land; abgerufen nur beim Ausstellen und in der Vorschau, in Blöcken von höchstens 100 Mitgliedern",
			En: "Street, postcode, city, country; read only when issuing and in the preview, in batches of at most 100 members",
		},
		Retention: i18n{
			De: "Nur für die Dauer der Anfrage; danach nur im verschlüsselten Doppel der Bestätigung (siehe receipts), nie am Spender, in einem Zwischenspeicher oder im Log",
			En: "Only for the duration of the request; afterwards only in the encrypted copy of the receipt (see receipts), never at the donor, in a cache or in the log",
		},
	},
}
