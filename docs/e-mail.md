# E-Mail (Vereinspostfach)

Der Kern kann über ein **vorhandenes Postfach des Vereins** E-Mails verschicken, etwa beim Webhoster oder bei einem E-Mail-Anbieter. Einen eigenen Mailserver betreibt VereinOS nicht (Entscheidung 2026-10-24, Vorbild hitobito: Versand über ein konfiguriertes SMTP-Relay). Heute gibt es die Einrichtung mit [Drosselung](#drosselung), eine Test-Mail, [Einladungen per E-Mail](#einladungen), die [Rundmail](#rundmail) an Abteilungen und Gruppen samt [Pflichtmitteilungen](#pflichtmitteilung), [Anhalten](#anhalten) und [E-Mails von Modulen](#module) (`core.mail.send`). Vorübergehende Fehler des Servers wiederholt der Kern ([Wiederholung](#wiederholung)).

Nicht im Umfang: Versand von Benachrichtigungen, HTML-Mails, Anhänge, OAuth2, Empfang (IMAP), unverschlüsselte Verbindungen und ein Schalter „Zertifikat nicht prüfen“.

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
| `per_minute` | Mails pro Minute, 1–60, Standard 20 (Migration 0049) | [Drosselung](#drosselung) |
| `per_hour` | Mails pro Stunde, 0–3600, Standard 0 = ohne Stundengrenze | [Drosselung](#drosselung) |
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

### Drosselung {#drosselung}

Alle Mails der Worker (Rundmail, Module und seit K5-ii-c auch die Einladungen) gehen durch **einen gemeinsamen Taktgeber** (`mail.Pacer`, nur im Speicher). Er hält `per_minute` als gleichmäßigen Abstand ein (bei 20 also 3 s, nach einem Start auch vor der ersten Mail) und `per_hour` über die letzte Stunde. Nach einem Neustart fängt die Stundenzählung neu an; das ist hingenommen, weil der Abstand je Minute weiter gilt. Typische Grenzen der Anbieter (Stand 2026, bitte beim eigenen Anbieter prüfen): Webhoster-Postfächer oft 100–500 Mails pro Stunde, Freemail-Konten (GMX, web.de, Gmail) ungefähr 100–500 pro Tag, eigene Relays meist ohne Grenze. Wer an mehr Mitglieder schreibt, als der Anbieter pro Stunde erlaubt, setzt `per_hour` knapp darunter: Die Rundmail dauert dann länger, landet aber nicht im Spamfilter oder in einer Sperre. Nur die Test-Mail geht sofort und zählt nicht mit.

**Vorlagen** (nur Oberfläche, `web/app/src/lib/mail-presets.ts`, die API bleibt gleich): Unter „Erweitert“ steht vor den Zahlenfeldern ein Auswahlfeld „Vorlage“, das `per_minute`/`per_hour` füllt; gespeichert wird wie bisher mit „Speichern“. Die Vorlagen heißen nach Arten, nicht nach Marken, weil sich die Grenzen ändern: „Eigener Server/Relay“ 60/0, „Microsoft 365/Exchange Online“ 30/0, „Webhoster-Postfach“ 10/250, „Freemail (GMX, web.de, Gmail, Outlook.com)“ 5/20 (≈ 480 pro Tag). Passen die Werte zu keiner Vorlage, zeigt das Feld „Eigene Werte“. Hinweis daneben: „Stand 2026, beim eigenen Anbieter prüfen“. Vorbild: die Anbieter-Assistenten von Thunderbird und Mailvelope.

### Wiederholung {#wiederholung}

`mail.SendError.Temporary` ist wahr bei `timeout`, `unreachable` und Antworten 4xx des Servers (`textproto.Error.Code` 400–499, etwa 421 „zu viele Verbindungen“ oder 450/451 Greylisting), falsch bei 5xx und allen übrigen Fällen. Nach einem vorübergehenden Fehler kommt die Mail mit `attempts+1` zurück in die Warteschlange und wartet `mail.Backoff`: 1, 5, 15 und 60 Minuten nach dem 1. bis 4. Fehler; der 5. vorübergehende Fehler ist endgültig (`mail.MaxAttempts`; `Backoff(5)` = 240 Minuten steht nur in der Tabelle, weil der Vertrag fünf Wartezeiten nennt, und wird nie benutzt). Ist **der Server oder die Verbindung** gestört (`SendError.Server`: `timeout`, `unreachable`, 421 oder ein 4xx vor `RCPT`), hält der Taktgeber zusätzlich **den ganzen Versand** an (`Hold`), aber höchstens `mail.MaxHold` = 5 Minuten je Fehler (`mail.HoldFor`): Der Kern wartet, statt die Warteschlange zu verbrennen, und Pflichtmitteilungen hängen trotzdem nicht stundenlang. Empfängerbezogene 4xx (450/451/452 bei `RCPT` oder nach `DATA`, etwa Postfach voll oder Greylisting) verzögern nur diesen Empfänger über `not_before`; die anderen gehen weiter. Abweichung von der Spezifikation (dort hielt jeder vorübergehende Fehler den ganzen Versand bis zum `not_before`): Sonst hätten zehn volle Postfächer eine Einladung zur Mitgliederversammlung stundenlang aufgehalten. Folge: Jeder Empfänger hat seine eigenen 5 Versuche in etwa 81 Minuten; ist der Server länger gestört, scheitern die betroffenen Empfänger endgültig.

**Abbruch und Zeitüberschreitung.** Wird der Kern während einer Mail beendet, versucht er sie nur erneut, wenn der Abbruch sicher vor dem Ende der Daten lag (vor der Antwort auf den abschließenden Punkt nach `DATA`, `SendError.MaybeAccepted` falsch); sonst zählt die Mail wie früher als fehlgeschlagen, denn der Server kann sie schon angenommen haben. Eine echte Zeitüberschreitung nach dem Ende der Daten wird dagegen wiederholt: Hat der Server die Mail trotzdem angenommen, kommt sie in diesem seltenen Fall doppelt an. Vorbild ist die Warteschlange von Postfix (4xx „deferred“, 5xx endgültig). Wie bisher wird ein Empfänger **vor** dem Versand aus der Warteschlange genommen: Nach einem Absturz zwischen Entnahme und Versand bekommt niemand eine zweite Mail, er zählt als fehlgeschlagen.

## Recht

Alle Aufrufe brauchen `core.club.write` (siehe [Rollen und Rechte](rollen.md)). `PUT`, `DELETE` und die Test-Mail brauchen zusätzlich eine **frische Sitzung** (`403 reauth_required`, die Oberfläche fragt dann nach dem Passkey oder Code und wiederholt): Schon eine Änderung des Hosts ohne neues Passwort würde das gespeicherte Passwort an einen fremden Server schicken. Module erreichen weder die API noch das Paket.

## API

Alle Antworten tragen `Cache-Control: no-store`. Bodies sind höchstens 4 KiB groß (`413 too_large`), müssen `Content-Type: application/json` haben (`415`) und dürfen keine unbekannten Felder enthalten (`400 invalid_body`). Ohne Sitzung kommt `401 unauthenticated`, ohne Recht `403 forbidden`.

| Aufruf | Antwort |
|--------|---------|
| `GET /api/v1/mail` | `200 {"configured": true, "host", "port", "security", "username", "sender_address", "sender_name", "password_set": bool, "per_minute", "per_hour", "updated_at"}`; ohne Einrichtung `200 {"configured": false, "per_minute": 20, "per_hour": 0}` |
| `PUT /api/v1/mail` mit `host`, `port`, `security`, `sender_address` (Pflicht), `username`, `sender_name`, `password`, `per_minute`, `per_hour` | `200` mit dem gespeicherten Stand. `password` fehlt = unverändert, String = neu setzen, `""` ist ungültig. `per_minute`/`per_hour` fehlen = unverändert; außerhalb 1–60 bzw. 0–3600 `400` mit `fields.per_minute`/`per_hour = invalid` |
| `DELETE /api/v1/mail` | `204`, auch wenn nichts eingerichtet war |
| `POST /api/v1/mail/test?lang=de\|en` mit `{"to": "…"}` | `204` gesendet; `502 {"error": "<code>"}`; `409 not_configured`; `409 password_missing` (Benutzer gesetzt, Passwort nicht lesbar, es wird nichts verbunden); `429 too_many_requests` mit `Retry-After` |

Feldfehler: `400 {"error": "invalid", "fields": {...}}` mit `required`, `too_long`, `invalid` oder `invalid_chars`. Ein Passwort ohne Benutzername ist `invalid`; ein Benutzername ohne gespeichertes Passwort verlangt eines (`password: required`).

**Test-Mail:** Betreff „VereinOS: Test-Mail“, Text „Diese Nachricht bestätigt, dass VereinOS über dieses Postfach senden kann.“ (englisch mit `lang=en`), ohne Vereins- oder Personendaten außer dem Absender. Höchstens 5 pro Stunde je Konto und 20 pro Stunde insgesamt (Token-Bucket im Speicher, nach einem Neustart wieder voll). Die Empfängeradresse wird weder gespeichert noch geloggt noch protokolliert.

## Einladungen {#einladungen}

Wer Mitglieder einladen darf (`core.accounts.invite`, frische Sitzung), kann den Einladungslink direkt über das Vereinspostfach an die **beim Mitglied hinterlegte Adresse** schicken lassen (Feld `email`, siehe [Mitglieder](mitglieder.md)). An eine frei eingegebene Adresse sendet der Kern nie; so taugt er nicht als Spam-Relay. Vorbild hitobito: Versand nach dem Speichern, der Link bleibt in der Oberfläche sichtbar.

- **Anfrage:** `POST /api/v1/accounts/invites` mit zusätzlich `"send_mail": true` und `"lang"` (BCP-47-Code wie `de` oder `de-AT`; unbekannte Sprachen bekommen den Rückfall von `i18n.T`, also Englisch). Die Einladung entsteht wie bisher (Rechte, frische Sitzung, Prüfung der Gruppen-Rollen); erst **nach dem Commit** wird versendet.
- **Antwort:** `201` mit `link`, `qr` und zusätzlich `"mail"`: `queued` (die Mail geht im Hintergrund, siehe unten) oder sofort `no_address` (Feld aus oder leer), `not_configured`, `password_missing`, `rate_limited` bzw. `failed`, wenn Postfach oder Adresse nicht lesbar sind. Ohne `send_mail` fehlt das Feld. Was auch passiert, die Einladung bleibt gültig; der Link wird wie bisher zum Kopieren und als QR-Code gezeigt.
- **Versand im Hintergrund (K5-ii-c):** Früher wartete der Dialog bis zu 30 s auf den Server, ein kurzer Aussetzer kostete die Mail, und sie zählte nicht in die Drosselung. Jetzt prüft `POST` nur Postfach, Passwort, Adresse und Rate-Limit sofort und legt die Mail in eine **Warteschlange nur im Speicher** (`invitemail.Mailer`, höchstens `MaxQueued` = 200 Einträge, darüber `rate_limited` mit `Retry-After` von mindestens 60 s). Grund: Der Link enthält das Token, und das Token steht nie in der Datenbank (Migration 0008); eine dauerhafte Warteschlange bräche die Zusage, dass eine Kopie der Datenbank kein Konto erzeugt. Der Worker (`Mailer.Run`) nimmt die Mails der Reihe nach, im Takt des gemeinsamen [Taktgebers](#drosselung) (Einladungen zählen also in `per_minute`/`per_hour`), mit [Wiederholung](#wiederholung) wie die Rundmail (`mail.Retry`, `Backoff`, `HoldFor`). Vor jedem Versuch und nach dem Warten auf den Takt fragt er `auth.Service.InviteOpen`: Gibt es die Einladung mit demselben `token_hash` noch, nicht eingelöst, widerrufen, ersetzt oder abgelaufen? Sonst endet der Versand als `revoked`, ohne Mail. Das Endergebnis schreibt er als genau einen Eintrag `invite.mail`. Danach (und spätestens, wenn die Einladung abläuft) ist der Link aus dem Speicher weg; nur der Status bleibt 24 h. Endet der Kern geordnet, bekommen offene Mails `interrupted`. **Nach einem Absturz fehlt der Eintrag** – hingenommen, weil die Mail nur im Speicher lag; der Link steht weiter im Dialog bzw. eine neue Einladung ersetzt die alte.
- **Status:** `GET /api/v1/accounts/invites/{id}/mail` (Recht `core.accounts.invite`) → `{"status": "queued" | "retrying" | "sent" | "revoked" | "interrupted" | <Fehlercode> | "unknown", "retry_at": <Zeit> | null}`. `retry_at` nur bei `retrying`. `unknown` heißt: Die Einladung ist offen, aber der Kern weiß nichts mehr von ihrer Mail (nach einem Neustart oder nach 24 h); eine unbekannte oder nicht mehr offene Einladung ohne gespeicherten Status ist `404`. Weder Link noch Adresse stehen in der Antwort, im Log oder im Prüfprotokoll; der Link steht nur in der Antwort von `POST`.
- **Vorab-Abfrage:** `GET /api/v1/accounts/invites/mail?member_id=<id>` (Recht `core.accounts.invite`, nicht nur Lesen) → `{"available": bool, "reason": "not_configured" | "password_missing" | "no_address" | null, "address_from_scope": bool}`, **ohne** die Adresse. Der Hinweis zu `no_address` nennt beide Ursachen (keine Adresse eingetragen, Feld E-Mail ausgeschaltet) und verlinkt die Mitgliedsseite. `address_from_scope` ist wahr, wenn der jüngste Eintrag `member.create`/`member.update` mit `email` in `fields` die Markierung `scope=department` trägt, also eine Abteilungsleitung die Adresse zuletzt gesetzt hat ([Schreiben mit Geltungsbereich](rollen.md#schreiben-mit-geltungsbereich)); ohne Eintrag (auch nach Ablauf der Frist des Prüfprotokolls) `false`. Weder Adresse noch Akteur stehen in der Antwort. Der Einladungsdialog zeigt dann einen Hinweis und lässt „per E-Mail senden“ zunächst aus.
- **Nachricht:** Betreff „Einladung zu <Verein>“ (ohne Vereinsnamen „Einladung zu VereinOS“), Text mit Vereinsname, Link (`<public_url>/einladung#<token>`), Ablaufdatum in der Zeitzone des Servers und dem Hinweis „Wenn du das nicht erwartest, ignoriere diese Nachricht.“ Texte aus `core/internal/i18n/locales/{de,en}.json` (`mail.invite.*`). Nur Text, ein Empfänger; kein Name der einladenden Person, keine weiteren Mitgliedsdaten. Steuerzeichen und Zeilenumbrüche im Vereinsnamen werden zu Leerzeichen, damit er keine Kopfzeile einschleusen kann.
- **Ratenbegrenzung:** höchstens 30 Einladungs-Mails pro Stunde je Konto und 100 insgesamt (Token-Bucket im Speicher). Darüber `rate_limited` mit Kopfzeile `Retry-After` und `"fields": {"retry_after": <Sekunden>}` in der Antwort `201`; die Oberfläche zeigt „in etwa N Minuten“. Die Einladung entsteht trotzdem. Mails ohne Adresse oder Postfach zählen nicht. Die Hilfe rät, die Einladung vorher anzukündigen, damit sie nicht wie Phishing wirkt.
- **Verdrahtung:** `auth` kennt nur die Schnittstelle `auth.InviteMailer` (gesetzt in `vos-core` wie `SetGroupRoleCheck`) und liest weiter nur `id` und `left_on` von `members`. Die Umsetzung im Paket `core/internal/invitemail` liest die Adresse über `members.Service.EmailOf` und sendet über `mail.Sender`.
- **Log:** Fehlschläge nur mit Code, nie Adresse, Betreff oder Link.

Kein eigenes Recht: Wer einladen darf, darf die Einladung auch zustellen lassen.

## Rundmail {#rundmail}

Vorstand und Abteilungsleitungen schreiben den Mitgliedern **einer Abteilung samt Unterabteilungen** oder **einer Gruppe** über das Vereinspostfach (K5-ii-a). Der Kern schickt jedem Mitglied eine eigene Mail mit genau einer `To`-Adresse, ohne `Cc`/`Bcc`, nur an die Adresse am Mitglied. Vorbild hitobito „Abo/Mailing-Liste“ und RFC 8058. Datenschutz: [Rundmail](datenschutz/rundmail.md).

**Recht `core.mail.broadcast`** (ohne Voraussetzung, *scopable*): Wer es nur für eine Abteilung hat (siehe [Rollen mit Geltungsbereich](rollen.md#rollen-mit-geltungsbereich)), schreibt an diese Abteilung und ihre Unterabteilungen und sieht seine eigenen Läufe. Gruppen als Ziel und die Läufe aller gehen nur mit dem Recht vereinsweit, weil Gruppen über Abteilungen hinweg reichen. Ein Ziel außerhalb des Bereichs antwortet wie ein unbekanntes (`404`). Abteilungsleitungen sehen nur Zahlen, nie Namen oder Adressen.

**Empfänger** am Tag des Versands: bei einer Abteilung `departments.MembersInScope` über den Teilbaum, bei einer Gruppe `groups.MembersOf` am Tag, jeweils ohne Ausgetretene. Ausgelassen werden Mitglieder ohne Adresse oder mit ausgeschaltetem Feld E-Mail (`members.EmailOf` liefert leer) und Mitglieder mit Widerspruch. Adresse und Widerspruch prüft der Kern erst **unmittelbar vor jeder einzelnen Mail**: Ein Widerspruch während des Laufs zählt sofort, ein ausgeschaltetes Feld stoppt alle weiteren Mails.

**Versand.** Ein Worker im Kern (`broadcast.Service.Run`) arbeitet die Läufe der Reihe nach ab, im Takt der [Drosselung](#drosselung). Vor jeder Mail nimmt er das Mitglied aus der Warteschlange und zählt es als `failed`, erst nach der Annahme durch den Server als `sent`: Nach einem Absturz bekommt niemand eine zweite Mail, das Mitglied zählt dann als fehlgeschlagen. Nach einem Neustart setzt der Worker offene Läufe fort. Ein vorübergehender Fehler legt das Mitglied mit `attempts` und `not_before` zurück ([Wiederholung](#wiederholung)) und zählt nicht als `failed`; der Worker nimmt nur Einträge mit `not_before ≤ jetzt` und macht inzwischen mit anderen Läufen weiter. Ein Lauf endet erst, wenn die Warteschlange leer ist. Ein endgültiger Fehler zählt als `failed`. Bei `not_configured`, `password_missing`, endgültigem `auth_failed` oder 5 endgültigen Fehlern in Folge endet der Lauf als `aborted`, der Rest der Warteschlange zählt als `failed`. Beim Ende werden Betreff und Text gelöscht (`CHECK` in der Tabelle).

**Nachricht:** Betreff und Text wie geschrieben, dahinter ein Fuß (`mail.broadcast.*` in `core/internal/i18n/locales`, Sprache des Laufs): „Du bekommst diese Rundmail als Mitglied von <Verein>, <Abteilung/Gruppe>.“ und „Keine Rundmails mehr bekommen: <public_url>/abmelden#<token>“. Ist `public_url` `https`, kommt `List-Unsubscribe: <…/api/v1/mail/unsubscribe/<token>>` mit One-Click dazu.

**Grenzen:** Betreff höchstens 200 Zeichen, eine Zeile; Text höchstens 20 000 Zeichen, nur Text (Zeilenumbrüche und Tabulatoren erlaubt, sonst keine Steuerzeichen). Höchstens 2 000 Empfänger je Lauf, 5 Läufe je Konto in 24 Stunden, 3 wartende Läufe insgesamt; darüber `429 rate_limited` mit `fields.limit` = `recipients`, `per_day` oder `queued` und `fields.max` (die Grenze als Zahl), damit die Oberfläche nur die greifende Grenze mit ihrem Wert nennt. Ohne Empfänger `409 no_recipients`.

### Anhalten und Fortsetzen {#anhalten}

K5-ii-c, Vorbild Postfix (`postsuper -h`/`-H`): `POST …/broadcasts/{id}/pause` setzt `paused_at`, `…/resume` nimmt es zurück und weckt den Worker. Der Worker nimmt nur Läufe mit `paused_at IS NULL`; eine Mail, die gerade rausgeht, geht noch zu Ende, und nach dem Warten auf den Takt prüft er erneut. „Abbrechen“ geht auch bei angehaltenen Läufen, das Ende eines Laufs setzt `paused_at` auf `NULL`. Angehaltene Läufe zählen weiter zu den 3 wartenden Läufen. Bleibt ein Lauf **30 Tage** angehalten (`broadcast.MaxPause`), bricht ihn der tägliche Aufräumlauf ab: `cancelled`, Betreff und Text gelöscht, Prüfeintrag `mail.broadcast_cancel` mit Akteur `system/mail.broadcast`. Migration `0050_mail_pause.sql` fügt die Spalte mit `ALTER TABLE … ADD COLUMN` an, ohne die Tabelle neu aufzubauen; der `CHECK (paused_at IS NULL OR status IN ('queued', 'sending'))` an der neuen Spalte ist in SQLite erlaubt (er wird beim Anfügen gegen die vorhandenen Zeilen geprüft, die alle `NULL` haben) und verweist auf `status` (`store/mailpause_test.go`).

### Abbestellung durch die Verwaltung {#abbestellung-verwaltung}

K5-ii-c, Vorbild hitobito: Ruft ein Mitglied ohne Konto an und will keine Rundmails mehr, trägt die Verwaltung das ein (`PUT /api/v1/mail/objections/{member_id}`, Weg `admin`). Das schränkt nur ein und geht deshalb mit `core.members.write` **im Bereich**: Das Mitglied braucht eine Zugehörigkeit im Bereich, sonst `404`. Ein vorhandener Widerspruch bleibt, wie er ist. Zurücknehmen (`DELETE`) öffnet wieder Mails und geht deshalb nur mit `core.members.write` **vereinsweit**, frischer Sitzung und nur für Einträge mit Weg `admin`; einen Widerspruch des Mitglieds selbst (`self`, `link`) nimmt nur das Mitglied zurück (`409 not_admin_source`, Art. 21 DSGVO).

### Pflichtmitteilung {#pflichtmitteilung}

Einladungen zur Mitgliederversammlung und andere Mitteilungen, die die Satzung vorschreibt, stützen sich auf Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft); der Widerspruch nach Art. 21 gilt für sie nicht (Vorbild hitobito). `POST …/broadcasts` (und `…/preview`) nehmen dafür `"mandatory": true` an, **nur mit `core.mail.broadcast` vereinsweit**, sonst `403 forbidden` (mit dem Recht genannt). Dazu gibt es das Ziel `{"kind": "club", "id": ""}`: alle Mitglieder, die am Tag nicht ausgetreten sind; ohne `mandatory` ist es `400` mit `fields.target = invalid`. Bei einer Pflichtmitteilung prüft der Worker keinen Widerspruch, die Mail hat keinen Abmeldelink und keine `List-Unsubscribe`-Kopfzeilen, und der Fuß lautet „Diese Mitteilung bekommst du als Mitglied von <Verein> nach der Satzung, auch wenn du Rundmails abbestellt hast.“ (`mail.broadcast.mandatoryFooter`). Die Vorschau zeigt `objected` weiter als Zahl, zieht sie aber nicht ab. Missbrauch verhindern das vereinsweite Recht, die frische Bestätigung und das Prüfprotokoll (`mail.broadcast` mit `mandatory`).

**Abmeldelink.** Token = `base64url(member_id ‖ HMAC-SHA256)`, Schlüssel per HKDF aus `core.key` mit dem Label `vereinos mail unsubscribe v1`; Vergleich in konstanter Zeit, kein Ablauf. Das Token kann nur einen Widerspruch setzen, nie zurücknehmen oder etwas lesen. Die Seite `/abmelden#<token>` braucht keine Anmeldung, zeigt den Vereinsnamen und sendet erst nach dem Klick auf „Keine Rundmails mehr bekommen“; GET ändert nie etwas (Link-Scanner). Wird `core.key` ersetzt, gelten alte Links nicht mehr.

| Aufruf | Recht | Antwort |
|--------|-------|---------|
| `GET /api/v1/mail/broadcasts/targets` | `core.mail.broadcast` | `{"departments": [{"id", "name"}], "groups": [...], "mailbox": "ready" \| "not_configured" \| "password_missing"}`; Abteilungen im Bereich mit Pfad als Name, Gruppen nur vereinsweit |
| `POST /api/v1/mail/broadcasts/preview` mit `{"target": {"kind": "department" \| "group" \| "club", "id"}, "mandatory": bool}` | dasselbe; `mandatory` nur vereinsweit | `{"recipients", "no_address", "objected"}` als Zahlen |
| `POST /api/v1/mail/broadcasts` mit `target`, `subject`, `text`, `lang` (`de`/`en`), `mandatory` | dasselbe, frische Sitzung (`403 reauth_required`); `mandatory` nur vereinsweit (`403`) | `202 {"id"}`; `400 invalid` mit Feldern, `404`, `409 not_configured` / `password_missing` / `no_recipients`, `429 rate_limited` mit `fields.limit` und `fields.max` |
| `GET /api/v1/mail/broadcasts` | dasselbe | `{"runs": [...]}` mit `id`, `created_by`, `target`, `target_name`, `mandatory`, `lang`, `status`, Zählern, `created_at`, `finished_at`, `retry_at` (frühestes `not_before` der Warteschlange, sonst `null`), `paused_at` (sonst `null`) – nie Betreff oder Text; mit Bereich nur die eigenen |
| `POST /api/v1/mail/broadcasts/{id}/cancel` | eigene Läufe, vereinsweit alle | `204`; sonst `404`; beendet `409 finished`; auch angehaltene Läufe |
| `POST /api/v1/mail/broadcasts/{id}/pause` und `…/resume` | wie `cancel` | `204` (schon im Zielzustand: `204` ohne Änderung); sonst `404`; beendet `409 finished`; Prüfeinträge `mail.broadcast_pause` / `mail.broadcast_resume` |
| `POST /api/v1/mail/unsubscribe` mit `{"token"}` | keins | immer `204` (auch bei falschem, fremdem oder unbekanntem Token und wiederholtem Aufruf); erst wird das HMAC geprüft: ungültige Tokens 10 je Minute und Adresse, gültige 10 je Minute und Mitglied (nicht je Adresse, weil One-Click-Aufrufe großer Anbieter von wenigen Adressen kommen), dann `429` |
| `POST /api/v1/mail/unsubscribe/{token}` | keins | One-Click (RFC 8058), Body egal, sonst wie oben; der Pfad wird nie geloggt |
| `GET /api/v1/me/mail-objection` | Sitzung eines Kontos mit Mitglied | `200` mit `null` oder `{"since", "source"}`; ohne verknüpftes Mitglied `404` |
| `PUT /api/v1/me/mail-objection` | dasselbe | setzt den Widerspruch mit `source = self` (ein vorhandener bleibt, wie er ist), `200` mit dem Stand; Prüfeintrag `mail.objection` |
| `DELETE /api/v1/me/mail-objection` | dasselbe | nimmt ihn zurück, `204`; Prüfeintrag `mail.objection_withdrawn` (nur wenn es einen gab) |
| `GET /api/v1/mail/objections/{member_id}` | `core.members.read` mit Geltungsbereich (`AuthorizeScope`) | `200` mit `null` oder `{"since", "source"}`; außerhalb des Bereichs `404`, ohne Recht `403` |
| `PUT /api/v1/mail/objections/{member_id}` | `core.members.write` mit Geltungsbereich | setzt den Widerspruch mit `source = admin` (ein vorhandener bleibt, wie er ist), `200` mit dem Stand; außerhalb des Bereichs `404`, ohne Recht `403`; Prüfeintrag `mail.objection` |
| `DELETE /api/v1/mail/objections/{member_id}` | `core.members.write` **vereinsweit**, frische Sitzung | nimmt einen Widerspruch mit `source = admin` zurück, `204` (auch ohne Widerspruch); nur im Bereich `403`, nicht frisch `403 reauth_required`, bei `self`/`link` `409 not_admin_source`; Prüfeintrag `mail.objection_withdrawn` mit `by = admin` |

**Daten:** Migration `0047_mail_broadcast.sql` mit `mail_objections` (Mitglied, Zeitpunkt, Weg; geht mit dem Mitglied), `mail_broadcasts` (Lauf mit Zählern, 1 Jahr, täglicher Aufräumlauf) und `mail_broadcast_recipients` (Warteschlange nur mit Mitglieds-IDs, beim Ende leer). Dieselbe Migration legt die drei Trigger aus 0046 mit `core.mail.broadcast` in der Liste neu an. Migration `0049_mail_delivery.sql` baut die drei Tabellen neu auf: `mandatory` und das Ziel `club` (per `CHECK` nur mit `mandatory = 1` und `target_id = ''`), in der Warteschlange `attempts` (0–5) und `not_before`, beim Widerspruch der Weg `self`. Weil der Kern mit `foreign_keys(1)` öffnet und eine Migration das in ihrer Transaktion nicht abschalten kann, legt sie zuerst die neuen Tabellen an und kopiert, löscht dann die **alte Warteschlange vor den alten Läufen** (sonst nähme deren `ON DELETE CASCADE` sie mit) und benennt erst danach um; `RENAME` biegt den Verweis der neuen Warteschlange auf `mail_broadcasts` um.

**Oberfläche:** *Verwaltung → Rundmail* (`/verwaltung/rundmail`, Kachel auf der Startseite der Verwaltung; auch mit dem Recht nur im Bereich, `access.ScopedAdminRights`). Beim ersten Öffnen erklärt ein kurzer Assistent die Regeln („Später“ blendet ihn für diesen Besuch aus, „Jetzt nicht“ dauerhaft in diesem Browser; „Regeln anzeigen“ holt ihn zurück). Danach drei Schritte: Ziel, Betreff und Text, Vorschau mit Zahlen und dem Wortlaut des Fußes; erst „Senden“ mit Bestätigung verschickt. Nur mit dem Recht vereinsweit gibt es den Schalter „Pflichtmitteilung nach Satzung“ mit kurzer Erklärung und dem Ziel „Alle Mitglieder“; die Vorschau zeigt dann den Fuß der Pflichtmitteilung und sagt, dass auch Mitglieder mit Widerspruch die Mail bekommen. Ohne den Schalter sagt die Vorschau bei Abbestellungen, dass diese Mitglieder die Mail nicht bekommen. Der Assistent erklärt auch die Wiederholung vorübergehender Fehler und die Drosselung. Darunter die Läufe mit Zählern, Kennzeichen „Pflichtmitteilung“ und „Angehalten“, dem Hinweis auf erneute Versuche (`retry_at`), „Anhalten“ (ohne Rückfrage) bzw. „Fortsetzen“ und „Abbrechen“ (mit Rückfrage). Der Assistent hat einen Punkt „Anhalten und Fortsetzen“. Die Limit-Texte nehmen die Zahl aus `fields.max`.

**Widerspruch im Profil.** Unter *Konto → Meine Daten* steht für ein Konto mit Mitglied ein Abschnitt „Rundmails“ mit Schalter: aus setzt den Widerspruch, an nimmt ihn zurück. In *Mitglied bearbeiten* steht bei einem Widerspruch „Hat Rundmails abbestellt seit …“ (im Geltungsbereich des Lesenden). Mit Schreibrecht im Bereich gibt es „Rundmails abbestellen (auf Wunsch des Mitglieds)“ mit der Rückfrage „Auf Wunsch des Mitglieds, es bekommt dann nur noch Pflichtmitteilungen“; bei Weg `admin` und Schreibrecht vereinsweit zusätzlich „Abbestellung aufheben“. Eine Abteilungsleitung sieht den Knopf nur bei Mitgliedern, die sie bearbeiten darf (ohne Konto); für Mitglieder mit Konto im Bereich nimmt der Kern ihn an, die Oberfläche bietet ihn dort nicht an.

## E-Mails von Modulen {#module}

Module senden mit dem Recht `core.mail.send` (Manifest) Einzelmitteilungen an ein Mitglied, etwa Vorabankündigung und Zahlungserinnerung des Beitragsmoduls (B7). Schnittstelle, Antworten und Grenzen: [sdk/mail.md](../sdk/mail.md); Paket `core/internal/modmail`, Datenschutz: [Modulmail](datenschutz/modulmail.md).

- Nur über den Back-Channel (`client_secret_basic` wie bei den Benachrichtigungen), sonst `404`. Das Modul nennt das Mitglied nur über sein Pseudonym (`oidc.MemberPseudonym`, wie in `vos-register.v1`), nie über eine Adresse; der Kern liest die Adresse erst beim Versand (`no_address`, wenn sie fehlt).
- Warteschlange `mail_module_messages` (Migration 0049): derselbe Ablauf, Taktgeber und Backoff wie bei der Rundmail. Vor jeder Mail prüft der Worker, ob das Modul noch installiert ist und `core.mail.send` im gespeicherten Manifest hat; sonst endet die Nachricht als `failed` mit `module_removed`, Betreff und Text werden gelöscht; Betreff und Text nur, solange die Nachricht wartet; die Statuszeile 90 Tage, mit dem Mitglied sofort weg. Derselbe `key` gibt innerhalb von 90 Tagen dieselbe `id`.
- Der Kern hängt den Fuß „Gesendet vom Modul <Name> für <Verein>.“ an (`mail.module.*`), ohne Abmeldelink: Modulmails sind Einzelmitteilungen zu einem Vertrags- oder Mitgliedschaftsverhältnis; Rundmail-Widersprüche filtern sie nicht (Annahme, siehe Datenschutz).
- Je Modul höchstens 2 000 offene Nachrichten und 5 000 pro Tag, darüber `429 rate_limited` mit `fields.limit` (`open` oder `per_day`). Ohne Postfach steht nur ein Hinweis, mit `core.club.write` mit Link zur Einrichtung. Hilfe: [Rundmail](hilfe/de/rundmail.md).

## Prüfprotokoll

- `mail.update` – Ziel `mail/mail`, Detail `fields` mit den Namen der geänderten Felder (ein neues oder entferntes Passwort als `password`), nie Werte. Ein `PUT` ohne Änderung schreibt keinen Eintrag.
- `mail.delete` – wenn eine Einrichtung gelöscht wurde.
- `mail.test` – Detail `result`: `ok` oder einer der Fehlercodes, **keine** Empfängeradresse. Abgelehnte Eingaben und das Rate-Limit schreiben keinen Eintrag.
- `mail.broadcast` – Ziel `mail_broadcast/<id>`, Details `target_kind`, `target_id`, `recipients` (Zahl).
- `mail.broadcast_done` – Akteur `system/mail.broadcast`, Details `status` und alle Zähler.
- `mail.broadcast_cancel` – wer den Lauf abgebrochen hat; nach 30 Tagen Pause Akteur `system/mail.broadcast`.
- `mail.broadcast_pause` / `mail.broadcast_resume` – wer den Lauf angehalten bzw. fortgesetzt hat; nur bei einer Änderung.
- `mail.broadcast` trägt zusätzlich `mandatory` (`true`/`false`).
- `mail.objection` – Ziel `member/<id>`, Detail `source` (`link`, `admin` oder `self`); nur beim ersten Widerspruch.
- `mail.objection_withdrawn` – Ziel `member/<id>`, das Mitglied hat seinen Widerspruch zurückgenommen; hat die Verwaltung einen Eintrag mit Weg `admin` aufgehoben, mit Detail `by = admin`.
- `mail.module_send` – Akteur `module/<id>`, Ziel `member/<id>`, Details `module`, `result` (`sent`, `failed`, `no_address`) und bei Fehlern `code`; beim Ende jeder Modulmail.
- Nie Adresse, Betreff, Text oder Token.
- `invite.mail` – Versandprotokoll der Einladungen: Ziel `member/<id>`, Details `invite` (ID der Einladung) und `result` (das Endergebnis: `sent`, `revoked`, `interrupted`, ein Fehlercode oder der sofortige Grund aus `"mail"`), nie Adresse, Betreff oder Link. Genau ein Eintrag je Einladung mit `send_mail: true`, außer nach einem Absturz des Kerns während die Mail wartete.

Zweck und Frist folgen dem [Prüfprotokoll](datenschutz/pruefprotokoll.md).

## Oberfläche

Verwaltung → Verein → „E-Mail“ (`/verwaltung/verein/e-mail`, Recht `core.club.write`). Der Pfad heißt „e-mail“, weil `/postfach` schon das [Postfach der Mitglieder](postfach.md) ist. Eine Seite mit Formular (Host, Port, Verschlüsselung, Benutzer, Passwort, Absendername, Absenderadresse; unter „Erweitert“ die Drosselung mit [Vorlagen](#drosselung) und Hinweis auf die Grenzen des eigenen Anbieters). Die Auswahlfelder dieser Seite, der KI-Seite und der Rundmail nutzen das Bauteil `Select` aus `web/ui` (natives `<select>` mit den Tokens von `Input`, Pfeil in Token-Farbe, 48 px hoch) und dem Bereich „Test-Mail senden“. Beim Wechsel der Verschlüsselung schlägt die Seite den üblichen Port vor. Das Passwortfeld bleibt leer; „gesetzt“ zeigt, dass eins gespeichert ist, und leer lassen heißt unverändert. „Einrichtung entfernen“ fragt nach. Hilfe: [E-Mail-Postfach](hilfe/de/e-mail.md).

Einladungsdialog (Mitglied bearbeiten → „Einladen“): Ist das Postfach eingerichtet und beim Mitglied eine Adresse hinterlegt, fragt der Dialog zuerst mit dem Schalter „Link per E-Mail senden“ (Standard an). Nach dem Anlegen steht „Wird im Hintergrund gesendet“; der Dialog fragt den Status alle 3 s ab, höchstens 2 Minuten, und zeigt dann das Ergebnis oder „Der Versand läuft weiter, das Ergebnis steht im Prüfprotokoll“. Fehlt Postfach oder Adresse, nennt er den Grund und, nur mit `core.club.write`, einen Link zur Einrichtung; sonst „Gib den Link selbst weiter“. Link, QR-Code und Kopieren sind immer sichtbar.

Gast-Links (Gastgeber): Der Knopf „Per E-Mail“ öffnet das E-Mail-Programm des Gastgebers mit Betreff, Text und Link (`mailto:` ohne Empfänger). Der Kern versendet nichts und erfährt keine Adresse ([Gastkonten](konzept-gastkonten.md), E2).

## Später

**K5-ii-d** CLI `vos mail broadcast` (braucht eine CLI-Anmeldung mit frischer Bestätigung), Pflichtmitteilungen für Abteilungsleitungen im eigenen Bereich (mit eigener Rechteprüfung: Ziel nur Abteilungen im Bereich, Satzungsgrundlage je Abteilung), Arten von Modulmails im Manifest (Filter und Abbestellung je Art), `Select` in den übrigen Kern-Seiten und Modulen, Vorlagen mit Host/Port je Anbieter, Hinweis zu `module_removed` in der Oberfläche, ein Feld am Mitglied, damit Abteilungsleitungen auch Mitglieder mit Konto über die Oberfläche abbestellen können; außerdem „Einladung erneut senden“, CLI `vos accounts invite --mail`, Job „E-Mail-Hinweis“, CLI `vos mail set|test`, Einbindung in den Einrichtungsassistenten, Übernahme in den Stand/Transport (ohne Passwort).
