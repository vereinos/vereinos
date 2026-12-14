## Runde 1
Status: FERTIG
Commits: f848780 Choose the sheet of XLSX files and read ODS in the import
Geändert:
- `core/internal/clubimport/xlsx.go` – gemeinsamer Zip-Teil `archive` (load/open mit Grenzen) für XLSX und ODS; `readWorkbook` liest alle `<sheet>` (höchstens `MaxSheets = 64`, sonst `xlsx_too_large`), nur Beziehungen vom Typ `worksheet` zählen (Diagrammblätter fallen weg); `ReadXLSXSheet(data, index)`, `ReadXLSX` = Index 0; `ReadFile(data, sep, sheet)` erkennt ODS (erster Zip-Eintrag `mimetype` mit ODS-Medientyp), sonst XLSX/CSV; `SheetError` (Code `invalid`/`unknown`) und `CodeInvalidSheet`; `sheetName` (Steuer-/Formatzeichen raus, auf `MaxHeader` gekürzt); `errTooDeep` als eigener Fehler (XLSX weiter `xlsx_too_large`, ODS `invalid_ods` laut Akzeptanz 4).
- `core/internal/clubimport/ods.go` (neu) – ODS-Leser nur mit Standardbibliothek: Manifest-Prüfung auf `encryption-data`, `content.xml`, Werte nach `office:value-type`, Absätze/`text:s`/`tab`/`line-break`/Spans, Leerraum nach ODF, Annotation/Note/verdeckte Zelle/Fehlerzelle leer; Wiederholungen nur nicht leer ausgerollt, jede Kopie zählt gegen Spalten, Zeilen und 2 MiB (nur durch Wiederholung überschritten → `ods_too_large`), Wiederholung 1…2²⁴.
- `csv.go` – `Table` mit `Format`, `Sheets`, `Sheet`.
- `http.go` – Formularfeld `sheet` (nur Ziffern, höchstens 3) für Vorschau, Import, KI-Vorschlag; `422 invalid_sheet` mit `fields.sheet`; Log nennt Format und Blattindex.
- `clubimport.go` – `Preview` mit `format`, `sheets`, `sheet`; Digest V3 mit Format und Blatt; Audit `import.members` zusätzlich `format`, `sheet`.
- `wizard.go` – `WizardState.Sheet` (0…63), fehlend = 0.
- `records/records.go` – Datenkategorien des Assistenten-Stands nennen die Blattnummer (nie den Namen).
- `core/cmd/vos/import.go`, `main.go` – `--sheet N` (1…64, nur Zip-Dateien, sonst Exit 2 ohne Anfrage), Hinweis „Sheet N of M read; --sheet chooses another.“ nur bei mehreren Blättern, Blattnamen werden nicht dekodiert; Fehlertexte `invalid_ods`, `ods_too_large`, `invalid_sheet`.
- Tests: `ods_test.go` (Typen, Datum, Wiederholungen, leeres Blattende < 1 s, Absätze, Grenzen, DOCTYPE, Tiefe, Verschlüsselung, falscher mimetype → `invalid_xlsx`, LibreOffice-Datei, Blattauswahl XLSX/ODS, `FuzzReadODS`), `sheet_test.go` (HTTP: Blattliste, `sheet=2`, ungültige Werte auf allen drei Endpunkten, Digest bindet Blatt, ODS = XLSX-Vorschau, Export als ODS → alle `unchanged`), `http_test.go`/`xlsx_test.go` angepasst, `testdata/mitglieder-libreoffice.ods` (mit `soffice --convert-to ods` aus der vorhandenen XLSX, erfundene Daten, 13 KB).
- `scripts/check` – fuzzt `FuzzReadODS` 10 s neben `FuzzReadXLSX`.
- Oberfläche `web/app/src/lib/club-import.ts`, `pages/admin-import.tsx` – `.ods` und Medientyp in `FILE_ACCEPT`, `isWorkbook` (XLSX/ODS: kein Trennzeichen, Feld `sheet`), `ImportChoice.sheet`, Auswahl „Tabellenblatt“ oben im Schritt Zuordnung nur bei > 1 Blatt (Name, sonst „Blatt N“), Wechsel lädt die Vorschau mit neuem Vorschlag und setzt die Kopfzeilen-Bestätigung zurück; gespeichertes Blatt, das die neue Datei nicht hat → erstes Blatt mit Vorschlag; Fehlertexte. vitest in `admin-import.test.tsx` (Auswahl, Wechsel, Fehler beim Wechsel, Fortsetzen mit Blatt/Rückfall, KI-Bestätigung je Blatt, „Später“ ohne Blattnamen, `parseChoice`).
- i18n de/en: neue Schlüssel `clubImport.sheet.*`, `clubImport.error.{invalid_ods,ods_too_large,invalid_sheet}`; geänderte Werte nur eigener Import-Schlüssel (`file.label/hint/again/required/type`, `error.invalid_xlsx`), andere Sprachen haben diese Schlüssel nicht.
- `web/e2e/src/ods.ts` (+ Unit-Test) erzeugt eine ODS-Datei ohne Bibliothek; `flows/core/import.spec.ts` prüft am Ende eine ODS-Datei mit zwei Blättern (Auswahl, Wechsel, Vorschau).
- Doku: `docs/import.md` (Erkennung, Blattauswahl, ODS, Grenzen, API, CLI `--sheet`, Prüfprotokoll, „Später“ neu gegliedert), `docs/cli.md`, `docs/datenschutz/import.md`, `docs/datenschutz/pruefprotokoll.md`, `docs/browserpruefung.md`.
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“, beide Fuzz-Läufe ohne Befund). `./scripts/browsercheck --core --flow core/import` – grün in allen 4 Projekten (Exit 0, 54 s); Hinweise nur die bekannten (Sprunglink, Checkbox, KI-Link).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Fehlercode für Blattfehler ist `invalid_sheet` (422) mit `fields.sheet` = `invalid` (keine Zahl, auch leer, Vorzeichen, Leerzeichen, mehr als 3 Ziffern) bzw. `unknown` (Index ≥ Blattzahl, bei CSV ≠ 0). Die Spec nennt nur „422 mit fields.sheet“.
- Grenzfall ODS: eine einzelne nicht wiederholte Zeile/Zelle zu viel bleibt `too_many_rows`/`too_many_columns` wie bei XLSX; erst wenn eine Wiederholung die Grenze reißt, kommt `ods_too_large` (Akzeptanz 3).
- Ist das **erste** Blatt leer oder kaputt, scheitert im Assistenten schon die erste Vorschau, und die Blattauswahl erscheint nicht (Blattnamen kommen nur mit einer erfolgreichen Vorschau). Ausweg `vos … --sheet` oder Blatt umsortieren; in `docs/import.md` unter „Später“ notiert. Ein Wechsel auf ein unlesbares Blatt lässt das bisherige stehen.
- Audit `import.members` hat zwei neue Details (`format`, `sheet`); die Spec erlaubt „Format, Blattindex, Zahlen“.
- Digest-Version auf 3 erhöht (Format und Blatt); laufende Vorschauen aus der alten Version scheitern einmal mit `digest_mismatch`.
- Konfliktpotenzial mit i18n-hilfe-cli-oidc-21e5: `core/cmd/vos/main.go` (nur die Usage-Zeilen von `vos import members`) und `web/e2e/package.json` (Unit-Skript um `src/ods.test.ts` ergänzt).

