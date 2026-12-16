package api

import (
	"fmt"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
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
	{
		De: "Die IBAN eines Mandats ist mit AES-256-GCM verschlüsselt; der Schlüssel ist aus dem Datenschlüssel des Kerns abgeleitet (aus core.key) und liegt nicht im Volume oder Backup des Moduls. Gegen einen übernommenen Server schützt das nicht.",
		En: "The IBAN of a mandate is encrypted with AES-256-GCM; the key is derived from the data key of the core (from core.key) and lies neither in the volume nor in the backup of the module. It does not protect against a server taken over.",
	},
	{
		De: "Die volle IBAN sehen nur Zugänge mit beitraege.einziehen, und jedes Anzeigen steht im Prüfprotokoll; sonst zeigt das Modul nur Land, Prüfziffer und die letzten vier Zeichen.",
		En: "Only accounts with beitraege.einziehen see the full IBAN, and every showing is in the audit log; otherwise the module shows only country, check digits and the last four characters.",
	},
	{
		De: "Die alte IBAN nach einer Kontoänderung und das Vereinskonto sind wie die IBAN verschlüsselt, je mit eigenen Zusatzdaten. Druckseiten (Mandatsformular, Auskunft) haben kein Skript und werden nicht zwischengespeichert; Namen der Mitglieder kommen dort nur aus dem Arbeitsspeicher.",
		En: "The old IBAN after a change of account and the account of the club are encrypted like the IBAN, each with additional data of its own. Pages to print (mandate form, report) have no script and are not cached; names of members come there from memory only.",
	},
}

