# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 ist behoben. `serveShell` (confirm.go:278) wendet die Haltefrist nur bei `!c.closed.IsZero()` an. Während `run` läuft, liefert `GET` daher `200 confirmed` ohne `job`, und die CLI wartet weiter (supervisor_actions.go, `case "confirmed"`). `DELETE` ergibt `409 confirmation_closed`, weil der Zustand schon `confirmed` ist. Die CLI meldet dann bei Ctrl-C „a confirmed job continues“ statt „nothing was done“. `TestConfirmWhileStarting` deckt das mit `runs.block` ab, auch nach Ablauf von `confirmKeep` auf der Fake-Uhr.
- Neue Anfrage während des Starts: `Request` (confirm.go:131-134) gibt `ErrConfirmationPending` zurück, solange `closed` die Nullzeit hat. Der Zustand wird nicht ersetzt, und es bleibt bei genau einem Lauf.
- Bleibt das Terminal dauerhaft blockiert, wenn ein Start hängt? Nein. Das Fenster ist begrenzt: `StartJob` läuft über `Client.call` mit `context.WithTimeout(…, Timeout)` (3 s, jobs.go:117), und auch Dial und Antwortkopf haben Zeitlimits (client.go). `Audit.Append` läuft gegen SQLite mit `busy_timeout(5000)`. Nach `run` setzt `serveBrowser` immer `closeLocked` (confirmed oder failed), Panics ausgenommen. Endet die Sitzung, findet `byTerminal` sie wegen `ended` nicht mehr, und ein neues Terminal hat eine eigene Sitzung ohne Altlast. Die Blockade dauert also höchstens einige Sekunden und betrifft nur das eigene Terminal.
- Begrenzung je Terminal: `confirmGap` = 2 s auf `asked` greift erst nach der Pending-Prüfung, also auch nach `rejected`, `cancelled`, `expired` und `failed`. Eine Schleife aus `Request` und `DELETE` erzeugt so höchstens einen Dialog alle 2 s. `ErrTooSoon` wird zu `429 too_many_requests` (actions.go), die CLI meldet das verständlich. Die Prüfung läuft unter `m.mu` und ist daher frei von Wettläufen.
- Befund 2 aus Runde 1 (Dialog-Sperre) ist behoben. Der Schlüssel `[id, action, module, all]` sperrt „Bestätigen“ nach jedem Öffnen und jedem Inhaltswechsel 1 s lang. Ein Wechsel ohne `confirm_closed` (volle Warteschlange) sperrt ebenfalls, weil die Sperre am Inhalt hängt, nicht an `open`. `run(true)` prüft `held` selbst, also wirkt die Sperre auch für Enter und Leertaste auf dem fokussierten Knopf, nicht nur für die Optik. Wechselt der Inhalt während eines Reauth-Dialogs, schickt die Wiederholung ID und Body der alten Anfrage. Der Server bindet beides und antwortet `409`, B wird also nicht bestätigt.
- Zusammen mit der 2-s-Begrenzung kann die Shell den Inhalt höchstens alle 2 s wechseln, und jeder Wechsel sperrt 1 s lang. Ein einzelner Klick kurz nach dem Wechsel geht damit ins Leere.
- Bei den übrigen Prüfungen aus Runde 1 hat sich nichts geändert: Rechte, Origin, Bindung an Sitzung und Terminal, Frische, Body-Vergleich, `terminalPath`, Protokoll, Logs (nur IDs und Codes) und Lieferkette (keine neue Abhängigkeit).
- `go test` für `core/internal/terminal`, `core/internal/modules` und `core/cmd/vos` läuft grün.

Urteil: OK
