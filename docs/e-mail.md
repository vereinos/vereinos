# E-Mail (Vereinspostfach)

Der Kern kann über ein **vorhandenes Postfach des Vereins** E-Mails verschicken, etwa beim Webhoster oder bei einem E-Mail-Anbieter. Einen eigenen Mailserver betreibt VereinOS nicht (Entscheidung 2026-10-24, Vorbild hitobito: Versand über ein konfiguriertes SMTP-Relay). Heute gibt es nur die Einrichtung und eine Test-Mail; Hinweise per E-Mail baut ein späterer Job auf der internen Schnittstelle `mail.Sender` auf (Paket `core/internal/mail`).

Nicht im Umfang: Versand von Benachrichtigungen, ein Recht für Module, Warteschlange und Wiederholung, HTML-Mails, Anhänge, OAuth2, Empfang (IMAP), unverschlüsselte Verbindungen und ein Schalter „Zertifikat nicht prüfen“.

## Daten

Eine Tabelle `mail_settings` mit höchstens einer Zeile (Migration `0024_mail.sql`, `id = 1` per CHECK):

| Feld | Inhalt | Zweck |
|------|--------|-------|
| `host` | DNS-Name (klein) oder IP-Adresse des SMTP-Servers, höchstens 253 Zeichen | Verbindung |
| `port` | 1–65535 | Verbindung |
| `security` | `starttls` (meist Port 587) oder `tls` (meist Port 465) | Verschlüsselung |
| `username` | Benutzername beim Server, höchstens 254 Zeichen; leer = ohne Anmeldung (Relay im eigenen Netz) | Anmeldung |
| `sender_address` | Absenderadresse, nur ASCII, ohne Anzeigenamen | `From` |
| `sender_name` | Absendername, höchstens 100 Zeichen, ohne Steuerzeichen; darf leer sein | `From` |
| `password_enc` | Passwort, verschlüsselt (AES-GCM) | Anmeldung |
| `updated_at` | letzte Änderung (UTC) | Betrieb und Support |

**Passwort:** Der Kern speichert nur das Chiffrat. Der Schlüssel wird per HKDF-SHA256 aus `core.key` abgeleitet, mit eigenem Label `vereinos smtp password v1`; Zusatzdaten sind `mail_settings`. Es erscheint nie in einer Antwort, einem Log, einer Fehlermeldung oder dem Prüfprotokoll. Wird `core.key` ersetzt, lässt es sich nicht mehr entschlüsseln: Es gilt dann als nicht gesetzt (`password_set: false`), der Kern schreibt eine Warnung ohne Inhalt ins Log, und der Admin gibt es neu ein. Bis dahin bricht ein Versand mit gesetztem Benutzer vor dem Verbindungsaufbau ab (`ErrPasswordMissing`, Test-Mail `409 password_missing`). Ohne Benutzername wird kein Passwort aufbewahrt.

Benutzername und Absenderadresse können eine Person nennen (z. B. `vorstand.mueller@…`). Zweck, Frist und Rechte: [Verarbeitungsverzeichnis](datenschutz/e-mail.md). `DELETE` löscht die Zeile samt Passwort sofort.

## Versand

- Nur verschlüsselt, das Zertifikat wird **immer** geprüft (`ServerName` = Host, mindestens TLS 1.2, Systemzertifikate). `tls` spricht TLS ab dem ersten Byte; `starttls` verbindet im Klartext und verlangt STARTTLS: Bietet der Server es nicht an, bricht der Kern vor jeder Anmeldung ab.
- Anmeldung mit `AUTH PLAIN`, nur über die verschlüsselte Verbindung.
- Zeitlimits: Verbindungsaufbau 10 s, ganze Sitzung 30 s (`SetDeadline`), dazu der Kontext der Anfrage.
- Antwortgröße: Eine Sitzung liest höchstens 64 KiB vom Server (bei STARTTLS samt TLS-Handshake), danach bricht sie mit `failed` ab. `net/smtp` begrenzt Antwortzeilen selbst nicht.
- Nachricht: ein Empfänger, nur Text, UTF-8, quoted-printable; Kopfzeilen `From` (Name und Adresse), `To`, `Subject` (RFC 2047), `Date`, `Message-ID`, `MIME-Version`. Zeilenumbrüche in Adressen oder Betreff werden vor dem Verbindungsaufbau abgelehnt (Header-Injection).
- Bibliothek: `net/smtp` der Go-Standardbibliothek, keine zusätzliche Abhängigkeit.

Fehler kommen grob klassifiziert, damit die Funktion nicht als Port-Scanner ins interne Netz taugt; die Rohantwort des Servers geht nie an den Client:

