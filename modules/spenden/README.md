# Modul Spenden

Zuwendungsbestätigungen für den Verein nach dem [Konzept](../../docs/konzept-spenden.md). Stand: **S1c**, noch ohne Oberfläche – Vereinsdaten, Bescheide des Finanzamts mit der Fristregel nach § 63 Abs. 5 AO, Benachrichtigung vor Ablauf, Spender (Mitglieder als Pseudonym, Externe mit verschlüsselter Anschrift), Geldspenden mit den Pflichtfragen R11, Storno, Fristlauf, CSV-Import des Altbestands und die Pflicht-Endpunkte. Bestätigungen kommen mit S2a, die Oberfläche mit S4a/S4b. Datenschutz: [Verarbeitungsverzeichnis](../../docs/datenschutz/spenden.md).

Noch nicht freigegeben: `spenden` steht in `packaging/unreleased-modules`, kommt also nicht in den Katalog und bekommt bei `scripts/release` kein Image.

## Rechte

| Recht | Darf | Rollenvorschlag |
| --- | --- | --- |
| `spenden.lesen` | Einstellungen, Bescheide, Spender (Anschrift nur Postleitzahl und Ort) und Zuwendungen ansehen | Kassenwart, Vorstand, `spenden-lesen` |
| `spenden.verwalten` | Spender und Zuwendungen erfassen und importieren, Stornos, Mitgliederliste | Kassenwart |
| `spenden.bestaetigen` | volle Anschrift externer Spender; ab S2a Bestätigungen ausstellen | Kassenwart |
| `spenden.einrichten` | Vereinsdaten speichern, Bescheide eintragen und löschen | Kassenwart, Vorstand |

Alle setzen `spenden.lesen` voraus. Die Rechte kommen nur aus dem ID-Token des Kerns; Gast-Rechte gibt es nicht.

## API

JSON, Fehler als `{"error":"<code>"}`, Body höchstens 64 KiB, beim Import 1,5 MiB (`413 too_large`), schreibende Anfragen nur mit dem `Origin` des Moduls (`403`). Ohne Sitzung `401`, ohne Recht `403`.

- `GET /api/settings` (`spenden.lesen`): `club_name`, `club_address` (`street`, `postcode`, `city`), `tax_office`, `tax_number`, `signer_name`, `notify_role` (Vorgabe `vorstand`), `updated_at`; dazu `key_state` (`ok`, `key_unavailable`, `key_changed`) und `restore_pending` (die Daten wurden nach der letzten Bestätigung aus einem Backup zurückgespielt; bestätigt wird ab S2a). Ungespeicherte Felder sind `null`.
- `PUT /api/settings` (`spenden.einrichten`): Pflicht sind `club_name` (1–200 Zeichen), `club_address` (je 1–100) und `tax_office` (1–100); frei `tax_number` (1–30), `signer_name` (1–100) und `notify_role` (Kennung einer Rolle, `null` = `vorstand`). Texte werden getrimmt; Steuer- und Formatzeichen (etwa Bidi-Steuerzeichen) und unbekannte Felder ergeben `400 invalid`. Eine `notify_role` prüft das Modul gegen das Rollenverzeichnis des Kerns: unbekannt `422 unknown_role`, Kern nicht erreichbar `503 core_unavailable`. Jede Änderung schreibt `SETTINGS_CHANGED` ins Prüfprotokoll.
- `GET /api/exemptions` (`spenden.lesen`): alle Bescheide, neueste zuerst: `id`, `kind` (`FREISTELLUNG`, `ANLAGE_KST`, `FESTSTELLUNG_60A`), `office`, `issued_on`, `period_to` (letzter Veranlagungszeitraum, ein Jahr), `purposes`, `created_at`.
- `POST /api/exemptions` (`spenden.einrichten`): `kind`, `office` (1–100), `issued_on` (nicht in der Zukunft, Tag in Europe/Berlin), `period_to` (frei, nicht nach dem Jahr von `issued_on`), `purposes` (1–20 Texte, je 1–200 Zeichen); sonst `400 invalid`. Antwort `201` mit dem Bescheid.
- `DELETE /api/exemptions/{id}` (`spenden.einrichten`): für Erfassungsfehler; `204`, unbekannt `404`. Ab S2a `409 in_use`, wenn eine Bestätigung den Bescheid nutzt.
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
- `POST /api/donations/{id}/cancel` (`spenden.verwalten`): `{"reason": "ENTRY_ERROR" | "RETURNED" | "OTHER"}`. Antwort `201` mit der Stornozeile (negierter Betrag, Eingangstag und Frist des Originals, `cancels_id`). Danach ist das Original `cancelled` und nicht mehr `receiptable`. Schon storniert `409 already_cancelled`, Storno eines Stornos `409 is_cancellation`. Zuwendungen werden nie geändert; eine Korrektur ist Storno plus neue Erfassung.

