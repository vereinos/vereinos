## Runde 1
Status: FERTIG
Commits: 9aed717 Read XLSX in the member import and add vos import members
Geändert:
- `core/internal/clubimport/xlsx.go` (neu): `ReadXLSX`, `ReadFile` (Zip-Anfang → XLSX, Compound-File-Magic von `.xls`/verschlüsseltem `.xlsx` → `invalid_xlsx`, sonst CSV); nur `archive/zip` + `encoding/xml`; Grenzen als Konstanten, gezählt mit eigenem `limitedReader` beim Lesen (je Teil höchstens Grenze + 1 Byte), Tiefe/Direktiven im Token-Wrapper `xmlReader`; erstes Blatt über workbook.xml + Rels (relativ/absolut, External wird nie verfolgt, `../` außerhalb → invalid), Datumsformate aus `cellXfs`/`numFmts`, `date1904`.
- `core/internal/clubimport/xlsx_test.go` (neu): Tabellentests (AK 2), Abweisungen inkl. Zip-Bomben (AK 4), Lesemengen-Test, `TestReadFile`, LibreOffice-Datei (AK 3), `FuzzReadXLSX` (AK 5).
- `core/internal/clubimport/testdata/mitglieder-libreoffice.xlsx` (neu): mit LibreOffice 26.2 aus einer CSV mit erfundenen Daten erzeugt (`soffice --infilter="CSV:59,34,76,1,,1031,false,true" --convert-to xlsx`), Datumswerte (Format `dd/mm/yy`, eigenes numFmt 165), Zahlen `12,50`/`0,5`, Umlaute, eine Leerzeile; docProps ohne Autor.
- `core/internal/clubimport/http.go`: `readTable` nutzt `ReadFile` (Vorschau, Import, KI-Vorschlag).
- `core/internal/clubimport/clubimport.go`: `Preview.Sep` ist `""` bei `Table.Sep == 0` (vorher wäre es `"\x00"` gewesen); Paketdoku.
- `core/internal/clubimport/http_test.go`: Rundlauf mit dem eigenen Export jetzt auch als XLSX (AK 1, inkl. Import ins leere Register und zweitem Import = alles übersprungen); `TestXLSXUpload` (AK 6: `sep: ""`, Zeilennummern des Blatts, Import mit digest, 413, `too_many_rows`, `invalid_xlsx` ohne Inhalt).
- `core/cmd/vos/import.go` (neu): `vos import members` nach Spec; Fehlertexte für die Import-Codes in `importError`, alles andere über `describe`.
- `core/cmd/vos/import_test.go` (neu): eigener Fake-Kern mit Multipart-Auswertung (AK 7).
- `core/cmd/vos/client.go`: Multipart-Hilfe `upload` (nur `mime/multipart`); `do` und `upload` teilen sich das neue `send`.
- `core/cmd/vos/main.go`: Befehl `import` registriert, Hilfetext, Satz zur frischen Bestätigung um Importe ergänzt (unvermeidlich für die Verdrahtung, sonst unverändert).
- `scripts/check`: kurzer Fuzz-Lauf `FuzzReadXLSX` (10 s, `-fuzzminimizetime 1s`).
- `web/app/src/lib/club-import.ts`: `FILE_ACCEPT`, `isXLSX`, `fileProblem` nimmt `.xlsx`; `sep` wird bei XLSX nicht gesendet.
- `web/app/src/pages/admin-import.tsx`: `accept` mit MIME-Typen, Trennzeichen-Auswahl bei `.xlsx` ausgeblendet, Codes `invalid_xlsx`/`xlsx_too_large` mit eigenem Text.
- `web/app/src/locales/de.json`, `en.json`: Label, Hinweis (erstes Tabellenblatt), Pflicht- und Typ-Hinweis, Kachelbeschreibung, zwei Fehlertexte.
- `web/app/src/pages/admin-import.test.tsx`: XLSX angenommen + Trennzeichen weg + kein `sep` gesendet; `.ods` abgewiesen; `invalid_xlsx`-Text (AK 8).
- `web/e2e/flows/core/import.spec.ts`: Schritt 1 mit `.xlsx` (Trennzeichen ausgeblendet, eigener `vos.check`), dann weiter mit CSV.
- `docs/import.md` (XLSX-Abschnitt, Zip-Grenzen, CLI-Abschnitt mit Beispiel, Technik, Später), `docs/cli.md` (Befehlszeile, Bestätigung), `docs/datenschutz/import.md` (Zweck: XLSX, CLI).

