# Web-Terminal Teil 21c: Oberfläche unter /verwaltung (#21)

## Ziel
Seit 21b gibt es den WebSocket `GET /api/v1/terminal`, aber keine Oberfläche dafür. Admins brauchen also weiter SSH. Danach öffnen Konten mit `core.terminal.use` unter `/verwaltung/terminal` ein Terminal im Browser: mit Bestätigung, verständlichen Zuständen und ohne Lockerung der CSP. Dazu kommen drei Nacharbeiten aus 21b, darunter der Fehlschlag beim ersten Start nach einem Update.

## Umfang
- **Kern, Vorprüfung:** Ein Browser kann den HTTP-Status eines gescheiterten WebSocket-Upgrades nicht lesen (nur `onerror`/1006). Deshalb gibt es neu `GET /api/v1/terminal/check` mit normaler Sitzung (kein Upgrade, kein Supervisor-Aufruf, keine Wirkung, `Cache-Control: no-store`). Antwort: `204`, sonst in dieser Reihenfolge `401`, `403 forbidden`, `503 supervisor_off`, `409 terminal_open`, `403 reauth_required`. Damit fragt die Oberfläche nur dann nach einer Bestätigung, wenn danach ein Start überhaupt möglich ist. Die Prüfung steht im `terminal.Manager` (gleiche Funktionen wie `ServeHTTP`). Doku in `docs/supervisor.md`.
- **Kern, Nacharbeiten aus 21b** (`core/internal/terminal`, `core/cmd/vos-core/terminal_wiring.go`):
  1. Vor `s.start` setzt `run` die Lese- und Schreib-Deadline über `http.ResponseController` auf jetzt + `createTimeout` + 10 s. Ein `POST /v1/terminals` mit Image-Import (bis 60 s) scheitert dann nicht mehr am `ReadTimeout`/`WriteTimeout` von 30 s, und auch die JSON-Fehlerantwort kommt noch an.
  2. `terminalStopWait` wird aus `deleteBudget + auditTimeout + Limits.Write` plus 5 s Puffer berechnet, statt fest 15 s.
  3. Die drei Goroutinen aus `pump` (WS lesen, pty lesen, Ping) hängen an einer `sync.WaitGroup`. `finish` wartet nach dem Schließen von pty und ws darauf, erst dann ist die Sitzung für `Manager.Wait` beendet.
