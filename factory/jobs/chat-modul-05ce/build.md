# Build: Modul Chat (Teil 1)

## Runde 1
Status: FERTIG
Commits: b0019de Chat module part 1: Go server with sign-in, conversations, SSE (vorher Fast-Forward-Merge von main auf ae5c2c0)
Geändert:
- `modules/chat/module.json` – Manifest nach Spec (sqlite, 96 MB, 0,5 CPU, `egress: false`, keine Rechte).
- `modules/chat/cmd/vos-chat/` – Programm (Verdrahtung, Server-Zeitlimits, SIGTERM ≤ 10 s); Tests: Ablauf mit Log-Fang (AK 12), ohne Anmeldung (AK 4), Import-Sperre (AK 1), Image-Test (AK 13, nur mit `VOS_CHAT_IMAGE_TEST=1`).
- `internal/config` – Umgebung; Anmeldung nur ganz oder gar nicht, Secret nur aus Datei.
- `internal/vostoken` – Aufruf-Token (Schritte 1–5 wie `core/internal/modcall`, nachgebaut) und ID-Token, JWKS-Cache (Neuladen ≤ 1×/60 s, nach Fehler 5 s Pause); läuft gegen alle Fälle aus `sdk/testdata/vos-call`.
- `internal/login` – `/login`, `/callback`, `/`; PKCE S256, `state`/`nonce` in `login_states`, Sitzung 1 h absolut, nur SHA-256 in der DB.
- `internal/store` – SQLite (STRICT, Migrationen mit Prüfsumme, eine Schreib-Connection + Lese-Pool, WAL, `secure_delete`, `journal_size_limit(0)`, `temp_store=MEMORY`), Gespräche, Nachrichten, Export, Erase, Purge.
- `internal/api` – JSON-API nach Spec, Origin/JSON-Pflicht, 16 KiB, Token-Bucket 10/s Burst 30.
- `internal/events` – SSE-Hub mit Ringpuffer 1024, `<boot>.<seq>`, `reset`, 25 s, 8/256 Streams.
- `internal/vos` – Pflicht-Endpunkte; `internal/retention` – Löschfrist; `internal/fakecore` – Fake-Kern für Tests.
- `modules/chat/Dockerfile`, `modules/chat/README.md` – Image und Doku.
- `docs/datenschutz/chat.md` – Verarbeitungsverzeichnis; `docs/konzept-chat.md` – ein Satz unter „Stand“.
- `scripts/check` – nur die gofmt-Zeile: `gofmt -l core packaging modules`.
Prüfungen: ./scripts/check – grün. Zusätzlich: `go test -race ./modules/chat/...` in `golang:1` (Debian) – grün; `GOOS=windows go build ./...` und `go vet ./modules/chat/...` – grün; `docker build` (Tag `vos-chat-buildtest-05ce:local`, danach samt eigener Build-Stufe wieder entfernt): Image 5,3 MB, `User 65532:65532`, startet `--read-only --cap-drop ALL`, `/vos/health` ohne Token gibt die SDK-401, `docker stats` im Leerlauf 5,0 MiB, `docker stop` in 0,13 s.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Aussteller ohne Anmeldung:** AK 4 verlangt `/vos/health` = 200 ohne `VOS_OIDC_*`, die Token-Prüfung braucht aber den Aussteller. Ist `VOS_OIDC_ISSUER` nicht gesetzt, nimmt `vostoken.Keys` den `issuer` aus `<VOS_CORE_URL>/.well-known/openid-configuration` (Rückweg, genauso vertrauenswürdig wie der JWKS von dort).
- **Login-CSRF:** Zusätzlich zur Spec bindet ein Cookie `__Host-chat_login` (32 Byte, 10 min) die Anmeldung an den Browser; in `login_states` steht nur sein SHA-256. Parallele Tabs teilen sich die Bindung, damit stille Erneuerungen in Teil 2 nicht gegeneinander scheitern.
- **Teilweise Konfiguration** (einige `VOS_OIDC_*` gesetzt, Secret-Datei unlesbar, `CLIENT_ID` ≠ `MODULE_ID`) beendet den Start mit Exit-Code 2 statt still ohne Anmeldung zu laufen.
- **Ereignisreihenfolge:** Schreiben + Veröffentlichen laufen in `api` unter einem Mutex (die DB hat ohnehin nur eine Schreib-Connection), damit die Ereignis-IDs der Commit-Reihenfolge folgen. Erase veröffentlicht `message.deleted`/`conversation.updated` und trennt die Streams der Person. Die Löschfrist veröffentlicht nichts (Clients sehen es beim Neuladen; steht im README).
- **Ungültige Subjects** an `/vos/export|erase` (Zeichen, die keine Anmeldung erzeugen kann, z. B. `\n`) werden wie unbekannte beantwortet, ohne DB-Zugriff – sonst könnte ein `\n` im Subject über `direct_key` einen fremden Schlüssel treffen.
- **Kleine Festlegungen ohne Spec-Vorgabe:** `after=0` liest von Anfang an; `limit` > 200 wird auf 200 gekappt, ≤ 0 ist `400`; Lesezeiger höchstens bis zur neuesten Nachricht; Löschen einer schon gelöschten Nachricht `200` (idempotent), Bearbeiten `409`; Leitung kann Mitglieder in Direktgesprächen nicht ändern (`400 not_a_group`); `POST …/direct` auf ein Paar, aus dem jemand ausgetreten war, holt ihn zurück; `DELETE` braucht ebenfalls `Content-Type: application/json`.
- **AK 13, Teil Supervisor** (`vos-supervisor serve --catalog modules --no-pull`, Anmeldung über den Kern, `vos-core module-health chat`) ist **nicht** ausgeführt: dafür müsste ein Kern laufen, Port 8300/8301 war gesperrt. Der Weg steht im README; bitte von Hand prüfen. Hinweis dazu: `vos-supervisor install` auf der Kommandozeile gibt Modulen keine Anmeldedaten (siehe `docs/supervisor.md`, Schritt 8) – mit Anmeldung geht es nur über `serve` + Oberfläche oder ohne Container (README, „Lokal ausprobieren“).
- **Image-Test** (`TestImage`) läuft nur mit `VOS_CHAT_IMAGE_TEST=1` und nicht mit `-short`: sonst würde jeder `./scripts/check` mit lokalem Go ein Image bauen. Abweichung von „im Test nicht -short“, bewusst.
- Der Build-Kontext ist die Repo-Wurzel; mit dem alten Docker-Builder (ohne BuildKit) wird der ganze Kontext übertragen (hier ~30 s). Eine `.dockerignore` in der Wurzel habe ich nicht angelegt (gemeinsame Datei, außerhalb meines Bereichs).

