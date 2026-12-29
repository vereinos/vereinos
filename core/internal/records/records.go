// Package records holds the processings of the core in the form of
// vos-records.v2: the part of the core in the record of processing
// activities (Art. 30 GDPR) and in the access report (Art. 15 GDPR).
// Its types also read the answers of modules in vos-records.v1 and v2.
package records

import (
	"slices"
	"strings"
)

// Doc is an answer of vos-records.v1 or v2.
type Doc struct {
	Contract string `json:"contract"`
	Module   string `json:"module"`
	// TOMs are the module's measures on top of the core's (v2 only).
	TOMs    []Text   `json:"toms,omitzero"`
	Records []Record `json:"records"`
}

// Record is one processing.
type Record struct {
	ID             string `json:"id"`
	Storage        string `json:"storage"`
	Purpose        Text   `json:"purpose"`
	DataCategories Text   `json:"data_categories"`
	DataSubjects   Text   `json:"data_subjects"`
	LegalBasis     Text   `json:"legal_basis"`
	Retention      Text   `json:"retention"`
	RetentionDays  *int   `json:"retention_days"`
	Recipients     Text   `json:"recipients"`
	// RecipientCategories and ThirdCountryTransfers are given in v2 only;
	// nil there means v1, empty means none.
	RecipientCategories   []string   `json:"recipient_categories,omitzero"`
	ThirdCountryTransfers []Transfer `json:"third_country_transfers,omitzero"`
	// PurposeItems are details of the purpose, shown as a list below it.
	// Only the core fills them (WithMailKinds); vos-records has no such
	// field, so a module cannot send them.
	PurposeItems []Text `json:"purpose_items,omitzero"`
}

// Transfer is a transfer to a third country (vos-records.v2).
type Transfer struct {
	// Country is the ISO 3166-1 alpha-2 code.
	Country   string `json:"country"`
	Recipient Text   `json:"recipient"`
	// Safeguard is adequacy, scc, bcr or derogation.
	Safeguard string `json:"safeguard"`
	Details   Text   `json:"details"`
}

// Text is a text in German and English.
type Text struct {
	De string `json:"de"`
	En string `json:"en"`
}

// In returns the text in lang, German for any other language.
func (t Text) In(lang string) string {
	if lang == "en" {
		return t.En
	}
	return t.De
}

func days(n int) *int { return &n }

// Values of vos-records.v2 the core uses.
const (
	CategoryInternal    = "internal"
	CategoryProcessor   = "processor"
	CategoryThirdParty  = "third_party"
	CategoryAuthority   = "authority"
	SafeguardAdequacy   = "adequacy"
	SafeguardDerogation = "derogation"
)

const (
	pushContentDe = "Der Inhalt ist Ende-zu-Ende verschlüsselt (RFC 8291): Der Push-Dienst sieht Endpunkt, Größe und Zeitpunkt der Nachricht und die IP-Adresse des Servers, nicht den Inhalt."
	pushContentEn = "The content is end-to-end encrypted (RFC 8291): the push service sees the endpoint, size and time of the message and the IP address of the server, not the content."
)

// The transfers of the core to third countries follow
// docs/datenschutz/push.md and docs/datenschutz/anmeldung.md; change them
// together.
var (
	// The register of the Data Privacy Framework (dataprivacyframework.gov,
	// as of 2026-11) lists Google LLC and Microsoft Corporation as active;
	// Apple Inc. and Mozilla Corporation are not in it. The association has
	// no standard contractual clauses with them, so the transfer rests on the
	// explicit consent of Art. 49(1)(a) GDPR, which the push dialog asks for
	// (notifications.push.dialog.service and .consent; the version the
	// device consented to is stored with it, push.ConsentVersion).
	pushTransferDPF = Transfer{
		Country: "US",
		Recipient: Text{
			De: "Push-Dienste von Google LLC (Firebase Cloud Messaging) und Microsoft Corp. (Windows Push Notification Services)",
			En: "Push services of Google LLC (Firebase Cloud Messaging) and Microsoft Corp. (Windows Push Notification Services)",
		},
		Safeguard: SafeguardAdequacy,
		Details: Text{
			De: "Angemessenheitsbeschluss zum EU-US Data Privacy Framework vom 10. Juli 2023, beide Unternehmen zertifiziert (Stand 2026-11). " + pushContentDe,
			En: "Adequacy decision on the EU-US Data Privacy Framework of 10 July 2023, both companies certified (as of 2026-11). " + pushContentEn,
		},
	}
	pushTransferConsent = Transfer{
		Country: "US",
		Recipient: Text{
			De: "Push-Dienste von Apple Inc. (Safari) und Mozilla Corporation (Firefox)",
			En: "Push services of Apple Inc. (Safari) and Mozilla Corporation (Firefox)",
		},
		Safeguard: SafeguardDerogation,
		Details: Text{
			De: "Kein Angemessenheitsbeschluss: Beide Unternehmen sind nicht unter dem EU-US Data Privacy Framework zertifiziert (Stand 2026-11). Standardvertragsklauseln mit dem Verein gibt es nicht. Die Übermittlung erfolgt nur nach ausdrücklicher Einwilligung der Person beim Einschalten von Push, mit Hinweis auf das Drittland (Art. 49 Abs. 1 lit. a DSGVO). " + pushContentDe,
			En: "No adequacy decision: neither company is certified under the EU-US Data Privacy Framework (as of 2026-11). The association has no standard contractual clauses with them. The transfer happens only after the explicit consent of the person when turning on push, with a notice about the third country (Art. 49(1)(a) GDPR). " + pushContentEn,
		},
	}
	signInTransfer = Transfer{
		Country: "US",
		Recipient: Text{
			De: "Google LLC bzw. Microsoft Corp., wenn sich die Person mit diesem Anbieter anmeldet",
			En: "Google LLC or Microsoft Corp., if the person signs in with that provider",
		},
		Safeguard: SafeguardAdequacy,
		Details: Text{
			De: "Angemessenheitsbeschluss zum EU-US Data Privacy Framework vom 10. Juli 2023, beide Unternehmen zertifiziert; sonst Standardvertragsklauseln. Der Anbieter verarbeitet die Anmeldung in eigener Verantwortung; der Kern übermittelt nur Client-ID, Rücksprungadresse und Zufallswerte.",
			En: "Adequacy decision on the EU-US Data Privacy Framework of 10 July 2023, both companies certified; otherwise standard contractual clauses. The provider processes the sign-in under its own responsibility; the core sends only the client ID, the redirect address and random values.",
		},
	}
)

