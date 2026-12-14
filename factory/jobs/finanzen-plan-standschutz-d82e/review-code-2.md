# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (selbst gelaufen, "all checks passed", 0 skipped)

## Prüfung der Nacharbeit
1. Ursache: plausibel und vollständig. Ein `fetch` in `page.evaluate` ohne gelesenen Body hält die Anfrage offen, `networkidle` kommt nicht, und jedes `vos.check` wartet das `navigationTimeout` von 20 s. Das passt zu den Messungen (idle = 0 ms im ersten Projekt, ~20 s in den anderen). `await r.text()` mit Kommentar ist der richtige Fix. Weitere `fetch`-Stellen in `web/e2e/flows/`:
   - `imkerei/lager.spec.ts:138` und `imkerei/bestandsbuch.spec.ts:35` lesen nur Status und Header, nicht den Body. Dasselbe Muster, aber ohne Folgeprüfung mit `vos.check` unmittelbar danach nachgewiesen. Nur nennen: bei Gelegenheit `await r.text()` ergänzen.
   - `spenden/steps.ts` liest überall `.json()` oder prüft `r.ok`. Bei den PUT/POST-Aufrufen mit `r.ok` ohne Body-Lesen gilt dasselbe wie oben (nur nennen).
2. Lock: Die frühere Version (`?version=<first>`) und die Druckansicht liegen jetzt nach dem Lock. Sie lesen nur eine beschlossene, unveränderliche Version. Die Seite wird vorher nicht neu geladen, der Link `showVersion first` bleibt also vorhanden. Ein Nachtrag eines anderen Projekts ändert `first` nicht, und die Zeilen der Version `first` sind per Trigger fest. Kein Wettlauf. `first` wird mit `let` außerhalb gesetzt und ist nach dem Lock immer belegt, weil der Lockblock bei Fehlern wirft.
3. Zeitlimit: wieder 240 s, Rechnung im Kommentar (4 × 5 s Lock plus Schritte außerhalb, Faktor 10 unter Last bleibt unter dem Limit). Nachvollziehbar, durch die Messung gedeckt.
4. Abgleich mit main: Version 2026.11.46 in `module.json`, README (Stand und "Pflicht seit") und Verfahren (Abschnitt 14, Änderungsverzeichnis nach 2026.11.44) stimmig, keine Konfliktmarker. In `budgetnext_test.go` senden beide `SetBudgetLines`-Aufrufe (Zeile 72, 249) jetzt den Hash. Alle übrigen Aufrufer im Repo (`budgets_test.go`, `budgetcompare_test.go`, `budgetseen_test.go`, API-Aufruf in `budgets.go`) übergeben einen Hash. Kein Aufrufer ohne Hash.
5. Kleinigkeiten: Race-Test-Kommentar ("-count=20"), `it.each` um "change" und der Kommentar im Fake-Server sind vorhanden und sinnvoll. Das `scrollIntoView` vor dem Foto ist eine kleine, verständliche Ergänzung.

## Befunde
1. [niedrig] web/e2e/flows/imkerei/lager.spec.ts:138, bestandsbuch.spec.ts:35 – `fetch` in `page.evaluate` ohne gelesenen Body (gleiche 20-s-Falle) → in einem eigenen Backlog-Punkt `await r.text()` ergänzen, ebenso den Hinweis in `docs/browserpruefung.md` oder eine Warnung in `check.ts` bei `networkidle`-Timeout. Nicht Teil dieses Jobs.

Urteil: OK
