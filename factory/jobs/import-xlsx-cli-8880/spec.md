# Import Teil b: XLSX-Leser und CLI `vos import members`

## Ziel
Vereine haben ihre Mitgliederliste meist als Excel-/LibreOffice-Datei; heute müssen sie sie erst nach CSV umspeichern, und Admins, die per Kommandozeile arbeiten, können gar nicht importieren. Danach liest der Import-Assistent `.xlsx` direkt (auch den eigenen XLSX-Export), und `vos import members` macht denselben Import mit Vorschau und frischer Bestätigung im Terminal.

## Umfang
- **`core/internal/clubimport/xlsx.go`** (nur `archive/zip` + `encoding/xml`): `ReadXLSX(data []byte) (*Table, error)` liefert dieselbe `Table` wie `ReadCSV` (`Sep` = 0, `Row.Line` = Zeilennummer `r` des Blatts). Neue Funktion `ReadFile(data, sep)`: beginnt die Datei mit `PK\x03\x04`, dann XLSX, sonst CSV. Alle bisherigen Aufrufer von `ReadCSV` in `http.go` (Vorschau, Import, KI-Vorschlag) nutzen `ReadFile`; `sep` wird bei XLSX ignoriert. Grenzen (`MaxFileSize`, `MaxRows`, `MaxColumns`, `MaxHeader`, Kopfzeile eindeutig, Leerzeilen weglassen) gelten unverändert.
- **Gelesen wird:** erstes Blatt laut `xl/workbook.xml` (erstes `<sheet>`, Ziel über `xl/_rels/workbook.xml.rels`, relative und absolute Pfade); Zelltypen Shared String (`t="s"`, inkl. Rich-Text-Läufe `<r><t>`), Inline String (`t="inlineStr"`), Formelergebnis-Text (`t="str"`), Zahl (ohne `t`/`t="n"`, Ausgabe kürzeste Dezimaldarstellung, `1.0` → `1`), Wahrheitswert (`TRUE`/`FALSE`), Fehler (`t="e"`) → leer. Formeln werden nie ausgewertet, nur der zwischengespeicherte Wert `<v>`. Lückenhafte Zellen/Zeilen über die Referenz (`C7`) richtig einsortiert; leere Zellen jenseits Spalte 50 sind kein Fehler.
- **Datumswerte:** Zahl mit Datumsformat (`xl/styles.xml` → `cellXfs` → `numFmtId`: eingebaute 14–22, 45–47 oder eigenes Format mit `d`/`m`/`y` außerhalb von `"…"` und `[…]`) wird zu `YYYY-MM-DD` (Seriennummer ab 1899-12-30, `date1904` aus `workbookPr` beachtet, Uhrzeitanteil abgeschnitten). Fehlt `styles.xml`, bleiben Zahlen Zahlen.
- **Grenzen gegen Zip-Bomben** (Konstanten): höchstens 64 Einträge im Archiv; je gelesenem Teil höchstens 16 MiB unkomprimiert, alle Teile zusammen höchstens 32 MiB – gezählt beim Lesen (`io.LimitReader`), nicht aus dem Zip-Kopf geglaubt; höchstens 200 000 Shared Strings; XML-Verschachtelung höchstens 32; jede `<!DOCTYPE>`/Direktive → Abbruch (keine Entitäten). Gelesen werden nur die vier benötigten Teile, nichts wird entpackt oder geschrieben.
- **Fehlercodes** (`FileError`, 422, ohne Inhalt): `invalid_xlsx` (kein gültiges Zip/fehlender Teil/kaputtes XML, auch verschlüsselte oder `.xls`-Dateien), `xlsx_too_large` (eine der Grenzen oben), dazu die bestehenden `empty_file`, `too_many_rows`, `too_many_columns`, …
- **Oberfläche (minimal):** Dateiauswahl in `web/app/src/pages/admin-import.tsx` akzeptiert `.csv,.xlsx` und die MIME-Typen; Trennzeichen-Auswahl wird bei `.xlsx` ausgeblendet; Texte (`type`-Hinweis, Kachelbeschreibung) in `de.json`/`en.json` angepasst. Keine neuen Schritte.
- **CLI `core/cmd/vos/import.go`:** `vos import members --file <pfad> [--sep ,|;|tab] [--map feld=Spalte]… [--dry-run]`.
  - Liest die Datei lokal (> `MaxFileSize` → Fehler vor dem Hochladen), sendet multipart an `POST /api/v1/club-import/members/preview`. `--map` ist wiederholbar; Felder werden auf den Vorschlag des Kerns gelegt (erst Vorschau ohne `mapping`, dann mit zusammengeführter Zuordnung); `feld=` entfernt eine Zuordnung; unbekanntes Feld → Bedienfehler.
  - Gibt auf stderr aus: Zuordnung (Feld → Spalte), fehlende Pflichtfelder, Zusammenfassung (Zeilen/neu/vorhanden/Fehler), Fehlerliste (Zeile, Feld, Code – **ohne Zellinhalte**), Hinweis bei abgeschnittener Liste. Keine Musterzeilen.
  - `--dry-run` endet nach der Vorschau (Exit 0 ohne Fehler, sonst 1). Ohne `--dry-run`: bei Fehlern oder fehlenden Pflichtfeldern Exit 1 ohne Import; sonst `POST /members` mit `digest` über `withReauth` (TOTP-Abfrage bei `reauth_required`, wie `vos export`), Ausgabe „N angelegt, M übersprungen“. 409 `digest_mismatch` → verständliche Meldung.
  - Annahme: keine zusätzliche Ja/Nein-Frage; Vorschau ansehen geht mit `--dry-run`, die frische Bestätigung ist der zweite Faktor. Kein KI-Vorschlag in der CLI.
  - Multipart-Hilfsfunktion in `client.go` (nur `mime/multipart`), Fehlerabbildung über `describe`.
