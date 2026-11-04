package vos

// Text is a text in German and English.
type Text struct {
	De string `json:"de"`
	En string `json:"en"`
}

// Record is one processing of personal data (vos-records.v1).
type Record struct {
	ID string `json:"id"`
	// Storage is the table, or memory for data that is never written.
	Storage    string `json:"storage"`
	Purpose    Text   `json:"purpose"`
	Categories Text   `json:"data_categories"`
	Subjects   Text   `json:"data_subjects"`
	LegalBasis Text   `json:"legal_basis"`
	Retention  Text   `json:"retention"`
	// RetentionDays is the fixed period, 0 for less than a day.
	RetentionDays *int `json:"retention_days"`
	Recipients    Text `json:"recipients"`
}

// RecordsDoc is the module's contribution to the record of processing
// activities (Art. 30 GDPR), the answer of /vos/records.
type RecordsDoc struct {
	Contract string   `json:"contract"`
	Module   string   `json:"module"`
	Records  []Record `json:"records"`
}

var (
	coordination = Text{
		De: "Interne Abstimmung im Verein: Gespräche zu zweit und in Gruppen zwischen Konten des Vereins.",
		En: "Internal coordination in the club: direct and group conversations between accounts of the club.",
	}
	membership = Text{
		De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach Satzung) bzw. lit. f (berechtigtes Interesse an der Abstimmung im Verein).",
		En: "Art. 6(1)(b) GDPR (membership under the statutes) or (f) (legitimate interest in coordinating the club).",
	}
	users = Text{
		De: "Konten des Vereins, die den Chat nutzen oder in ein Gespräch geholt werden",
		En: "Accounts of the club that use the chat or are brought into a conversation",
	}
	nobody = Text{
		De: "Niemand; die Person selbst über /vos/export",
		En: "Nobody; the person through /vos/export",
	}
	notices = Text{
		De: "Mitglieder des Gesprächs. Kern von VereinOS (im Verein): Benachrichtigungen über neue Nachrichten an Mitglieder des Gesprächs mit pseudonymer Kennung, Gruppenname bzw. „Neue Direktnachricht“ und Link zum Gespräch, nie Nachrichtentexte, Dateinamen oder Namen bei Gesprächen zu zweit; der Kern bewahrt sie 90 Tage auf",
		En: "Members of the conversation. VereinOS core (within the club): notifications of new messages to members of the conversation with pseudonymous ID, group name or \"New direct message\" and link to the conversation, never message texts, file names or names in direct conversations; the core keeps them for 90 days",
	}
	unreadSums = Text{
		De: "Mitglieder des Gesprächs. Kern von VereinOS (im Verein): je Konto die Summe der ungelesenen Nachrichten ohne stummgeschaltete Gespräche mit pseudonymer Kennung, für den Zähler in der oberen Leiste; keine Gesprächs-IDs, Namen oder Inhalte; der Kern speichert nur Zahlen größer 0, höchstens 7 Tage nach der letzten Meldung",
		En: "Members of the conversation. VereinOS core (within the club): per account the sum of unread messages without muted conversations with pseudonymous ID, for the counter of the top bar; no conversation IDs, names or contents; the core stores only numbers greater than 0, at most 7 days after the last report",
	}
)

func days(n int) *int { return &n }

