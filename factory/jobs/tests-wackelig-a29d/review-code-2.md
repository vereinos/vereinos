# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); stattdessen gezielt `./scripts/go-run go vet ./core/internal/inbox/...` (grün), `./scripts/go-run go test -count=30 -run 'TestConcurrent' ./core/internal/inbox/... -v` (grün, alle Durchläufe `PASS`), `./scripts/go-run gofmt -l core/internal/inbox/files.go` (keine Ausgabe, also formatiert).

## Befunde
Keine.

Geprüft:
- `scripts/flaky-repeat`: Logs liegen jetzt unter `root/.cache/flaky/run.XXXXXX`; `.cache/` ist in `.gitignore` erfasst (Zeile 3), also kein Risiko, Logs zu committen. Aufräumen bei grünem Lauf (`rmdir "$logs"`) und Dokutext in `docs/tests-unter-last.md` passen zueinander.
- `core/internal/inbox/files.go` `moveIn`: Die neue `for try := range tries`-Schleife (Go 1.27, `range` über int erlaubt) ist verhaltensgleich zur vorherigen `for i := 0; ;`-Schleife: fünf Rename-Versuche, Schlaf von 10/20/40/80 ms jeweils vor Versuch 2–5 (vorher nach Versuch 1–4, gleiche Gesamtzeit und gleiche Reihenfolge der Ereignisse), Erfolg bricht sofort ab, ein per `openChecked` erkanntes Parallel-Delivery bricht sofort mit `false, nil` ab, nach dem letzten Fehlversuch wird `sha256` und `tries` geloggt (keine Dateinamen, keine personenbezogenen Daten) und der letzte Fehler mit `%w` eingepackt zurückgegeben. Der vorhandene tabellengetriebene Test (`files_test.go:39`) mit einstellbarer `rename`-Funktion deckt „immer verweigert“ (→ eingepackter Fehler) weiterhin ab; `TestConcurrentDeliverSameKey`/`TestConcurrentOpen` liefen 30× grün.
- `web/app/src/test/render.tsx`: Der neue Kommentar erklärt knapp das Warum von `vi.unstubAllGlobals()` (jeder Test startet mit eigenem `stubApi()`), keine Verhaltensänderung, kein überflüssiger Kommentar.
- `docs/tests-unter-last.md`: Beschreibung des Ablageorts der Log-Ausgaben aktualisiert und passt zum neuen Skriptverhalten.

Urteil: OK
