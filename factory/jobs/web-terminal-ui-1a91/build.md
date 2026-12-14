## Runde 1
Status: FERTIG
Commits: 7013cc3 terminal: web terminal page under /verwaltung (21c)
Geändert:
- `core/internal/terminal/terminal.go` – `CheckPath` und `serveCheck` (Reihenfolge 401 → 403 forbidden → 503 supervisor_off → 503 terminal_unavailable beim Herunterfahren → 409 terminal_open → 403 reauth_required → 204, kein Supervisor-Aufruf, kein Audit); Sitzung und Recht als gemeinsame Hilfsfunktion `principal` für WebSocket und Prüfung; `CleanupBudget()` = deleteBudget + auditTimeout + Limits.Write; Zähler `pumping` für Tests.
- `core/internal/terminal/session.go` – Lese-/Schreib-Deadline jetzt + createTimeout + 10 s am Anfang von `run` (vor dem Audit und `s.start`); die drei Goroutinen aus `pump` laufen über `goPump` an einer `sync.WaitGroup`, `finish` wartet nach dem Schließen von pty und ws darauf.
- `core/cmd/vos-core/terminal_wiring.go` – `terminalStopWait(m)` = `m.CleanupBudget()` + 5 s statt fest 15 s.
- `core/internal/terminal/terminaltest/terminaltest.go` – `CreateDelay` (verzögertes POST) und `Requests()` (alle Aufrufe).
- Tests Go: `TestCheck` (tabellengetrieben, inkl. Reihenfolge-Fälle, 0 Aufrufe am Fake-Supervisor, kein Audit), `TestStartOutlastsServerTimeouts` (POST 2 s, Server 1 s: Upgrade und Sitzung laufen; verzögertes 503 kommt als JSON an), `TestNoGoroutinesAfterWait`, `TestCleanupBudget`, POST auf `check` → 405; in `vos-core` `TestTerminalStopWait` und `TestTerminalCheckWiring` (204 über den echten Handler).
- `web/app/src/terminal/` – `terminal-view.tsx` (einzige Stelle mit xterm, DOM-Renderer, kein Addon, eigene Spalten/Zeilen per Zellmessung + ResizeObserver, entprellt), `styles.ts` (Style-Shim → adoptedStyleSheets), `keys.ts` (Esc+Tab), `theme.ts` (Tokens, Theme-Wechsel per MutationObserver), `size.ts`, `terminal.css` (Kompositionsansicht mit Tokens statt fester Farben aus xterm.css); je ein Test.
- `web/app/src/pages/admin-terminal.tsx` + Test – Seite mit allen Zuständen, Bestätigung, Wettlauf-Neuprüfung, Beenden mit 1000, Neu verbinden, Bildschirmleser-Schalter (nicht gespeichert).
- `web/app/src/lib/terminal.ts` + Test – Pfade, Recht, `checkTerminal`, WS-URL, Endgründe.
- `web/app/src/app.tsx` – Route per `React.lazy` hinter `RequireRight anyOf=['core.terminal.use']`.
- `web/app/src/components/destinations.ts` – Eintrag `nav.terminal`, `SquareTerminal`, `anyOf: ['core.terminal.use']` in `ADMIN_TILES` (siehe Hinweise).
- `web/app/src/terminal-boundary.test.ts` – Wächter: xterm nur unter `src/terminal/`, `src/terminal/` nur aus der Seite, Seite nur per `lazy`.
- `web/app/src/locales/{de,en}.json` – `nav.terminal`, `admin.terminal.*`.
- `web/app/src/test/{setup,media}.ts` – jsdom-Ergänzungen: `adoptedStyleSheets`, `matchMedia.addListener` (nutzt xterm), `getContext` still auf null.
- `web/app/src/admin-area.test.tsx` – eine Kachel mehr (11 statt 10).
- `web/app/vite.config.ts` – Proxy `/api` mit `ws: true`.
- `web/app/package.json`, `web/pnpm-lock.yaml` – `@xterm/xterm` 6.0.0 exakt.
- `web/e2e/flows/core/terminal.spec.ts` – echter Ablauf bis `supervisor_off`, dann Fake mit `page.route` + `page.routeWebSocket`; prüft auch, dass auf `/verwaltung` kein Terminal-Chunk lädt.
- `web/e2e/src/check.ts` – `vos.expectAnswer(pfad, status)`: absichtlich provozierte Fehlerantwort (hier 503 supervisor_off) ist kein HTTP-/Konsolen-Befund.
- `docs/supervisor.md` (Vorprüfung, Deadlines, Stop-Wartezeit, WaitGroup, neuer Abschnitt Oberfläche), `docs/browserpruefung.md` (`expectAnswer`, Ablauf `core/terminal`).
Prüfungen: ./scripts/check – grün (Log `.cache/check.log`). Zusätzlich `go test -race -count=3 ./core/internal/terminal/...` und `-race -run Terminal ./core/cmd/vos-core/` im Image `golang:1` grün (`.cache/race.log`; das Alpine-Image hat kein cgo). `./scripts/browsercheck --core` grün, 48/48 inkl. `core/terminal` in allen vier Darstellungen, CSP `default-src 'self'; frame-ancestors 'none'`, keine Befunde (Bericht `.cache/browsercheck/20261110T135456Z`, Log `.cache/browsercheck-core.log`). Probelauf wie in `scripts/release`: `pnpm list --prod …` → `packaging/notices` mit `exceptions.txt` Exit 0, `== @xterm/xterm 6.0.0 (npm)` mit LICENSE; `packaging/sbom` führt `pkg:npm/%40xterm/xterm@6.0.0` mit Lizenz MIT und SHA-512 aus dem Lockfile (`.cache/LICENSE-3RD-PARTY.probe`, `.cache/sbom.probe.json`). `exceptions.txt` unverändert.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Navigation:** Die Spec sagt „Verwaltungs-Navigation (destinations.ts)“. `ADMIN_DESTINATIONS` hat schon fünf Ziele, mehr hält die M3-Leiste unter 600 px nicht (Test `admin-inbox.test.tsx` erzwingt ≤ 5). Deshalb steht das Terminal in `ADMIN_TILES` derselben Datei (Kachel auf `/verwaltung`) mit Symbol, Recht und Text wie gefordert. Vitest prüft: ohne Recht keine Kachel, Route zeigt Forbidden.
- **Shim:** Statt nur `createElement` zu markieren, patcht er während der Lebenszeit des Terminals `Node.prototype.appendChild`, leitet aber nur `<style>`-Elemente um, die über `document.createElement` entstanden sind **und** in den Container des Terminals gehängt werden; alles andere geht normal durch (Test). Gepinnte Stellen: `Viewport.ts` (Zeile ~79) und `DomRenderer.ts` (~138, ~158) in 6.0.0, alle mit `appendChild`. Textänderungen per `MutationObserver` (asynchron, vor dem nächsten Frame).
- **Check-Reihenfolge:** zusätzlich `503 terminal_unavailable`, wenn der Kern herunterfährt (wie beim WebSocket); nicht in der Spec, aber sonst hätte `check` 204 gesagt und das Upgrade 503.
- **`expectAnswer` in der Browserprüfung:** Ohne das meldet die Prüfung das gewollte `503 supervisor_off` als HTTP- und Konsolenbefund. `allow.ts` ist laut Doku nur für echte Fehler mit Folgejob; daher ein enger, dokumentierter Mechanismus je Ablauf (Pfad + Status), analog zu `vos.offline()`.
- **Wettlauf:** Scheitert das Upgrade nach `204`, prüft die Seite einmal neu; sagt die Prüfung wieder `204`, zeigt sie `error` statt eines zweiten Startversuchs (ein zweiter Start könnte erneut eine Minute dauern).
- **Nach dem Ende** bleibt das Terminal mit der letzten Ausgabe sichtbar, aber ohne Eingabe (`disableStdin`), wie bei Cockpit.
- `TestNoGoroutinesAfterWait` schlug ohne `pumps.Wait()` in meinem Gegenprobe-Lauf nicht zuverlässig fehl (die Goroutinen enden meist vor DELETE/Audit); er sichert das Verhalten ab, ist aber kein harter Rückfall-Detektor. `TestStartOutlastsServerTimeouts/error_answer` schlägt ohne die Deadline zuverlässig fehl (EOF).
- `Terminal.strings` (Name des Eingabefelds, „zu viel Ausgabe“) kommen aus i18n; xterm hält sie statisch.

