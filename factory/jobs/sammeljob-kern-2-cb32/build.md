## Runde 1
Status: FERTIG
Commits: 054c7ed core: monotonic refusal throttle, terminal check timeout, test fixes
Geändert:
- `core/internal/ingress/refusal.go` – `refusalLog.base`, `last` = `now.Sub(base)`+1; Konstante `refusalClockBack` (1 min) für „Uhr zurück“, sonst unverändert (CAS + `Swap(0)`, kein Lock/Timer).
- `core/internal/ingress/proxy.go` – setzt `base` beider Zähler beim Anlegen des `module` aus `p.now()`.
- `core/internal/ingress/refusal_test.go` – bestehende Tests setzen `base`; neu `TestRefusalLogClockBack` (Kriterium 1) und `TestRefusalLogMonotonic` (Kriterium 2: `last == now.Sub(base)+1`, zweite Zeile nach `base` − `refusalInterval`).
- `core/internal/terminal/terminal.go`, `session.go` – `Limits.CheckTimeout` (Standard 5 s) in `withDefaults`; `check()` nimmt es statt `Check`.
- `core/internal/terminal/terminal_test.go` – `fakeSessions.checkDelay`; `TestLimitsDefaults`, `TestSlowCheckKeepsSession` (Check 100 ms, Prüfung 300 ms → Sitzung läuft bis MaxDuration, keine Warnung; mit dem alten Code schlägt er mit „context deadline exceeded“ fehl, geprüft).
- `core/internal/terminal/terminaltest/terminaltest.go` – Kanal `initDone` (auch bei Accept-/Lesefehler geschlossen), `WaitInit(t) (byte, string)` mit 10 s, intern `waitInit` mit Zeitlimit für den Test; Kommentar an `Init()`.
- `core/internal/terminal/terminaltest/terminaltest_test.go` – neu: Init-Rahmen 200 ms nach dem Verbinden; Zeitlimit ohne Init-Rahmen (mit `testing.TB`-Attrappe, die `Fatal` aufzeichnet).
- `core/cmd/vos-core/terminal_wiring_test.go` – beide Tests rufen `WaitInit` statt `WaitConnected`+`Init()` und prüfen Typ und nicht-leeren Token.
- `core/cmd/vos/supervisor.go`, `supervisor_actions.go`, `supervisor_test.go` – „is not a module ID“ (4 Stellen); `list` ohne `--json` mit leerer Liste: „vos-supervisor: no modules installed.“ auf stderr; Testfälle mit `x_y` und leerer Liste (mit/ohne `--json`).
- `docs/ingress.md` – Satz zur monotonen Uhr bei „Abweisungen gedrosselt“.
- `docs/cli.md` – `status <id>`: stderr-Hinweis bei `supervisor: off|unavailable`; `list`: Hinweis bei leerer Liste.
- `docs/supervisor.md` – Terminal-Prüfung: höchstens 5 Sekunden je Prüfung.

Prüfungen:
- `./scripts/check` – grün (web vorher `pnpm install --frozen-lockfile`).
- `go test -race -count=1 ./core/internal/ingress/ ./core/internal/terminal/...` in `golang:1` mit `CGO_ENABLED=1` (`docker run --rm`, das Alpine-Image hat kein cgo) – grün; zusätzlich `-race -count=200 -cpu 1,4,32 -run TestRefusalLog` – grün.
- Kriterium 5: `go test -count=50 -run 'TestTerminalWiring|TestTerminalEndsFromOutside' ./core/cmd/vos-core` (über `./scripts/go-run`), während parallel eine Schleife `go test -count=1 ./core/...` lief, bis der 50er-Lauf fertig war. Endgültiger Lauf: `ok … 158.3s`, Hintergrund 4 Runden, alle grün. Protokolle in `WT/.cache/wiring50d.log`, `WT/.cache/load-bg4*.log`. Zwei frühere Läufe (vor der Änderung an der Schwelle, siehe unten) waren für die Wiring-Tests ebenfalls 50/50 grün.

Review-Punkte: – (Runde 1)

Abweichung von der Spec (Teil 1), begründet:
- Die Spec sagt „ein negativer Abstand (`t-last < 0`) gilt als Zeile fällig“. Wörtlich umgesetzt fiel `TestRefusalLogConcurrent` durch (21 statt ≤ 7 Zeilen; Kriterium 2 verlangt, dass er grün bleibt): Ruft ein Aufrufer die Uhr kurz vor dem Gewinner der letzten Zeile ab, ist sein Abstand leicht negativ, und er bekäme eine eigene Zeile. Das passiert auch mit `time.Now` bei gleichzeitigen Abweisungen. Deshalb gilt erst ein Abstand unter −`refusalClockBack` (1 Minute) als „Uhr zurück“. Bei −10 s als Schwelle fiel der Test unter Last noch einmal durch (8 Zeilen): bei der Test-Uhr wurde ein Aufrufer mehr als 10 000 Ticks verdrängt. Kriterium 1 (T − 1 h → sofort eine Zeile, danach 10 s Ruhe) ist erfüllt; `TestRefusalLogClockBack` prüft auch, dass genau −1 min keine Zeile ergibt. Im Kern selbst greift die Regel nicht, weil `time.Now` monoton ist; sie betrifft nur Uhren aus `Options.Now`. Geht so eine Uhr um weniger als 1 Minute zurück, bleibt die Zeile höchstens 1 min + 10 s aus (bisher unbegrenzt).

Teil 3, zweite Ursache: Keine Hinweise gefunden. Mit `Check: 100ms` lief vorher auch das Zeitlimit der Prüfung auf 100 ms. Unter Last konnte es ablaufen, aber eine gescheiterte Prüfung lässt die Sitzung offen (nur Warnung). Eine 401 war darüber nicht möglich, und Teil 2 schließt diesen Weg ohnehin aus. Der 401 kam aus dem leeren Token vor dem Init-Rahmen.

Hinweise für Reviewer:
- `refusalClockBack` ist eine neue Konstante neben `refusalInterval`. Bitte die Begründung oben prüfen.
- Bei leerer Liste und `supervisor: unavailable` stehen beide Hinweise auf stderr, zuerst „no modules installed.“.
- `TestSessionEndToEnd` im Paket `terminal` nutzt weiter `Init()`. Dort liest der Test vorher Ausgabe und Größen, der Init-Rahmen ist also schon gelesen.
- Nichts in `modules/imkerei` oder `core/internal/mcp` geändert.
