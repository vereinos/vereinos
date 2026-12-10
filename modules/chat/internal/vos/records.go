package vos

// Text is a text in German and English.
type Text struct {
	De string `json:"de"`
	En string `json:"en"`
}

// Recipient categories of vos-records.v2.
const (
	// recipientInternal are authorised persons in the club.
	recipientInternal = "internal"
	// recipientCore is the core of VereinOS.
	recipientCore = "core"
)

// Record is one processing of personal data (vos-records.v2).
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
	// RecipientCategories classifies Recipients; empty for nobody.
	RecipientCategories []string `json:"recipient_categories"`
	// ThirdCountryTransfers is always empty: the chat sends nothing
	// outside the club's installation.
	ThirdCountryTransfers []Transfer `json:"third_country_transfers"`
}

// Transfer is a transfer to a third country (vos-records.v2).
type Transfer struct {
	Country   string `json:"country"`
	Recipient Text   `json:"recipient"`
	Safeguard string `json:"safeguard"`
	Details   Text   `json:"details"`
}

// RecordsDoc is the module's contribution to the record of processing
// activities (Art. 30 GDPR), the answer of /vos/records.
type RecordsDoc struct {
	Contract string `json:"contract"`
	Module   string `json:"module"`
	// TOMs are the measures of the module on top of the core's.
	TOMs    []Text   `json:"toms"`
	Records []Record `json:"records"`
}

var (
	coordination = Text{
		De: "Interne Abstimmung im Verein: Gespräche zu zweit und in Gruppen zwischen Zugängen des Vereins.",
		En: "Internal coordination in the club: direct and group conversations between accounts of the club.",
	}
	membership = Text{
		De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach Satzung) bzw. lit. f (berechtigtes Interesse an der Abstimmung im Verein).",
		En: "Art. 6(1)(b) GDPR (membership under the statutes) or (f) (legitimate interest in coordinating the club).",
	}
	users = Text{
		De: "Zugänge des Vereins, die den Chat nutzen oder in ein Gespräch geholt werden",
		En: "Accounts of the club that use the chat or are brought into a conversation",
	}
	roleHolders = Text{
		De: "Aktive Zugänge des Vereins mit einer Funktion, die der Verein angelegt hat",
		En: "Active accounts of the club holding a role the club created",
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
		De: "Mitglieder des Gesprächs. Kern von VereinOS (im Verein): je Zugang die Summe der ungelesenen Nachrichten ohne stummgeschaltete Gespräche mit pseudonymer Kennung, für den Zähler in der oberen Leiste; keine Gesprächs-IDs, Namen oder Inhalte; der Kern speichert nur Zahlen größer 0, höchstens 7 Tage nach der letzten Meldung",
		En: "Members of the conversation. VereinOS core (within the club): per account the sum of unread messages without muted conversations with pseudonymous ID, for the counter of the top bar; no conversation IDs, names or contents; the core stores only numbers greater than 0, at most 7 days after the last report",
	}
)

// toms are the measures of the chat on top of the core's.
var toms = []Text{
	{
		De: "Benachrichtigungen und Zähler an den Kern ohne Inhalte: nie Nachrichtentexte, Dateinamen oder bei Gesprächen zu zweit Namen, nur pseudonyme Kennungen.",
		En: "Notifications and counters to the core without contents: never message texts, file names or, in direct conversations, names, only pseudonymous IDs.",
	},
	{
		De: "Anhänge nur für Mitglieder des Gesprächs: Jeder Abruf prüft die Mitgliedschaft; nicht gesendete Dateien sieht nur die hochladende Person und werden nach 1 Stunde gelöscht.",
		En: "Attachments only for members of the conversation: every download checks the membership; unsent files are seen by the uploader only and deleted after 1 hour.",
	},
	{
		De: "Sitzungen des Chats speichern nur den SHA-256 des Cookies; gelöschte Inhalte überschreibt die Datenbank (secure_delete), nach einer Löschung über den Kern wird auch das WAL geleert.",
		En: "Sessions of the chat store only the SHA-256 of the cookie; the database overwrites deleted contents (secure_delete), and after an erasure through the core the WAL is emptied too.",
	},
}

func days(n int) *int { return &n }

