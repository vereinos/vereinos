# Chat: lange Event-Streams mit Lebenszeichen

## Ziel
Heute beendet der Chat jeden Event-Stream nach 25 s, weil der Ingress des Kerns Anfragen nach 30 s abgebrochen hat. So baut jeder offene Tab 144 Verbindungen pro Stunde auf. Der Kern erlaubt Event-Streams jetzt länger (Vertrag aus ingress-uploads-sse-be16: 60 s Leerlauf, höchstens 30 min, 256 Streams je Modul, darüber `503` mit `Retry-After: 5`). Danach hält der Chat einen Stream etwa 20 min offen und schickt alle 20 s ein Lebenszeichen. Abmeldung, Ablauf der Sitzung und Löschung beenden den Stream trotzdem schnell.

## Umfang
- `modules/chat/internal/events/events.go`
  - Neuer Standardwert `StreamDuration` 20 min. Jeder Stream bekommt eine zufällige Dauer zwischen 90 % und 100 % davon (also 18–20 min), damit nach einem Neustart nicht alle Tabs gleichzeitig neu verbinden.
  - Neue Option `Heartbeat` (Standard 20 s): Ein Ticker schreibt alle `Heartbeat` die Kommentarzeile `:\n` und spült sie sofort raus.
  - Die Schreibfrist gilt je Schreibvorgang statt je Stream: `SetWriteDeadline(now + WriteTimeout)` vor jedem `send`, Standard 30 s (neue Option `WriteTimeout`). Ein Client, der nichts mehr liest, belegt den Stream also höchstens so lange.
  - `Serve` bekommt einen Parameter `alive func() bool`. Bei jedem Heartbeat wird er vor dem Schreiben aufgerufen. Liefert er `false`, endet der Stream ohne Ereignis. Ist der Parameter `nil`, gibt es keine Prüfung.
  - Paketkommentar anpassen: Kern-Limits für Streams (60 s Leerlauf, 30 min, 256 je Modul), Empfehlung aus `sdk/ingress.md` (höchstens 25 min, Lebenszeichen spätestens alle 30 s). Der Satz zu „cuts requests after 30 seconds“ entfällt.
- `modules/chat/internal/api/api.go`, Handler für `GET /api/v1/events`: übergibt `alive = func() bool { s, ok := a.auth.Subject(r); return ok && s == subject }`. Die Sitzung wird also alle 20 s gegen `sessions` geprüft, einschließlich `expires_at`. Das ist eine indizierte SQLite-Abfrage je Stream alle 20 s, bei 256 Streams rund 13 je Sekunde.
- Die Grenzen bleiben: `PerSubject` 8 und `Total` 256 (gleich der Kern-Grenze je Modul), Puffer 1024 Ereignisse bzw. 8 MiB, `retry: 1000`. Der Speicher je Stream ist fest (Goroutine plus Warteschlange von 64 Zeigern auf geteilte Ereignisse) und hängt nicht von der Dauer ab.
- `web/chat/src/lib/chat.ts`: Den Kommentar „ends every stream after 25 s“ anpassen. Das Verhalten bleibt: Normales Ende → `EventSource` verbindet selbst mit `Last-Event-ID` neu. `401`/`503`/kein Netz → `CLOSED` → `onClosed` → `GET /api/v1/me` → Erneuern der Sitzung oder Backoff 2 s … 60 s. Den `Retry-After` von `503` kann `EventSource` nicht lesen. Der Backoff ab 2 s mit Verdopplung genügt, weil der Kern dafür keinen Fehler zählt. Code nur ändern, falls die Prüfung in den Tests eine Lücke zeigt.
- `modules/chat/README.md`, Abschnitt Ereignisse: Dauer 18–20 min, Lebenszeichen alle 20 s, erneute Sitzungsprüfung, Kern-Limits, `503` vom Kern oder vom Chat.

## Nicht im Umfang
- Änderungen am Kern (Ingress, Zähler, `sdk/`).
- Ein Wechsel auf WebSockets, ein eigenes Heartbeat-Ereignis im Client oder Erkennung von Verbindungsabbrüchen im Client.
- Gezieltes Beenden der Streams einer einzelnen Sitzung beim Abmelden. Die Prüfung beim Heartbeat deckt das nach höchstens 20 s ab, und der abmeldende Tab schließt seinen Stream ohnehin selbst.

