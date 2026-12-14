## Runde 1
Status: FERTIG
Commits:
- 946a08c imkerei: shared day form, prefill for new inspections, grid cap
- b5357ce imkerei: read the prefill history once, then stop watching it

Geändert:
- `web/imkerei/src/components/day-form.tsx` (neu): `DayForm` und `daySchema` aus `planning.tsx`, exportiert, mit `closeLabel` (Standard `action.cancel`), `submitIcon?` und `layout: 'dialog' | 'card'` (Dialog: rechts, Abbrechen zuerst; Karte: links, Absenden zuerst).
- `web/imkerei/src/components/planning.tsx`: nutzt `DayForm` mit `layout="dialog"`, totes `DAY`, `Textarea`, `MAX_NOTES` entfernt. `Groups.batch` hat jetzt `fromDevice?`, `OfflineDue` setzt es. `ApiaryDue` reicht `fromDevice` durch.
- `web/imkerei/src/components/plan-next.tsx`: `Card` nutzt `DayForm` (`withNotes={false}`, `planNext.notNow`, `CalendarPlus`, `layout="card"`). Eigenes Schema, `useForm`, `useOfflineReason` und Kopfkommentar entfallen. Fokus auf der Überschrift bleibt.
- `web/imkerei/src/pages/inspection-form.tsx`: `useCarried(hiveId, excludeId)` lädt die Historie einmal (Modul, ohne Netz oder Antwort vom Gerät) und hört danach auf, die Liste zu beobachten. Genutzt von Modus `record` und neu von `InspectionCreatePage` (`record={…}`, nicht bei `state.from`). Modus `record` ohne `planned` sendet `{ ifOpen: true }`, `edit` unverändert.
- `web/imkerei/src/api/hooks.ts`: `useOfflineBatchReady(apiaryId, enabled, fromDevice = false)` liest die Schnappschüsse, wenn `!network || fromDevice`.
- `web/imkerei/src/pages/overview.tsx`: `OfflineOverview` gibt `fromDevice` an `Due`/`ApiaryDue` (siehe Hinweise).
- `web/imkerei/src/lib/layout.ts`: `MAX_CELLS = 400`. Erst beide Achsen nur mit belegten Werten, dann nur belegte Plätze, die direkt aus den belegten Plätzen gebaut werden (keine Schleife über bis zu 1001×1001). `hive-layout.tsx` unverändert.
- `web/imkerei/src/test/helpers.tsx`, `web/app/src/test/render.tsx`: `unmountAll()` (baut ab und entfernt Container), von `afterEach` und in `web/app` auch von `warmUp` genutzt.
- `web/imkerei/src/i18n.test.tsx`: `visit()` baut nach jedem Pfad ab. „render in X“ ist aufgeteilt in `it.each` Pfad × Sprache (10 × 2) und Fehlerzustand × Sprache (6 × 2, jeder mit den Zuständen davor wie früher). In den übrigen `screens`-Tests baut jede weitere Folge von `renderApp` ab.
- `web/app/src/i18n.test.tsx`, `web/app/src/pages/admin-modules-manage.test.tsx`: eine App nach der anderen. Die Prüfungen jeder App stehen jetzt direkt nach ihrem Rendern, dann `unmountAll()`. Die Erwartungen sind gleich geblieben.
- Tests neu: `src/day-form.test.tsx` (Karte: „Planen“ vor „Jetzt nicht“, Symbol, vergangener Tag zeigt `validation.notPast`; Dialog: Abbrechen zuerst; PATCH mit `ifOpen` + `ifUpdatedAt` über `/record`, ohne `ifOpen` über `/edit`; 409 ohne Navigation mit Konfliktmeldung), `src/create-prefill.test.tsx` (Vorbelegung 10 Tage, leeren, > 90 Tage / keine / nur Planung, `state.from`, stummes Modul → Gerät, ohne Netz, de + en ohne fehlende Schlüssel, Historie nur einmal geladen). Ergänzt: `lib/layout.test.ts` (tabellengetrieben, Fälle a–d plus Grenzfälle 20×20 und 2×25), `overview.test.tsx` und `batch-due.test.tsx` (Browser online, Status 0, mit/ohne `round:`).
- `docs/tests-unter-last.md`: Messung vorher/nachher, „Offen“ geleert. `modules/imkerei/README.md`: Obergrenze des Lageplans, `ifOpen` beim Erfassen, Vorbelegung bei „Neue Durchsicht“.

Prüfungen:
- `./scripts/check`: grün (imkerei 1412 Tests, app 888 Tests).
- `./scripts/browsercheck` über alle Abläufe: Exit 0, 80/80 grün (`.cache/browsercheck/20261103T212221Z`). Der erste Lauf nach Commit 946a08c war rot (`imkerei/bearbeiten-offline` in allen 4 Projekten): Die Seite „Neue Durchsicht“ beobachtete die Liste der Durchsichten weiter. Nach dem Speichern wurde die Liste deshalb neu geladen, und die Volk-Seite ohne Netz zeigte den frischen Cache statt der Gerätedaten mit „Ohne Netz nur die letzten …“. Behoben in b5357ce, dazu ein Unit-Test (rot ohne die Behebung).
- Messungen (24 Kerne), vorher an Stand 19c4fe5 als Kopie unter `.cache/`:
  - `LOAD=4 scripts/flaky-repeat imkerei src/i18n.test.tsx 20`: vorher 20/20, nachher 20/20
  - `LOAD=4 … app src/pages/admin-modules-manage.test.tsx 20`: vorher 20/20, nachher 20/20
  - `LOAD=4 … app src/i18n.test.tsx 20`: vorher 20/20, nachher 20/20
  - `LOAD=12 … imkerei src/i18n.test.tsx 10`: vorher 10/10, nachher 10/10 (Last bis 15)
  - Die Datei allein reproduziert den Fehler auf diesem Rechner nicht, das steht so in der Doku.
- Mutationsproben: Ohne `ifOpen` werden 2 Tests in `day-form.test.tsx` rot. Ohne `fromDevice` in `OfflineDue` bzw. `OfflineOverview` wird je der neue Test rot.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung von Spec Punkt 6:** Laut Spec setzt nur `OfflineDue` `fromDevice: true`. AK7 verlangt den Test aber auf der Übersicht, und die Übersicht zeigt bei Status 0 ihre Gerätedaten über `OfflineOverview` → `Due` → `ApiaryDue` → `Groups`, nicht über `OfflineDue`. Darum reichen `ApiaryDue` und `Due` ein optionales `fromDevice` durch, und `OfflineOverview` setzt es. Getestet ist beides (Übersicht und Stand-Seite).
- Vorbelegung: `useCarried` liest die Historie genau einmal je Volk (Ref mit `hiveId`). Danach ist die Abfrage abgeschaltet. Das gilt auch für den Modus `record`, wo vorher dieselbe Liste dauernd beobachtet wurde. `record-prefill.test.tsx` ist unverändert grün.
- `planning.test.tsx`, `plan-offline.test.tsx` und `record-prefill.test.tsx` sind inhaltlich unverändert.
- Umfang: rund 850 Zeilen statt ~600. Der Mehrbedarf liegt in Tests (zwei neue Dateien, ca. 315 Zeilen) und im Umbau der app-i18n-Tests (Prüfungen verschoben, nicht neu). Produktcode sind etwa 200 Zeilen netto.
- Keine neuen i18n-Schlüssel, keine Abhängigkeit, kein Go-Code, keine Migration.
