## Runde 1
Status: FERTIG
Commits: 97189c63 spenden: import money donations from CSV with preview (S1c) (vorher `git merge main`, Fast-Forward auf 811a9343 mit S1b)
Geändert:
- `modules/spenden/internal/importcsv/` (neu, + Tests): Lesen kopiert aus `core/internal/clubimport/csv.go` (BOM, Windows-1252, `;`/`,`/Tab, leere Zeilen, Zeile der Datei), Grenzen 1 MiB/5 000 Zeilen/30 Spalten/200 Zeichen vor jeder Deutung, feste Spalten de/en, Datum, Betrag, Zahlart, Ja/Nein, Formelschutz (`csvText`-Muster als Ablehnung), Steuer-/Formatzeichen `invalid`, `Digest` (SHA-256 der Rohbytes).
- `internal/store/migrations/0003_imports.sql`: nur neue Tabelle `imports` (STRICT, `file_sha256` UNIQUE + CHECK hex, `row_count` 1–5000).
- `internal/store/imports.go` (+ Test): `ImportDonations(ctx, Import, []NewDonation, sub)` (Import-Zeile + `addDonationsTx` + `DONATIONS_IMPORTED` in einer Transaktion, `*AlreadyImportedError`), `FindImport`, `ImportState` (liest `donors`/`donations` nur: Mitglied→Spender, gesperrt, nicht stornierte Zuwendungen für `possible_duplicate`), `PurgeImports`.
- `internal/store/audit.go`, `subjects.go`: Aktion `DONATIONS_IMPORTED`; Konto-Export `imports_created`, Erase leert `imports.created_by_sub`.
- `internal/api/imports.go` (+ `imports_test.go`): beide Routen, Zuordnung (Register einmal je Aufruf), Regeln wie `POST /api/donations`, R11-Antworten je Import, `RowError.Index` → Dateizeile, Nachprüfung neu angelegter Mitglieder gegen das Register nach dem Commit (Erase-Wettlauf → `EraseMember` sperrt).
- `internal/api/server.go`: Body-Grenze je Route (`MaxImportBody` 1,5 MiB für die Import-Routen), Store-Interface erweitert.
- `internal/api/records.go`, `vos_test.go`, `docs/datenschutz/spenden.md`: Eintrag `imports`, Stand S1c, CSV-Import-Absatz, Fristlauf, Auskunft.
- `internal/daily/daily.go` (+ Test): Fristlauf löscht Importe ohne Zuwendungen, Log nur Anzahl.
- `README.md`: Abschnitt „Import aus CSV“ mit Spalten, Formaten, allen Codes samt de/en-Texten (i18n-Quelle für S4a), R11 beim Import mit Zusatztext; `testdata/import-beispiel.csv` (erfundene Daten, Test liest sie).
- `module.json` 2026.11.3, `Dockerfile`-Kommentar.
- `store_test.go`/`donors_test.go`: nur Schema-Erwartungen (7 Tabellen, Version 3) – siehe Hinweise.

Prüfungen: ./scripts/check – grün (`✓ all checks passed`, `# skipped 0`).

Review-Punkte: – (Runde 1)

Abweichungen von der Spec (an das Gemergte angepasst bzw. präzisiert):
- **AK 10 „Name eines Externen nicht im Klartext“:** Nach der S1b-Entscheidung des Orchestrators liegt `ext_name` im Klartext. Der Test prüft deshalb Dateiinhalt, Straße und Mitgliedsnummer in Datenbank+WAL und Straße/Name in `TMPDIR` (leer), nicht den Namen in der Datenbank.
- **Dateifehler-Antwort:** `422 {"error":"invalid_file","code":"<code>","line":n}` – Spec-Form `{code, line?}` plus das übliche `error`-Feld des Moduls. Ebenso `409 {"error":"already_imported","import_id","created_at"}` und `422 {"error":"import_invalid","errors","error_count"}`.
- **Zusätzliche Codes**, nicht in der Spec benannt: Dateifehler `file_too_large`, `no_rows` (nur Kopfzeile), `invalid_csv`, `too_many_columns`, `cell_too_long`, `unknown_column` auch für Inhalt in Spalten ohne Kopf, `missing_column`; Zeilen `required`, `invalid`, `too_long`, `in_future`, `too_old`. Alle im README.
- `201`-Antwort: `donations` ist die Anzahl (nicht die Liste; bis zu 5 000 Einträge).
- `members`/`existing_externals`/`new_externals` zählen verschiedene Spender, nicht Zeilen.
- `Straße` wird auch als `Strasse`, `Überweisung` auch als `Ueberweisung` akzeptiert; `Land` wird in Großbuchstaben gewandelt.
- Ein einzelnes Komma ist immer Dezimalzeichen (`1,234` → `invalid_amount` wie in der Spec); `1.234.567` und `1,234,567` (mehrere gleiche Trenner) gelten als Tausendergruppen.
- Zusätzlich zur Spec: Nach erfolgreichem Import fragt das Modul für neu angelegte Mitglied-Spender das Register erneut (gecacht); ist ein Mitglied inzwischen gelöscht, sperrt `EraseMember` den Spender (Zuwendungen bleiben, Art. 17 Abs. 3 lit. b). Analog zur S1b-Nachprüfung, aber Sperren statt Löschen, weil die Zuwendungen nicht gelöscht werden dürfen (`TestImportEraseRace`).
- Kein Index auf `donations.import_id`, weil die Spec „nur neue Tabelle, an S1b-Tabellen ändert sich nichts“ verlangt; `PurgeImports` läuft einmal täglich.

