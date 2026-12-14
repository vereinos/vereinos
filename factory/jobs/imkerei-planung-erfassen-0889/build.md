## Runde 1
Status: FERTIG
Commits: 09df443 imkerei: record a planned inspection prefilled, suggest the next
Geändert:
- `web/imkerei/src/lib/prefill.ts` (neu): `CARRIED` (die sechs Felder), `lastCompleted(list, excludeId, now)` (neueste `COMPLETED` vor jetzt, ≤ 90 Tage, nicht die Planung), `carriedObservations(ins)`, `hasCarried`.
- `web/imkerei/src/lib/schedule.ts`: `nextDay(day, frequencyDays, now)`: Tag plus Häufigkeit, nie vor heute.
- `web/imkerei/src/pages/inspection-form.tsx`: `InspectionForm` hat die Prop `record` (`RecordPrefill`), damit startet es mit Abgeschlossen/heute/jetzt und den übernommenen Feldern, zeigt den Hinweis „Vorbelegt aus …“, „Übernommene Werte leeren“ und einen Feldhinweis je Feld. `InspectionEditPage({mode})`: im Modus `record` kommt die Historie aus `useInspections` (ohne Netz oder Antwort aus `useLocalInspections`), ist die Durchsicht nicht offen, gibt es `Navigate replace` auf `/edit` (einmal beim Laden entschieden, damit das Speichern nicht umleitet). Nach dem Speichern geht es zum Volk mit `planNext: {day, recorded}`. Die Speicherwege bleiben unverändert.
- `web/imkerei/src/app.tsx`: neue Route `/inspections/:id/record`.
- `web/imkerei/src/components/planning.tsx`: nur der Link in `Row` zeigt jetzt auf `/record`.
- `web/imkerei/src/components/plan-next.tsx` (neu): Karte „Nächste Durchsicht planen“ (Datum, „Planen“ über `useSubmit` + `planCreateCommand` mit Offline-Ziel, „Jetzt nicht“, Fokus auf der Überschrift). Die Karte entfällt, wenn eine spätere offene Planung besteht (mit Netz aus `useInspections`, ohne Netz aus `useLocalPlans`).
- `web/imkerei/src/pages/hive-detail.tsx`: `HiveDetailState.planNext`; der Wert wird beim ersten Rendern im State gehalten, der Router-State wird geleert (zusammen mit der Ansage `queuedInspection`). Die Karte steht in der Netz- und der Offline-Ansicht, nur mit Schreibrecht und nicht bei archivierten Völkern.
- `web/imkerei/src/lib/offline.ts`: `StoredHive.frequencyDays` (`saveHives` speichert `frequencyOf(h)`), `minimalHive` setzt daraus `settings.inspection` (calendarEnabled true, wird offline nie gesendet). Alte Schnappschüsse ohne das Feld haben keine `settings`.
- i18n de/en: `inspection.recordTitle`, `inspection.record.*`, `planNext.*`.
- Tests: neu `lib/prefill.test.ts`, `record-prefill.test.tsx` (AK 3–7), `nextDay` in `lib/schedule.test.ts`. Angepasst wurden erwartete hrefs `/record` (planning, overview, record-offline = AK 8) und die gespeicherten Schlüssel von `hives:` (lageplan, batch-offline, hive-offline).
- e2e: `planung.spec.ts` und `planung-offline.spec.ts` (Ablauf 3) sind nach AK 9 erweitert. Bestehende Abläufe erwarten jetzt den Titel „Durchsicht erfassen“ und nach dem Erfassen mit Netz die Volk-Seite statt der Detailseite (`recordPlanned`, beide Konflikt-Abläufe, `uebersicht.spec.ts`).
- Doku: README Imkerei (Route, Abschnitt „Durchsicht erfassen und die nächste planen“, Felder von `hives:`), `vos.go` (Völker-Liste nennt jetzt „Häufigkeit der Durchsicht“, de/en; nur Text), `docs/browserpruefung.md` (planung, planung-offline).
Prüfungen: ./scripts/check grün. Die ersten beiden Läufe waren rot, und zwar nur durch `web/app` `admin-modules-manage.test.tsx` (Timeout 5000 ms bei Load ~70–90; einzeln mit `--testTimeout=60000` grün, das Paket ist nicht angefasst). Der dritte Lauf bei geringerer Last war grün: imkerei 1340, app 858, alle Checks bestanden. `./scripts/browsercheck` über alle Abläufe: grün, Exit 0, 101 passed in 4 Projekten (360 px/Desktop, hell/dunkel), 0 Befunde, inklusive planung, planung-offline, volk-offline, bearbeiten-offline (Bericht in WT/.cache/browsercheck/run1).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung bzw. Präzisierung zur Spec: Übernommen wird nur, was die Art der Durchsicht anzeigt (`data_driven`: totalFrames, strength, honeyFrames, pollenFrames; `subjective`: strength, honeyStores, pollenStores). Sonst würde z. B. `totalFrames` bei `subjective` unsichtbar mitgesendet und wäre weder geprüft noch leerbar. `carriedObservations` liefert trotzdem alle sechs Felder (AK 1).
- Bei der Wahl der letzten Durchsicht werden auch Durchsichten mit wartendem Löschen übersprungen.
- `planNext` trägt zusätzlich `recorded` (die ID der erfassten Planung), damit ein noch nicht neu geladener Cache die gerade erfasste Planung nicht als „spätere offene Planung“ zählt.
- Mit Netz speichert `frequencyDays` den Server-Standard 7, wenn `settings` fehlt (wie `frequencyOf`). Nur alte Schnappschüsse ohne den Schlüssel führen zu „Häufigkeit nicht bekannt“.
- Die Karte meldet nach „Planen“ über die `role="status"` der Volk-Seite („Nächste Durchsicht für den … geplant.“ bzw. „Planung für … ohne Netz gespeichert …“). Nach „Jetzt nicht“ bleibt der Fokus nicht gesetzt.
- Parallel-Jobs: `planning.tsx` wurde nur in `Row` (Link) geändert. Angefasst wurden Testdateien, die Erwartungen auf `/edit` bzw. die Schlüssel von `hives:` hatten (planning, overview, record-offline, lageplan, batch-offline, hive-offline), nicht `test/helpers.tsx`. Mögliche Konflikte mit tests-wackelig-a29d liegen nur in diesen Zeilen.