// Records returns the record for a retention period of retention days.
func Records(retention int) RecordsDoc {
	doc := RecordsDoc{
		Contract: "vos-records.v2",
		Module:   moduleID,
		TOMs:     toms,
		Records: []Record{
			{
				ID: "messages", Storage: "messages", Purpose: coordination, Subjects: users, LegalBasis: membership, Recipients: notices,
				RecipientCategories: []string{recipientInternal, recipientCore},
				Categories:          Text{De: "Nachrichten: Text, Antwort auf, Zeiten von Senden, Bearbeiten und Löschen, pseudonyme Kennung des Autors", En: "Messages: text, reply to, times of sending, editing and deleting, pseudonymous ID of the author"},
				RetentionDays:       days(retention),
				Retention:           Text{De: "ab dem Senden", En: "from sending"},
			},
			{
				ID: "messages.search", Storage: "messages_fts", Subjects: users, LegalBasis: membership,
				Purpose:             Text{De: "Suche in den eigenen Gesprächen", En: "Searching one's own conversations"},
				Recipients:          Text{De: "Mitglieder des Gesprächs (nur Treffer aus Gesprächen, in denen sie sind)", En: "Members of the conversation (only hits from conversations they are in)"},
				RecipientCategories: []string{recipientInternal},
				Categories:          Text{De: "Suchindex: Wörter der Nachrichtentexte, abgeleitet aus den Nachrichten; Suchbegriffe werden nicht gespeichert", En: "Search index: words of the message texts, derived from the messages; search terms are not stored"},
				RetentionDays:       days(retention),
				Retention:           Text{De: "abgeleitet aus Nachrichten, verschwindet mit ihnen: beim Bearbeiten, Löschen und mit der Frist der Nachricht in derselben Transaktion", En: "derived from messages, goes with them: on editing, deleting and with the period of the message, in the same transaction"},
			},
			{
				ID: "attachments", Storage: "attachments", Purpose: coordination, Subjects: users, LegalBasis: membership,
				Recipients:          Text{De: "Mitglieder des Gesprächs", En: "Members of the conversation"},
				RecipientCategories: []string{recipientInternal},
				Categories:          Text{De: "Dateien an Nachrichten: Inhalt, Name, Typ, Größe, Zeit des Hochladens, Vorschaubild, pseudonyme Kennung der hochladenden Person", En: "Files attached to messages: content, name, type, size, time of upload, preview image, pseudonymous ID of the uploader"},
				RetentionDays:       days(retention),
				Retention:           Text{De: "mit der Nachricht ab dem Senden; löscht die Person die Nachricht, sofort", En: "with the message, from sending; at once when the person deletes the message"},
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
				RecipientCategories: []string{recipientInternal, recipientCore},
				Categories:          Text{De: "Mitgliedschaften: Gespräch, Leitung oder Mitglied, Beitritt, Lesezeiger, Stummschaltung, Zeit der letzten Benachrichtigung, pseudonyme Kennung", En: "Memberships: conversation, role, joining, read pointer, muting, time of the last notification, pseudonymous ID"},
				RetentionDays:       days(retention),
				Retention:           Text{De: "bis zum Austritt oder Entfernen, auch durch den Abgleich mit dem Kern (Zugang gesperrt, ausgetreten oder gelöscht, Funktion einer Gruppe für eine Funktion verloren), oder bis das Gespräch keine Nachrichten innerhalb der Frist mehr hat", En: "until leaving or removal, also by the sync with the core (account locked, left or deleted, role of a role group lost), or until the conversation has no message within the period"},
			},
			{
				ID: "accounts", Storage: "accounts", Purpose: coordination, Subjects: users, LegalBasis: membership, Recipients: nobody,
				Categories:    Text{De: "Zugang: pseudonyme Kennung, erste und letzte Anmeldung (oder Zeitpunkt, zu dem jemand die Person in ein Gespräch geholt hat)", En: "Account: pseudonymous ID, first and last sign-in (or the time someone brought the person into a conversation)"},
				RetentionDays: days(retention),
				Retention:     Text{De: "ab der letzten Anmeldung, solange kein Gespräch besteht", En: "from the last sign-in, once no conversation is left"},
			},
			{
				ID: "directory", Storage: "memory", LegalBasis: membership,
				Purpose:             Text{De: "Namen zeigen und Gesprächspartner auswählen (Mitgliederverzeichnis des Kerns)", En: "Showing names and choosing people to talk to (member directory of the core)"},
				Subjects:            Text{De: "Alle aktiven Zugänge des Vereins", En: "All active accounts of the club"},
				Recipients:          Text{De: "Zugänge, die den Chat nutzen (Namen in Gesprächen und bei der Auswahl)", En: "Accounts that use the chat (names in conversations and when choosing)"},
				RecipientCategories: []string{recipientInternal},
				Categories:          Text{De: "Anzeigenamen aktiver Zugänge aus dem Mitgliederverzeichnis des Kerns, nur im Arbeitsspeicher (Server und Browser), um Namen zu zeigen und Gesprächspartner auszuwählen", En: "Display names of active accounts from the core's member directory, in memory only (server and browser), to show names and choose people to talk to"},
				RetentionDays:       days(0),
				Retention:           Text{De: "nie gespeichert; ohne Abgleich mit dem Kern höchstens 15 Minuten im Arbeitsspeicher, bei einer Löschung sofort verworfen", En: "never stored; at most 15 minutes in memory without a sync with the core, dropped at once on an erasure"},
			},
			{
				ID: "conversations.role", Storage: "conversations", Subjects: roleHolders, LegalBasis: membership,
				Purpose:             Text{De: "Gruppen an eine Funktion des Vereins binden: Mitglieder kommen und gehen mit der Funktion", En: "Binding groups to a role of the club: members come and go with the role"},
				Recipients:          Text{De: "Mitglieder der Gruppe: Sie sehen die Kennung der Funktion und damit, dass die anderen Mitglieder die Funktion haben", En: "Members of the group: they see the role ID and so that the other members hold the role"},
				RecipientCategories: []string{recipientInternal},
				Categories:          Text{De: "Bindung einer Gruppe an eine Funktion: nur die Kennung der Funktion (Quelle: Funktionsverzeichnis des Kerns), kein Name der Funktion, keine Inhaber; wer Mitglied einer Gruppe für eine Funktion ist, hat die Funktion", En: "Role binding of a group: only the ID of the role (source: role directory of the core), no role name, no holders; whoever is a member of a role group holds the role"},
				RetentionDays:       days(retention),
				Retention:           Text{De: "mit der Gruppe; wird die Funktion im Kern gelöscht, beim nächsten Abgleich entfernt (die Gruppe bleibt als normale Gruppe)", En: "with the group; removed with the next sync once the role is deleted in the core (the group stays as a normal group)"},
			},
			{
				ID: "roles", Storage: "memory", Subjects: roleHolders, LegalBasis: membership,
				Purpose:             Text{De: "Mitglieder von Gruppen für eine Funktion bestimmen und prüfen, wer eine solche Gruppe anlegen darf (Funktionsverzeichnis des Kerns)", En: "Deciding the members of role groups and who may create a role group (role directory of the core)"},
				Recipients:          Text{De: "Die Person selbst (ihre eigenen Funktionen zur Auswahl); Mitglieder einer Gruppe für eine Funktion (über die Mitgliedschaft)", En: "The person (their own roles to choose from); members of a role group (through the membership)"},
				RecipientCategories: []string{recipientInternal},
				Categories:          Text{De: "Funktionen des Vereins (Kennung, Name, ohne Administration) mit den pseudonymen Kennungen ihrer aktiven Inhaber aus dem Funktionsverzeichnis des Kerns, nur im Arbeitsspeicher des Servers", En: "Roles of the club (ID, name, without admin) with the pseudonymous IDs of their active holders from the core's role directory, in the server's memory only"},
				RetentionDays:       days(0),
				Retention:           Text{De: "nie gespeichert; ohne Abgleich mit dem Kern höchstens 15 Minuten im Arbeitsspeicher, bei einer Löschung sofort verworfen", En: "never stored; at most 15 minutes in memory without a sync with the core, dropped at once on an erasure"},
			},
			{
				ID: "presence", Storage: "memory", Subjects: users, LegalBasis: membership,
				Purpose:       Text{De: "Nur Abwesende über neue Nachrichten benachrichtigen", En: "Notifying only those who are away of new messages"},
				Recipients:    Text{De: "Niemand; nur das Modul entscheidet damit über Benachrichtigungen", En: "Nobody; only the module decides on notifications with it"},
				Categories:    Text{De: "Anwesenheit: Zeitpunkt des letzten Lebenszeichens eines Geräts, nur im Arbeitsspeicher, höchstens 60 Sekunden", En: "Presence: time of the last sign of life of a device, in memory only, at most 60 seconds"},
				RetentionDays: days(0),
				Retention:     Text{De: "nie gespeichert; höchstens 60 Sekunden nach dem letzten Lebenszeichen, bei einer Löschung sofort verworfen, danach nur die Kennung noch höchstens 60 Sekunden gegen verspätete Lebenszeichen", En: "never stored; at most 60 seconds after the last sign of life, dropped at once on an erasure, then only the subject for at most 60 seconds against late signs of life"},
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
	for i := range doc.Records {
		if doc.Records[i].RecipientCategories == nil {
			doc.Records[i].RecipientCategories = []string{}
		}
		doc.Records[i].ThirdCountryTransfers = []Transfer{}
	}
	return doc
}
