# Ingress: Leerlauf-Zeitlimit statt fester 30 s, lange Event-Streams

## Ziel
Der Ingress (`core/internal/ingress/proxy.go`) und der Kern-Server (`newServer` in `core/cmd/vos-core/main.go`, Read-/WriteTimeout 30 s) brechen heute jede Anfrage an ein Modul nach 30 s ab. Langsame Leitungen schaffen deshalb einen Chat-Download von 25 MiB oder ein 2-MiB-Stück beim Hochladen nicht, und Event-Streams (`text/event-stream`) müssen alle 25 s neu verbunden werden. Danach gilt: Abgebrochen wird erst, wenn 30 s lang keine Bytes fließen oder eine harte Obergrenze erreicht ist. Langsame Clients (Slowloris) und offene Verbindungen bleiben begrenzt.

## Umfang
- **Leerlauf statt Gesamtzeit** (nach nginx `client_body_timeout`/`proxy_read_timeout`). `context.WithTimeout(total)` in `serve` wird durch einen eigenen Wächter ersetzt (`context.WithCancel` + `time.AfterFunc`, der bei jedem Fortschritt neu gestellt wird). Neue Konstanten in `proxy.go`, über `Options` für Tests verkürzbar:
  - `IdleTimeout = 30 s`: Fließt so lange kein Byte, weder Body vom Browser noch Antwort vom Modul, bricht der Proxy die Anfrage ab.
  - `MaxDuration = 10 min`: harte Obergrenze für normale Anfragen (bei 10 MiB reichen etwa 140 kbit/s).
  - `StreamMaxDuration = 30 min` und `StreamIdleTimeout = 60 s` für Antworten mit `Content-Type: text/event-stream`. Ab den Antwort-Headern gelten diese Werte statt der normalen.
  - `ResponseHeaderTimeout` (15 s), `DialTimeout` (2 s) und `MaxBody` (10 MiB) bleiben unverändert.
- **Deadlines des Servers verlängern.** `limitedBody.Read` und ein neuer `ResponseWriter`-Wrapper (mit `Unwrap()` und `Flush()`, damit ReverseProxy weiter sofort flusht) setzen bei Fortschritt über `http.NewResponseController` `SetReadDeadline` bzw. `SetWriteDeadline` auf „jetzt + Leerlauf“, höchstens bis zur harten Obergrenze. `newServer` bleibt bei 30 s, für Kern-Seiten ändert sich also nichts.
- **Streams begrenzen.** Gezählt werden offene Event-Streams, höchstens `MaxStreamsPerModule = 256` und `MaxStreams = 1024` insgesamt (nur im Arbeitsspeicher, atomare Zähler). Das wird bei den Antwort-Headern in `modifyResponse` geprüft. Ist die Grenze erreicht, kommt `503` mit `Retry-After: 5`. Das zählt neutral für den Circuit-Breaker.
- **Breaker.** Ein Abbruch wegen Leerlauf oder Obergrenze, nachdem das Modul die Header geschickt hat, zählt neutral (der Browser oder die Leitung ist langsam, nicht das Modul). Leerlauf vor den Headern bleibt wie heute ein Fehler (`504`).
- **Ende von Streams.** `Routes.Retire` beendet laufende Anfragen von Modulen, die nicht mehr ausgeliefert werden, und `Proxy.Close` (beim Herunterfahren über `srv.RegisterOnShutdown`) beendet alle laufenden Event-Streams. So hält kein entferntes Modul Verbindungen offen, und `Shutdown` wartet nicht auf Streams.
- **Doku:** `docs/ingress.md` (Zeitlimits, Grenzen, Absatz „Event-Streams“ mit Empfehlung für Module: Kommentarzeile `:` höchstens alle 30 s, Stream nach höchstens 25 min selbst beenden, große Dateien in Stücken ≤ 4 MiB wie der Chat). In `sdk/` ein kurzer Hinweis, wo Modul-Autoren ihn finden. In `docs/datenschutz/chat.md` den veralteten Satz „bis der Kern ein Export-ZIP baut“ korrigieren: Der Kern holt die Dateien bereits (`dataexport/collect.go`).
- Annahme: Die Body-Grenze bleibt 10 MiB. Der Chat lädt in 2-MiB-Stücken hoch (`MaxChunk` 4 MiB), es fehlt nur Zeit, nicht Größe. Keine Manifest-Felder, keine Migration.

## Nicht im Umfang
- Export-ZIP mit Moduldateien: ist schon gebaut (`core/internal/dataexport`, `/vos/export/files/{id}`, Grenzen 64 MiB/256 MiB/1 GiB). Hier ändert sich nur der eine Doku-Satz.
- Änderungen im Chat-Modul (`modules/chat`): Ein paralleler Job ändert es. Der Kern-Teil wirkt ohne Chat-Änderung, der Chat nutzt ihn erst mit dem Folgejob (siehe „Später“).
- Größere Bodies, Grenzen je Modul aus dem Manifest, WebSockets (weiter `501`), Bandbreitenbegrenzung.
- Server-Timeouts der Kern-Seiten, Rückweg Modul → Kern (`docs/ingress.md` „Rückweg“).

