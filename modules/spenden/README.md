# Modul Spenden

Zuwendungsbestätigungen für den Verein nach dem [Konzept](../../docs/konzept-spenden.md). Stand: **S2a**, noch ohne Oberfläche – Vereinsdaten, Bescheide des Finanzamts mit der Fristregel nach § 63 Abs. 5 AO, Benachrichtigung vor Ablauf, Spender (Mitglieder als Pseudonym, Externe mit verschlüsselter Anschrift), Geldspenden mit den Pflichtfragen R11, Storno, Fristlauf, CSV-Import des Altbestands, Einzelbestätigung über Geldzuwendungen (Nummernkreis, verschlüsseltes Doppel, Hash-Kette, Druckseite) und die Pflicht-Endpunkte. Sammelbestätigung, Widerruf, Zweitschrift und Nummernliste kommen mit S2b, die Oberfläche mit S4a/S4b. Datenschutz: [Verarbeitungsverzeichnis](../../docs/datenschutz/spenden.md).

Noch nicht freigegeben: `spenden` steht in `packaging/unreleased-modules`, kommt also nicht in den Katalog und bekommt bei `scripts/release` kein Image.

## Rechte

| Recht | Darf | Rollenvorschlag |
| --- | --- | --- |
| `spenden.lesen` | Einstellungen, Bescheide, Spender (Anschrift nur Postleitzahl und Ort) und Zuwendungen ansehen | Kassenwart, Vorstand, `spenden-lesen` |
| `spenden.verwalten` | Spender und Zuwendungen erfassen und importieren, Stornos, Mitgliederliste | Kassenwart |
| `spenden.bestaetigen` | volle Anschrift externer Spender; Bestätigungen in der Vorschau sehen und ausstellen; Nummern nach einer Wiederherstellung bestätigen | Kassenwart |
| `spenden.einrichten` | Vereinsdaten speichern, Bescheide eintragen und löschen, Kern-Backup bestätigen | Kassenwart, Vorstand |

Alle setzen `spenden.lesen` voraus. Die Rechte kommen nur aus dem ID-Token des Kerns; Gast-Rechte gibt es nicht.

## API

JSON, Fehler als `{"error":"<code>"}`, Body höchstens 64 KiB, beim Import 1,5 MiB (`413 too_large`), schreibende Anfragen nur mit dem `Origin` des Moduls (`403`). Ohne Sitzung `401`, ohne Recht `403`.

