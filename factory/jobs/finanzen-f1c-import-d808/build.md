## Runde 1
Status: FERTIG
Commits: siehe „Endstand“ unten (Branch `factory/finanzen-f1c-import-d808`, auf main 7264f647 per Fast-Forward gemergt, dann 4 eigene Commits)
- 0a95a714 finanzen: read and map CSV cash books for the import (F1c, WIP)
- fbe58bdf finanzen: keep CRLF in the sample cash books
- 88e37996 finanzen: import old records from CSV with preview and commit (F1c, WIP)
- 0c7a6752 finanzen: document the import, store tests, version 2026.11.76 (F1c)

Geändert:
- `modules/finanzen/internal/importcsv/` (neu, reine Funktionen): `read.go` Lesen (BOM, UTF-8 sonst Windows-1252 per eigener 32-Zeichen-Tabelle, Trenner aus der Kopfzeile, Grenzen beim Lesen), `formats.go` Datum/Betrag/Text/Formelzeichen, `mapping.go` Zuordnung (`Mapping.Normalize`, `Apply`, Paarung der Umbuchungen); `testdata/` die drei Musterdateien unverändert (CRLF/cp1252).
- `.gitattributes`: Musterdateien `-text`, damit CRLF und Bytes erhalten bleiben.
- `modules/finanzen/internal/store/migrations/0031_imports.sql`: Tabelle `imports` (STRICT, `UNIQUE(year, file_sha256)`, Trigger gegen UPDATE, gegen DELETE vor `retain_until` oder mit verweisender Buchung, gegen INSERT in nicht offenes Jahr).
- `store/imports.go`: `Import` (eine Funktion für Vorschau und Übernahme, eine Immediate-Transaktion mit 20 s, Vorschau immer Rollback), `Imports`, `ImportsBy`; `store.go` Option `ImportTimeout` und Test-Haken; `audit.go` Aktion `IMPORT_DONE`; `purge.go` löscht `imports` nach Frist ohne verweisende Buchung; `subjects.go` Export `imports`.
- `api/imports.go`: drei Routen, Digest, Fehlerantworten; `api/server.go` Routen, `maxBody` je Route (1,5 MiB nur für die zwei POST), Store-Interface; `api/vos.go` `retained` nennt `imports`; `api/records.go` Einträge `imports` und `import_file`.
- `daily/daily.go`: Log-Zeile des Fristlaufs mit `imports`.
- Tests: `importcsv/importcsv_test.go`, `store/imports_test.go`, `api/imports_test.go`; angepasst nur die gemeinsamen Migrations-Hilfen `store/approvals_test.go` (`undoApprovals` + `DROP TABLE imports`) und `store/store_test.go` (32 statt 31 Tabellen) – wie bei jeder neuen Migration.
- Doku: `docs/finanzen-verfahren.md` Abschnitt 18 „Import Altbestand“ + Änderungsverzeichnis, `modules/finanzen/README.md` (API, Zuordnung, Codes als i18n-Quelle, Excel-Hinweis, Teilkassen-Tabelle, Prüfprotokoll, Pflicht-Endpunkte), `docs/datenschutz/finanzen.md` Zeilen `imports` und `import_file`; `module.json` 2026.11.76.

Prüfungen: siehe „Endstand“ unten.

