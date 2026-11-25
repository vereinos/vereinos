# Modul Spenden

Zuwendungsbestätigungen für den Verein nach dem [Konzept](../../docs/konzept-spenden.md). Stand: **S4b-iii** – Vereinsdaten, Bescheide des Finanzamts mit der Fristregel nach § 63 Abs. 5 AO, Benachrichtigung vor Ablauf, Spender (Mitglieder als Pseudonym, Externe mit verschlüsselter Anschrift), Geldspenden mit den Pflichtfragen R11, Storno, Fristlauf, CSV-Import des Altbestands, Einzel- und Sammelbestätigung über Geldzuwendungen (Nummernkreis, verschlüsseltes Doppel, Hash-Kette, Druckseite), Massenlauf zum Jahresende mit Anschriften aus dem Kern (K-A), Druck mit Zweitschrift, Widerruf und Ersatz, vereinfachter Nachweis bis 300 €, Nummernliste für die Kassenprüfung und die Pflicht-Endpunkte. Die Oberfläche bedient Einstellungen, Bescheide, Spender, Zuwendungen und den Import (S4a) sowie Einzel- und Sammelbestätigungen, Druck, Widerruf, Ersatz und die Nummern nach einer Wiederherstellung (S4b-i), den Jahreslauf, den vereinfachten Nachweis und die Nummernliste (S4b-ii) sowie den Einrichtungs-Assistenten (S4b-iii). Datenschutz: [Verarbeitungsverzeichnis](../../docs/datenschutz/spenden.md).

Noch nicht freigegeben: `spenden` steht in `packaging/unreleased-modules`, kommt also nicht in den Katalog und bekommt bei `scripts/release` kein Image.

## Oberfläche

`web/spenden` (Vite/React, `@vereinos/ui`, de/en), gebaut nach `internal/webui/static` (nicht in Git) und vom Modul unter `/` ausgeliefert: die Shell `index.html` ohne Daten mit `Cache-Control: no-store` und eigener CSP (Vorgabe des Ingress plus der Kern für Leiste und Menü und `style-src` mit den Hashes der beiden Stile der Bestätigungen aus `printout.StyleSources`, weil die Seiten als `blob:`-URL die CSP der Shell erben; ohne `unsafe-inline`), `assets/*` unveränderlich; ohne Build `404 ui_not_built`. Die Pfade `/api`, `/vos`, `/login`, `/callback` und `/logout` liefern nie die Shell. Der Service Worker hält nur die Shell, nie eine Antwort unter `/api`. `GET /api/me` (`spenden.lesen`) nennt `rights`, `coreUrl` (öffentliche Adresse des Kerns) und `today` (Europe/Berlin), keinen Namen.

Seiten: `/` **Zuwendungen** (Jahr und Spender als Filter, Erfassen mit den Fragen R11 ohne Vorgabe, Storno mit Grund; Fristbanner), `/donors` **Spender** (Suche im Browser, Anlegen von Mitgliedern und Externen mit Dubletten-Hinweis), `/donor?id=` **Spender-Detail** (Zuwendungen, Ändern und Löschen, „Anschrift anzeigen“ erst nach dem Hinweis auf das Prüfprotokoll und nur im Dialog), `/import` **Import** (Spaltentabelle, Vorschau, Fragen „… für alle Zeilen ohne eigene Angabe“, Übernehmen; die Datei bleibt nur im Arbeitsspeicher der Seite) `/receipts` **Bestätigungen** (Jahr als Filter; Nummer, Art, Spender, Tag, Betrag, Zustand, Anschriftquelle; Auswahl bis 50 zum Drucken, je Zeile Drucken, Widerrufen, Ersatz ausstellen; darunter die vereinfachten Nachweise des Jahres mit Tag, Spender, Prüfwert-Anfang und „Zweitschrift“), `/run?year=` **Jahreslauf** (nur mit `spenden.bestaetigen`, Vorgabe Vorjahr), `/numbers?year=` **Nummernliste** (`spenden.lesen`) `/settings` **Einstellungen** (Vereinsdaten – `PUT` sendet immer alle Felder –, Sicherung, Bescheide) und `/setup?step=n` **Einrichtung** (nur mit `spenden.einrichten`, siehe unten). Mit nur `spenden.lesen` ist alles nur zum Lesen; Namen von Mitgliedern lädt die Seite nur mit `spenden.verwalten` live aus `GET /api/members`, sonst steht dort „Mitglied“. Hilfe: [docs/hilfe/de/spenden.md](../../docs/hilfe/de/spenden.md) und [docs/hilfe/de/spenden-bestaetigungen.md](../../docs/hilfe/de/spenden-bestaetigungen.md).

Bestätigungen (S4b-i, nur mit `spenden.bestaetigen`): **Bestätigung ausstellen** steht bei jeder Zuwendung mit `receiptable` und ohne `covered` (Seite `/` und Spender-Detail), sonst der Chip „Bestätigt Nr. …“; die **Sammelbestätigung** beim Spender mit den Jahren, in denen Zuwendungen offen sind. Ausstellen ist zweistufig: (1) Vorschau, (2) die Häkchen R14 und „Ich habe die Vorschau geprüft“, dann `confirm`/`liability_ack`. Jede Seite (Vorschau, Bestätigung, Druck) öffnet sich als `blob:`-URL in einem Fenster, das vor dem Aufruf geöffnet wird (`opener = null`; blockiert: kein Aufruf); die URL wird nach dem Laden widerrufen, nichts davon kommt in den Query-Cache. `409 address_missing` bei einem Mitglied öffnet das Formular der Anschrift von Hand (nur im Zustand des Dialogs, Land vorgegeben DE); bei Externen sendet die Oberfläche nie `recipient`. **Widerruf** mit Grund (1–200 Zeichen, nur gesendet) und Häkchen, danach `reclaim_original`; **Ersatz ausstellen** bei widerrufenen ohne `replaced_by` wählt eine offene Zuwendung oder ein Jahr desselben Spenders und sendet `replaces_id`. Nach einer Wiederherstellung (`restore_pending`) steht auf jeder Seite ein Banner; mit `spenden.bestaetigen` trägt der Dialog je Jahr von `restored_at` (Europe/Berlin) bis heute die höchste Nummer auf Papier ein (Felder anfangs leer, Pflicht, mindestens `next_numbers[jahr] − 1`) und sendet sie plus eins. Bis dahin sind Ausstellen und Widerruf aus, Drucken geht; ebenso sind die Knöpfe zum Ausstellen aus, solange die Einrichtung unvollständig, der Schlüssel nicht `ok` oder der Bescheid abgelaufen ist. Der Server bleibt maßgeblich.

