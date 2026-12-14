## Runde 1
Status: FERTIG
Commits: 89878fc Export roles and role assignments, add XLSX format
Geändert:
- `core/internal/clubexport/clubexport.go` – Datenarten als Tabelle `Kinds` (Spalten, Vorauswahl, Formate, Rechte, Audit-Aktion, Statusfilter, JSON-Name/-Schlüssel); `ParseRequest(kind, query)` prüft gegen die Art, `status` bei Nicht-Mitgliedern (auch leer) → 400; `RoleSource`-Interface; Format `xlsx`.
- `core/internal/clubexport/write.go` – Schreiber arbeiten auf einer `row`-Schnittstelle (`text`/`json`) statt auf `members.Member`; Zeilen für Mitglied, Rolle (Rechte sortiert, `builtin` true/false bzw. bool, `rights` Array in JSON), Zuordnung; seitenweises Lesen auch der Zuordnungen; `count` für den Audit-Eintrag je Art.
- `core/internal/clubexport/xlsx.go` (neu) – minimales SpreadsheetML, nur `archive/zip` + `encoding/xml`, fünf Einträge in fester Reihenfolge, nur `inlineStr`-Zellen mit `r`-Bezügen, `xml.EscapeText` (Steuerzeichen → U+FFFD), Deflate, `Modified` 1980-01-01, kein docProps/styles; Blatt wird zeilenweise in den Zip-Eintrag geschrieben.
- `core/internal/clubexport/http.go` – Routen je Art (`/members`, `/roles`, `/role-assignments` + `/check`), alle Rechte der Art + frische Sitzung; Wizard mit einem von `core.members.read`/`core.roles.read`; Dateiname `<art>-YYYY-MM-DD.<ext>`; Audit-Details `format`, `columns`, `count` (+`status` bei Mitgliedern); Log nennt zusätzlich `kind`.
- `core/internal/clubexport/wizard.go`, `desk.go` – Stand prüft Spalten/Format gegen die gespeicherte Art; Schreibtisch-Karte nur mit allen Rechten der gespeicherten Art.
- `core/internal/roles/assignments.go` (neu) – `ListAssignments(ctx, limit, offset)` (eine Abfrage, LEFT JOIN accounts → members, Sortierung Rolle, Nachname, Vorname, Konto-ID, max. 500) und `CountAssignments`.
- `core/cmd/vos-core/clubexport_wiring.go` – `Roles: c.roles`.
- `core/internal/records/records.go` – `export_wizard`: neue Datenarten, Betroffene auch mit „Rollen lesen“.
- Tests: `clubexport/roles_test.go`, `xlsx_test.go` (neu), `roles/assignments_test.go` (neu), bestehende Tests angepasst (`xlsx` ist jetzt gültig, Fake-Rollenquelle).
- Web: `lib/club-export.ts` (`KIND_SPECS`, `allowedKinds`, `withKind`, Query je Art), `pages/admin-export.tsx` (Schritt 1 nur erlaubte Arten, Schritt 2 Spalten/Hinweis je Art, Status nur bei Mitgliedern, Schritt 3 XLSX zuerst und vorgewählt, vCard nur bei Mitgliedern), `app.tsx` + `components/destinations.ts` (Export sichtbar mit members.read oder roles.read), Texte de + en (i18n-Schlüssel `clubExport.column.<art>.<spalte>`, `columns.hint.<art>`, `error.forbidden.<art>`), vitest erweitert, e2e-Ablauf `export.spec.ts` um Rollenzuordnungen ergänzt.
- Doku: `docs/export.md` (Arten, Spalten, XLSX, API), `docs/datenschutz/export.md` (Rollenzuordnungen personenbezogen), `docs/datenschutz/pruefprotokoll.md` (neue Aktionen), `docs/schreibtisch.md` (Kartenrecht je Art).
Prüfungen: ./scripts/check – grün (Log `WT/.cache/check.log`); ./scripts/browsercheck --core – grün, 36/36 (`WT/.cache/browsercheck/20261109T101459Z`, export auf allen 4 Projekten grün inkl. neuem Schritt „Spalten der Rollenzuordnungen“).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Handprüfung LibreOffice/Excel (AK 11) steht aus**, bewusst nicht im Container: Beispieldateien `WT/.cache/xlsx-sample/members-2026-11-09.xlsx` (Umlaute, `=HYPERLINK(…)`, `-1+1`, `@SUM(A1)`, `<&>"`, U+0001) und `roles-2026-11-09.xlsx`. Automatisch geprüft: Go-Tests (Zip-Einträge/Reihenfolge, Deflate, 1980-01-01, alle Teile mit `encoding/xml` wohlgeformt, Content-Types, Beziehungen, Blattname, nur `inlineStr`, keine `<f>`/`<v>`) und zusätzlich Python `zipfile.testzip` + `minidom` auf die Beispieldateien – ohne Befund.
- `CountAssignments` steht nicht in der Spec; nötig, weil der Audit-Eintrag mit `count` vor dem ersten Byte geschrieben wird (wie bei Mitgliedern). Rollen werden auf einmal gelesen (`ListRoles`), Zuordnungen seitenweise.
- `status` und `sep` bleiben im Assistenten-Stand bei jeder Art Pflicht (Werte wie Teil a), damit alte Stände und ein Wechsel zurück zu Mitgliedern funktionieren; nur `columns`/`format` werden gegen die Art geprüft.
- Neue Standard-Formatwahl ist XLSX (Spec: „an erster Stelle“); Artwechsel setzt die Vorauswahl der neuen Art und macht aus vCard XLSX.
- Ohne geladene Rechte (Fehlerfall) zeigt Schritt 1 alle Arten; der Kern prüft jeden Download. Ein gespeicherter Stand mit einer Art, die das Konto nicht mehr darf, startet den Assistenten neu.
- Keine neue Abhängigkeit, keine Migration; Bereiche von i18n-kern-5048 und import-assistent-66f4 nicht berührt; kein XLSX-Leser gebaut.
