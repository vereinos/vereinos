package api

import (
	"fmt"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// The contribution of the module to the record of processing activities
// (Art. 30 GDPR), in vos-records.v2. docs/datenschutz/finanzen.md says the
// same in German; a test keeps both in step. Periods come from package
// retention, so a change after Prüfpunkt R1 is one constant there.

// recordAuditLog is the record of audit_log; /vos/erase names it in
// retained.
const recordAuditLog = "audit_log"

// recordDrafts is the record of drafts.
const recordDrafts = "drafts"

// recordEntries is the record of entries with their lines; /vos/erase
// names it in retained.
const recordEntries = "entries"

// recordSubCash is the record of sub_cash_roles.
const recordSubCash = "sub_cash_roles"

// recordCountReminders is the record of count_reminders (F3a-ii): no
// person, listed so the period of the table is on record.
const recordCountReminders = "count_reminders"

// recordCashCounts is the record of cash_counts; /vos/erase names it in
// retained.
const recordCashCounts = "cash_counts"

// recordYearClosings is the record of year_closings; /vos/erase names it
// in retained.
const recordYearClosings = "year_closings"

// recordYearReopenings is the record of year_reopenings; /vos/erase
// names it in retained when the subject made or confirmed a request that
// took effect.
const recordYearReopenings = "year_reopenings"

// recordCarryCorrections is the record of carry_corrections (F4a-iii);
// /vos/erase names it in retained.
const recordCarryCorrections = "carry_corrections"

// recordAudits and recordAuditSignatures are the records of the audit
// note (Prüfvermerk) and its signatures; /vos/erase names both in
// retained when the subject signed.
const (
	recordAudits          = "audits"
	recordAuditSignatures = "audit_signatures"
)

// recordAuditReconciliations is the record of audit_reconciliations
// (F8-iv-b): no person, listed so purpose and period of the table are on
// record.
const recordAuditReconciliations = "audit_reconciliations"

// recordBudgets is the record of budgets with budget_lines (F5-i);
// /vos/erase names it in retained when the subject created or adopted an
// adopted version.
const recordBudgets = "budgets"

// recordReserves and recordReserveMoves are the records of the reserves
// (F6-i); /vos/erase names reserve_moves in retained when the subject
// recorded a move.
const (
	recordReserves     = "reserves"
	recordReserveMoves = "reserve_moves"
)

// recordApprovals is the record of approvals (F4d); /vos/erase names it
// in retained when the subject requested or confirmed an approval that
// took effect.
const recordApprovals = "approvals"

// recordLedgerInbox and recordLedgerSources are the records of the
// ledger inbox (F8-i), recordLedgerInboxDecidedBy who decided a proposal
// (F8-ii), recordLedgerSourcesDisconnected who disconnected a source
// (F8-ii-d); /vos/erase names recordLedgerInboxDecidedBy in retained when
// the subject booked or matched a proposal still kept.
const (
	recordLedgerInbox               = "ledger_inbox"
	recordLedgerSources             = "ledger_sources_connected_by"
	recordLedgerInboxDecidedBy      = "ledger_inbox_decided_by"
	recordLedgerSourcesDisconnected = "ledger_sources_disconnected_by"
)

// recordImports is the record of imports (F1c) and of the file of an
// import in memory; /vos/erase names it in retained when the subject
// took an import over.
const (
	recordImports    = "imports"
	recordImportFile = "import_file"
)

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
		De: "Buchungsvorschläge anderer Module holt das Modul nur über den Kern (core.ledger.read), nie direkt bei der Quelle; es prüft jede Seite selbst gegen den Vertrag vos-ledger.v1, begrenzt Größe und Zeit, gibt Texte der Quelle nur als Text aus und schreibt keine Inhalte ins Log.",
		En: "The module fetches booking suggestions of other modules over the core only (core.ledger.read), never at the source; it checks every page itself against the contract vos-ledger.v1, bounds size and time, hands texts of the source out as text only and logs no contents.",
	},
	{
		De: "Das Modul läuft ohne Internetzugang (egress: false) und erreicht nur den Kern über den Rückweg.",
		En: "The module runs without internet access (egress: false) and reaches only the core over the back channel.",
	},
	{
		De: "Das Prüfprotokoll (audit_log) enthält keine Texte, Beträge und Namen; die Datenbank verhindert jede Änderung daran und ein Löschen vor Ablauf der Frist (Trigger).",
		En: "The audit log (audit_log) holds no texts, amounts or names; the database refuses any change to it and a deletion before the end of its period (triggers).",
	},
	{
		De: "Beim Start prüft das Modul, ob der Datenschlüssel des Kerns (aus core.key) derselbe ist wie beim ersten Start. Sobald es Felder aus Kontoauszügen erhebt (ab F7a), verschlüsselt es sie mit einem daraus abgeleiteten Schlüssel, der nicht im Volume oder Backup des Moduls liegt. Gegen einen übernommenen Server schützt das nicht.",
		En: "At the start the module checks that the data key of the core (from core.key) is the one of its first start. Once it collects fields of bank statements (from F7a), it encrypts them with a key derived from it that lies neither in the volume nor in the backup of the module. It does not protect against a server taken over.",
	},
	{
		De: "Einmal im Monat schickt das Modul der Funktion für Benachrichtigungen je Geschäftsjahr die Anzahl der Buchungen und den Kopf der Hash-Kette (Monatsanker, ohne Personen). So liegt ein Stand der Kette außerhalb der Datenbank; der Kern bewahrt die Benachrichtigung 90 Tage auf.",
		En: "Once a month the module sends the notification role, per fiscal year, the number of entries and the head of the hash chain (monthly anchor, without persons). So a state of the chain lies outside the database; the core keeps the notification for 90 days.",
	},
	{
		De: "Nach dem Zurückspielen eines Backups sperrt das Modul das Buchen, bis ein Zugang mit finanzen.abschliessen die nächsten Belegnummern bestätigt; ein täglicher Fristlauf löscht Daten erst nach ihrer Frist.",
		En: "After a backup was restored the module locks booking until an account with finanzen.abschliessen confirms the next document numbers; a daily run deletes data only after their period.",
	},
	{
		De: "Das Modul speichert keine Namen, keine vollständige IBAN und keine Mitgliedsdaten. Das Funktionsverzeichnis des Kerns liest es, um Funktionen für Benachrichtigungen und Teilkassen zu prüfen und die Teilkassen einer Sitzung zu bestimmen (Inhaber höchstens 60 Sekunden im Arbeitsspeicher), die Abteilungen nur, um die Abteilung einer Kostenstelle zu prüfen und zur Auswahl anzubieten; es behält davon nur die Kennungen der gewählten Abteilung und der zugeordneten Funktionen.",
		En: "The module stores no names, no full IBAN and no member data. It reads the role directory of the core to check roles for notifications and sub cash boxes and to find the sub cash boxes of a session (holders at most 60 seconds in memory), the departments only to check and offer the department of a cost centre; of them it keeps only the identifiers of the chosen department and of the assigned roles.",
	},
}