### Akzeptanzkriterien
| AK | Code | Test |
| --- | --- | --- |
| 1 Stand | `module.json` 2026.11.76, `0031_imports.sql` | `store.TestMigrateToImports` (Migration über `*_imports.sql`, nur die davor), alle bestehenden Tests grün |
| 2 Lesen | `importcsv.Read`, `Apply` | `importcsv.TestSamples` (beide Dateien, gleiche Items mit ä ö ü ß –), `TestRead` (BOM, `,`/`;`/Tab, Zelle mit Umbruch → Zeilen 2 und 4, cp1252, leer, 1 MiB+1, 5 001 Zeilen, 31 Spalten, 201 Zeichen, Anführungszeichen), `TestColumns`; API `TestImportFileErrors`, `TestImportSameItems` |
| 3 Formate | `formats.go` | `TestDates`, `TestAmounts`, `TestRowChecks` (Formel in Text/Konto/Kategorie/Beleg alt, Bidi/Steuerzeichen/undefiniertes cp1252-Byte, 140/141 Zeichen samt Belegzusatz) |
| 4 Fehlerdatei | `Apply` (Datum fehlt → nur `date_missing`) | `TestErrorFile`, API `TestImportErrorFile` (genau die 8 Fehler, Items 2 und 11, `ready: false`, Übernahme `422 import_invalid`) |
| 5 Zuordnung | `Apply` (lines > patterns > categories), `importTx` (Standardbereich) | `TestPrecedence` (rule, pattern_index, area, cost_center, skip), API `TestImportGolden` (Zeile 27 `lines`, Bereich ZB aus Kategorie), `TestImportSameItems` (Zeile 27 `category_direction`, mit Sammelzuordnung bereit) |
| 6 Umbuchungen | `pair` | `TestSamples` (3 Paare), `TestTransfers` (einzeln, Gegenkonto, gleiches Konto, mehrdeutig, verschiedene Tage), API `TestImportPerAccount` („je Konto eine Datei“, 53 Einträge, Endbestände 585,96/9.673,05) |
| 7 Golden | `Import`, `bookImport` | API `TestImportGolden`: 201 mit 53 Einträgen/3 Umbuchungen, alle `IMPORT` mit einer `import_id`, `late = 0`, Nummern lückenlos in Datumsfolge, Text endet auf `(Beleg alt 2025-0nn)`, Kette `complete` mit 53, ein `IMPORT_DONE`, 53 × `ENTRY_BOOKED`/`IMPORT`; danach `409 already_imported`, UTF-8-Datei `422 end_balance_mismatch`, nichts hinzu; `store.TestImportStore` |
| 8 Endbestand | `importAccounts` | API `TestImportBalances` (1 Cent → `difference_cents: 1`, `ready: false`, `422`, Tabellen unverändert; `opening_missing`, `end_balance_missing`, unbekanntes Konto) |
| 9 Sperren | `importTx`, `book` | API `TestImportYearLocks` (abgeschlossen `409 year_closed`, kein Geschäftsjahr `409 year_not_open`, Restore `409 restore_unconfirmed`), `TestImportCashLocks` (Wechselgeld 150,00 → `cash_negative` an Zeile 37 = 13.06.; `day_counted`; geschlossene Festkasse und deaktiviertes Konto `account_inactive`; Vier-Augen ohne Freigabe, Konten/Anfangsbestände/Kategorien/Freigaben unverändert); `store.TestImportStoreErrors` |
| 10 Transaktion | `Import` | API `TestImportGolden` (Prüfsumme aller Tabellen vor/nach Vorschau), `TestImportStale` (Datei, Zuordnung, Endbestände, Jahr → `409 preview_stale`), `TestImportAtomic` (erzwungener Fehler bei Beleg 2025-053 → nichts geschrieben; Zeitüberschreitung `503 import_timeout` → nichts geschrieben; zwei parallele Übernahmen → genau 201 + 409); `store.TestImportTimeout` (Zeitlimit nach dem Buchen → Rollback) |
| 11 Rechte | Routentabelle (`allRights` lesen+buchen, `maxBody`) | API `TestImportRights` (401; 403 nur lesen/nur buchen/nur teilkasse/teilkasse+buchen; 200 lesen+buchen; fremdes und fehlendes Origin 403; 1,5 MiB+1 → 413; Datei 1 MiB+1 → 422 `file_too_large`; `POST /api/entries` bleibt bei 64 KiB) |
| 12 Datenschutz | `records.go`, `vos.go`, `subjects.go`, `purge.go` | API `TestImportPrivacy` (TMPDIR leer, Datenbankdatei ohne Bestand-Spalte/Titel/Base64, Log ohne Texte/Beträge/Kategorien/Prüfwert, `/vos/records`, `/vos/export`, `conformtest.Run` mit `retained` `audit_log`, `entries`, `imports`; `created_by_sub` bleibt), `TestRecordsDocumented`; `store.TestPurgeImports` |