| Code | Bedeutung |
|------|-----------|
| `unreachable` | Server nicht erreichbar (Name unbekannt, Port zu, Verbindung abgelehnt) |
| `timeout` | keine Antwort innerhalb der Zeitlimits |
| `certificate_invalid` | Zertifikat ungültig, abgelaufen oder für einen anderen Namen |
| `starttls_unsupported` | Server bietet kein STARTTLS an |
| `auth_failed` | Anmeldung abgelehnt oder nicht angeboten |
| `sender_rejected` | Absenderadresse abgelehnt |
| `recipient_rejected` | Empfängeradresse abgelehnt |
| `failed` | alles andere |

Eine Sperrliste für interne Adressen gibt es nicht, weil manche Vereine ein Relay im eigenen Netz nutzen.

## Recht

Alle Aufrufe brauchen `core.club.write` (siehe [Rollen und Rechte](rollen.md)). `PUT`, `DELETE` und die Test-Mail brauchen zusätzlich eine **frische Sitzung** (`403 reauth_required`, die Oberfläche fragt dann nach dem Passkey oder Code und wiederholt): Schon eine Änderung des Hosts ohne neues Passwort würde das gespeicherte Passwort an einen fremden Server schicken. Module erreichen weder die API noch das Paket.

## API

Alle Antworten tragen `Cache-Control: no-store`. Bodies sind höchstens 4 KiB groß (`413 too_large`), müssen `Content-Type: application/json` haben (`415`) und dürfen keine unbekannten Felder enthalten (`400 invalid_body`). Ohne Sitzung kommt `401 unauthenticated`, ohne Recht `403 forbidden`.

| Aufruf | Antwort |
|--------|---------|
| `GET /api/v1/mail` | `200 {"configured": true, "host", "port", "security", "username", "sender_address", "sender_name", "password_set": bool, "updated_at"}`; ohne Einrichtung `200 {"configured": false}` |
| `PUT /api/v1/mail` mit `host`, `port`, `security`, `sender_address` (Pflicht), `username`, `sender_name`, `password` | `200` mit dem gespeicherten Stand. `password` fehlt = unverändert, String = neu setzen, `""` ist ungültig |
| `DELETE /api/v1/mail` | `204`, auch wenn nichts eingerichtet war |
| `POST /api/v1/mail/test?lang=de\|en` mit `{"to": "…"}` | `204` gesendet; `502 {"error": "<code>"}`; `409 not_configured`; `409 password_missing` (Benutzer gesetzt, Passwort nicht lesbar, es wird nichts verbunden); `429 too_many_requests` mit `Retry-After` |

Feldfehler: `400 {"error": "invalid", "fields": {...}}` mit `required`, `too_long`, `invalid` oder `invalid_chars`. Ein Passwort ohne Benutzername ist `invalid`; ein Benutzername ohne gespeichertes Passwort verlangt eines (`password: required`).

**Test-Mail:** Betreff „VereinOS: Test-Mail“, Text „Diese Nachricht bestätigt, dass VereinOS über dieses Postfach senden kann.“ (englisch mit `lang=en`), ohne Vereins- oder Personendaten außer dem Absender. Höchstens 5 pro Stunde je Konto und 20 pro Stunde insgesamt (Token-Bucket im Speicher, nach einem Neustart wieder voll). Die Empfängeradresse wird weder gespeichert noch geloggt noch protokolliert.

## Prüfprotokoll

- `mail.update` – Ziel `mail/mail`, Detail `fields` mit den Namen der geänderten Felder (ein neues oder entferntes Passwort als `password`), nie Werte. Ein `PUT` ohne Änderung schreibt keinen Eintrag.
- `mail.delete` – wenn eine Einrichtung gelöscht wurde.
- `mail.test` – Detail `result`: `ok` oder einer der Fehlercodes, **keine** Empfängeradresse. Abgelehnte Eingaben und das Rate-Limit schreiben keinen Eintrag.

Zweck und Frist folgen dem [Prüfprotokoll](datenschutz/pruefprotokoll.md).

## Oberfläche

Verwaltung → Verein → „E-Mail“ (`/verwaltung/verein/e-mail`, Recht `core.club.write`). Der Pfad heißt „e-mail“, weil `/postfach` schon das [Postfach der Mitglieder](postfach.md) ist. Eine Seite mit Formular (Host, Port, Verschlüsselung, Benutzer, Passwort, Absendername, Absenderadresse) und dem Bereich „Test-Mail senden“. Beim Wechsel der Verschlüsselung schlägt die Seite den üblichen Port vor. Das Passwortfeld bleibt leer; „gesetzt“ zeigt, dass eins gespeichert ist, und leer lassen heißt unverändert. „Einrichtung entfernen“ fragt nach. Hilfe: [E-Mail-Postfach](hilfe/de/e-mail.md).

## Später

Job „E-Mail-Hinweis“ (nutzt `mail.Sender`), Recht `core.mail.send` für Module, CLI `vos mail set|test`, Einbindung in den Einrichtungsassistenten, Übernahme in den Stand/Transport (ohne Passwort).
