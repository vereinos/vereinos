# Import #27 c-ii: Blattauswahl in XLSX und ODS-Dateien

## Ziel
Vereine pflegen ihre Mitgliederliste oft in einer Arbeitsmappe mit mehreren Blättern (z. B. „Aktive“, „Ausgetreten“) oder in LibreOffice als `.ods`. Heute liest der Import still nur das erste XLSX-Blatt und lehnt ODS ab. Danach wählt man das Blatt im Assistenten und in `vos import members` selbst, und ODS-Dateien gehen ohne Umweg über „Speichern unter XLSX“. Damit ist der Kern von #27 („CSV/XLSX hochladen, KI-Vorschlag, Vorschau, Bestätigung“) vollständig; der Job schließt #27 (`Closes #27`), die Erweiterungen werden eigene Backlog-Einträge (siehe „Später“).

## Umfang
- **Schnitt:** Der Feature-Text ist zu groß für einen Job. Dieser Job macht Blattauswahl + ODS; Mitgliedsnummer, CLI-KI/gespeicherte Zuordnungen und weitere Datenarten folgen (siehe „Später“). Keine Migration – die reservierte 0039 bleibt frei für den Folgejob „Mitgliedsnummer“.
- `core/internal/clubimport/xlsx.go`: `readWorkbook` liest alle `<sheet>`-Einträge in Reihenfolge (Name, r:id); nur Ziele vom Typ `worksheet` zählen als Blatt (Diagrammblätter fallen weg). Neue Funktion `ReadXLSXSheet(data, index)`; `ReadXLSX` = Index 0 (unverändert). Höchstens `MaxSheets = 64` Blätter, sonst `xlsx_too_large`. Nur das gewählte Blatt wird gelesen.
- `core/internal/clubimport/ods.go` (neu, nur Standardbibliothek: `archive/zip` + `encoding/xml`): liest `content.xml` einer OpenDocument-Tabelle (ODF 1.2/1.3). Erkennung: Zip mit erstem Eintrag `mimetype` = `application/vnd.oasis.opendocument.spreadsheet`; sonst wie bisher XLSX. Wiederverwendet `limitedReader`/`xmlReader` (Tiefe, keine Direktiven) und dieselben Grenzen wie XLSX (Einträge, Teil-/Gesamtgröße, Zelle 32 KiB, alle Zellen 2 MiB). Zellwerte: `float`/`percentage`/`currency` → `office:value` in kürzester Dezimalform; `date` → `YYYY-MM-DD` aus `office:date-value`; `boolean` → TRUE/FALSE; sonst Text aus `text:p` (mehrere Absätze mit `\n`, `text:s`, `text:tab`, `text:line-break`, verschachtelte `text:span`/`text:a`); `office:annotation` und `table:covered-table-cell` leer. **Wiederholungen:** `table:number-columns-repeated` und `table:number-rows-repeated` werden nur ausgerollt, solange die Zelle/Zeile nicht leer ist; leere Wiederholungen am Zeilen- bzw. Blattende (LibreOffice schreibt bis 1 048 576) kosten nichts; nicht leere zählen voll gegen `MaxColumns`, `MaxRows` und die 2-MiB-Zellgrenze (sonst `ods_too_large`). Neue Codes `invalid_ods`, `ods_too_large`. Verschlüsselte ODS (`manifest.xml` mit `encryption-data` oder kaputtes `content.xml`) → `invalid_ods`. Flat-ODS (`.fods`), `.xls`, `.numbers` bleiben abgelehnt.
- `ReadFile(data, sep, sheet)` wählt CSV/XLSX/ODS; `Table` bekommt `Format` (`csv|xlsx|ods`), `Sheets []string` (Namen, Steuerzeichen entfernt, auf `MaxHeader` Zeichen gekürzt) und `Sheet int`. Bei CSV ist `sheet` ≠ 0 ein Fehler `sheet: unknown`; ein Index ≥ Blattzahl ebenso.
- `http.go`: neues optionales Formularfeld `sheet` (0-basierter Index als Dezimalzahl, Standard 0) für Vorschau, KI-Vorschlag und Import. `Preview` liefert zusätzlich `format`, `sheets`, `sheet`. Der Digest schließt `format` und `sheet` ein, damit ein Import nur das Blatt der Vorschau übernimmt.
- `wizard.go`: `WizardState` merkt sich `sheet` (Index, 0…MaxSheets-1), nie Blattnamen. Alte gespeicherte Zustände ohne `sheet` gelten als 0.
- `core/cmd/vos/import.go`: `--sheet N` (1-basiert, nur XLSX/ODS). Hat die Datei mehrere Blätter, gibt `vos` „Sheet N of M read; --sheet chooses another.“ aus – nur Nummern, keine Blattnamen (wie bisher keine Zellinhalte im Terminal). `--file` akzeptiert `.ods`.
- Oberfläche `web/app/src/lib/club-import.ts`, `web/app/src/pages/admin-import.tsx`: `FILE_ACCEPT` um `.ods` und `application/vnd.oasis.opendocument.spreadsheet`; Trennzeichen bei XLSX/ODS ausgeblendet. Hat die Vorschau mehr als ein Blatt, zeigt der Schritt „Zuordnung“ oben eine Auswahl „Tabellenblatt“ (Name, sonst „Blatt N“); ein Wechsel lädt die Vorschau neu und schlägt die Zuordnung für die neuen Kopfzeilen neu vor (bestehende Kopfzeilen-Bestätigung für die KI gilt je Blatt neu). Fehlertexte für `invalid_ods`, `ods_too_large`, `sheet`.
- `docs/import.md`: Abschnitte XLSX/ODS, Blattauswahl, CLI `--sheet`, Grenzen; „Später“-Absatz aktualisieren.
- Tests: tabellengetrieben für ODS (Typen, Datum, Wiederholungen, leere Endzeilen, Absätze, Grenzen, Direktive, Verschlüsselung), Blattauswahl XLSX/ODS, HTTP (`sheet` ungültig, Digest bindet Blatt), CLI, vitest für die Auswahl. `FuzzReadODS` neben `FuzzReadXLSX`; `scripts/check` fuzzt beide je 10 s. Testdateien in `testdata/` klein und mit `archive/zip` im Test erzeugbar.