- **Abhängigkeit:** `@xterm/xterm` (MIT, Freigabe durch den Maintainer am 2026-11-10), exakt gepinnt in `web/app/package.json`. Kein weiteres Addon, auch kein `addon-fit` oder `addon-webgl`. Spalten und Zeilen berechnen wir selbst: Zeichenzelle in der Terminal-Schrift messen, `ResizeObserver`, Größe entprellt als `{"type":"resize"}` senden. Gerendert wird mit dem DOM-Renderer.
- **CSP bleibt `default-src 'self'`**, ohne `unsafe-inline`, Nonce oder Hash. Problem: xterm 6 hängt `<style>`-Elemente mit Theme-Regeln ein (DomRenderer, je nach Version auch der Viewport, siehe xterm.js #4445), und die CSP blockiert sie. Lösung: Ein kleiner Shim (`web/app/src/terminal/styles.ts`) fängt diese Elemente ab, bevor xterm sie einfügt. Wo xterm sie einfügt, im Code der gepinnten Version nachsehen. Der Shim übernimmt den Text in ein `CSSStyleSheet` in `document.adoptedStyleSheets`, die CSP lässt konstruierte Stylesheets zu. Ändert xterm den Text, zieht der Shim nach. Beim Unmount entfernt er das Stylesheet. `xterm.css` kommt als statische Datei des Lazy-Chunks (`<link>`, also `'self'`). Style-Attribute setzt xterm über CSSOM, das ist erlaubt.
- **Bundle:** Die Seite `pages/admin-terminal.tsx` wird über `React.lazy` geladen. Nur Dateien unter `web/app/src/terminal/` dürfen `@xterm/xterm` importieren.
- **Seite** `/verwaltung/terminal` hinter `RequireRight anyOf={['core.terminal.use']}`. In der Verwaltungs-Navigation (`destinations.ts`) steht sie mit `anyOf: ['core.terminal.use']`, Symbol `SquareTerminal`. Zustände:
  `intro` → `checking` → (`reauth`) → `connecting` → `connected` → `ended(reason)`, außerdem `unavailable` (`supervisor_off`), `already_open` (409) und `error`. Ohne Recht zeigt die Seite die bestehende Forbidden-Seite.
  - `connecting` zeigt: „Terminal wird gestartet … beim ersten Mal nach einem Update bis zu einer Minute“.
  - Die Endgründe aus 21b bekommen je einen eigenen Text: `idle`, `max_duration`, `session_ended`, `account_locked`, `right_revoked`, `shutdown`, `exit`/`closed`. Alle übrigen Gründe und ein Close ohne `end`-Nachricht ergeben `error`.
  - Nach `session_ended` holt die Seite den Anmeldestatus neu, sodass `AuthGate` zur Anmeldung führt.
  - In `ended`, `already_open` und `error` gibt es „Neu verbinden“; das läuft wieder ab `checking`.
- **Bestätigung:** `useReauth(totp).withReauth(() => checkTerminal())`. Erst nach `204` öffnet die Seite `new WebSocket(wss|ws://<host>/api/v1/terminal)` mit `binaryType = 'arraybuffer'`. Eingaben gehen binär, Ausgaben kommen binär. Ist das Upgrade trotzdem gescheitert (Wettlauf), läuft `checking` einmal neu, um den Grund zu zeigen.
- **Tastatur und Barrierefreiheit:**
  - Das Terminal hat `aria-label`. Ein Schalter „Bildschirmleser-Modus“ setzt `screenReaderMode` von xterm.
  - Fokusfalle: Tab und Umschalt+Tab gehen an die Shell. **Esc und dann innerhalb einer Sekunde Tab bzw. Umschalt+Tab** verlässt das Terminal, wie in CodeMirror. Das Esc geht trotzdem an die Shell, der folgende Tab nicht. Umgesetzt mit `attachCustomKeyEventHandler`. Ein sichtbarer Hinweis über dem Terminal erklärt das (WCAG 2.1.2).
  - „Beenden“ ist ein normaler Knopf außerhalb des Terminals und schließt den WebSocket mit 1000.
- **Hell/Dunkel:** Das xterm-Theme kommt aus den Material-3-Tokens per `getComputedStyle`: Hintergrund `surface-container`, Text `on-surface`, Cursor `primary`, Auswahl aus den Tokens. Bei einem Wechsel des Themes setzt die Seite es neu. Keine festen Farben, der Test `no-fixed-colors` bleibt grün. Die ANSI-Palette bleibt die von xterm.
- **360 px:** Hinweis, dass das Terminal auf dem Handy nur eingeschränkt nutzbar ist (Bildschirmtastatur, wenig Spalten). Die Seite funktioniert trotzdem und hat keinen waagrechten Überlauf außerhalb des Terminals.
- **i18n:** Alle Texte unter `admin.terminal.*` und `nav.terminal`, Quelle de und en.
- **Entwicklung:** In `vite.config.ts` bekommt der Proxy `/api` `ws: true`.
- **Browserprüfung** (`web/e2e/flows/core/terminal.spec.ts`): Der `--core`-Lauf hat keinen Supervisor.
  1. Echter Ablauf bis „nicht verfügbar“ (`503 supervisor_off` von `check`).
  2. Zweiter Teil mit Fake: `page.route` beantwortet `check` mit `204`, `page.routeWebSocket` (Playwright) spielt den Server. Er sendet Ausgabe, nimmt Eingabe und Resize an und endet mit `{"type":"end","reason":"idle"}`. Dabei gilt die echte CSP der Kern-Seite.
  Geprüft wird das in 360 px und auf dem Desktop, hell und dunkel, mit axe.
- **Doku:** `docs/supervisor.md` (Oberfläche, `check`, Nacharbeiten), `docs/browserpruefung.md` (Ablauf Terminal mit Fake).

## Nicht im Umfang
Übernahme einer zweiten Sitzung statt `409`. CLI `vos terminal`. Supervisor-Befehle im Terminal (21d). WebGL-Renderer, Fit-Addon, Hochladen und Herunterladen von Dateien, Suche, Kopieren per Kontextmenü (Browser-Standard reicht). Übersetzungen außer de und en.

## Akzeptanzkriterien
1. `GET /api/v1/terminal/check` liefert in einem tabellengetriebenen Go-Test: ohne Sitzung `401`, ohne Recht `403 forbidden`, ohne Supervisor `503 supervisor_off`, bei offener Sitzung `409 terminal_open`, nicht frisch `403 reauth_required`, sonst `204`. Dabei kommt kein Aufruf am Fake-Supervisor an.
2. Go-Test: Der Fake-Supervisor verzögert `POST` um 2 s, der Server läuft mit `ReadTimeout`/`WriteTimeout` von 1 s. Das Upgrade gelingt, die Sitzung läuft. Bei einem verzögerten `503` kommt die JSON-Antwort beim Client an.
3. Go-Test: `terminalStopWait` ist größer als `deleteBudget + auditTimeout + Limits.Write`. Nach `Manager.Wait` läuft keine Goroutine der Sitzung mehr (Zähler-Hook oder Vergleich mit `runtime.NumGoroutine`).
4. Vitest mit Fake-WebSocket: Die Seite durchläuft `intro` → `checking` → `connecting` → `connected` → `ended`. Bei jedem Endgrund aus der Liste steht der passende Text. `409` zeigt `already_open`, `503 supervisor_off` zeigt `unavailable`. Bei `reauth_required` öffnet sich der Bestätigungsdialog, Abbrechen führt zurück zu `intro`.
5. Vitest: Ohne `core.terminal.use` fehlt der Navigationseintrag, und die Route zeigt Forbidden. Ein Wächter-Test stellt sicher, dass `@xterm/xterm` nur unter `src/terminal/` importiert wird und die Seite per `lazy` eingebunden ist.
6. Vitest für den Shim: Ein von xterm erzeugtes `<style>` landet nicht im DOM, sein Text steht in `document.adoptedStyleSheets`, eine Textänderung wird übernommen, nach dem Unmount ist das Stylesheet weg.
7. Vitest: Esc und dann Tab innerhalb einer Sekunde verschieben den Fokus aus dem Terminal. Tab allein geht an die Shell (`\t` im WebSocket).
8. `./scripts/browsercheck --core`: Der Ablauf Terminal ist grün (360 px und Desktop, hell und dunkel), ohne CSP-Verstoß, ohne Konsolenfehler und ohne axe-Befund. Auf anderen Kern-Seiten wird kein xterm-Chunk geladen.
9. Der Kern liefert weiter genau `default-src 'self'; frame-ancestors 'none'` (bestehender Test unverändert).
10. `packaging/notices` und `packaging/sbom` führen `@xterm/xterm` mit MIT ohne Eintrag in `exceptions.txt` (Probelauf wie in `scripts/release` oder Test).
11. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Für jeden Start gelten weiter Recht, frische Bestätigung und Origin-Prüfung des WebSockets (21b). `check` ist nur lesend und verrät ohne Recht nichts über den Supervisor.
- Ein- und Ausgaben bleiben im Speicher des Tabs: kein `localStorage`, keine Logs, keine Telemetrie. Der Schalter für den Bildschirmleser-Modus ist keine personenbezogene Angabe. Wir speichern ihn trotzdem nicht.
- Keine neue Datenart, keine neue Löschfrist.
- Neue npm-Abhängigkeit: exakt gepinnt, Lizenz in `LICENSE-3RD-PARTY` und SBOM, Begründung im Commit (Maintainer-Freigabe).

## Bedienung
Kein Assistent, eine Einstiegskarte (`intro`) mit Laien-Hinweis: „Das Terminal ist für Fachleute. Befehle wirken sofort auf den Verein, mit deinen Rechten. Was du nicht verstehst, tippe nicht ein.“ Darunter steht: höchstens 60 min, nach 15 min ohne Eingabe Ende, ein Terminal je Konto. Knöpfe „Terminal öffnen“ und „Jetzt nicht“ (zurück zu `/verwaltung`). Ein „Später“ entfällt, weil es nichts zu merken gibt.

## Vorbild
Cockpit: Terminal-Seite mit Neu-Verbinden nach dem Ende. Home Assistant „Terminal & SSH“: Warnhinweis vor dem Öffnen. CodeMirror 6: Esc+Tab, um das Feld zu verlassen. Bekannte Umgehungen zu xterm.js #4445 mit `adoptedStyleSheets`.

## Später
Übernahme einer zweiten Sitzung. `vos terminal` in der CLI. Hilfeseite `docs/hilfe/{de,en}/terminal.md`. Weitere Sprachen. Shim entfernen, sobald xterm selbst konstruierte Stylesheets nutzt.