## Runde 2 (Kleinkram)
Status: FERTIG
Commits: 7f7b316 terminal: safe OSC 8 links, plainer texts, sharper leak test
Geändert:
- `web/app/src/terminal/links.ts` (neu) – eigener `linkHandler` für OSC-8-Links: nur `http:`/`https:` (über `new URL`), `allowNonHttpProtocols: false`, Öffnen per `window.open(url, '_blank', 'noopener,noreferrer')` nach übersetzter Rückfrage.
- `web/app/src/terminal/links.test.ts` (neu) – Tabellentest: `javascript:` (auch gemischte Schreibung), `data:`, `file:`, `vbscript:`, `mailto:`, protokollrelativ und Unsinn werden weder erfragt noch geöffnet; https nach Ja geöffnet, nach Nein nicht; Standard-Öffner mit `noopener,noreferrer`.
- `web/app/src/terminal/terminal-view.tsx` – setzt den `linkHandler`; neue Prop `linkQuestion(url)` für den Fragetext (über `handlers`-Ref, wie die übrigen Rückrufe).
- `web/app/src/pages/admin-terminal.tsx` – reicht `admin.terminal.openLink` als `linkQuestion` durch.
- `web/app/src/locales/de.json`, `en.json` – `admin.terminal.unavailable` ohne „vos-supervisor“ („Der Dienst für das Terminal läuft auf diesem Server nicht. Die Person, die den Server betreut, kann ihn einschalten.“); neu `admin.terminal.openLink`.
- `web/app/src/terminal/styles.ts` – Kommentar, warum der globale `appendChild`-Patch sicher ist (nur eigene `<style>` in `scope` umgeleitet, höchstens ein Terminal, altes TerminalView wird vor dem Neuverbinden abgebaut).
- `core/internal/terminal/terminal.go` – Kommentar an `serveCheck` nennt die volle Reihenfolge inkl. `503 terminal_unavailable` beim Herunterfahren.
- `core/internal/terminal/terminal_test.go` – `TestNoGoroutinesAfterWait` prüft zusätzlich die Stacks aller Goroutinen (`runtime.Stack`): nach `Wait` darf keine mit einem Frame in einer Methode von `session` übrig sein (bis 1 s Nachlauf). Gegenprobe: eine absichtlich mit `go` statt `goPump` gestartete, schlafende Methode von `session` lässt den Test scheitern (Mutation danach zurückgenommen).
Prüfungen: ./scripts/check – grün (Protokoll `.cache/check-r2.log`). Beim ersten Lauf schlug `TestTerminalWiring` (`core/cmd/vos-core`, aus 21b/21c, hier nicht geändert) einmal mit 401 statt 200/403 fehl; einzeln 4× grün, auf unverändertem HEAD grün, zweiter Gesamtlauf grün. Vermutlich zeitabhängig unter Last – Kandidat für einen Folgeeintrag.
Review-Punkte:
- Security 1 (OSC-8-Links): behoben.
- Code 1 (Goroutinen-Test): behoben (Stack-Prüfung zusätzlich zum Zähler).
- Code 2 (Kommentar serveCheck): behoben.
- Code 3 (Kommentar styles.ts): behoben.
- UX 1 (vos-supervisor im Text): behoben.
- UX 2, UX 3, UI 1, UI 2: laut Reviews kein Änderungsbedarf, nicht geändert.
Hinweise für Reviewer: Die Rückfrage ist weiterhin `window.confirm`, aber mit übersetztem Text und der URL; xterm ohne Web-Links-Addon kennt nur OSC-8-Links, andere Link-Erkennung gibt es nicht.