### Entscheidungen
- **Migration 0031** (Vorgabe Orchestrator nach dem Merge von main mit 0030), Version vorläufig 2026.11.76.
- **Nur Standardbibliothek**: `encoding/csv`; Windows-1252 über eine kleine Tabelle (kopiert aus `spenden`), kein `golang.org/x/text`.
- **Trenner** aus der Kopfzeile (nicht der ersten Zeile), weil ein Titel darüber oft keinen Trenner hat.
- **Datum fehlt bei vorhandenem Betrag** (Summenzeile): nur `date_missing`, keine Folgefehler der Zeile – so liefert die Fehlerdatei genau einen Fehler je Zeile (AK 4).
- **`TT.MM.JJ`** wird immer als 20JJ gelesen; liegt das nicht im Importjahr, ist es `wrong_year` (nicht `invalid_date`).
- **Betrag 0** gilt als „kein Betrag“ (Excel füllt leere Spalten oft mit 0,00): Zeile übersprungen mit `no_amount`, sichtbar in `skipped`.
- **Formelzeichen im Betrag**: `=`, `+`, `@`, Tab, CR → `formula`; `-` ist Vorzeichen. In Textfeldern (Text, Konto, Kategorie, Beleg alt) auch `-` → `formula`; ebenso im Datumsfeld.
- **Zeilenumbruch in einer Zelle** wird im Text zum Leerzeichen (statt `invalid_text`); die Zeilennummern danach stimmen.
- **Mehrdeutige Umbuchungen**: neuer Code `transfer_ambiguous` (mehr als eine Ausgabe oder Einnahme gleichen Tags und Betrags bei beiden Seiten). Auflösbar mit `skip` der einen Seite und `counter_account_id` der anderen.
- **Text eines Paars**: die Umbuchung trägt den Text der Ausgabezeile; beide Items zeigen diesen Text.
- **Pflicht-Endbestand** nur für Konten der Zeilen; Gegenkonten (auch „je Konto eine Datei“) sind freiwillig, werden aber geprüft, wenn angegeben. Anfangsbestand Pflicht ebenso nur für Konten der Zeilen.
- **`cash_negative`** steht an der ersten Zeile des Kontos am betroffenen Tag (sonst der letzten davor), nicht am Index, den `book` meldet (der wäre die erste Buchung des Kontos im Jahr).
- **`day_counted`, Kategorien, Kostenstellen, Konten** prüft die Vorschau für alle Zeilen vorab (alle Fehler auf einmal); `book` prüft dasselbe noch einmal.
- **Jahr nicht offen** ist beim Import `409 year_not_open` (Spec), bei `POST /api/entries` bleibt es `422`.
- **Vorschau bei gesperrtem Jahr/Restore** antwortet ebenfalls `409` (eine Vorschau, die nicht gebucht werden kann, wäre irreführend).
- **Zusätzliche Codes**: `unknown_cost_center`, `cost_center_inactive` (Kostenstelle der Zuordnung), `rejected` (sonstige Ablehnung durch `book`, sollte nicht vorkommen), `no_entries` (Datei ohne buchbare Zeile, `line: 0`, `field: "file"`), Kontofehler `unknown_account` für einen Endbestand eines unbekannten Kontos.
- **Dateifehler** antworten `422 {"error": "invalid_file", code, line?, field?, columns?}`; `field`/`columns` nur bei `column_missing`/`column_duplicate`, damit F2b-ii die Spaltenwahl anbieten kann.
- **Kein Trigger `entries.import_id → imports`**: bestehende Tests buchen `IMPORT` mit freier Kennung (AK 1 „unverändert“); der Code legt die Zeile in `imports` immer vor den Buchungen an.
- **`imports` in `/vos/records`** plus Eintrag `import_file` (Speicher, Dauer der Anfrage) für den Dateiinhalt.

