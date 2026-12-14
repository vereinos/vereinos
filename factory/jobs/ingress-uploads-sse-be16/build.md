## Runde 1
Status: FERTIG
Commits: 0c18faa Ingress: idle timeout instead of a fixed 30 s, long event streams
Geändert:
- `core/internal/ingress/watch.go` (neu) – Wächter je Anfrage (`context.WithCancel` + `time.AfterFunc`, prüft beim Feuern die letzte Bewegung und stellt sich sonst neu), verlängert über `http.ResponseController` Read- und Write-Deadline auf „letzter Fortschritt + Leerlauf“ (höchstens harte Grenze, plus 5 % Luft, damit der Wächter zuerst entscheidet und den Grund kennt); `progressWriter` mit `Unwrap`, `Flush`, `FlushError`; Stream-Zähler (atomar, je Modul und gesamt); Verwaltung laufender Anfragen je Modul für `Retire`/`Close`.
- `core/internal/ingress/proxy.go` – `TotalTimeout` entfällt; neue Konstanten `IdleTimeout`, `MaxDuration`, `StreamIdleTimeout`, `StreamMaxDuration`, `MaxStreamsPerModule`, `MaxStreams` mit Feldern in `Options`; `serve` nutzt den Wächter; `limitedBody` meldet Fortschritt und ob gerade auf den Browser gewartet wird; `modifyResponse` erkennt `text/event-stream` (per `mime.ParseMediaType`), zählt und schaltet auf Stream-Grenzen; `errorHandler` unterscheidet Stream-Grenze (503, `Retry-After: 5`, ohne Seite, neutral), Browser hält Body zurück (408, `Connection: close`, neutral), Retire/Shutdown (502, neutral), Leerlauf vor den Headern ohne wartenden Body (504, Fehler); `Retire` beendet laufende Anfragen; `Close` beendet alle Streams und lehnt neue ab.
- `core/internal/ingress/watch_test.go` (neu) – AK 1–8 über einen echten `http.Server` (Read-/WriteTimeout 1 s bzw. länger), plus Einheitstest des Wächters.
- `core/internal/ingress/proxy_test.go` – Test der Gesamtzeit auf Leerlauf vor den Headern umgestellt, `TestDefaultLimits` prüft die neuen Werte.
- `core/internal/modcall/modcall.go` – `TotalTimeout` war ein Alias auf `ingress.TotalTimeout`; jetzt eigener Wert 30 s (Aufrufe des Kerns an Module, außerhalb des Umfangs, Verhalten unverändert).
- `core/cmd/vos-core/main.go` – `srv.RegisterOnShutdown(c.ingress.Close)` für jeden Server (auch ACME http/https); `newServer` unverändert 30 s.
- `docs/ingress.md` – Zeitlimits (Leerlauf, Obergrenze, 408), Breaker-Regeln, Log-Gründe, neuer Abschnitt „Event-Streams“ mit Empfehlung für Module, Fehlersuche-Zeilen, Grenzen.
- `sdk/ingress.md` (neu) – kurzer Hinweis für Modul-Autoren mit Links in `docs/ingress.md`.
- `docs/datenschutz/chat.md` – veralteten Satz „bis der Kern ein Export-ZIP baut“ korrigiert.
Prüfungen: ./scripts/check – grün (Protokoll `WT/.cache/check.log`). `go test -race -count=1 ./core/internal/ingress/` im Image `golang:1` mit `CGO_ENABLED=1` (Alpine-Image hat kein cgo) – grün; die neuen Zeittests zusätzlich `-race -count=4` – grün (`WT/.cache/race-repeat.log`). Aufruf: `WT/.cache/race.sh test -race ./core/internal/ingress/`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Wichtig für das Verlängern der Deadlines: Der HTTP/1-Server bricht sonst nach `ReadTimeout` auch reine Downloads ab (Hintergrund-Read nach Body-Ende trifft die Read-Deadline und bricht den Request-Kontext ab). Deshalb verlängert jeder Fortschritt beide Deadlines.
- Grenzfall Leerlauf vor den Headern: zählt als Fehler (504) nur, wenn gerade kein Body-Read auf den Browser wartet; sonst ist es der Browser (408, neutral). Mit Standardwerten greift vor den Headern ohnehin zuerst `ResponseHeaderTimeout` (15 s < 30 s).
- Nach dem Feuern bekommt eine Fehlerseite 5 s Schreibfrist (`errorPageGrace`), sonst käme z. B. die 504 nie an, weil die Write-Deadline schon abgelaufen ist.
- Abbruch nach den Headern (Leerlauf, Obergrenze, Retire, Shutdown) endet wie bisher bei Kopierfehlern mit `http.ErrAbortHandler` des ReverseProxy; die Aufräum-`defer`s in `serve` (Zähler, Breaker, Log) laufen auch dann.
- Abgewiesene Streams beim Schließen des Proxys (`Close`) bekommen ebenfalls 503 und werden als `stream_limit` geloggt.
- Tests dauern zusammen ca. 40 s unter `-race` (echte Zeiten, verkürzte Grenzen); AK 3 prüft Schließen nach `IdleTimeout` ± 10 % mit 1 s Leerlauf.
- `modules/chat` nicht geändert (paralleler Job); die Chat-Anpassung (StreamDuration, Heartbeat) bleibt Folgejob laut Spec.

