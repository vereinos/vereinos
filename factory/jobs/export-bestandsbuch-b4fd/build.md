## Runde 1
Status: FERTIG
Commits: ea89c02 export: medicine record of beekeeping and wizard access by module right
Geändert:
- `modules/imkerei/module.json`: zweite Art `medicine_records` (15 Spalten, `supplier`/`administered_by` personal, Vorauswahl laut Spec), Version 2026.11.1; Spaltennamen wie in Druck/CSV („Ablaufdatum“, „Charge“/„Batch“).
- `modules/imkerei/internal/store/medicineexport.go` (neu): `MedicineExport` liest das ganze Buch über `MedicineRecords` (Zeitraum Jahr 1 bis 9999, Actor ohne Shares), sortiert im Speicher nach (Zeitpunkt UTC, Erwerb/Korrektur „0“ vor Behandlung „1“, Quell-ID), Keyset-Cursor base64url-JSON `[zeit, gruppe, id]` (~100 Zeichen), Zellen `null` ohne Bezug, `withdrawal_until` = Datum + Tage in Vereinszeitzone, Ablaufdatum UTC wie gespeichert, Texte auf 4096 Runen gekürzt.
- `modules/imkerei/internal/store/hiveexport.go`: `HiveExportPage/Row` → `ExportPage/ExportRow` (gemeinsam für beide Arten), `checkExportColumns` nimmt die erlaubten Spalten als Parameter.
- `modules/imkerei/internal/api/clubexport.go`, `server.go`: Endpunkt bedient `hives` und `medicine_records`; Namen für `administered_by` aus dem Verzeichnis-Schnappschuss nur, wenn frisch.
- `core/internal/clubexport/http.go`, `clubexport.go`: `WizardRights`/`anyRight` entfernt; `allowedKinds` liefert erlaubte Arten und `wizard` (eine erlaubte Art mit Rechten, Modulart nur aktiv); `wizardAccess` schützt GET/PUT/DELETE `/wizard`; `/kinds` antwortet zusätzlich `"wizard"`.
- `core/internal/access/access.go`, `web/app/src/lib/admin.ts`: Kommentar „Module rights never count“ nennt die Ausnahme Export; Listen unverändert.
- `web/app/src/components/export-access.tsx` (neu): `ExportAccessProvider` (in `AppShell`), `useExportAccess()`, `RequireExport({orAnyOf})`; `lib/club-export.ts`: `wizardAccess()`.
- `web/app/src/app.tsx`: nur die zwei Guards (Übersicht `RequireExport orAnyOf={ADMIN_RIGHTS}`, Export `RequireExport`), Import angepasst – keine Einrückungsänderung.
- `components/app-shell.tsx`: Provider um den Inhalt (Einrückung dort geändert, um app.tsx klein zu halten).
- `components/destinations.ts`, `navigation.tsx`, `pages/admin-home.tsx`, `settings-menu.tsx`: Kachel Export und Menüeintrag „Verwaltung“ nach Exportzugang (`Destination.exportAccess`).
- `locales/de.json`, `en.json`: `admin.home.export` nennt jetzt auch Listen aus Modulen.
- `web/e2e/flows/core/export.spec.ts`: Bestandsbuch in der Liste mit Modulhinweis, Vorauswahl, zwei Zusätze „personenbezogen“, Hinweis bei beiden gewählt; bestehende Modulhinweis-Prüfung auf die eigene Option eingeschränkt (sonst strict-mode-Treffer bei zwei Imkerei-Arten).
- Tests: `store/medicineexport_test.go` (Zellen tabellengetrieben, geteilte/fremde Stände, Helferin, Notizen, 00:30 am 1.1., Fehler/Cursor, Paging 1 201 gemischte Einträge mit gleichen Zeitpunkten → 500/500/201), `api/clubexport_test.go` (Manifest beider Arten, Endpunkt mit Namen/unbekanntem Subject/veraltetem Verzeichnis, Fehler, `conformtest.ClubExport` für `medicine_records`), `core/internal/clubexport/modules_test.go` (`TestWizardAccessByKinds`), `components/export-access.test.tsx` (vitest).
- Doku: `docs/export.md` (Abschnitt „Bestandsbuch der Imkerei“, kein Zeitraum, Zugang mit Modulrecht, `/kinds` mit `wizard`, `/wizard`-Regel), `modules/imkerei/README.md` (Export für den Verein), `docs/datenschutz/imkerei.md` (Empfänger/Zweck Export, keine neue Speicherung).
Prüfungen: ./scripts/check – grün. `vos module validate modules/imkerei/module.json` grün. `./scripts/browsercheck --core --flow core/export` – grün 4/4 (360 px/Desktop, hell/dunkel; Bericht `WT/.cache/browsercheck/20261110T153305Z`; Hinweise nur die bekannten Ziele < 48 px: Skip-Link, Radio-Input im 48-px-Label).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung von der Spec-Signatur: `MedicineExport(ctx, actor, columns, cursor, limit, name func(sub) (string, bool))` – der Store kennt das Verzeichnis nicht; so verlässt nie eine Kennung den Store, `name` nil/ohne Treffer ⇒ `null`.
- Hinweis bei personenbezogenen Spalten: kein eigener i18n-Text für Lieferant/angewendet von. Der vorhandene generische i18n-Hinweis (`clubExport.columns.personalHint_*`) setzt die Spaltennamen aus dem Manifest ein („Die Spalten „Lieferant“ und „Angewendet von“ können …“) – Spec verlangt zugleich, dass die Oberfläche keine Bestandsbuch-Spalten fest kennt.
- Der Spaltenhinweis für Modularten („Es kommen nur die Einträge, die du im Modul … auch siehst“) gilt beim Bestandsbuch weiter, obwohl es nur das eigene Buch ist (Teilmenge) – evtl. Text-Feinschliff später.
- `useExportAccess` merkt sich das Ergebnis je Menge der Nicht-Kern-Rechte, damit `Forbidden` (lädt Rechte neu) keine Schleife auf `/kinds` auslöst; ändern sich aktive Module, gilt das neue Ergebnis erst nach Rechte-Änderung oder Neuladen (die Seite fragt `/kinds` ohnehin selbst).
- Bei `grants.state === 'error'` lässt `RequireExport` die Seite laden (wie `RequireRight`); die API entscheidet.
- Behandlungen ohne Mittel aus dem Katalog bekommen keine Wartezeit (`withdrawal_days`/`until` `null`), wie im Bestand.
- Paralleljob Web-Terminal: `core/internal/terminal`, `supervisor`, `core/internal/modules` und die Terminal-Seite nicht berührt; `app.tsx` nur zwei Guard-Zeilen + Import.
