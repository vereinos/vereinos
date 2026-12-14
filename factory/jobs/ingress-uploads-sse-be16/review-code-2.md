# Code-Review Runde 2
Prüfungen: ./scripts/check – grün; `go test -race -count=1 ./core/internal/ingress/...` (Docker-Image `golang:1`) – grün (39 s)

## Befunde
(keine)

Geprüft wurden Merge ac9e7a1 und Commit 70702fe (Grenze gleichzeitiger Anfragen je Modul/insgesamt, `MaxConnsPerHost`, Rennen-Fix bei `Close`, Seite „Modul ausgelastet“, Doku) gegen Spec und Akzeptanzkriterium 6 (sinngemäß auf normale Anfragen erweitert, wie von den Review-Punkten aus Runde 1 verlangt):

- `slots`/`take`/`give` (watch.go) sind korrekt atomar, Rollback bei Überschreiten beider Grenzen ist exakt; `streamCount` bettet `slots` ein und bleibt für das Schließen zuständig (`closed`). Keine neue Verwechslung mit den Stream-Zählern.
- Prüfung der neuen Grenze (`m.requestSlots.take`) liegt vor dem Breaker (`serve`, proxy.go:387–393) – verhindert, dass eine ausgelastete Instanz den Breaker in `half-open` fälschlich als Fehler belegt oder den Probe-Platz blockiert, wie in Runde 1 gefordert.
- Freigabe über `defer m.requestSlots.give(...)` direkt nach dem Nehmen – auch bei Panik/`http.ErrAbortHandler` durch den ReverseProxy sauber, da `defer` in Go bei Panics durchläuft.
- Streams zählen weiterhin zusätzlich in `m.requestSlots`, weil `serve` für jede Anfrage (auch solche, die später zu Streams werden) den Slot für die gesamte Laufzeit hält; das deckt sich mit der Begründung im build.md.
- Das Rennen „Stream öffnet during Close“ ist geschlossen: `st.stream = true` wird gesetzt, bevor der erneute `closed`-Check erfolgt, sodass das `defer` in `serve` (proxy.go:409–411) `closeStream()` auch beim Abbruch per `errStreamLimit` ausführt und der Platz nicht leakt. `TestCloseWhileStreamOpens` deckt genau diesen Pfad über den Test-Hook `module.opened` ab und schlägt ohne die Korrektur fehl (laut Hinweisen geprüft).
- `MaxConnsPerHost = perModule` verhindert, dass erlaubte Anfragen an der HTTP/1.1-Verbindungsgrenze des Transports warten; `TestActiveLimits` prüft das zusätzlich direkt am `*http.Transport`.
- `TestActiveLimits` deckt AK 6 sinngemäß für normale Anfragen ab: Grenze je Modul, Grenze insgesamt, 503 mit `Retry-After: 5` und Seite „Modul ausgelastet“, anderes Modul bleibt frei, Platz wird nach Ende wieder frei, Breaker bleibt bei 0 Fehlern (`closed`).
- Doku (`docs/ingress.md`, `sdk/ingress.md`) und i18n (de/en) sind vollständig und konsistent mit den neuen Konstanten, Log-Gründen (`active_limit`) und der Empfehlung, Streams nur nach Anmeldung zu öffnen; golden-Test für die neue Seite ist ergänzt.
- Logs enthalten weiterhin nur Modul-ID, Grund und Status – keine personenbezogenen Daten.
- `TestWatch`-Toleranz (250 ms Leerlauf bei 50-ms-Abständen) behebt die in Runde 1 genannte Flakiness-Gefahr plausibel.

Keine Befunde mit Einstufung hoch oder mittel. Code bleibt einfach (keine neue Abstraktion über das Nötige hinaus; `slots` ist eine sinnvolle Verallgemeinerung von `streamCount`, kein Overengineering), keine neue Abhängigkeit.

Urteil: OK