### Für F2b-ii
- Fehler sind immer `{line, field, code}` (Konto: `line: 0` + `account_id`); `field` ist der Schlüssel der Zuordnung (`date`, `text`, `amount`, `income`, `expense`, `account`, `category`, `doc_no`, `target`, `opening`, `end_balance`, `file`). Liste der Codes im README (Abschnitt „Import Altbestand“) als i18n-Quelle; dazu `IMPORT_DONE` fürs Prüfprotokoll.
- `columns` und `values` (mit Anzahl) speisen die Schritte „Spalten“, „Konten“, „Kategorien“; `items[].rule`/`pattern_index` zeigen, welche Regel griff; `skipped` mit `no_amount`/`skip`.
- `accounts[]` hat alles für die Endbestand-Tabelle; `required` sagt, wo eine Angabe Pflicht ist.
- Übernahme nur mit `digest` der letzten Vorschau; bei jeder Änderung neu vorschauen. `notice: "r16"` → Hinweistext (Vorschlag in Verfahrensdoku Abschnitt 18).
- `already_imported` in der Vorschau vor dem Klick zeigen.

### Offen für später
- Sammelstorno eines Imports (sonst viele Einzelstornos; Bedienblockade bei einem falschen Import).

Hinweise für Reviewer: Lesereihenfolge `importcsv/mapping.go` (Apply, pair) → `store/imports.go` (importTx, bookImport) → `api/imports.go`. Die Vorschau bucht probeweise über `book` und rollt zurück; die IDs dieser Probe werden aus dem Ergebnis entfernt.

### Endstand
Commit `0c7a6752` (Branch `factory/finanzen-f1c-import-d808`, nicht gepusht). Im Worktree vorher `cd web && pnpm install` (node_modules fehlte, sonst wäre die Oberfläche übersprungen).
Prüfungen: `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`; finanzen-Oberfläche 1533 Tests, Go alle Pakete ok); keine wackligen Tests aufgetreten, keine Wiederholung nötig.
`./scripts/browsercheck --module finanzen` – Exit 0, Summe 104/104 grün, 235 Tests bestanden (Abläufe 208 s, Vorjahr 419 s), Ordner `.cache/browsercheck/20261204T100829Z`; keine der bekannten Lastschwächen aufgetreten.
Review-Punkte: entfällt (Runde 1).

## Merge mit main
`git merge main` (922df986, Finanzen 2026.11.74) → Merge-Commit `819c2756`. Konflikte: `docs/finanzen-verfahren.md` (Änderungsverzeichnis: Zeile 2026.11.74 von main vor 2026.11.76 von F1c, beide behalten) und `modules/finanzen/module.json` (Version bleibt 2026.11.76, .75 kommt vorher aus einem anderen Job). README mergte automatisch; Migration bleibt `0031_imports.sql` (auf main frei). Die Stand-Zeile oben im README nennt weiter die Version von main (2026.11.74), wie schon in Runde 1 ohne eigenen F1c-Eintrag – nicht geändert („sonst nichts ändern“); beim Merge mit .75 bzw. beim Approve anzugleichen.

## Runde 2
Status: FERTIG
Commits:
- 819c2756 Merge branch 'main' into factory/finanzen-f1c-import-d808
- 3e0a0d2d finanzen: fit transfer pairs, one import at a time (F1c review)

