# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Web-Teil übersprungen, kein `web/node_modules`; der Diff ändert nichts unter `web/`)

Geprüft: Teil 1 der Spec, Commit 60f018d8a gegen `main`.

## Nachgemessen
Eigener Lauf, `main` und `HEAD` als `git archive`, Go-Image aus `scripts/go-run`, `--cpus=4`, `go test -count=1 -json ./...`, Pakete vorher übersetzt:

| | vorher | nachher |
|---|---|---|
| gesamt | 247 s | 105 s |
| finanzen/store | 99,3 s | 18,1 s |
| core/auth | 28,5 s | 7,8 s |
| vos-core | 45,3 s | 21,4 s |
| Testnamen mit Untertests | 16417 (16336 bestanden, 81 übersprungen) | 16444 (16363 bestanden, 81 übersprungen) |

Die Last schwankte stark (1-Minuten-Wert 8 bis 35), die Zeiten sind also nur grob vergleichbar. Kein Testname fehlt, kein Ergebnis hat gewechselt (UUIDs und Temp-Nummern durch Platzhalter ersetzt). Die 27 neuen Namen sind nur Tests der Testhilfen.

Akzeptanzkriterien: 1 erfüllt (nur `*_test.go` und `storetest`-Pakete, kein Produktivcode importiert eine Testhilfe), 2 bis 6 erfüllt. Die bewusst belassenen `Open`-Stellen passen zur Liste in `build.md`. Die Gegenprobe mit verfälschter Vorlage habe ich nicht wiederholt.

## Befunde
1. [niedrig] `core/internal/store/storetest/template_test.go:35` und `modules/{beitraege,chat,finanzen,imkerei,spenden}/internal/store/storetest/storetest_test.go:35` – `TestMigrated` verlangt `Perm() == 0o600` ohne Ausnahme für Windows, wo Go 0666 meldet. Mit lokalem Go unter Windows wären die sechs Tests rot (nicht ausgeführt, aus dem Code geschlossen; einzelne ältere Tests, z. B. `modules/chat/internal/store/store_test.go:95`, haben dasselbe Problem) → `runtime.GOOS != "windows" &&` ergänzen, wie in `core/internal/store/store_test.go:67`.
2. [niedrig] `core/internal/store/storetest/template_test.go:1` – Im Kern heißen die Dateien andersherum als in den Modulen: `template_test.go` enthält `TestReadClosed` und `TestMigrated`, `TestTemplate` steht in `storetest_test.go`. In den Modulen bedeutet `template_test.go` den Vorlagenvergleich → Kern-Datei z. B. `internal_test.go` nennen.

Urteil: OK