## Nicht im Umfang
Vereins-Mitgliedsnummer, KI-Vorschlag und gespeicherte Zuordnungen in der CLI, weitere Datenarten (Rollen, Kontakte, Kalender), `.fods`/`.xls`/Strict-OOXML, Zusammenführen mehrerer Blätter in einem Import, ausgeblendete Blätter besonders behandeln (sie erscheinen normal in der Liste).

## Akzeptanzkriterien
1. Eine XLSX-Datei mit drei Blättern liefert in der Vorschau `sheets` mit drei Namen und `sheet: 0`; mit `sheet=2` kommen Kopfzeile und Zeilen des dritten Blatts.
2. Eine Datei aus LibreOffice (`.ods`, eine Mitgliederliste, Datum als Datumszelle) ergibt dieselbe Vorschau wie dieselbe Liste als XLSX; ein Export als XLSX, in LibreOffice als ODS gespeichert, importiert ohne Änderungen (`unchanged` = alle Zeilen).
3. ODS mit `table:number-columns-repeated="1024"` und `number-rows-repeated="1048000"` leerer Zellen am Ende wird in < 1 s gelesen; eine nicht leere wiederholte Zelle über `MaxColumns`/`MaxRows`/2 MiB ergibt `422 ods_too_large`.
4. ODS mit `<!DOCTYPE>`, Verschachtelung > 32, verschlüsseltem Inhalt oder fehlendem `content.xml` ergibt `422 invalid_ods`; ein Zip mit falschem `mimetype` wird als XLSX behandelt (→ `invalid_xlsx`).
5. `sheet` bei CSV, negativ, nicht numerisch oder ≥ Blattzahl → `422` mit `fields.sheet`. Ein Import mit anderem `sheet` als die Vorschau scheitert am Digest.
6. `vos import members --file liste.ods --sheet 2 --dry-run` zeigt die Vorschau des zweiten Blatts; ohne `--sheet` bei mehreren Blättern erscheint der Hinweis mit Nummern, kein Blattname im Ausgabetext.
7. Im Assistenten erscheint die Blattauswahl nur bei mehr als einem Blatt; „Später“ merkt sich das Blatt, der gespeicherte Zustand enthält keinen Blattnamen (Test auf `wizard`-JSON).
8. Fuzz-Lauf `FuzzReadODS` 10 s ohne Panik, ohne Überschreiten der Grenzen; `./scripts/check` und `./scripts/browsercheck` für `/verwaltung/import` (360 px, hell/dunkel) grün.

## Sicherheit & Datenschutz
- Rechte unverändert: alle Endpunkte `core.members.write`, Import mit frischer Bestätigung und Digest.
- ODS ist untrusted Input wie XLSX: alles im Speicher, nichts auf Platte, keine externen Verweise, keine Entitäten, Grenzen gezählt beim Lesen; Wiederholungsattribute dürfen keine Verstärkung erzeugen.
- Blattnamen können personenbezogen sein: nur in der Antwort an den berechtigten Nutzer, nie in Logs, Prüfprotokoll, Wizard-Zustand oder CLI-Ausgabe. Logs/Audit nur Format, Blattindex, Zahlen.
- KI-Vorschlag: Blattnamen gehen nicht an das KI-Gateway; es gelten die bestehenden Regeln (Kopfzeilen-Bestätigung, Pseudonymisierung).
- Keine neue Datenart, keine neue Löschfrist (Wizard-Zustand weiter 90 Tage).

## Bedienung
Der bestehende Assistent behält „Später“ und „Jetzt nicht“. Neue Texte (Blattauswahl, Hinweis „ODS und XLSX: Blatt wählbar“, Fehlermeldungen) nur über i18n mit Quelle `de` und `en`; Material-3-Tokens aus `web/ui`.

## Vorbild
OpenJVerein/LibreOffice-Praxis: Vereine führen Listen als `.ods` mit mehreren Blättern. Die Behandlung von `number-*-repeated` folgt dem ODF-Standard (OASIS ODF 1.3, Teil 3, 9.1); wie bei XLSX übernehmen wir nur gespeicherte Ergebnisse, keine Formeln.

## Später
- **#27-Folge a: Vereins-Mitgliedsnummer** – neues Feld `member_no` im Register (Migration 0039, eindeutig je Verein, optional), Anzeige/Bearbeitung, Export-Spalte, Abgleich im Import über Nummer zusätzlich zur VereinOS-ID. Eigener Job, weil Register, Export, Oberfläche und DSGVO-Auskunft betroffen sind.
- **#27-Folge b: CLI** – `vos import members --suggest` (KI-Vorschlag über das Gateway mit Kopfzeilen-Bestätigung per Rückfrage) und `--save-mapping/--mapping datei.json`.
- **Weitere Datenarten** (Rollen, Kontakte, Kalender) – eigenes Issue; braucht je Datenart Zweck, Löschfrist und Zielmodell.