Prüfungen:
- `./scripts/check` – grün (inkl. Fuzz 10 s, Web-Typecheck/Tests).
- `./scripts/browsercheck --core` – grün, 44/44 (Bericht `.cache/browsercheck/20261109T152929Z`).
- Längerer Fuzz-Lauf 30 s lokal ohne Befund.
- LibreOffice liest unser XLSX: Datei mit `clubexport.xlsxWriter` geschrieben (Umlaute, `=HYPERLINK("x")`, `&`, `<…>`, Komma) und `soffice --headless --convert-to csv` (eigenes Profil in `.cache/lo-profile`) → Exit 0, keine Warnung, CSV mit allen Werten wie geschrieben, Formel als Text:
  ```
  given_name,family_name,joined_on,left_on,status
  Jürgen,Müller-Lüdenscheidt,2019-02-01,,active
  Änne,"=HYPERLINK(""x"")",2020-03-15,2023-12-31,left
  Zoë,"Öztürk, Dr. & <Sohn>",2021-11-07,,active
  ```
  (Der Schreib-Test war nur temporär und ist nicht im Commit; Dateien in `.cache/lo/`.)

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Fuzz in `scripts/check`:** Ohne `-fuzzminimizetime` hängt ein kurzer Lauf praktisch fest (Standard 60 s Minimierung je neuem Eingang, die Exec-Zahl bleibt stehen). Mit `1s` ~15 000 Execs/s.
- **Grenzfälle, die ich selbst entschieden habe:** Kopfzeile ist die erste Zeile mit einer nicht leeren Zelle (CSV-Analogon: `encoding/csv` überspringt Leerzeilen); Zeilen müssen aufsteigend nummeriert sein, eine Zellreferenz muss zur Zeile passen, sonst `invalid_xlsx`; ein nicht leerer Wert jenseits Spalte 50 → `too_many_columns` mit Zeile; Zahl in einer Zahlzelle, die keine Zahl ist, → `invalid_xlsx`; `t="d"` (ISO-Datum) wird zusätzlich gelesen (Datumsteil); Datums-Seriennummern außerhalb 0…2958465 bleiben Zahlen; Zahlen ohne Exponent (`1E+21` → `1000000000000000000000`), damit Mitgliedsnummern nicht als `1e+21` ankommen. Excels Schaltjahrfehler 1900 (Seriennummern < 61) wird nach Spec nicht korrigiert.
- **XML-Tiefe 33 → `xlsx_too_large`** (Spec: „eine der Grenzen“), `<!DOCTYPE>` → `invalid_xlsx`.
- **CLI:** keine Zellinhalte: `importPreview` dekodiert `cells` und `sample` gar nicht erst; Spaltenüberschriften (Zuordnung) werden gezeigt, Steuerzeichen durch `?` ersetzt (`printable`). Zusätzlich zur Spec: Hat die Vorschau keine neuen Mitglieder, endet `vos` mit „Nothing to import“ (Exit 0) ohne `POST /members` und ohne TOTP-Abfrage – sonst müsste man für einen leeren Import bestätigen (die Oberfläche bietet „Importieren“ dann auch nicht an). Der hochgeladene Dateiname ist fest `members.<ext>`, nicht der lokale.
- **Fehlerabbildung:** Spec sagt „über `describe`“; um `client.go` außer der Multipart-Hilfe nicht anzufassen (parallel stand-datei-6943), stehen die Import-spezifischen Texte in `importError` in `import.go`, der Rest fällt auf `describe` durch. Ebenso hat der CLI-Test einen eigenen Fake-Kern, weil `fakeCore` in `main_test.go` jeden Body als JSON prüft.
- **`main.go` und `docs/cli.md`** sind für Verdrahtung/Hilfe/Doku minimal geändert; mögliche Merge-Berührung mit stand-datei-6943 (Befehlsliste, Usage-Text, Befehlstabelle).
- Web: Die gespeicherte Trennzeichen-Wahl bleibt bei XLSX erhalten, wird nur nicht gesendet; der KI-Vorschlag funktioniert für XLSX automatisch mit (gleiche `readTable`).