// Core are the processings of the core, in the form of vos-records.v2.
// The texts follow docs/datenschutz/anmeldung.md,
// docs/datenschutz/pruefprotokoll.md, docs/mitglieder.md, for the sections
// of the access report docs/datenschutz/{postfach,benachrichtigungen,push,
// kalender,kacheln,zaehler,e-mail}.md and, for the records only the record
// of processing activities shows, docs/datenschutz/{backup,
// mitgliederverzeichnis,auskunft,loeschung}.md, and for the export and
// import wizards docs/datenschutz/{export,import}.md, for the AI
// gateway docs/datenschutz/ki.md and for the department memberships
// docs/datenschutz/abteilungen.md; change them together.
// The access report takes the records it names (dataexport), so new ones
// go at the end.
//
// Categories: internal stands for authorised persons and installed
// modules alike, since modules belong to the same controller; the enum
// has no value for them, the text of Recipients names them. TOMs is
// empty: the measures of the core (ropa) apply.
var Core = &Doc{
	Contract: "vos-records.v2",
	Module:   "core",
	TOMs:     []Text{},
	Records: []Record{
		{
			ID:      "members",
			Storage: "members",
			Purpose: Text{
				De: "Mitgliederverwaltung: die Person erkennen und die Mitgliedschaft nachweisen (Stimmrecht, Beitragspflicht, Fristen).",
				En: "Membership administration: recognising the person and proving the membership (voting rights, duty to pay fees, periods).",
			},
			DataCategories: Text{De: "Kennung, Vorname, Nachname, Eintritts- und Austrittsdatum, Anlage- und Änderungszeitpunkt.", En: "Identifier, given name, family name, dates of joining and leaving, times of creation and change."},
			DataSubjects:   Text{De: "Mitglieder des Vereins.", En: "Members of the club."},
			LegalBasis:     Text{De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach der Satzung).", En: "Art. 6(1)(b) GDPR (membership under the statutes)."},
			Retention: Text{
				De: "Bis zum Austritt, danach so viele volle Kalenderjahre nach dem Austrittsjahr, wie der Verein eingestellt hat (Standard 3, regelmäßige Verjährung nach §§ 195, 199 BGB).",
				En: "Until leaving, then as many full calendar years after the year of leaving as the club has set (default 3, regular limitation period under §§ 195, 199 BGB).",
			},
			Recipients:            Text{De: "Keine. Einsicht nur für berechtigte Personen im Verein.", En: "None. Only authorised persons in the club can see the data."},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "accounts",
			Storage: "accounts",
			Purpose: Text{
				De: "Zugang zur Vereinsverwaltung nur für berechtigte Personen (Art. 32 DSGVO): Zugang, Anmeldung mit Passkey oder Authenticator-App, Sitzungen, Funktionen.",
				En: "Access to the club administration for authorised persons only (Art. 32 GDPR): account, sign-in with passkey or authenticator app, sessions, roles.",
			},
			DataCategories: Text{
				De: "Zugangskennung, selbst gewählter Anzeigename, gewählte Sprache, Anlagezeitpunkt, Sperre, Passkeys (Name, Anlage, letzte Nutzung; öffentlicher Schlüssel), ob eine Authenticator-App eingerichtet ist, Sitzungen (Beginn, letzte Nutzung, bei „angemeldet bleiben“ eine grobe Gerätebezeichnung wie „Android · Chrome“), Funktionen (direkt oder über eine Gruppe des Mitglieds, berechnet, nicht gespeichert), Funktionen mit Geltungsbereich (Funktion, Abteilung und Zeitpunkt der Vergabe; gelten für die Mitglieder der Abteilung und ihrer Unterabteilungen, gespeichert bis zum Entziehen oder bis zur Sperre oder Löschung des Zugangs; der Name der Abteilung kann auf besondere Kategorien nach Art. 9 DSGVO hinweisen). Offene Einladungen: Mitglied, Kennung des einladenden Zugangs (beim Einlösen wird gegen diesen Zugang erneut geprüft), Anlage und Ablauf; gelöscht mit dem Einlösen, Widerruf oder Ablauf.",
				En: "Account identifier, self-chosen display name, chosen language, time of creation, lock, passkeys (name, creation, last use; public key), whether an authenticator app is set up, sessions (start, last use, with “stay signed in” a coarse device label such as “Android · Chrome”), roles (directly or through a group of the member, computed, not stored), roles with a scope (role, department and time of assignment; they apply to the members of the department and its sub-departments, stored until withdrawn or until the account is locked or deleted; the name of the department can hint at special categories under Art. 9 GDPR). Open invitations: member, identifier of the inviting account (redeeming checks against that account again), creation and expiry; deleted when redeemed, revoked or expired.",
			},
			DataSubjects: Text{De: "Personen mit einem Zugang in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis: Text{
				De: "Art. 6 Abs. 1 lit. f DSGVO (sichere Verwaltung) und lit. c in Verbindung mit Art. 32 DSGVO.",
				En: "Art. 6(1)(f) GDPR (secure administration) and (c) in conjunction with Art. 32 GDPR.",
			},
			Retention: Text{
				De: "Bis zur Löschung des Zugangs. Sitzungen enden nach 2 Stunden ohne Nutzung, spätestens nach 12 Stunden; mit „angemeldet bleiben“ nach 90 Tagen ohne Nutzung, spätestens 180 Tage nach der letzten Bestätigung mit Passkey oder Code. Abmelden, Widerruf und Sperre löschen sie sofort.",
				En: "Until the account is deleted. Sessions end after 2 hours without use, after 12 hours at the latest; with “stay signed in” after 90 days without use, 180 days after the last confirmation with a passkey or code at the latest. Signing out, revoking and locking delete them at once.",
			},
			Recipients: Text{
				De: "Module, an denen sich die Person anmeldet, erhalten eine je Modul verschiedene pseudonyme Kennung, den Anzeigenamen, ihre Rechte im Modul, falls gewählt die Sprache des Zugangs und bei einem Gast die Angabe vos_guest (Art des Zugangs).",
				En: "Modules the person signs in to receive a pseudonymous identifier that differs per module, the display name, the person's rights in the module, if chosen the account language, and for a guest the claim vos_guest (kind of account).",
			},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "helpers",
			Storage: "helper_relations",
			Purpose: Text{
				De: "Zusammenarbeit eines Mitglieds mit selbst gewählten Helfern in Modulen, auch ohne Mitgliedschaft (Gäste): Beziehungen „Meine Helfer“, Einmal-Links zum Einladen und Anmelden auf dem Handy, Gastzugänge.",
				En: "Collaboration of a member with helpers of their choice in modules, also without membership (guests): relations “My helpers”, one-time links to invite and to sign in on the phone, guest accounts.",
			},
			DataCategories: Text{
				De: "Beziehung (Kennungen von Gastgeber und Helfer, seit wann, Notiz des Gastgebers), Gast-Links (Prüfwert des Links, Gastgeber, Gedächtnisstütze, Ablauf), Zeitpunkte erzeugter Links für das Tageslimit; beim Gast: selbst gewählter Anzeigename, Geräte-Sitzung mit grober Gerätebezeichnung, optional Passkeys, Ende der letzten Beziehung. Kein Kontaktweg.",
				En: "Relation (identifiers of host and helper, since when, note of the host), guest links (check value of the link, host, reminder, expiry), times of created links for the daily limit; for a guest: self-chosen display name, device session with a coarse device label, optional passkeys, end of the last relation. No contact address.",
			},
			DataSubjects: Text{De: "Mitglieder, die Helfer einladen; Helfer (Gäste und Mitglieder).", En: "Members who invite helpers; helpers (guests and members)."},
			LegalBasis: Text{
				De: "Gastzugang und Sitzung: Art. 6 Abs. 1 lit. b DSGVO (Nutzung, durch Annahme freiwillig); Beziehung, Notiz, Gerätebezeichnung für den Gastgeber und Weitergabe an Module: lit. f (Zusammenarbeit, die das Mitglied angestoßen und der Helfer angenommen hat; Schutz vor abgefangenen Links).",
				En: "Guest account and session: Art. 6(1)(b) GDPR (use, voluntary by accepting); relation, note, device label for the host and passing on to modules: (f) (collaboration the member started and the helper accepted; protection against intercepted links).",
			},
			Retention: Text{
				De: "Einladung 7 Tage, Anmeldelink 24 Stunden (danach gelöscht), Zeitpunkte erzeugter Links 24 Stunden; Beziehung bis Gastgeber oder Helfer sie beenden, das Mitglied austritt oder gelöscht wird; Sitzung eines Gasts 90 Tage ohne Nutzung, höchstens 180 Tage ab Einlösen bzw. Passkey-Bestätigung; ein Gast ohne Beziehung wird gesperrt und 7 Tage später gelöscht.",
				En: "Invitation 7 days, sign-in link 24 hours (deleted afterwards), times of created links 24 hours; relation until host or helper ends it or the member leaves or is erased; session of a guest 90 days without use, at most 180 days after redemption or passkey confirmation; a guest without relation is locked and deleted 7 days later.",
			},
			Recipients: Text{
				De: "Der Gastgeber sieht Anzeigename, Notiz, Gerätebezeichnungen und ob ein Passkey eingerichtet ist; weitere Gastgeber desselben Gasts sehen den Anzeigenamen des Haupt-Gastgebers und erhalten Hinweise mit dem Namen des Gastgebers, der einen Anmeldelink erzeugt hat; die Administration sieht Gastzugänge und die Zahl ihrer Gastgeber. Module mit der Berechtigung core.helpers.read, die die Administration bei Installation oder Update bestätigt hat, erhalten die Beziehungen von Gastgebern mit einem Recht im Modul, auch Beziehungen zwischen Mitgliedern („wer mit wem zusammenarbeitet“); die eingebaute Funktion Administration hat jedes Recht jedes Moduls, Beziehungen einer Person mit Administration als Gastgeber gehen deshalb an jedes Modul mit core.helpers.read: je Modul verschiedene pseudonyme Kennungen von Gastgeber und Helfer, Anzeigename des Helfers und ob er Gast ist; Gäste nur, wenn die Administration Gast-Rechte des Moduls bestätigt hat. Keine Notiz, keine Geräte, keine Zugangs- oder Mitglieds-ID. Ein Gast meldet sich nur an Modulen an, in denen er ein wirksames Gast-Recht hat; das Modul erhält dann vos_guest und nur diese Gast-Rechte, berechnet bei jedem Abruf, nie gespeichert.",
				En: "The host sees display name, note, device labels and whether a passkey is set up; further hosts of the same guest see the display name of the primary host and receive notices with the name of the host who created a sign-in link; the administration sees guest accounts and the number of their hosts. Modules with the permission core.helpers.read, confirmed by the administration when adding or updating them, receive the relations of hosts with a right in the module, relations between members included (“who works with whom”); the built-in administration role has every right of every module, so the relations of a person with administration as host go to every module with core.helpers.read: identifiers of host and helper that differ per module, the display name of the helper and whether the helper is a guest; guests only if the administration confirmed guest rights of the module. No note, no devices, no account or member identifier. A guest signs in only to modules where it has an effective guest right; the module then receives vos_guest and only those guest rights, computed at every request, never stored.",
			},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "external_identities",
			Storage: "external_identities",
			Purpose: Text{
				De: "Anmeldung über einen externen Anbieter (z. B. Google, Microsoft), wenn die Person ihn verknüpft hat.",
				En: "Sign-in through an external provider (e.g. Google, Microsoft) if the person has linked one.",
			},
			DataCategories: Text{
				De: "Anbieter, pseudonyme Kennung beim Anbieter (in dieser Auskunft weggelassen; die Administration gibt sie auf Antrag aus), Anlage, letzte Nutzung.",
				En: "Provider, pseudonymous identifier at the provider (left out of this report; the administration provides it on request), creation, last use.",
			},
			DataSubjects:          Text{De: "Personen, die einen externen Anbieter verknüpft haben.", En: "Persons who have linked an external provider."},
			LegalBasis:            Text{De: "Art. 6 Abs. 1 lit. b und f DSGVO.", En: "Art. 6(1)(b) and (f) GDPR."},
			Retention:             Text{De: "Bis die Person die Verknüpfung löst oder der Zugang gelöscht wird.", En: "Until the person removes the link or the account is deleted."},
			Recipients:            Text{De: "Der Anbieter verarbeitet die Anmeldung in eigener Verantwortung.", En: "The provider processes the sign-in under its own responsibility."},
			RecipientCategories:   []string{CategoryThirdParty},
			ThirdCountryTransfers: []Transfer{signInTransfer},
		},
		{
			ID:      "audit_log",
			Storage: "audit_log",
			Purpose: Text{
				De: "Nachweis, wer wann welche Verwaltungsaktion ausgelöst hat (Art. 5 Abs. 2 DSGVO), und Erkennen von Missbrauch (Art. 32 DSGVO).",
				En: "Proof of who triggered which administrative action when (Art. 5(2) GDPR) and detection of misuse (Art. 32 GDPR).",
			},
			DataCategories: Text{
				De: "Zeitpunkt, Art und Kennung des Auslösers, Aktion, Art und Kennung des Ziels, knappe Details ohne Namen. In dieser Auskunft fehlen Kennungen anderer Personen und die Details.",
				En: "Time, type and identifier of the actor, action, type and identifier of the target, brief details without names. This report leaves out identifiers of other persons and the details.",
			},
			DataSubjects: Text{De: "Personen, die eine Verwaltungsaktion auslösen oder die sie betrifft.", En: "Persons who trigger an administrative action or whom it concerns."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. c DSGVO (Art. 5 Abs. 2 und Art. 32) und lit. f.", En: "Art. 6(1)(c) GDPR (Art. 5(2) and Art. 32) and (f)."},
			Retention: Text{
				De: "365 Tage (Standard; der Verein kann 90 Tage bis 3 Jahre einstellen), danach automatisch gelöscht.",
				En: "365 days (default; the club can set 90 days to 3 years), then deleted automatically.",
			},
			RetentionDays:         days(365),
			Recipients:            Text{De: "Keine. Einsicht nur für berechtigte Personen im Verein.", En: "None. Only authorised persons in the club can see the entries."},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "inbox_deliveries",
			Storage: "inbox_deliveries",
			Purpose: Text{
				De: "Rechtlich wichtige Dokumente des Vereins (Einladung, Beitragsbescheid, Kündigungsbestätigung) zustellen und nachweisen, was wann auf welchem Weg zugestellt wurde.",
				En: "Delivering legally relevant documents of the club (invitation, fee notice, confirmation of termination) and proving what was delivered when and how.",
			},
			DataCategories: Text{
				De: "Dokument (Absender, Art, Titel je Sprache, Dateiname, Größe, Inhalt des PDFs), Zustellung (Weg, Grund, Zeitpunkte von Zustellung, Hinweis, Öffnen, Druckliste und Post) und die Schritte des Zustellprotokolls. In dieser Auskunft fehlen die Prüfwerte und aus den Schritten alle Angaben außer Weg, Grund und wer eine Einwilligung erfasst hat.",
				En: "Document (sender, kind, title per language, file name, size, content of the PDF), delivery (way, reason, times of delivery, hint, opening, print list and post) and the steps of the delivery protocol. This report leaves out the proof values and every detail of the steps except way, reason and who recorded a consent.",
			},
			DataSubjects: Text{De: "Mitglieder des Vereins, mit und ohne Zugang.", En: "Members of the club, with and without an account."},
			LegalBasis: Text{
				De: "Art. 6 Abs. 1 lit. b DSGVO (Zustellung der Vereinsdokumente) und lit. c bzw. f (Nachweis der Zustellung, gesetzliche Aufbewahrung).",
				En: "Art. 6(1)(b) GDPR (delivery of the club's documents) and (c) or (f) (proof of delivery, statutory retention).",
			},
			Retention: Text{
				De: "Bis 31.12. des Zustelljahres + 3 Jahre (Standard, bis zu 10 Jahre für steuerlich relevante Dokumente), auch nach Löschung des Mitglieds; dann tägliche Bereinigung.",
				En: "Until 31 December of the year of delivery plus 3 years (default, up to 10 years for tax-relevant documents), also after the member is erased; then the daily purge.",
			},
			Recipients: Text{
				De: "Das Mitglied über seinen Zugang; der Vorstand mit dem Recht für das Postfach (Druckliste, Zustellprotokoll, PDF). Module erfahren nur die ID ihres eigenen Dokuments.",
				En: "The member through the account; the board with the right for the inbox (print list, delivery protocol, PDF). Modules learn only the ID of their own document.",
			},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "inbox_consents",
			Storage: "inbox_consents",
			Purpose: Text{De: "Den Weg der Zustellung festlegen: digital mit Einwilligung, sonst per Post.", En: "Choosing the way of delivery: digital with consent, else by post."},
			DataCategories: Text{
				De: "Seit wann die Einwilligung besteht, erfasst durch die Person selbst oder den Vorstand, und die Ereignisse „erteilt“ und „widerrufen“.",
				En: "Since when the consent exists, recorded by the person or by the board, and the events \"given\" and \"withdrawn\".",
			},
			DataSubjects: Text{De: "Mitglieder des Vereins.", En: "Members of the club."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. b DSGVO; keine Einwilligung im Sinne der DSGVO, sondern die Wahl des Zustellwegs.", En: "Art. 6(1)(b) GDPR; not a consent within the meaning of the GDPR but the choice of the way of delivery."},
			Retention: Text{
				De: "Bis zum Widerruf, spätestens mit dem Mitglied; die Ereignisse bis 31.12. des Jahres + 10 Jahre.",
				En: "Until withdrawn, at the latest with the member; the events until 31 December of the year plus 10 years.",
			},
			Recipients:            Text{De: "Der Vorstand mit dem Recht für das Postfach.", En: "The board with the right for the inbox."},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:                    "inbox_prompts",
			Storage:               "inbox_prompts",
			Purpose:               Text{De: "Erinnerung an die digitale Zustellung auf dem Schreibtisch oder keine.", En: "Reminder of digital delivery on the desk, or none."},
			DataCategories:        Text{De: "Wahl im Assistenten („später“ oder „nicht mehr fragen“) und Zeitpunkt.", En: "Choice in the wizard (\"later\" or \"do not ask again\") and time."},
			DataSubjects:          Text{De: "Personen mit einem Zugang in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis:            Text{De: "Art. 6 Abs. 1 lit. f DSGVO.", En: "Art. 6(1)(f) GDPR."},
			Retention:             Text{De: "Bis die Person die Wahl ändert, längstens mit dem Zugang.", En: "Until the account changes the choice, at the latest with the account."},
			Recipients:            Text{De: "Keine.", En: "None."},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "notifications",
			Storage: "notifications",
			Purpose: Text{De: "Hinweis an den Zugang, dass etwas ansteht, in der Glocke, auf dem Schreibtisch und in der Liste.", En: "Telling the account that something is due, in the bell, on the desk and in the list."},
			DataCategories: Text{
				De: "Quelle, Art, Wichtigkeit, Titel und Text je Sprache, Link, Zeitpunkte von Eingang und Lesen.",
				En: "Source, kind, importance, title and text per language, link, times of arrival and reading.",
			},
			DataSubjects: Text{De: "Personen mit einem Zugang in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. b bzw. f DSGVO.", En: "Art. 6(1)(b) or (f) GDPR."},
			Retention: Text{
				De: "90 Tage ab Eingang, gelesen oder nicht; je Zugang höchstens 500; sofort mit dem Zugang.",
				En: "90 days from arrival, read or not; at most 500 per account; at once with the account.",
			},
			RetentionDays:         days(90),
			Recipients:            Text{De: "Nur der Zugang selbst.", En: "Only the account itself."},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:                    "notification_mutes",
			Storage:               "notification_mutes",
			Purpose:               Text{De: "Nur die Benachrichtigungen bekommen, die die Person will.", En: "Getting only the notifications the account wants."},
			DataCategories:        Text{De: "Stummgeschaltete Quelle und Art („*“ für die ganze Quelle).", En: "Muted source and kind (\"*\" for the whole source)."},
			DataSubjects:          Text{De: "Personen mit einem Zugang in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis:            Text{De: "Art. 6 Abs. 1 lit. b bzw. f DSGVO.", En: "Art. 6(1)(b) or (f) GDPR."},
			Retention:             Text{De: "Bis die Person sie aufhebt oder der Zugang gelöscht wird.", En: "Until the account lifts it or is deleted."},
			Recipients:            Text{De: "Keine.", En: "None."},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "push_subscriptions",
			Storage: "push_subscriptions",
			Purpose: Text{De: "Ein Gerät meldet sich, wenn eine Benachrichtigung eingeht (Web-Push).", En: "A device reports when a notification arrives (web push)."},
			DataCategories: Text{
				De: "Gerätebezeichnung, Sprache, Push-Endpunkt und Schlüssel des Browsers, Zeitpunkte von Einschalten, letzter Meldung und letzter Zustellung, Fassung und Zeitpunkt der Einwilligung (Nachweis nach Art. 7 Abs. 1 DSGVO). In dieser Auskunft steht vom Endpunkt nur der Host des Push-Dienstes; Endpunkt-URL und Schlüssel fehlen, weil jeder mit ihnen an das Gerät senden könnte.",
				En: "Device label, language, push endpoint and keys of the browser, times of switching on, last report and last delivery, version and time of the consent (proof under Art. 7(1) GDPR). This report names only the host of the push service; endpoint URL and keys are left out, since anyone could push to the device with them.",
			},
			DataSubjects: Text{De: "Personen mit einem Zugang, die Push auf einem Gerät eingeschaltet haben.", En: "Persons with an account who switched on push on a device."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. a DSGVO (Einwilligung je Gerät).", En: "Art. 6(1)(a) GDPR (consent per device)."},
			Retention: Text{
				De: "Bis die Person das Gerät abmeldet; 180 Tage nach der letzten Meldung der App; höchstens 10 je Zugang; sofort mit dem Zugang.",
				En: "Until the person signs the device off; 180 days after the last report of the app; at most 10 per account; at once with the account.",
			},
			Recipients: Text{
				De: "Der Push-Dienst des Browser-Herstellers (Google, Apple, Mozilla, Microsoft), auch außerhalb der EU; er sieht den Endpunkt, nicht den Inhalt.",
				En: "The push service of the browser maker (Google, Apple, Mozilla, Microsoft), also outside the EU; it sees the endpoint, not the content.",
			},
			RecipientCategories:   []string{CategoryThirdParty},
			ThirdCountryTransfers: []Transfer{pushTransferDPF, pushTransferConsent},
		},
		{
			ID:      "push_queue",
			Storage: "push_queue",
			Purpose: Text{De: "Push zustellen, auch nach einem Neustart oder Ausfall des Push-Dienstes.", En: "Delivering a push, also after a restart or an outage of the push service."},
			DataCategories: Text{
				De: "Verweis auf Benachrichtigung und Gerät, Versuche, Zeitpunkte. Diese Auskunft nennt nur die Anzahl, weil die Einträge höchstens 24 Stunden leben.",
				En: "Reference to notification and device, attempts, times. This report gives only the number, since the entries live 24 hours at most.",
			},
			DataSubjects:          Text{De: "Personen mit einem Zugang, die Push eingeschaltet haben.", En: "Persons with an account who switched on push."},
			LegalBasis:            Text{De: "Art. 6 Abs. 1 lit. a DSGVO.", En: "Art. 6(1)(a) GDPR."},
			Retention:             Text{De: "Bis zur Zustellung, höchstens 24 Stunden.", En: "Until delivered, 24 hours at most."},
			RetentionDays:         days(1),
			Recipients:            Text{De: "Keine.", En: "None."},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "calendar_events",
			Storage: "calendar_events",
			Purpose: Text{
				De: "Termine aus den Modulen und Termine, die der Verein selbst einträgt (Herkunft „Verwaltung des Vereins“), an einer Stelle zeigen.",
				En: "Showing the events of the modules and those the club enters itself (origin “administration of the club”) in one place.",
			},
			DataCategories: Text{
				De: "Termine nur für diesen Zugang: Modul oder „core“ für Vereinstermine, Schlüssel, Titel und Text je Sprache, Ort, Link, Beginn und Ende, Zeitpunkt der letzten Änderung. Termine für Funktionen oder alle sind keine Daten über die Person und fehlen hier.",
				En: "Events for this account alone: module or “core” for club events, key, title and text per language, place, link, start and end, time of the last change. Events for roles or everybody are no data about the person and are left out here.",
			},
			DataSubjects: Text{De: "Personen mit einem Zugang in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. b bzw. f DSGVO.", En: "Art. 6(1)(b) or (f) GDPR."},
			Retention:    Text{De: "90 Tage nach Ende; sofort mit dem Zugang.", En: "90 days after the end; at once with the account."},
			Recipients: Text{
				De: "Der Zugang selbst, bei Vereinsterminen Personen mit dem Recht „Termine pflegen“, wer seinen Abo-Link kennt, und KI-Anwendungen, die die Person selbst verbindet.",
				En: "The account itself, for club events persons with the right “Manage events”, whoever knows its subscription link, and AI applications the account connects itself.",
			},
			RecipientCategories:   []string{CategoryThirdParty},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "calendar_feeds",
			Storage: "calendar_feeds",
			Purpose: Text{De: "Die Kalender-App des Zugangs mit seinen Terminen versorgen.", En: "Supplying the calendar app of the account with its events."},
			DataCategories: Text{
				De: "Ob ein Abo-Link besteht und seit wann; der Prüfwert des Links fehlt in dieser Auskunft.",
				En: "Whether a subscription link exists and since when; the check value of the link is left out of this report.",
			},
			DataSubjects:          Text{De: "Personen mit einem Zugang in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis:            Text{De: "Art. 6 Abs. 1 lit. b bzw. f DSGVO; freiwillig.", En: "Art. 6(1)(b) or (f) GDPR; voluntary."},
			Retention:             Text{De: "Bis die Person ihn widerruft oder neu erzeugt, längstens mit dem Zugang.", En: "Until the account revokes or renews it, at the latest with the account."},
			Recipients:            Text{De: "Die Kalender-App des Zugangs und ihr Cloud-Dienst.", En: "The calendar app of the account and its cloud service."},
			RecipientCategories:   []string{CategoryThirdParty},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:                    "desk_tiles",
			Storage:               "desk_tiles",
			Purpose:               Text{De: "Den eigenen Schreibtisch so zeigen, wie die Person ihn angeordnet hat.", En: "Showing the own desk as the account arranged it."},
			DataCategories:        Text{De: "Kachel, Position und ob sie ausgeblendet ist.", En: "Tile, position and whether it is hidden."},
			DataSubjects:          Text{De: "Personen mit einem Zugang in VereinOS.", En: "Persons with an account in VereinOS."},
			LegalBasis:            Text{De: "Art. 6 Abs. 1 lit. f DSGVO.", En: "Art. 6(1)(f) GDPR."},
			Retention:             Text{De: "Bis die Person die Anordnung ändert, längstens mit dem Zugang.", En: "Until the account changes the layout, at the latest with the account."},
			Recipients:            Text{De: "Keine.", En: "None."},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "module_tiles",
			Storage: "module_tiles",
			Purpose: Text{De: "Auf dem Schreibtisch zeigen, was in einem Modul für den Zugang ansteht.", En: "Showing on the desk what is due in a module for the account."},
			DataCategories: Text{
				De: "Modul, Art, Inhalt (Titel, Zahl, kurze Liste oder Termin, Link), Zeitpunkt des letzten Aufrufs und Ablaufzeit; auch abgelaufene Zeilen, die noch nicht bereinigt sind.",
				En: "Module, type, content (title, number, short list or event, link), time of the last call and expiry; also expired rows not purged yet.",
			},
			DataSubjects:          Text{De: "Personen mit einem Zugang, die ein Modul mit Kachel sehen dürfen.", En: "Persons with an account who may see a module with a tile."},
			LegalBasis:            Text{De: "Art. 6 Abs. 1 lit. b bzw. f DSGVO.", En: "Art. 6(1)(b) or (f) GDPR."},
			Retention:             Text{De: "Bis zur Ablaufzeit (5 Minuten bis 7 Tage), dann tägliche Bereinigung; sofort mit dem Zugang.", En: "Until the expiry (5 minutes to 7 days), then the daily purge; at once with the account."},
			Recipients:            Text{De: "Nur der Zugang selbst.", En: "Only the account itself."},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "module_counters",
			Storage: "module_counters",
			Purpose: Text{De: "In der oberen Leiste zeigen, wie viele ungelesene Einträge ein Modul für den Zugang hat.", En: "Showing in the top bar how many unread entries a module has for the account."},
			DataCategories: Text{
				De: "Modul, Zähler, Zahl, Zeitpunkt der letzten Meldung und Ablaufzeit; auch abgelaufene Zeilen, die noch nicht bereinigt sind.",
				En: "Module, counter, number, time of the last report and expiry; also expired rows not purged yet.",
			},
			DataSubjects: Text{De: "Personen mit einem Zugang, die ein Modul mit Zähler sehen dürfen.", En: "Persons with an account who may see a module with a counter."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. b bzw. f DSGVO.", En: "Art. 6(1)(b) or (f) GDPR."},
			Retention: Text{
				De: "Höchstens 7 Tage nach der letzten Meldung, eine Meldung von 0 löscht sofort; sofort mit dem Zugang.",
				En: "At most 7 days after the last report, a report of 0 deletes at once; at once with the account.",
			},
			Recipients:            Text{De: "Der Zugang selbst; Module, die die Person im Browser geöffnet hat, sehen die Zahl.", En: "The account itself; modules the account opened in the browser see the number."},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "mail",
			Storage: "mail_settings",
			Purpose: Text{De: "Versand von Nachrichten des Vereins über sein eigenes E-Mail-Postfach: Einladungslinks an die beim Mitglied hinterlegte Adresse und die Test-Mail.", En: "Sending messages of the club through its own mailbox: invitation links to the address stored with the member, and the test mail."},
			DataCategories: Text{
				De: "Gespeichert ist die Einrichtung des Vereinspostfachs; wer sie geändert hat, steht im Prüfprotokoll (mail.*). Für eine Einladungs-Mail liest der Kern die Adresse aus dem Mitgliedsfeld E-Mail (member_email) und gibt sie mit Einladungslink, Vereinsname und Ablaufdatum an das Postfach weiter. Der Kern speichert weder Empfänger noch Nachrichten: Die Einladungs-Mail wartet nur im Arbeitsspeicher, bis sie versandt ist, und das Ergebnis bleibt dort 24 Stunden. Das Prüfprotokoll vermerkt nur, wer welches Mitglied eingeladen hat, und das Endergebnis des Versands (invite.mail). Die Adresse einer Test-Mail wird nicht gespeichert.",
				En: "Stored is the setup of the club's mailbox; who changed it is in the audit log (mail.*). For an invitation mail the core reads the address from the member field e-mail (member_email) and hands it with the invitation link, club name and expiry to the mailbox. The core stores neither recipients nor messages: the invitation mail waits in memory only until it is sent, and its result stays there for 24 hours. The audit log notes only who invited which member and the end result of the delivery (invite.mail). The address of a test mail is not stored.",
			},
			DataSubjects:          Text{De: "Die Person, deren Postfach oder Name eingetragen ist; eingeladene Mitglieder.", En: "The person whose mailbox or name is set up; invited members."},
			LegalBasis:            Text{De: "Art. 6 Abs. 1 lit. b und f DSGVO (Einladung zum eigenen Zugang des Mitglieds).", En: "Art. 6(1)(b) and (f) GDPR (invitation to the member's own access)."},
			Retention:             Text{De: "Einrichtung: bis sie gelöscht wird. Nachrichten werden nicht gespeichert; der Eintrag invite.mail folgt der Frist des Prüfprotokolls.", En: "Setup: until it is deleted. Messages are not stored; the entry invite.mail follows the retention of the audit log."},
			Recipients:            Text{De: "Der Anbieter des Vereinspostfachs (eingetragener SMTP-Server).", En: "The provider of the club's mailbox (the SMTP server set up)."},
			RecipientCategories:   []string{CategoryProcessor},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "mail_broadcast",
			Storage: "mail_broadcasts",
			Purpose: Text{
				De: "Rundmails des Vereins an die Mitglieder einer Abteilung (mit Unterabteilungen) oder einer Gruppe, je Mitglied eine eigene Nachricht über das Vereinspostfach; Pflichtmitteilungen nach der Satzung (etwa die Einladung zur Mitgliederversammlung) an alle aktiven Mitglieder, und nach Satzung oder Abteilungsordnung durch Abteilungsleitungen mit eigenem Recht an die Mitglieder ihrer Abteilung; der Widerspruch eines Mitglieds gegen Rundmails (Art. 21 DSGVO).",
				En: "Club mail to the members of a department (with its sub-departments) or of a group, one message per member through the club's mailbox; mandatory notices under the statutes (such as the invitation to the general meeting) to every active member, and under the statutes or the rules of a department by department heads with a separate right to the members of their department; the objection of a member to club mail (Art. 21 GDPR).",
			},
			DataCategories: Text{
				De: "Je Versandlauf: Ziel (Abteilung, Gruppe oder ganzer Verein), ob Pflichtmitteilung und ihre Grundlage (im Prüfprotokoll), Kennung des sendenden Zugangs, Sprache, Status, Zähler (Empfänger, gesendet, fehlgeschlagen, ausgelassen wegen Widerspruch oder fehlender Adresse), Anlage- und Endzeitpunkt, Zeitpunkt des Anhaltens. Betreff und Text nur, bis der Lauf endet; die Warteschlange enthält nur Kennungen der Mitglieder, nach einem vorübergehenden Fehler mit Zahl der Versuche und frühestem neuen Versuch. Die Adresse liest der Kern erst beim Versand jeder Mail aus dem Mitgliedsfeld E-Mail (member_email) und speichert sie nicht. Widerspruch: Mitglied, Zeitpunkt und Weg (Link in der Mail, Verwaltung auf Wunsch des Mitglieds oder das Mitglied selbst unter Meine Daten). Hinweis: Der Name einer Abteilung oder Gruppe kann auf besondere Kategorien hindeuten (Art. 9 DSGVO).",
				En: "Per run: target (department, group or the whole club), whether it is a mandatory notice and its basis (in the audit log), identifier of the sending account, language, status, counters (recipients, sent, failed, left out for an objection or a missing address), times of creation and end, time of a pause. Subject and text only until the run ends; the queue holds identifiers of members only, after a temporary failure with the number of tries and the earliest next try. The core reads the address from the member field e-mail (member_email) only when it sends each mail and does not store it. Objection: member, time and way (link in the mail, the club on the member's request, or the member itself under My data). Note: the name of a department or group can hint at special categories (Art. 9 GDPR).",
			},
			DataSubjects: Text{De: "Mitglieder der Abteilung oder Gruppe; die sendende Person.", En: "Members of the department or group; the sending person."},
			LegalBasis: Text{
				De: "Art. 6 Abs. 1 lit. f DSGVO (berechtigtes Interesse an der Organisation des Vereins), soweit nicht schon Mitgliedschaftspflicht (lit. b); Widerspruch nach Art. 21 jederzeit über den Link in jeder Rundmail oder unter Meine Daten. Pflichtmitteilungen nach der Satzung oder Abteilungsordnung: Art. 6 Abs. 1 lit. b (Mitgliedschaft), deshalb ohne Widerspruchsfilter. Widerspruch: Art. 6 Abs. 1 lit. c (Art. 21 Abs. 3).",
				En: "Art. 6(1)(f) GDPR (legitimate interest in organising the club), where it is not already a duty of membership ((b)); objection under Art. 21 at any time through the link in every club mail or under My data. Mandatory notices under the statutes or the rules of a department: Art. 6(1)(b) (membership), hence without the objection filter. Objection: Art. 6(1)(c) (Art. 21(3)).",
			},
			Retention: Text{
				De: "Betreff und Text bis zum Ende des Laufs, die Warteschlange ebenso; ein angehaltener Lauf wird nach 30 Tagen abgebrochen und sein Inhalt gelöscht; Läufe mit Zählern 1 Jahr. Der Widerspruch bleibt, solange das Mitglied gespeichert ist, und wird mit ihm gelöscht. Einträge im Prüfprotokoll (mail.broadcast*, mail.objection) folgen dessen Frist. Sicherungen enthalten die Daten bis zu 14 Tage länger.",
				En: "Subject and text until the run ends, the queue as well; a paused run is cancelled after 30 days and its content deleted; runs with counters 1 year. The objection stays as long as the member is stored and is erased with it. Entries of the audit log (mail.broadcast*, mail.objection) follow its retention. Backups hold the data up to 14 days longer.",
			},
			RetentionDays: days(365),
			Recipients: Text{
				De: "Der Anbieter des Vereinspostfachs (eingetragener SMTP-Server) erhält je Mail Adresse, Betreff und Text. Im Verein sieht die sendende Person nur Zahlen, keine Namen oder Adressen.",
				En: "The provider of the club's mailbox (the SMTP server set up) receives address, subject and text of each mail. In the club the sending person sees numbers only, no names or addresses.",
			},
			RecipientCategories:   []string{CategoryProcessor},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      MailModuleID,
			Storage: "mail_module_messages",
			Purpose: Text{
				De: "E-Mails von Modulen an einzelne Mitglieder über das Vereinspostfach (Recht core.mail.send), etwa Vorabankündigung und Zahlungserinnerung eines Beitragsmoduls; das Modul nennt das Mitglied nur unter seinem Pseudonym und sieht die Adresse nie.",
				En: "Mail of modules to single members through the club's mailbox (permission core.mail.send), such as the pre-notification and payment reminder of a fee module; the module names the member by its pseudonym only and never sees the address.",
			},
			DataCategories: Text{
				De: "Je Nachricht: Modul, Art der Mail (sofern das Modul eine im Manifest angemeldete nennt), Mitglied, Schlüssel des Moduls, Sprache, Status (wartend, gesendet, fehlgeschlagen, keine Adresse), Fehlercode, Zahl der Versuche, Anlage- und Endzeitpunkt. Betreff und Text nur, bis die Nachricht erledigt ist. Die Adresse liest der Kern erst beim Versand aus dem Mitgliedsfeld E-Mail (member_email) und speichert sie nicht.",
				En: "Per message: module, kind of mail (if the module names one declared in its manifest), member, key of the module, language, status (queued, sent, failed, no address), error code, number of tries, times of creation and end. Subject and text only until the message is done. The core reads the address from the member field e-mail (member_email) only when it sends and does not store it.",
			},
			DataSubjects: Text{De: "Mitglieder, denen ein Modul schreibt.", En: "Members a module writes to."},
			LegalBasis: Text{
				De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft oder Vertrag, etwa Beitragseinzug) und lit. c (Vorabankündigung einer Lastschrift); den Zweck nennt das Verarbeitungsverzeichnis des Moduls. Rundmail-Widersprüche gelten nicht, es sind Einzelmitteilungen.",
				En: "Art. 6(1)(b) GDPR (membership or contract, such as fee collection) and (c) (pre-notification of a direct debit); the record of the module names the purpose. Objections to club mail do not apply; these are single notices.",
			},
			Retention: Text{
				De: "Betreff und Text bis die Nachricht gesendet ist oder endgültig scheitert; die Statuszeile 90 Tage, mit dem Mitglied sofort. Einträge im Prüfprotokoll (mail.module_send) folgen dessen Frist. Sicherungen enthalten die Daten bis zu 14 Tage länger.",
				En: "Subject and text until the message is sent or fails for good; the status row 90 days, with the member at once. Entries of the audit log (mail.module_send) follow its retention. Backups hold the data up to 14 days longer.",
			},
			RetentionDays: days(90),
			Recipients: Text{
				De: "Der Anbieter des Vereinspostfachs (eingetragener SMTP-Server) erhält je Mail Adresse, Betreff und Text. Das Modul erfährt nur den Status, nie die Adresse.",
				En: "The provider of the club's mailbox (the SMTP server set up) receives address, subject and text of each mail. The module learns the status only, never the address.",
			},
			RecipientCategories:   []string{CategoryProcessor},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "backups",
			Storage: "backups",
			Purpose: Text{
				De: "Wiederherstellung der Daten nach Plattenschaden, Bedienfehler, Angriff oder missglücktem Update (Art. 32 Abs. 1 lit. b und c DSGVO). Die Backups werden zu keinem anderen Zweck gelesen.",
				En: "Restoring the data after a disk failure, an operating error, an attack or a failed update (Art. 32(1)(b) and (c) GDPR). The backups are read for no other purpose.",
			},
			DataCategories: Text{
				De: "Kern-Backup: vollständige Kopie der Kern-Datenbank (alle übrigen Datenarten des Kerns), der Schlüssel des Kerns und die PDFs des Postfachs. Modul-Backup: Datenbank bzw. Datenvolume des Moduls mit allen Datenarten aus seinem Beitrag zu diesem Verzeichnis. Dazu je Backup ein Manifest ohne personenbezogene Daten.",
				En: "Core backup: a full copy of the core database (every other data category of the core), the key of the core and the PDFs of the inbox. Module backup: database or data volume of the module with every data category of its part of this record. Per backup also a manifest without personal data.",
			},
			DataSubjects: Text{
				De: "Alle, deren Daten im Kern oder in einem Modul mit eigener Datenbank liegen.",
				En: "Everyone whose data lies in the core or in a module with its own database.",
			},
			LegalBasis: Text{
				De: "Art. 6 Abs. 1 lit. c DSGVO (Art. 32) und lit. f (die Unterlagen des Vereins nicht verlieren); für die Daten selbst die Rechtsgrundlage ihrer ursprünglichen Verarbeitung.",
				En: "Art. 6(1)(c) GDPR (Art. 32) and (f) (not losing the club's records); for the data themselves the legal basis of their original processing.",
			},
			Retention: Text{
				De: "14 Tage (Standard, einstellbar); die 3 neuesten Backups bleiben immer. Ein gelöschtes Mitglied bleibt in den Backups, bis diese wegfallen. Kopien außer Haus löscht der Verein nach derselben Frist.",
				En: "14 days (default, adjustable); the 3 newest backups always stay. An erased member stays in the backups until they are gone. The club deletes copies kept elsewhere after the same period.",
			},
			RetentionDays: days(14),
			Recipients: Text{
				De: "Keine. Verschlüsselt (age) an Schlüssel, deren geheimer Teil nie auf dem Server liegt; wer eine Kopie außer Haus speichert, sieht nur verschlüsselte Dateien.",
				En: "None. Encrypted (age) to keys whose secret part never lies on the server; whoever stores a copy elsewhere sees only encrypted files.",
			},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			// Not part of the access report: a copy of the database for
			// the time of an update of the core, like a backup.
			ID:      "core_update_snapshots",
			Storage: "update_snapshots",
			Purpose: Text{
				De: "Rückweg nach einem missglückten Update des Kerns: Vor dem Update kopiert der Kern seine Datenbank; startet die neue Version nicht, setzt der Server die Kopie wieder ein (Art. 32 Abs. 1 lit. b und c DSGVO). Die Kopien werden zu keinem anderen Zweck gelesen.",
				En: "Going back after a failed update of the core: before the update the core copies its database; if the new version does not start, the server puts the copy back (Art. 32(1)(b) and (c) GDPR). The copies are read for no other purpose.",
			},
			DataCategories: Text{
				De: "Vollständige Kopie der Kern-Datenbank (alle übrigen Datenarten des Kerns) während des Updates; nach einem Rückweg die Datenbank der neueren Version mit den Änderungen seit der Kopie.",
				En: "A full copy of the core database (every other data category of the core) during the update; after a rollback the database of the newer version with the changes since the copy.",
			},
			DataSubjects: Text{
				De: "Alle, deren Daten im Kern liegen.",
				En: "Everyone whose data lies in the core.",
			},
			LegalBasis: Text{
				De: "Art. 6 Abs. 1 lit. c DSGVO (Art. 32) und lit. f (die Unterlagen des Vereins bei einem Update nicht verlieren); für die Daten selbst die Rechtsgrundlage ihrer ursprünglichen Verarbeitung.",
				En: "Art. 6(1)(c) GDPR (Art. 32) and (f) (not losing the club's records in an update); for the data themselves the legal basis of their original processing.",
			},
			Retention: Text{
				De: "Die Kopie nur während des Updates (Minuten), danach gelöscht. Bleibt sie liegen (gescheiterter Rückweg, der sie für die Handarbeit braucht, oder Stromausfall mitten im Update), löscht der Kern sie 7 Tage nach ihrer Erstellung, sobald kein Update läuft. Nach einem Rückweg bleibt die Datenbank der neueren Version 7 Tage (before-rollback-<Zeit>), dann löscht der Kern sie; Löschungen von Mitgliedern und Zugängen seit der Kopie führt er nach dem Rückweg erneut aus.",
				En: "The copy only during the update (minutes), deleted afterwards. If it stays (a failed rollback that needs it for the work by hand, or a power cut during the update), the core deletes it 7 days after it was made, once no update runs. After a rollback the database of the newer version stays 7 days (before-rollback-<time>), then the core deletes it; erasures of members and accounts since the copy are carried out again after the rollback.",
			},
			RetentionDays: days(7),
			Recipients: Text{
				De: "Keine. Die Kopien liegen im Datenverzeichnis des Kerns, das nur der Dienst des Kerns lesen kann.",
				En: "None. The copies lie in the data directory of the core, which only the service of the core can read.",
			},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "member_directory",
			Storage: "memory",
			Purpose: Text{
				De: "Zusammenarbeit über die Module: Ein Modul mit der Berechtigung „Mitglieder lesen“ kann Personen auswählen, die nicht gerade angemeldet sind.",
				En: "Working together through the modules: a module with the permission \"read members\" can choose persons who are not signed in at the moment.",
			},
			DataCategories: Text{
				De: "Je aktivem Zugang nur die pseudonyme Kennung beim Modul und der selbst gewählte Anzeigename. Nicht: Namen aus der Mitgliederverwaltung, Adressen, Kennungen im Kern, Funktionen.",
				En: "Per active account only the pseudonymous identifier at the module and the self-chosen display name. Not: names from the membership administration, addresses, identifiers in the core, roles.",
			},
			DataSubjects: Text{De: "Personen mit einem aktiven Zugang in VereinOS.", En: "Persons with an active account in VereinOS."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. f DSGVO (Zusammenarbeit der Mitglieder über die Module des Vereins).", En: "Art. 6(1)(f) GDPR (members working together through the club's modules)."},
			Retention: Text{
				De: "Im Kern nicht gespeichert, bei jedem Abruf neu berechnet. Was ein Modul davon speichert, steht in seinem Beitrag.",
				En: "Not stored in the core, computed anew on every call. What a module stores of it is in its part.",
			},
			RetentionDays: days(0),
			Recipients: Text{
				De: "Nur installierte Module mit der Berechtigung „Mitglieder lesen“ (core.members.read).",
				En: "Only installed modules with the permission \"read members\" (core.members.read).",
			},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "member_register",
			Storage: "memory",
			Purpose: Text{
				De: "Beiträge und Abteilungen über die Module: Ein Modul mit „Mitgliederregister lesen“ oder „Abteilungszugehörigkeiten lesen“ kennt alle Mitglieder, auch die ohne Zugang, etwa um Beiträge zu berechnen.",
				En: "Fees and departments through the modules: a module with \"read the member register\" or \"read department memberships\" knows all members, also those without an account, for example to calculate fees.",
			},
			DataCategories: Text{
				De: "Je Mitglied das Pseudonym beim Modul, Vor- und Nachname, Ein- und Austritt, Mitgliedsnummer und die pseudonyme Kennung des verknüpften Zugangs (auch eines gesperrten); je Zugehörigkeit Abteilung, Beitragsart, Beginn und Ende. Nicht: E-Mail, Telefon, Anschrift, Geburtsdatum, Kennungen im Kern.",
				En: "Per member the pseudonym at the module, given and family name, joining and leaving, membership number and the pseudonymous identifier of the linked account (a locked one too); per membership department, fee type, start and end. Not: e-mail, phone, address, date of birth, identifiers in the core.",
			},
			DataSubjects: Text{De: "Mitglieder des Vereins, mit oder ohne Zugang.", En: "Members of the club, with or without an account."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach der Satzung, etwa Beiträge).", En: "Art. 6(1)(b) GDPR (membership under the statutes, such as fees)."},
			Retention: Text{
				De: "Im Kern nicht gespeichert, bei jedem Abruf neu berechnet. Was ein Modul davon speichert, steht in seinem Beitrag. Wird ein Mitglied gelöscht, löscht jedes Modul, das eine der Berechtigungen oder eine Import-Liste mit Mitgliedern je hatte, seine Daten unter dem Pseudonym; der Kern merkt sich diese Module, bis ihre Daten gelöscht sind.",
				En: "Not stored in the core, computed anew on every call. What a module stores of it is in its part. When a member is erased, every module that ever had one of the permissions or an import list with members erases its data under the pseudonym; the core keeps these modules in mind until their data is deleted.",
			},
			RetentionDays: days(0),
			Recipients: Text{
				De: "Installierte Module mit der Berechtigung „Mitgliederregister lesen“ (core.register.read) oder „Abteilungszugehörigkeiten lesen“ (core.memberships.read). Außerdem Module mit einer Import-Liste, in der Mitglieder vorkommen: Beim Import erhalten sie für die Mitglieder in der eingelesenen Tabelle nur das Pseudonym, keine anderen Angaben aus dem Register.",
				En: "Installed modules with the permission \"read the member register\" (core.register.read) or \"read department memberships\" (core.memberships.read). Also modules with an import list that names members: during the import they receive only the pseudonym for the members in the imported table, nothing else from the register.",
			},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "module_member_address",
			Storage: "memory",
			Purpose: Text{
				De: "Zuwendungsbestätigungen und andere Belege über Module: Ein Modul mit „Anschriften von Mitgliedern lesen“ (core.register.address) und eigener Zustimmung der Administration liest die Anschrift einzelner Mitglieder, wenn es einen Beleg ausstellt.",
				En: "Donation receipts and other documents through the modules: a module with \"read the postal address of members\" (core.register.address) and its own consent of the administration reads the address of single members when it issues a document.",
			},
			DataCategories: Text{
				De: "Je angefragtem Mitglied Straße, PLZ, Ort und Land, gefragt über das Pseudonym beim Modul, höchstens 100 je Abruf. Keine Liste aller Anschriften. Nicht: Name, E-Mail, Telefon, Geburtsdatum, Kennungen im Kern.",
				En: "Per member asked for street, postal code, city and country, asked by the pseudonym at the module, at most 100 per call. No list of all addresses. Not: name, e-mail, phone, date of birth, identifiers in the core.",
			},
			DataSubjects: Text{De: "Mitglieder des Vereins, für die ein Modul einen Beleg ausstellt.", En: "Members of the club for whom a module issues a document."},
			LegalBasis: Text{
				De: "Art. 6 Abs. 1 lit. c DSGVO i. V. m. § 10b EStG, § 50 EStDV (das amtliche Muster der Zuwendungsbestätigung verlangt die Anschrift).",
				En: "Art. 6(1)(c) GDPR in conjunction with § 10b EStG, § 50 EStDV (the official form of the donation receipt asks for the address).",
			},
			Retention: Text{
				De: "Im Kern nicht gespeichert, bei jedem Abruf neu gelesen. Jeder Abruf steht mit Anzahl, aber ohne Inhalt im Prüfprotokoll. Was ein Modul davon speichert (nur im Beleg), steht in seinem Beitrag.",
				En: "Not stored in the core, read anew on every call. Every call is in the audit log with counts but without content. What a module stores of it (only in the document) is in its part.",
			},
			RetentionDays: days(0),
			Recipients: Text{
				De: "Nur installierte Module mit der Berechtigung „Anschriften von Mitgliedern lesen“ (core.register.address) und Zustimmung der Administration beim Installieren oder Aktualisieren.",
				En: "Only installed modules with the permission \"read the postal address of members\" (core.register.address) and the consent of the administration on install or update.",
			},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			// Not part of the access report: the audit log, which the
			// report shows, names the same account for the same consent.
			ID:      "module_address_consents",
			Storage: "module_address_consents",
			Purpose: Text{
				De: "Anschriften nur an Module geben, denen eine Person in der Administration das ausdrücklich erlaubt hat, und das nachweisen.",
				En: "Giving addresses only to modules a person in the administration explicitly allowed it, and proving that.",
			},
			DataCategories: Text{
				De: "Modul, Zeitpunkt und Zugang der Person, die zugestimmt hat; bis er gelungen ist, der Auftrag, mit dem die Zustimmung kam.",
				En: "Module, time and account of the person who agreed; until it succeeded, the job the consent came with.",
			},
			DataSubjects: Text{De: "Personen mit dem Recht, Module zu installieren und zu entfernen (core.modules.manage), die einem Modul Anschriften erlauben.", En: "Persons with the right to install and remove modules (core.modules.manage) who allow a module addresses."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. f DSGVO (Nachvollziehbarkeit, wer Modulen Anschriften erlaubt hat).", En: "Art. 6(1)(f) GDPR (traceability of who allowed modules addresses)."},
			Retention: Text{
				De: "Solange das Modul installiert ist und die Berechtigung hat; die Zeile geht mit dem Entfernen des Moduls, einem Update ohne die Berechtigung oder wenn der Auftrag scheitert, mit dem sie kam. Der Eintrag module.address_consented bleibt so lange wie das Prüfprotokoll.",
				En: "As long as the module is installed and has the permission; the row goes when the module is removed, an update drops the permission or the job it came with fails. The entry module.address_consented stays as long as the audit log.",
			},
			Recipients: Text{
				De: "Keine. Module und Supervisor sehen den Zugang nicht.",
				En: "None. Modules and the supervisor do not see the account.",
			},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			// Not part of the access report: the audit log, which the
			// report shows, names the same account for the same grant.
			ID:      "module_capability_grants",
			Storage: "module_capability_grants",
			Purpose: Text{
				De: "Einem Modul nur erlauben, was eine Person in der Administration ausdrücklich erlaubt hat (Offline-Betrieb, WebAssembly), und das nachweisen.",
				En: "Allowing a module only what a person in the administration explicitly allowed (offline mode, WebAssembly), and proving that.",
			},
			DataCategories: Text{
				De: "Modul, Fähigkeit, Herausgeber, Herkunft des Moduls, Zeitpunkt und Zugang der Person, die zugestimmt hat (bei der Übernahme beim Kern-Update keiner); bis er gelungen ist, der Auftrag, mit dem die Zustimmung kam.",
				En: "Module, capability, publisher, origin of the module, time and account of the person who agreed (none for the takeover with the core update); until it succeeded, the job the consent came with.",
			},
			DataSubjects: Text{De: "Personen mit dem Recht, Module zu installieren und zu entfernen (core.modules.manage), die einem Modul eine Fähigkeit erlauben.", En: "Persons with the right to install and remove modules (core.modules.manage) who allow a module a capability."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. f DSGVO (Nachvollziehbarkeit, wer Modulen Fähigkeiten erlaubt hat).", En: "Art. 6(1)(f) GDPR (traceability of who allowed modules capabilities)."},
			Retention: Text{
				De: "Solange das Modul installiert ist; die Zeile geht mit dem Ausschalten in der Modulansicht, dem Entfernen des Moduls, einem Wechsel des Herausgebers, wenn das Modul nicht mehr aus dem Katalog von VereinOS stammt, für den sie erlaubt wurde, oder wenn der Auftrag scheitert, mit dem sie kam. Die Einträge module.capability_granted und module.capability_revoked bleiben so lange wie das Prüfprotokoll.",
				En: "As long as the module is installed; the row goes when it is switched off in the module view, the module is removed, the publisher changes, the module no longer comes from the VereinOS catalogue it was allowed for, or the job it came with fails. The entries module.capability_granted and module.capability_revoked stay as long as the audit log.",
			},
			Recipients: Text{
				De: "Keine. Module und Supervisor sehen den Zugang nicht.",
				En: "None. Modules and the supervisor do not see the account.",
			},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "role_directory",
			Storage: "memory",
			Purpose: Text{
				De: "Zusammenarbeit über die Module: Ein Modul mit der Berechtigung „Funktionen und ihre Vergabe sehen“ kann seine Gruppen an Funktionen binden (etwa eine Chat-Gruppe aller Trainer).",
				En: "Working together through the modules: a module with the permission \"see roles and who holds them\" can bind its groups to roles (such as a chat group of all coaches).",
			},
			DataCategories: Text{
				De: "Je Funktion, die der Verein angelegt hat, Kennung und Name sowie die pseudonymen Kennungen der aktiven Zugänge mit dieser Funktion beim Modul. Nicht: eingebaute Funktionen (wer die Administration innehat), Rechte, Namen, Kennungen im Kern, Zeitpunkt der Vergabe.",
				En: "Per role the club created, its identifier and name and the pseudonymous identifiers at the module of the active accounts holding it. Not: built-in roles (who administers), rights, names, identifiers in the core, time of assignment.",
			},
			DataSubjects: Text{De: "Personen mit einem aktiven Zugang in VereinOS, die eine vom Verein angelegte Funktion haben.", En: "Persons with an active account in VereinOS who hold a role the club created."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. f DSGVO (Zusammenarbeit der Mitglieder über die Module des Vereins).", En: "Art. 6(1)(f) GDPR (members working together through the club's modules)."},
			Retention: Text{
				De: "Im Kern nicht gespeichert, bei jedem Abruf neu berechnet. Was ein Modul davon speichert, steht in seinem Beitrag.",
				En: "Not stored in the core, computed anew on every call. What a module stores of it is in its part.",
			},
			RetentionDays: days(0),
			Recipients: Text{
				De: "Nur installierte Module mit der Berechtigung „Funktionen und ihre Vergabe sehen“ (core.roles.read).",
				En: "Only installed modules with the permission \"see roles and who holds them\" (core.roles.read).",
			},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "data_exports",
			Storage: "exports",
			Purpose: Text{De: "Erfüllung des Auskunftsrechts der Person (Art. 15 DSGVO).", En: "Fulfilling the person's right of access (Art. 15 GDPR)."},
			DataCategories: Text{
				De: "ZIP-Datei mit allen Daten, die Kern und Module über die Person speichern, und einem lesbaren Bericht; Auftragsstand und Zähler der Grenze je Person nur im Arbeitsspeicher.",
				En: "ZIP file with all data the core and the modules store about the person and a readable report; state of the job and counters of the limit per person in memory only.",
			},
			DataSubjects: Text{
				De: "Personen, die eine Auskunft anfordern oder für die die Verwaltung sie anfordert.",
				En: "Persons who request an access report or for whom the administration requests it.",
			},
			LegalBasis: Text{De: "Art. 6 Abs. 1 lit. c DSGVO.", En: "Art. 6(1)(c) GDPR."},
			Retention: Text{
				De: "Die ZIP-Datei 24 Stunden ab Fertigstellung, früher auf Wunsch und bei jedem Start des Kerns; Auftragsstand und Zähler bis zum Neustart, höchstens 24 Stunden.",
				En: "The ZIP file 24 hours from completion, earlier on request and at every start of the core; state of the job and counters until the restart, 24 hours at most.",
			},
			RetentionDays: days(1),
			Recipients: Text{
				De: "Nur der Zugang, der die Auskunft angefordert hat. Module sehen nur ihre eigene pseudonyme Kennung der Person.",
				En: "Only the account that requested the report. Modules see only their own pseudonymous identifier of the person.",
			},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "erasures",
			Storage: "erasures",
			Purpose: Text{De: "Nachweis und Durchsetzung der Löschung in Kern und Modulen (Art. 5 Abs. 2, Art. 17, Art. 19 DSGVO).", En: "Proving and carrying out the erasure in the core and the modules (Art. 5(2), Art. 17, Art. 19 GDPR)."},
			DataCategories: Text{
				De: "Art und Kennung des Gelöschten, Grund, Zeitpunkt; je Teil (Kern oder Modul) die pseudonyme Kennung beim Modul, Zahl der Versuche, nächster Versuch und Fehlerklasse; nach einer Wiederherstellung die erneut zu löschenden Kennungen. Keine Namen, keine Inhalte aus den Modulen.",
				En: "Type and identifier of what was erased, reason, time; per part (core or module) the pseudonymous identifier at the module, number of attempts, next attempt and error class; after a restore the identifiers to erase again. No names, no content from the modules.",
			},
			DataSubjects: Text{
				De: "Personen, deren Zugang oder Mitgliedschaft endgültig gelöscht wird.",
				En: "Persons whose account or membership is finally erased.",
			},
			LegalBasis: Text{De: "Art. 6 Abs. 1 lit. c DSGVO (Pflicht zur Löschung und zum Nachweis).", En: "Art. 6(1)(c) GDPR (duty to erase and to prove it)."},
			Retention: Text{
				De: "Bis zur Erledigung: Jeder Teil wird gelöscht, sobald er erledigt ist, die Löschung mit ihrem letzten Teil. Wartet ein Teil auf ein entferntes Modul, bleibt er, bis das Modul wieder installiert oder mit seinen Daten entfernt ist.",
				En: "Until done: every part is deleted once done, the erasure with its last part. A part waiting for a removed module stays until the module is installed again or removed with its data.",
			},
			Recipients: Text{
				De: "Die installierten Module, nur die pseudonyme Kennung des Zugangs bei genau diesem Modul.",
				En: "The installed modules, only the pseudonymous identifier of the account at exactly that module.",
			},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			// Not part of the access report or the erasure of a member:
			// free text, linked to no member or account.
			ID:      "controller",
			Storage: "privacy_controller",
			Purpose: Text{
				De: "Angaben zum Verantwortlichen im Verzeichnis von Verarbeitungstätigkeiten (Art. 30 Abs. 1 lit. a DSGVO): Anschrift, Vertretung, Kontakt und Datenschutzbeauftragter des Vereins.",
				En: "Details of the controller in the record of processing activities (Art. 30(1)(a) GDPR): address, representation, contact and data protection officer of the club.",
			},
			DataCategories: Text{
				De: "Freitext, wie ihn die Verwaltung einträgt: Namen und Kontaktdaten der Vertretung und des Datenschutzbeauftragten, Anschrift und Kontakt des Vereins, ob ein Datenschutzbeauftragter benannt ist, Änderungszeitpunkt. Wer was geändert hat, steht im Prüfprotokoll (nur Feldnamen).",
				En: "Free text as the administration enters it: names and contact details of the representation and of the data protection officer, address and contact of the club, whether a data protection officer is designated, time of change. Who changed what is in the audit log (field names only).",
			},
			DataSubjects: Text{De: "Vorstandsmitglieder (Vertretung nach § 26 BGB), Datenschutzbeauftragter.", En: "Board members (representation under § 26 BGB), data protection officer."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. c DSGVO (Art. 30 Abs. 1 lit. a).", En: "Art. 6(1)(c) GDPR (Art. 30(1)(a))."},
			Retention: Text{
				De: "Bis zur nächsten Änderung: Eine Änderung überschreibt die alten Werte; sie bleiben nur in den Backups, bis diese wegfallen.",
				En: "Until the next change: a change overwrites the old values; they stay only in the backups until those are gone.",
			},
			Recipients: Text{
				De: "Keine. Einsicht nur mit dem Recht „Datenschutzanfragen bearbeiten“ und in Ausdrucken oder Dateien des Verzeichnisses, etwa für die Aufsichtsbehörde. Module sehen die Angaben nicht.",
				En: "None. Only with the right \"Handle data protection requests\" and in printouts or files of the record, for example for the supervisory authority. Modules do not see the details.",
			},
			RecipientCategories:   []string{CategoryInternal, CategoryAuthority},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "export_wizard",
			Storage: "export_wizard",
			Purpose: Text{
				De: "Den Export-Assistenten (Mitgliederliste, Funktionen, Funktionszuordnungen, Vereinstermine) dort fortsetzen, wo die Person „Später“ gewählt hat.",
				En: "Continuing the export wizard (member list, roles, role assignments, club events) where the account chose \"Later\".",
			},
			DataCategories: Text{
				De: "Gewählte Datenart (Mitgliederliste, Funktionen, Funktionszuordnungen oder Vereinstermine), Schritt, Spalten, Filter und Format (nur Schlüssel, keine Namen oder Kennungen von Personen) und Zeitpunkt der letzten Speicherung.",
				En: "Chosen kind of data (member list, roles, role assignments or club events), step, columns, filter and format (keys only, no names or identifiers of persons) and time of the last save.",
			},
			DataSubjects: Text{De: "Personen mit einem Zugang und dem Recht „Mitglieder lesen“ oder „Funktionen lesen“.", En: "Persons with an account and the right \"read members\" or \"read roles\"."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. f DSGVO.", En: "Art. 6(1)(f) GDPR."},
			Retention: Text{
				De: "90 Tage nach der letzten Speicherung; sofort nach dem Herunterladen, mit „Jetzt nicht“ oder mit dem Zugang.",
				En: "90 days after the last save; at once after the download, with \"Not now\" or with the account.",
			},
			RetentionDays:         days(90),
			Recipients:            Text{De: "Keine.", En: "None."},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "import_wizard",
			Storage: "import_wizard",
			Purpose: Text{De: "Den Import-Assistenten dort fortsetzen, wo die Person „Später“ gewählt hat.", En: "Continuing the import wizard where the account chose \"Later\"."},
			DataCategories: Text{
				De: "Schritt, Trennzeichen, Nummer des Tabellenblatts und Zuordnung der Zielfelder zu Spaltenüberschriften (keine Datei, keine Namen von Tabellenblättern, keine Namen oder Kennungen von Mitgliedern) und Zeitpunkt der letzten Speicherung.",
				En: "Step, separator, number of the sheet and mapping of target fields to column headers (no file, no names of sheets, no names or identifiers of members) and time of the last save.",
			},
			DataSubjects: Text{De: "Personen mit einem Zugang und dem Recht „Mitglieder ändern“.", En: "Persons with an account and the right \"change members\"."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. f DSGVO.", En: "Art. 6(1)(f) GDPR."},
			Retention: Text{
				De: "90 Tage nach der letzten Speicherung; sofort nach dem Import, mit „Jetzt nicht“ oder mit dem Zugang.",
				En: "90 days after the last save; at once after the import, with \"Not now\" or with the account.",
			},
			RetentionDays:         days(90),
			Recipients:            Text{De: "Keine.", En: "None."},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			// Recipients, categories and transfers here are those without a
			// setup; the record of processing activities takes them from
			// the setup (package ai, ropa.Options.AI).
			ID:      AIRecordID,
			Storage: "memory",
			Purpose: Text{
				De: "Vorschläge für Assistenten durch einen KI-Dienst (heute: welche Spalte einer Mitgliederliste beim Import zu welchem Feld gehört). Ein Vorschlag wird erst wirksam, wenn ein Mensch ihn bestätigt; über Personen wird nichts entschieden.",
				En: "Suggestions for wizards by an AI service (today: which column of a member list belongs to which field when importing). A suggestion takes effect only once a person confirms it; nothing is decided about persons.",
			},
			DataCategories: Text{
				De: "Spaltenüberschriften und die Form von höchstens 5 Beispielwerten je Spalte (z. B. „Aaaa“, „99.99.9999“), pseudonymisiert: E-Mail-Adressen, IBAN und Telefonnummern werden vor dem Versand durch Platzhalter ersetzt, Beispielwerte gehen nie im Klartext hinaus. Der Kern speichert keine Anfragen und Antworten; das Prüfprotokoll hält je Aufruf nur Aufgabe, Ergebnis, Dauer, Größen und die Zahl der Platzhalter fest.",
				En: "Column headers and the shape of at most 5 example values per column (e.g. \"Aaaa\", \"99.99.9999\"), pseudonymised: e-mail addresses, IBANs and telephone numbers are replaced by placeholders before sending, example values never leave in plain text. The core stores no requests and answers; the audit log keeps per call only task, outcome, duration, sizes and the number of placeholders.",
			},
			DataSubjects: Text{
				De: "Mitglieder in einer Liste, die importiert wird (nur mittelbar: Überschriften und Formen nennen in der Regel keine Person).",
				En: "Members in a list being imported (only indirectly: headers and shapes usually name no person).",
			},
			LegalBasis: Text{De: "Art. 6 Abs. 1 lit. f DSGVO (die Verwaltung beim Einrichten unterstützen).", En: "Art. 6(1)(f) GDPR (supporting the administration with setting up)."},
			Retention: Text{
				De: "Im Kern nicht gespeichert, nur für die Dauer eines Aufrufs im Arbeitsspeicher. Beim Anbieter nach dessen Vertrag; die Einrichtung bleibt bis `vos-core ai remove`.",
				En: "Not stored in the core, kept in memory for the duration of one call only. At the provider according to its contract; the setup stays until `vos-core ai remove`.",
			},
			RetentionDays: days(0),
			Recipients: Text{
				De: "Keine: Es ist kein KI-Anbieter eingerichtet (nicht eingerichtet). Ab Werk ist die KI aus.",
				En: "None: no AI provider is set up (not set up). The AI is off by default.",
			},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			// The person picks the AI application, as with the calendar
			// subscription: third party without a transfer of the club.
			ID:      "mcp_connections",
			Storage: "mcp_grants",
			Purpose: Text{
				De: "KI-Anwendungen (z. B. Claude, ChatGPT), die eine Person selbst mit ihrem Zugang verbindet, lesende Werkzeuge des Kerns mit den Rechten des Zugangs nutzen lassen; Verbindungen anzeigen und trennen.",
				En: "Letting AI applications (e.g. Claude, ChatGPT) that a person connects with their account themselves use reading tools of the core with the rights of the account; showing and ending connections.",
			},
			DataCategories: Text{
				De: "Zugang, Adresse (client_id) und Name der KI-Anwendung, Zeitpunkt der Zustimmung und der letzten Nutzung, Zahl der Aufrufe; Token nur als Prüfwert, sie fehlen in dieser Auskunft. Die Antworten der Werkzeuge (Vereinsname, eigener Name und eigene Rechte, Mitgliederzahlen, eigene Termine, Zahl des Ungelesenen) speichert der Kern nicht.",
				En: "Account, address (client_id) and name of the AI application, time of the consent and of the last use, number of calls; tokens only as a check value, they are left out of this report. The core does not store the answers of the tools (club name, own name and rights, member numbers, own events, number of unread items).",
			},
			DataSubjects: Text{De: "Personen mit einem Zugang in VereinOS, die eine KI-Anwendung verbinden.", En: "Persons with an account in VereinOS who connect an AI application."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. a DSGVO (Zustimmung auf der Seite „Verbinden“), widerrufbar durch Trennen.", En: "Art. 6(1)(a) GDPR (consent on the page \"Connect\"), revocable by disconnecting."},
			Retention: Text{
				De: "Bis die Person die Verbindung trennt, sonst 30 Tage nach der letzten Nutzung; sofort mit dem Zugang. Die Aufrufe stehen nach dessen Frist im Prüfprotokoll.",
				En: "Until the person ends the connection, otherwise 30 days after the last use; at once with the account. The calls stay in the audit log for its period.",
			},
			RetentionDays: days(30),
			Recipients: Text{
				De: "Die KI-Anwendung, die die Person selbst wählt, und deren Anbieter, möglicherweise in einem Drittland und ohne Vertrag mit dem Verein.",
				En: "The AI application the person chooses themselves and its provider, possibly in a third country and without a contract with the club.",
			},
			RecipientCategories:   []string{CategoryThirdParty},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			// Not part of the access report: the audit log, which the
			// report shows, names the same account for the same update.
			ID:      "module_update_consents",
			Storage: "module_update_consents",
			Purpose: Text{
				De: "Neue Rechte eines Moduls erst nach einem erfolgreichen Update übernehmen, mit der Person, die zugestimmt hat, als Auslöserin im Prüfprotokoll.",
				En: "Taking over new rights of a module only after a successful update, with the person who agreed as the actor in the audit log.",
			},
			DataCategories: Text{
				De: "Zugang, der das Update angefordert hat; Modul, Version, Manifest und die Änderungen, denen er zugestimmt hat; Auftrag und Zeitpunkt.",
				En: "Account that asked for the update; module, version, manifest and the changes it agreed to; job and time.",
			},
			DataSubjects: Text{De: "Personen mit dem Recht, Module zu installieren und zu entfernen (core.modules.manage), die ein Modul aktualisieren.", En: "Persons with the right to install and remove modules (core.modules.manage) who update a module."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. f DSGVO (Nachvollziehbarkeit von Änderungen an Rechten).", En: "Art. 6(1)(f) GDPR (traceability of changes to rights)."},
			Retention: Text{
				De: "Bis das Update abgeschlossen oder gescheitert ist und der Kern das bemerkt hat, höchstens 7 Tage.",
				En: "Until the update has succeeded or failed and the core has noticed, 7 days at most.",
			},
			RetentionDays: days(7),
			Recipients: Text{
				De: "Keine. Module und Supervisor sehen den Zugang nicht.",
				En: "None. Modules and the supervisor do not see the account.",
			},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "department_memberships",
			Storage: "department_memberships",
			Purpose: Text{
				De: "Nachweis der Zugehörigkeit (Abteilungsbeiträge, Ansprüche nach § 195 BGB): welches Mitglied von wann bis wann in welcher Abteilung des Vereins ist und welche Beitragsart dort gilt.",
				En: "Proof of the membership (department fees, claims under § 195 BGB): which member belongs to which department of the club from when to when and which fee type applies there.",
			},
			DataCategories: Text{
				De: "Kennung, Mitglied, Abteilung, Beitragsart, Beginn und Ende, Anlage- und Änderungszeitpunkt. Hinweis: Der Name einer Abteilung kann auf besondere Kategorien personenbezogener Daten hindeuten (Art. 9 DSGVO, z. B. Rehasport); dann braucht der Verein eine Ausnahme nach Art. 9 Abs. 2 DSGVO, etwa die Einwilligung.",
				En: "Identifier, member, department, fee type, start and end, times of creation and change. Note: the name of a department can hint at special categories of personal data (Art. 9 GDPR, e.g. rehabilitation sports); then the club needs an exception under Art. 9(2) GDPR, such as consent.",
			},
			DataSubjects: Text{De: "Mitglieder des Vereins in Abteilungen.", En: "Members of the club in departments."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach der Satzung).", En: "Art. 6(1)(b) GDPR (membership under the statutes)."},
			Retention: Text{
				De: "Bis zum Ende der Zugehörigkeit, danach so viele volle Kalenderjahre nach dem Jahr des Endes, wie der Verein für Mitglieder eingestellt hat (Standard 3, §§ 195, 199 BGB); spätestens mit dem Mitglied. Das Prüfprotokoll verknüpft Mitglied und Abteilung bis zum Ende seiner eigenen Frist.",
				En: "Until the membership in the department ends, then as many full calendar years after the year of the end as the club has set for members (default 3, §§ 195, 199 BGB); at the latest together with the member. The audit log links member and department until the end of its own period.",
			},
			Recipients: Text{
				De: "Keine. Einsicht nur für berechtigte Personen im Verein; Module sehen die Zugehörigkeiten nicht.",
				En: "None. Only authorised persons in the club can see the data; modules do not see the memberships.",
			},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "group_members",
			Storage: "group_members",
			Purpose: Text{
				De: "Organisation des Vereins: Mitglieder zu Gruppen zusammenfassen, von Hand (z. B. Übungsleiter) oder per Regel aus Abteilung und Beitragsart (z. B. alle Jugendlichen im Fußball), etwa um sie gemeinsam anzusprechen oder ihnen über die Gruppe Funktionen zu geben.",
				En: "Organising the club: grouping members by hand (e.g. coaches) or by a rule over department and fee type (e.g. all young players in football), for instance to address them together or to give them roles through the group.",
			},
			DataCategories: Text{
				De: "Gruppen von Hand: Gruppe, Mitglied und Zeitpunkt der Aufnahme. Regelgruppen speichern keine Personendaten; wer dazugehört, berechnet der Kern bei jedem Abruf aus den Zugehörigkeiten zu Abteilungen. Hinweis: Der Name einer Gruppe kann auf besondere Kategorien personenbezogener Daten hindeuten (Art. 9 DSGVO, z. B. Rehasport); dann braucht der Verein eine Ausnahme nach Art. 9 Abs. 2 DSGVO, etwa die Einwilligung.",
				En: "Manual groups: group, member and time of adding. Rule groups store no personal data; the core computes who belongs to them on every read from the memberships in departments. Note: the name of a group can hint at special categories of personal data (Art. 9 GDPR, e.g. rehabilitation sports); then the club needs an exception under Art. 9(2) GDPR, such as consent.",
			},
			DataSubjects: Text{De: "Mitglieder des Vereins in Gruppen.", En: "Members of the club in groups."},
			LegalBasis: Text{
				De: "Art. 6 Abs. 1 DSGVO: lit. b, soweit die Gruppe für die Mitgliedschaft nach der Satzung erforderlich ist; sonst lit. f (berechtigtes Interesse an der Organisation des Vereins, Widerspruch nach Art. 21 möglich).",
				En: "Art. 6(1) GDPR: (b) where the group is necessary for the membership under the statutes; otherwise (f) (legitimate interest in organising the club, objection under Art. 21 possible).",
			},
			Retention: Text{
				De: "Entfernen aus einer Gruppe von Hand löscht sofort, ohne Verlauf. Sonst bleibt der Eintrag, solange das Mitglied gespeichert ist, und wird mit ihm gelöscht (nach der eingestellten Frist für Mitglieder oder auf Antrag); so geht bei einem zurückgenommenen Austritt nichts verloren. Ausgetretene Mitglieder zählen ab dem Austrittstag nicht mehr zur Gruppe. Das Löschen der Gruppe löscht ihre Einträge. Das Prüfprotokoll verknüpft Mitglied und Gruppe bis zum Ende seiner eigenen Frist.",
				En: "Removing a member from a manual group deletes the entry at once, without history. Otherwise the entry stays as long as the member is stored and is erased with it (after the retention set for members or on request), so that taking back a leaving loses nothing. Members who left no longer count from the day they leave. Deleting the group deletes its entries. The audit log links member and group until the end of its own period.",
			},
			Recipients: Text{
				De: "Keine. Einsicht nur für berechtigte Personen im Verein (core.groups.read); Module sehen die Gruppen nicht, nur die Funktionen, die ein Zugang über sie hat (Funktionsverzeichnis, Rechte bei der Anmeldung), ohne Gruppe und Herkunft.",
				En: "None. Only authorised persons in the club can see the data (core.groups.read); modules do not see the groups, only the roles an account holds through them (role directory, rights at sign-in), without group or origin.",
			},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			// Not part of the access report: the plain text of a backup
			// while the administration restores it in the browser, like a
			// backup (docs/datenschutz/backup.md).
			ID:      "core_restore",
			Storage: "restore_staging",
			Purpose: Text{
				De: "Wiederherstellung eines Kern-Backups im Browser: Der Kern prüft das Backup und zeigt eine Vorschau, bevor die Administration bestätigt; schlägt das Einsetzen fehl, holt der Server den vorigen Stand zurück (Art. 32 Abs. 1 lit. b und c DSGVO). Die Daten werden zu keinem anderen Zweck gelesen.",
				En: "Restoring a core backup in the browser: the core checks the backup and shows a preview before the administration confirms; if putting it in place fails, the server brings back the state from before (Art. 32(1)(b) and (c) GDPR). The data are read for no other purpose.",
			},
			DataCategories: Text{
				De: "Das entschlüsselte, geprüfte Backup (vollständige Kern-Datenbank, Schlüssel des Kerns, PDFs des Postfachs) und, bis es entpackt ist, die hochgeladene verschlüsselte Datei; nach dem Einsetzen der ersetzte Stand (before-restore-<Zeit>). Dazu je Wiederherstellung Zustand, Ergebnis und Protokoll des Servers mit Kennung, Schritten, Codes, Zeiten und der Kennung des auslösenden Zugangs, ohne Namen. Die Identität (geheimer Schlüssel) nur im Arbeitsspeicher während der Prüfung, nie auf der Platte.",
				En: "The decrypted, checked backup (full core database, key of the core, PDFs of the inbox) and, until it is unpacked, the uploaded encrypted file; after putting it in place, the replaced state (before-restore-<time>). Per restore also state, result and log of the server with ID, steps, codes, times and the ID of the account that started it, without names. The identity (secret key) only in memory during the check, never on disk.",
			},
			DataSubjects: Text{
				De: "Alle, deren Daten im Kern liegen.",
				En: "Everyone whose data lies in the core.",
			},
			LegalBasis: Text{
				De: "Art. 6 Abs. 1 lit. c DSGVO (Art. 32) und lit. f (die Unterlagen des Vereins nach einem Fehler zurückholen); für die Daten selbst die Rechtsgrundlage ihrer ursprünglichen Verarbeitung.",
				En: "Art. 6(1)(c) GDPR (Art. 32) and (f) (getting the club's records back after a failure); for the data themselves the legal basis of their original processing.",
			},
			Retention: Text{
				De: "Das geprüfte Backup höchstens 60 Minuten ohne Aktion, beim Abbrechen sofort; nach dem Einsetzen ist es die Datenbank. Der ersetzte Stand 7 Tage, dann löscht der Kern ihn. result.json bis zur nächsten Wiederherstellung, von den Protokollen die 10 neuesten; das Prüfprotokoll nennt Auftrag und Ergebnis bis zum Ende seiner eigenen Frist.",
				En: "The checked backup at most 60 minutes without action, at once when cancelled; once put in place it is the database. The replaced state 7 days, then the core deletes it. result.json until the next restore, of the logs the 10 newest; the audit log names the order and the result until the end of its own period.",
			},
			RetentionDays: days(7),
			Recipients: Text{
				De: "Keine. Alles liegt im Datenverzeichnis des Kerns bzw. im Zustandsordner des Wiederherstellungsdiensts, den nur Kern und Dienst lesen können.",
				En: "None. Everything lies in the data directory of the core or the state directory of the restore service, which only the core and the service can read.",
			},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "import_list_wizard",
			Storage: "import_list_wizard",
			Purpose: Text{De: "Den Import in die Liste eines Moduls dort fortsetzen, wo die Person „Später“ gewählt hat.", En: "Continuing the import into a list of a module where the account chose \"Later\"."},
			DataCategories: Text{
				De: "Modul, Liste, Schritt, Trennzeichen, Nummer des Tabellenblatts und Zuordnung der Felder zu Spaltenüberschriften (keine Datei, keine Zeilen, keine Namen oder Kennungen von Mitgliedern) und Zeitpunkt der letzten Speicherung.",
				En: "Module, list, step, separator, number of the sheet and mapping of fields to column headers (no file, no rows, no names or identifiers of members) and time of the last save.",
			},
			DataSubjects: Text{De: "Personen mit einem Zugang und dem Recht einer Import-Liste.", En: "Persons with an account and the right of an import list."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. f DSGVO.", En: "Art. 6(1)(f) GDPR."},
			Retention: Text{
				De: "90 Tage nach der letzten Speicherung; sofort nach dem Import, mit „Jetzt nicht“, mit dem Zugang oder mit dem Modul.",
				En: "90 days after the last save; at once after the import, with \"Not now\", with the account or with the module.",
			},
			RetentionDays:         days(90),
			Recipients:            Text{De: "Keine.", En: "None."},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			// Not part of the access report, like module_capability_grants.
			ID:      "module_import_consents",
			Storage: "module_import_consents",
			Purpose: Text{
				De: "Einem Modul Kennungen von Mitgliedern beim Einlesen einer Liste nur geben, wenn eine Person in der Administration das für diese Liste ausdrücklich erlaubt hat, und das nachweisen.",
				En: "Giving a module identifiers of members during the import of a list only when a person in the administration explicitly allowed it for that list, and proving that.",
			},
			DataCategories: Text{
				De: "Modul, Liste, Herausgeber, Herkunft des Moduls, Prüfsumme des Gezeigten, Zeitpunkt und Zugang der Person, die zugestimmt hat.",
				En: "Module, list, publisher, origin of the module, checksum of what was shown, time and account of the person who agreed.",
			},
			DataSubjects: Text{De: "Personen mit dem Recht, Module zu installieren und zu entfernen (core.modules.manage), die einer Liste zustimmen.", En: "Persons with the right to install and remove modules (core.modules.manage) who agree to a list."},
			LegalBasis:   Text{De: "Art. 6 Abs. 1 lit. f DSGVO (Nachvollziehbarkeit, wer einem Modul Kennungen von Mitgliedern erlaubt hat).", En: "Art. 6(1)(f) GDPR (traceability of who allowed a module identifiers of members)."},
			Retention: Text{
				De: "Bis zum Zurücknehmen, zum Entfernen des Moduls oder zu einem Wechsel des Herausgebers oder der Herkunft. Die Einträge module.import_members_allowed und module.import_members_revoked bleiben so lange wie das Prüfprotokoll.",
				En: "Until it is withdrawn, the module is removed or its publisher or origin changes. The entries module.import_members_allowed and module.import_members_revoked stay as long as the audit log.",
			},
			Recipients:            Text{De: "Keine. Module und Supervisor sehen den Zugang nicht.", En: "None. Modules and the supervisor do not see the account."},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []Transfer{},
		},
		{
			ID:      "module_import",
			Storage: "memory",
			Purpose: Text{
				De: "Eine Tabelle des Vereins in die Liste eines Moduls einlesen: Der Kern liest die Datei, findet die genannten Mitglieder und gibt die zugeordneten Spalten an das Modul.",
				En: "Importing a table of the club into a list of a module: the core reads the file, finds the members it names and passes the mapped columns to the module.",
			},
			DataCategories: Text{
				De: "Was in den zugeordneten Spalten steht (auch Freitext), Zeilennummern, statt Name und Mitgliedsnummer aus einem Mitgliedsfeld das Pseudonym des Mitglieds beim Modul, dazu pseudonyme Kennung und Rechte der importierenden Person bei diesem Modul.",
				En: "What the mapped columns hold (free text too), row numbers, instead of name and membership number of a member field the pseudonym of the member at the module, and the pseudonymous identifier and rights of the importing person at that module.",
			},
			DataSubjects: Text{De: "Personen, die in der Tabelle vorkommen; die importierende Person.", En: "Persons who appear in the table; the importing person."},
			LegalBasis:   Text{De: "Die des Moduls, in das eingelesen wird (siehe seinen Beitrag); für das Einlesen selbst Art. 6 Abs. 1 lit. f DSGVO.", En: "That of the module imported into (see its part); for the import itself Art. 6(1)(f) GDPR."},
			Retention: Text{
				De: "Im Kern nicht gespeichert: Datei und Zeilen liegen nur im Arbeitsspeicher der Anfrage. Das Prüfprotokoll hält Modul, Liste, Ergebnis und Anzahlen fest. Was das Modul speichert, steht in seinem Beitrag.",
				En: "Not stored in the core: file and rows are only in the memory of the request. The audit log records module, list, result and counts. What the module stores is in its part.",
			},
			RetentionDays:         days(0),
			Recipients:            Text{De: "Das Modul, dem die Liste gehört; das Pseudonym von Mitgliedern nur mit Zustimmung der Administration für diese Liste.", En: "The module the list belongs to; the pseudonym of members only with the consent of the administration for that list."},
			RecipientCategories:   []string{CategoryInternal},
			ThirdCountryTransfers: []Transfer{},
		},
	},
}

// AIRecordID is the record of the calls of the AI gateway.
const AIRecordID = "ai_requests"

// CatalogFetchID is the record of the fetch of the module catalogs of
// other publishers.
const CatalogFetchID = "module_catalog_fetch"

// CatalogFetch is the record of the hourly fetch of the catalogs of the
// publishers the club subscribed to (Verwaltung → Module → Anbieter). It
// is not part of Core: the record of processing activities shows it only
// while there is a subscription (ropa.Options.CatalogSubscriptions).
var CatalogFetch = Record{
	ID:      CatalogFetchID,
	Storage: "module_publishers",
	Purpose: Text{
		De: "Abruf von Modulkatalogen, um Module anderer Anbieter anzubieten: Der Server ruft den signierten Modulkatalog jedes abonnierten Anbieters direkt nach dem Abschließen eines Abos ab, danach etwa stündlich und beim Öffnen der Modulseite, dann höchstens alle 15 Minuten.",
		En: "Fetching module catalogs to offer modules of other publishers: the server fetches the signed module catalog of every subscribed publisher right after a subscription starts, then about every hour and when the modules page opens, then at most every 15 minutes.",
	},
	DataCategories: Text{
		De: "Beim Anbieter: die IP-Adresse des Servers und der Zeitpunkt jedes Abrufs, keine Mitgliederdaten (die Anfrage nennt weder Verein noch Version). Im Kern: Kurzname, Adresse und Schlüssel-Fingerabdruck des Anbieters, Zeitpunkt und Ergebnis des letzten Abrufs.",
		En: "At the publisher: the IP address of the server and the time of every fetch, no member data (the request names neither club nor version). In the core: short name, address and key fingerprint of the publisher, time and result of the last fetch.",
	},
	DataSubjects: Text{
		De: "Keine Mitglieder. Betreibt eine Person den Server unter einer privaten Adresse, mittelbar diese Person.",
		En: "No members. If a person runs the server under a private address, indirectly that person.",
	},
	LegalBasis: Text{De: "Art. 6 Abs. 1 lit. f DSGVO (Module und deren Updates bereitstellen).", En: "Art. 6(1)(f) GDPR (providing modules and their updates)."},
	Retention: Text{
		De: "Im Kern bis zum Ende des Abos, dann sofort. Beim Anbieter nach dessen Angaben.",
		En: "In the core until the subscription ends, then at once. At the publisher according to its own terms.",
	},
	Recipients: Text{
		De: "Der jeweilige Anbieter des Katalogs, den die Verwaltung selbst einträgt; VereinOS prüft ihn nicht. Wo er seinen Katalog bereitstellt, ergibt sich aus der eingetragenen Adresse.",
		En: "The publisher of each catalog, entered by the administration itself; VereinOS does not check it. Where it serves its catalog follows from the address entered.",
	},
	RecipientCategories:   []string{CategoryThirdParty},
	ThirdCountryTransfers: []Transfer{},
}

// WithRecord returns a copy of doc with rec after its records; doc itself
// stays.
func WithRecord(doc *Doc, rec Record) *Doc {
	out := *doc
	out.Records = append(slices.Clone(doc.Records), rec)
	return &out
}

// memberRetention is the retention of every optional field of a member
// (docs/datenschutz/mitglieder-angaben.md).
var memberRetention = Text{
	De: "Wie das Mitglied: bis zum Austritt, danach so viele volle Kalenderjahre nach dem Austrittsjahr, wie der Verein eingestellt hat; auf Antrag sofort. Schaltet der Verein die Angabe aus, wird sie bei allen Mitgliedern sofort gelöscht. Sicherungen enthalten sie bis zu 14 Tage länger.",
	En: "Like the member: until leaving, then as many full calendar years after the year of leaving as the club has set; on request at once. If the club turns the field off, it is erased for every member at once. Backups hold it up to 14 days longer.",
}

func memberField(id string, purpose, categories, recipients Text) Record {
	return Record{
		ID:                    id,
		Storage:               "members",
		Purpose:               purpose,
		DataCategories:        categories,
		DataSubjects:          Text{De: "Mitglieder des Vereins.", En: "Members of the club."},
		LegalBasis:            Text{De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach der Satzung).", En: "Art. 6(1)(b) GDPR (membership under the statutes)."},
		Retention:             memberRetention,
		Recipients:            recipients,
		RecipientCategories:   []string{CategoryInternal},
		ThirdCountryTransfers: []Transfer{},
	}
}

var (
	memberFieldRecipients = Text{
		De: "Keine. Einsicht nur für berechtigte Personen im Verein (core.members.read); Module erhalten die Angabe nicht.",
		En: "None. Only authorised persons in the club can see it (core.members.read); modules do not receive it.",
	}
	// memberFieldRecords are the optional fields of a member, one record
	// per field or group of fields, in the order of the member form.
	memberFieldRecords = []Record{
		memberField("member_number",
			Text{De: "Mitgliedsnummer: das Mitglied in Listen, auf Papier und im Schriftverkehr eindeutig finden.", En: "Membership number: finding the member unambiguously in lists, on paper and in letters."},
			Text{De: "Mitgliedsnummer.", En: "Membership number."}, memberFieldRecipients),
		memberField("member_email",
			Text{De: "Kontakt per E-Mail: Einladungen (z. B. zur Mitgliederversammlung) und Mitteilungen des Vereins.", En: "Contact by e-mail: invitations (e.g. to the general meeting) and notices of the club."},
			Text{De: "E-Mail-Adresse.", En: "E-mail address."}, memberFieldRecipients),
		memberField("member_phone",
			Text{De: "Kontakt per Telefon, z. B. bei kurzfristigen Änderungen.", En: "Contact by phone, e.g. for short-notice changes."},
			Text{De: "Telefonnummer.", En: "Phone number."}, memberFieldRecipients),
		memberField("member_address",
			Text{De: "Postanschrift: Einladungen und Schreiben des Vereins per Brief.", En: "Postal address: invitations and letters of the club by post."},
			Text{De: "Straße und Hausnummer, Postleitzahl, Ort, Land (soweit eingeschaltet).", En: "Street and house number, postal code, city, country (as far as turned on)."},
			Text{
				De: "Berechtigte Personen im Verein (core.members.read). Module nur mit „Anschriften von Mitgliedern lesen“ (core.register.address) und Zustimmung der Administration, je Mitglied für einen Beleg (Eintrag module_member_address).",
				En: "Authorised persons in the club (core.members.read). Modules only with \"read the postal address of members\" (core.register.address) and the consent of the administration, per member for a document (record module_member_address).",
			}),
		memberField("member_birth_date",
			Text{De: "Geburtsdatum: Zuordnung zu Jugend- und Altersgruppen, Ehrungen.", En: "Date of birth: assignment to youth and age groups, honours."},
			Text{De: "Geburtsdatum.", En: "Date of birth."},
			Text{
				De: "Keine. Einsicht nur für berechtigte Personen im Verein mit dem eigenen Recht core.members.birthdate; Module erhalten die Angabe nicht.",
				En: "None. Only authorised persons in the club with the separate right core.members.birthdate can see it; modules do not receive it.",
			}),
	}
	// memberFieldRecord is the record of each optional field.
	memberFieldRecord = map[string]string{
		"member_number": "member_number",
		"email":         "member_email",
		"phone":         "member_phone",
		"street":        "member_address",
		"postal_code":   "member_address",
		"city":          "member_address",
		"country":       "member_address",
		"birth_date":    "member_birth_date",
	}
)

// MemberFields returns the records of the optional member fields among
// fields (names of members.OptionalFields), once each, in the order of the
// member form; unknown names are left out. The record of processing
// activities shows those turned on, the access report those with a value.
func MemberFields(fields []string) []Record {
	want := map[string]bool{}
	for _, f := range fields {
		if id, ok := memberFieldRecord[f]; ok {
			want[id] = true
		}
	}
	out := []Record{}
	for _, r := range memberFieldRecords {
		if want[r.ID] {
			out = append(out, r)
		}
	}
	return out
}

// WithMemberFields returns a copy of doc with recs after the record
// "members" (at the start without it); doc itself stays.
func WithMemberFields(doc *Doc, recs []Record) *Doc {
	if len(recs) == 0 {
		return doc
	}
	out := *doc
	at := 0
	for i, r := range doc.Records {
		if r.ID == "members" {
			at = i + 1
			break
		}
	}
	out.Records = make([]Record, 0, len(doc.Records)+len(recs))
	out.Records = append(out.Records, doc.Records[:at]...)
	out.Records = append(out.Records, recs...)
	out.Records = append(out.Records, doc.Records[at:]...)
	return &out
}

// MailModuleID is the record of the mail of modules.
const MailModuleID = "mail_module"

// MailModule is an installed module with core.mail.send: its name and the
// names of the kinds of mail it declares (provides.mail), none for a
// module that names no kind.
type MailModule struct {
	Name  Text
	Kinds []Text
}

// WithMailKinds returns a copy of doc whose record MailModuleID lists
// the kinds of mail of each module in mods in PurposeItems, one item per
// module in their order; its purpose and doc itself stay. Without mods it
// returns doc.
func WithMailKinds(doc *Doc, mods []MailModule) *Doc {
	if len(mods) == 0 {
		return doc
	}
	items := make([]Text, 0, len(mods))
	for _, m := range mods {
		if len(m.Kinds) == 0 {
			items = append(items, Text{De: m.Name.De + ": keine angemeldete Mailart (allgemeine Mitteilungen)", En: m.Name.En + ": no declared kind of mail (general notices)"})
			continue
		}
		var de, en []string
		for _, k := range m.Kinds {
			de, en = append(de, k.De), append(en, k.En)
		}
		items = append(items, Text{De: m.Name.De + ": " + strings.Join(de, ", "), En: m.Name.En + ": " + strings.Join(en, ", ")})
	}
	out := *doc
	out.Records = slices.Clone(doc.Records)
	for i := range out.Records {
		if out.Records[i].ID == MailModuleID {
			out.Records[i].PurposeItems = items
		}
	}
	return &out
}