## Runde 2
Status: FERTIG
Commits: 5c170c7 imkerei: shorter carried hint, clearer offline plan text
Geändert:
- `web/imkerei/src/locales/de.json`, `en.json` – `inspection.record.carriedField` nur noch „Übernommen.“ / „Carried over.“ (ohne Datum, das steht im Hinweis über dem Formular; der Punkt trennt es von der Feldbeschreibung, z. B. „Übernommen. Mit Bienen besetzte Rähmchen“); `planNext.unknown` verständlicher: „Ohne Netz kennt die App den Abstand der Durchsichten nicht – bitte Tag wählen.“ / „Without network the app does not know how often this hive is inspected – please choose the day.“
- `web/imkerei/src/pages/inspection-form.tsx` – `carriedHint` ohne Datumsparameter, Doc-Kommentar der Prop angepasst.
- `web/imkerei/src/app.tsx` – Kommentar, warum die `key`-Props bleiben.
- `web/imkerei/src/components/plan-next.tsx` – Kommentar zum unbedingten Aufruf von `useLocalPlans` (Hook-Reihenfolge).
- `web/imkerei/src/record-prefill.test.tsx` – erwartete Texte nachgezogen.
- `modules/imkerei/README.md` – beide Texte in der Beschreibung nachgezogen.
Prüfungen: auf Anweisung statt vollem ./scripts/check: `pnpm --filter @vereinos/imkerei test` grün (53 Dateien, 1340 Tests), `typecheck` grün, `./scripts/go-run go test ./modules/imkerei/...` grün, `./scripts/browsercheck --flow imkerei/planung` Exit 0 (.cache/browsercheck/20261103T201614Z), `--flow imkerei/planung-offline` Exit 0 (.cache/browsercheck/20261103T201650Z); Screenshot 360 px geprüft.
Review-Punkte:
- review-code-1 Nr. 1 (`key` an den Routen): begründet nicht übernommen, stattdessen Kommentar. Die Keys sind nötig: `/record` leitet eine nicht (mehr) offene Durchsicht per `<Navigate replace>` auf `/edit` um (inspection-form.tsx). React Router 7 erzeugt für jede Route ein `RenderedRoute` ohne Key an derselben Stelle (geprüft in `react-router` 7.18.4, `_renderMatches`), React würde also dieselbe Instanz von `InspectionEditPage` weiterverwenden – samt `openAtStart`-Ref, `carried`-State und Formularwerten aus dem Erfassen-Modus.
- review-code-1 Nr. 2 (`useLocalPlans` immer aufgerufen): behoben (Kommentar).
- UX-Auftrag Feldhinweis kürzer: behoben.
- UX-Auftrag `planNext.unknown`: behoben (de + en).
Hinweise für Reviewer: Kein Verhalten geändert, nur Texte und Kommentare. `prettier --check` meldet in inspection-form.tsx und record-prefill.test.tsx schon vor dieser Runde Abweichungen (nicht Teil von ./scripts/check), daher nicht angefasst.