## Akzeptanzkriterien
1. Test in `events_test.go` mit verkürzten Werten (`StreamDuration` 1 s, `Heartbeat` 100 ms): Ein ruhiger Stream liefert nach dem Start mindestens 5 Kommentarzeilen `:` und endet frühestens nach 0,9 s und spätestens nach 1 s plus Toleranz.
2. Ereignisse kommen zwischen den Heartbeats sofort an. Die Kommentarzeilen ändern weder `id` noch Ereignisse: Ein Parser nach SSE-Regeln sieht genau die veröffentlichten Ereignisse.
3. `alive` liefert nach dem ersten Heartbeat `false`. Der Stream endet spätestens beim folgenden Heartbeat, ohne `reset` und ohne weitere Ereignisse. Test über die API mit echtem Login: Nach `POST /logout` und nach Ablauf von `expires_at` (Uhr über `Now`) endet ein offener Stream innerhalb eines Heartbeats. Ein neuer `GET /api/v1/events` gibt `401`.
4. `Disconnect` (Erase) und `Close` (Herunterfahren) beenden einen 20-min-Stream sofort. Die bestehenden Tests bleiben grün.
5. Schreibfrist: Ein Client, der nach dem Start nichts mehr liest (Test mit `net.Pipe` oder einem vollen Socket und `WriteTimeout` 200 ms), ist nach höchstens `WriteTimeout` plus `Heartbeat` plus Toleranz nicht mehr in `Streams()` gezählt.
6. Grenzen unverändert: Der 9. Stream eines Kontos und der 257. insgesamt bekommen `503 too_many_streams` mit `Retry-After: 5`. Nach Ende eines Streams ist sofort wieder Platz.
7. Die Dauer schwankt: 100 geöffnete Streams haben nicht alle dieselbe Dauer und liegen alle in [90 %, 100 %] von `StreamDuration`. Die Dauer wird beim Öffnen gezogen, der Test liest sie direkt aus.
8. `web/chat`: Die bestehenden Tests in `sse.test.tsx`/`renew.test.tsx` bleiben grün. Ein Test zeigt: `EventSource` geht mit `503` auf `CLOSED`, dann folgen `GET /api/v1/me` und eine Wiederverbindung nach 2 s.
9. `main_test.go` (Start mit `streamDuration` 200 ms) läuft weiter. `./scripts/check` und `go test -race ./modules/chat/...` sind grün.

## Sicherheit & Datenschutz
- Rechte: Ein langer Stream liefert nur, solange die Sitzung gilt. Abmeldung, Ablauf (`SessionTTL` 1 h) und Erase greifen spätestens nach 20 s bzw. sofort (Erase über `Disconnect`).
- Kein Heartbeat enthält Daten: Er ist eine reine Kommentarzeile, ohne Kennung und ohne Zeitstempel.
- Ressourcen: Jeder Stream hat eine feste Obergrenze für Speicher und Dauer (20 min, unter dem Kern-Limit von 30 min). Wer nicht liest, wird nach 30 s getrennt. Die Grenzen gelten weiter je Konto (8) und insgesamt (256).
- Anwesenheit: Ein Gerät, das ohne TCP-Abbau verschwindet, gilt höchstens bis Leerlauf-Abbruch des Kerns (60 s) plus `Presence` (30 s) als anwesend und bekommt so lange keine Benachrichtigung. Das ist bewusst hingenommen und steht in der README.
- Logs bleiben unverändert: kein Subject, kein Cookie, kein Grund je Person.

## Vorbild
Zulip (schon Vorbild für Ereignis-Warteschlange und `reset`): lange offene Abfrage mit regelmäßigem Heartbeat. Dazu die Empfehlung aus `sdk/ingress.md` des Kern-Jobs (Kommentarzeile, selbst beenden vor 25 min), wie nginx/Home-Assistant-Ingress mit Leerlauf statt Gesamtzeit.

## Später
- Zufallsstreuung (Jitter) auch im Backoff von `web/chat` nach `CLOSED`, falls viele Tabs nach einem Neustart des Kerns gleichzeitig `503` bekommen.
- Streams einer Sitzung gezielt beenden (Hub nach Sitzung statt nach Subject indizieren), falls 20 s nach dem Abmelden zu lang sind.
- Gesperrte oder ausgetretene Mitglieder: Streams beim Abgleich (`reconcile`) beenden, sobald der Chat bei Sperre auch Sitzungen löscht.