`receiptable` ist berechnet: Geld, nicht storniert, keine Gegenleistung und keine Pflichtzahlung. Externe anlegen, ändern oder ihre Anschrift zeigen geht nur mit Datenschlüssel `ok`, sonst `503 key_unavailable` bzw. `409 key_changed`.

Fehlercodes dieser Routen: `400 invalid`, `400 question_unanswered`, `404 not_found`, `409 donor_blocked`, `409 is_member`, `409 in_use`, `409 already_cancelled`, `409 is_cancellation`, `409 key_changed`, `422 unknown_member`, `503 core_unavailable`, `503 key_unavailable`.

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

Ohne Inhalte: `EXEMPTION_CHANGED` (`CREATED`, `DELETED`), `SETTINGS_CHANGED` (`CREATED`, `CHANGED`), `DONOR_CHANGED` (`CREATED`, `CHANGED`, `DELETED`, `BLOCKED`), `DONATION_CHANGED` (`CREATED`, `CANCELLED` mit der ID des Originals), `ADDRESS_SHOWN`, `DONATIONS_IMPORTED` (mit der Import-ID, ohne Detail).

### Schnittstelle zum Speichern

`store.AddDonations(ctx, []NewDonation, sub)` schreibt bis zu 5 000 Zeilen in einer Transaktion oder gar nichts; Zeilenfehler kommen als `*store.RowError` mit `Index` und `Field`. `DonorInput` nennt einen vorhandenen Spender (`ID`), ein Mitglied (`Member`, get-or-create; der Aufrufer prüft gegen das Register) oder einen neuen Externen (`External`; Zeilen mit gleichem `Group` teilen sich einen neuen Spender, abweichende Anschrift ergibt `ErrAddressConflict`). `store.ImportDonations(ctx, Import, []NewDonation, sub)` schreibt die Zeile in `imports`, die Zuwendungen (über `addDonationsTx`, mit `source = IMPORT` und `import_id`) und `DONATIONS_IMPORTED` in einer Transaktion. Das Lesen der CSV-Datei steht in `internal/importcsv` (reine Funktionen).

## Täglicher Lauf

Beim Start und dann alle 24 Stunden:

- Ist der Stand `expiring` oder `expired`, sendet das Modul `spenden.exemption` an die Rolle `notify_role` mit dem Schlüssel `spenden-exemption-<Zustand>-<valid_until>` (bei `expired` mit Wichtigkeit `high`), aber nur, wenn sich der Schlüssel vom zuletzt gesendeten (`notice_key`) unterscheidet. Erst nach `2xx` merkt es sich den Schlüssel; nach einem Fehler versucht es der nächste Lauf erneut, also nach 24 Stunden oder beim nächsten Start.
- Er löscht Zuwendungen mit `retain_until` vor heute (ein Original und sein Storno gemeinsam), danach Spender ohne Zuwendungen mit `retain_until` vor heute und Importe, auf die keine Zuwendung mehr verweist. „Heute“ ist der frühere Tag aus Europe/Berlin und der Uhr der Datenbank (UTC), nach der der Trigger gegen frühes Löschen zählt; so bricht der Trigger den Lauf nie ab.
- Er löscht Einträge im Prüfprotokoll, die älter als 2 Jahre sind (`internal/retention`).
- Im Log stehen nur Zustand, Statuscodes und Anzahlen.