Status: OK

## Runde 2
Status: FERTIG
Commits: 068cbf8 Chat: unlock writes before answering, bound and purge event buffer (vorher `git merge main --no-edit`: bereits aktuell)
Geändert:
- `modules/chat/internal/events/events.go` – `Hub.InOrder(fn)` ersetzt den Mutex `api.pub` (Commit + Publish geordnet, gemeinsam für API, Erase und Löschfrist); Puffer jetzt Slice mit Byte-Grenze `BufferBytes` (Standard 8 MiB: Daten + Empfänger + Verwaltung je Ereignis) neben der Anzahl 1024; `Forget()` leert den Puffer, ältere `Last-Event-ID` bekommen `reset`; `BufferedBytes()` für Tests.
- `modules/chat/internal/api/api.go` – alle 9 schreibenden Handler: Store-Aufruf + Publish in `InOrder`, Antwort danach; Bearbeiten/Löschen rufen vor dem Publish `Forget()`.
- `modules/chat/internal/vos/vos.go` – Erase in `InOrder`: Disconnect, `Forget()`, dann die Ereignisse; leerer Export über `store.NewExport()`.
- `modules/chat/internal/retention/retention.go`, `cmd/vos-chat/main.go` – `Run`/`Once` bekommen den Hub; gingen Nachrichten oder Gespräche, `Forget()` (in `InOrder`).
- `modules/chat/internal/store/privacy.go` – Export mit `last_read_message_id` je Mitgliedschaft und `sessions` (`created_at`, `expires_at`, ohne Hash).
- Tests: `api_test.go` (`TestStuckClientDoesNotBlockWrites`: je schreibender Route blockiert die Antwort von a, ein Senden von b muss durchgehen; `TestReplayAfterEditAndDelete`), `events_test.go` (`TestForget`, `TestBufferBytes`: 1024 × `conversation.updated` mit 1000 Mitgliedern, Puffer ≤ Grenze und Heap-Zuwachs ≤ 3 × Grenze), `vos_test.go` (Export mit Lesezeiger und zwei Sitzungen ohne Hash; nach Erase beide Sitzungen weg und Replay ab `<boot>.0`/`<boot>.3` nur `reset`, weder Text noch Kennung), `retention_test.go` (Forget nur bei gelöschten Nachrichten), `main_test.go` (zwei Browser derselben Person, nach Erase beide `401`, bob weiter `200`).
- `modules/chat/README.md`, `docs/datenschutz/chat.md` – Puffergrenzen und Leeren, Export-Inhalt, sofortige Abmeldung beim Erase, Secret-Datei mit `(umask 077; …)`.
Prüfungen: ./scripts/check – grün. Zusätzlich `go test -race -count=1 ./modules/chat/...` in `golang:1` (Debian) – grün. Gegenprobe: Die neuen API-Tests schlagen mit dem `api.go` aus Runde 1 fehl (alle 9 Routen blockieren 5 s, Replay liefert alten Text).
Review-Punkte:
- Code 1 [hoch] Mutex über die Antwort – behoben (InOrder, Antwort außerhalb), Test mit hängendem Client je Route.
- Code 2 [niedrig] Duplikat zu core/internal – nur zur Kenntnis, Folgejob „SDK: Verträge für die Pflicht-Endpunkte“ bleibt.
- Security 1 [mittel] Replay nach Erase/Löschen/Bearbeiten/Löschfrist – behoben über `Forget()` (Untergrenze statt gezieltem Entfernen), Tests in api, events, vos, retention.
- Security 2 [mittel] Puffer nur nach Anzahl – behoben, Byte-Grenze 8 MiB; Test mit 1000 Mitgliedern misst Puffer und Heap.
- Security 3 [niedrig] Export ohne Lesezeiger/Sitzungen – behoben, Test.
- Security 4 [niedrig] umask – behoben im README.
- Security 5 [niedrig] Abmeldung – wie vorgegeben Teil 2.
- Zusatzprüfung Sitzungen bei Erase: waren schon sofort ungültig (`Subject` schlägt jede Anfrage in `sessions` nach, Erase löscht alle Zeilen der Person, kein Cache); jetzt mit zwei Sitzungen getestet (Store-Ebene in `vos_test`, HTTP-Ebene in `main_test`).
Hinweise für Reviewer:
- **Forget statt gezieltem Entfernen:** einfacher und ohne Inhaltsanalyse der Ereignisse. Preis: Wer beim Bearbeiten/Löschen gerade nicht verbunden ist (Lücke von ~1 s alle 25 s, oder länger offline), bekommt beim Wiederverbinden `reset` und lädt neu – auch in fremden Gesprächen. Bearbeiten und Löschen sind selten im Vergleich zum Senden; Teil 2 muss `reset` ohnehin können. Forget läuft vor dem Publish der Änderung, darum bekommt, wer bis direkt davor alles hatte, noch das `message.updated`/`message.deleted` statt `reset`.
- **InOrder um Erase:** hält die Schreibreihenfolge auch für die Löschung; Erase samt `wal_checkpoint(TRUNCATE)` blockiert dabei andere Schreibvorgänge kurz (die DB hat ohnehin nur eine Schreib-Connection). Die Löschfrist nimmt `InOrder` nur für `Forget()`, nicht für die Batches.
- Kanäle offener Streams (je bis 64 Ereignisse) können ein gerade gelöschtes Ereignis noch kurz halten, bis es ausgeliefert ist – das ist Live-Zustellung an Mitglieder, kein Replay.
- Byte-Grenze ist eine Abschätzung (`len` + 16 je String + 128 je Ereignis); der Test misst zusätzlich den echten Heap.

Status: OK
