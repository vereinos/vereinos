# Browserprüfung: Ablauf-Tabelle in report.md über alle Abläufe und Projekte

## Ziel
Wer `./scripts/browsercheck` laufen lässt (meist ein Agent), liest `report.md`. Die Ablauf-Tabelle zeigt heute nur 3 Abläufe × 4 Projekte, obwohl `report.json` alle Läufe enthält (z. B. 84). Danach steht jeder gelaufene Ablauf in der Tabelle, mit Status je Projekt und einer Summenzeile, und `report.md` bleibt bei höchstens 40 Zeilen.

## Umfang
Ursache: `markdown()` in `web/e2e/src/report.ts` schreibt eine Zeile je Lauf und kappt hart mit `flows.slice(0, 12)`. 12 Zeilen sind genau 3 Abläufe × 4 Projekte (die ersten drei nach Sortierung). Bei heute rund 21 Abläufen × 4 Projekten passt eine Zeile je Lauf nie in 40 Zeilen.

Änderungen, nur in `web/e2e/src/report.ts`, `web/e2e/src/report.test.ts` und `docs/browserpruefung.md`:

1. **Matrix statt Liste:** eine Zeile je Ablauf, eine Spalte je Projekt. Kopf `| Ablauf | <projekt1> | … |`. Projekte = alle in `flows` vorkommenden Projektnamen, alphabetisch sortiert (heute desktop-dunkel, desktop-hell, mobile-dunkel, mobile-hell). Abläufe alphabetisch sortiert (`localeCompare`), ohne `selftest`. Das Schneiden auf 12 entfällt.
2. **Zellen:** `grün` (passed, 0 Befunde), `rot (n)` (failed oder n > 0 Befunde; n = Zahl der Befunde dieses Laufs), `–` (Ablauf lief in diesem Projekt nicht, z. B. bei Zeitlimit).
3. **Summenzeile** am Ende: `| **Summe** <g>/<t> grün | <g>/<t> | … |` – erste Zelle grüne Läufe/alle Läufe insgesamt, dann je Projekt grüne/gelaufene Abläufe.
4. **40-Zeilen-Grenze:** Reihenfolge der Wichtigkeit: Kopf/Fehler, Befunde, Tabellenzeilen mit mindestens einer nicht grünen Zelle, Summenzeile, übrige Zeilen des Fußes. Passt die ganze Tabelle nicht neben die Befunde (Befunde bekommen mindestens 5 Zeilen inkl. „… und N weitere“, sofern es so viele gibt), werden die durchweg grünen Abläufe zu **einer** Zeile unter der Tabelle zusammengefasst: `Grün in allen Projekten (N): imkerei/a, imkerei/b, …` (alle Namen, kommagetrennt, nicht gekürzt). So ist jeder gelaufene Ablauf in `report.md` genannt. Die vorhandene Raumberechnung (`room`) wird entsprechend umgestellt; das abschließende `slice(0, MAX_LINES)` bleibt als Sicherung.
5. Die Tabellenlogik als reine, exportierte Funktion (z. B. `flowTable(runs: Run[]): { rows: string[]; greenFlows: string[] }`), damit sie ohne Browser testbar ist. Reporter-Klasse, `summarize`, `report.json`-Format und Exit-Codes bleiben unverändert.
6. `docs/browserpruefung.md`, Abschnitt „Ergebnis“, Punkt `report.md`: ein Satz zur Tabelle (Ablauf × Projekt, Summenzeile, durchweg grüne Abläufe ggf. als eine Zeile).

## Nicht im Umfang
- Änderungen an Abläufen (`web/e2e/flows/**`), `allow.ts`, `check.ts`, `playwright.config.ts`, `scripts/browsercheck` – dort arbeiten parallel die Imkerei- und der Test-Stabilisierungsjob.
- Neues Format oder neue Felder in `report.json`.
- Spaltenreihenfolge nach `playwright.config.ts` (alphabetisch genügt).

## Akzeptanzkriterien
1. Unit-Test (`pnpm --filter @vereinos/e2e unit`, ohne Browser): 21 Abläufe (u. a. `imkerei/am-stand`, `imkerei/volk-offline`, `imkerei/sammel-offline`, `sdk/nav`) × 4 Projekte, alle grün → jede Ablauf-Bezeichnung steht in `report.md`, die Summenzeile lautet auf `84/84 grün`, `report.md` hat ≤ 40 Zeilen.
2. Unit-Test: dieselben 21 Abläufe, davon einer in einem Projekt rot mit vielen (z. B. 50) Befunden → seine Zeile steht in der Tabelle mit `rot (50)` in der richtigen Spalte und `grün` in den anderen, Summenzeile `83/84 grün`, Abschnitt „Befunde“ hat mindestens 5 Zeilen, alle übrigen 20 Abläufe sind genannt (Tabelle oder „Grün in allen Projekten“-Zeile), ≤ 40 Zeilen.
3. Unit-Test: ein Ablauf fehlt in einem Projekt → Zelle `–`, Summe zählt nur gelaufene Läufe.
4. Unit-Test: Abläufe in der Tabelle sind alphabetisch sortiert, auch wenn `runs` unsortiert übergeben wird; `selftest` erscheint nicht.
5. Wenige Abläufe (z. B. 2 × 4) → vollständige Tabelle mit allen Zeilen, keine Zusammenfassungszeile.
6. Bestehende Tests in `report.test.ts` und `allow.test.ts` bleiben grün (ggf. Erwartung an Zeilennummern anpassen, nicht an Inhalte); `pnpm --filter @vereinos/e2e typecheck` grün.

## Sicherheit & Datenschutz
Keine personenbezogenen Daten: die Tabelle enthält nur Ablauf- und Projektnamen sowie Zahlen. Keine neuen Abhängigkeiten. Nur Testwerkzeug, kein Laufzeitcode des Kerns oder der Module.

## Vorbild
Playwright-HTML-Reporter/JUnit-Zusammenfassung: Matrix Test × Projekt mit Summen. Übernommen: eine Zeile je Test, Projekte als Spalten, Summenzeile.

## Später
- Spaltenreihenfolge wie in `playwright.config.ts` (über `onBegin`).
- Dauer je Ablauf in der Tabelle bzw. in `report.json`.
