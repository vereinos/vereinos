# Kern: kleine Folgen 2 (Ingress-Uhr, Terminal-Prüfung, flackernder Test, vos-supervisor-Texte)

## Ziel
Vier kleine Befunde aus Reviews. Springt die Systemuhr zurück, kann die gedrosselte Ingress-Warnung stundenlang ausbleiben. `TestTerminalWiring` scheitert unter Last ab und zu mit 401. Die Terminal-Prüfung nimmt ihr Intervall auch als Zeitlimit. Einige Texte und die Doku von `vos-supervisor` sind ungenau. Danach erscheint die Warnung verlässlich, der Test ist stabil, Intervall und Zeitlimit sind getrennt und die Texte stimmen.

## Umfang
**Teil 1 – Ingress-Drosselung mit monotoner Uhr (`core/internal/ingress/refusal.go`, `proxy.go`)**
- `refusalLog` speichert nicht mehr `UnixNano`, sondern den Abstand zu einem festen Startpunkt: Feld `base time.Time`, gesetzt beim Anlegen des `module` aus `m.now()` (mit monotonem Anteil bei `time.Now`). `last` hält `now.Sub(base)` in ns **+ 1**, damit 0 weiter „noch keine Zeile“ heißt.
- Zusätzlich gilt ein negativer Abstand (`t-last < 0`) als „Zeile fällig“. Das deckt Uhren ohne monotonen Anteil ab (Test-Uhr aus `Options.Now`). Sonst bleibt alles, wie es ist: kein Lock, kein Timer, CAS + `Swap(0)`, Meldung und Felder.
- `docs/ingress.md`, Punkt „Abweisungen gedrosselt“: ein Satz dazu, dass ein Sprung der Systemuhr die Drosselung nicht verlängert.

**Teil 2 – Terminal: `Limits.CheckTimeout` (`core/internal/terminal/terminal.go`, `session.go`)**
- Neues Feld `CheckTimeout time.Duration` in `Limits` („wie lange eine Prüfung höchstens dauern darf“), Standard 5 s, in `withDefaults` ergänzt. `session.check()` nimmt `m.limits.CheckTimeout` statt `m.limits.Check`. Der Kommentar an `Check` sagt nur noch „wie oft“.
- `newTerminalCore` im Wiring-Test setzt weiter nur `Check: 100ms`. `CheckTimeout` bleibt beim Standard.

**Teil 3 – Ursache für 401 in `TestTerminalWiring` (`core/internal/terminal/terminaltest/terminaltest.go`)**
- Gefundene Ursache: `Agent.serve` schließt `connected` direkt nach `Accept`, **bevor** der Init-Rahmen gelesen ist. `WaitConnected` + `Init()` kann deshalb einen leeren Token liefern. Dann schickt der erste Subtest `Bearer ` und bekommt 401 statt 200. Das passt zum Befund „401 statt 200/403“. Dieselbe Lücke betrifft `TestTerminalEndsFromOutside` (Zeile ~263).
- Lösung: neuer Kanal `initDone`, der nach dem ersten Rahmen geschlossen wird (auch bei Lesefehler). Neue Methode `WaitInit(t) (byte, string)` wartet höchstens 10 s darauf und bricht sonst mit `t.Fatal` ab. Die beiden Wiring-Tests rufen `WaitInit` statt `Init()`. `Init()` bleibt für bestehende Aufrufer erhalten.
- Gibt es beim Bauen Hinweise auf eine zweite Ursache (etwa `check()` beendet die Sitzung), wird das in `build.md` vermerkt. Teil 2 schließt den Timeout-Weg ohnehin aus.

**Teil 4 – vos-supervisor-Kleinkram (`core/cmd/vos/supervisor.go`, `supervisor_actions.go`, `docs/cli.md`)**
- An allen vier Stellen „%q is no module ID“ durch „%q is not a module ID“ ersetzen.
- `list` ohne `--json` und mit leerer Modulliste schreibt nach der Kopfzeile auf stderr „vos-supervisor: no modules installed.“ (wie bei `backup list`). Exit 0, stdout bleibt die Kopfzeile.
- `docs/cli.md`: In der Zeile zu `status <id>` steht der stderr-Hinweis bei `supervisor: off|unavailable` wie bei `list`. In der Zeile zu `list` kommt der Hinweis bei leerer Liste dazu.

