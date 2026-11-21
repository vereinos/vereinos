# E-Mail (Vereinspostfach)

Der Kern kann über ein **vorhandenes Postfach des Vereins** E-Mails verschicken, etwa beim Webhoster oder bei einem E-Mail-Anbieter. Einen eigenen Mailserver betreibt VereinOS nicht (Entscheidung 2026-10-24, Vorbild hitobito: Versand über ein konfiguriertes SMTP-Relay). Heute gibt es die Einrichtung, eine Test-Mail, [Einladungen per E-Mail](#einladungen) und die [Rundmail](#rundmail) an Abteilungen und Gruppen; weitere Nachrichten bauen spätere Jobs auf der internen Schnittstelle `mail.Sender` auf (Paket `core/internal/mail`).

Nicht im Umfang: Versand von Benachrichtigungen, ein Recht für Module, Wiederholung nach Fehlern, HTML-Mails, Anhänge, OAuth2, Empfang (IMAP), unverschlüsselte Verbindungen und ein Schalter „Zertifikat nicht prüfen“.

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
- Nachricht: ein Empfänger, nur Text, UTF-8, quoted-printable; Kopfzeilen `From` (Name und Adresse), `To`, `Subject` (RFC 2047), `Date`, `Message-ID`, `MIME-Version`; mit `mail.Message.Unsubscribe` (nur `https`) zusätzlich `List-Unsubscribe` und `List-Unsubscribe-Post: List-Unsubscribe=One-Click` (RFC 8058). Zeilenumbrüche in Adressen oder Betreff werden vor dem Verbindungsaufbau abgelehnt (Header-Injection).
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

## Einladungen {#einladungen}

Wer Mitglieder einladen darf (`core.accounts.invite`, frische Sitzung), kann den Einladungslink direkt über das Vereinspostfach an die **beim Mitglied hinterlegte Adresse** schicken lassen (Feld `email`, siehe [Mitglieder](mitglieder.md)). An eine frei eingegebene Adresse sendet der Kern nie; so taugt er nicht als Spam-Relay. Vorbild hitobito: Versand nach dem Speichern, der Link bleibt in der Oberfläche sichtbar.

- **Anfrage:** `POST /api/v1/accounts/invites` mit zusätzlich `"send_mail": true` und `"lang"` (BCP-47-Code wie `de` oder `de-AT`; unbekannte Sprachen bekommen den Rückfall von `i18n.T`, also Englisch). Die Einladung entsteht wie bisher (Rechte, frische Sitzung, Prüfung der Gruppen-Rollen); erst **nach dem Commit** wird versendet.
- **Antwort:** `201` mit `link`, `qr` und zusätzlich `"mail"`: `sent`, `no_address` (Feld aus oder leer), `not_configured`, `password_missing`, `rate_limited` oder einer der Fehlercodes aus [Versand](#versand). Ohne `send_mail` fehlt das Feld. Scheitert der Versand, bleibt die Einladung gültig; der Link wird wie bisher zum Kopieren und als QR-Code gezeigt.
- **Vorab-Abfrage:** `GET /api/v1/accounts/invites/mail?member_id=<id>` (Recht `core.accounts.invite`, nicht nur Lesen) → `{"available": bool, "reason": "not_configured" | "no_address" | null, "address_from_scope": bool}`, **ohne** die Adresse. `address_from_scope` ist wahr, wenn der jüngste Eintrag `member.create`/`member.update` mit `email` in `fields` die Markierung `scope=department` trägt, also eine Abteilungsleitung die Adresse zuletzt gesetzt hat ([Schreiben mit Geltungsbereich](rollen.md#schreiben-mit-geltungsbereich)); ohne Eintrag (auch nach Ablauf der Frist des Prüfprotokolls) `false`. Weder Adresse noch Akteur stehen in der Antwort. Der Einladungsdialog zeigt dann einen Hinweis und lässt „per E-Mail senden“ zunächst aus. Ein Postfach mit unlesbarem Passwort zählt hier als `not_configured`.
- **Nachricht:** Betreff „Einladung zu <Verein>“ (ohne Vereinsnamen „Einladung zu VereinOS“), Text mit Vereinsname, Link (`<public_url>/einladung#<token>`), Ablaufdatum in der Zeitzone des Servers und dem Hinweis „Wenn du das nicht erwartest, ignoriere diese Nachricht.“ Texte aus `core/internal/i18n/locales/{de,en}.json` (`mail.invite.*`). Nur Text, ein Empfänger; kein Name der einladenden Person, keine weiteren Mitgliedsdaten. Steuerzeichen und Zeilenumbrüche im Vereinsnamen werden zu Leerzeichen, damit er keine Kopfzeile einschleusen kann.
- **Ratenbegrenzung:** höchstens 30 Einladungs-Mails pro Stunde je Konto und 100 insgesamt (Token-Bucket im Speicher). Darüber `rate_limited`; die Einladung entsteht trotzdem. Mails ohne Adresse oder Postfach zählen nicht.
- **Verdrahtung:** `auth` kennt nur die Schnittstelle `auth.InviteMailer` (gesetzt in `vos-core` wie `SetGroupRoleCheck`) und liest weiter nur `id` und `left_on` von `members`. Die Umsetzung im Paket `core/internal/invitemail` liest die Adresse über `members.Service.EmailOf` und sendet über `mail.Sender`.
- **Log:** Fehlschläge nur mit Code, nie Adresse, Betreff oder Link.

Kein eigenes Recht: Wer einladen darf, darf die Einladung auch zustellen lassen. Ein Recht `core.mail.send` für Module kommt erst mit einer Mail-Schnittstelle für Module.

## Rundmail {#rundmail}

Vorstand und Abteilungsleitungen schreiben den Mitgliedern **einer Abteilung samt Unterabteilungen** oder **einer Gruppe** über das Vereinspostfach (K5-ii-a). Der Kern schickt jedem Mitglied eine eigene Mail mit genau einer `To`-Adresse, ohne `Cc`/`Bcc`, nur an die Adresse am Mitglied. Vorbild hitobito „Abo/Mailing-Liste“ und RFC 8058. Datenschutz: [Rundmail](datenschutz/rundmail.md).

**Recht `core.mail.broadcast`** (ohne Voraussetzung, *scopable*): Wer es nur für eine Abteilung hat (siehe [Rollen mit Geltungsbereich](rollen.md#rollen-mit-geltungsbereich)), schreibt an diese Abteilung und ihre Unterabteilungen und sieht seine eigenen Läufe. Gruppen als Ziel und die Läufe aller gehen nur mit dem Recht vereinsweit, weil Gruppen über Abteilungen hinweg reichen. Ein Ziel außerhalb des Bereichs antwortet wie ein unbekanntes (`404`). Abteilungsleitungen sehen nur Zahlen, nie Namen oder Adressen.

**Empfänger** am Tag des Versands: bei einer Abteilung `departments.MembersInScope` über den Teilbaum, bei einer Gruppe `groups.MembersOf` am Tag, jeweils ohne Ausgetretene. Ausgelassen werden Mitglieder ohne Adresse oder mit ausgeschaltetem Feld E-Mail (`members.EmailOf` liefert leer) und Mitglieder mit Widerspruch. Adresse und Widerspruch prüft der Kern erst **unmittelbar vor jeder einzelnen Mail**: Ein Widerspruch während des Laufs zählt sofort, ein ausgeschaltetes Feld stoppt alle weiteren Mails.

**Versand.** Ein Worker im Kern (`broadcast.Service.Run`) arbeitet die Läufe der Reihe nach ab, höchstens 20 Mails pro Minute (mindestens 3 s Abstand, nach einem Neustart auch vor der ersten). Vor jeder Mail nimmt er das Mitglied aus der Warteschlange und zählt es als `failed`, erst nach der Annahme durch den Server als `sent`: Nach einem Absturz bekommt niemand eine zweite Mail, das Mitglied zählt dann als fehlgeschlagen. Nach einem Neustart setzt der Worker offene Läufe fort. Ein Fehler bei einem Empfänger zählt als `failed`, ohne neuen Versuch. Bei `not_configured`, `password_missing`, `auth_failed` oder 5 Fehlern in Folge endet der Lauf als `aborted`, der Rest der Warteschlange zählt als `failed`. Beim Ende werden Betreff und Text gelöscht (`CHECK` in der Tabelle).

**Nachricht:** Betreff und Text wie geschrieben, dahinter ein Fuß (`mail.broadcast.*` in `core/internal/i18n/locales`, Sprache des Laufs): „Du bekommst diese Rundmail als Mitglied von <Verein>, <Abteilung/Gruppe>.“ und „Keine Rundmails mehr bekommen: <public_url>/abmelden#<token>“. Ist `public_url` `https`, kommt `List-Unsubscribe: <…/api/v1/mail/unsubscribe/<token>>` mit One-Click dazu.

**Grenzen:** Betreff höchstens 200 Zeichen, eine Zeile; Text höchstens 20 000 Zeichen, nur Text (Zeilenumbrüche und Tabulatoren erlaubt, sonst keine Steuerzeichen). Höchstens 2 000 Empfänger je Lauf, 5 Läufe je Konto in 24 Stunden, 3 wartende Läufe insgesamt; darüber `429 rate_limited` mit `fields.limit` = `recipients`, `per_day` oder `queued`, damit die Oberfläche nur die greifende Grenze nennt. Ohne Empfänger `409 no_recipients`.

**Abmeldelink.** Token = `base64url(member_id ‖ HMAC-SHA256)`, Schlüssel per HKDF aus `core.key` mit dem Label `vereinos mail unsubscribe v1`; Vergleich in konstanter Zeit, kein Ablauf. Das Token kann nur einen Widerspruch setzen, nie zurücknehmen oder etwas lesen. Die Seite `/abmelden#<token>` braucht keine Anmeldung, zeigt den Vereinsnamen und sendet erst nach dem Klick auf „Keine Rundmails mehr bekommen“; GET ändert nie etwas (Link-Scanner). Wird `core.key` ersetzt, gelten alte Links nicht mehr.

| Aufruf | Recht | Antwort |
|--------|-------|---------|
| `GET /api/v1/mail/broadcasts/targets` | `core.mail.broadcast` | `{"departments": [{"id", "name"}], "groups": [...], "mailbox": "ready" \| "not_configured" \| "password_missing"}`; Abteilungen im Bereich mit Pfad als Name, Gruppen nur vereinsweit |
| `POST /api/v1/mail/broadcasts/preview` mit `{"target": {"kind": "department" \| "group", "id"}}` | dasselbe | `{"recipients", "no_address", "objected"}` als Zahlen |
| `POST /api/v1/mail/broadcasts` mit `target`, `subject`, `text`, `lang` (`de`/`en`) | dasselbe, frische Sitzung (`403 reauth_required`) | `202 {"id"}`; `400 invalid` mit Feldern, `404`, `409 not_configured` / `password_missing` / `no_recipients`, `429 rate_limited` |
| `GET /api/v1/mail/broadcasts` | dasselbe | `{"runs": [...]}` mit `id`, `created_by`, `target`, `target_name`, `lang`, `status`, Zählern, `created_at`, `finished_at` – nie Betreff oder Text; mit Bereich nur die eigenen |
| `POST /api/v1/mail/broadcasts/{id}/cancel` | eigene Läufe, vereinsweit alle | `204`; sonst `404`; beendet `409 finished` |
| `POST /api/v1/mail/unsubscribe` mit `{"token"}` | keins | immer `204` (auch bei falschem, fremdem oder unbekanntem Token und wiederholtem Aufruf); erst wird das HMAC geprüft: ungültige Tokens 10 je Minute und Adresse, gültige 10 je Minute und Mitglied (nicht je Adresse, weil One-Click-Aufrufe großer Anbieter von wenigen Adressen kommen), dann `429` |
| `POST /api/v1/mail/unsubscribe/{token}` | keins | One-Click (RFC 8058), Body egal, sonst wie oben; der Pfad wird nie geloggt |

**Daten:** Migration `0047_mail_broadcast.sql` mit `mail_objections` (Mitglied, Zeitpunkt, Weg `link` oder `admin`; geht mit dem Mitglied), `mail_broadcasts` (Lauf mit Zählern, 1 Jahr, täglicher Aufräumlauf) und `mail_broadcast_recipients` (Warteschlange nur mit Mitglieds-IDs, beim Ende leer). Dieselbe Migration legt die drei Trigger aus 0046 mit `core.mail.broadcast` in der Liste neu an.

**Oberfläche:** *Verwaltung → Rundmail* (`/verwaltung/rundmail`, Kachel auf der Startseite der Verwaltung; auch mit dem Recht nur im Bereich, `access.ScopedAdminRights`). Beim ersten Öffnen erklärt ein kurzer Assistent die Regeln („Später“ blendet ihn für diesen Besuch aus, „Jetzt nicht“ dauerhaft in diesem Browser; „Regeln anzeigen“ holt ihn zurück). Danach drei Schritte: Ziel, Betreff und Text, Vorschau mit Zahlen und dem Wortlaut des Fußes; erst „Senden“ mit Bestätigung verschickt. Assistent und Hilfe sagen, dass Pflichtmitteilungen nach Satzung (etwa die Einladung zur Mitgliederversammlung) nicht über die Rundmail gehen; die Vorschau sagt bei Abbestellungen, dass diese Mitglieder auch diese Mail nicht bekommen und anders erreicht werden müssen. Darunter die Läufe mit Zählern und „Abbrechen“. Ohne Postfach steht nur ein Hinweis, mit `core.club.write` mit Link zur Einrichtung. Hilfe: [Rundmail](hilfe/de/rundmail.md).

## Prüfprotokoll

- `mail.update` – Ziel `mail/mail`, Detail `fields` mit den Namen der geänderten Felder (ein neues oder entferntes Passwort als `password`), nie Werte. Ein `PUT` ohne Änderung schreibt keinen Eintrag.
- `mail.delete` – wenn eine Einrichtung gelöscht wurde.
- `mail.test` – Detail `result`: `ok` oder einer der Fehlercodes, **keine** Empfängeradresse. Abgelehnte Eingaben und das Rate-Limit schreiben keinen Eintrag.
- `mail.broadcast` – Ziel `mail_broadcast/<id>`, Details `target_kind`, `target_id`, `recipients` (Zahl).
- `mail.broadcast_done` – Akteur `system/mail.broadcast`, Details `status` und alle Zähler.
- `mail.broadcast_cancel` – wer den Lauf abgebrochen hat.
- `mail.objection` – Ziel `member/<id>`, Detail `source` (`link` oder `admin`); nur beim ersten Widerspruch.
- Nie Adresse, Betreff, Text oder Token.
- `invite.mail` – Versandprotokoll der Einladungen: Ziel `member/<id>`, Details `invite` (ID der Einladung) und `result` (Wert aus `"mail"`), nie Adresse, Betreff oder Link. Genau ein Eintrag je Einladung mit `send_mail: true`.

Zweck und Frist folgen dem [Prüfprotokoll](datenschutz/pruefprotokoll.md).

## Oberfläche

Verwaltung → Verein → „E-Mail“ (`/verwaltung/verein/e-mail`, Recht `core.club.write`). Der Pfad heißt „e-mail“, weil `/postfach` schon das [Postfach der Mitglieder](postfach.md) ist. Eine Seite mit Formular (Host, Port, Verschlüsselung, Benutzer, Passwort, Absendername, Absenderadresse) und dem Bereich „Test-Mail senden“. Beim Wechsel der Verschlüsselung schlägt die Seite den üblichen Port vor. Das Passwortfeld bleibt leer; „gesetzt“ zeigt, dass eins gespeichert ist, und leer lassen heißt unverändert. „Einrichtung entfernen“ fragt nach. Hilfe: [E-Mail-Postfach](hilfe/de/e-mail.md).

Einladungsdialog (Mitglied bearbeiten → „Einladen“): Ist das Postfach eingerichtet und beim Mitglied eine Adresse hinterlegt, fragt der Dialog zuerst mit dem Schalter „Link per E-Mail senden“ (Standard an) und zeigt danach das Ergebnis. Fehlt Postfach oder Adresse, nennt er den Grund und, nur mit `core.club.write`, einen Link zur Einrichtung; sonst „Gib den Link selbst weiter“. Link, QR-Code und Kopieren sind immer sichtbar.

Gast-Links (Gastgeber): Der Knopf „Per E-Mail“ öffnet das E-Mail-Programm des Gastgebers mit Betreff, Text und Link (`mailto:` ohne Empfänger). Der Kern versendet nichts und erfährt keine Adresse ([Gastkonten](konzept-gastkonten.md), E2).

## Später

**K5-ii-b** neue Versuche mit Backoff bei vorübergehenden Fehlern, Pausieren und Fortsetzen, Drosselung je Anbieter einstellbar; Widerspruch im eigenen Profil sehen und zurücknehmen, Anzeige am Mitglied; Pflichtmitteilungen nach Satzung ohne Widerspruchsfilter; CLI `vos mail broadcast`; „Einladung erneut senden“, CLI `vos accounts invite --mail`, Job „E-Mail-Hinweis“ (nutzt `mail.Sender`), Recht `core.mail.send` für Module mit Rückweg-API, CLI `vos mail set|test`, Einbindung in den Einrichtungsassistenten, Übernahme in den Stand/Transport (ohne Passwort).