## Datenschlüssel

`data_key: true`: Das Modul liest `VOS_DATA_KEY_FILE` ([Datenschlüssel](../../sdk/datenschluessel.md)) und schreibt beim ersten Start mit Schlüssel einen Prüfwert (`settings.key_check`, HKDF-Zweck `spenden key check v1`). Danach ist der Zustand `ok`, `key_unavailable` (keine gültige Datei) oder `key_changed` (anderer `core.key`). Der Name Externer liegt im Klartext (`ext_name`), ihre Anschrift ist JSON, verschlüsselt mit dem Zweck `spenden donor address enc v1` und den zusätzlichen Daten `donors.ext_address:<id>`; `match_hmac` ist HMAC (`spenden donor match v1`) über `NormalizeMatch(name, postcode)`. Beides geht nur mit `ok`. Die Sperren für Bestätigungen kommen mit S2a. Das Paket dafür ist `sdk/vosdatakey`.

## Pflicht-Endpunkte

`/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records` (`vos-records.v2`) hinter dem Aufruf-Token des Kerns. Für ein Konto nennt die Auskunft die eingetragenen Bescheide (Kennung, Art, Datum), wann es die Vereinsdaten zuletzt gespeichert hat und seine Zeilen im Prüfprotokoll; die Löschung leert `created_by_sub` und `updated_by_sub`, das Prüfprotokoll bleibt bis zum Ende der Frist (`retained: ["audit"]`). Die Auskunft eines Kontos nennt zusätzlich IDs und Tage der erfassten Spender, Zuwendungen und Importe; die Löschung leert dort `created_by_sub`. Für ein Mitglied (`subject_kind=member`) nennt die Auskunft die Spender-Zeile und die Zuwendungen ohne das erfassende Konto. Die Löschung entfernt einen Spender ohne Zuwendungen; mit Zuwendungen wird er gesperrt (Art. 18 DSGVO) und bleibt mit ihnen bis zum Ende der Frist (`retained: ["donations","donors"]`).

`core.register.read` braucht das Modul, um zu prüfen, ob ein Pseudonym zu einem Mitglied gehört, und um Namen und Mitgliedsnummer zur Auswahl anzuzeigen; der Import ordnet über die Mitgliedsnummer zu. Gespeichert wird nur das Pseudonym, die Namen liegen nur im Arbeitsspeicher.

## Betrieb

| Variable | Bedeutung |
| --- | --- |
| `SPENDEN_ADDR` | Adresse, Vorgabe `:8080` |
| `SPENDEN_DATA` | Ordner der Datenbank `spenden.db`, Vorgabe `/data` |
| `VOS_CORE_URL`, `VOS_MODULE_URL`, `VOS_OIDC_ISSUER`, `VOS_OIDC_CLIENT_ID`, `VOS_OIDC_CLIENT_SECRET_FILE` | Anmeldung und Rückweg zum Kern |
| `VOS_DATA_KEY_FILE`, `VOS_RESTORED_AT_FILE` | Datenschlüssel und Restore-Markierung des Supervisors |

Image: `docker build -f modules/spenden/Dockerfile -t vereinos-spenden .` (aus der Wurzel des Repositorys; `scratch`, Nutzer 65532, read-only, mit `LICENSE-3RD-PARTY` und `sbom.cdx.json`). Der Image-Test läuft mit `VOS_SPENDEN_IMAGE_TEST=1`.
