# Code-Review Runde 3
Prüfungen: ./scripts/check – nicht erneut ausgeführt (laut build.md grün, Protokolle .cache/check-merge.log, .cache/check-r3.log); gezielt `go test ./core/internal/modules/... ./core/internal/erasure/... ./core/internal/dataexport/...` und `go test -race` derselben Pakete – grün.

## Prüfung Merge-Commit efade74
`git diff main:core/cmd/vos-core/main.go` gegen den Worktree zeigt nur additive Änderungen: Import `erasure`, Goroutine `c.erasure.Run(ctx)`, Feld `erasure *erasure.Service`, `newErasure`/`SetBeforeAccountDelete` vor `newDataExport`, Feld `erasure:` in der Core-Struct. Nichts aus main (dataexport-Goroutine, -Feld, -Wiring) fehlt. Konfliktauflösung wie im Build-Protokoll beschrieben.

## Prüfung f0725b5
- `manage.go`: `pendingJob.added` wird in `start()` mit `time.Now()` gesetzt, bevor die Route entfernt wird; `recordEnd` hebt die an `Purged` gemeldete Zeit auf `max(FinishedAt, p.added)` an. Logik und Kommentar stimmen mit dem Ziel überein (ein vor der Jobannahme beendeter oder nie gemeldeter Purge soll den Eintrag in `erasure_kept_modules` nicht dauerhaft blockieren, aber ein später beendeter Purge bleibt bei seiner echten Zeit).
- `handler.go`: Doku-Update zu `Options.Purged` korrekt und konsistent mit der neuen Semantik.
- `manage_test.go` (`TestManagePurged`): deckt sowohl „finished vor added“ (Ergebnis ≥ `taken`) als auch „finished nach added“ (Ergebnis = `finished`) ab; prüft auch weiterhin die Fälle „purge failed“ und „data kept“ ohne Aufruf.
- `0028_erasure.sql`: Startwerte jetzt korrekt – ein Modul ohne Client wird aufgenommen, außer es gibt nach dem letzten `module.remove_requested` ein `module.job_finished` mit `action=remove`, `result=succeeded`, `purge=true`. Fehlgeschlagene oder nicht gemeldete Purges führen weiterhin zur Aufnahme (sicherer Fall).
- `erasure_test.go` (`TestMigrationKeepsRemovedModules`): deckt die relevanten Fälle ab, inkl. des Falls, in dem ein erfolgreicher Purge zu einer früheren Anfrage gehört, die nachfolgende Anfrage aber ohne Purge war – das Modul wird dann korrekt übernommen, da die Daten erneut da sein könnten.

Keine Befunde.

Urteil: OK