Jahreslauf, Nachweis, Nummernliste (S4b-ii): Der **Jahreslauf** ist dreistufig – (1) Vorschau (`runs/preview`: Anzahl Spender, Zuwendungen, Summe, bereit nach Art und Anschriftquelle, Nachtragsliste `missing[]` mit je einem aufklappbaren Anschriftformular nur für Mitglieder – Land vorgegeben DE, leer gelassen wird übersprungen –, `skipped[]` mit Grund), (2) die Häkchen R14 und „Vorschau geprüft“, dann `POST runs` mit `manual` nur für vollständig ausgefüllte Formulare; solange `remaining > 0` und kein `stopped`, ruft die Seite von selbst weiter (höchstens 20 Aufrufe, „Anhalten“ jederzeit, „Fortsetzen“ danach), (3) Ergebnis mit Druck in Blöcken zu 50 (je Knopf ein Fenster über `POST /api/receipts/print`), Übersprungenen mit Grund und Hinweisen `address_ignored`. Nachgetragene Anschriften leben nur im Zustand der Seite. **Vereinfachter Nachweis** steht bei Zuwendungen mit `receiptable`, ohne `covered`, per `TRANSFER`/`DEBIT`/`BANK_DEPOSIT` und höchstens 300 € neben „Bestätigung ausstellen“: Vorschau, Häkchen, Ausstellen (`confirm`); `covered.kind = "proof"` zeigt den Chip „vereinfachter Nachweis“ und „Zweitschrift“ (nie gesperrt). Die **Nummernliste** zeigt oben den Zustand der Kette (`broken` als Fehlerbanner mit `broken_at`, `copies_checked: false` als eigener Hinweis), darunter Nummern und Lücken; „Drucken“ öffnet `GET …/numbers/print`. Alle Druckseiten öffnen über `@vereinos/ui/lib/printout` (gemeinsam mit `web/beitraege`).

Entwicklung der Oberfläche: Modul auf `127.0.0.1:8080` starten (oder `VOS_SPENDEN_DEV_SERVER`), dann `cd web && pnpm --filter @vereinos/spenden dev` (Vite auf Port 5177, `/api`, `/login`, `/callback` und `/logout` gehen ans Modul). Browserprüfung: `./scripts/browsercheck --module spenden` (Abläufe unter `web/e2e/flows/spenden/`).

## Einrichtung

`provides.setup` im Manifest: `{"path": "/setup", "right": "spenden.einrichten"}`. Der Kern zeigt damit eine Karte mit dem Stand; der Assistent ist eine eigene Seite, denn `/settings` bleibt für spätere Änderungen und für Leser (nur `spenden.lesen`) wie sie ist. `GET /vos/setup` (Aufruf-Token, ohne `subject`, sonst `405` mit `Allow: GET`) liefert `{"contract":"vos-setup.v1","module":"spenden","state","steps":{"done","total":4}}`, ohne Texte und URL. `state` ist `open` (ohne Zeile in `setup`), `later`, `dismissed` oder `done` – für den ganzen Verein, ohne Konto (Migration 0006). Der Fortschritt kommt aus den Daten, ohne Aufruf beim Kern:

1. **Vereinsdaten** (`club`): `club_name`, `club_address`, `tax_office` und `tax_number` gesetzt.
2. **Mitgliedsbeitrag** (`fee`): `fee_clause` beantwortet.
3. **Sicherung** (`backup`): `backup_confirmed_at` gesetzt.
4. **Bescheid** (`exemption`): Stand nicht `missing` und nicht `expired`, heute in Europe/Berlin.

Die Seite `/setup?step=n` nutzt `SetupWizard` aus `@vereinos/ui` mit „Später“ und „Jetzt nicht“ auf jedem Schritt und die Teile von `/settings`: Schritt 1 das Formular der Vereinsdaten („Weiter“ speichert über `PUT /api/settings` mit allen Feldern), Schritt 2 die Frage `fee_clause` (ohne Antwort geht es weiter, der Schritt bleibt offen), Schritt 3 das Häkchen der Sicherung, Schritt 4 die Bescheide mit „Bescheid eintragen“ (ohne Löschen) und dem Haftungshinweis R14, Schritt 5 die Zusammenfassung mit Sprung zu jedem Schritt. „Fertig“ geht auch mit offenen Schritten; die Seite Zuwendungen nennt dann, was fehlt. Menüeintrag „Einrichtung“ und der Knopf „Einrichtungs-Assistent“ auf `/settings` erscheinen nur mit `spenden.einrichten`; der Hinweis „Einrichtung unvollständig“ führt dann zum Assistenten, sonst zu den Einstellungen.

## Rechte

| Recht | Darf | Rollenvorschlag |
| --- | --- | --- |
| `spenden.lesen` | Einstellungen, Bescheide, Spender (Anschrift nur Postleitzahl und Ort), Zuwendungen, Bestätigungen und vereinfachte Nachweise (ohne Inhalt) und die Nummernliste ansehen | Kassenwart, Vorstand, `spenden-lesen` |
| `spenden.verwalten` | Spender und Zuwendungen erfassen und importieren, Stornos, Mitgliederliste | Kassenwart |
| `spenden.bestaetigen` | volle Anschrift externer Spender; Bestätigungen und vereinfachte Nachweise in der Vorschau sehen, ausstellen, drucken und widerrufen, Massenlauf; Nummern nach einer Wiederherstellung bestätigen | Kassenwart |
| `spenden.einrichten` | Vereinsdaten speichern, Bescheide eintragen und löschen, Sicherung bestätigen, Einrichtungs-Assistent | Kassenwart, Vorstand |

Alle setzen `spenden.lesen` voraus. Die Rechte kommen nur aus dem ID-Token des Kerns; Gast-Rechte gibt es nicht.

## API

JSON, Fehler als `{"error":"<code>"}`, Body höchstens 64 KiB, beim Import 1,5 MiB (`413 too_large`), schreibende Anfragen nur mit dem `Origin` des Moduls (`403`). Ohne Sitzung `401`, ohne Recht `403`.