Annahmen: keine Migration, keine neue Abhängigkeit, keine API-Änderung.

## Nicht im Umfang
- **403 nennt das fehlende Recht (API-weit, CLI allgemein):** Das ist zu groß für diesen Sammeljob. Es gibt ~34 Stellen mit `"forbidden"` in rund 25 Paketen, teils mit Alternativ-Rechten (z. B. `core.system.read` *oder* `core.modules.manage`). Dazu kämen ein Antwortformat, eine Frage zur Preisgabe und ein Umbau von `describe()`. Deshalb unter „Später“.
- Übernahme einer zweiten Terminal-Sitzung, CLI `vos terminal`, Hilfeseite, Style-Shim, Web-Links-Addon (bleiben im Backlog).
- Alles in `modules/imkerei` und `core/internal/mcp` (paralleler Job).

## Akzeptanzkriterien
1. Test `ingress` mit fester Uhr: Erste Abweisung zur Zeit T → Zeile. Abweisung bei T − 1 h (Uhr zurück) → sofort eine Zeile mit der Zählung seit der letzten. Weitere Abweisungen innerhalb von 10 s danach → keine Zeile.
2. Test mit echter Uhr (`time.Now`): Zwei Abweisungen kurz nacheinander ergeben eine Zeile, dieselbe Abweisung nach `refusalInterval` (über eine kürzere Test-Konstante oder `base` in der Vergangenheit) eine zweite. `last` wird nachweislich aus `now.Sub(base)` berechnet, nicht aus `UnixNano`. Die bestehenden Tests `TestRefusalLog*` sowie `TestActiveLimits`/`TestStreamLimits` bleiben grün, auch unter `-race`.
3. Test `terminal`: `Limits{}.withDefaults().CheckTimeout == 5s`. Ein Wert > 0 bleibt erhalten. Mit `Check: 100ms` und einem `Sessions`-Fake, der 300 ms für `CheckSession` braucht, bleibt die Sitzung offen und es gibt **keine** Warnung „checking the session failed“ (vorher: DeadlineExceeded).
4. Test `terminaltest`: `WaitInit` liefert Typ `Init` und den Token auch dann, wenn der Kern den Init-Rahmen erst 200 ms nach dem Verbinden schickt. Ohne Init-Rahmen schlägt `WaitInit` nach dem Zeitlimit fehl.
5. `go test -count=50 -run 'TestTerminalWiring|TestTerminalEndsFromOutside' ./core/cmd/vos-core` läuft parallel zu einem zweiten `go test ./core/...` grün durch. Der Ablauf steht mit Ergebnis in `build.md`.
6. Test `core/cmd/vos`: `vos-supervisor status x_y` und `backup list x_y` melden „is not a module ID“, Exit 2. `start`/`backup create` mit ungültiger ID ebenso. `list` mit `{"modules":[]}` gibt die Kopfzeile auf stdout und „no modules installed“ auf stderr aus, Exit 0. Mit `--json` steht nichts auf stderr.
7. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Teil 1 ändert nur die Zeitbasis. Der Speicher bleibt fest (ein `time.Time` mehr je Zähler), ins Log kommt nichts Neues. Ein Uhrsprung kann die Warnungen nicht mehr unterdrücken (Angreifer + NTP-Schritt).
- Teil 2: Das Zeitlimit bleibt begrenzt (5 s < Standard-`Check` 15 s). Eine Prüfung mit Fehler hält das Terminal weiter offen, wie bisher (Stabilität zuerst). Gesperrte Konten und beendete Sitzungen beenden es weiter sofort bei der nächsten Prüfung.
- Teil 3 ändert nur Test-Code. Teil 4 ändert nur Texte, es gibt keine neuen Daten.

## Später
- Fehlende Rechte maschinenlesbar in 403-Antworten des Kerns (z. B. `"needs": ["…"]`, bei Alternativen `"needs_any"`), ein gemeinsamer Helfer in `access`, danach `describe()` allgemein und `errStandForbidden` entfernen. Eigener Job mit Durchgang durch alle Handler.
- Dieselbe monotone Drosselung für `request to a module failed` und weitere von außen auslösbare Warnungen.