var (
	setupAccounts = i18n{
		De: "Zugänge mit dem Recht finanzen.einrichten (Kassenwart)",
		En: "Accounts with the right finanzen.einrichten (treasurer)",
	}
	bookkeepers = i18n{
		De: "Zugänge mit den Rechten finanzen.buchen, finanzen.bestaetigen, finanzen.abschliessen oder finanzen.pruefen (Kassenwart, Vorstand, Kassenprüfung)",
		En: "Accounts with the rights finanzen.buchen, finanzen.bestaetigen, finanzen.abschliessen or finanzen.pruefen (treasurer, board, auditors)",
	}
	people = i18n{
		De: "Personen, die in Buchungstexten oder Kontoauszügen genannt sind (Mitglieder, Lieferanten, Spender)",
		En: "People named in booking texts or bank statements (members, suppliers, donors)",
	}
	readers = i18n{
		De: "Zugänge mit dem Recht finanzen.lesen im Verein (Kassenwart, Vorstand, Kassenprüfung); Auskunft über /vos/export",
		En: "Accounts with the right finanzen.lesen in the club (treasurer, board, auditors); access requests through /vos/export",
	}
	readersAndOffice = i18n{
		De: readers.De + "; das Finanzamt auf Anforderung; die Mitgliederversammlung erhält nur den Kassenbericht ohne Personen",
		En: readers.En + "; the tax office on request; the general meeting gets only the treasurer's report without persons",
	}
	legalObligation = i18n{
		De: "Art. 6 Abs. 1 lit. c DSGVO mit § 63 Abs. 3 und § 147 AO (Aufzeichnung und Aufbewahrung)",
		En: "Art. 6(1)(c) GDPR with § 63(3) and § 147 AO (records and keeping them)",
	}
	legitimateInterest = i18n{
		De: "Art. 6 Abs. 1 lit. f DSGVO (berechtigtes Interesse des Vereins an nachvollziehbarer Kassenführung)",
		En: "Art. 6(1)(f) GDPR (legitimate interest of the club in traceable bookkeeping)",
	}
	closers = i18n{
		De: "Zugänge mit dem Recht finanzen.abschliessen (Kassenwart)",
		En: "Accounts with the right finanzen.abschliessen (treasurer)",
	}
	reopeners = i18n{
		De: "Zugänge mit den Rechten finanzen.abschliessen oder finanzen.bestaetigen (Kassenwart, Vorstand)",
		En: "Accounts with the rights finanzen.abschliessen or finanzen.bestaetigen (treasurer, board)",
	}
	reopenBasis = i18n{
		De: "Art. 6 Abs. 1 lit. c DSGVO (Nachweis von Änderungen an der Aufzeichnung, § 146 Abs. 4, § 147 AO) und lit. f DSGVO (berechtigtes Interesse an nachvollziehbarer Kassenführung)",
		En: "Art. 6(1)(c) GDPR (proof of changes to the records, § 146(4), § 147 AO) and (f) GDPR (legitimate interest in traceable bookkeeping)",
	}
	approvers = i18n{
		De: "Zugänge mit den Rechten finanzen.buchen, finanzen.bestaetigen, finanzen.abschliessen, finanzen.einrichten oder finanzen.teilkasse, die eine Freigabe beantragen oder (mit finanzen.lesen) entscheiden (Kassenwart, Vorstand, Teilkassen)",
		En: "Accounts with the rights finanzen.buchen, finanzen.bestaetigen, finanzen.abschliessen, finanzen.einrichten or finanzen.teilkasse that request or (with finanzen.lesen) decide an approval (treasurer, board, sub cash boxes)",
	}
	approvalReaders = i18n{
		De: "Zugänge, die eine Freigabe entscheiden dürfen, jeweils mit finanzen.lesen: Storno finanzen.buchen oder finanzen.bestaetigen, Ausschalten des Vier-Augen-Prinzips finanzen.bestaetigen oder finanzen.einrichten, Jahresabschluss finanzen.abschliessen oder finanzen.bestaetigen, Öffnen und Schließen einer Kasse finanzen.bestaetigen oder finanzen.einrichten zusammen mit finanzen.buchen, Kontoänderung finanzen.bestaetigen oder finanzen.einrichten, Zählung mit Differenz finanzen.buchen oder finanzen.bestaetigen, Funktion für Benachrichtigungen finanzen.bestaetigen oder finanzen.einrichten; der beantragende Zugang (auch ohne finanzen.lesen, nur die eigenen Anträge); Teilkassen nur Freigaben auf ihren eigenen Konten; Auskunft über /vos/export",
		En: "Accounts that may decide an approval, each with finanzen.lesen: reversal finanzen.buchen or finanzen.bestaetigen, switching four eyes off finanzen.bestaetigen or finanzen.einrichten, closing a year finanzen.abschliessen or finanzen.bestaetigen, opening and closing a cash box finanzen.bestaetigen or finanzen.einrichten together with finanzen.buchen, a change of an account finanzen.bestaetigen or finanzen.einrichten, a count with a difference finanzen.buchen or finanzen.bestaetigen, the role for notifications finanzen.bestaetigen or finanzen.einrichten; the requesting account (also without finanzen.lesen, its own requests only); sub cash boxes only approvals on their own accounts; access requests through /vos/export",
	}
	auditors = i18n{
		De: "Zugänge mit dem Recht finanzen.pruefen (Kassenprüfung)",
		En: "Accounts with the right finanzen.pruefen (auditors)",
	}
	auditorsOnly = i18n{
		De: "Zugänge mit dem Recht finanzen.pruefen (Kassenprüfung); Auskunft über /vos/export",
		En: "Accounts with the right finanzen.pruefen (auditors); access requests through /vos/export",
	}
	bookers = i18n{
		De: "Zugänge mit dem Recht finanzen.buchen (Kassenwart)",
		En: "Accounts with the right finanzen.buchen (treasurer)",
	}
	draftBasis = i18n{
		De: "Art. 6 Abs. 1 lit. c DSGVO (zeitgerechte Aufzeichnung, § 146 Abs. 1 AO) und lit. f DSGVO (berechtigtes Interesse an vollständiger Erfassung)",
		En: "Art. 6(1)(c) GDPR (timely records, § 146(1) AO) and (f) GDPR (legitimate interest in complete records)",
	}
	pseudonym = i18n{De: "Pseudonyme Kennung des Zugangs (sub), Zeitpunkt", En: "Pseudonymous identifier of the account (sub), time"}
	// later marks a record of data the module does not hold yet.
	later = i18n{
		De: " (noch nicht erhoben; kommt mit einer späteren Version des Moduls)",
		En: " (not collected yet; comes with a later version of the module)",
	}
	recordPeriod = i18n{
		De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach dem Geschäftsjahr liegt (Entscheidung E4, Prüfpunkt R1-f)", retention.RecordYears),
		En: fmt.Sprintf("Until December 31st of the year %d years after the fiscal year (decision E4, Prüfpunkt R1-f)", retention.RecordYears),
	}
	none = []struct{}{}
)