- `GET /api/settings` (`spenden.lesen`): `club_name`, `club_address` (`street`, `postcode`, `city`), `tax_office`, `tax_number`, `signer_name`, `notify_role` (Vorgabe `vorstand`), `updated_at`; `fee_clause` (`true`/`false`, `null` = nicht beantwortet), `backup_confirmed_at`; dazu `key_state` (`ok`, `key_unavailable`, `key_changed`), `restore_pending` (die Daten wurden nach der letzten Bestätigung aus einem Backup zurückgespielt; bestätigt mit `POST /api/receipts/restore-ack`), `restored_at` (Zeit der Restore-Markierung, sonst `null`) und `next_numbers` (je Jahr mit Bestätigungen oder Untergrenzen die nächste laufende Nummer, `{"2026": 15}`). Ungespeicherte Felder sind `null`.
- `PUT /api/settings` (`spenden.einrichten`): Pflicht sind `club_name` (1–200 Zeichen), `club_address` (je 1–100) und `tax_office` (1–100); frei `tax_number` (1–30), `signer_name` (1–100), `notify_role` (Kennung einer Rolle, `null` = `vorstand`) und `fee_clause` (bool: der Satz „kein Mitgliedsbeitrag“ steht auf den Bestätigungen; fehlt er im PUT, ist er wieder unbeantwortet). Texte werden getrimmt; Steuer- und Formatzeichen (etwa Bidi-Steuerzeichen) und unbekannte Felder ergeben `400 invalid`. Eine `notify_role` prüft das Modul gegen das Rollenverzeichnis des Kerns: unbekannt `422 unknown_role`, Kern nicht erreichbar `503 core_unavailable`. Jede Änderung schreibt `SETTINGS_CHANGED` ins Prüfprotokoll.
- `POST /api/settings/backup-confirmed` (`spenden.einrichten`): `{"confirm": true}` (sonst `400 unconfirmed`) setzt `backup_confirmed_at` und schreibt `SETTINGS_CHANGED` mit `BACKUP_CONFIRMED`. Antwort wie `GET /api/settings`.
- `GET /api/exemptions` (`spenden.lesen`): alle Bescheide, neueste zuerst: `id`, `kind` (`FREISTELLUNG`, `ANLAGE_KST`, `FESTSTELLUNG_60A`), `office`, `issued_on`, `period_to` (letzter Veranlagungszeitraum, ein Jahr), `purposes`, `created_at`.
- `POST /api/exemptions` (`spenden.einrichten`): `kind`, `office` (1–100), `issued_on` (nicht in der Zukunft, Tag in Europe/Berlin), `period_to` (frei, nicht nach dem Jahr von `issued_on`), `purposes` (1–20 Texte, je 1–200 Zeichen); sonst `400 invalid`. Antwort `201` mit dem Bescheid.
- `DELETE /api/exemptions/{id}` (`spenden.einrichten`): für Erfassungsfehler; `204`, unbekannt `404`, `409 in_use`, wenn eine Bestätigung den Bescheid nutzt.
- `GET /api/setup` (`spenden.einrichten`): `{"state", "steps": {"club", "fee", "backup", "exemption"}}`, Bedeutung unter [Einrichtung](#einrichtung). `PUT /api/setup` (`spenden.einrichten`): `{"state"}` mit `later`, `dismissed` oder `done`; `open`, andere Werte und weitere Felder `400 invalid`. Idempotent, ohne Eintrag im Prüfprotokoll; Antwort wie `GET`.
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
- `GET /api/donations?year=&donor_id=` (`spenden.lesen`): Zuwendungen und Stornozeilen nach Eingangstag: `id`, `donor_id`, `kind`, `received_on`, `amount_cents`, `method`, `earmark`, `consideration`, `member_obligation`, `cancels_id`, `cancel_reason`, `cancelled`, `receiptable`, `notice`, `source`, `import_id`, `created_at`, `retain_until` und `covered` (berechnet: `{"kind": "receipt", "id", "number"}` bei einer gültigen Bestätigung, `{"kind": "proof", "id"}` bei einem vereinfachten Nachweis, sonst `null`; nach einem Widerruf wieder `null`). `year` vierstellig, sonst `400 invalid`.
- `POST /api/donations` (`spenden.verwalten`): `donor_id`, `received_on` (nicht in der Zukunft, Europe/Berlin; Jahr ≥ heute − 8), `amount_cents` (1–999 999 999), `method` (`TRANSFER`, `DEBIT`, `CASH`, `OTHER`, ab S2b `BANK_DEPOSIT` = Bareinzahlung des Spenders bei der Bank auf das Vereinskonto; Migrationen von spenden vor der ersten Veröffentlichung angepasst: der CHECK steht direkt in `0002_donors_donations.sql`), `earmark` (frei, 1–100), `consideration`, `member_obligation` (siehe „Fragen R11“). Antwort `201` mit `receiptable` und `notice` (`null`, `sponsoring`, `member_obligation`). Unbekannter Spender `404`, gesperrt `409 donor_blocked`.
- `POST /api/donations/{id}/cancel` (`spenden.verwalten`): `{"reason": "ENTRY_ERROR" | "RETURNED" | "OTHER"}`. Antwort `201` mit der Stornozeile (negierter Betrag, Eingangstag und Frist des Originals, `cancels_id`). Danach ist das Original `cancelled` und nicht mehr `receiptable`. Schon storniert `409 already_cancelled`, Storno eines Stornos `409 is_cancellation`, in einer gültigen Bestätigung `409 donation_receipted`, mit vereinfachtem Nachweis `409 already_proven` (einen Nachweis zurücknehmen geht nicht; die Datenbank verhindert die Stornozeile zusätzlich per Trigger). Zuwendungen werden nie geändert; eine Korrektur ist Storno plus neue Erfassung.

`receiptable` ist berechnet: Geld, nicht storniert, keine Gegenleistung und keine Pflichtzahlung. Externe anlegen, ändern oder ihre Anschrift zeigen geht nur mit Datenschlüssel `ok`, sonst `503 key_unavailable` bzw. `409 key_changed`.

Fehlercodes dieser Routen: `400 invalid`, `400 question_unanswered`, `404 not_found`, `409 donor_blocked`, `409 is_member`, `409 in_use`, `409 already_cancelled`, `409 is_cancellation`, `409 donation_receipted`, `409 key_changed`, `422 unknown_member`, `503 core_unavailable`, `503 key_unavailable`.

### Zuwendungsbestätigungen (S2a, S2b)

Einzelbestätigung über eine Geldzuwendung nach dem amtlichen Muster (BMF 07.11.2013), immer Deutsch. Die Seite ist HTML für den Druck (A4, PDF über den Browser), mit eingebettetem CSS, dessen Hash in der CSP steht (`default-src 'none'; style-src 'sha256-…'`), ohne Skript. Wortlaut und Reihenfolge: Prüfpunkte R8/R14 im [Verarbeitungsverzeichnis](../../docs/datenschutz/spenden.md#prüfpunkte-r8r14), Golden-Files in `internal/printout/testdata`. Zwecke eines Bescheids so eintragen, wie sie nach „Förderung“ stehen („des Sports“), das Finanzamt des Bescheids ohne das Wort „Finanzamt“ („Chemnitz-Süd“); die Steuernummer kommt aus `tax_number`.

- `POST /api/receipts/preview` (`spenden.bestaetigen`): `{"donation_id", "recipient"?}`. Antwort `200` `text/html`: dieselbe Seite ohne Nummer, Fußzeile „Vorschau – keine Zuwendungsbestätigung“. Speichert keine Bestätigung und vergibt keine Nummer. Zeigt sie die volle Anschrift eines Externen (`DONOR`), schreibt sie `ADDRESS_SHOWN` für den Spender, wie `GET /api/donors/{id}/address`; fragt sie den Kern nach der Anschrift eines Mitglieds, `ADDRESS_READ_CORE`; sonst schreibt sie nichts ins Prüfprotokoll. Es gelten dieselben Sperren wie beim Ausstellen, ohne `confirm` und `liability_ack`. Mit `replaces_id` trägt sie schon den Ersatzvermerk.
- `POST /api/receipts` (`spenden.bestaetigen`): `{"donation_id", "recipient"?, "confirm": true, "liability_ack": true, "replaces_id"?}`. Antwort `201` `text/html` mit Fußzeile „Nr. 2026-0007 · Prüfwert 1a2b3c4d5e6f“ (die ersten 12 Zeichen von `html_sha256`), `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, CSP, Header `X-Receipt-Id`, `X-Receipt-Number`, `X-Address-Source` (`MANUAL`, `DONOR`, `CORE`) und, wenn es Hinweise gibt, `X-Receipt-Hints` (kommagetrennt, etwa `address_ignored`). Die Seite zählt als gedruckt (`receipt_prints`); jede weitere Ausgabe über `POST /api/receipts/print` ist eine Zweitschrift. Schreibt `RECEIPT_ISSUED`. Scheitert die Seite, wird nichts gespeichert.
- `GET /api/receipts?year=&donor_id=` (`spenden.lesen`): `id`, `number`, `kind`, `donor_id`, `total_cents`, `issued_on`, `state`, `address_source`, `sha256_prefix` (12 Zeichen), `replaces_id` (die widerrufene Bestätigung, die sie ersetzt) und `replaced_by` (die Bestätigung, die sie ersetzt hat), sonst je `null`, nach Jahr und Nummer. Ohne Inhalt, Namen und Anschrift.
- `POST /api/receipts/restore-ack` (`spenden.bestaetigen`): `{"restored_at", "next_numbers": {"2026": 15, …}, "confirm": true}`. `restored_at` ist `restored_at` aus `GET /api/settings` (die Markierung jetzt); anzugeben sind genau die Jahre vom Jahr der Markierung (Europe/Berlin) bis heute, je die höchste Nummer auf Papier plus eins, mindestens die nächste freie Nummer der Datenbank. Sonst `400 invalid`, ohne `confirm` `400 unconfirmed`; wartet keine Wiederherstellung auf Bestätigung (schon bestätigt), `409 restore_not_pending`. Schreibt je Jahr eine Zeile in `number_floors` (alter und neuer Stand), `restore_ack` und `RESTORE_ACK`. Antwort wie `GET /api/settings`.

**Empfänger:** Externe: Name aus dem Spender, Anschrift aus seiner verschlüsselten Anschrift (`address_source` `DONOR`); ein mitgesendetes `recipient` ist `400 invalid`, fehlt die Anschrift, `409 address_missing`. Mitglieder: Vor- und Familienname aus dem Register des Kerns (Kern weg `503 core_unavailable`, nicht im Register `422 unknown_member`); die Anschrift fragt das Modul beim Kern ab (K-A, `POST /api/v1/module/addresses`, Vertrag `vos-address.v1`, Recht `core.register.address`). Liefert der Kern `ok`, gilt sie (`CORE`); ein mitgesendetes `recipient` wird dann nicht verwendet, die Antwort meldet `address_ignored`. Sonst – `unavailable`, `403` (Recht fehlt oder keine Zustimmung) oder Kern nicht erreichbar – gilt die Anschrift von Hand `recipient {street, postcode, city, country}` (Prüfung wie bei der Spender-Anschrift, `MANUAL`); ohne sie `409 address_missing`. Jeder Abruf beim Kern schreibt `ADDRESS_READ_CORE` mit der Anzahl der abgefragten Mitglieder als Detail, ohne Pseudonyme oder Anschriften. Die Anschrift eines Mitglieds wird **nur** im verschlüsselten Doppel gespeichert, nicht am Spender, und nicht zwischengespeichert – auch nicht zwischen Vorschau und Ausstellen (E5).

**Sperren beim Ausstellen** in dieser Reihenfolge: `403` ohne Recht → `400 invalid` / `400 unconfirmed` → `409 restore_unconfirmed` → `503 key_unavailable` / `409 key_changed` → `409 backup_unconfirmed` → `409 settings_incomplete` → `409 exemption_expired` → `409 exemption_incomplete` → `404 not_found` → `409 donor_blocked` → `409 not_receiptable` → `409 donation_receipted` → `409 already_proven` → `409 replace_invalid` / `409 already_replaced`; danach die Empfänger-Codes oben. Erfassen von Spendern und Zuwendungen bleibt bei allen Sperren möglich.

**Nummer, Doppel, Kette:** alles in einer Transaktion. Jahr ist der Ausstellungstag in Europe/Berlin, Nummer `JJJJ-NNNN` mit `seq = max(MAX(seq)+1, MAX(floor))`. Das Doppel ist die Seite ohne Fußzeile, verschlüsselt (HKDF-Zweck `spenden receipt enc v1`, zusätzliche Daten `receipts.html:<id>`; Name und Anschrift zusätzlich als `recipient_enc` mit `receipts.recipient:<id>`). `html_sha256` ist der SHA-256 über den Klartext; ab S2b trägt jede Seite im Kopf eine zufällige Nonce (`<meta name="vos-nonce">`, 128 Bit), damit der Prüfwert keine Vermutung über Name und Anschrift bestätigt; `prev_sha256` der der vorigen Bestätigung des Jahres, bei der ersten der SHA-256 von `vereinos spenden receipt chain v1 <JJJJ>`. Frist: 31.12. des Ausstellungsjahres + 10 Jahre; die Zuwendung und der Spender behalten ihre Daten mindestens so lange. Die Datenbank erlaubt an einer Bestätigung nur den Widerruf (`ISSUED` → `REVOKED` mit Grund, S2b), das Leeren von `issued_by_sub` und eine längere Frist; an Zuordnungen nur `active` 1 → 0; Löschen erst nach der Frist. `store.VerifyChain(jahr)` meldet `complete` oder `broken` mit der Nummer der Bruchstelle: Verkettung, Lücken (außer erklärt durch `number_floors`), Bestätigungen mit Eintrag im Prüfprotokoll, die fehlen, und mit Schlüssel `ok` der Hash jedes Doppels.

**Grenzen:** Die Restore-Sperre beruht auf der Markierung des Supervisors; VM- oder Volume-Schnappschüsse, die an ihm vorbei zurückgespielt werden, erkennt sie nicht (wie in `beitraege`). Nach so einem Rückspielen vergibt das Modul Nummern erneut – Nummern auf Papier gegen `GET /api/receipts` prüfen. Eine direkt in der Datei gelöschte letzte Bestätigung fällt auf, solange ihr `RECEIPT_ISSUED` im Prüfprotokoll steht (2 Jahre) oder die Nummer auf Papier vorliegt.

**Sammelbestätigung (S2b)** nach dem Muster „Sammelbestätigung über Geldzuwendungen“ (Prüfpunkt R9, Golden-Files `collective-*.html`): alle bestätigungsfähigen Geldzuwendungen eines Spenders und Jahres (`MONEY`, nicht storniert, ohne Gegenleistung oder Pflichtzahlung, ohne gültige Bestätigung, ohne vereinfachten Nachweis, Eingang im Jahr). Gesamtbetrag in Ziffern und Worten, als Zeitraum das Kalenderjahr („01.01.JJJJ – 31.12.JJJJ“, Entscheidung R9-a), Anlage mit einer Zeile je Zuwendung nach Datum (Verzicht immer „nein“; Aufwandsspenden und Sachspenden kommen mit S6/S3) und der Gesamtsumme.

- `POST /api/receipts/collective/preview` (`spenden.bestaetigen`): `{"donor_id", "year", "recipient"?, "replaces_id"?}`, sonst wie `POST /api/receipts/preview`.
- `POST /api/receipts/collective` (`spenden.bestaetigen`): `{…, "confirm": true, "liability_ack": true}`, Antwort wie `POST /api/receipts` (`kind` `COLLECTIVE`, auch bei nur einer Zuwendung). Nichts offen: `409 nothing_to_receipt`.

**Massenlauf (S2b):**

- `POST /api/receipts/runs/preview` (`spenden.bestaetigen`): `{"year"}`. Antwort `200` JSON: `donors`, `donations`, `total_cents` (alle Spender mit offenen Zuwendungen), `ready[]` (`donor_id`, `kind`: `SINGLE_MONEY` bei genau einer Zuwendung, sonst `COLLECTIVE`, `address_source`), `missing[]` (Nachtragsliste: `donor_id` und `name`, **keine Anschrift**) und `skipped[]` (`donor_id`, `code`: `donor_blocked`, `unknown_member`). Speichert nichts außer `ADDRESS_READ_CORE`. Sperren wie beim Ausstellen bis `409 exemption_incomplete`.
- `POST /api/receipts/runs` (`spenden.bestaetigen`): `{"year", "confirm": true, "liability_ack": true, "manual": {"<donor_id>": {street, postcode, city, country}}}`. Höchstens 500 ausgestellte Spender je Aufruf: Das Modul prüft die Spender nach `donor_id` in Blöcken zu 100 und hört auf, wenn 500 ausstellbar sind; Spender ohne Anschrift stehen in `skipped` und verdrängen spätere nicht. `remaining` nennt die nicht geprüften. Bricht der Client ab, bleibt Ausgestelltes erhalten; ein zweiter Lauf holt den Rest nach. Je Spender eine eigene Transaktion über `IssueReceipt`, die die offenen Zuwendungen erst dort liest. Antwort `200` JSON: `issued[]` (`id`, `number`, `donor_id`, `kind`, nach Nummer), `skipped[]` (`donor_id`, `code`: `address_missing`, `donor_blocked`, `unknown_member`, `nothing_to_receipt`, …), `warnings[]` (`address_ignored`), `remaining`, und `stopped` mit dem Code, falls ein Fehler außerhalb eines Spenders (etwa `busy`) den Lauf anhielt. Ein zweiter Lauf stellt nur noch aus, was offen ist. Die Seiten zählen noch nicht als gedruckt; das Original kommt mit dem ersten Druck. Im Log stehen nur Anzahlen und Laufzeit.

**Druck und Zweitschrift (S2b):** `POST /api/receipts/print` (`spenden.bestaetigen`): `{"ids": [1–50], "confirm": true}`. Antwort `200` `text/html`: eine ID ist die gespeicherte Seite unverändert plus Fußzeile (das HTML vor `<footer>` passt zu `html_sha256`), mehrere stehen je ab `<body>` auf einer Seite mit Seitenumbruch dazwischen. Hat eine Bestätigung noch keine Zeile in `receipt_prints`, trägt sie die Fußzeile des Originals, sonst „Zweitschrift · Nr. … · Prüfwert …“. Schreibt je Bestätigung eine Zeile in `receipt_prints` und `RECEIPT_PRINTED` bzw. `RECEIPT_REPRINTED`. Widerrufene: `409 revoked` (dann wird nichts geschrieben); mehr als 50 oder doppelte IDs `400 invalid`. Geht auch bei Restore-Sperre.

**Widerruf und Ersatz (S2b):** `POST /api/receipts/{id}/revoke` (`spenden.bestaetigen`): `{"reason" (1–200 Zeichen), "confirm": true}`. Setzt `REVOKED` mit Grund, die Zuordnungen auf `active = 0` und schreibt `RECEIPT_REVOKED`; die Nummer bleibt, die Zuwendungen lassen sich erneut bestätigen, nachweisen oder stornieren. Antwort `200` `{"receipt", "hints": ["reclaim_original"]}`; ohne Grund `400 invalid`, zweimal `409 already_revoked`, bei Restore-Sperre `409 restore_unconfirmed`. Der Grund steht nur in der Datenbank, nicht in Antworten, Nummernliste oder Prüfprotokoll. Eine neue Einzel- oder Sammelbestätigung mit `replaces_id` ersetzt eine widerrufene desselben Spenders (sonst `409 replace_invalid`, schon ersetzt `409 already_replaced`) und trägt am Ende den Vermerk „Diese Bestätigung ersetzt die Bestätigung Nr. … vom …, die hiermit ungültig ist.“

**Vereinfachter Nachweis (S2b):** Beleg nach § 50 Abs. 4 Satz 1 Nr. 2 Buchstabe b EStDV für eine Zuwendung bis 300 € (`SimpleProofLimitCents = 30000`, je Zuwendung) per Überweisung, Lastschrift oder Bareinzahlung bei der Bank (`BANK_DEPOSIT`; Bargeld an die Vereinskasse nicht), Golden-File `simple-proof.html` (Prüfpunkt R9-d). Er nennt den Namen des Spenders, keine Anschrift, und keine Nummer.

- `POST /api/simple-proofs/preview` (`spenden.bestaetigen`): `{"donation_id"}`, Seite mit Vorschau-Fußzeile, speichert nichts.
- `POST /api/simple-proofs` (`spenden.bestaetigen`): `{"donation_id", "confirm": true}`. Antwort `201` `text/html` mit Fußzeile „Prüfwert …“ und `X-Proof-Id`. Schreibt `SIMPLE_PROOF_ISSUED`, verlängert die Frist der Zuwendung.
- `POST /api/simple-proofs/{id}/print` (`spenden.bestaetigen`): `{"confirm": true}`, Seite mit Fußzeile „Zweitschrift · Prüfwert …“, schreibt `SIMPLE_PROOF_REPRINTED`.
- `GET /api/simple-proofs?year=` (`spenden.lesen`): `id`, `donation_id`, `donor_id`, `issued_on`, `sha256_prefix`, ausgestellt im Jahr; ohne Inhalt.

Sperren: wie beim Ausstellen bis `404 not_found` → `409 donor_blocked` → `409 method_not_allowed` (nicht `TRANSFER`/`DEBIT`/`BANK_DEPOSIT`) → `409 over_limit` → `409 not_receiptable` → `409 donation_receipted` → `409 already_proven`. Nachweis und gültige Bestätigung schließen sich aus, geprüft in derselben Transaktion und durch Trigger der Datenbank: Eine Bestätigung über eine nachgewiesene Zuwendung ist `409 already_proven`. Nach einem Widerruf ist ein Nachweis möglich.

**Nummernliste (S2b):** `GET /api/receipts/numbers?year=` und `GET /api/receipts/numbers/print?year=` (`spenden.lesen`): `chain` aus `VerifyChain` (`state`, `broken_at`, `copies_checked`) und `rows[]`, je eine Bestätigung (`number`, `issued_on`, `kind`, `state`, `total_cents`, `replaces`, `replaced_by`) oder eine Lücke (`from`, `to`, `explained`, `next`, `set_at`; gedruckt „Lücke nach Wiederherstellung (nächste Nummer ab …, gesetzt am …)“ oder „Lücke ohne Erklärung“). Ohne Namen, Anschriften und Widerrufsgrund. Geht auch bei Restore-Sperre.

**Codes** (Quelle für die Texte der Oberfläche in S4b; `web/spenden/src/i18n.test.tsx` vergleicht sie wörtlich):

| Code | Text (de / en) |
| --- | --- |
| `unconfirmed` | Bitte bestätigen und den Hinweis zur Haftung abhaken. / Please confirm and tick the notice on liability. |
| `restore_unconfirmed` | Die Daten wurden aus einem Backup wiederhergestellt. Bitte zuerst die höchsten Nummern auf Papier je Jahr eintragen. / The data were restored from a backup. Please first enter the highest numbers on paper for each year. |
| `key_unavailable` | Der Schlüssel dieser VereinOS-Installation fehlt – Bestätigungen sind gesperrt. Bitte die Administration fragen. / The key of this VereinOS installation is missing – receipts are locked. Please ask the administrators. |
| `key_changed` | Der Schlüssel dieser VereinOS-Installation hat sich geändert – Bestätigungen sind gesperrt. Bitte die Administration fragen; sie muss die alte Schlüsseldatei zurückholen. / The key of this VereinOS installation has changed – receipts are locked. Please ask the administrators; they need to bring back the old key file. |
| `backup_unconfirmed` | Bitte zuerst bestätigen, dass die Sicherung von VereinOS samt Schlüsseldatei eingerichtet ist. / Please first confirm that the backup of VereinOS including the key file is set up. |
| `settings_incomplete` | Vereinsdaten unvollständig: Name, Anschrift, Finanzamt, Steuernummer und die Frage zum Mitgliedsbeitrag ausfüllen. / Club data incomplete: fill in name, address, tax office, tax number and the question on membership fees. |
| `exemption_expired` | Kein gültiger Bescheid – bis ein neuer eingetragen ist, gibt es keine Bestätigungen. / No valid notice – no receipts until a new one is entered. |
| `exemption_incomplete` | Beim Bescheid fehlt der letzte Veranlagungszeitraum (das letzte Jahr, für das das Finanzamt den Verein geprüft hat). / The notice lacks the last assessment period (the last year for which the tax office checked the club). |
| `not_found` | Zuwendung nicht gefunden. / Donation not found. |
| `donor_blocked` | Der Spender ist gesperrt (Mitglied gelöscht). / The donor is blocked (member erased). |
| `not_receiptable` | Für diese Zuwendung gibt es keine Bestätigung (storniert, Gegenleistung oder Pflichtzahlung). / This donation gets no receipt (cancelled, something in return or an obligatory payment). |
| `donation_receipted` | Für diese Zuwendung gibt es schon eine gültige Bestätigung. / This donation already has a valid receipt. |
| `address_missing` | Anschrift fehlt – bitte eintragen. / Address missing – please enter it. |
| `restore_not_pending` | Diese Wiederherstellung ist schon bestätigt. / This restore is confirmed already. |
| `nothing_to_receipt` | Für diesen Spender gibt es in dem Jahr nichts mehr zu bestätigen. / There is nothing left to receipt for this donor in that year. |
| `already_proven` | Für diese Zuwendung gibt es schon einen vereinfachten Nachweis; sie lässt sich weder bestätigen noch stornieren. / This donation already has a simplified proof; it can be neither receipted nor cancelled. |
| `replace_invalid` | Ersetzt werden kann nur eine widerrufene Bestätigung desselben Spenders. / Only a revoked receipt of the same donor can be replaced. |
| `already_replaced` | Diese Bestätigung ist schon ersetzt. / This receipt has been replaced already. |
| `already_revoked` | Diese Bestätigung ist schon widerrufen. / This receipt is revoked already. |
| `revoked` | Eine widerrufene Bestätigung wird nicht mehr gedruckt. / A revoked receipt is not printed any more. |
| `method_not_allowed` | Den vereinfachten Nachweis gibt es nur bei Überweisung, Lastschrift oder Bareinzahlung bei der Bank. / The simplified proof is only for transfers, direct debits and cash paid in at a bank. |
| `too_many_donations` | Die Bestätigung wird zu lang (mehrere hundert Zuwendungen) – bitte auf mehrere Bestätigungen aufteilen. / The receipt would be too long (several hundred donations) – please split it into several receipts. |
| `over_limit` | Den vereinfachten Nachweis gibt es nur bis 300 € je Zuwendung. / The simplified proof is only for up to 300 € per donation. |
| `copy_mismatch` | Das Doppel passt nicht zu seinem Prüfwert – bitte die Administration fragen. / The copy does not match its check value – please ask the administrators. |
| `unknown_member` | Das Mitglied steht nicht mehr im Mitgliederverzeichnis. / The member is no longer in the register. |
| `core_unavailable` | Der Kern antwortet gerade nicht – bitte gleich noch einmal. / The core is not answering – please try again shortly. |
| `invalid` | Ungültige Angabe. / Invalid value. |
| `busy` | Die Datenbank ist gerade belegt – bitte gleich noch einmal. / The database is busy – please try again shortly. |

**Hinweise** (`X-Receipt-Hints`, `hints`, `warnings`):

| Hinweis | Text (de / en) |
| --- | --- |
| `address_ignored` | Die Anschrift ist im Verein schon hinterlegt; die von dir eingegebene wurde nicht verwendet. / The club already has the address on file; the one you entered was not used. |
| `reclaim_original` | Bitte das Original der widerrufenen Bestätigung vom Spender zurückfordern. / Please ask the donor to return the original of the revoked receipt. |

**Texte der Oberfläche (S4b):**

- Haftungshinweis R14, als Pflicht-Häkchen `liability_ack` vor jedem Ausstellen, davor in der Oberfläche ein Satz in Alltagssprache (`issue.liabilityPlain`, Review ux-1), dann wörtlich: „Wer vorsätzlich oder grob fahrlässig eine unrichtige Bestätigung ausstellt oder Zuwendungen zweckwidrig verwendet, haftet für die entgangene Steuer (§ 10b Abs. 4 EStG, pauschal 30 % der Zuwendung).“ / „Anyone who intentionally or through gross negligence issues an incorrect receipt or uses donations for other purposes is liable for the tax lost (§ 10b(4) EStG, a flat 30 % of the donation).“
- Häkchen in der Einrichtung (`POST /api/settings/backup-confirmed`): „Die Sicherung von VereinOS (samt Schlüsseldatei) ist eingerichtet“ / „The backup of VereinOS (with the key file) is set up“, mit dem Hinweis, dass ohne die Schlüsseldatei die Doppel verloren sind und im Zweifel die Administration hilft (S4a; seit S4b-iii ohne „Kern“ und ohne den Fachbegriff `core.key`, den nur dieser Abschnitt „Datenschlüssel“ nennt).
- Restore-Dialog (`POST /api/receipts/restore-ack`), je Jahr ein Feld: „Höchste Nummer auf Papier je Jahr“ / „Highest number on paper per year“; das Modul schickt diesen Wert plus eins als `next_numbers`.
- Frage `fee_clause`: „Soll auf den Bestätigungen stehen, dass es sich nicht um einen Mitgliedsbeitrag handelt?“ / „Should the receipts state that the donation is not a membership fee?“

### Schnittstelle

`store.PrepareReceipt(ctx, kind, donorID, donationIDs)` und `store.PrepareCollective(ctx, donorID, year)` prüfen alle Sperren außer Restore und Schlüssel (`donorID` leer = Spender der Zuwendungen). `store.IssueReceipt(ctx, IssueInput{Kind, DonorID, DonationIDs, Year, Recipient, Source, ReplacesID, Printed}, render, sub)` prüft in einer Transaktion alles erneut und vergibt Nummer, rendert über `render(Numbered)` (mit `ReplacesNumber`, `ReplacesIssuedOn` und `Nonce`), verschlüsselt, verkettet, schreibt Zuordnungen, Fristen, bei `Printed` die Zeile in `receipt_prints` und `RECEIPT_ISSUED`. Ohne `DonationIDs` nimmt es die offenen Zuwendungen von `DonorID` in `Year`; `Kind` leer wählt dann Einzel- oder Sammelbestätigung. `store.RevokeReceipt`, `store.PrintReceipts`, `store.Numbers`, `store.RunDonors`, `store.PrepareProof`, `store.IssueProof`, `store.ReprintProof`, `store.SimpleProofs`, `store.OpenReceipt`, `store.Receipts`, `store.VerifyChain`, `store.RestoreLocked`, `store.AckRestore`. `printout.MoneyReceipt`, `printout.CollectiveReceipt`, `printout.SimpleProof`, `printout.Sheets`, `printout.Numbers`, `printout.Footer`/`FooterLine(number, sha256, Original|Preview|Duplicate)` (ohne Nummer beim Nachweis), `words.Euro(cents)`. `coredir.Addresses(ctx, pseudonyms)` fragt in Blöcken zu höchstens 100 (`ErrForbidden` bei `403`, sonst `ErrUnavailable`). In `internal/api` ist `recipientFor(ctx, donor, manual, sub)` die einzige Stelle für Name und Anschrift einer einzelnen Bestätigung; der Lauf nutzt dieselbe Regel für alle Spender auf einmal.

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

**Spalten** (Kopfzeile de oder en, Groß- und Kleinschreibung egal; Reihenfolge frei; eine eigene Zuordnung von Spalten gibt es nicht, sie ist für später vorgemerkt):

| Spalte (de / en) | Pflicht | Format |
| --- | --- | --- |
| `Mitgliedsnummer` / `member_number` | – | Mitgliedsnummer aus dem Register des Kerns; gesetzt heißt Mitglied, Name und Anschrift der Zeile werden dann ignoriert |
| `Name` / `name` | bei Externen | 1–100 Zeichen |
| `Straße` / `street`, `PLZ` / `postcode`, `Ort` / `city` | – | alle drei oder keine; Straße und Ort je bis 100, PLZ bis 10 Zeichen |
| `Land` / `country` | – | ISO 3166-1 alpha-2 (`AT`), leer = DE |
| `Datum` / `date` | ja | `TT.MM.JJJJ`, `T.M.JJJJ` oder `JJJJ-MM-TT`; nicht in der Zukunft, Jahr ≥ heute − 8 |
| `Betrag` / `amount` | ja | `1.234,56`, `1234,56`, `1234.56`, `1,234.56`, `50`, wahlweise mit `€`/`EUR`; ein einzelnes Komma ist immer das Dezimalzeichen; 0,01 bis 9 999 999,99 |
| `Zahlart` / `method` | ja | `Überweisung`/`transfer`, `Lastschrift`/`debit`, `bar`/`cash`, `sonstige`/`other`, `Bareinzahlung`/`bank deposit` |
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

Ohne Inhalte: `EXEMPTION_CHANGED` (`CREATED`, `DELETED`), `SETTINGS_CHANGED` (`CREATED`, `CHANGED`), `DONOR_CHANGED` (`CREATED`, `CHANGED`, `DELETED`, `BLOCKED`), `DONATION_CHANGED` (`CREATED`, `CANCELLED` mit der ID des Originals), `ADDRESS_SHOWN`, `DONATIONS_IMPORTED` (mit der Import-ID, ohne Detail), `RECEIPT_ISSUED` (mit der ID der Bestätigung und ihrer Art als Detail), `RESTORE_ACK` (Objekt `settings`; alter und neuer Stand stehen in `number_floors`), `SETTINGS_CHANGED` mit `BACKUP_CONFIRMED`; ab S2b `ADDRESS_READ_CORE` (Objekt `core`, Detail die Anzahl der abgefragten Mitglieder, je Anfrage an den Kern), `RECEIPT_PRINTED`, `RECEIPT_REPRINTED`, `RECEIPT_REVOKED` (Detail die Art, ohne Grund), `SIMPLE_PROOF_ISSUED`, `SIMPLE_PROOF_REPRINTED`. Seit Migration 0005 darf das Detail Ziffern enthalten.

### Schnittstelle zum Speichern

`store.AddDonations(ctx, []NewDonation, sub)` schreibt bis zu 5 000 Zeilen in einer Transaktion oder gar nichts; Zeilenfehler kommen als `*store.RowError` mit `Index` und `Field`. `DonorInput` nennt einen vorhandenen Spender (`ID`), ein Mitglied (`Member`, get-or-create; der Aufrufer prüft gegen das Register) oder einen neuen Externen (`External`; Zeilen mit gleichem `Group` teilen sich einen neuen Spender, abweichende Anschrift ergibt `ErrAddressConflict`). `store.ImportDonations(ctx, Import, []NewDonation, sub)` schreibt die Zeile in `imports`, die Zuwendungen (über `addDonationsTx`, mit `source = IMPORT` und `import_id`) und `DONATIONS_IMPORTED` in einer Transaktion. Das Lesen der CSV-Datei steht in `internal/importcsv` (reine Funktionen).

## Täglicher Lauf

Beim Start und dann alle 24 Stunden:

- Ist der Stand `expiring` oder `expired`, sendet das Modul `spenden.exemption` an die Rolle `notify_role` mit dem Schlüssel `spenden-exemption-<Zustand>-<valid_until>` (bei `expired` mit Wichtigkeit `high`), aber nur, wenn sich der Schlüssel vom zuletzt gesendeten (`notice_key`) unterscheidet. Erst nach `2xx` merkt es sich den Schlüssel; nach einem Fehler versucht es der nächste Lauf erneut, also nach 24 Stunden oder beim nächsten Start.
- Er löscht zuerst Bestätigungen mit `retain_until` vor heute samt ihren Zuordnungen und Druckzeilen (`receipt_prints`), abgelaufene Zeilen in `number_floors` und vereinfachte Nachweise mit `retain_until` vor heute, dann Zuwendungen mit `retain_until` vor heute (ein Original und sein Storno gemeinsam), danach Spender ohne Zuwendungen mit `retain_until` vor heute und Importe, auf die keine Zuwendung mehr verweist. „Heute“ ist der frühere Tag aus Europe/Berlin und der Uhr der Datenbank (UTC), nach der der Trigger gegen frühes Löschen zählt; so bricht der Trigger den Lauf nie ab.
- Er löscht Einträge im Prüfprotokoll, die älter als 2 Jahre sind (`internal/retention`).
- Im Log stehen nur Zustand, Statuscodes und Anzahlen.

## Datenschlüssel

`data_key: true`: Das Modul liest `VOS_DATA_KEY_FILE` ([Datenschlüssel](../../sdk/datenschluessel.md)) und schreibt beim ersten Start mit Schlüssel einen Prüfwert (`settings.key_check`, HKDF-Zweck `spenden key check v1`). Danach ist der Zustand `ok`, `key_unavailable` (keine gültige Datei) oder `key_changed` (anderer `core.key`). Der Name Externer liegt im Klartext (`ext_name`), ihre Anschrift ist JSON, verschlüsselt mit dem Zweck `spenden donor address enc v1` und den zusätzlichen Daten `donors.ext_address:<id>`; `match_hmac` ist HMAC (`spenden donor match v1`) über `NormalizeMatch(name, postcode)`. Beides geht nur mit `ok`. Die Doppel der Bestätigungen und ihre Empfänger sind mit dem Zweck `spenden receipt enc v1` verschlüsselt; Bestätigungen gehen nur mit `ok` (sonst `503 key_unavailable` bzw. `409 key_changed`). **Ohne `core.key` sind die Doppel verloren** – deshalb verlangt das Modul vor der ersten Bestätigung das Häkchen „Die Sicherung von VereinOS (samt Schlüsseldatei) ist eingerichtet“ – gemeint ist die Sicherung mit `core.key` –, und [docs/backup.md](../../docs/backup.md) nennt `spenden` ausdrücklich (E13). Das Paket dafür ist `sdk/vosdatakey`.

## Pflicht-Endpunkte

`/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records` (`vos-records.v2`) und das freiwillige `/vos/setup` (`vos-setup.v1`, siehe [Einrichtung](#einrichtung)) hinter dem Aufruf-Token des Kerns. Für ein Konto nennt die Auskunft die eingetragenen Bescheide (Kennung, Art, Datum), wann es die Vereinsdaten zuletzt gespeichert hat und seine Zeilen im Prüfprotokoll; die Löschung leert `created_by_sub` und `updated_by_sub`, das Prüfprotokoll bleibt bis zum Ende der Frist (`retained: ["audit"]`). Die Auskunft eines Kontos nennt zusätzlich IDs und Tage der erfassten Spender, Zuwendungen und Importe; die Löschung leert dort `created_by_sub`. Die Auskunft eines Kontos nennt außerdem die ausgestellten Bestätigungen und die nach einer Wiederherstellung festgelegten Nummern (`receipts_issued`, `number_floors_set`); die Löschung leert dort `issued_by_sub` und `set_by_sub`. Für ein Mitglied (`subject_kind=member`) nennt die Auskunft die Spender-Zeile, die Zuwendungen ohne das erfassende Konto und die Bestätigungen mit dem entschlüsselten Doppel (`receipts[].html`, ohne Datenschlüssel `null`). Die Löschung entfernt einen Spender ohne Zuwendungen; mit Zuwendungen wird er gesperrt (Art. 18 DSGVO) und bleibt mit ihnen bis zum Ende der Frist (`retained: ["donations","donors"]`, mit Bestätigungen zusätzlich `"receipts"`, mit vereinfachten Nachweisen `"simple_proofs"`; die Doppel bleiben bis zum Ende ihrer Frist). Die Auskunft eines Mitglieds nennt dazu die vereinfachten Nachweise mit entschlüsseltem Doppel (`simple_proofs[].html`), die eines Kontos die ausgestellten Nachweise (`simple_proofs_issued`); die Löschung eines Kontos leert dort `issued_by_sub`.

`core.register.address` (K-A) braucht das Modul für die Anschriften von Mitgliedern auf Bestätigungen; ohne das Recht oder ohne Zustimmung des Vereins antwortet der Kern `403`, und es gilt die Anschrift von Hand.

`core.register.read` braucht das Modul, um zu prüfen, ob ein Pseudonym zu einem Mitglied gehört, und um Namen und Mitgliedsnummer zur Auswahl anzuzeigen; der Import ordnet über die Mitgliedsnummer zu. Gespeichert wird nur das Pseudonym, die Namen liegen nur im Arbeitsspeicher.

## Betrieb

| Variable | Bedeutung |
| --- | --- |
| `SPENDEN_ADDR` | Adresse, Vorgabe `:8080` |
| `SPENDEN_DATA` | Ordner der Datenbank `spenden.db`, Vorgabe `/data` |
| `VOS_CORE_URL`, `VOS_MODULE_URL`, `VOS_OIDC_ISSUER`, `VOS_OIDC_CLIENT_ID`, `VOS_OIDC_CLIENT_SECRET_FILE` | Anmeldung und Rückweg zum Kern |
| `VOS_DATA_KEY_FILE`, `VOS_RESTORED_AT_FILE` | Datenschlüssel und Restore-Markierung des Supervisors |

Image: `docker build -f modules/spenden/Dockerfile -t vereinos-spenden .` (aus der Wurzel des Repositorys; `scratch`, Nutzer 65532, read-only, mit `LICENSE-3RD-PARTY` und `sbom.cdx.json`). Der Image-Test läuft mit `VOS_SPENDEN_IMAGE_TEST=1`.
