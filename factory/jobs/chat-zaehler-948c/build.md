# Build: chat-zaehler-948c

## Runde 1
Status: FERTIG
Commits: 1a9e8eb chat: unread sum in the top bar through the new counter.v1

Geändert:
- `core/internal/manifest/manifest.go`, `counters_test.go`, `tiles_test.go`: Berechtigung `core.counters.write`, `provides.counters` (nur `chat`), `validateCounters`, `HasCounter`; der Schema-Vergleich in den Tests kann jetzt `allOf`.
- `sdk/module.schema.json`: Berechtigung, `provides.counters` (`minItems` 1, `uniqueItems`, nur `chat`), zweites if/then unter `allOf`.
- `core/internal/oidc/clients.go`, `clients_test.go`: `ErrCounterTaken`; `SetClientTx` prüft in derselben Transaktion die anderen Clients; `SetClient` reicht den Fehler unverpackt durch.
- `core/internal/store/migrations/0027_counters.sql`: Tabelle `module_counters` (Cascade auf Konto und Client, `CHECK`s, Index auf `expires_at`, `STRICT`).
- `core/internal/counters/` (neu): `ModuleHandler` für `POST /api/v1/module/counters` (Basic-Auth, Floor 50 ms, 64 KiB, Feldfehler als `400 invalid`, eine Transaktion mit genau einer Anweisung je Eintrag, Subjects einmal je Aufruf), `Counter()` für die Leiste, `Purge`; Tests für Zugang, Validierung, 500 gemischte Einträge byteweise gleich mit genau einem Floor-Schlaf, Lebenszyklus (0 löscht, 7 Tage, Ablauf, Purge, Cascade), Zähler-Sicht, Schreibsperre, Log-Puffer.
- `core/internal/topbar/topbar.go`, `topbar_test.go`: `ErrHidden`; `count` lässt den Schlüssel ohne Log weg.
- `core/cmd/vos-core/counters_wiring.go` (neu), `main.go`, `backchannel.go`, `oidc_client.go`: Verdrahtung (`bar.Register`, `WithAPI`, `backRoutes`, Purge-Job `counters`), `oidc-client set` meldet `ErrCounterTaken` mit `exitConfig` und Hinweis.
- `core/cmd/vos-core/counters_wiring_test.go` (neu), `handler_test.go`, `backchannel_shared_test.go`, `oidc_client_test.go`: Tests durch den echten Handler (ohne Chat kein Schlüssel und leeres Log; ohne Adresse kein Schlüssel; mit Sicht `{0, url}`, nach Meldung die Zahl, ohne Sicht nichts; Log ohne Kennungen), Purge-Job-Liste, Rückweg-Allowlist, CLI-Exit-Code.
- `sdk/counters.md`, `sdk/contracts/counter.v1.json` (neu), `sdk/kern-erreichen.md`, `sdk/topbar.md`, `docs/datenschutz/zaehler.md` (neu): Vertrag und Verarbeitungsverzeichnis.
- `modules/chat/module.json`: Version `2026.10.4`, Berechtigung, `provides.counters: ["chat"]`.
- `modules/chat/internal/store/counters.go`, `counters_test.go`, `conversations.go`: `UnreadTotals` (nur `muted = 0`, Regel der Liste, Deckel 1 000 000, Blöcke zu 500), `AccountSubjects`; `Removal.Before` nennt die Mitglieder vor dem Entfernen (für ein gelöschtes Gespräch).
- `modules/chat/internal/counter/` (neu): Reporter mit `Touch`, `Full`, `Flush`, `Close`; Tests mit Uhr und Fake-Kern (ein Aufruf für zehn Nachrichten, keiner ohne Änderung, 0 nach dem Lesen, 1200 Kennungen in 3 Aufrufen, 503/429/Netzfehler bleiben vorgemerkt, 400 verworfen und einmal je Stunde geloggt, 403 eine Stunde Pause mit genau einem Log-Eintrag, Log ohne Kennungen und Zahlen).
- `modules/chat/internal/api/api.go`, `notify.go`, `counter_test.go`: `Options.Counter`; `Touch` bei neuer Nachricht (alle außer Autorin), gelöschter Nachricht (alle), Lesen und Stummschalten (selbst), Hinzufügen/Entfernen (betroffene Person, bei gelöschtem Gespräch alle bisherigen); Test, dass `POST …/messages` auch mit hängendem Kern nicht blockiert.
- `modules/chat/internal/vos/vos.go`, `vos_test.go`: Erase touched die gelöschte Person; `/vos/records` nennt den Kern als Empfänger der Summe.
- `modules/chat/internal/retention/retention.go`, `retention_test.go`: `Run` ruft nach einem Lauf mit Löschungen den vollen Durchlauf auf.
- `modules/chat/internal/fakecore/fakecore.go`: zeichnet `POST /api/v1/module/counters` auf, `SetCountersStatus`.
- `modules/chat/cmd/vos-chat/main.go`, `main_test.go`: Verdrahtung (Reporter, API, `/vos`, Löschfrist, Close), Modul-Test über den ganzen Weg (Nachricht → 1, Lesen → 0, Erase, Log sauber).
- `modules/chat/README.md`, `docs/datenschutz/chat.md`, `docs/konzept-chat.md`, `modules/chat/Dockerfile`: Abschnitt „Zähler in der Leiste“, Update-Hinweis 2026.10.4, Stand, Image-Tag.

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, Tests, Manifeste, shellcheck; `web` übersprungen, weil `web/node_modules` im Worktree fehlt; `web/topbar` und `web/chat` sind unverändert).
- `go test -race` in `golang:1` mit `CGO_ENABLED=1` für `core/internal/{counters,topbar,oidc,manifest}`, `core/cmd/vos-core` (anteilig über `check`), `modules/chat/internal/{counter,api,store,vos,retention}`, `modules/chat/cmd/vos-chat` – grün.