## Akzeptanzkriterien
1. Ein Test-Modul liefert 3 MiB in kleinen Stücken alle 200 ms, die Antwort dauert also länger als `TotalTimeout` im Test (alter Wert, z. B. 1 s), bei `IdleTimeout` 500 ms. Der Browser bekommt alles mit `200`. Der Test läuft über einen echten `http.Server` mit `ReadTimeout`/`WriteTimeout` 1 s, damit das Verlängern der Server-Deadlines mitgeprüft ist.
2. Dasselbe beim Hochladen: Ein Client schickt 3 MiB Body langsam, aber mit Fortschritt, über länger als `WriteTimeout`/`ReadTimeout` des Servers. Das Modul bekommt den Body vollständig.
3. Slowloris: Ein Client schickt Header und dann länger als `IdleTimeout` keinen Body mehr. Die Verbindung ist spätestens nach `IdleTimeout` + 10 % zu, das Modul sieht den Abbruch, und der Breaker zählt nicht als Fehler.
4. Harte Obergrenze: Ein Modul tröpfelt ohne Ende. Nach `MaxDuration` ist Schluss. Bei `text/event-stream` gelten stattdessen `StreamMaxDuration`/`StreamIdleTimeout`, auch das ist mit verkürzten Werten getestet.
5. Ein Event-Stream mit Ereignissen in Abständen unter `StreamIdleTimeout` bleibt länger offen als der alte `TotalTimeout`, und jedes Ereignis kommt sofort beim Client an (kein Puffern).
6. Stream-Grenzen: Mit `MaxStreamsPerModule = 2` im Test bekommt der dritte gleichzeitige Stream `503` mit `Retry-After`, ein anderes Modul aber `200`. Nach Ende eines Streams ist wieder Platz frei. Der Breaker bleibt `closed`. Das wird auch für die Gesamtgrenze geprüft.
7. Modul antwortet nicht mit Headern: weiter `504` nach `ResponseHeaderTimeout`, zählt als Fehler (bestehende Tests bleiben grün).
8. `Retire` mit einer Tabelle ohne das Modul beendet dessen offenen Stream innerhalb von 1 s, und `Close` beendet alle Streams. Ein Test mit `srv.Shutdown` endet ohne Warten auf offene Streams.
9. `MaxBody`, `413`, `501` bei Upgrade, Pfadsperre `/vos` und Header-Regeln sind unverändert (bestehende `proxy_test.go` grün), und `./scripts/check` ist grün.
10. `go test -race ./core/internal/ingress/...` ist grün (Wächter und Zähler ohne Datenrennen).

## Sicherheit & Datenschutz
- Slowloris: Jede Phase hat ein Leerlauf-Limit, jede Anfrage eine harte Obergrenze. Nur Fortschritt verlängert die Deadline, nie die bloße Existenz der Verbindung. Lange offene Streams sind je Modul und insgesamt gezählt. Die Speicherlast je Stream bleibt konstant (kein Puffern im Proxy).
- Das Leerlauf-Limit gilt für beide Richtungen zusammen. Ein Client, der nichts liest, blockiert den Proxy höchstens `IdleTimeout` lang (die Write-Deadline greift).
- Ein entferntes Modul behält keine offenen Verbindungen (Retire). Modulgrenzen bleiben: Jedes Modul hat eigene Zähler und Verbindungen.
- Logs enthalten nur Modul-ID, Grund (`idle`, `max_duration`, `stream_limit`) und Status, nie Pfad, Query, Cookies oder Adressen. Es werden keine neuen personenbezogenen Daten gespeichert.

## Vorbild
nginx (`client_body_timeout`, `send_timeout`, `proxy_read_timeout` als Zeit zwischen zwei Lese-/Schreibvorgängen, nicht als Gesamtzeit) und der Ingress des Home Assistant Supervisor (Streams ohne feste Gesamtzeit). Wir übernehmen die Leerlauf-Semantik, ergänzt um eine harte Obergrenze und Stream-Zähler.

## Später
- Chat (nach dem parallelen Job): `StreamDuration` von 25 s auf etwa 20 min, Kommentar-Heartbeat alle 20 s, Kommentar in `events.go` zum Kern-Limit anpassen.
- Body-Grenze und Zeiten je Modul aus dem Manifest (`ingress.max_body_mb`), falls ein Modul ohne Stücke hochladen muss.
- Erkennung von Mindest-Durchsatz (Bytes je Minute) statt reinem Leerlauf, falls Tröpfeln mit 1 Byte je 29 s zum Problem wird.
