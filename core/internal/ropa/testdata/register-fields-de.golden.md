# Verzeichnis von Verarbeitungstätigkeiten (Art. 30 DSGVO)

- **Verantwortlicher:** \# TSV \<Beispiel> \| Imker
- **Anschrift:** Lindenweg 1\
  09111 Chemnitz
- **Vertretung (Vorstand nach § 26 BGB):** Erika Muster\
  Max Muster
- **Kontakt:** vorstand@example.org
- **Datenschutzbeauftragter:** Dr. Daten \<dsb@example.org>
- **Stand:** 2026-11-04 09:30 UTC

## Kern

### members

| Angabe | Inhalt |
| --- | --- |
| Zweck | Mitglieder (de) |
| Betroffene | Mitglieder (de) |
| Datenarten | Name (de) |
| Rechtsgrundlage | Art. 6 (de) |
| Empfänger | Niemand (de) |
| Frist | Austritt (de) |
| Empfängerkategorien | Berechtigte Personen im Verein |
| Drittlandübermittlung | Keine |
| Speicherort | `members` |

### member_email

| Angabe | Inhalt |
| --- | --- |
| Zweck | Kontakt per E-Mail: Einladungen (z. B. zur Mitgliederversammlung) und Mitteilungen des Vereins. |
| Betroffene | Mitglieder des Vereins. |
| Datenarten | E-Mail-Adresse. |
| Rechtsgrundlage | Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach der Satzung). |
| Empfänger | Keine. Einsicht nur für berechtigte Personen im Verein (core.members.read); Module erhalten die Angabe nicht. |
| Frist | Wie das Mitglied: bis zum Austritt, danach so viele volle Kalenderjahre nach dem Austrittsjahr, wie der Verein eingestellt hat; auf Antrag sofort. Schaltet der Verein die Angabe aus, wird sie bei allen Mitgliedern sofort gelöscht. Sicherungen enthalten sie bis zu 14 Tage länger. |
| Empfängerkategorien | Berechtigte Personen im Verein |
| Drittlandübermittlung | Keine |
| Speicherort | `members` |

### member_address

| Angabe | Inhalt |
| --- | --- |
| Zweck | Postanschrift: Einladungen und Schreiben des Vereins per Brief. |
| Betroffene | Mitglieder des Vereins. |
| Datenarten | Straße und Hausnummer, Postleitzahl, Ort, Land (soweit eingeschaltet). |
| Rechtsgrundlage | Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach der Satzung). |
| Empfänger | Berechtigte Personen im Verein (core.members.read). Module nur mit „Anschriften von Mitgliedern lesen“ (core.register.address) und Zustimmung der Administration, je Mitglied für einen Beleg (Eintrag module_member_address). |
| Frist | Wie das Mitglied: bis zum Austritt, danach so viele volle Kalenderjahre nach dem Austrittsjahr, wie der Verein eingestellt hat; auf Antrag sofort. Schaltet der Verein die Angabe aus, wird sie bei allen Mitgliedern sofort gelöscht. Sicherungen enthalten sie bis zu 14 Tage länger. |
| Empfängerkategorien | Berechtigte Personen im Verein |
| Drittlandübermittlung | Keine |
| Speicherort | `members` |

### member_birth_date

| Angabe | Inhalt |
| --- | --- |
| Zweck | Geburtsdatum: Zuordnung zu Jugend- und Altersgruppen, Ehrungen. |
| Betroffene | Mitglieder des Vereins. |
| Datenarten | Geburtsdatum. |
| Rechtsgrundlage | Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach der Satzung). |
| Empfänger | Keine. Einsicht nur für berechtigte Personen im Verein mit dem eigenen Recht core.members.birthdate; Module erhalten die Angabe nicht. |
| Frist | Wie das Mitglied: bis zum Austritt, danach so viele volle Kalenderjahre nach dem Austrittsjahr, wie der Verein eingestellt hat; auf Antrag sofort. Schaltet der Verein die Angabe aus, wird sie bei allen Mitgliedern sofort gelöscht. Sicherungen enthalten sie bis zu 14 Tage länger. |
| Empfängerkategorien | Berechtigte Personen im Verein |
| Drittlandübermittlung | Keine |
| Speicherort | `members` |

### mail

| Angabe | Inhalt |
| --- | --- |
| Zweck | Zweck E-Mail |
|  | • Beiträge: Vorabankündigung, Zahlungserinnerung |
|  | • \# Chat \| \<Mail> |
| Betroffene | Vorstand |
| Datenarten | Postfach |
| Rechtsgrundlage | Art. 6 Abs. 1 lit. f DSGVO |
| Empfänger | niemand |
| Frist | bis zur Änderung |
| Empfängerkategorien | Keine |
| Drittlandübermittlung | Keine |
| Speicherort | `settings` |

## Technische und organisatorische Maßnahmen (Art. 32 DSGVO)

- Verschlüsselte Übertragung: Verbindungen zum Kern laufen über HTTPS (TLS), mit eigenem, automatisch erneuertem Zertifikat oder hinter einem Proxy des Vereins. Module erreicht der Kern nur intern, mit einem signierten Aufruf je Anfrage.
- Anmeldung: mit Passkey und Benutzerverifikation, ohne Passwort, oder über einen externen Anbieter, den der Verein freischaltet. Eine Authenticator-App dient als zweiter Faktor; heikle Änderungen verlangen eine frische Bestätigung mit Passkey oder Code.
- Funktionen und Rechte: Jede Verwaltungsfunktion verlangt ein eigenes Recht, das der Kern bei jeder Anfrage prüft. Module erhalten nur die Rechte aus ihrem Manifest und je Modul verschiedene pseudonyme Kennungen.
- Prüfprotokoll: Verwaltungsaktionen stehen mit Zeit, Auslöser und Ziel in einem verketteten, gegen Änderung gesicherten Protokoll, ohne Namen und Inhalte.
- Verschlüsselte Backups: Kern und Module werden nachts gesichert und mit age verschlüsselt; der geheime Schlüssel liegt nie auf dem Server. Alte Backups löscht der Kern nach der Frist.
- Container-Härtung: Module laufen rootless, mit schreibgeschütztem Dateisystem, ohne Capabilities, mit Speicher- und CPU-Grenzen und ohne Internet, sofern sie es nicht offen anfragen. Jedes Modul hat eine eigene Datenbank.
- Löschfristen: Der Kern löscht nach den Fristen dieses Verzeichnisses selbst und gibt endgültige Löschungen an alle Module weiter, bis sie bestätigt sind.
- Mehr dazu, auch was der Verein selbst ergänzen sollte, steht in der Hilfe unter /hilfe/verarbeitungsverzeichnis.
