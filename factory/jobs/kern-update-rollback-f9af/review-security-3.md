# Security-Review Runde 3

## Befunde

Keine.

## Ohne Befund geprüft

- **TOCTOU der Platzprüfung (Befund 1 aus Runde 2):** behoben. `checkSpace` (core/cmd/vos-upgrade/run.go:613-620) legt `j.sizes` bei jedem Aufruf neu an und speichert je `<version>/<name>` die gezählte Größe, gedeckelt auf `f.limit`. `copyRelease` (run.go:466) übergibt genau diesen Wert als Limit an `copyBelow`. Die Schlüssel stammen auf beiden Seiten aus `releaseFiles(v)` mit demselben `filepath.Join(version, f.name)`. Ein fehlender Schlüssel ergäbe Limit 0, die Kopie würde also abgelehnt (fail-safe). Die Reihenfolge `checkSpace` → `copyRelease(To, From)` in `check()` (run.go:405-412) stellt sicher, dass die Größen vor jeder Kopie gesetzt sind.
- **Gewachsene Datei:** `copyBelow` lehnt zuerst über `fstat` (`Size() > limit`) ab. Wächst die Datei erst während des Kopierens, greift `io.LimitReader(f, limit+1)` mit `n > limit`. Beide Fälle enden als `errUnusable` → `bad_request`. root schreibt also höchstens die gezählten Bytes in den StateDir. Die Platzprüfung gilt damit auch gegen einen übernommenen Kern.
- **Neu aufgetauchte Datei:** `sizeBelow` liefert 0, wenn die Datei fehlt oder keine reguläre Datei ist. Taucht sie vor der Kopie mit Inhalt auf, ergibt Limit 0 + `LimitReader(…, 1)` → `bad_request`. Eine leere Datei wird zwar kopiert (0 Byte), fällt aber bei Signatur oder Prüfsumme durch. Fehlt sie weiterhin, gilt wie bisher `files_missing`. Eine geschrumpfte Datei kopiert weniger als gezählt und ist deshalb unkritisch.
- **Test:** Der neue Fall `package grew after the space check` hängt nach `freeSpace` 4 Byte an das Paket an und erwartet `refused`/`bad_request` ohne Änderung. Laut build.md schlägt die Gegenprobe mit `f.limit` fehl. `go test ./core/cmd/vos-upgrade/` ist grün.
- **`abortBeforeInstall`:** Die Semantik ist unverändert. Die drei ersetzten Blöcke (Snapshot gescheitert, Phase `installing` nicht schreibbar, `inflight` nicht schreibbar) waren identisch: `removeSnapshot`, `startOld`, `RemoveAll(workDir)`, `finish(Refused, snapshot_failed, stepSnapshot, -1)`. Die Funktion enthält genau diese Folge in derselben Reihenfolge, und jeder Aufrufer kehrt danach mit `return` zurück. Alle drei Aufrufe liegen vor `apt-get`.
- **Lieferkette:** keine neue Abhängigkeit.

Urteil: OK
