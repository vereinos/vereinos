package dataexport

import "encoding/json"

func days(n int) *int { return &n }

// coreRecords are the processings of the core this report covers, in the
// form of vos-records.v1. The texts follow docs/datenschutz/anmeldung.md,
// docs/datenschutz/pruefprotokoll.md and docs/mitglieder.md; change them
// together.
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
	},
}

// coreRecordsJSON is core/records.json.
var coreRecordsJSON = func() []byte {
	b, err := json.MarshalIndent(coreRecords, "", "  ")
	if err != nil {
		panic(err)
	}
	return b
}()
