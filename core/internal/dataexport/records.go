package dataexport

import "encoding/json"

func days(n int) *int { return &n }

// coreRecords are the processings of the core this report covers, in the
// form of vos-records.v1. The texts follow docs/datenschutz/anmeldung.md,
// docs/datenschutz/pruefprotokoll.md, docs/mitglieder.md and, for the
// sections, docs/datenschutz/{postfach,benachrichtigungen,push,kalender,
// kacheln,zaehler,e-mail}.md; change them together.
var coreRecords = &recordsDoc{
	Contract: "vos-records.v1",
	Module:   "core",
	Records: []record{
		{
			ID:      "members",
			Storage: "members",
			Purpose: text{
				De: "Mitgliederverwaltung: die Person erkennen und die Mitgliedschaft nachweisen (Stimmrecht, Beitragspflicht, Fristen).",
				En: "Membership administration: recognising the person and proving the membership (voting rights, duty to pay fees, periods).",
			},
			DataCategories: text{De: "Kennung, Vorname, Nachname, Eintritts- und Austrittsdatum, Anlage- und Änderungszeitpunkt.", En: "Identifier, given name, family name, dates of joining and leaving, times of creation and change."},
			DataSubjects:   text{De: "Mitglieder des Vereins.", En: "Members of the club."},
			LegalBasis:     text{De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach der Satzung).", En: "Art. 6(1)(b) GDPR (membership under the statutes)."},
			Retention: text{
				De: "Bis zum Austritt, danach so viele volle Kalenderjahre nach dem Austrittsjahr, wie der Verein eingestellt hat (Standard 3, regelmäßige Verjährung nach §§ 195, 199 BGB).",
				En: "Until leaving, then as many full calendar years after the year of leaving as the club has set (default 3, regular limitation period under §§ 195, 199 BGB).",
			},
			Recipients: text{De: "Keine. Einsicht nur für berechtigte Personen im Verein.", En: "None. Only authorised persons in the club can see the data."},
		},
		{
			ID:      "accounts",
			Storage: "accounts",
			Purpose: text{
				De: "Zugang zur Vereinsverwaltung nur für berechtigte Personen (Art. 32 DSGVO): Konto, Anmeldung mit Passkey oder Authenticator-App, Sitzungen, Rollen.",
				En: "Access to the club administration for authorised persons only (Art. 32 GDPR): account, sign-in with passkey or authenticator app, sessions, roles.",
			},
			DataCategories: text{
				De: "Kontokennung, selbst gewählter Anzeigename, Anlagezeitpunkt, Sperre, Passkeys (Name, Anlage, letzte Nutzung; öffentlicher Schlüssel), ob eine Authenticator-App eingerichtet ist, Sitzungen, Rollen.",
				En: "Account identifier, self-chosen display name, time of creation, lock, passkeys (name, creation, last use; public key), whether an authenticator app is set up, sessions, roles.",
			},
			DataSubjects: text{De: "Personen mit einem Konto in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis: text{
				De: "Art. 6 Abs. 1 lit. f DSGVO (sichere Verwaltung) und lit. c in Verbindung mit Art. 32 DSGVO.",
				En: "Art. 6(1)(f) GDPR (secure administration) and (c) in conjunction with Art. 32 GDPR.",
			},
			Retention: text{De: "Bis zur Löschung des Kontos; Sitzungen enden spätestens nach 12 Stunden.", En: "Until the account is deleted; sessions end after 12 hours at the latest."},
			Recipients: text{
				De: "Module, an denen sich die Person anmeldet, erhalten eine je Modul verschiedene pseudonyme Kennung, den Anzeigenamen und ihre Rechte im Modul.",
				En: "Modules the person signs in to receive a pseudonymous identifier that differs per module, the display name and the person's rights in the module.",
			},
		},
		{
			ID:      "external_identities",
			Storage: "external_identities",
			Purpose: text{
				De: "Anmeldung über einen externen Anbieter (z. B. Google, Microsoft), wenn die Person ihn verknüpft hat.",
				En: "Sign-in through an external provider (e.g. Google, Microsoft) if the person has linked one.",
			},
			DataCategories: text{
				De: "Anbieter, pseudonyme Kennung beim Anbieter (in dieser Auskunft weggelassen; die Administration gibt sie auf Antrag aus), Anlage, letzte Nutzung.",
				En: "Provider, pseudonymous identifier at the provider (left out of this report; the administration provides it on request), creation, last use.",
			},
			DataSubjects: text{De: "Personen, die einen externen Anbieter verknüpft haben.", En: "Persons who have linked an external provider."},
			LegalBasis:   text{De: "Art. 6 Abs. 1 lit. b und f DSGVO.", En: "Art. 6(1)(b) and (f) GDPR."},
			Retention:    text{De: "Bis die Person die Verknüpfung löst oder das Konto gelöscht wird.", En: "Until the person removes the link or the account is deleted."},
			Recipients:   text{De: "Der Anbieter verarbeitet die Anmeldung in eigener Verantwortung.", En: "The provider processes the sign-in under its own responsibility."},
		},
		{
			ID:      "audit_log",
			Storage: "audit_log",
			Purpose: text{
				De: "Nachweis, wer wann welche Verwaltungsaktion ausgelöst hat (Art. 5 Abs. 2 DSGVO), und Erkennen von Missbrauch (Art. 32 DSGVO).",
				En: "Proof of who triggered which administrative action when (Art. 5(2) GDPR) and detection of misuse (Art. 32 GDPR).",
			},
			DataCategories: text{
				De: "Zeitpunkt, Art und Kennung des Auslösers, Aktion, Art und Kennung des Ziels, knappe Details ohne Namen. In dieser Auskunft fehlen Kennungen anderer Personen und die Details.",
				En: "Time, type and identifier of the actor, action, type and identifier of the target, brief details without names. This report leaves out identifiers of other persons and the details.",
			},
			DataSubjects: text{De: "Personen, die eine Verwaltungsaktion auslösen oder die sie betrifft.", En: "Persons who trigger an administrative action or whom it concerns."},
			LegalBasis:   text{De: "Art. 6 Abs. 1 lit. c DSGVO (Art. 5 Abs. 2 und Art. 32) und lit. f.", En: "Art. 6(1)(c) GDPR (Art. 5(2) and Art. 32) and (f)."},
			Retention: text{
				De: "365 Tage (Standard; der Verein kann 90 Tage bis 3 Jahre einstellen), danach automatisch gelöscht.",
				En: "365 days (default; the club can set 90 days to 3 years), then deleted automatically.",
			},
			RetentionDays: days(365),
			Recipients:    text{De: "Keine. Einsicht nur für berechtigte Personen im Verein.", En: "None. Only authorised persons in the club can see the entries."},
		},
		{
			ID:      "inbox_deliveries",
			Storage: "inbox_deliveries",
			Purpose: text{
				De: "Rechtlich wichtige Dokumente des Vereins (Einladung, Beitragsbescheid, Kündigungsbestätigung) zustellen und nachweisen, was wann auf welchem Weg zugestellt wurde.",
				En: "Delivering legally relevant documents of the club (invitation, fee notice, confirmation of termination) and proving what was delivered when and how.",
			},
			DataCategories: text{
				De: "Dokument (Absender, Art, Titel je Sprache, Dateiname, Größe, Inhalt des PDFs), Zustellung (Weg, Grund, Zeitpunkte von Zustellung, Hinweis, Öffnen, Druckliste und Post) und die Schritte des Zustellprotokolls. In dieser Auskunft fehlen die Prüfwerte und aus den Schritten alle Angaben außer Weg, Grund und wer eine Einwilligung erfasst hat.",
				En: "Document (sender, kind, title per language, file name, size, content of the PDF), delivery (way, reason, times of delivery, hint, opening, print list and post) and the steps of the delivery protocol. This report leaves out the proof values and every detail of the steps except way, reason and who recorded a consent.",
			},
			DataSubjects: text{De: "Mitglieder des Vereins, mit und ohne Konto.", En: "Members of the club, with and without an account."},
			LegalBasis: text{
				De: "Art. 6 Abs. 1 lit. b DSGVO (Zustellung der Vereinsdokumente) und lit. c bzw. f (Nachweis der Zustellung, gesetzliche Aufbewahrung).",
				En: "Art. 6(1)(b) GDPR (delivery of the club's documents) and (c) or (f) (proof of delivery, statutory retention).",
			},
			Retention: text{
				De: "Bis 31.12. des Zustelljahres + 3 Jahre (Standard, bis zu 10 Jahre für steuerlich relevante Dokumente), auch nach Löschung des Mitglieds; dann tägliche Bereinigung.",
				En: "Until 31 December of the year of delivery plus 3 years (default, up to 10 years for tax-relevant documents), also after the member is erased; then the daily purge.",
			},
			Recipients: text{
				De: "Das Mitglied über sein Konto; der Vorstand mit dem Recht für das Postfach (Druckliste, Zustellprotokoll, PDF). Module erfahren nur die ID ihres eigenen Dokuments.",
				En: "The member through the account; the board with the right for the inbox (print list, delivery protocol, PDF). Modules learn only the ID of their own document.",
			},
		},
		{
			ID:      "inbox_consents",
			Storage: "inbox_consents",
			Purpose: text{De: "Den Weg der Zustellung festlegen: digital mit Einwilligung, sonst per Post.", En: "Choosing the way of delivery: digital with consent, else by post."},
			DataCategories: text{
				De: "Seit wann die Einwilligung besteht, erfasst durch die Person selbst oder den Vorstand, und die Ereignisse „erteilt“ und „widerrufen“.",
				En: "Since when the consent exists, recorded by the person or by the board, and the events \"given\" and \"withdrawn\".",
			},
			DataSubjects: text{De: "Mitglieder des Vereins.", En: "Members of the club."},
			LegalBasis:   text{De: "Art. 6 Abs. 1 lit. b DSGVO; keine Einwilligung im Sinne der DSGVO, sondern die Wahl des Zustellwegs.", En: "Art. 6(1)(b) GDPR; not a consent within the meaning of the GDPR but the choice of the way of delivery."},
			Retention: text{
				De: "Bis zum Widerruf, spätestens mit dem Mitglied; die Ereignisse bis 31.12. des Jahres + 10 Jahre.",
				En: "Until withdrawn, at the latest with the member; the events until 31 December of the year plus 10 years.",
			},
			Recipients: text{De: "Der Vorstand mit dem Recht für das Postfach.", En: "The board with the right for the inbox."},
		},
		{
			ID:             "inbox_prompts",
			Storage:        "inbox_prompts",
			Purpose:        text{De: "Erinnerung an die digitale Zustellung auf dem Schreibtisch oder keine.", En: "Reminder of digital delivery on the desk, or none."},
			DataCategories: text{De: "Wahl im Assistenten („später“ oder „nicht mehr fragen“) und Zeitpunkt.", En: "Choice in the wizard (\"later\" or \"do not ask again\") and time."},
			DataSubjects:   text{De: "Personen mit einem Konto in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis:     text{De: "Art. 6 Abs. 1 lit. f DSGVO.", En: "Art. 6(1)(f) GDPR."},
			Retention:      text{De: "Bis das Konto die Wahl ändert, längstens mit dem Konto.", En: "Until the account changes the choice, at the latest with the account."},
			Recipients:     text{De: "Keine.", En: "None."},
		},
		{
			ID:      "notifications",
			Storage: "notifications",
			Purpose: text{De: "Hinweis an das Konto, dass etwas ansteht, in der Glocke, auf dem Schreibtisch und in der Liste.", En: "Telling the account that something is due, in the bell, on the desk and in the list."},
			DataCategories: text{
				De: "Quelle, Art, Wichtigkeit, Titel und Text je Sprache, Link, Zeitpunkte von Eingang und Lesen.",
				En: "Source, kind, importance, title and text per language, link, times of arrival and reading.",
			},
			DataSubjects: text{De: "Personen mit einem Konto in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis:   text{De: "Art. 6 Abs. 1 lit. b bzw. f DSGVO.", En: "Art. 6(1)(b) or (f) GDPR."},
			Retention: text{
				De: "90 Tage ab Eingang, gelesen oder nicht; je Konto höchstens 500; sofort mit dem Konto.",
				En: "90 days from arrival, read or not; at most 500 per account; at once with the account.",
			},
			RetentionDays: days(90),
			Recipients:    text{De: "Nur das Konto selbst.", En: "Only the account itself."},
		},
		{
			ID:             "notification_mutes",
			Storage:        "notification_mutes",
			Purpose:        text{De: "Nur die Benachrichtigungen bekommen, die das Konto will.", En: "Getting only the notifications the account wants."},
			DataCategories: text{De: "Stummgeschaltete Quelle und Art („*“ für die ganze Quelle).", En: "Muted source and kind (\"*\" for the whole source)."},
			DataSubjects:   text{De: "Personen mit einem Konto in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis:     text{De: "Art. 6 Abs. 1 lit. b bzw. f DSGVO.", En: "Art. 6(1)(b) or (f) GDPR."},
			Retention:      text{De: "Bis das Konto sie aufhebt oder gelöscht wird.", En: "Until the account lifts it or is deleted."},
			Recipients:     text{De: "Keine.", En: "None."},
		},
		{
			ID:      "push_subscriptions",
			Storage: "push_subscriptions",
			Purpose: text{De: "Ein Gerät meldet sich, wenn eine Benachrichtigung eingeht (Web-Push).", En: "A device reports when a notification arrives (web push)."},
			DataCategories: text{
				De: "Gerätebezeichnung, Sprache, Push-Endpunkt und Schlüssel des Browsers, Zeitpunkte von Einschalten, letzter Meldung und letzter Zustellung. In dieser Auskunft steht vom Endpunkt nur der Host des Push-Dienstes; Endpunkt-URL und Schlüssel fehlen, weil jeder mit ihnen an das Gerät senden könnte.",
				En: "Device label, language, push endpoint and keys of the browser, times of switching on, last report and last delivery. This report names only the host of the push service; endpoint URL and keys are left out, since anyone could push to the device with them.",
			},
			DataSubjects: text{De: "Personen mit einem Konto, die Push auf einem Gerät eingeschaltet haben.", En: "Persons with an account who switched on push on a device."},
			LegalBasis:   text{De: "Art. 6 Abs. 1 lit. a DSGVO (Einwilligung je Gerät).", En: "Art. 6(1)(a) GDPR (consent per device)."},
			Retention: text{
				De: "Bis die Person das Gerät abmeldet; 180 Tage nach der letzten Meldung der App; höchstens 10 je Konto; sofort mit dem Konto.",
				En: "Until the person signs the device off; 180 days after the last report of the app; at most 10 per account; at once with the account.",
			},
			Recipients: text{
				De: "Der Push-Dienst des Browser-Herstellers (Google, Apple, Mozilla, Microsoft), auch außerhalb der EU; er sieht den Endpunkt, nicht den Inhalt.",
				En: "The push service of the browser maker (Google, Apple, Mozilla, Microsoft), also outside the EU; it sees the endpoint, not the content.",
			},
		},
		{
			ID:      "push_queue",
			Storage: "push_queue",
			Purpose: text{De: "Push zustellen, auch nach einem Neustart oder Ausfall des Push-Dienstes.", En: "Delivering a push, also after a restart or an outage of the push service."},
			DataCategories: text{
				De: "Verweis auf Benachrichtigung und Gerät, Versuche, Zeitpunkte. Diese Auskunft nennt nur die Anzahl, weil die Einträge höchstens 24 Stunden leben.",
				En: "Reference to notification and device, attempts, times. This report gives only the number, since the entries live 24 hours at most.",
			},
			DataSubjects:  text{De: "Personen mit einem Konto, die Push eingeschaltet haben.", En: "Persons with an account who switched on push."},
			LegalBasis:    text{De: "Art. 6 Abs. 1 lit. a DSGVO.", En: "Art. 6(1)(a) GDPR."},
			Retention:     text{De: "Bis zur Zustellung, höchstens 24 Stunden.", En: "Until delivered, 24 hours at most."},
			RetentionDays: days(1),
			Recipients:    text{De: "Keine.", En: "None."},
		},
		{
			ID:      "calendar_events",
			Storage: "calendar_events",
			Purpose: text{De: "Termine aus den Modulen an einer Stelle zeigen.", En: "Showing the events of the modules in one place."},
			DataCategories: text{
				De: "Termine nur für dieses Konto: Modul, Schlüssel, Titel und Text je Sprache, Ort, Link, Beginn und Ende, Zeitpunkt der letzten Änderung. Termine für Rollen oder alle sind keine Daten über die Person und fehlen hier.",
				En: "Events for this account alone: module, key, title and text per language, place, link, start and end, time of the last change. Events for roles or everybody are no data about the person and are left out here.",
			},
			DataSubjects: text{De: "Personen mit einem Konto in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis:   text{De: "Art. 6 Abs. 1 lit. b bzw. f DSGVO.", En: "Art. 6(1)(b) or (f) GDPR."},
			Retention:    text{De: "90 Tage nach Ende; sofort mit dem Konto.", En: "90 days after the end; at once with the account."},
			Recipients:   text{De: "Das Konto selbst und wer seinen Abo-Link kennt.", En: "The account itself and whoever knows its subscription link."},
		},
		{
			ID:      "calendar_feeds",
			Storage: "calendar_feeds",
			Purpose: text{De: "Die Kalender-App des Kontos mit seinen Terminen versorgen.", En: "Supplying the calendar app of the account with its events."},
			DataCategories: text{
				De: "Ob ein Abo-Link besteht und seit wann; der Prüfwert des Links fehlt in dieser Auskunft.",
				En: "Whether a subscription link exists and since when; the check value of the link is left out of this report.",
			},
			DataSubjects: text{De: "Personen mit einem Konto in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis:   text{De: "Art. 6 Abs. 1 lit. b bzw. f DSGVO; freiwillig.", En: "Art. 6(1)(b) or (f) GDPR; voluntary."},
			Retention:    text{De: "Bis das Konto ihn widerruft oder neu erzeugt, längstens mit dem Konto.", En: "Until the account revokes or renews it, at the latest with the account."},
			Recipients:   text{De: "Die Kalender-App des Kontos und ihr Cloud-Dienst.", En: "The calendar app of the account and its cloud service."},
		},
		{
			ID:             "desk_tiles",
			Storage:        "desk_tiles",
			Purpose:        text{De: "Den eigenen Schreibtisch so zeigen, wie das Konto ihn angeordnet hat.", En: "Showing the own desk as the account arranged it."},
			DataCategories: text{De: "Kachel, Position und ob sie ausgeblendet ist.", En: "Tile, position and whether it is hidden."},
			DataSubjects:   text{De: "Personen mit einem Konto in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis:     text{De: "Art. 6 Abs. 1 lit. f DSGVO.", En: "Art. 6(1)(f) GDPR."},
			Retention:      text{De: "Bis das Konto die Anordnung ändert, längstens mit dem Konto.", En: "Until the account changes the layout, at the latest with the account."},
			Recipients:     text{De: "Keine.", En: "None."},
		},
		{
			ID:      "module_tiles",
			Storage: "module_tiles",
			Purpose: text{De: "Auf dem Schreibtisch zeigen, was in einem Modul für das Konto ansteht.", En: "Showing on the desk what is due in a module for the account."},
			DataCategories: text{
				De: "Modul, Art, Inhalt (Titel, Zahl, kurze Liste oder Termin, Link), Zeitpunkt des letzten Aufrufs und Ablaufzeit; auch abgelaufene Zeilen, die noch nicht bereinigt sind.",
				En: "Module, type, content (title, number, short list or event, link), time of the last call and expiry; also expired rows not purged yet.",
			},
			DataSubjects: text{De: "Personen mit einem Konto, die ein Modul mit Kachel sehen dürfen.", En: "Persons with an account who may see a module with a tile."},
			LegalBasis:   text{De: "Art. 6 Abs. 1 lit. b bzw. f DSGVO.", En: "Art. 6(1)(b) or (f) GDPR."},
			Retention:    text{De: "Bis zur Ablaufzeit (5 Minuten bis 7 Tage), dann tägliche Bereinigung; sofort mit dem Konto.", En: "Until the expiry (5 minutes to 7 days), then the daily purge; at once with the account."},
			Recipients:   text{De: "Nur das Konto selbst.", En: "Only the account itself."},
		},
		{
			ID:      "module_counters",
			Storage: "module_counters",
			Purpose: text{De: "In der oberen Leiste zeigen, wie viele ungelesene Einträge ein Modul für das Konto hat.", En: "Showing in the top bar how many unread entries a module has for the account."},
			DataCategories: text{
				De: "Modul, Zähler, Zahl, Zeitpunkt der letzten Meldung und Ablaufzeit; auch abgelaufene Zeilen, die noch nicht bereinigt sind.",
				En: "Module, counter, number, time of the last report and expiry; also expired rows not purged yet.",
			},
			DataSubjects: text{De: "Personen mit einem Konto, die ein Modul mit Zähler sehen dürfen.", En: "Persons with an account who may see a module with a counter."},
			LegalBasis:   text{De: "Art. 6 Abs. 1 lit. b bzw. f DSGVO.", En: "Art. 6(1)(b) or (f) GDPR."},
			Retention: text{
				De: "Höchstens 7 Tage nach der letzten Meldung, eine Meldung von 0 löscht sofort; sofort mit dem Konto.",
				En: "At most 7 days after the last report, a report of 0 deletes at once; at once with the account.",
			},
			Recipients: text{De: "Das Konto selbst; Module, die das Konto im Browser geöffnet hat, sehen die Zahl.", En: "The account itself; modules the account opened in the browser see the number."},
		},
		{
			ID:      "mail",
			Storage: "mail_settings",
			Purpose: text{De: "Versand von Hinweisen des Vereins über sein eigenes E-Mail-Postfach (heute nur die Test-Mail).", En: "Sending notices of the club through its own mailbox (today only the test mail)."},
			DataCategories: text{
				De: "Kein Versandprotokoll je Person: Der Kern speichert weder Empfänger noch versandte Nachrichten; die Adresse einer Test-Mail wird nicht gespeichert. Gespeichert ist nur die Einrichtung des Vereinspostfachs. Wer sie geändert hat, steht im Prüfprotokoll (mail.*).",
				En: "No sending log per person: the core stores neither recipients nor sent messages; the address of a test mail is not stored. Only the setup of the club's mailbox is stored. Who changed it is in the audit log (mail.*).",
			},
			DataSubjects: text{De: "Die Person, deren Postfach oder Name eingetragen ist.", En: "The person whose mailbox or name is set up."},
			LegalBasis:   text{De: "Art. 6 Abs. 1 lit. f DSGVO.", En: "Art. 6(1)(f) GDPR."},
			Retention:    text{De: "Bis die Einrichtung gelöscht wird.", En: "Until the setup is deleted."},
			Recipients:   text{De: "Der eingetragene SMTP-Server.", En: "The SMTP server set up."},
		},
	},
}

// sectionRecords names the records of coreRecords each section shows in
// the report.
var sectionRecords = map[string][]string{
	"inbox":         {"inbox_deliveries", "inbox_consents", "inbox_prompts"},
	"notifications": {"notifications", "notification_mutes"},
	"push":          {"push_subscriptions", "push_queue"},
	"calendar":      {"calendar_events", "calendar_feeds"},
	"desk":          {"desk_tiles", "module_tiles"},
	"counters":      {"module_counters"},
	mailSection:     {"mail"},
}

// mailSection is the part of the report on e-mail; it has no file, since
// the core keeps no sending log per person.
const mailSection = "email"

// baseRecords are the records the part "core" of the report shows.
var baseRecords = []string{"members", "accounts", "external_identities", "audit_log"}

// recordsOf returns the records of coreRecords with the given IDs.
func recordsOf(ids []string) *recordsDoc {
	out := &recordsDoc{Contract: coreRecords.Contract, Module: coreRecords.Module}
	for _, id := range ids {
		for _, r := range coreRecords.Records {
			if r.ID == id {
				out.Records = append(out.Records, r)
			}
		}
	}
	return out
}

// coreRecordsJSON is core/records.json.
var coreRecordsJSON = func() []byte {
	b, err := json.MarshalIndent(coreRecords, "", "  ")
	if err != nil {
		panic(err)
	}
	return b
}()