## Merge mit main
`git merge main --no-edit` → ac9e7a1, ohne Konflikte (main brachte u. a. Chat-Rollengruppen, `roledir_wiring.go`, Änderungen an `core/cmd/vos-core/main.go` und `backchannel.go`; die Ingress-Verdrahtung `RegisterOnShutdown(c.ingress.Close)` blieb erhalten). `./scripts/check` danach grün (siehe Runde 2).

## Runde 2
Status: FERTIG
Commits: ac9e7a1 Merge branch 'main' into factory/ingress-uploads-sse-be16; 70702fe Ingress: limit running requests per module and in all
Geändert:
- `core/internal/ingress/watch.go` – Zähler `slots` (atomar, je Modul und gesamt) aus `streamCount` herausgelöst, von Streams und laufenden Anfragen gemeinsam genutzt; neuer Grund `active_limit`.
- `core/internal/ingress/proxy.go` – `MaxActivePerModule` 512 / `MaxActive` 2048 (über `Options` verkürzbar), Prüfung in `serve` vor `br.allow()`, Freigabe per `defer`; bei Überschreitung `503` mit Seite „Modul ausgelastet“, `Retry-After: 5`, Log nur `module`, `reason=active_limit`, `status`; `Transport.MaxConnsPerHost` = Grenze je Modul; Rennen bei `Close` geschlossen (nach `toStream` `closed` erneut prüfen, sonst `errStreamLimit`); Kommentar zu `st.status` bei `errStreamLimit`; `streamRetryAfter` → `busyRetryAfter`.
- `core/internal/ingress/page.go`, `core/internal/i18n/locales/{de,en}.json`, `testdata/page-busy.golden.html`, `page_golden_test.go` – neue Fehlerseite `ingress.page.busy`.
- `core/internal/ingress/watch_test.go` – `TestActiveLimits` (analog AK 6: je Modul und gesamt, 503 + Retry-After + Seite, anderes Modul frei, Platz wird frei, Breaker 0 Fehler, `MaxConnsPerHost`), `TestCloseWhileStreamOpens` (Rennen per Test-Hook `module.opened`; schlägt ohne die Korrektur mit 200 fehl, geprüft), `TestWatch` mit `idle` 250 ms statt 100 ms bei 50-ms-Abständen.
- `docs/ingress.md`, `sdk/ingress.md` – gleichzeitige Anfragen (Zeitlimits, Grenzen, Fehlertabelle, Breaker-Neutralität, Log-Gründe), Verbindungen je Modul, Hinweis „Grenzen nicht je Client“ unter Event-Streams und Restrisiko, Empfehlung „Streams nur nach Anmeldung“.
Prüfungen: ./scripts/check – grün. `go test -race -count=2 ./core/internal/ingress/` (Image golang:1, da Alpine kein cgo hat) – grün (76,9 s).
Begründung der Werte: 512 je Modul liegt doppelt so hoch wie die Stream-Grenze (256), sodass ein Modul mit vollen Streams noch 256 normale Anfragen bedienen kann; für Vereine mit einigen hundert Mitgliedern ist das reichlich. Eine laufende Anfrage kostet im Kern etwa 50 KiB (Goroutine, bufio des Servers und des Transports, 32-KiB-Kopierpuffer des ReverseProxy) und zwei Dateideskriptoren; 2048 gesamt begrenzt das auf rund 100 MiB und 4096 Deskriptoren, auch auf kleinen Geräten (Raspberry Pi) tragbar. `MaxConnsPerHost` = Grenze je Modul: Jede Anfrage braucht höchstens eine Verbindung (HTTP/1.1), deshalb wartet keine erlaubte Anfrage auf eine Verbindung, und das Modul sieht nie mehr als 512 Verbindungen vom Kern.
Review-Punkte:
- Security 1 [mittel] Limit normaler Anfragen + MaxConnsPerHost + Test + Doku – behoben. Prüfung vor dem Breaker, damit eine abgewiesene Anfrage weder Fehler zählt noch den Probe-Platz im Zustand half-open belegt. Streams zählen mit, weil sie ebenfalls eine Upstream-Verbindung halten.
- Security 2 [niedrig] Rennen in Close – behoben, mit Test.
- Security 3 [niedrig] Stream-Grenzen nicht je Client – dokumentiert (docs/ingress.md Event-Streams + Restrisiko, sdk/ingress.md); Grenze je Sitzung als „kommt später“ vermerkt, Backlog nicht angefasst.
- Code 1 [niedrig] TestWatch-Toleranz – behoben (idle 250 ms, Abstand 50 ms).
- Code 2 [niedrig] Kommentar zu st.status – behoben.
Hinweise für Reviewer: Der Test-Hook `module.opened` ist ein Feld (nil in Produktion), keine globale Variable. Die Seite „Modul ausgelastet“ ist neu (Texte im Kern-Locale, wie die übrigen Ingress-Seiten). Bei sehr vielen abgewiesenen Anfragen schreibt der Kern je Anfrage eine Warn-Zeile (wie bei `stream_limit`); eine Drosselung des Logs gibt es nicht.
