## Runde 1
Status: FERTIG
Commits: 67783c8 Keep chat event streams open for 20 min with heartbeats
Geändert:
- `modules/chat/internal/events/events.go` – `StreamDuration` Standard 20 min, je Stream beim Öffnen gezogen (90–100 %, `stream.duration`); neue Optionen `Heartbeat` (20 s, Kommentarzeile `:\n` mit Flush) und `WriteTimeout` (30 s, `SetWriteDeadline` vor jedem `send` statt einmal je Stream); `Serve(w, r, subject, alive)` fragt `alive` bei jedem Heartbeat vor dem Schreiben, `nil` = keine Prüfung; Paketkommentar mit Kern-Limits und Empfehlung aus `sdk/ingress.md`, Satz zu „30 seconds“ entfernt.
- `modules/chat/internal/api/api.go` – `GET /api/v1/events` übergibt `alive` = `a.auth.Subject(r)` liefert noch dasselbe Subject.
- `modules/chat/internal/events/events_test.go` – SSE-Parser nach Standard (Kommentare, `field:value`, Dispatch nur mit Daten) mit Zählung der Kommentare und Dauer; neue Tests `TestDefaults`, `TestQuietStreamBeatsAndEnds` (AK 1), `TestHeartbeatsBetweenEvents` (AK 2), `TestAlive` (AK 3), `TestDuration` (AK 7), `TestWriteTimeout` mit `net.Pipe` (AK 5), `TestDefaultLimits` (AK 6: 9. Stream je Konto und 257. insgesamt mit Standardwerten → `503` + `Retry-After: 5`, nach Ende sofort Platz), `TestDisconnectAndClose` mit 20-min-Standard (AK 4); `TestStreamEndsByItself` durch die beiden ersten ersetzt.
- `modules/chat/internal/api/events_test.go` – `TestStreamEndsWithSession` mit echten Sitzungen von `login.Service` (Cookie `__Host-chat_session`, `POST /logout` mit Origin, Ablauf über die Uhr `e.peek`): Stream endet innerhalb eines Heartbeats ohne Ereignis, danach `401` (AK 3); `listenAt` mit beliebigem Cookie, Heartbeat-Zeilen übersprungen; `TestNinthStream` prüft zusätzlich den Fehlercode.
- `modules/chat/internal/reconcile/reconcile_test.go`, `modules/chat/internal/vos/vos_test.go` – neue Signatur von `Serve` (`nil`).
- `modules/chat/README.md` – Abschnitt Ereignisse: 18–20 min, Lebenszeichen alle 20 s, erneute Sitzungsprüfung, Schreibfrist, Kern-Limits, `503` vom Kern oder Chat; Anwesenheit eines verschwundenen Geräts (60 s + 30 s) als bewusst hingenommen.
- `web/chat/src/lib/chat.ts` – nur der Kommentar (Dauer, `Last-Event-ID`, `503` von Kern oder Chat, `Retry-After` nicht lesbar). Kein Verhaltenscode geändert, die Tests zeigten keine Lücke.
- `web/chat/src/sse.test.tsx` – Test „503 …: CLOSED, dann GET /me und neuer Stream nach 2 s“ (AK 8).
Prüfungen: ./scripts/check – grün (Protokoll `WT/.cache/check.log`). `go test -race -count=1 ./modules/chat/...` im Image `golang:1` mit `CGO_ENABLED=1` – grün (`WT/.cache/race.log`, Skript `WT/.cache/race.sh`); zusätzlich `-race -count=4` für `internal/events` und `-count=5` für die Stream-Tests in `internal/api` grün. `main_test.go` (streamDuration 200 ms) läuft unverändert grün. Vitest `sse.test.tsx`/`renew.test.tsx` 28/28.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Die Kommentarzeile ist genau `:\n` (ohne Leerzeile danach); sie steht immer zwischen vollständigen Ereignisblöcken, ein SSE-Parser verwirft sie, der Test-Parser prüft das.
- `alive` läuft in der Goroutine des Streams ohne Hub-Sperre; ein DB-Fehler bei der Sitzungsprüfung beendet den Stream (Browser verbindet neu) – bewusst lieber zu und neu als ungeprüft offen.
- Die erste Schreibfrist wird vor `WriteHeader` gesetzt und deckt Header plus Startblock ab; danach setzt `send` sie vor jedem Schreiben neu.
- `TestWriteTimeout` nutzt einen eigenen `ResponseWriter` auf `net.Pipe` (implementiert `SetWriteDeadline` und `FlushError`, damit `http.ResponseController` greift).
- `main.go` braucht keine neue Test-Naht: `Heartbeat`/`WriteTimeout` laufen dort mit Standardwerten.

## Runde 2 (Kleinkram)
Status: FERTIG
Commits: ac76880 Correct chat presence and write-deadline notes for vanished clients
Geändert:
- `modules/chat/README.md` – Schreibfrist: greift erst bei vollem Sendepuffer, erkennt ein verschwundenes Gerät nicht (Lebenszeichen landen im Puffer, Kern zählt jedes Schreiben als Fortschritt), Stream bleibt bis TCP-Abbruch (etwa 15 min) oder Ende nach 18–20 min. Anwesenheit: verschwundenes Gerät gilt bis zum TCP-Abbruch, höchstens bis Ende des Streams (20 min), plus 30 s als anwesend; die falsche Zusage „60 s + 30 s“ entfällt.
- `modules/chat/internal/events/events.go` – Paketkommentar entsprechend (Schreibfrist nur bei vollem Puffer, Anwesenheit bis Streamdauer plus `Presence`); Kommentar zur ersten `SetWriteDeadline` vor `WriteHeader`: deckt Header und das direkt folgende erste `send` ab, nichts dazwischen einfügen.
- `modules/chat/internal/events/events_test.go` – `t.Cleanup(h.Close)` in `TestDuration`.
Kein Verhalten geändert.
Prüfungen: ./scripts/check – grün (`WT/.cache/check-r2.log`).
Review-Punkte:
- Security 1 (README/Kommentar Anwesenheit und Schreibfrist): behoben. Die gleichlautende Zusage in `spec.md` (Abschnitt Sicherheit & Datenschutz) habe ich nicht geändert, weil die Spec Auftragsdokument und nicht Teil des Branches ist; README ist jetzt maßgeblich. Ob die Anwesenheit an Client-Aktivität gekoppelt werden soll, ist ein Kandidat für „Später“ (nicht umgesetzt).
- Code 1 (Kommentar Kopf-Deadline): behoben.
- Code 2, 3: nur Bestätigungen, nichts zu tun.
- Code 4 (`t.Cleanup(h.Close)` in `TestDuration`): behoben.
Hinweise für Reviewer: Nur Kommentare, Doku und eine Test-Aufräumzeile.