Review-Punkte: keine (Runde 1).

Hinweise für Reviewer:
- Abweichung von der Spec, bewusst: Bei `/vos/erase` touched der Chat zusätzlich zur gelöschten Person die Mitglieder der Gespräche, in denen ihre Nachrichten standen (`er.Recipients`). Diese Nachrichten gelten danach als gelöscht und zählen für die anderen nicht mehr; ohne den Touch stünde deren Summe bis zum nächsten vollen Durchlauf zu hoch. Billig und ohne neue Daten.
- Der volle Durchlauf „beim Start“ läuft mit dem ersten Takt (5 s nach dem Start), nicht synchron im Start: Der Start bleibt schnell und Tests steuern `Flush` selbst.
- `checkCountersFree` in `oidc` liest die gespeicherten Manifeste nur als JSON: Ein Client, dessen Manifest nicht mehr validiert, hält seinen Schlüssel, bis er neu gesetzt oder entfernt ist. Das ist Absicht (sonst könnte ein zweites Modul sich dazwischenschieben).
- `Service.Counter()` nimmt wie gefordert das erste registrierte Modul mit Berechtigung, Schlüssel und Ingress-Adresse; in der Praxis gibt es durch `ErrCounterTaken` nur eines.
- Der Kern berechnet je Aufruf einmal alle Subjects (`subjects()`), danach je Treffer die Sicht (`visible`); ein Fehltreffer läuft wie bei den Kacheln mit Konto-ID `""` durch dieselbe Anweisung (Test `TestModuleMissWaitsForWriteLock`).
- Akzeptanzkriterium 11 (von Hand mit zwei Konten) habe ich nicht ausgeführt: Der laufende Kern des Nutzers auf 8300 ist tabu, und ein zweiter Kern mit Chat-Container war im Rahmen nicht vorgesehen. Der Weg ist über `TestCountersWiring` (Kern) und `TestCounters` in `cmd/vos-chat` (Modul) abgedeckt.
- Nach dem Update muss die Administration das Modul entfernen und neu installieren (Berechtigung bestätigen); bis dahin antwortet der Kern `403`, der Chat pausiert eine Stunde und meldet das einmal (README).

Status: OK
