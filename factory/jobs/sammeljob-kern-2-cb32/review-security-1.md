# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Ingress-Drosselung (`core/internal/ingress/refusal.go:38-51`, `proxy.go:232-233`): Im Kern ist `Options.Now` nicht gesetzt (`core/cmd/vos-core/main.go:745`, ebenso `vos-testcore`), also `time.Now` mit monotonem Anteil. `base` stammt aus derselben Uhr, `now.Sub(base)` nutzt dann nur den monotonen Anteil. Ein Sprung der Systemuhr (NTP, manuell) verändert `t` nicht; Warnungen lassen sich so nicht mehr unterdrücken.
- Abweichung `refusalClockBack` (1 min): Mit monotoner Uhr entstehen negative Abstände nur durch gleichzeitige Aufrufer, die die Uhr kurz vor dem Gewinner gelesen haben (Größenordnung µs bis ms). Diese bekommen keine Zeile; der Gewinner hat eine geschrieben, und die gezählten Abweisungen bleiben für die nächste Zeile im Zähler (`Swap(0)`). Ein Angreifer kann den Abstand nicht beeinflussen, die Schwelle unterdrückt also keine Warnung. Sie greift nur bei Test-Uhren aus `Options.Now`; dort ist das Ausbleiben auf höchstens 1 min + 10 s begrenzt (vorher unbegrenzt). Kein Überlauf: int64-ns ab `base` reicht für rund 292 Jahre. Module, die bei `Build` aus `prev` übernommen werden, behalten Zähler und `base`, neue setzen beides neu – konsistent.
- Speicher/Log: ein `time.Time` je Zähler mehr, keine neuen Log-Felder, keine personenbezogenen Daten.
- Terminal `CheckTimeout` (`terminal.go:78-88`, `session.go:370-392`): Ein Kontext von 5 s deckt `CheckSession` und `HasRight` zusammen ab. Die Prüfung läuft synchron in der Sitzungsschleife, eine hängende Prüfung blockiert sie also jetzt höchstens 5 s statt bisher bis zu 15 s. Gesperrtes Konto, beendete Sitzung und entzogenes Recht beenden das Terminal weiter bei der nächsten erfolgreichen Prüfung. Das Fail-open bei Prüffehlern (Terminal bleibt offen, Warnung) gab es schon vorher, es ist dokumentiert (`docs/supervisor.md`) und durch Höchstdauer und Leerlauf begrenzt. Durch die Änderung entsteht kein neuer Weg, eine Prüfung von außen zu verlangsamen. Ein `Check`, der kürzer als `CheckTimeout` gesetzt ist, lässt nur Ticker-Ticks fallen; es gibt keinen Stau.
- Test-Helfer `terminaltest` (`initDone`, `WaitInit`): nur Test-Code; der Kanal wird auf allen Wegen genau einmal geschlossen (Accept-Fehler, Lesefehler, Erfolg), kein doppeltes `close`. Kein Einfluss auf das Produktivverhalten.
- CLI-Texte (`core/cmd/vos/supervisor.go`, `supervisor_actions.go`): Die ID läuft weiter durch `printable()`, es gibt also keine Steuerzeichen-Injektion ins Terminal. Der neue stderr-Hinweis enthält keine Daten, und die `--json`-Ausgabe bleibt sauber.
- Doku (`docs/ingress.md`, `docs/cli.md`, `docs/supervisor.md`) passt zum Code.
- Keine neue Abhängigkeit, keine Migration, keine API- oder Rechteänderung, kein Modul-/Supervisor-Grenzbezug.
- Tests `go test -count=1 ./core/internal/ingress/ ./core/internal/terminal/... ./core/cmd/vos/`: grün.

Urteil: OK
