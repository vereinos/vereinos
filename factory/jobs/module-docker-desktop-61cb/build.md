## Runde 1
Status: FERTIG
Commits: ad8d0d0 Reach modules under Docker Desktop over a TCP relay (development)

Geändert:
- `core/internal/supervisor/relaydev.go` (neu) – Bereich der Ports (`B+2k`, 100 Paare, Basis 1024–65336), `checkRelayPort` für Aufträge, `useRelayBinary` (absoluter Pfad, Datei muss existieren, dann dieselbe ELF-/`PT_INTERP`-Prüfung über `Env.Executable`), eine gemeinsame `WARN`-Zeile „development only“.
- `core/internal/supervisor/ingress.go` – `Ingress.Port`; `addRelay` → `relayOverTCP`: kein Mount, Netze `vos-mod-<id>` (Alias `core`) + `vos-relay-<id>`, `ports` 127.0.0.1:h→8081, `extra_hosts host.docker.internal:host-gateway`, Befehl mit `--listen-tcp :8081`/`--core-to-tcp host.docker.internal:<h+1>`; `relayDirOf` erkennt das TCP-Relay (kein Mount, `ports`) → kein Ordner, `restoreRelays`/`start` starten es ohne Ordner.
- `core/internal/supervisor/compose.go` – `RelayNetwork`, Felder `ports`/`extra_hosts` (omitempty, Golden-Dateien unverändert), Ersatzdatei von `remove` nennt `vos-relay-<id>`.
- `core/internal/supervisor/relay.go` – `--listen-tcp`, `--core-to-tcp`, je Strecke genau eines (sonst Exit 2); Limits, Dial, Half-Close unverändert.
- `core/internal/supervisor/relayimage.go` – Fehlermeldungen mit dem Hinweis `GOOS=linux CGO_ENABLED=0 go build … --relay-binary`.
- `core/internal/supervisor/supervisor.go` – `install --dev-relay-port`, `--relay-binary` (nur mit `--allow-rootful`), kein Ingress-Ordner über TCP, Fremdnetz-Prüfung inkl. `vos-relay-<id>` nur im TCP-Modus, Hinweis mit `http://127.0.0.1:<h>`, Usage.
- `core/internal/supervisor/serve.go`, `jobs.go` – `serve --dev-relay-ports`, `--relay-binary`; `relay_port` im Auftrag (nur install, Pflicht genau für `ingress` mit Flag, sonst `400 invalid_request`).
- `core/internal/backchannel/tcp.go` (neu, ohne Build-Tag) – `TCP` mit `Sync(map[id]port)`, `Addr`, `Close`; Listener genau `127.0.0.1:<port>`, gleicher Guard/Server/16-Verbindungen-Limit; belegter Port → einmalige Warnung mit Modul-ID und Port, nächster Tick versucht erneut. `server.go` (neu): `newServer`, `serverLog`, `limitListener`, `errKind` aus `manager_unix.go` herausgezogen, damit sie überall bauen.
- `core/internal/config/config.go`, `edit.go` – `dev_relay_ports`/`VOS_DEV_RELAY_PORTS` (0 = aus), Prüfung Bereich, `supervisor_socket` nötig, Port von `addr` (bei `acme` `tls_http_addr`/`tls_https_addr`) nicht in `[B, B+200)`; per `vos-core config set` editierbar (Test „alle Schlüssel editierbar“).
- `core/cmd/vos-core/backchannel_tcp.go` (neu) – Vergabe (`relayPort`: eigener Port bleibt, sonst kleinstes freies, bindbares Paar, sonst Fehler vor dem Auftrag), `relayUpstream`/`relayPortOf` (exakter String), `relayedPorts` (doppelte Ports → keiner, Warnung), `logDevRelay`.
- `core/cmd/vos-core/backchannel.go`, `modules_wiring.go`, `modules_reload.go`, `main.go` – `startBackchannel` wählt TCP bei `dev_relay_ports`; `relayedModules` im TCP-Modus; `Prepare` setzt `SignIn.RelayPort` (ohne mögliche Adresse im TCP-Modus Fehler statt stiller 400 beim Supervisor), `Register` speichert `http://127.0.0.1:h` nach erneuter Bereichsprüfung; `main.go` nur zwei Felder, ein Feld im Konstruktor, Warnung in `logStartup`.
- `core/internal/modules/jobs.go` – nur `SignIn.RelayPort` und `relay_port` im Auftrag, wenn gesetzt (`manage.go` unverändert).
- Tests: `relaydev_test.go` (Flags/Warnung/Relay-Binary/Compose/Jobs/Lebenszyklus), `relay_test.go` (TCP-Relay), `relay_tcp_integration_test.go`, Golden `testdata/compose-relay-tcp.golden.json`, `names_test.go` (+`vos-relay-`, Teil `relay`), `lifecycle_test.go` (Ersatzdatei mit drei Netzen), `backchannel/tcp_test.go`, `config/devrelay_test.go`, `vos-core/backchannel_tcp_test.go`; `backchannel_shared_test.go` (ohne Build-Tag) enthält jetzt Fixture sowie Allowlist- und Bindungstest und läuft über Socket **und** TCP; `backchannel_test.go` (unix) behält die socket-spezifischen Tests; `packaging_test.go` `TestNoDevelopmentFlags`.
- Doku: `docs/supervisor.md` (Flags, `relay_port`, Namen, Ersatzdatei, neuer Abschnitt „Module mit Oberfläche: Relay über TCP“ mit Compose-Vergleich, Annahme/Vorprobe, austauschbaren Stellen, Sicherheit/Grenzen, sechster Integrationstest), `CONTRIBUTING.md` (Schritte aus Kriterium 12 mit Testmodul `hallo`, busybox-httpd), `docs/ingress.md`, `sdk/kern-erreichen.md` (Docker-Desktop-Satz ersetzt), `docs/konfiguration.md` (neuer Schlüssel), `docs/module-anmeldung.md` (ein Satz, der sonst falsch wäre).

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, alle Go-Tests, Manifeste, shellcheck per Docker; web übersprungen, kein node_modules im Worktree).
- `GOOS=windows go build ./... && go vet ./core/... ./packaging/...` und dasselbe mit `GOOS=darwin` – grün (`docker run -e GOOS=… golang:1-alpine`).
- `-race` (Image `golang:1`, `CGO_ENABLED=1`): `backchannel` komplett, `cmd/vos-core` (Backchannel/Relay/Reload), `supervisor` (Relay/DevFlags/ServeJob/Compose, `-short`) – grün.
- Kriterium 11: `TestIntegrationRelayTCP` grün (golang:1 mit Docker-Socket, Host-CLI und Compose-Plugin eingebunden, `--network host`); zusätzlich `TestIntegrationRelay` (Socket-Modus) grün. Danach Container, Netze und Images genau wie vorher (Listen vorher/nachher verglichen); nur eigene `it-…`-Objekte, kein Prune.
- Kriterium 12 (Windows 11, Docker Desktop): **offen**, manuell. Der Testmodul-Manifest aus CONTRIBUTING besteht `vos module validate`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Annahme `host.docker.internal` → Loopback des Hosts** ist nur durch die Vorprobe in Kriterium 12.5 belegbar (steht in CONTRIBUTING und docs/supervisor.md). Fällt sie durch, funktioniert die Oberfläche trotzdem; austauschbar sind genau zwei Stellen: `hostGateway` in `core/internal/supervisor/ingress.go` (Ziel des Relays) und die Listen-Adresse in `core/internal/backchannel/tcp.go`.
- **Warum `relay_port` in `modules.SignIn`:** So bleibt `core/internal/modules/manage.go` (anderer Job) unberührt; die Vergabe läuft in `Prepare`, gespeichert wird in `Register`. Folge: Im TCP-Modus braucht ein Modul mit `ingress` eine Adresse (Hostname in `public_url`); sonst lehnt der Kern den Auftrag mit Log ab, statt den Supervisor mit `400` antworten zu lassen.
- **Gleichzeitige Installationen:** Zwei `Prepare` zur selben Zeit könnten dasselbe Paar wählen; der Supervisor nimmt aber nur einen Auftrag zur Zeit an (`409 busy`), und doppelte Ports im Bestand bekommen in `relayedPorts` keinen Rückweg (Warnung).
- **Eine Warnung:** Supervisor schreibt genau eine Zeile „development only: …“ für `--dev-relay-port(s)`/`--relay-binary`; die vorhandene Zeile zu `--allow-rootful` bleibt eigenständig. Der Kern schreibt eine Zeile in `logStartup` (vor dem Setzen des Log-Levels).
- **`--relay-binary` wird sofort geprüft** (bei `serve` beim Start, bei `install` vor dem Manifest), auch wenn das Modul keine Oberfläche hat: Ein ausdrücklich gegebenes Flag soll nicht erst im Auftrag scheitern. Eine fehlende Datei ist Exit 2.
- `published` steht als String in `compose.json` (Compose nimmt String und Zahl; der Integrationstest zeigt `HostPort` = h).
- Bindprobe bei der Vergabe: Ein frisch geschlossener Listener; unter Windows kann ein Prozess, der `0.0.0.0:<port>` ohne Exklusivität hält, die Probe auf 127.0.0.1 trotzdem bestehen lassen – dokumentiertes Restrisiko „127.0.0.1 ist für jeden lokalen Prozess offen“.

Status: OK