- `GET /api/settings` (`spenden.lesen`): `club_name`, `club_address` (`street`, `postcode`, `city`), `tax_office`, `tax_number`, `signer_name`, `notify_role` (Vorgabe `vorstand`), `updated_at`; `fee_clause` (`true`/`false`, `null` = nicht beantwortet), `backup_confirmed_at`; dazu `key_state` (`ok`, `key_unavailable`, `key_changed`), `restore_pending` (die Daten wurden nach der letzten Bestätigung aus einem Backup zurückgespielt; bestätigt mit `POST /api/receipts/restore-ack`), `restored_at` (Zeit der Restore-Markierung, sonst `null`) und `next_numbers` (je Jahr mit Bestätigungen oder Untergrenzen die nächste laufende Nummer, `{"2026": 15}`). Ungespeicherte Felder sind `null`.
- `PUT /api/settings` (`spenden.einrichten`): Pflicht sind `club_name` (1–200 Zeichen), `club_address` (je 1–100) und `tax_office` (1–100); frei `tax_number` (1–30), `signer_name` (1–100), `notify_role` (Kennung einer Rolle, `null` = `vorstand`) und `fee_clause` (bool: der Satz „kein Mitgliedsbeitrag“ steht auf den Bestätigungen; fehlt er im PUT, ist er wieder unbeantwortet). Texte werden getrimmt; Steuer- und Formatzeichen (etwa Bidi-Steuerzeichen) und unbekannte Felder ergeben `400 invalid`. Eine `notify_role` prüft das Modul gegen das Rollenverzeichnis des Kerns: unbekannt `422 unknown_role`, Kern nicht erreichbar `503 core_unavailable`. Jede Änderung schreibt `SETTINGS_CHANGED` ins Prüfprotokoll.
- `POST /api/settings/backup-confirmed` (`spenden.einrichten`): `{"confirm": true}` (sonst `400 unconfirmed`) setzt `backup_confirmed_at` und schreibt `SETTINGS_CHANGED` mit `BACKUP_CONFIRMED`. Antwort wie `GET /api/settings`.
- `GET /api/exemptions` (`spenden.lesen`): alle Bescheide, neueste zuerst: `id`, `kind` (`FREISTELLUNG`, `ANLAGE_KST`, `FESTSTELLUNG_60A`), `office`, `issued_on`, `period_to` (letzter Veranlagungszeitraum, ein Jahr), `purposes`, `created_at`.
- `POST /api/exemptions` (`spenden.einrichten`): `kind`, `office` (1–100), `issued_on` (nicht in der Zukunft, Tag in Europe/Berlin), `period_to` (frei, nicht nach dem Jahr von `issued_on`), `purposes` (1–20 Texte, je 1–200 Zeichen); sonst `400 invalid`. Antwort `201` mit dem Bescheid.
- `DELETE /api/exemptions/{id}` (`spenden.einrichten`): für Erfassungsfehler; `204`, unbekannt `404`, `409 in_use`, wenn eine Bestätigung den Bescheid nutzt.
- `GET /api/exemptions/status` (`spenden.lesen`): `state` (`missing`, `ok`, `expiring`, `expired`), `valid_until` (letzter Tag, an dem Bestätigungen gehen), `warn_from` (Beginn von `expiring`) und `basis_id` (der Bescheid, auf dem es beruht); ohne Bescheid alle drei `null`. Die Regel steht im [Verarbeitungsverzeichnis](../../docs/datenschutz/spenden.md#fristregel-des-bescheids-63-abs-5-ao) und in `internal/exemption`.

### Spender und Zuwendungen

- `GET /api/members` (`spenden.verwalten`): das Mitgliederregister des Kerns zur Auswahl: `member` (Pseudonym), `given_name`, `family_name`, `member_number`, nach Familien- und Vorname. Die Namen bleiben nur im Arbeitsspeicher (Cache 30 s frisch, bei Ausfall des Kerns höchstens 15 min). Kern nicht erreichbar: `503 core_unavailable`.
- `GET /api/donors`, `GET /api/donors/{id}` (`spenden.lesen`): `id`, `kind` (`member`, `external`), `member` (nur bei Mitgliedern), `name` (nur bei Externen), `address` maskiert (`{"street": null, "postcode", "city"}`; `null` ohne Anschrift oder wenn der Datenschlüssel nicht `ok` ist), `blocked`, `created_at`, `donation_count` (Zuwendungen ohne Stornozeilen). Unbekannt `404`.
- `POST /api/donors` (`spenden.verwalten`): `{"member": "<Pseudonym>"}` oder `{"name": "…", "address": {"street", "postcode", "city", "country"}}` (Name 1–100, Straße und Ort je 1–100, Postleitzahl 1–10, `country` ISO-3166-alpha-2 in Großbuchstaben, `null` = DE; `address` frei). Antwort ist der Spender mit `possible_duplicates`.
  - Mitglied: Das Pseudonym muss im Register stehen (`422 unknown_member`, Kern weg `503 core_unavailable`). Idempotent: `201` neu, `200` schon da; gesperrt `409 donor_blocked`.
  - Extern: immer neu (`201`); `possible_duplicates` sind die IDs der Externen mit gleichem Prüfwert aus Name und Postleitzahl (`match_hmac`, ohne Entschlüsseln).
- `PUT /api/donors/{id}` (`spenden.verwalten`): `{"name", "address"}` eines Externen ersetzen; Mitglied `409 is_member`, gesperrt `409 donor_blocked`.
- `DELETE /api/donors/{id}` (`spenden.verwalten`): nur ohne Zuwendungen (`204`), sonst `409 in_use`.
- `GET /api/donors/{id}/address` (`spenden.bestaetigen`): `{"id", "name", "address"}` mit voller Anschrift (`null` ohne), `Cache-Control: no-store`, schreibt `ADDRESS_SHOWN`; Mitglied `409 is_member`.
- `GET /api/donations?year=&donor_id=` (`spenden.lesen`): Zuwendungen und Stornozeilen nach Eingangstag: `id`, `donor_id`, `kind`, `received_on`, `amount_cents`, `method`, `earmark`, `consideration`, `member_obligation`, `cancels_id`, `cancel_reason`, `cancelled`, `receiptable`, `notice`, `source`, `import_id`, `created_at`, `retain_until`. `year` vierstellig, sonst `400 invalid`.
- `POST /api/donations` (`spenden.verwalten`): `donor_id`, `received_on` (nicht in der Zukunft, Europe/Berlin; Jahr ≥ heute − 8), `amount_cents` (1–999 999 999), `method` (`TRANSFER`, `DEBIT`, `CASH`, `OTHER`), `earmark` (frei, 1–100), `consideration`, `member_obligation` (siehe „Fragen R11“). Antwort `201` mit `receiptable` und `notice` (`null`, `sponsoring`, `member_obligation`). Unbekannter Spender `404`, gesperrt `409 donor_blocked`.
- `POST /api/donations/{id}/cancel` (`spenden.verwalten`): `{"reason": "ENTRY_ERROR" | "RETURNED" | "OTHER"}`. Antwort `201` mit der Stornozeile (negierter Betrag, Eingangstag und Frist des Originals, `cancels_id`). Danach ist das Original `cancelled` und nicht mehr `receiptable`. Schon storniert `409 already_cancelled`, Storno eines Stornos `409 is_cancellation`, in einer gültigen Bestätigung `409 donation_receipted`. Zuwendungen werden nie geändert; eine Korrektur ist Storno plus neue Erfassung.

`receiptable` ist berechnet: Geld, nicht storniert, keine Gegenleistung und keine Pflichtzahlung. Externe anlegen, ändern oder ihre Anschrift zeigen geht nur mit Datenschlüssel `ok`, sonst `503 key_unavailable` bzw. `409 key_changed`.

Fehlercodes dieser Routen: `400 invalid`, `400 question_unanswered`, `404 not_found`, `409 donor_blocked`, `409 is_member`, `409 in_use`, `409 already_cancelled`, `409 is_cancellation`, `409 donation_receipted`, `409 key_changed`, `422 unknown_member`, `503 core_unavailable`, `503 key_unavailable`.

### Zuwendungsbestätigungen (S2a)

Einzelbestätigung über eine Geldzuwendung nach dem amtlichen Muster (BMF 07.11.2013), immer Deutsch. Die Seite ist HTML für den Druck (A4, PDF über den Browser), mit eingebettetem CSS, dessen Hash in der CSP steht (`default-src 'none'; style-src 'sha256-…'`), ohne Skript. Wortlaut und Reihenfolge: Prüfpunkte R8/R14 im [Verarbeitungsverzeichnis](../../docs/datenschutz/spenden.md#prüfpunkte-r8r14), Golden-Files in `internal/printout/testdata`. Zwecke eines Bescheids so eintragen, wie sie nach „Förderung“ stehen („des Sports“), das Finanzamt des Bescheids ohne das Wort „Finanzamt“ („Chemnitz-Süd“); die Steuernummer kommt aus `tax_number`.

- `POST /api/receipts/preview` (`spenden.bestaetigen`): `{"donation_id", "recipient"?}`. Antwort `200` `text/html`: dieselbe Seite ohne Nummer, Fußzeile „Vorschau – keine Zuwendungsbestätigung“. Speichert keine Bestätigung und vergibt keine Nummer. Zeigt sie die volle Anschrift eines Externen (`DONOR`), schreibt sie `ADDRESS_SHOWN` für den Spender, wie `GET /api/donors/{id}/address`; sonst schreibt sie nichts ins Prüfprotokoll. Es gelten dieselben Sperren wie beim Ausstellen, ohne `confirm` und `liability_ack`.
- `POST /api/receipts` (`spenden.bestaetigen`): `{"donation_id", "recipient"?, "confirm": true, "liability_ack": true}`. Antwort `201` `text/html` mit Fußzeile „Nr. 2026-0007 · Prüfwert 1a2b3c4d5e6f“ (die ersten 12 Zeichen von `html_sha256`), `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, CSP, Header `X-Receipt-Id` und `X-Receipt-Number`. Die Seite gibt es nur in dieser Antwort; Zweitschriften kommen mit S2b. Schreibt `RECEIPT_ISSUED`. Scheitert die Seite, wird nichts gespeichert.
- `GET /api/receipts?year=&donor_id=` (`spenden.lesen`): `id`, `number`, `kind`, `donor_id`, `total_cents`, `issued_on`, `state`, `address_source`, `sha256_prefix` (12 Zeichen), nach Jahr und Nummer. Ohne Inhalt, Namen und Anschrift.
- `POST /api/receipts/restore-ack` (`spenden.bestaetigen`): `{"restored_at", "next_numbers": {"2026": 15, …}, "confirm": true}`. `restored_at` ist `restored_at` aus `GET /api/settings` (die Markierung jetzt); anzugeben sind genau die Jahre vom Jahr der Markierung (Europe/Berlin) bis heute, je die höchste Nummer auf Papier plus eins, mindestens die nächste freie Nummer der Datenbank. Sonst `400 invalid`, ohne `confirm` `400 unconfirmed`; wartet keine Wiederherstellung auf Bestätigung (schon bestätigt), `409 restore_not_pending`. Schreibt je Jahr eine Zeile in `number_floors` (alter und neuer Stand), `restore_ack` und `RESTORE_ACK`. Antwort wie `GET /api/settings`.

**Empfänger:** Externe: Name aus dem Spender, Anschrift aus seiner verschlüsselten Anschrift (`address_source` `DONOR`); ein mitgesendetes `recipient` ist `400 invalid`, fehlt die Anschrift, `409 address_missing`. Mitglieder: Vor- und Familienname aus dem Register des Kerns (Kern weg `503 core_unavailable`, nicht im Register `422 unknown_member`), Anschrift von Hand `recipient {street, postcode, city, country}` (Prüfung wie bei der Spender-Anschrift, `MANUAL`); ohne `recipient` `409 address_missing`. Die Anschrift eines Mitglieds wird **nur** im verschlüsselten Doppel gespeichert, nicht am Spender (E5). S2b liest sie über K-A aus dem Kern (`CORE`).

**Sperren beim Ausstellen** in dieser Reihenfolge: `403` ohne Recht → `400 invalid` / `400 unconfirmed` → `409 restore_unconfirmed` → `503 key_unavailable` / `409 key_changed` → `409 backup_unconfirmed` → `409 settings_incomplete` → `409 exemption_expired` → `409 exemption_incomplete` → `404 not_found` → `409 donor_blocked` → `409 not_receiptable` → `409 donation_receipted`; danach die Empfänger-Codes oben. Erfassen von Spendern und Zuwendungen bleibt bei allen Sperren möglich.

**Nummer, Doppel, Kette:** alles in einer Transaktion. Jahr ist der Ausstellungstag in Europe/Berlin, Nummer `JJJJ-NNNN` mit `seq = max(MAX(seq)+1, MAX(floor))`. Das Doppel ist die Seite ohne Fußzeile, verschlüsselt (HKDF-Zweck `spenden receipt enc v1`, zusätzliche Daten `receipts.html:<id>`; Name und Anschrift zusätzlich als `recipient_enc` mit `receipts.recipient:<id>`). `html_sha256` ist der SHA-256 über den Klartext, `prev_sha256` der der vorigen Bestätigung des Jahres, bei der ersten der SHA-256 von `vereinos spenden receipt chain v1 <JJJJ>`. Frist: 31.12. des Ausstellungsjahres + 10 Jahre; die Zuwendung und der Spender behalten ihre Daten mindestens so lange. Die Datenbank erlaubt an einer Bestätigung nur den Widerruf (`ISSUED` → `REVOKED` mit Grund, S2b), das Leeren von `issued_by_sub` und eine längere Frist; an Zuordnungen nur `active` 1 → 0; Löschen erst nach der Frist. `store.VerifyChain(jahr)` meldet `complete` oder `broken` mit der Nummer der Bruchstelle: Verkettung, Lücken (außer erklärt durch `number_floors`), Bestätigungen mit Eintrag im Prüfprotokoll, die fehlen, und mit Schlüssel `ok` der Hash jedes Doppels.

**Grenzen:** Die Restore-Sperre beruht auf der Markierung des Supervisors; VM- oder Volume-Schnappschüsse, die an ihm vorbei zurückgespielt werden, erkennt sie nicht (wie in `beitraege`). Nach so einem Rückspielen vergibt das Modul Nummern erneut – Nummern auf Papier gegen `GET /api/receipts` prüfen. Eine direkt in der Datei gelöschte letzte Bestätigung fällt auf, solange ihr `RECEIPT_ISSUED` im Prüfprotokoll steht (2 Jahre) oder die Nummer auf Papier vorliegt.

**Codes** (Quelle für die Texte der Oberfläche in S4b):

| Code | Text (de / en) |
| --- | --- |
| `unconfirmed` | Bitte bestätigen und den Hinweis zur Haftung abhaken. / Please confirm and tick the notice on liability. |
| `restore_unconfirmed` | Die Daten wurden aus einem Backup wiederhergestellt. Bitte zuerst die höchsten Nummern auf Papier je Jahr eintragen. / The data were restored from a backup. Please first enter the highest numbers on paper for each year. |
| `key_unavailable` | Der Datenschlüssel des Kerns fehlt – Bestätigungen sind gesperrt. Bitte die Administration fragen. / The data key of the core is missing – receipts are locked. Please ask the administrators. |
| `key_changed` | Der Datenschlüssel des Kerns hat sich geändert – Bestätigungen sind gesperrt. Bitte den alten `core.key` zurückholen. / The data key of the core has changed – receipts are locked. Please restore the old `core.key`. |
| `backup_unconfirmed` | Bitte zuerst bestätigen, dass ein Kern-Backup mit `core.key` eingerichtet ist. / Please first confirm that a backup of the core with `core.key` is set up. |
| `settings_incomplete` | Vereinsdaten unvollständig: Name, Anschrift, Finanzamt, Steuernummer und die Frage zum Mitgliedsbeitrag ausfüllen. / Club data incomplete: fill in name, address, tax office, tax number and the question on membership fees. |
| `exemption_expired` | Kein gültiger Bescheid – bis ein neuer eingetragen ist, gibt es keine Bestätigungen. / No valid notice – no receipts until a new one is entered. |
| `exemption_incomplete` | Beim Bescheid fehlt der letzte Veranlagungszeitraum. / The notice lacks the last assessment period. |
| `not_found` | Zuwendung nicht gefunden. / Donation not found. |
| `donor_blocked` | Der Spender ist gesperrt (Mitglied gelöscht). / The donor is blocked (member erased). |
| `not_receiptable` | Für diese Zuwendung gibt es keine Bestätigung (storniert, Gegenleistung oder Pflichtzahlung). / This donation gets no receipt (cancelled, something in return or an obligatory payment). |
| `donation_receipted` | Für diese Zuwendung gibt es schon eine gültige Bestätigung. / This donation already has a valid receipt. |
| `address_missing` | Anschrift fehlt – bitte eintragen. / Address missing – please enter it. |
| `restore_not_pending` | Diese Wiederherstellung ist schon bestätigt. / This restore is confirmed already. |
| `invalid` | Ungültige Angabe. / Invalid value. |
| `busy` | Die Datenbank ist gerade belegt – bitte gleich noch einmal. / The database is busy – please try again shortly. |

**Texte der Oberfläche (S4b):**

- Haftungshinweis R14, als Pflicht-Häkchen `liability_ack` vor jedem Ausstellen: „Wer vorsätzlich oder grob fahrlässig eine unrichtige Bestätigung ausstellt oder Zuwendungen zweckwidrig verwendet, haftet für die entgangene Steuer (§ 10b Abs. 4 EStG, pauschal 30 % der Zuwendung).“ / „Anyone who intentionally or through gross negligence issues an incorrect receipt or uses donations for other purposes is liable for the tax lost (§ 10b(4) EStG, a flat 30 % of the donation).“
- Häkchen in der Einrichtung (`POST /api/settings/backup-confirmed`): „Kern-Backup mit `core.key` eingerichtet“ / „Backup of the core with `core.key` set up“, mit dem Hinweis „Ohne `core.key` sind die Doppel der Bestätigungen verloren.“ / „Without `core.key` the copies of the receipts are lost.“
- Restore-Dialog (`POST /api/receipts/restore-ack`), je Jahr ein Feld: „Höchste Nummer auf Papier je Jahr“ / „Highest number on paper per year“; das Modul schickt diesen Wert plus eins als `next_numbers`.
- Frage `fee_clause`: „Soll auf den Bestätigungen stehen, dass es sich nicht um einen Mitgliedsbeitrag handelt?“ / „Should the receipts state that the donation is not a membership fee?“

### Schnittstelle für S2b

`store.PrepareReceipt(ctx, kind, donorID, donationIDs)` prüft alle Sperren außer Restore und Schlüssel (`donorID` leer = Spender der Zuwendungen). `store.IssueReceipt(ctx, IssueInput{Kind, DonorID, DonationIDs, Recipient, Source, ReplacesID}, render, sub)` prüft in einer Transaktion alles erneut und vergibt Nummer, rendert über `render(Numbered)`, verschlüsselt, verkettet, schreibt Zuordnungen, Fristen und `RECEIPT_ISSUED`; `ReplacesID` setzt `replaces_id` und gibt `Numbered.ReplacesNumber`. `store.OpenReceipt` liefert Bestätigung, Seite ohne Fußzeile und Empfänger, `store.Receipts`, `store.VerifyChain`, `store.RestoreLocked`, `store.AckRestore`. `printout.MoneyReceipt(Numbered)` und `printout.Footer(number, sha256, Original|Preview|Duplicate)`, `words.Euro(cents)`. In `internal/api` ist `recipientFor(ctx, donor, manual)` die einzige Stelle für Name und Anschrift (dort hängt S2b K-A ein: zuerst `CORE`, sonst `MANUAL`).

### Fragen R11

Verbindlich für die Texte der Oberfläche (S4a). Eine Vorgabe gibt es nicht; die Antworten sind unveränderlich, korrigiert wird über Storno und neue Erfassung.

| Feld | Gefragt bei | Frage (de / en) | Ohne Antwort | Bei „ja“ |
| --- | --- | --- | --- | --- |
| `consideration` | jeder Geldspende | „Erhält der Geber für die Zahlung eine Gegenleistung (z. B. Werbung, Logo, Banner, Eintritt, Ware)?“ / „Does the giver receive anything in return (e.g. advertising, logo, banner, admission, goods)?“ | `400 question_unanswered` | gespeichert, `receiptable: false`, `notice: "sponsoring"`: „Sponsoring oder Leistung gegen Entgelt – dafür gibt es keine Zuwendungsbestätigung. Bitte an die Buchhaltung geben.“ Auch eine teilweise Gegenleistung zählt als „ja“; aufgeteilt wird nicht. |
| `member_obligation` | Spendern, die Mitglied sind | „Steht die Zahlung im Zusammenhang mit Aufnahme, Umlage, Beitrag oder einer anderen vom Verein erwarteten Zahlung?“ / „Is the payment connected to admission, a levy, a fee or any other payment the club expects?“ | `400 question_unanswered` | gespeichert, `receiptable: false`, `notice: "member_obligation"`: „Keine freiwillige Zuwendung – dafür gibt es keine Zuwendungsbestätigung.“ |

Bei Externen wird die Pflichtzahlungs-Frage nicht gestellt; ein gesetzter Wert ergibt `400 invalid`. Sind beide Antworten „ja“, ist `notice` `sponsoring`.

**Beim Import:** Eine Antwort in der Zeile (Spalten `Gegenleistung`, `Pflichtzahlung`) hat Vorrang. Für alle Zeilen ohne eigene Antwort gibt `POST /api/imports` die Antworten einmal je Import in `answers` an; `member_obligation` ist nur Pflicht, wenn Mitglieder-Zeilen ohne Antwort da sind. Fehlt eine benötigte Antwort, kommt `400 question_unanswered`; „ja“ ist erlaubt (alle offenen Zeilen werden dann nicht bestätigungsfähig). `Pflichtzahlung` bei Externen ist der Zeilenfehler `member_obligation_external`. Die Fragetexte des Assistenten (S4a) sind die obigen mit dem Zusatz „… für alle Zeilen ohne eigene Angabe“ / „… for all rows without their own answer“.

### Import aus CSV (Altbestand)

Zwei Aufrufe, beide mit `spenden.verwalten`; die Datei geht als Base64 im JSON (`{"file": "<base64>"}`), höchstens 1 MiB. Sie wird nur im Arbeitsspeicher verarbeitet und nirgends gespeichert, gespeichert wird nur ihr SHA-256 (`imports.file_sha256`). KI ist nicht beteiligt.

- `POST /api/imports/preview`: speichert nichts. Antwort `200` mit `digest` (SHA-256 der Datei), `rows`, `members`, `existing_externals`, `new_externals` (je verschiedene Spender), `unanswered` (`{"consideration": n, "member_obligation": n}`: Zeilen ohne eigene Antwort), `items` je Zeile `{line, donor_kind (member|external), donor_match (member|existing|new|null), donor_id, received_on, amount_cents, method}`, `errors` (`[{line, field, code}]`, höchstens 100) mit `error_count` und `warnings` (`[{line, code}]`). Namen, Anschriften und Zweck-Texte stehen nicht in der Antwort.
- `POST /api/imports`: `{"file", "digest", "answers": {"consideration": bool, "member_obligation": bool}}`. Das Modul rechnet alles neu und speichert alles oder nichts: `201 {"import_id", "donations", "donors_created"}`. `digest` passt nicht zur Datei: `409 preview_stale`; dieselbe Datei schon übernommen: `409 already_imported` mit `import_id` und `created_at`; mindestens ein Zeilenfehler: `422 import_invalid` mit `errors` und `error_count`; eine benötigte Antwort fehlt: `400 question_unanswered`.
- Beide: Ein Fehler der Datei als Ganzes ergibt `422 {"error": "invalid_file", "code": "<code>", "line": n}` (`line` nur, wenn es eine gibt). Kern nicht erreichbar `503 core_unavailable` (nur bei Mitgliedsnummern), Datenschlüssel `503 key_unavailable` / `409 key_changed` (nur bei Externen). Hält eine andere Übernahme die Datenbank länger als 5 s gesperrt, kommt `503 busy`; eine erneute Anfrage ergibt dann das Ergebnis (bei derselben Datei `409 already_imported`).

**Datei:** UTF-8 mit oder ohne BOM, sonst Windows-1252 (Excel); Trennzeichen `;`, `,` oder Tab (erkannt an der Kopfzeile); leere Zeilen fallen weg; `line` ist die Zeile der Datei, die Kopfzeile ist Zeile 1. Höchstens 1 MiB, 5 000 Datenzeilen, 30 Spalten, 200 Zeichen je Zelle. Beispiel: [`testdata/import-beispiel.csv`](testdata/import-beispiel.csv) (erfundene Daten).

**Spalten** (Kopfzeile de oder en, Groß- und Kleinschreibung egal; Reihenfolge frei; eine Zuordnung von Spalten kommt mit S4a):

| Spalte (de / en) | Pflicht | Format |
| --- | --- | --- |
| `Mitgliedsnummer` / `member_number` | – | Mitgliedsnummer aus dem Register des Kerns; gesetzt heißt Mitglied, Name und Anschrift der Zeile werden dann ignoriert |
| `Name` / `name` | bei Externen | 1–100 Zeichen |
| `Straße` / `street`, `PLZ` / `postcode`, `Ort` / `city` | – | alle drei oder keine; Straße und Ort je bis 100, PLZ bis 10 Zeichen |
| `Land` / `country` | – | ISO 3166-1 alpha-2 (`AT`), leer = DE |
| `Datum` / `date` | ja | `TT.MM.JJJJ`, `T.M.JJJJ` oder `JJJJ-MM-TT`; nicht in der Zukunft, Jahr ≥ heute − 8 |
| `Betrag` / `amount` | ja | `1.234,56`, `1234,56`, `1234.56`, `1,234.56`, `50`, wahlweise mit `€`/`EUR`; ein einzelnes Komma ist immer das Dezimalzeichen; 0,01 bis 9 999 999,99 |
| `Zahlart` / `method` | ja | `Überweisung`/`transfer`, `Lastschrift`/`debit`, `bar`/`cash`, `sonstige`/`other` |
| `Zweck` / `earmark` | – | bis 100 Zeichen |
| `Gegenleistung` / `consideration`, `Pflichtzahlung` / `member_obligation` | – | `ja`/`yes`/`x`, `nein`/`no`, leer = unbeantwortet |

Unbekannte Spalten, doppelte Spalten (`Name` und `name`) und Inhalt in Spalten ohne Kopf lehnt das Modul ab, statt sie still zu übernehmen.

**Zuordnung:** Mit Mitgliedsnummer sucht das Modul das Mitglied im Register (einmal je Aufruf) und speichert nur das Pseudonym, nie die Nummer. Ohne sie ist der Name Pflicht: Externe mit gleichem Prüfwert aus Name und PLZ (`NormalizeMatch`, ohne Entschlüsseln) – keiner: neuer Spender, einer: dieser Spender (seine gespeicherte Anschrift bleibt; enthält die Zeile eine Anschrift, gibt es den Hinweis `address_ignored`), mehrere: Fehler, geraten wird nicht. Zeilen desselben neuen Externen (gleicher Prüfwert) ergeben einen Spender. Das Prüfprotokoll bekommt `DONATIONS_IMPORTED` mit der Import-ID und je Zuwendung und neuem Spender die Einträge wie bei der Erfassung von Hand.

**Codes** (Quelle für die Texte der Oberfläche in S4a):

| Code | Art | Text (de / en) |
| --- | --- | --- |
| `file_too_large` | Datei | Die Datei ist größer als 1 MiB. / The file is larger than 1 MiB. |
| `empty_file` | Datei | Die Datei ist leer. / The file is empty. |
| `no_rows` | Datei | Die Datei hat nur eine Kopfzeile. / The file has a header only. |
| `invalid_csv` | Datei | Die Datei ist kein lesbares CSV (Anführungszeichen prüfen). / The file is no readable CSV (check the quotes). |
| `too_many_rows` | Datei | Mehr als 5 000 Zeilen – bitte aufteilen. / More than 5,000 rows – please split the file. |
| `too_many_columns` | Datei | Mehr als 30 Spalten. / More than 30 columns. |
| `cell_too_long` | Datei | Eine Zelle hat mehr als 200 Zeichen. / A cell has more than 200 characters. |
| `unknown_column` | Datei | Unbekannte Spalte oder Inhalt ohne Spaltenkopf. / Unknown column or content without a column header. |
| `duplicate_column` | Datei | Eine Spalte steht doppelt. / A column appears twice. |
| `missing_column` | Datei | Es fehlt eine der Spalten Datum, Betrag oder Zahlart. / One of the columns date, amount or method is missing. |
| `required` | Zeile | Pflichtangabe fehlt. / Required value missing. |
| `invalid` | Zeile | Ungültiger Wert. / Invalid value. |
| `too_long` | Zeile | Zu lang. / Too long. |
| `formula` | Zeile | Die Zelle beginnt (auch nach Leerzeichen) mit = + - @, Tab oder Wagenrücklauf (Formel) – bitte ohne diese Zeichen am Anfang eingeben. / The cell starts (also after spaces) with = + - @, tab or carriage return (formula) – please enter it without these characters at the start. |
| `invalid_amount` | Zeile | Betrag nicht lesbar, nicht positiv oder mit mehr als 2 Nachkommastellen. / Amount not readable, not positive or with more than 2 decimals. |
| `ambiguous_amount` | Zeile | Betrag mehrdeutig (1.234): bitte 1234 oder 1,234 schreiben. / Amount ambiguous (1.234): please write 1234 or 1,234. |
| `in_future` | Zeile | Datum liegt in der Zukunft. / Date is in the future. |
| `too_old` | Zeile | Datum liegt vor der Aufbewahrungsfrist (8 Jahre). / Date is before the retention period (8 years). |
| `unknown_member_number` | Zeile | Mitgliedsnummer nicht im Mitgliederregister. / Member number not in the member register. |
| `ambiguous_member_number` | Zeile | Mitgliedsnummer im Register mehrfach vergeben. / Member number used more than once in the register. |
| `ambiguous_donor` | Zeile | Mehrere Spender mit diesem Namen und dieser PLZ – bitte zuerst Dubletten bereinigen. / Several donors with this name and postcode – please resolve the duplicates first. |
| `incomplete_address` | Zeile | Anschrift unvollständig: Straße, PLZ und Ort angeben oder alle leer lassen. / Address incomplete: give street, postcode and city or leave all empty. |
| `address_conflict` | Zeile | Derselbe neue Spender steht mit anderer Anschrift in einer früheren Zeile. / The same new donor has another address in an earlier row. |
| `donor_blocked` | Zeile | Der Spender ist gesperrt (Mitglied gelöscht); nichts Neues erfassen. / The donor is blocked (member erased); enter nothing new. |
| `member_obligation_external` | Zeile | Pflichtzahlung gibt es nur bei Mitgliedern – Spalte leer lassen. / Obligatory payment applies to members only – leave the cell empty. |
| `name_ignored` | Hinweis | Mitglied: Name und Anschrift der Zeile werden ignoriert. / Member: name and address of the row are ignored. |
| `address_ignored` | Hinweis | Vorhandener Spender: Die Anschrift der Zeile wird nicht übernommen und nicht verglichen; ändern über die Spenderdaten. / Existing donor: the address of the row is neither taken nor compared; change it in the donor's data. |
| `no_address` | Hinweis | Neuer Spender ohne Anschrift – für eine Bestätigung später nachtragen. / New donor without address – add it later for a receipt. |
| `possible_duplicate` | Hinweis | Gleicher Spender, Tag und Betrag gibt es schon (oder weiter oben in der Datei). / Same donor, day and amount exist already (or earlier in the file). |

`field` ist der englische Spaltenname, `address` für die Anschrift als Ganzes; stammt ein Fehler aus der Prüfung beim Speichern, nennt `field` das Feld der Zuwendung (etwa `donor.id`).

### Prüfprotokoll

Ohne Inhalte: `EXEMPTION_CHANGED` (`CREATED`, `DELETED`), `SETTINGS_CHANGED` (`CREATED`, `CHANGED`), `DONOR_CHANGED` (`CREATED`, `CHANGED`, `DELETED`, `BLOCKED`), `DONATION_CHANGED` (`CREATED`, `CANCELLED` mit der ID des Originals), `ADDRESS_SHOWN`, `DONATIONS_IMPORTED` (mit der Import-ID, ohne Detail), `RECEIPT_ISSUED` (mit der ID der Bestätigung und ihrer Art als Detail), `RESTORE_ACK` (Objekt `settings`; alter und neuer Stand stehen in `number_floors`), `SETTINGS_CHANGED` mit `BACKUP_CONFIRMED`.

### Schnittstelle zum Speichern

`store.AddDonations(ctx, []NewDonation, sub)` schreibt bis zu 5 000 Zeilen in einer Transaktion oder gar nichts; Zeilenfehler kommen als `*store.RowError` mit `Index` und `Field`. `DonorInput` nennt einen vorhandenen Spender (`ID`), ein Mitglied (`Member`, get-or-create; der Aufrufer prüft gegen das Register) oder einen neuen Externen (`External`; Zeilen mit gleichem `Group` teilen sich einen neuen Spender, abweichende Anschrift ergibt `ErrAddressConflict`). `store.ImportDonations(ctx, Import, []NewDonation, sub)` schreibt die Zeile in `imports`, die Zuwendungen (über `addDonationsTx`, mit `source = IMPORT` und `import_id`) und `DONATIONS_IMPORTED` in einer Transaktion. Das Lesen der CSV-Datei steht in `internal/importcsv` (reine Funktionen).

## Täglicher Lauf

Beim Start und dann alle 24 Stunden:

- Ist der Stand `expiring` oder `expired`, sendet das Modul `spenden.exemption` an die Rolle `notify_role` mit dem Schlüssel `spenden-exemption-<Zustand>-<valid_until>` (bei `expired` mit Wichtigkeit `high`), aber nur, wenn sich der Schlüssel vom zuletzt gesendeten (`notice_key`) unterscheidet. Erst nach `2xx` merkt es sich den Schlüssel; nach einem Fehler versucht es der nächste Lauf erneut, also nach 24 Stunden oder beim nächsten Start.
- Er löscht zuerst Bestätigungen mit `retain_until` vor heute samt ihren Zuordnungen und abgelaufene Zeilen in `number_floors`, dann Zuwendungen mit `retain_until` vor heute (ein Original und sein Storno gemeinsam), danach Spender ohne Zuwendungen mit `retain_until` vor heute und Importe, auf die keine Zuwendung mehr verweist. „Heute“ ist der frühere Tag aus Europe/Berlin und der Uhr der Datenbank (UTC), nach der der Trigger gegen frühes Löschen zählt; so bricht der Trigger den Lauf nie ab.
- Er löscht Einträge im Prüfprotokoll, die älter als 2 Jahre sind (`internal/retention`).
- Im Log stehen nur Zustand, Statuscodes und Anzahlen.

## Datenschlüssel

`data_key: true`: Das Modul liest `VOS_DATA_KEY_FILE` ([Datenschlüssel](../../sdk/datenschluessel.md)) und schreibt beim ersten Start mit Schlüssel einen Prüfwert (`settings.key_check`, HKDF-Zweck `spenden key check v1`). Danach ist der Zustand `ok`, `key_unavailable` (keine gültige Datei) oder `key_changed` (anderer `core.key`). Der Name Externer liegt im Klartext (`ext_name`), ihre Anschrift ist JSON, verschlüsselt mit dem Zweck `spenden donor address enc v1` und den zusätzlichen Daten `donors.ext_address:<id>`; `match_hmac` ist HMAC (`spenden donor match v1`) über `NormalizeMatch(name, postcode)`. Beides geht nur mit `ok`. Die Doppel der Bestätigungen und ihre Empfänger sind mit dem Zweck `spenden receipt enc v1` verschlüsselt; Bestätigungen gehen nur mit `ok` (sonst `503 key_unavailable` bzw. `409 key_changed`). **Ohne `core.key` sind die Doppel verloren** – deshalb verlangt das Modul vor der ersten Bestätigung das Häkchen „Kern-Backup mit `core.key` eingerichtet“, und [docs/backup.md](../../docs/backup.md) nennt `spenden` ausdrücklich (E13). Das Paket dafür ist `sdk/vosdatakey`.

## Pflicht-Endpunkte

`/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records` (`vos-records.v2`) hinter dem Aufruf-Token des Kerns. Für ein Konto nennt die Auskunft die eingetragenen Bescheide (Kennung, Art, Datum), wann es die Vereinsdaten zuletzt gespeichert hat und seine Zeilen im Prüfprotokoll; die Löschung leert `created_by_sub` und `updated_by_sub`, das Prüfprotokoll bleibt bis zum Ende der Frist (`retained: ["audit"]`). Die Auskunft eines Kontos nennt zusätzlich IDs und Tage der erfassten Spender, Zuwendungen und Importe; die Löschung leert dort `created_by_sub`. Die Auskunft eines Kontos nennt außerdem die ausgestellten Bestätigungen und die nach einer Wiederherstellung festgelegten Nummern (`receipts_issued`, `number_floors_set`); die Löschung leert dort `issued_by_sub` und `set_by_sub`. Für ein Mitglied (`subject_kind=member`) nennt die Auskunft die Spender-Zeile, die Zuwendungen ohne das erfassende Konto und die Bestätigungen mit dem entschlüsselten Doppel (`receipts[].html`, ohne Datenschlüssel `null`). Die Löschung entfernt einen Spender ohne Zuwendungen; mit Zuwendungen wird er gesperrt (Art. 18 DSGVO) und bleibt mit ihnen bis zum Ende der Frist (`retained: ["donations","donors"]`, mit Bestätigungen zusätzlich `"receipts"`; die Doppel bleiben bis zum Ende ihrer Frist).

`core.register.read` braucht das Modul, um zu prüfen, ob ein Pseudonym zu einem Mitglied gehört, und um Namen und Mitgliedsnummer zur Auswahl anzuzeigen; der Import ordnet über die Mitgliedsnummer zu. Gespeichert wird nur das Pseudonym, die Namen liegen nur im Arbeitsspeicher.

## Betrieb

| Variable | Bedeutung |
| --- | --- |
| `SPENDEN_ADDR` | Adresse, Vorgabe `:8080` |
| `SPENDEN_DATA` | Ordner der Datenbank `spenden.db`, Vorgabe `/data` |
| `VOS_CORE_URL`, `VOS_MODULE_URL`, `VOS_OIDC_ISSUER`, `VOS_OIDC_CLIENT_ID`, `VOS_OIDC_CLIENT_SECRET_FILE` | Anmeldung und Rückweg zum Kern |
| `VOS_DATA_KEY_FILE`, `VOS_RESTORED_AT_FILE` | Datenschlüssel und Restore-Markierung des Supervisors |

Image: `docker build -f modules/spenden/Dockerfile -t vereinos-spenden .` (aus der Wurzel des Repositorys; `scratch`, Nutzer 65532, read-only, mit `LICENSE-3RD-PARTY` und `sbom.cdx.json`). Der Image-Test läuft mit `VOS_SPENDEN_IMAGE_TEST=1`.