Hinweise für Reviewer:
- S1b-Tests zu `AddDonations` sind unverändert grün. Angepasst wurden nur die Schema-Zähler in `TestSchema` (6→7 Tabellen, Version 2→3, `table imports`) und `TestMigrationFromS1a` (Version 2→3); neu `TestMigrationFromS1b`.
- Vorschau schreibt nichts: `TestImportMatch` vergleicht den Inhalt von `donors`, `donations`, `imports`, `audit` vor/nach; `ImportState` liest ohne Transaktion (sonst nähme `_txlock=immediate` die Schreibsperre).
- 5 000 Zeilen (`TestImport5000`): Vorschau + Übernahme ca. 0,4 s lokal, Register höchstens 2 Abrufe; `FindExternalDonors` wird je Prüfwert einmal gecacht.
- Parallele Übernahmen: serialisiert durch `BEGIN IMMEDIATE`, die zweite sieht die Zeile in `findImport` → 409 (`TestImportParallel`). Eine sehr große Übernahme, die länger als `busy_timeout` (5 s) läuft, würde eine parallele mit `500` statt `409` beenden – lokal weit darunter.
- Eine vorhandene Spenderzuordnung (`existing`) übernimmt die Anschrift der Datei nicht; geprüft wird nur Name+PLZ über `match_hmac`.
- Zeilenumbruch in einer Zelle zählt richtig für die Zeilennummer (`TestRead`), der Text selbst ist aber `invalid` (Steuerzeichen, wie S1a).

## Runde 2
Status: FERTIG
Commits: a0ae9442 spenden: close formula bypass, warn address_ignored, busy 503
Geändert:
- `internal/importcsv/importcsv.go`: `Text` prüft `\t`/`\r` nach `TrimLeft(" ")` und `= + - @` nach `TrimLeftFunc(unicode.IsSpace)`; damit greift der Formelschutz auch hinter `\n`, `\v`, `\f`, U+00A0, U+0085, U+3000.
- `internal/importcsv/importcsv_test.go`: Tabellentest AK 3 um CR, geschütztes Leerzeichen, `\n=x`, `\n=HYPERLINK(…)`, `\v@x`, `\f+x`, U+0085 `-x` und U+3000 `@x` erweitert.
- `internal/api/imports.go` (+ Test): Hinweis `address_ignored`, wenn ein vorhandener Externer gefunden wird und die Zeile eine Anschrift hat. Verglichen wird nicht, denn dafür müsste die gespeicherte Anschrift entschlüsselt werden.
- `internal/store/imports.go` (+ `TestBusy`), `internal/api/server.go` (+ `TestImportBusy`): `SQLITE_BUSY` aus `ImportDonations` ergibt `store.ErrBusy`, die API antwortet `503 busy` statt 500.
- `README.md`: Code `address_ignored`, Text zu `formula` (auch nach Leerzeichen, Tab, CR), `503 busy`, Hinweis, dass die Anschrift eines vorhandenen Spenders bleibt.

Prüfungen: ./scripts/check – grün (`✓ all checks passed`, `# skipped 0`).

Review-Punkte:
- Security 1 (Formelschutz umgehbar): behoben wie vorgeschlagen, mit Tabellentest.
- Code 1 (SQLITE_BUSY → 500): behoben, `503 busy` mit README-Hinweis.
- Code 2 (Anschrift eines vorhandenen Externen still verworfen): behoben mit Hinweis `address_ignored` und README-Zeile. Er erscheint immer, wenn die Zeile eine Anschrift hat, nicht nur wenn sie abweicht. Die Vorschau entschlüsselt keine Anschriften.
- Code 3: nur Bestätigung, nichts zu tun.

Hinweise für Reviewer: `busy` erkennt den Fehler am Text `SQLITE_BUSY` des Treibers. `TestBusy` sichert das gegen den echten Treiber ab, mit zwei Verbindungen und `busy_timeout(0)`.