## Runde 2
Status: FERTIG
Commits: 4ed67d4 Fuzz any sheet index and name ways around a refused sheet
Geändert:
- `core/internal/clubimport/ods_test.go`, `xlsx_test.go` – `FuzzReadODS` und `FuzzReadXLSX` nehmen ein zusätzliches Byte; Blattindex = Byte mod (`MaxSheets`+2), also auch Indizes hinter dem letzten Blatt. Zusätzliche Seeds mit mehreren Blättern (`threeTables` Index 1 und 3 = unbekannt, `threeSheets` Index 2). Neue Invariante bei Erfolg: `tab.Sheet == index < len(tab.Sheets)`; `FuzzReadXLSX` lässt jetzt auch `SheetError` als codierten Fehler zu und prüft `len(Sheets) ≤ MaxSheets`.
- `web/app/src/pages/admin-import.tsx` – scheitert die erste Vorschau einer XLSX/ODS-Datei mit einem Code, der nur am gelesenen Blatt liegen kann (`SHEET_CODES`: `too_many_rows`, `too_many_columns`, `invalid_xlsx`, `xlsx_too_large`, `invalid_ods`, `ods_too_large`, `empty_file`, `header_too_long`, `duplicate_header`), hängt die Meldung den Ausweg an; bei CSV und anderen Codes (z. B. `too_large`) nicht.
- `web/app/src/locales/de.json`, `en.json` – Schlüssel `clubImport.sheet.readFailed` („…schiebe das gewünschte Blatt im Tabellenprogramm nach vorn oder importiere es mit „vos import members --file … --sheet N“.“).
- `web/app/src/pages/admin-import.test.tsx` – Test „names the ways around a sheet the core refuses“ (ODS mit `invalid_ods`/`too_many_rows`/`empty_file` → Hinweis; `too_large` und CSV → kein Hinweis).
- `docs/import.md` – Blattauswahl: Hinweis in der Fehlermeldung und warum die Auswahl während einer Anfrage nur `aria-disabled` ist; „Später“-Eintrag angepasst.
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“, beide Fuzz-Läufe mit Blattindex ohne Befund). Browsercheck nicht erneut gelaufen (nur ein zusätzlicher Satz in einer bestehenden Fehlermeldung, kein neues Element).
Review-Punkte:
- Security 1 (Fuzz nur Blatt 0, auch XLSX): behoben.
- UX 1 (Ausweg bei gescheiterter erster Vorschau nicht in der Oberfläche): behoben, i18n de/en, Test.
- UI 1 / Code-Beobachtung (Blattauswahl während `busy` nur `aria-disabled`): begründet nicht übernommen. Die Anfrage startet im `onChange` des fokussierten `<select>`; ein natives `disabled` in diesem Moment nimmt dem Element den Fokus (Browser verschieben ihn auf `body`), Tastatur- und Screenreader-Nutzer verlören ihre Stelle im Formular. Fokus nachträglich zurückzusetzen wäre zusätzliche Logik mit doppelter Ansage. Eine Änderung während `busy` verwirft `run()`; da das Feld kontrolliert ist (`value={choice.sheet}`), springt die Anzeige auf das gelesene Blatt zurück – kein Auseinanderlaufen von Anzeige und Zustand. Gleiches Muster wie die Buttons der Seite; in `docs/import.md` vermerkt.
Hinweise für Reviewer:
- Der Hinweis erscheint auch, wenn die Datei nur ein Blatt hat (der Assistent kennt die Blattzahl ohne gelungene Vorschau nicht); der Text ist deshalb als Bedingung formuliert („Hat die Datei mehrere Tabellenblätter, …“).
