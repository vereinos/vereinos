# Code-Review Runde 1
Prüfungen: ./scripts/check – laut build.md grün (Exit 0, shellcheck, Go-Tests inkl. neuer Tests, web); auftragsgemäß in dieser Runde nicht erneut gestartet. Diff und Testcode gelesen, gofmt/Logik manuell nachvollzogen.

## Befunde
1. [niedrig] `scripts/browsercheck:84,89` – Der Hash (`printf '%08x' "$sum"`) wird zweimal berechnet: einmal in `checkout`, einmal separat in `run`. Könnte stattdessen `hash=${checkout%%-*}` einmal berechnet und wiederverwendet werden → minimal einfacher, kein funktionaler Unterschied.

## Würdigung
- Korrektheit: Checkout-Kennung (`cksum` des absoluten Pfads + Ordnername, klein, auf `a-z0-9-` begrenzt, max. 40 Zeichen) ist deterministisch, portabel (POSIX `cksum`, `pwd -P`, `tr`) und erzeugt gültige Docker-Tags (beginnt mit Hex-Zeichen). Container/Netz tragen weiterhin die PID, zusätzlich den Checkout-Hash; `cleanup`/`trap` entfernen ausschließlich die eigenen drei Container und das eigene Netz, nie Images (kein `rmi`, kein `docker image prune`). Die Build-Wiederholung greift gezielt nur bei `snapshot.*does not exist` (einmalig), jeder andere Fehler bricht sofort mit Exit 2 ab – passt zum beschriebenen BuildKit-Rennen und ist nachvollziehbar begründet (keine Lock-Datei wegen Git-Bash-Fragilität).
- Tests: `core/cmd/vos-testcore/browsercheck_test.go` treibt das echte Skript mit einem Docker-Stub in zwei kopierten „Checkouts“ und prüft Verhalten statt Implementierung: unterschiedliche Tags je Checkout, `rm -f`/Netz nur mit eigenem Präfix, keine Image-Löschung, sowie eine Tabelle für die Wiederholungslogik (einmal/zweimal Snapshot-Fehler, anderer Fehler, Erstversuch) mit erwarteter Build-Anzahl. Deckt die Akzeptanzkriterien 1–3 sinnvoll ab; unter Windows übersprungen (`sh` nötig), konsistent mit vorhandenem Muster in `packaging/packaging_test.go`.
- Einfachheit/Ressourcen: keine neue Abhängigkeit, keine Schleifen-Polling-Patches über das Nötige hinaus, Stub-Docker ist minimal.
- Doku: `docs/browserpruefung.md` neu mit Abschnitt „Images, Container und Netze je Worktree“, Trace-Befehl und Fehlertabelle an die neuen Namen angepasst, `image-tag`-Datei dokumentiert. Konsistent mit Code.
- Konventionen: Shell-Stil passt zum bestehenden Skript, Kommentare erklären das Warum (Rennen zwischen Worktrees, BuildKit-Snapshot), Englisch im Code/Kommentaren, Deutsch in der Doku.

Urteil: OK