Geändert:
- `importcsv/mapping.go` `pair`: Ausgabe und Einnahme passen nur bei verschiedenen Konten und passenden Gegenkonten; Zeilen ohne passenden Partner wie ungepaart (mit Gegenkonto gebucht, ohne `transfer_unpaired` bzw. `transfer_same_account`); ein Konto je Seite → Paare in Dateireihenfolge, Rest ungepaart; `transfer_ambiguous` nur bei mehreren Konten auf einer Seite.
- `importcsv/formats.go` `ParseAmount`: Leerraum nur noch als Gruppentrenner (Dreiergruppen) bzw. neben Vorzeichen und Währung; erste Gruppe `0` (`0.500`, `0 500`) ist `invalid_amount`.
- `store/imports.go`: `ImportTimeout` 12 s (unter 15 s Proxy, Messwert im Kommentar), modulweite Sperre (`sync.Mutex.TryLock`) → `ErrImportBusy`; `store/store.go`: Feld `importMu`, Option `ImportHook` (nur Tests, für den API-Test der Sperre).
- `api/imports.go`: `ErrImportBusy` → `429 import_busy` mit `Retry-After: 5`.
- Tests: `TestTransfers` (+9 Fälle: zwei Paare in Dateireihenfolge, Paar mit Rest, Rest mit Gegenkonto, mehrdeutig über zwei Konten, Gegenkonto entscheidet, Abhebung/Einzahlung auf derselben Kasse mit Gegenkonto Bank, Kasse→Sparbuch + Bank←Festgeld, ein unpassendes Gegenkonto, passendes Gegenkonto), `TestAmounts` (+13 Fälle), API `TestImportBusy` (neu), `TestImportAtomic` (zwei parallele Übernahmen: 201 + 409 **oder** 429, weiter genau ein Import).
- Doku: `docs/finanzen-verfahren.md` §18 („Zwei Schritte“: 12 s, `digest` keine Sicherheitsgrenze; neuer Absatz „Ein Import zur Zeit“ mit Messwerten und 5-s-Hinweis; „Umbuchungen“ neu gefasst inkl. Gegenkonto-Abgleich bei „je Konto eine Datei“), `modules/finanzen/README.md` (429 an beiden Routen, Paarungsregel, Liste der Antwortcodes inkl. `import_busy` als i18n-Quelle).

Prüfungen: siehe „Endstand Runde 2“ unten.

Review-Punkte:
- Code 1 (pair Konto/Gegenkonto) – behoben, Tests „same account with counter“, „counters not fitting“, „one counter not fitting“, „counter fitting“; „pair same account“ ohne Gegenkonto bleibt `transfer_same_account`.
- Code 2 (Dateireihenfolge) – behoben, Tests „two pairs in file order“, „pair and rest“, „pair and rest with counter“, „ambiguous“ jetzt mit Kasse und Sparbuch auf der Ausgabeseite; README und §18 angepasst.
- Code 3 (Leerraum, `0.500`) – behoben; `1.234` bleibt 1.234,00 bei `,` und `invalid_amount` bei `.`.
- Code 4 / Security 1 Zeitlimit – 12 s statt 20 s (unter `ResponseHeaderTimeout` 15 s, Messwert 4,7 s für 5 000 Umbuchungszeilen), begründet in §18 und am Konstanten-Kommentar. Bewusst nicht ≤ 5 s: auf langsamer Hardware schafften große Dateien sonst die Übernahme gar nicht; stattdessen dokumentiert, dass andere Schreiber während eines Imports nach 5 s scheitern.
- Security 1 (Bremse) – behoben: höchstens ein Import (Vorschau oder Übernahme) gleichzeitig, sonst sofort `429 import_busy` mit `Retry-After`. Test `TestImportBusy`: erste Vorschau hängt im Haken, zweite → 429 mit `Retry-After`, `GET /api/years/2025/imports` antwortet in < 2 s, danach erste 200 und neue Vorschau 200. Einschränkung (nicht durch F1c lösbar): Alle Lesewege des Moduls, die `inTx` benutzen (z. B. `GET /api/accounts`), öffnen eine *Immediate*-Transaktion (`_txlock=immediate`) und warten deshalb wie neben jeder Buchung auf die Schreibsperre – während eines Imports also bis zu dessen Ende bzw. 5 s. Die Sperre verhindert nur, dass Importe beide Verbindungen belegen; der Test nimmt deshalb eine Leseroute ohne Transaktion.
- Security 2 (`digest`) – Doku ergänzt.
- Security 3 (Gegenkonto ohne Abgleich) – Doku ergänzt; Hinweis an F2b-ii unten.
- Security 4 (Zellinhalte) – Hinweis an F2b-ii unten.