func days(n int) *int { return &n }

// announced appends the note of later to a purpose.
func announced(purpose i18n) i18n {
	return i18n{De: purpose.De + later.De, En: purpose.En + later.En}
}

// erased is the period of a *_by_sub column.
func erased(until i18n) i18n {
	return i18n{
		De: until.De + " oder der Kern den Zugang löscht (/vos/erase, Art. 17 DSGVO; das Feld wird geleert)",
		En: until.En + " or the core erases the account (/vos/erase, Art. 17 GDPR; the field is cleared)",
	}
}

var processing = []record{
	{
		ID: "settings_updated_by", Storage: "settings", Subjects: setupAccounts, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none, Categories: pseudonym,
		Purpose:   i18n{De: "Nachvollziehen, welcher Zugang die Einstellungen zuletzt gespeichert hat", En: "Tracing which account saved the settings last"},
		Retention: erased(i18n{De: "Bis ein anderer Zugang die Einstellungen speichert", En: "Until another account saves the settings"}),
	},
	{
		ID: "fiscal_years_opened_by", Storage: "fiscal_years", Subjects: setupAccounts, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none, Categories: pseudonym,
		Purpose:   i18n{De: "Nachvollziehen, welcher Zugang ein Geschäftsjahr eröffnet hat", En: "Tracing which account opened a fiscal year"},
		Retention: erased(i18n{De: "So lange wie das Geschäftsjahr", En: "As long as the fiscal year"}),
	},
	{
		ID: "accounts_created_by", Storage: "accounts", Subjects: setupAccounts, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none, Categories: pseudonym,
		Purpose:   i18n{De: "Nachvollziehen, welcher Zugang ein Kassen- oder Bankkonto angelegt hat", En: "Tracing which account created a cash box or bank account"},
		Retention: erased(i18n{De: "So lange wie das Kassen- oder Bankkonto", En: "As long as the cash box or bank account"}),
	},
	{
		ID: "opening_balances_set_by", Storage: "opening_balances", Subjects: setupAccounts, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none, Categories: pseudonym,
		Purpose:   i18n{De: "Nachvollziehen, welcher Zugang einen Anfangsbestand gesetzt hat", En: "Tracing which account set an opening balance"},
		Retention: erased(i18n{De: "Bis ein anderer Zugang den Anfangsbestand setzt", En: "Until another account sets the opening balance"}),
	},
	{
		ID: "categories_created_by", Storage: "categories", Subjects: setupAccounts, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none, Categories: pseudonym,
		Purpose:   i18n{De: "Nachvollziehen, welcher Zugang eine Kategorie angelegt hat (auch über eine Vorlage)", En: "Tracing which account created a category (also through a template)"},
		Retention: erased(i18n{De: "So lange wie die Kategorie", En: "As long as the category"}),
	},
	{
		ID: "cost_centers_created_by", Storage: "cost_centers", Subjects: setupAccounts, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none, Categories: pseudonym,
		Purpose:   i18n{De: "Nachvollziehen, welcher Zugang eine Kostenstelle angelegt hat", En: "Tracing which account created a cost centre"},
		Retention: erased(i18n{De: "So lange wie die Kostenstelle", En: "As long as the cost centre"}),
	},
	{
		ID: recordAuditLog, Storage: "audit_log", Subjects: bookkeepers, LegalBasis: legitimateInterest, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Prüfprotokoll: wer wann Einstellungen, Geschäftsjahre, Konten, Anfangsbestände, Kategorien, Kostenstellen und Teilkassen geändert, wer gebucht, storniert oder eine Kasse gezählt wer eine Wiederherstellung bestätigt und wer einen Entwurf des Prüfvermerks angelegt, verworfen oder unterschrieben und wer den Stand der Abstimmung mit den Quellen festgehalten hat (ohne Urteil und Zahlen), wer das Wiederöffnen eines Jahres beantragt, bestätigt, abgelehnt oder zurückgezogen (ohne Grund) und wer einen Haushaltsplan angelegt, geändert, beschlossen oder verworfen hat (ohne Beträge und Fundstelle), wer eine Rücklage angelegt oder gelöscht, eine Zuführung, Auflösung oder einen Gegeneintrag eingetragen hat (ohne Beträge, Namen, Zweck, Fundstelle und Grund); dazu Fristlauf und Monatsanker (Kassenprüfung, Teil der Verfahrensdokumentation)",
			En: "Audit log: who changed settings, fiscal years, accounts, opening balances, categories, cost centres and sub cash boxes, who booked or reversed entries or counted a cash box who confirmed a restore and who opened, discarded or signed a draft of the audit note and who recorded the state of the reconciliation with the sources (without verdict and figures), who requested, confirmed, declined or withdrew reopening a year (without the reason) and who drew up, changed, adopted or discarded a budget (without amounts and reference), who created or deleted a reserve or recorded an allocation, a release or a reversal (without amounts, names, purpose, reference and reason), and when; also the purge run and the monthly anchor (audit of the books, part of the process documentation)",
		},
		Categories: i18n{
			De: "Zeitpunkt, pseudonyme Kennung des Zugangs (sub), Aktion, Kennung des Objekts, Art der Änderung; keine Texte, Beträge oder Namen",
			En: "Time, pseudonymous identifier of the account (sub), action, identifier of the object, kind of change; no texts, amounts or names",
		},
		Retention: i18n{
			De: fmt.Sprintf("%d Jahre nach dem Eintrag, taggenau; die Datenbank verhindert jede Änderung und ein früheres Löschen. Löscht der Kern den Zugang, bleibt sub bis dahin (Prüfpunkt R1-f)", retention.AuditYears),
			En: fmt.Sprintf("%d years after the entry, to the day; the database refuses any change and an earlier deletion. If the core erases the account, sub stays until then (Prüfpunkt R1-f)", retention.AuditYears),
		},
	},
	{
		ID: "role_directory", Storage: "memory", Subjects: i18n{De: "Inhaber von Funktionen im Verein", En: "Holders of roles in the club"},
		LegalBasis: legitimateInterest, Recipients: i18n{De: "Niemand", En: "Nobody"}, RetentionDays: days(0),
		RecipientCategories: []string{}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Prüfen, ob die Funktion für Benachrichtigungen oder eine Funktion einer Teilkasse im Verein besteht, beim Speichern; bestimmen, welche Teilkassen eine Sitzung mit finanzen.teilkasse führen darf",
			En: "Checking that the role for notifications or a role of a sub cash box exists in the club when it is saved; finding the sub cash boxes a session with finanzen.teilkasse may keep",
		},
		Categories: i18n{
			De: "Kennungen der Funktionen und pseudonyme Kennungen ihrer Inhaber (sub); die Namen der Funktionen werden sofort verworfen",
			En: "Identifiers of the roles and pseudonymous identifiers of their holders (sub); the names of the roles are dropped at once",
		},
		Retention: i18n{
			De: "Nur im Arbeitsspeicher: beim Prüfen für die Dauer der Anfrage, für Teilkassen höchstens 60 Sekunden; nie in der Datenbank oder im Log",
			En: "In memory only: for a check the duration of the request, for sub cash boxes at most 60 seconds; never in the database or the log",
		},
	},
	{
		ID: recordSubCash, Storage: "sub_cash_roles",
		Subjects:   i18n{De: "Keine Personen: Konten und Funktionen des Vereins", En: "No persons: accounts and roles of the club"},
		LegalBasis: legitimateInterest, Recipients: setupAccounts,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Teilkassen-Zuordnung: welche Funktionen des Kerns ein Konto mit finanzen.teilkasse führen dürfen (Rechteprüfung)",
			En: "Sub cash assignment: which roles of the core may keep an account with finanzen.teilkasse (access control)",
		},
		Categories: i18n{
			De: "Kennung des Kontos und Kennung der Funktion; keine Person, kein Inhaber",
			En: "Identifier of the account and identifier of the role; no person, no holder",
		},
		Retention: i18n{De: "Bis die Zuordnung aufgehoben wird", En: "Until the assignment is removed"},
	},
	{
		ID: recordCountReminders, Storage: "count_reminders",
		Subjects:   i18n{De: "Keine Personen: Konten des Vereins", En: "No persons: accounts of the club"},
		LegalBasis: legitimateInterest, Recipients: i18n{De: "Niemand; die Erinnerung selbst geht an die Funktion für Benachrichtigungen und die Funktionen der Teilkasse", En: "Nobody; the reminder itself goes to the notification role and the roles of the sub cash box"},
		RecipientCategories: []string{}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Kassenführung: sich merken, an welche Zählung der Kern schon erinnert hat, damit keine Erinnerung verloren geht oder doppelt kommt",
			En: "Keeping the cash: remembering which count the core was told to remind of, so that no reminder is lost or sent twice",
		},
		Categories: i18n{
			De: "Kennung des Kontos, Anlass, Tag und Zeitpunkt des Sendens; keine Personendaten, keine Beträge",
			En: "Identifier of the account, occasion, day and time of sending; no personal data, no amounts",
		},
		Retention: i18n{De: "1 Jahr nach dem Senden (täglicher Fristlauf)", En: "1 year after sending (daily run)"},
	},
	{
		ID: "department_directory", Storage: "memory",
		Subjects:   i18n{De: "Keine Personen: Abteilungen des Vereins", En: "No persons: departments of the club"},
		LegalBasis: legitimateInterest, Recipients: i18n{De: "Niemand", En: "Nobody"}, RetentionDays: days(0),
		RecipientCategories: []string{}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Prüfen, ob die Abteilung einer Kostenstelle im Verein besteht, beim Speichern einer Kostenstelle mit neuer Abteilung; die Abteilungen zur Auswahl anbieten, wenn jemand mit finanzen.einrichten eine Kostenstelle bearbeitet",
			En: "Checking that the department of a cost centre exists in the club when a cost centre with a new department is saved; offering the departments to choose from when someone with finanzen.einrichten edits a cost centre",
		},
		Categories: i18n{
			De: "Kennungen und Namen der Abteilungen; die Namen gehen nur in der Antwort an die Oberfläche, Schlüssel und Beitragsarten werden sofort verworfen",
			En: "Identifiers and names of the departments; the names only pass on in the answer to the UI, keys and fee types are dropped at once",
		},
		Retention: i18n{De: "Nur für die Dauer der Anfrage", En: "Only for the duration of the request"},
	},
	{
		ID: recordEntries, Storage: "entries", Subjects: people, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Kassenbuch: Aufzeichnung der Einnahmen und Ausgaben je Bereich als Einnahmen-Überschuss-Rechnung, mit Positionen (entry_lines), Belegnummer, Storno und Hash-Kette",
			En: "Cash book: records of income and expenses per tax area as a cash-basis accounting, with lines (entry_lines), document number, reversals and hash chain",
		},
		Categories: i18n{
			De: "Betrag, Tag, Buchungstext (kann Namen enthalten), Positionen mit Bereich, Kategorie und Kostenstelle, Belegnummer, buchender Zugang (sub); löscht der Kern den Zugang, bleibt sub als Teil der Aufzeichnung",
			En: "Amount, day, booking text (may contain names), lines with tax area, category and cost centre, document number, booking account (sub); if the core erases the account, sub stays as part of the record",
		},
		Retention: recordPeriod,
	},
	{
		ID: recordImports, Storage: "imports", Subjects: bookers, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Import des Altbestands aus einer CSV-Datei: nachweisen, welcher Zugang wann welche Datei in welches Jahr übernommen hat, und dieselbe Datei im selben Jahr kein zweites Mal buchen (lit. c und f)",
			En: "Import of old records from a CSV file: proving which account took which file over into which year and when, and not booking the same file twice in the same year (lit. c and f)",
		},
		Categories: i18n{
			De: "SHA-256 der Datei, Jahr, Anzahl der Zeilen, Buchungen und übersprungenen Zeilen, Zeitpunkt, importierender Zugang (sub); keine Datei, keine Texte, keine Beträge; löscht der Kern den Zugang, bleibt sub wie an den Buchungen",
			En: "SHA-256 of the file, year, number of rows, entries and skipped rows, time, importing account (sub); no file, no texts, no amounts; if the core erases the account, sub stays as on the entries",
		},
		Retention: i18n{
			De: recordPeriod.De + "; gelöscht erst, wenn keine Buchung mehr auf den Import verweist",
			En: recordPeriod.En + "; deleted only once no entry refers to the import",
		},
	},
	{
		ID: recordImportFile, Storage: "memory", Subjects: people, LegalBasis: legalObligation, Recipients: bookers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none, RetentionDays: days(0),
		Purpose: i18n{
			De: "Vorschau und Übernahme eines Imports: die Datei lesen, zuordnen und prüfen; Buchungstexte werden Buchungen mit deren Zweck und Frist",
			En: "Preview and taking over of an import: reading, mapping and checking the file; booking texts become entries with their purpose and period",
		},
		Categories: i18n{
			De: "Inhalt der CSV-Datei (Buchungstexte können Namen enthalten, Beträge, Tage, Konten, Kategorien, alte Belegnummern); nur im Arbeitsspeicher, keine Temp-Datei; die Vorschau geht nur an die importierende Person, nie ins Log oder Prüfprotokoll",
			En: "Content of the CSV file (booking texts may contain names, amounts, days, accounts, categories, old document numbers); in memory only, no temporary file; the preview goes only to the importing person, never into the log or the audit log",
		},
		Retention: i18n{De: "Nur für die Dauer der Anfrage", En: "Only for the duration of the request"},
	},
	{
		ID: recordCashCounts, Storage: "cash_counts", Subjects: bookers, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Kassenzählung mit Zählprotokoll: Tageslosung der offenen Ladenkasse oder Kassendifferenz einer Barkasse mit Einzelaufzeichnung ermitteln und nachweisen (§ 146 Abs. 1 AO)",
			En: "Cash count with its count record: working out and proving the takings of an open till or the difference of a cash box with single records (§ 146(1) AO)",
		},
		Categories: i18n{
			De: "Tag, Stückelung, gezählter Betrag, Soll und Differenz, Begründung (Freitext, ohne Namen), Verweis auf die Buchung, zählender Zugang (sub); löscht der Kern den Zugang, bleibt sub als Teil der Aufzeichnung",
			En: "Day, denominations, counted amount, book balance and difference, reason (free text, without names), link to the entry, counting account (sub); if the core erases the account, sub stays as part of the record",
		},
		Retention: recordPeriod,
	},
	{
		ID: recordYearClosings, Storage: "year_closings", Subjects: closers, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Jahresabschluss: Nachweis der Kassenführung, welcher Zugang ein Geschäftsjahr wann abgeschlossen hat, mit Kettenkopf, Anzahl der Buchungen und Zählungen, Endbeständen und Bankbestätigungen",
			En: "Closing of the year: proof of the bookkeeping, which account closed a fiscal year when, with the head of the chain, the number of entries and counts, closing balances and bank confirmations",
		},
		Categories: i18n{
			De: "Pseudonyme Kennung des abschließenden Zugangs (sub), Zeitpunkt; Beträge des Vereins ohne Personen; löscht der Kern den Zugang, bleibt sub als Teil der Aufzeichnung",
			En: "Pseudonymous identifier of the closing account (sub), time; amounts of the club without persons; if the core erases the account, sub stays as part of the record",
		},
		Retention: recordPeriod,
	},
	{
		ID: recordCarryCorrections, Storage: "carry_corrections", Subjects: closers, LegalBasis: legalObligation, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Übertragskorrektur beim Jahresabschluss: Nachweis, warum und von wem der Anfangsbestand einer Kasse im Folgejahr mit einer gekennzeichneten Buchung am 1.1. an den Endbestand angeglichen wurde",
			En: "Carry correction at the closing of a year: proof of why and by whom the opening balance of a cash box in the next year was aligned with the closing balance by a marked entry on January 1st",
		},
		Categories: i18n{
			De: "Abgeschlossenes Jahr, Konto, Buchung, bisheriger Anfangsbestand und Übertrag, Grund (Freitext, kann Namen enthalten; die Oberfläche bittet, keine zu nennen), abschließender Zugang (sub), Zeitpunkt; löscht der Kern den Zugang, bleibt sub als Teil der Aufzeichnung",
			En: "Closed year, account, entry, former opening balance and carried balance, reason (free text, may contain names; the UI asks not to name any), closing account (sub), time; if the core erases the account, sub stays as part of the record",
		},
		Retention: i18n{
			De: recordPeriod.De + ", gerechnet ab dem Folgejahr wie die Buchung",
			En: recordPeriod.En + ", counted from the next year like the entry",
		},
	},
	{
		ID: recordYearReopenings, Storage: "year_reopenings", Subjects: reopeners, LegalBasis: reopenBasis, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Wiederöffnen eines abgeschlossenen Geschäftsjahres: Nachweis, wer es mit welchem Grund beantragt und wer es als zweite Person bestätigt, abgelehnt oder zurückgezogen hat",
			En: "Reopening a closed fiscal year: proof of who requested it with which reason and who confirmed, declined or withdrew it as the second person",
		},
		Categories: i18n{
			De: "Pseudonyme Kennungen des beantragenden und des entscheidenden Zugangs (sub), Zeitpunkte, Zustand, Grund (Freitext, kann Namen enthalten); löscht der Kern den Zugang, bleibt sub nur bei bestätigten Anträgen",
			En: "Pseudonymous identifiers of the requesting and the deciding account (sub), times, state, reason (free text, may contain names); if the core erases the account, sub stays only on confirmed requests",
		},
		Retention: i18n{
			De: recordPeriod.De + fmt.Sprintf(" für bestätigte Anträge; abgelehnte, zurückgezogene und verfallene %d Jahr nach der Entscheidung, taggenau", retention.ReopenYears),
			En: recordPeriod.En + fmt.Sprintf(" for confirmed requests; declined, withdrawn and expired ones %d year after the decision, to the day", retention.ReopenYears),
		},
	},
	{
		ID: recordAudits, Storage: "audits", Subjects: auditors, LegalBasis: legitimateInterest, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Prüfvermerk: Nachweis der Kassenprüfung gegenüber der Mitgliederversammlung, mit Abschluss, Kettenkopf, Ergebnis, Feststellungen und Empfehlung zur Entlastung",
			En: "Audit note: proof of the audit of the books to the general meeting, with closing, chain head, result, findings and recommendation on discharge",
		},
		Categories: i18n{
			De: "Namen der Prüfer, wie sie sie beim Unterschreiben eingegeben haben, Zeitpunkte, besessene Rechte im Modul; Feststellungen (Freitext, kann Namen enthalten); keine Kennung eines Zugangs",
			En: "Names of the auditors as they typed them when signing, times, rights held in the module; findings (free text, may contain names); no identifier of an account",
		},
		Retention: recordPeriod,
	},
	{
		ID: recordAuditSignatures, Storage: "audit_signatures", Subjects: auditors, LegalBasis: legitimateInterest, Recipients: auditorsOnly,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Prüfvermerk: Unterschrift jedes Prüfers am Entwurf, damit jeder selbst unterschreibt und niemand zweimal",
			En: "Audit note: the signature of every auditor on the draft, so that each signs in person and nobody twice",
		},
		Categories: i18n{
			De: "Pseudonyme Kennung des Zugangs (sub), eingegebener Name, Zeitpunkt, besessene Rechte im Modul; löscht der Kern den Zugang, bleiben sub und Name als Teil des Nachweises",
			En: "Pseudonymous identifier of the account (sub), typed name, time, rights held in the module; if the core erases the account, sub and name stay as part of the proof",
		},
		Retention: recordPeriod,
	},
	{
		ID: recordBudgets, Storage: "budgets", Subjects: closers, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Haushaltsplan: Nachweis des Haushaltsbeschlusses gegenüber der Mitgliederversammlung und den Kassenprüfern, mit Planwerten je Kategorie, Bereich und Richtung, Versionen und Beschluss (Vereinsdokumentation, keine Aufzeichnung nach § 147 AO)",
			En: "Budget: proof of the budget decision to the general meeting and the auditors, with planned amounts per category, tax area and direction, versions and decision (club records, no records under § 147 AO)",
		},
		Categories: i18n{
			De: "Pseudonyme Kennungen des anlegenden und des beschließenden Zugangs (sub), Zeitpunkte, Tag und Gremium des Beschlusses, Fundstelle (Freitext, kann Namen enthalten; die Dokumentation bittet, keine zu nennen); Planwerte des Vereins ohne Personen; löscht der Kern den Zugang, wird sub in Entwürfen geleert und bleibt in beschlossenen Versionen als Teil des Nachweises",
			En: "Pseudonymous identifiers of the creating and the adopting account (sub), times, day and body of the decision, reference (free text, may contain names; the docs ask not to name any); planned amounts of the club without persons; if the core erases the account, sub is cleared in drafts and stays in adopted versions as part of the proof",
		},
		Retention: i18n{
			De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach dem Planjahr liegt, für alle Versionen (entschieden am 2026-11-28); ein Entwurf bis zum Verwerfen, spätestens ebenso lange", retention.RecordYears),
			En: fmt.Sprintf("Until December 31st of the year %d years after the budget year, for every version (decided on 2026-11-28); a draft until it is discarded, at the latest as long", retention.RecordYears),
		},
	},
	{
		ID: recordReserves, Storage: "reserves", Subjects: closers, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Rücklagen nach § 62 AO: Nachweis, welche Rücklagen der Verein mit welcher Art und welchem Zweck gebildet hat, gegenüber Mitgliederversammlung, Kassenprüfern und Finanzamt (Vereinsdokumentation, keine Aufzeichnung nach § 147 AO)",
			En: "Reserves under § 62 AO: proof of the reserves the club formed, with kind and purpose, to the general meeting, the auditors and the tax office (club records, no records under § 147 AO)",
		},
		Categories: i18n{
			De: "Pseudonyme Kennung des anlegenden Zugangs (sub), Zeitpunkt; Art, Name und Zweck der Rücklage (Freitext, kann Namen enthalten; die Dokumentation bittet, keine zu nennen), geplantes Jahr; löscht der Kern den Zugang, wird sub geleert",
			En: "Pseudonymous identifier of the creating account (sub), time; kind, name and purpose of the reserve (free text, may contain names; the docs ask not to name any), planned year; if the core erases the account, sub is cleared",
		},
		Retention: i18n{
			De: fmt.Sprintf("Solange die Rücklage besteht, danach bis zum 31.12. des Jahres, das %d Jahre nach dem Jahr ihrer letzten Bewegung (ohne Bewegung: ihrer Anlage) liegt; ohne Bewegung bis zum Löschen, spätestens ebenso lange", retention.RecordYears),
			En: fmt.Sprintf("As long as the reserve is held, then until December 31st of the year %d years after the year of its last move (without moves: of its creation); without moves until it is deleted, at the latest as long", retention.RecordYears),
		},
	},
	{
		ID: recordReserveMoves, Storage: "reserve_moves", Subjects: closers, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Zuführungen und Auflösungen von Rücklagen mit Beschluss und Gegeneinträgen: Nachweis der Rücklagenbildung gegenüber Mitgliederversammlung, Kassenprüfern und Finanzamt (Vereinsdokumentation)",
			En: "Allocations to and releases from reserves with their decision and reversals: proof of the reserves to the general meeting, the auditors and the tax office (club records)",
		},
		Categories: i18n{
			De: "Pseudonyme Kennung des eintragenden Zugangs (sub), Zeitpunkt; Jahr, Art und Betrag (Zahlen des Vereins), Tag und Gremium des Beschlusses, Fundstelle und Grund eines Gegeneintrags (Freitexte, können Namen enthalten; die Dokumentation bittet, keine zu nennen); löscht der Kern den Zugang, bleibt sub als Teil des Nachweises; nach Ablauf der Frist der Bewegung leert der Fristlauf sub, solange die Rücklage noch besteht",
			En: "Pseudonymous identifier of the recording account (sub), time; year, kind and amount (figures of the club), day and body of the decision, reference and reason of a reversal (free texts, may contain names; the docs ask not to name any); if the core erases the account, sub stays as part of the proof; once the period of the move has passed, the purge run clears sub while the reserve is still held",
		},
		Retention: i18n{
			De: fmt.Sprintf("Mindestens bis zum 31.12. des Jahres der Bewegung + %d Jahre; mit ihrer Rücklage gelöscht, also solange die Rücklage besteht und bis zum Ende der Frist ihrer letzten Bewegung", retention.RecordYears),
			En: fmt.Sprintf("At least until December 31st of the year of the move + %d years; deleted with its reserve, so as long as the reserve is held and until the end of the period of its last move", retention.RecordYears),
		},
	},
	{
		ID: recordAuditReconciliations, Storage: "audit_reconciliations",
		Subjects:   i18n{De: "Keine Personen: Zahlen des Vereins und seiner Module", En: "No persons: figures of the club and its modules"},
		LegalBasis: legitimateInterest, Recipients: auditorsOnly, RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Kassenprüfung: Nachweis, wie Kasse und Quellen des Eingangskorbs zum Zeitpunkt der Prüfung zusammenpassten (Abschnitt des Prüfberichts)",
			En: "Audit of the books: proof of how the cash book and the sources of the ledger inbox matched at the time of the audit (section of the audit report)",
		},
		Categories: i18n{
			De: "Jahr, Abschluss, Zeitpunkte der Abstimmung und des Festhaltens, Urteil; je Quelle Modul, Name, Stichtag, Zustand und Anzahl und Summen je Gruppe; keine Kennungen von Einträgen, keine Personendaten, kein Zugang (wer festgehalten hat, steht nur im Prüfprotokoll)",
			En: "Year, closing, times of the reconciliation and of recording it, verdict; per source module, name, cutoff, state and count and sums per group; no IDs of entries, no personal data, no account (who recorded it stands in the audit log only)",
		},
		Retention: recordPeriod,
	},
	{
		ID: "audit_drafts", Storage: "audit_drafts", Subjects: auditors, LegalBasis: legitimateInterest, Recipients: auditorsOnly,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Entwurf des Prüfvermerks: Stand der Prüfseite, Stichprobe und Ergebnis, bis alle Prüfer unterschrieben haben",
			En: "Draft of the audit note: state of the audit page, sample and result, until every auditor has signed",
		},
		Categories: i18n{
			De: "Pseudonyme Kennung des anlegenden Zugangs (sub), Zeitpunkt; Feststellungen (Freitext, kann Namen enthalten); Stand der Prüfseite mit Begründungen von Stornos und Kassendifferenzen",
			En: "Pseudonymous identifier of the creating account (sub), time; findings (free text, may contain names); state of the audit page with the reasons of reversals and cash differences",
		},
		Retention: erased(recordPeriod),
	},
	{
		ID: recordLedgerInbox, Storage: "ledger_inbox", Subjects: people, LegalBasis: legalObligation, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Vorschlag und Herkunftsnachweis einer Buchung: Buchungsvorschläge der Nebenbücher (Beiträge, Spenden, Ehrenamt), über den Kern abgeholt, prüfen und buchen",
			En: "Proposal and proof of origin of an entry: booking suggestions of the subsidiary ledgers (fees, donations, volunteering), fetched over the core, to check and book",
		},
		Categories: i18n{
			De: "Einzelposten ohne Namen (pseudonym, nur mit dem Nebenbuch einer Person zuzuordnen): Kennung und Revision der Quelle, Art, Tag, Richtung, Betrag, Hinweise zu Konto, Bereich und Kategorie, Vorlagentext, Anzahl, SEPA-Kennungen der Sammelbuchung und Schlüssel der Bankzeile, Belegbezug der Quelle; Zustand mit Grund, gebuchte oder verknüpfte Buchung, Zeitpunkt der Entscheidung, abweichende Fassung bei einem Konflikt und Zeitpunkt seiner Entscheidung (der entscheidende Zugang unter ledger_inbox_decided_by)",
			En: "Items without names (pseudonymous, linkable to a person only with the subsidiary ledger): identifier and revision of the source, kind, day, direction, amount, hints for account, area and category, template text, count, SEPA identifiers of the batch and key of the bank line, document reference of the source; state with reason, entry booked or matched, time of the decision, differing version in a conflict and time of its decision (the deciding account under ledger_inbox_decided_by)",
		},
		Retention: i18n{
			De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach dem Jahr des Eintrags liegt (auch ersetzte Revisionen); ein ignorierter Eintrag (auch vor dem Stichtag) %d Jahr nach der Entscheidung, taggenau; gelöscht im täglichen Fristlauf", retention.RecordYears, retention.IgnoredYears),
			En: fmt.Sprintf("Until December 31st of the year %d years after the year of the item (superseded revisions too); an ignored one (also before the cutoff) %d year after the decision, to the day; deleted by the daily purge run", retention.RecordYears, retention.IgnoredYears),
		},
	},
	{
		ID: recordLedgerInboxDecidedBy, Storage: "ledger_inbox", Subjects: bookers, LegalBasis: reopenBasis, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none, Categories: pseudonym,
		Purpose: i18n{
			De: "Nachweis, welcher Zugang einen Vorschlag des Eingangskorbs gebucht, verknüpft oder ignoriert und welcher einen Konflikt entschieden hat (decided_by_sub, conflict_decided_by_sub)",
			En: "Proof of which account booked, matched or ignored a proposal of the ledger inbox and which decided a conflict (decided_by_sub, conflict_decided_by_sub)",
		},
		Retention: i18n{
			De: fmt.Sprintf("Wie der Vorschlag: gebucht oder verknüpft bis zum 31.12. des Jahres, das %d Jahre nach dem Jahr des Eintrags liegt, ignoriert %d Jahr nach der Entscheidung, taggenau; löscht der Kern den Zugang (/vos/erase), wird das Feld geleert, außer bei gebuchten und verknüpften Vorschlägen (Nachweis zur Buchung wie bei der Buchung selbst); beim Zurücknehmen eines Ignorierens und beim Lösen einer Verknüpfung wird das Feld sofort geleert, weil der Vorschlag wieder offen ist (wer zurückgenommen oder gelöst hat, steht nur im Prüfprotokoll)", retention.RecordYears, retention.IgnoredYears),
			En: fmt.Sprintf("As the proposal: booked or matched until December 31st of the year %d years after the year of the item, ignored %d year after the decision, to the day; if the core erases the account (/vos/erase), the field is cleared, except on booked and matched proposals (proof of the entry as with the entry itself); taking back an ignore or a link clears the field at once, as the proposal is open again (who took it back is in the audit log only)", retention.RecordYears, retention.IgnoredYears),
		},
	},
	{
		ID: recordLedgerSources, Storage: "ledger_sources", Subjects: bookers, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none, Categories: pseudonym,
		Purpose: i18n{
			De: "Nachvollziehen, welcher Zugang eine Quelle des Eingangskorbs angeschlossen hat; wer ihren Stichtag später geändert hat, steht nur im Prüfprotokoll",
			En: "Tracing which account connected a source of the ledger inbox; who changed its cutoff later is in the audit log only",
		},
		Retention: erased(i18n{De: "So lange wie die Quelle angeschlossen ist; schließt sie jemand wieder an, steht dort der neue Zugang",
			En: "As long as the source is connected; whoever connects it again replaces the account"}),
	},
	{
		ID: recordLedgerSourcesDisconnected, Storage: "ledger_sources", Subjects: bookers, LegalBasis: legitimateInterest, Recipients: readers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none, Categories: pseudonym,
		Purpose: i18n{
			De: "Nachvollziehen, welcher Zugang eine Quelle des Eingangskorbs getrennt hat (disconnected_by_sub, mit Zeitpunkt); die Oberfläche zeigt den Zugang nicht",
			En: "Tracing which account disconnected a source of the ledger inbox (disconnected_by_sub, with the time); the pages do not show the account",
		},
		Retention: erased(i18n{
			De: "So lange wie die Quelle getrennt ist; beim Wiederanschließen wird das Feld geleert, danach steht es nur im Prüfprotokoll (INBOX_SOURCE/DISCONNECTED)",
			En: "As long as the source stays disconnected; connecting it again clears the field, afterwards it is in the audit log only (INBOX_SOURCE/DISCONNECTED)",
		}),
	},
	{
		ID: "bank_lines", Storage: "bank_lines", Subjects: people, LegalBasis: legalObligation, Recipients: bookkeepers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none,
		Purpose: announced(i18n{De: "Kontoabgleich mit dem Kontoauszug", En: "Reconciliation with the bank statement"}),
		Categories: i18n{
			De: "Name des Gegenübers, Ende der IBAN, Verwendungszweck (verschlüsselt); Betrag und Tag",
			En: "Name of the counterparty, end of the IBAN, purpose (encrypted); amount and day",
		},
		Retention: i18n{
			De: fmt.Sprintf("Name, IBAN-Ende und Verwendungszweck %d Tage nach Erledigung, spätestens %d Monate nach dem Import geleert; Betrag und Tag wie die Buchung", retention.BankFieldsDays, retention.BankFieldsMonths),
			En: fmt.Sprintf("Name, end of the IBAN and purpose cleared %d days after settling, at the latest %d months after the import; amount and day as the entry", retention.BankFieldsDays, retention.BankFieldsMonths),
		},
	},
	{
		ID: recordApprovals, Storage: "approvals", Subjects: approvers, LegalBasis: legitimateInterest, Recipients: approvalReaders,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Vier-Augen-Kontrolle: Ist sie eingeschaltet, wirken ein Storno, das Ausschalten der Kontrolle, ein Jahresabschluss, das Öffnen und Schließen einer Kasse sowie das Anlegen, Deaktivieren, Reaktivieren, die Kassenart, die Teilkasse und der Anfangsbestand eines Kontos sowie eine Zählung einer Kasse mit Einzelaufzeichnung mit Differenz und eine Änderung der Funktion für Benachrichtigungen erst, wenn ein zweiter Zugang genau den beantragten Inhalt bestätigt; Nachweis, wer beantragt und wer bestätigt, abgelehnt oder zurückgezogen hat",
			En: "Four-eyes control: when it is on, a reversal, switching the control off, closing a year, opening or closing a cash box and creating, deactivating, reactivating, the cash mode, the sub cash box and the opening balance of an account and a count of a cash box with single entries with a difference and a change of the role for notifications take effect only when a second account confirms exactly the content requested; proof of who requested and who confirmed, declined or withdrew it",
		},
		Categories: i18n{
			De: "Pseudonyme Kennungen des beantragenden und des entscheidenden Zugangs (sub), Zeitpunkte, Zustand, Aktion, Kennung der Buchung, das Geschäftsjahr, das Kürzel oder die Kennung der Kasse, Inhalt mit SHA-256: beim Storno Tag und Grund, beim Jahresabschluss Prüfsumme der Prüfliste, Kontoauszugsbeträge der Bankkonten des Vereins und je Übertragskorrektur Konto, Bereich und Grund (Gründe sind Freitext und können Namen enthalten), beim Öffnen einer Kasse Kürzel, Name, Bereich, Quellkonto, Betrag und Tag, beim Schließen Kasse, Zielkonto, Tag, Kennung der letzten Zählung und Betrag, bei einer Kontoänderung Kürzel und Kennung des Kontos, Feld, Wert vorher und nachher (Kontoangaben, Kassenart, Anfangsbestand mit Jahr, beim Deaktivieren und Reaktivieren die Bestände, bei der Teilkasse Kennung und Name der Funktionen im Kern; Funktionsnamen sehen damit auch Zugänge mit finanzen.lesen und finanzen.bestaetigen), bei einer Zählung mit Differenz Kasse, Zähltag, Kassenart, Stückelung, gezählter Betrag, Stand laut Kassenbuch, Differenz, Kennung der letzten Zählung, Begründung (Freitext) und je Zeile Bereich, Kategorie, Kostenstelle und Betrag, bei der Funktion für Benachrichtigungen Kennung der Funktion vorher und nachher (Daten des Vereins ohne Personenbezug); löscht der Kern den Zugang, bleibt sub nur bei bestätigten Freigaben",
			En: "Pseudonymous identifiers of the requesting and the deciding account (sub), times, state, action, identifier of the entry, the fiscal year, the code or identifier of the cash box, content with SHA-256: for a reversal day and reason, for a closing the checksum of the checklist, the statement balances of the club's bank accounts and per carry correction account, area and reason (reasons are free text and may contain names), for opening a cash box code, name, area, source account, amount and day, for closing it cash box, target account, day, identifier of the last count and amount, for a change of an account its code and identifier, field, value before and after (account details, cash mode, opening balance with year, the balances when deactivating or reactivating, for the sub cash box identifier and name of the roles at the core; so accounts with finanzen.lesen and finanzen.bestaetigen see role names too), for a count with a difference cash box, day of the count, cash mode, denominations, counted amount, balance by the cash book, difference, identifier of the last count, reason (free text) and per line area, category, cost centre and amount, for the role for notifications the identifier of the role before and after (data of the club, not about a person); if the core erases the account, sub stays only on confirmed approvals",
		},
		Retention: i18n{
			De: fmt.Sprintf("%d Jahr nach der Anfrage, taggenau, auch für bestätigte; der dauerhafte Nachweis liegt im Prüfprotokoll, in der Buchung, im Konto, in der Zählung, im Nachweis der Schließung, im Jahresabschluss und in den Einstellungen", retention.ApprovalYears),
			En: fmt.Sprintf("%d year after the request, to the day, confirmed ones too; the lasting proof lies in the audit log, in the entry, in the account, in the count, in the record of the closing of a cash box, in the closing of the year and in the settings", retention.ApprovalYears),
		},
	},
	{
		ID: recordDrafts, Storage: "drafts", Subjects: people, LegalBasis: draftBasis, Recipients: bookers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: none,
		Purpose: i18n{
			De: "Entwürfe: Erfassung vor dem Buchen, damit Buchungen zeitgerecht und vollständig entstehen",
			En: "Drafts: entering before booking, so that entries are made in time and complete",
		},
		Categories: i18n{
			De: "Wie Buchungen (Buchungstext kann Namen enthalten, Beträge), erstellender Zugang (sub), Zeitpunkte",
			En: "As entries (the booking text may contain names, amounts), creating account (sub), times",
		},
		Retention: i18n{
			De: fmt.Sprintf("Barkasse bis zum Ende des Tages, sonst %d Tage nach dem Speichern; gelöscht beim Buchen, von Hand, im täglichen Fristlauf oder wenn der Kern den Zugang löscht (/vos/erase)", retention.DraftDays),
			En: fmt.Sprintf("Cash box until the end of the day, otherwise %d days after saving; deleted on booking, by hand, by the daily purge run or when the core erases the account (/vos/erase)", retention.DraftDays),
		},
	},
	{
		ID: "number_floors", Storage: "number_floors", Subjects: closers, LegalBasis: legitimateInterest, Recipients: readersAndOffice,
		RecipientCategories: []string{"internal", "authority"}, ThirdCountryTransfers: none, Categories: pseudonym,
		Purpose: i18n{
			De: "Untergrenzen der Belegnummern nach einer Wiederherstellung: nachvollziehen, welcher Zugang die nächsten Nummern bestätigt hat, und Lücken erklären",
			En: "Lower bounds of the document numbers after a restore: tracing which account confirmed the next numbers, and explaining gaps",
		},
		Retention: erased(recordPeriod),
	},
}