// Records returns the record for a retention period of retention days.
func Records(retention int) RecordsDoc {
	return RecordsDoc{
		Contract: "vos-records.v1",
		Module:   moduleID,
		Records: []Record{
			{
				ID: "messages", Storage: "messages", Purpose: coordination, Subjects: users, LegalBasis: membership, Recipients: notices,
				Categories:    Text{De: "Nachrichten: Text, Antwort auf, Zeiten von Senden, Bearbeiten und Löschen, pseudonyme Kennung des Autors", En: "Messages: text, reply to, times of sending, editing and deleting, pseudonymous ID of the author"},
				RetentionDays: days(retention),
				Retention:     Text{De: "ab dem Senden", En: "from sending"},
			},
			{
				ID: "attachments", Storage: "attachments", Purpose: coordination, Subjects: users, LegalBasis: membership,
				Recipients:    Text{De: "Mitglieder des Gesprächs", En: "Members of the conversation"},
				Categories:    Text{De: "Dateien an Nachrichten: Inhalt, Name, Typ, Größe, Zeit des Hochladens, Vorschaubild, pseudonyme Kennung der hochladenden Person", En: "Files attached to messages: content, name, type, size, time of upload, preview image, pseudonymous ID of the uploader"},
				RetentionDays: days(retention),
				Retention:     Text{De: "mit der Nachricht ab dem Senden; löscht die Person die Nachricht, sofort", En: "with the message, from sending; at once when the person deletes the message"},
			},
			{
				ID: "attachments.unsent", Storage: "attachments", Purpose: coordination, Subjects: users, LegalBasis: membership,
				Recipients:    Text{De: "Niemand; nur die hochladende Person", En: "Nobody; only the uploader"},
				Categories:    Text{De: "Nicht gesendete Dateien (Upload begonnen oder fertig, nicht gesendet)", En: "Unsent files (upload started or finished, not sent)"},
				RetentionDays: days(0),
				Retention:     Text{De: "1 Stunde ab dem Beginn des Uploads", En: "1 hour from the start of the upload"},
			},
			{
				ID: "members", Storage: "members", Purpose: coordination, Subjects: users, LegalBasis: membership, Recipients: unreadSums,
				Categories:    Text{De: "Mitgliedschaften: Gespräch, Rolle, Beitritt, Lesezeiger, Stummschaltung, Zeit der letzten Benachrichtigung, pseudonyme Kennung", En: "Memberships: conversation, role, joining, read pointer, muting, time of the last notification, pseudonymous ID"},
				RetentionDays: days(retention),
				Retention:     Text{De: "bis zum Austritt oder bis das Gespräch keine Nachrichten innerhalb der Frist mehr hat", En: "until leaving, or until the conversation has no message within the period"},
			},
			{
				ID: "accounts", Storage: "accounts", Purpose: coordination, Subjects: users, LegalBasis: membership, Recipients: nobody,
				Categories:    Text{De: "Konto: pseudonyme Kennung, erste und letzte Anmeldung (oder Zeitpunkt, zu dem jemand die Person in ein Gespräch geholt hat)", En: "Account: pseudonymous ID, first and last sign-in (or the time someone brought the person into a conversation)"},
				RetentionDays: days(retention),
				Retention:     Text{De: "ab der letzten Anmeldung, solange kein Gespräch besteht", En: "from the last sign-in, once no conversation is left"},
			},
			{
				ID: "directory", Storage: "memory", LegalBasis: membership,
				Purpose:       Text{De: "Namen zeigen und Gesprächspartner auswählen (Mitgliederverzeichnis des Kerns)", En: "Showing names and choosing people to talk to (member directory of the core)"},
				Subjects:      Text{De: "Alle aktiven Konten des Vereins", En: "All active accounts of the club"},
				Recipients:    Text{De: "Konten, die den Chat nutzen (Namen in Gesprächen und bei der Auswahl)", En: "Accounts that use the chat (names in conversations and when choosing)"},
				Categories:    Text{De: "Anzeigenamen aktiver Konten aus dem Mitgliederverzeichnis des Kerns, nur im Arbeitsspeicher (Server und Browser), um Namen zu zeigen und Gesprächspartner auszuwählen", En: "Display names of active accounts from the core's member directory, in memory only (server and browser), to show names and choose people to talk to"},
				RetentionDays: days(0),
				Retention:     Text{De: "nie gespeichert; ohne Abgleich mit dem Kern höchstens 15 Minuten im Arbeitsspeicher, bei einer Löschung sofort verworfen", En: "never stored; at most 15 minutes in memory without a sync with the core, dropped at once on an erasure"},
			},
			{
				ID: "presence", Storage: "memory", Subjects: users, LegalBasis: membership,
				Purpose:       Text{De: "Nur Abwesende über neue Nachrichten benachrichtigen", En: "Notifying only those who are away of new messages"},
				Recipients:    Text{De: "Niemand; nur das Modul entscheidet damit über Benachrichtigungen", En: "Nobody; only the module decides on notifications with it"},
				Categories:    Text{De: "Anwesenheit: ob eine Kennung gerade einen Ereignis-Stream offen hat oder bis wann sie einen hatte, nur im Arbeitsspeicher, um nur Abwesende zu benachrichtigen", En: "Presence: whether an ID has an event stream open, or until when it had one, in memory only, to notify only those who are away"},
				RetentionDays: days(0),
				Retention:     Text{De: "nie gespeichert; höchstens 30 Sekunden nach dem Ende des letzten Streams", En: "never stored; at most 30 seconds after the last stream ended"},
			},
			{
				ID: "sessions", Storage: "sessions", Subjects: users, LegalBasis: membership, Recipients: nobody,
				Purpose:       Text{De: "Anmeldung über den Kern (OIDC)", En: "Sign-in through the core (OIDC)"},
				Categories:    Text{De: "Sitzungen (nur SHA-256 des Cookies)", En: "Sessions (only SHA-256 of the cookie)"},
				RetentionDays: days(0),
				Retention:     Text{De: "1 Stunde ab der Anmeldung", En: "1 hour from sign-in"},
			},
		},
	}
}
