## Runde 1
Status: FERTIG
Commits: f9cbd9b core: unlimited sign-out, no-store shell, settle setup race
Geändert:
- `core/internal/auth/http.go`: feste Liste `unlimited` (exakte Pfade `Prefix+"/logout"`, `Prefix+"/logout-all"`), geprüft vor `limiter.allow`; Herkunft (403) und Content-Type (415) laufen unverändert danach; Doc-Kommentar von `NewHandler` angepasst.
- `core/internal/auth/ratelimit.go`: Kommentar zu den Konstanten nennt die Ausnahme Abmelden.
- `core/internal/auth/passkey.go`: neue Hilfsfunktion `unusableCode` prüft erneut `hasAccount` (Konto → `ErrSetupDone`/409, sonst `ErrInvalidCode`/401); genutzt in `SetupBegin` (Code falsch oder verbraucht) und `SetupFinish` (Code nicht mehr nutzbar). Ein falscher Code zählt in `SetupBegin` weiter als Fehlversuch (`boot.check` unverändert).
- `core/internal/auth/auth_test.go`: `TestSignOutNotRateLimited` (AK 1 + 3 mit aktivem Limiter, zusätzlich `//logout` bleibt 429), `TestSignOutTakesNoToken` (AK 2: 180 Abmeldeversuche ohne Sitzung → 401, danach `login/begin` 200), `TestSetupLostRaceReportsDone` (deterministischer Nachbau des Wettlaufs für begin/finish, mit und ohne Konto).
- `core/internal/webui/webui.go`: Konstante `indexCache = "no-store"` für index.html direkt (auch `/assets/../index.html`) und als SPA-Fallback; Assets und andere Dateien unverändert.
- `core/internal/webui/webui_test.go`: Erwartungen für `/`, `/index.html`, HEAD `/`, SPA-Routen und Traversal auf `no-store`.
- `core/internal/access/access.go`: Paketkommentar beschreibt die heutige Verdrahtung (auth.Service = Identifier, roles → Authorizer); DenyAll als fail-closed-Platzhalter kommentiert, bleibt bestehen.
- `docs/konfiguration.md`: Hinweis zum Reverse-Proxy sagte, auch Abmelden könne blockiert werden; jetzt: Abmelden ist ausgenommen und bleibt immer möglich.

Prüfungen:
- `./scripts/check` – grün (inkl. Web: typecheck, 17 + 185 vitest).
- AK 6: `go test -race -count=50 -run TestSetupConcurrentFinishCreatesOneAccount ./core/internal/auth` – grün. Hinweis: `./scripts/go-run` nutzt ohne lokales Go `golang:1-alpine`, dort fehlt cgo/gcc für `-race` („-race requires cgo“). Ausgeführt deshalb im Image `golang:1` mit `CGO_ENABLED=1` (gleiche Mounts wie go-run); zusätzlich `-race -count=3` für auth, webui, access grün.
- Gegenprobe: Mit dem alten `passkey.go` bzw. ohne Ausnahme im Limiter schlagen `TestSetupLostRaceReportsDone`, `TestSignOutNotRateLimited` und `TestSignOutTakesNoToken` fehl.
- AK 7: `grep -rn DenyAll core` zeigt nur access.go, access_test.go, members/http_test.go, roles/http_test.go.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `TestSetupLostRaceReportsDone` simuliert die parallele Einrichtung über die `Now`-Option: der erste Uhrzeitaufruf nach der ersten `hasAccount`-Prüfung legt ein Konto an und verbraucht den Code. Das hängt an der Aufrufreihenfolge in `SetupBegin`/`SetupFinish`; der Test prüft deshalb, dass der Hook tatsächlich ausgelöst wurde, und ruft den Service direkt auf (der Handler würde `now` schon im Limiter lesen).
- Nicht angefasst: members, roles, main.go, Oberfläche, Limiter-Grenzwerte, Datenbank.
- `node_modules` und `.cache` im Worktree nach dem Prüfen entfernt.