var (
	members = i18n{
		De: "Mitglieder des Vereins (auch ohne Zugang)",
		En: "Members of the club (also without an account)",
	}
	accounts = i18n{
		De: "Zugänge mit dem Recht beitraege.verwalten (Kassenwartin, Kassenwart)",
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
		De: "Zugänge mit dem Recht beitraege.lesen im Verein (Kassenwartin, Vorstand); Auskunft über /vos/export",
		En: "Accounts with the right beitraege.lesen in the club (treasurer, board); access requests through /vos/export",
	}
	nobody = i18n{De: "Niemand", En: "Nobody"}

	legitimateInterest = i18n{
		De: "Art. 6 Abs. 1 lit. f DSGVO (berechtigtes Interesse des Vereins an nachvollziehbarer Kassenführung)",
		En: "Art. 6(1)(f) GDPR (legitimate interest of the club in traceable bookkeeping)",
	}
	// retainMandates states the rules of store.MandateRetainUntil and
	// store.MandateExpiresOn; the months come from store.MandateRetainMonths
	// (Prüfpunkt R6) and store.MandateExpiryMonths (Prüfpunkt R1).
	retainMandates = i18n{
		De: fmt.Sprintf("Solange das Mandat aktiv ist; nach seinem Ende bis %d Monate nach dem späteren Datum aus letztem Einzug und Ende "+
			"(Beispiel: beendet am 15.03.2027 ohne Einzug: bis 15.05.2028). Ein Mandat, das nie eingezogen wurde, kann die Kassenwartin "+
			"als Erfassungsfehler sofort löschen; löscht der Kern das letzte Mitglied, das darüber zahlt, wird es ohne Einzug in den letzten "+
			"%d Monaten gelöscht, sonst widerrufen und bis zum Fristende aufbewahrt. Ein Mandat ohne Einzug verfällt %d Monate nach dem "+
			"späteren Datum aus Unterschrift und letztem Einzug und endet am Tag danach", store.MandateRetainMonths, store.MandateRetainMonths,
			store.MandateExpiryMonths),
		En: fmt.Sprintf("While the mandate is active; after its end until %d months after the later of last collection and end "+
			"(example: ended on 2027-03-15 without collection: until 2028-05-15). A mandate never collected can be deleted by the treasurer "+
			"at once as entered by mistake; if the core erases the last member paying through it, it is deleted without a collection in the last "+
			"%d months, else revoked and kept until the end of the period. A mandate not collected expires %d months after the later of "+
			"signature and last collection and ends the day after", store.MandateRetainMonths, store.MandateRetainMonths, store.MandateExpiryMonths),
	}
	collectors = i18n{
		De: "Zugänge mit dem Recht beitraege.lesen im Verein (Kassenwartin, Vorstand) ohne volle IBAN; die volle IBAN nur Zugänge mit beitraege.einziehen; Auskunft über /vos/export",
		En: "Accounts with the right beitraege.lesen in the club (treasurer, board) without the full IBAN; the full IBAN only accounts with beitraege.einziehen; access requests through /vos/export",
	}

	membersAndWriters = i18n{
		De: members.De + "; Zugänge, die Posten und Zahlungen erfassen (Kassenwartin, Kassenwart)",
		En: members.En + "; accounts that enter charges and payments (treasurer)",
	}
	receipts = i18n{
		De: "Art. 6 Abs. 1 lit. c DSGVO mit § 147 AO (Aufbewahrung von Buchungsbelegen)",
		En: "Art. 6(1)(c) GDPR with § 147 AO (keeping accounting receipts)",
	}
	bookkeeping = i18n{
		De: "Art. 6 Abs. 1 lit. c DSGVO mit § 63 Abs. 3 und § 147 AO (ordnungsgemäße Aufzeichnung der Einnahmen und Ausgaben)",
		En: "Art. 6(1)(c) GDPR with § 63(3) and § 147 AO (proper records of income and expenditure)",
	}
	// retainCollections states store.RetainUntil of the day of
	// collection.
	retainCollections = i18n{
		De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach dem Ausführungsdatum liegt, auch nach Löschung eines Mitglieds oder Kontoinhabers "+
			"(Art. 17 Abs. 3 lit. b DSGVO); die Datenbank verhindert jede Änderung (außer am Zustand) und ein früheres Löschen. Löscht der Kern einen Zugang, werden seine Kennungen geleert", store.RetainYears),
		En: fmt.Sprintf("Until December 31st of the year %d years after the day of collection, also after the erasure of a member or account holder "+
			"(Art. 17(3)(b) GDPR); the database refuses any change (but to the state) and an earlier deletion. If the core erases an account, its identifiers are cleared", store.RetainYears),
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
			De: withMember.De + "; ist das gelöschte Mitglied Zahler anderer, werden bei ihnen nur die Verweise auf Zahler und Mandat geleert",
			En: withMember.En + "; if the erased member pays for others, only the references to payer and mandate at their rows are cleared",
		},
		Recipients: treasurers, RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Categories: i18n{
			De: "Pseudonym des Mitglieds, Pseudonym des zahlenden Mitglieds (oder selbst), Zahlweg (Lastschrift, Überweisung), Verweis auf das Mandat",
			En: "Pseudonym of the member, pseudonym of the paying member (or self), method (direct debit, transfer), reference to the mandate",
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
			De: "Pseudonyme Kennung des Zugangs (sub), der die Zeile zuletzt geändert hat",
			En: "Pseudonymous identifier of the account (sub) that last changed the row",
		},
		LegalBasis: legitimateInterest,
		Retention: i18n{
			De: "Bis zur nächsten Änderung der Zeile, mit der Zeile, oder bis der Kern den Zugang löscht (/vos/erase, Art. 17 DSGVO)",
			En: "Until the row changes again, with the row, or until the core erases the account (/vos/erase, Art. 17 GDPR)",
		},
	},
	{
		ID: "mandates", Storage: "mandates", Retention: retainMandates, Recipients: collectors,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Einzug der Beiträge per SEPA-Lastschrift: Mandat mit Kontoinhaber und IBAN, über das die Beiträge eines oder mehrerer Mitglieder eingezogen werden",
			En: "Collecting fees by SEPA direct debit: the mandate with account holder and IBAN through which the fees of one or more members are collected",
		},
		Subjects: i18n{
			De: "Mitglieder, deren Beiträge eingezogen werden; Kontoinhaber, auch ohne Mitgliedschaft (etwa Eltern)",
			En: "Members whose fees are collected; account holders, also without membership (such as parents)",
		},
		LegalBasis: i18n{
			De: "Art. 6 Abs. 1 lit. b DSGVO für Mitglieder (Mitgliedschaft, Beitragsordnung); Art. 6 Abs. 1 lit. f DSGVO für Kontoinhaber ohne Mitgliedschaft (berechtigtes Interesse am Einzug des Beitrags, den sie für ein Mitglied zahlen)",
			En: "Art. 6(1)(b) GDPR for members (membership, fee rules); Art. 6(1)(f) GDPR for account holders without membership (legitimate interest in collecting the fee they pay for a member)",
		},
		Categories: i18n{
			De: "Mandatsreferenz (ohne Namen), Name des Kontoinhabers, Pseudonym des Kontoinhabers, wenn er Mitglied ist, IBAN verschlüsselt, Pseudonym der IBAN (HMAC) zum Erkennen doppelter IBANs, Land, Prüfziffer und letzte vier Zeichen der IBAN, Datum der Unterschrift, Status, letzter Einzug, Ende; nach einer Kontoänderung die alte IBAN verschlüsselt bis zum nächsten Einzug, das Datum der Änderung und ob sie noch zu melden ist, nach einem Wechsel der Gläubiger-ID die alte ID; die Mitglieder, die darüber zahlen (über payers); bei vom Kern gelöschten Mitgliedern, deren Daten im Mandat bleiben, deren Pseudonym und ob sie Kontoinhaber waren (mandate_holds)",
			En: "Mandate reference (without names), name of the account holder, pseudonym of the account holder if a member, the IBAN encrypted, a pseudonym of the IBAN (HMAC) to notice the same IBAN twice, country, check digits and last four characters of the IBAN, day signed, status, last collection, end; after a change of account the old IBAN encrypted until the next collection, the day of the change and whether it is still to be reported, after a new creditor identifier the old one; the members paying through it (through payers); for members erased by the core whose data stays in the mandate, their pseudonym and whether they held the account (mandate_holds)",
		},
	},
	{
		ID: "mandates_by", Storage: "mandates", Subjects: accounts, LegalBasis: legitimateInterest, Recipients: treasurers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Nachvollziehbarkeit: wer ein Mandat angelegt und zuletzt geändert hat (Kassenprüfung)",
			En: "Accountability: who created a mandate and changed it last (audit of the books)",
		},
		Categories: i18n{
			De: "Pseudonyme Kennungen der Zugänge, die das Mandat angelegt (created_by_sub) und zuletzt geändert (updated_by_sub) haben",
			En: "Pseudonymous identifiers of the accounts that created the mandate (created_by_sub) and changed it last (updated_by_sub)",
		},
		Retention: i18n{
			De: "Mit dem Mandat, oder bis der Kern den Zugang löscht (/vos/erase, Art. 17 DSGVO)",
			En: "With the mandate, or until the core erases the account (/vos/erase, Art. 17 GDPR)",
		},
	},
	{
		ID: "prenotices", Storage: "prenotices", LegalBasis: i18n{
			De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft, Beitragsordnung) und lit. c DSGVO (Vorabankündigung nach den SEPA-Regeln); für Kontoinhaber ohne Mitgliedschaft lit. f",
			En: "Art. 6(1)(b) GDPR (membership, fee rules) and (c) (pre-notification under the SEPA rules); for account holders without membership (f)",
		},
		Retention: retainMandates, Recipients: collectors, RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Vorabankündigung: welche Beträge an welchen Tagen über ein Mandat eingezogen werden, wie sie dem Kontoinhaber angekündigt wurden (Fälligkeitsplan im Mandatsformular, Quelle FORM; Liste zum Einzugstag für den Serienbrief, Quelle LIST), und ob ein Einzugslauf angekündigt ist (Prüfung in der Vorschau)",
			En: "Pre-notification: which amounts are collected through a mandate on which days, as announced to the account holder (plan of due days on the mandate form, source FORM; list for the day of a collection for a serial letter, source LIST), and whether a collection was announced (check in the preview)",
		},
		Subjects: i18n{
			De: "Kontoinhaber von Mandaten, auch ohne Mitgliedschaft; Zugänge, die Formular oder Liste drucken",
			En: "Account holders of mandates, also without membership; accounts that print the form or the list",
		},
		Categories: i18n{
			De: "Mandat, Betrag, Fälligkeit, Art (Formular, Liste, E-Mail), Zeitpunkt, pseudonyme Kennung des Zugangs, der gedruckt hat (created_by_sub); keine Namen, keine IBAN",
			En: "Mandate, amount, due day, kind (form, list, email), time, pseudonymous identifier of the account that printed it (created_by_sub); no names, no IBAN",
		},
	},
	{
		ID: "creditor_by", Storage: "settings", Subjects: accounts, LegalBasis: legitimateInterest, Recipients: treasurers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Nachvollziehbarkeit: wer die Gläubiger-Daten des Vereins (Name, Anschrift, Gläubiger-ID, Vereinskonto) zuletzt geändert hat",
			En: "Accountability: who last changed the creditor data of the club (name, address, creditor identifier, account of the club)",
		},
		Categories: i18n{
			De: "Pseudonyme Kennung des Zugangs (creditor_changed_by_sub) und Zeitpunkt der Änderung",
			En: "Pseudonymous identifier of the account (creditor_changed_by_sub) and time of the change",
		},
		Retention: i18n{
			De: "Bis zur nächsten Änderung, oder bis der Kern den Zugang löscht (/vos/erase, Art. 17 DSGVO)",
			En: "Until the next change, or until the core erases the account (/vos/erase, Art. 17 GDPR)",
		},
	},
	{
		ID: "audit", Storage: "audit", Subjects: accounts, LegalBasis: legitimateInterest, Recipients: treasurers,
		RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Prüfprotokoll: wer wann die volle IBAN eines Mandats angezeigt oder gedruckt (Mandatsformular, Auskunft) und wer Mandate angelegt, zugeordnet, geändert, widerrufen, beendet oder gelöscht und wer die Gläubiger-Daten geändert hat; wer Einzugsläufe angelegt, ihren Zustand geändert, ihre Datei heruntergeladen, eine Gläubiger-Änderung oder die Prüfung nach einer Wiederherstellung bestätigt und wer eine Rücklastschrift gebucht hat (Kassenprüfung); Verfall durch das Modul",
			En: "Audit log: who showed or printed the full IBAN of a mandate (mandate form, report) and when, who created, assigned, changed, revoked, ended or deleted mandates and who changed the creditor data; who created collections, changed their state, downloaded their file, confirmed a change of the creditor data or the check after a restore and who booked a return (audit of the books); expiry by the module",
		},
		Categories: i18n{
			De: "Zeitpunkt, pseudonyme Kennung des Zugangs (sub), Aktion, Kennung des Mandats, Laufs oder Einzugspostens, Art der Änderung (bei einer Rücklastschrift der Grundcode als Wort); keine IBAN, keine Namen, keine Beträge",
			En: "Time, pseudonymous identifier of the account (sub), action, identifier of the mandate, collection or collection item, kind of change (for a return the reason code as a word); no IBAN, no names, no amounts",
		},
		Retention: i18n{
			De: fmt.Sprintf("%d Jahre nach dem Eintrag; die Datenbank verhindert jede Änderung und ein früheres Löschen. Löscht der Kern den Zugang, bleibt sub bis dahin (berechtigtes Interesse an der Kassenprüfung, Prüfpunkt R7)", store.AuditRetainYears),
			En: fmt.Sprintf("%d years after the entry; the database refuses any change and an earlier deletion. If the core erases the account, sub stays until then (legitimate interest in auditing the books, Prüfpunkt R7)", store.AuditRetainYears),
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
			De: "Pseudonyme, Vor- und Nachnamen und Mitgliedsnummern aller Mitglieder aus dem Mitgliederregister des Kerns (core.register.read), ohne Ein- und Austrittsdatum und Zugang",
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
			De: "Sollstellung: was ein Mitglied je Beitragsart und Zeitraum schuldet, mit Storno und Korrektur als eigene Belege; dazu die tatsächliche Bankgebühr einer Rücklastschrift als eigener Sollposten (Art return_fee), nie per Lastschrift eingezogen",
			En: "Charges: what a member owes per fee type and period, with cancellations and corrections as receipts of their own; and the actual bank fee of a return as a charge of its own (kind return_fee), never collected by direct debit",
		},
		Categories: i18n{
			De: "Pseudonym des Mitglieds, Beitragsart (bei einer Bankgebühr der Verweis auf den zurückgebuchten Einzugsposten), Abteilung, Zeitraum, Revision, Fälligkeit, Grundbetrag, Kopie der Ermäßigung, Betrag, Verweis auf den stornierten Posten, pseudonyme Kennung des Zugangs, der den Posten angelegt hat (created_by_sub), Zeitpunkt",
			En: "Pseudonym of the member, fee type (for a bank fee the reference to the returned collection item), department, period, revision, due day, base amount, copy of the reduction, amount, reference to the cancelled charge, pseudonymous identifier of the account that wrote it (created_by_sub), time",
		},
	},
	{
		ID: "payments", Storage: "payments", Subjects: membersAndWriters, LegalBasis: receipts, Retention: retainReceipts,
		Recipients: treasurers, RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Zahlungseingang von Hand (Überweisung, bar, sonstiges), Verrechnung und Erstattung zu einem Sollposten, Lastschrift eines gebuchten Laufs und ihre Rücklastschrift mit dem Grundcode der Bank (Folgen für Mandat und Wiedereinzug)",
			En: "Payments entered by hand (transfer, cash, other), offsets and refunds for a charge, the direct debit of a booked collection and its return with the reason code of the bank (consequences for mandate and recollection)",
		},
		Categories: i18n{
			De: "Sollposten (und damit Pseudonym des Mitglieds), Betrag, Zahltag, Zahlweg, Notiz (höchstens 200 Zeichen), bei Lastschrift und Rücklastschrift der Einzugsposten, bei Rücklastschrift der Grundcode der Bank (etwa AM04 „mangels Deckung“, verrät die finanzielle Lage; nie in Logs), pseudonyme Kennung des Zugangs, der die Zahlung erfasst hat (created_by_sub), Zeitpunkt",
			En: "Charge (and so the pseudonym of the member), amount, day paid, method, note (at most 200 characters), for a direct debit and its return the collection item, for a return the reason code of the bank (such as AM04 \"insufficient funds\", which reveals the financial situation; never in logs), pseudonymous identifier of the account that entered it (created_by_sub), time",
		},
	},
	{
		ID: "collections", Storage: "collections", LegalBasis: receipts, Retention: retainCollections,
		Recipients: treasurers, RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Einzugslauf per SEPA-Lastschrift: Beleg, wann wie viele Lastschriften mit welcher Summe eingezogen wurden, und Abgleich der Datei mit der Upload-Bestätigung der Bank",
			En: "Collection by SEPA direct debit: receipt of when how many direct debits with what sum were collected, and matching the file with the upload confirmation of the bank",
		},
		Subjects: i18n{
			De: "Zugänge, die Läufe anlegen oder ihren Zustand ändern (Kassenwartin, Kassenwart)",
			En: "Accounts that create collections or change their state (treasurer)",
		},
		Categories: i18n{
			De: "Ausführungsdatum, Anzahl, Summe, letzte vier Zeichen des Vereinskontos, Nachrichten-Kennung (MsgId), SHA-256 der Datei, Zustand, pseudonyme Kennungen der Zugänge, die den Lauf angelegt (created_by_sub) und seinen Zustand zuletzt geändert haben (state_by_sub), Zeitpunkte; nie die Datei selbst",
			En: "Day of collection, count, sum, last four characters of the account of the club, message ID (MsgId), SHA-256 of the file, state, pseudonymous identifiers of the accounts that created the collection (created_by_sub) and last changed its state (state_by_sub), times; never the file itself",
		},
	},
	{
		ID: "collection_items", Storage: "collection_items", LegalBasis: receipts, Retention: retainCollections,
		Recipients: collectors, RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Einzugsposten: Beleg, welche Sollposten über welches Mandat in einem Lauf eingezogen wurden, und Abgleich mit dem Kontoauszug",
			En: "Collection items: receipt of which charges were collected through which mandate in a collection, and matching with the bank statement",
		},
		Subjects: i18n{
			De: "Mitglieder, deren Beiträge eingezogen werden; Kontoinhaber, auch ohne Mitgliedschaft (etwa Eltern)",
			En: "Members whose fees are collected; account holders, also without membership (such as parents)",
		},
		Categories: i18n{
			De: "Mandat und Kopie der Mandatsreferenz, Kopie des Namens des Kontoinhabers, letzte vier Zeichen der IBAN, Betrag, End-to-End-Kennung, ob eine neue IBAN oder Gläubiger-ID gemeldet wurde (alte Gläubiger-ID, nie eine IBAN), die eingezogenen Sollposten mit Betrag (collection_item_charges)",
			En: "Mandate and copy of the mandate reference, copy of the name of the account holder, last four characters of the IBAN, amount, end-to-end ID, whether a new IBAN or creditor identifier was reported (old creditor identifier, never an IBAN), the charges collected with their amount (collection_item_charges)",
		},
	},
	{
		ID: "ledger_feed", Storage: "ledger_feed", LegalBasis: bookkeeping,
		Subjects: i18n{
			De: "Mitglieder, deren Beiträge eingezogen, zurückgebucht, gezahlt oder erstattet werden; Kontoinhaber, auch ohne Mitgliedschaft",
			En: "Members whose fees are collected, returned, paid or refunded; account holders, also without membership",
		},
		Recipients: i18n{
			De: "Die Vereinskasse (Modul finanzen) über den Kern (core.ledger.read), dort Zugänge mit Rechten in finanzen",
			En: "The club's cash book (module finanzen) through the core (core.ledger.read), there accounts with rights in finanzen",
		},
		RecipientCategories: []string{"internal", "core"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Buchungsvorschläge für das Kassenbuch, wie sie auf dem Kontoauszug stehen: gebuchte Einzugsläufe, Rücklastschriften und ihre Bankgebühren, Tagessummen der Zahlungen und Erstattungen, damit sie nicht ein zweites Mal eingetippt werden",
			En: "Booking suggestions for the cash book as the bank statement shows them: booked collections, returns and their bank fees, day totals of payments and refunds, so they are not typed in a second time",
		},
		Categories: i18n{
			De: "Art, Tag, Richtung, Betrag, Anzahl, Hinweise auf Konto, Bereich und Kategorie, fester Text; beim Lauf die Nachrichten-Kennung (MsgId), bei Rücklastschrift und Gebühr die End-to-End-Kennung des Einzugspostens; jede Änderung einer Tagessumme als neue Revision. " +
				"Kein Name, kein Pseudonym, keine IBAN, keine Mandatsreferenz, keine Abteilung, keine Beitragsart, kein Zeitraum, kein Rückgabegrund. " +
				"Trotzdem lassen sich einzelne Personen bestimmen: Mit dem Kontoauszug führt die End-to-End-Kennung einer Rücklastschrift zur Person und zeigt, dass ihr Beitrag zurückging; aus aufeinanderfolgenden Revisionen einer Tagessumme ergeben sich Betrag und Reihenfolge jeder einzeln erfassten Zahlung; ein Lauf mit wenigen Lastschriften zeigt Einzelbeträge. " +
				"Alle Einträge sind daher pseudonyme personenbezogene Daten",
			En: "Kind, day, direction, amount, number, hints on account, area and category, fixed text; for a collection the message ID (MsgId), for a return and its fee the end-to-end ID of the collection item; every change of a day total as a new revision. " +
				"No name, no pseudonym, no IBAN, no mandate reference, no department, no fee type, no period, no reason code. " +
				"Single persons can still be identified: with the bank statement the end-to-end ID of a return leads to the person and shows that their fee went back; consecutive revisions of a day total show the amount and order of every payment entered one by one; a collection with few debits shows single amounts. " +
				"All entries are therefore pseudonymous personal data",
		},
		Retention: i18n{
			De: fmt.Sprintf("Bis zum 31.12. des Jahres, das %d Jahre nach dem Tag des Eintrags liegt, auch nach Löschung eines Mitglieds (Art. 17 Abs. 3 lit. b DSGVO); die Datenbank verhindert jede Änderung und ein früheres Löschen. Die Vereinskasse hält ihre eigene Kopie nach ihrer Frist", store.RetainYears),
			En: fmt.Sprintf("Until December 31st of the year %d years after the day of the entry, also after the erasure of a member (Art. 17(3)(b) GDPR); the database refuses any change and an earlier deletion. The cash book keeps its own copy for its own period", store.RetainYears),
		},
	},
	{
		ID: "collection_file", Storage: "memory", Subjects: i18n{
			De: "Kontoinhaber der Mandate eines Laufs, auch ohne Mitgliedschaft",
			En: "Account holders of the mandates of a collection, also without membership",
		},
		LegalBasis: i18n{
			De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft, Beitragsordnung); für Kontoinhaber ohne Mitgliedschaft lit. f",
			En: "Art. 6(1)(b) GDPR (membership, fee rules); for account holders without membership (f)",
		},
		RetentionDays: days(0),
		Recipients: i18n{
			De: "Der Zugang mit beitraege.einziehen, der die Datei herunterlädt; die Bank des Vereins, bei der die Kassenwartin sie einreicht",
			En: "The account with beitraege.einziehen that downloads the file; the bank of the club the treasurer submits it to",
		},
		RecipientCategories: []string{"internal", "third_party"}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Lastschriftdatei (pain.008) für die Bank: wird bei jedem Download neu erzeugt und gegen den gespeicherten SHA-256 geprüft",
			En: "Direct debit file (pain.008) for the bank: written anew at every download and checked against the stored SHA-256",
		},
		Categories: i18n{
			De: "Name und volle IBAN des Kontoinhabers, Mandatsreferenz, Datum der Unterschrift, Betrag, Verwendungszweck (Jahre und Referenz, ohne Namen der Mitglieder), Gläubiger-Daten",
			En: "Name and full IBAN of the account holder, mandate reference, day signed, amount, remittance text (years and reference, without names of members), creditor data",
		},
		Retention: i18n{
			De: "Nur im Arbeitsspeicher und nur während des Downloads; die Datei wird nie gespeichert und nie protokolliert (jeder Download steht als FILE_DOWNLOADED im Prüfprotokoll)",
			En: "In memory only, and only during the download; the file is never stored and never logged (every download is in the audit log as FILE_DOWNLOADED)",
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
		ID: "sessions", Storage: "memory", Subjects: i18n{De: "Zugänge, die sich am Modul anmelden", En: "Accounts that sign in to the module"}, LegalBasis: contract, RetentionDays: days(0),
		Recipients: nobody, RecipientCategories: []string{}, ThirdCountryTransfers: []struct{}{},
		Purpose: i18n{
			De: "Anmeldung über den Kern (OIDC) und Prüfung der Rechte",
			En: "Sign-in through the core (OIDC) and checking rights",
		},
		Categories: i18n{
			De: "Pseudonyme Kennung und Rechte des Zugangs, nur im Arbeitsspeicher",
			En: "Pseudonymous identifier and rights of the account, in memory only",
		},
		Retention: i18n{
			De: "Höchstens 60 Minuten, bei Abmeldung, Löschung des Zugangs oder Neustart sofort",
			En: "At most 60 minutes, at once on sign-out, erasure of the account or restart",
		},
	},
}