## Runde 2
Status: FERTIG
Commits: 1bdcf02 Limit XLSX cell bytes and hint at the first sheet in vos (auf Merge e27750f mit main)
Geändert:
- core/internal/clubimport/xlsx.go – neue Grenzen `MaxXLSXCell` (32 KiB je Zellwert) und `MaxXLSXCells` (= `MaxFileSize`, Summe aller Zellwerte des Blatts); `readRow` zählt jeden Wert mit voller Länge, auch jeden Verweis auf denselben Shared String, und bricht mit `xlsx_too_large` ab, bevor ein Wert in die `Table` geht.
- core/internal/clubimport/clubimport.go – `cut` schneidet über `runeOffset` (Byte-Position des 200. Zeichens, liest höchstens 200 Zeichen) statt `[]rune` des ganzen Strings; `addError` ruft `cut` nur noch auf, wenn der Fehler wirklich in `p.Errors` kommt; `checkRow` prüft die Länge ebenfalls über `runeOffset`.
- core/internal/clubimport/xlsx_test.go – `TestReadXLSXSharedStringAmplification`: 100 × 50 Verweise auf einen Shared String aus 7 Mi × „ä“ (Szenario des Security-Reviews), eine Zelle über 32 KiB, 65 Zellen à 32 KiB über der Summe → je schnell `xlsx_too_large`; 63 Zellen à 32 KiB werden gelesen. Fuzz-Invarianten um Zellgröße und Summe ergänzt.
- core/internal/clubimport/clubimport_test.go – `TestCut` inkl. 1-MiB-Zelle.
- core/cmd/vos/import.go – Vorschau beginnt bei XLSX (gleiche Erkennung wie der Kern: `PK\x03\x04`) mit „XLSX: only the first sheet is read.“; `printable` ersetzt zusätzlich `Cf` (Bidi-Steuerzeichen u. a.) durch `?`; Texte `invalid_xlsx`/`xlsx_too_large` wortgleich zur Oberfläche (en.json).
- core/cmd/vos/import_test.go – Hinweis bei XLSX vorhanden, bei CSV nicht; `printable` mit U+202E/U+2066/U+200F.
- core/cmd/vos/main.go – Usage: „CSV, or the first sheet of an XLSX file“.
- docs/cli.md, docs/import.md – Hinweis aufs erste Tabellenblatt in der CLI, neue Zellgrenzen, Format-/Bidi-Zeichen.
Prüfungen: ./scripts/check – grün (inkl. Fuzz 10 s, Web-Typecheck/Tests; Log in WT/.cache/check-r2.log)
Review-Punkte:
- Security 1 [hoch] Verstärkung über Shared Strings – behoben (Summengrenze, Einzelzellgrenze, `cut` über Byte-Position und nur für gelistete Fehler, Test).
- Security 2 [niedrig] Bidi/Cf in `printable` – behoben.
- UX 1 [mittel] Hinweis erstes Tabellenblatt in CLI – behoben (Usage, Vorschau-Ausgabe, docs/cli.md, docs/import.md).
- UX 2 [niedrig] `invalid_xlsx`-Text – behoben; `xlsx_too_large` gleich mit angeglichen.
- Code 1/2, UI 1/2 [niedrig] – laut Review keine Handlung nötig; nicht geändert.
Hinweise für Reviewer:
- Einzelzellgrenze 32 KiB bricht die ganze Datei ab (statt zu kürzen). Kürzen hätte mit `undefuse`/`TrimSpace` in `Analyze` Randfälle erzeugt, in denen ein eigentlich zu langer Wert nach dem Kürzen als gültig durchgeht; eine Mitgliederliste mit einer 32-KiB-Zelle ist praxisfern. Gegenüber CSV (nur 2 MiB gesamt) ist das eine kleine Zusatzgrenze für XLSX.
- `MaxXLSXCells` zählt auch Kopfzeile und Werte leerer Zeilen (alles, was `readRow` liefert), nicht nur übernommene Datenzeilen – bewusst konservativ.
- Die Oberfläche bleibt unverändert; ihr Text für `xlsx_too_large` passt auch für den neuen Abbruchgrund.
