# Code-Review Runde 3
Prüfungen: `./scripts/check` – nicht ausgeführt (laut Auftrag). Stattdessen gezielt:
- `./scripts/go-run gofmt -l core` – keine Ausgabe
- `./scripts/go-run go vet ./core/cmd/vos-upgrade/...` – keine Ausgabe
- `./scripts/go-run go test -count=1 ./core/cmd/vos-upgrade/...` – `ok`

## Befunde
Keine Befunde mit hoch/mittel.

1. [niedrig] `core/cmd/vos-upgrade/run.go:67-72,460-461` – `job.sizes` ist als `map[string]int64` mit Schlüssel `<version>/<name>` dokumentiert, der Code bildet den Schlüssel aber mit `filepath.Join(version, f.name)` (schreibt in `checkSpace`, liest in `copyRelease`, konsistent). Da `vos-upgrade` nur unter Linux läuft (`sys_linux.go`, `packaging/`), ist `/` als Trenner in der Praxis stets korrekt; der Kommentar könnte trotzdem direkt `filepath.Join` statt `/` nennen, um Leser nicht zu einem Zweifel an Windows-Pfaden zu verleiten.

## Prüfung der Review-Punkte aus Runde 2
- **TOCTOU der Platzprüfung (security, niedrig)**: `checkSpace` merkt sich je Datei die gezählte, bereits auf `f.limit` gedeckelte Größe in `job.sizes` (Schlüssel `version/name`); `copyRelease` übergibt diesen Wert statt `f.limit` als Limit an `copyBelow`. Eine zwischen Prüfung und Kopie gewachsene Datei überschreitet dieses engere Limit und endet als `bad_request` über den bereits bestehenden `errUnusable`-Zweig in `copyBelow`/`copyRelease` – kein neuer Fehlerpfad nötig. Für eine bei der Prüfung fehlende, aber vor dem Kopieren erschienene Datei liefert `sizeBelow` weiterhin 0; `copyBelow(0, …)` öffnet die nun vorhandene Datei, findet `fi.Size() > limit(0)` und meldet ebenfalls `bad_request` – deckt sich mit der Notiz in `build.md` und ist nachvollziehbar, da eine Datei mit Größe 0 ohnehin nie echten Inhalt hätte.
- **Drei gleiche Abbruch-Blöcke (code, niedrig)**: Die drei Stellen (Snapshot gescheitert, `setPhase` gescheitert, `inflight` nicht schreibbar) rufen jetzt alle `j.abortBeforeInstall()`; Reihenfolge und Wirkung (`removeSnapshot`, `startOld`, `RemoveAll(workDir)`, `finish(Refused, SnapshotFailed, stepSnapshot, -1)`) sind in allen drei Fällen identisch zur vorherigen, dreifach wiederholten Fassung – keine Verhaltensänderung, nur Zusammenfassung. Name und Kommentar der Funktion beschreiben den Zweck zutreffend.
- **Kommentar über `checkSpace` (code, niedrig)**: ergänzt um den Hinweis, dass die Größen je Datei auf ihr Limit gedeckelt sind und `copyRelease` nicht mehr kopiert als hier gezählt – passt zur tatsächlichen Umsetzung über `job.sizes`.

## Test
`TestRefusals/package grew after the space check` nutzt den neuen Fake-Hook `afterSpace` (läuft einmalig nach dem ersten `freeSpace`-Aufruf, setzt sich danach selbst auf `nil` – kein doppeltes Anhängen, falls `freeSpace` für Zustands- und Datenverzeichnis getrennt aufgerufen wird) und hängt 4 Byte an das neue Paket an, nachdem die Platzprüfung dessen Größe schon gezählt hat. Erwartet und geprüft wird `bad_request`, nichts geändert – deckt genau den TOCTOU-Fall ab. Die Gegenprobe (mit dem alten `f.limit` als Kopierlimit scheitert derselbe Testfall stattdessen mit `checksum_mismatch`, laut `build.md`) ist im Diff selbst nicht als eigener Testfall sichtbar, sondern als Beschreibung im Build-Protokoll; das ist für diese Runde ausreichend, da sie nur die Wirksamkeit der Änderung während der Entwicklung belegt, nicht ein dauerhaft zu haltendes Verhalten.

Urteil: OK
