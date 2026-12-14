# Build: beitraege-b3b-2-vorabankuendigung-eb6d

## Runde 1
Status: FERTIG
Commits: 04db7d3c beitraege: prenotice list, preview check, audit report (B3b-2)
Geändert:
- `modules/beitraege/internal/store/prenotice.go` (neu): `PrenoticeListFor` (Auswahl über `collectionDate` + `selectCharges` wie die Vorschau, je Mandat `LIST`-Zeile, Render in derselben Transaktion), `writePrenotice` (ersetzt Zeile mit gleichem Mandat/`source`/`due_on` und gleichem Erstelltag in der Zeitzone des Vereins), `prenoticeWarnings` mit den fünf Stufen, `ibanChangedAt` (jüngstes `MANDATE_CHANGED`/`IBAN` im Audit, sonst `iban_changed_at`), FORM-Toleranz über ersten TARGET2-Bankarbeitstag ab `due_on`.
- `store/mandateprint.go`: Mandatsformular schreibt über `writePrenotice` (je Tag jüngste Zeile).
- `store/collections.go`: rein additiv `PrenoticeWarnings` (`prenotice_warnings`, immer Liste) in `CollectionPreview`, berechnet am Ende von `PreviewCollection`; `CreateCollection` unverändert.
- `store/auditreport.go` (neu): `AuditReportSince` – `MANDATE_CHANGED`/`CREDITOR_CHANGED` mit Referenz per LEFT JOIN (gelöscht → `null`), Zählung `created`/`changed`.
- `printout/lists.go` (neu): Druckseite der Liste (de/en, `html/template`, `print.css`), `PrenoticeCSV`, `AuditCSV`, `csvText` (wie Imkerei), `csvAmount`, Dateinamen.
- `api/prenotices.go` (neu) + `api/server.go`: Routen `POST /api/prenotices/list` (einziehen), `GET /api/audit-report` und `/csv` (lesen); Log nur `rows`.
- Tests: `store/prenotice_test.go` (Stufen-Tabelle inkl. Zeitzone, Samstag→Montag, Ostern, Buchung mit SMNDA; Liste: Renderfehler, gleicher Tag/Folgetag; Formular gleicher Tag; Kassenprüfung), `printout/lists_test.go` (Formelschutz-Tabelle `= + - @ Tab CR`, Beträge, CSV), `api/prenotices_test.go` (Golden `prenotices_de/en.html`, keine volle IBAN, CSV BOM/Trenner/Formelschutz, 400/409, Logs, Vorschau-Warnungen + gleiche `file_sha256`, Kassenprüfung ohne IBAN/Namen), Rollen-Fälle; `TestMandateForm` erwartet jetzt 7 statt 21 Zeilen (dreimal am selben Tag gedruckt).
- `api/records.go`, `docs/datenschutz/beitraege.md`, `README.md`: Zweck/Quelle `LIST`, Ersetzen am selben Tag, Kassenprüfung, Rechte.
- `module.json`: Version 2026.11.12.
Prüfungen: ./scripts/check – grün („all checks passed“; Web-Teil übersprungen, weil im Worktree kein `web/node_modules` liegt – Oberfläche nicht geändert)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Keine Modul-Migration. Änderung an der Vorschau ist nur das neue Feld; Konflikte mit B3b-1 (`recollect`) möglich in `CollectionPreview` und `PreviewCollection` (beides additiv).
- Stufenlogik: je Ankündigung wird die höchste erreichte Stufe genommen; das ist gleichbedeutend mit der Filterkaskade der Spec.
- `iban_changed`: Ankündigung mit `created_at` < Zeitpunkt der IBAN-Änderung gilt als veraltet.
- Kassenprüfung: mit `since` inklusive (≥), ohne `since` ab dem Lauf exklusiv (>), da eine Änderung in derselben Millisekunde vor dem Lauf committet wurde (sonst erschienen bei festen Test-Uhren alle Einrichtungs-Einträge). Zeit in der CSV in UTC wie gespeichert.
- CSV der Liste: Datum ISO (`2027-03-03`), damit Tabellenprogramme es nicht verfälschen; Seite zeigt es lokalisiert.
- Prüfpunkt R2 wie in der Spec umgesetzt (Frist in Kalendertagen ab Erstelltag, FORM-Toleranz bis zum ersten Bankarbeitstag ab Fälligkeit, je Tag jüngste Zeile); vom Maintainer vor dem Merge zu prüfen.