### Für F2b-ii (Ergänzung Runde 2)
- `columns`, `values.accounts`, `values.categories` und `columns` in `422 invalid_file` sind ungeprüfte Zellinhalte (auch Bidi-, Steuer- und Formelzeichen): nur als Text darstellen, nie als HTML, Link oder Formel.
- `429 import_busy` behandeln: Hinweis „Gerade läuft ein anderer Import“ und nach `Retry-After` erneut versuchen; Vorschauen nicht bei jeder Eingabe schicken (entprellen), sonst trifft man die eigene laufende Vorschau.
- Bei „je Konto eine Datei“ die Angabe des Endbestands auch für Gegenkonten anbieten (sonst wird die Gegenseite erst mit der zweiten Datei abgeglichen).
- Neue Übersetzungen: `import_busy` (Antwortcode).

Hinweise für Reviewer: `pair` lesen mit den Tabellenfällen in `TestTransfers`; Gedanke: erst „passt zu mindestens einer Zeile der anderen Seite“ filtern, dann bei je einem Konto pro Seite passt jede Zeile zu jeder (Gegenkonto leer oder gleich dem einen Konto), also ist die Dateireihenfolge eindeutig.

### Endstand Runde 2
Commit `3e0a0d2d` (Branch `factory/finanzen-f1c-import-d808`, nicht gepusht), darauf beide Läufe:
- `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`; finanzen-Oberfläche 1541 Tests, Go alle Pakete ok). Zweimal gelaufen, beide grün: Der erste Lauf schrieb sein Protokoll in eine Datei, die ein parallel laufender Build mitbenutzte. Der zweite Lauf mit eigener Protokolldatei bestätigt das Ergebnis eindeutig für diesen Worktree. Keine wackligen Tests aufgetreten.
- `./scripts/browsercheck --module finanzen` – Exit 0, Summe 104/104 grün, 239 Tests bestanden (Abläufe 259 s, Vorjahr 388 s), Image-Tag `9c860882-finanzen-f1c-import-d808`, Ordner `.cache/browsercheck/20261204T103624Z`; keine der bekannten Lastschwächen aufgetreten, keine Wiederholung nötig (parallel lief der Browsercheck eines anderen Jobs).

## Merge mit main (2)
Status: FERTIG
Commits: 3c5c6581 Merge branch 'main' into factory/finanzen-f1c-import-d808
Geändert:
- `docs/finanzen-verfahren.md`: Konflikt im Änderungsverzeichnis gelöst, 2026.11.75 (Fokus nach Dialogen) vor 2026.11.76 (F1c); Satz zu `transfer_ambiguous` in §18 berichtigt (Einnahmezeilen per `lines` auf `skip`, Ausgabezeilen mit Gegenkonto).
- `modules/finanzen/module.json`: Version 2026.11.76.
- `modules/finanzen/README.md`: Stand-Zeile auf 2026.11.76 mit Kurzbeschreibung F1c, .75-Eintrag erhalten; veralteter Satz „Der Import kommt mit F1c.“ entfernt.
- `modules/finanzen/internal/store/store.go`: Kommentar an `ImportHook` „tests only“.
- `modules/finanzen/internal/api/imports_test.go`: `TestImportBusy` gibt den Hook per `defer` (über `sync.Once`) frei, auch wenn der Test vorher scheitert.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, `# skipped 0`, 82/82 im Selbsttest); ./scripts/browsercheck --module finanzen – Exit 0, Summe 104/104 grün, 239 Tests bestanden, Ordner .cache/browsercheck/20261204T155846Z, beide im ersten Lauf.
Review-Punkte: review-code-2 (1) Satz `transfer_ambiguous` – behoben (in README und build.md stand der falsche Satz nicht); (2) `ImportHook` tests only – behoben; (3) `TestImportBusy` defer – behoben.
Hinweise für Reviewer: keine Änderung am Verhalten.