- **Doku:** `docs/import.md` (XLSX, CLI-Beispiel), Hilfe in `vos help`.

## Nicht im Umfang
Vorhandene Mitglieder aktualisieren; ODS, `.xls`, Strict-OOXML-Namensräume; Blattauswahl; Formeln auswerten; KI-Vorschlag in der CLI; gespeicherte Zuordnungsdateien.

## Akzeptanzkriterien
1. Rundlauf: XLSX aus `clubexport` (Mitglieder, alle Spalten) → `ReadXLSX` → `Analyze` ergibt dieselben Namen, Daten, Status wie die Quelle; Import in leeres Register legt alle an (Test neben `clubimport`).
2. Tabellentests mit kleinen, im Test erzeugten Dateien: Shared Strings inkl. Rich Text, Inline Strings, Zahl `42`/`3.5`, Datum (Seriennummer 45658 mit `numFmtId=14` → `2025-01-01`), `date1904`, eigenes Format `dd.mm.yyyy`, Zahl ohne Datumsformat bleibt Zahl, lückenhafte Zellen (`A1`, `C1`), Formel mit Wert, Fehlerzelle leer, zweites Blatt wird ignoriert.
3. Mindestens eine echte, mit LibreOffice gespeicherte `.xlsx` als Testdatei in `testdata/` (ohne echte Personendaten) wird korrekt gelesen.
4. Zip-Bomben: Eintrag, der unkomprimiert > 16 MiB wird, bricht mit `xlsx_too_large` ab, ohne mehr als Grenze + 1 Byte zu lesen; 65 Einträge → `xlsx_too_large`; Tiefe 33 → Fehler; `<!DOCTYPE>` mit Entität → `invalid_xlsx`; Datei ohne `xl/workbook.xml` → `invalid_xlsx`; beliebige Nicht-Zip-Bytes gehen an den CSV-Leser.
5. Fuzz-Test `FuzzReadXLSX` (kurz in `./scripts/check`): keine Panik, kein Ergebnis jenseits der Grenzen.
6. HTTP: Vorschau mit `.xlsx` liefert `sep: ""` und richtige Zeilennummern; Import mit `digest` funktioniert; Grenzen wie bei CSV (413, `too_many_rows`).
7. CLI-Tests (Muster `export_test.go`, Fake-Kern): `--dry-run` ruft nur `preview`; Fehler in Vorschau → Exit 1, kein `POST /members`; `--map family_name=Name` überschreibt den Vorschlag; `reauth_required` → TOTP-Abfrage → zweiter Versuch; zu große Datei → kein Request; Ausgabe enthält keine Zellinhalte.
8. vitest: Datei `mitglieder.xlsx` wird angenommen, Trennzeichen ausgeblendet; `.ods` abgewiesen.
9. `./scripts/check` und `./scripts/browsercheck --core` grün.

## Sicherheit & Datenschutz
- Rechte und frische Bestätigung unverändert (`core.members.write`, `reauth_required` beim Import); die CLI nutzt dieselbe API, keinen Sonderweg.
- XLSX wird nur im Speicher gelesen, kein Temp-File, kein Entpacken auf Platte; Größe tatsächlich gelesener Bytes ist begrenzt, keine XML-Entitäten, keine externen Verweise werden verfolgt.
- Fehler und Logs enthalten nur Codes und Zeilennummern, nie Zellinhalte oder Dateinamen; die CLI gibt keine Zellinhalte aus (Terminal-Verlauf).
- Keine neuen Datenarten, keine Migration, keine Modulbeteiligung.

## Bedienung
Assistent bleibt wie in Teil a (drei Schritte, „Später“/„Jetzt nicht“); nur Dateiauswahl und Hinweistexte ändern sich, alle Texte über i18n (de + en).

## Vorbild
OpenJVerein liest Excel-Listen direkt; wir übernehmen „Datei so nehmen, wie der Verein sie hat“. Zip-Grenzen nach dem Muster gängiger Zip-Bomben-Schutzmaßnahmen (gelesene Bytes zählen, nicht dem Kopf glauben). CLI-Ablauf wie `vos export` (`withReauth`, verständliche Fehlermeldungen).

## Später
- Vorhandene Mitglieder aktualisieren statt überspringen.
- Blattauswahl, ODS.
- KI-Vorschlag und gespeicherte Zuordnungen in der CLI.
