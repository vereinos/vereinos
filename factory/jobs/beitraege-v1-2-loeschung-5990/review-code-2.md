# Code-Review Runde 2
Prüfungen: `go test -count=1 ./core/internal/erasure/...` – grün (Commit 2a7f6a13). Build meldet `./scripts/check` grün.
## Befunde
1. [niedrig] core/internal/erasure/erasure.go:676 – `since < ?` ist korrekt: `formatTime` schreibt RFC3339 ohne Bruchteil, `since` hat ganze Sekunden, Text- und Zeitvergleich stimmen überein. Die Begründung (Trigger mit Bruchteil wäre falsch, '.' < 'Z') ist stichhaltig; ein zu lange gehaltener Eintrag kostet nur einen wartenden Teil. Kein Handlungsbedarf.
2. [niedrig] core/internal/erasure/member_test.go:179 – `TestMemberModulePurgedSameSecond` prüft Verhalten (gleiche Sekunde bleibt, davor bleibt, danach weg) und läuft nacheinander auf derselben Zeile; zulässig. Kein Handlungsbedarf.
3. Kommentare (`eraseHooks`, `replayErasures`), `wrap-anywhere` am `<li>`, Texte `noAccount` (de/en) und Doku sind sachlich richtig und konsistent; `kept_modules` bleibt bewusst bei `<=`.
Urteil: OK
