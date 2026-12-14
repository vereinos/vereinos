# Code-Review Konzept (gegen Codebasis und Stockkarte-Vorlage)

Geprüft: `konzept.md`, `spec.md` (Job 3a-i), `modules/imkerei` (Migrationen, Store, API, README), `~/stockkarte` (nur gelesen).

## Befunde

1. [niedrig] `spec.md` Z. 7 – Migrationsnummer `0013_harvests.sql` ist korrekt die nächste freie Nummer (`modules/imkerei/internal/store/migrations/` endet bei `0012_inspection_deletions.sql`). Kein Handlungsbedarf, nur zur Bestätigung festgehalten.

2. [niedrig] `spec.md` Z. 10–15 – Pfade und JSON-Formen (`POST /api/harvests`, `harvestHives:[{hiveId, framesTaken}]`, `PUT …/weight`, `.../finalize`, `.../reopen`) stimmen mit `harvest.schema.ts` und `harvests.controller.ts` der Stockkarte überein. `honeyAmountUnit`/`honeyPercentage` werden dort als optional geführt, die Spec verlangt Rundung auf 0,1 – im Vorbild nicht spezifiziert, aber unschädlich und sinnvoll präzisiert.

3. [niedrig] `spec.md` Z. 16 – Die Abweichung „Behandlungstag zählt mit“ gegenüber Stockkartes `withdrawalConflicts` (dort strikt `harvest.date > treatment.date`) ist im Konzept (Abschnitt 3, Zeile 30) und in der Spec klar als bewusste Abweichung benannt; Akzeptanzkriterium 4 deckt genau diesen Unterschied ab (Konflikt bei Behandlung am Erntetag). Stimmig.

4. [niedrig] `spec.md` Z. 17 – `store.ActionHarvest = "HARVEST"` existiert bereits in `internal/store/actions.go`, und der bestehende Test erwartet aktuell die Meldung „HARVEST actions are not supported yet“ (`actions_test.go:682`). Die Spec sieht die neue Meldung „HARVEST actions are created by finishing a harvest“ vor – das ist eine beabsichtigte Änderung des Testtexts, aber im Umfang nicht ausdrücklich als „bestehenden Test anpassen“ genannt. Vorschlag: in der Spec kurz erwähnen, dass der bestehende Platzhalter-Test/die Meldung ersetzt wird, damit „# skipped 0“ nicht an einem übersehenen alten Test scheitert.

5. [niedrig] `spec.md` Z. 19 – Pflicht-Endpunkte-Vorgabe folgt den bestehenden Mustern (`accessCTE`, `TestVosConformance`, `docs/datenschutz/imkerei.md` existiert bereits und wird nur ergänzt). Rollen-/Rechtekonventionen (404 bei fremdem Stand, 403 bei VIEWER) entsprechen den bei Durchsichten/Aktionen etablierten Mustern (`inspections.go`, `apiaries.go`).

6. [niedrig] Konzept Abschnitt 10 (Jobreihenfolge) – 3a-i vor 3a-ii, 3b parallel möglich, 3c-i nach 3a-i/3b: die Abhängigkeiten sind in der Codebasis nachvollziehbar (Chargen brauchen harvest_hives/Lagerposten). Jobgrößen wirken realistisch im Vergleich zu bisherigen Etappen-Schnitten (z. B. 1d-i, 2d-i) und den dort sichtbaren Migrationsgrößen.

7. [niedrig] Konzept Abschnitt 4, `stock_movements` – Spalte `created_by_sub` wird laut Konzept „nur neue Arten“ bekommen, aber die bestehende Tabelle (`0008_treatments.sql`) hat aktuell gar keine `created_by_sub`-Spalte; das ist konsistent mit „neu, nur bei Verkauf/Abfüllung“ (spätere Jobs 3c-i/3e-i), für 3a-i selbst nicht relevant, da `stock_movements` hier nicht verändert wird. Kein Handlungsbedarf für diesen Job.

8. [niedrig] Akzeptanzkriterien in `spec.md` (1–8) sind sämtlich prüfbar und maschinenlesbar formuliert (Statuswerte, Zahlen, HTTP-Codes, Zeitzone-Beispiel 23:30 Europe/Berlin, `PRAGMA foreign_key_check`). Kein Kriterium ist vage; „# skipped 0“ ist mit diesen Kriterien erreichbar.

Keine Befunde mit Schweregrad „hoch“ oder „mittel“: Konzept und Spec 3a-i sind in sich stimmig, decken sich mit den tatsächlichen Pfaden/Schemata aus `~/stockkarte`, mit der bestehenden Migrationsnummerierung, der `actions`-Tabelle, der Wartezeit-Logik der Behandlungen und den etablierten Code-Konventionen des Moduls (accessCTE, VOS-Pflichtendpunkte, Rollenmodell). Die Spec ist baufertig.

Urteil: OK
