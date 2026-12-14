# Build: Rückweg vom Modul zum Kern (Teil 4)

## Runde 1
Status: FERTIG
Commits:
- 94ed5c1 Relay module connections to the core over a socket
- 7b2f9ad Serve the back channel of modules in the core
- 2fb5c3a Document the way from modules back to the core

Geändert:
- `core/internal/manifest/manifest.go` – Konstante `CoreURL = "http://core:8080"` als Teil des Modul-Vertrags; `manifest_test.go` prüft, dass der Host `core` reserviert ist.
- `core/internal/supervisor/relay.go` – Flags `--core-listen`/`--core-to` (nur zusammen), `serveRelay` auf `dialFunc` verallgemeinert (2 s Dial, Half-Close), zweite Strecke TCP → `core.sock` mit höchstens 16 Verbindungen; fehlt der Socket, wird die Verbindung geschlossen, Log nur `errKind`; SIGTERM beendet beide Strecken.
- `core/internal/supervisor/compose.go` – `composeNetworks` (Liste oder, nur mit Aliassen, Map), damit `vos_relay` den Alias `core` in `vos-mod-<id>` bekommt und alle anderen Dienste byte-gleich bleiben (Golden-Dateien unverändert).
- `core/internal/supervisor/ingress.go` – Relay-Kommando mit den Core-Flags, `VOS_CORE_URL` für jedes Modul mit `ingress`, Ordnermodus `os.ModeSticky|0o733` (01733), `CoreSocketName`, `remove` kennt `core.sock`.
- `core/internal/supervisor/*_test.go` – Compose (Alias, Flags, Env auch mit egress/postgres, Round-Trip von `compose.json`), Ordnermodus nach install/start/serve auf altem 0713-Ordner, remove mit/ohne `--purge` samt `core.sock`, Relay-Tests für den Rückweg (Bytes + Half-Close, fehlender Socket, 17. Verbindung wartet, falsche Flags), Integrationstest um `wget http://core:8080/x` aus dem Modul erweitert.
- `core/internal/oidc/module.go`, `http.go` – `WithModule`/`ModuleFrom`; `VerifyClient` lehnt fremde Clients über den Rückweg nach gleicher Arbeit ab (Code bleibt unverbraucht, da die Client-Prüfung vor dem Einlösen liegt); `userinfo` 401 bei fremdem Token; Discovery über den Rückweg mit Basis `manifest.CoreURL` für token/userinfo/jwks.
- `core/internal/backchannel/` (neu) – `Manager` (Unix) mit Sync, 5-s-Abgleich (Tick einspeisbar), Inode-Vergleich, nur eigene Sockets ersetzen/löschen, `SetUnlinkOnClose(false)`, `chmod 0666`, HTTP/1.1-Server mit den Grenzen der Spec, 16 Verbindungen je Modul; Guard je Modul (Header entfernen, 12 MiB, Token-Bucket 20/s Burst 100 mit Warnung max. 1×/min, `oidc.WithModule`); Stub für Nicht-Unix.
- `core/cmd/vos-core/backchannel.go` (neu) – Allowlist-Mux mit denselben Handler-Instanzen, `startBackchannel`/`stopBackchannel`, `relayedModules` (nur Upstream = abgeleiteter Relay-Socket), `ingressDirOf`.
- `core/cmd/vos-core/main.go`, `calendar_wiring.go`, `inbox_wiring.go`, `modules_reload.go`, `modules_wiring.go` – `newHandler` liefert zusätzlich den Rückweg-Handler; Kalender/Postfach geben ihren Modul-Handler heraus; Snapshot kennt die Upstreams; `reloadModules` ruft nach dem Tausch `Sync`; `run` startet nach dem ersten Laden und schließt am Ende.
- `core/cmd/vos-core/*_test.go` – Aufrufe von `newHandler` angepasst; `backchannel_test.go` (neu) für Allowlist, Bindung, Discovery, Grenzen/Logs, Install/Remove ohne Neustart mit parallelen Anfragen während Reloads.
- `packaging/systemd/vos-core.service` – `ReadWritePaths=-/run/vereinos-supervisor`; `packaging_test.go` (`TestCoreUnitPaths`) und `check-units` (Pfad im Unit und tmpfiles-Ordner 2750 vereinos-supervisor:vereinos) angepasst.
- Doku: `docs/supervisor.md` (Relay, Rückweg, Ordnermodus, Umgebung, Härtungstabellen, Zustandsordner, Integrationstest, Docker Desktop), `docs/ingress.md` (Abschnitt „Rückweg“), `docs/module-anmeldung.md` („Grenze“ ersetzt, `VOS_CORE_URL`, Discovery mit erwartetem Issuer: go-oidc `InsecureIssuerURLContext`, oauth4webapi `expectedIssuer`), neue Seite `sdk/kern-erreichen.md`, `sdk/pflicht-endpunkte.md` (JWKS über `VOS_CORE_URL`), je ein Satz zur Basis-URL in `sdk/{notifications,tiles,calendar,inbox}.md`.

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, alle Go-Tests, Manifeste, shellcheck per Docker; web übersprungen, kein node_modules im Worktree).
- `GOOS=windows go build ./... && go vet ./core/... ./packaging/...` – grün (Docker `golang:1-alpine` mit `-e GOOS=windows`, da `scripts/go-run` GOOS nicht durchreicht); zusätzlich `GOOS=darwin go vet` der betroffenen Pakete grün.
- Kriterium 9, `-race`: `go test -race` für `backchannel`, `cmd/vos-core`, `supervisor`, `oidc` (Auswahl Backchannel/Relay/Reload/Manager/Guard) grün – im lokal vorhandenen Image `golang:1` mit `CGO_ENABLED=1` (Alpine hat keinen C-Compiler).
- Kriterium 10, Docker: `TestIntegrationRelay` grün, gelaufen in `golang:1` mit eingebundenem Docker-Socket und Host-CLI, `TMPDIR` unter `/tmp/vosit.*` am selben Pfad. Eigene Objekte (`vos-<it-id>`-Projekt, Netz, Image `vos-test-it-…`, `vos-relay:<hash>`) hat der Test selbst entfernt; danach keine `vos-`-Container, -Netze, -Images oder -Volumes übrig. Keine fremden Objekte angefasst, kein Prune.
- Kriterium 11 (Debian-13-VM, Paket, rootless): **offen**, manuell durch einen Menschen.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Idle-Verbindungen zählen zum Limit:** Höchstens 16 Verbindungen je Modul heißt auch: Ein Modul mit mehr als 16 Keep-alive-Verbindungen im Pool blockiert sich selbst, bis `IdleTimeout` (60 s) greift. Go-Standard (`MaxIdleConnsPerHost=2`) ist unkritisch; in `sdk/kern-erreichen.md` steht der Hinweis. Die Tests nutzen deshalb einen Client je Modul.
- **Fenster beim Entfernen:** Der 5-s-Abgleich des Kerns könnte `core.sock` theoretisch genau zwischen dem Löschen der bekannten Dateien und `os.Remove(<id>)` im Supervisor neu anlegen; dann meldet `remove` „files the supervisor did not write“. Das Fenster ist Mikrosekunden kurz; beim Entfernen über die Oberfläche nimmt der Kern das Modul ohnehin erst nach dem Auftrag aus dem Abgleich (Unregister → Reload). Nicht weiter abgesichert.
- **Gruppe von `<id>/`** (aus dem Code gelesen, nicht auf der VM geprüft): Weil `ensureIngressDir` `ingress/` auf `0750` ohne setgid setzt, bekommt `<id>/` die Gruppe des Supervisors, der Kern ist dort also „andere“. Mit `01733` hat er trotzdem `wx`; die Formulierung „Kern (Gruppe)“ aus der Spec steht so in der Doku, technisch reicht beides.
- **ServeMux:** Unsaubere Pfade (`/a/../b`) beantwortet der Rückweg-Mux wie jeder `ServeMux` mit `301` auf den bereinigten Pfad, der dann `404` ist; keine Route außerhalb der Liste wird erreicht.
- **Relay-Log:** Läuft der Kern nicht, schreibt das Relay je abgewiesener Verbindung eine Zeile (`the core did not accept the connection`, nur errno). Ein Modul, das in enger Schleife wiederholt, erzeugt so viele Zeilen; Docker begrenzt das Log (10m×3). Drosselung wäre eine kleine Folgeänderung.
- **413:** Mit `Content-Length` > 12 MiB antwortet der Guard sofort (`Connection: close`); ohne Länge begrenzt `MaxBytesReader`, die Route meldet dann ihren eigenen Fehler.
- **`newHandler`** hat jetzt drei Rückgabewerte; die Desk-Quelle der Kacheln wird weiterhin als letzte registriert (Reihenfolge unverändert).
- **Bestandsmodule:** `compose.json` wird nicht nachgezogen (Spec „Nicht im Umfang“); Doku nennt Entfernen + Neuinstallation.

Vorschlag für `docs/architektur.md` (nicht geändert, für einen Menschen): In Abschnitt 2 den Pfeil „nur Kern-API“ konkretisieren, etwa: „Module mit `ingress` erreichen den Kern unter `http://core:8080` (`VOS_CORE_URL`): Das Relay des Moduls reicht die Verbindung an einen Unix-Socket des Kerns je Modul weiter; der Socket ist die Identität des Moduls, erreichbar sind nur Anmeldung (Token, UserInfo, JWKS, Discovery) und die Modul-APIs (docs/ingress.md, „Rückweg“).“

Status: OK

## Runde 2
Commits: f4a3fdd Keep the name core away from the host's DNS; fd1db97 Keep the module's name away from the host's DNS in the relay (Nachtrag auf Bitte des Koordinators)

Geändert:
- `core/internal/supervisor/compose.go` – Felder `dns_search`/`dns_opt` (omitempty) am Dienst, ans Ende der Struktur gesetzt, damit kein Umbruch der Ausrichtung entsteht.
- `core/internal/supervisor/ingress.go` – Dienst `vos_relay` bekommt ebenfalls `dns_search: ["."]` und `dns_opt: ["ndots:1"]` (kein `depends_on`), damit `--to <id>:<port>` nie über Host-DNS/Suchdomänen aufgelöst wird (fd1db97).
- `core/internal/supervisor/ingress.go` – `addRelay` setzt am Moduldienst `dns_search: ["."]`, `dns_opt: ["ndots:1"]` und `depends_on.vos_relay: service_started` (ein vorhandenes `depends_on.db` bei postgres bleibt).
- `core/internal/supervisor/ingress_test.go` – Prüfungen für sqlite, egress und postgres (db bleibt `service_healthy`), Relay mit `dns_search`/`dns_opt` (genaue Schlüsselliste im Relay-Test), aber ohne `depends_on`, `db` ohne DNS-Schlüssel, Modul ohne `ingress` ohne `dns_search`/`dns_opt`/`depends_on`.
- `core/internal/supervisor/integration_ingress_test.go` – `/etc/resolv.conf` im laufenden Modul: keine `search`/`domain`-Zeile, `ndots:1`; zusätzlich `docker inspect` von Modul und Relay: `DnsSearch=["."]`, `DnsOptions=["ndots:1"]` (das Relay-Image hat keine Shell).
- `docs/supervisor.md` – „Kern (Gruppe)“ korrigiert (Kern ist an `<id>/` im Paket „andere“), neuer Absatz „Namen nur im eigenen Netz“ (Modul und Gegenrichtung Relay), Zeile „DNS“ in der Härtungstabelle des Relays, Integrationstest-Beschreibung ergänzt.
- `sdk/kern-erreichen.md` – ein Satz: Module setzen keinen eigenen DNS-Server/Suchdomänen und fragen keinen externen Resolver (auch kein DoH) nach `core`.

Entscheidung DNS (Befund security-1):
- `dns_search: ["."]` ist die Form, die Compose (2.40) annimmt und Docker (29.1) umsetzt: Gegenprobe am Host mit `search [geschwärzt]` – ohne Option steht `search [geschwärzt]` in `/etc/resolv.conf` des Containers, mit Option keine `search`-Zeile („Overrides: [search]“). Damit ist der konkrete Abfluss an `core.<suchdomäne>` zu.
- Das allein reicht nicht: Dockers Resolver reicht dann `core.` (ein Label) an den Resolver des Hosts weiter. Nachgewiesen mit dem Hostnamen ohne Punkt, den der Host-Resolver (systemd-resolved) auflöst: ohne `ndots` kommt aus dem Container die Adresse 127.0.1.1 zurück, mit `dns_opt: ["ndots:1"]` eine leere Antwort. Libnetwork reicht Namen ohne Punkt nicht weiter, wenn `ndots` ausdrücklich gesetzt ist (seit Jahren so, aber nicht als Vertrag dokumentiert). Ohne die Option könnte ein Router/dnsmasq/LLMNR im LAN ein Gerät „core“ nennen. `ndots:1` ändert für Module sonst nichts (keine Suchliste, Namen mit Punkt gehen wie vorher zuerst absolut).
- `depends_on: service_started` sorgt beim Start für den Alias; bei einem Neustart des Relays schlägt die Auflösung jetzt fehl, statt nach außen zu gehen.
- Nicht gewählt: `extra_hosts: core:<ip>` (bräuchte feste Subnetze je Modulnetz, IPAM-Planung, Kollisionen) und `VOS_CORE_URL` mit `core.` (würde ebenfalls weitergereicht, und der Punkt im Host-Header stört Bibliotheken).

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, alle Go-Tests, Manifeste, shellcheck; web übersprungen, kein node_modules im Worktree).
- `TestIntegrationRelay` – grün (Docker `golang:1` mit Socket, Host-CLI, `TMPDIR` unter `/tmp/vosit.*` am selben Pfad), inklusive neuer resolv.conf-/inspect-Prüfungen, `http.sock` → Modul und `wget http://core:8080/x`; nach fd1db97 erneut gelaufen, grün. Danach keine `vos-`-Container, -Netze, -Images, -Volumes übrig; die Probecontainer der DNS-Gegenprobe (Projekt `vosdnstest-a5a9`) mit `compose down` entfernt. Keine fremden Objekte angefasst, kein Prune.
- Golden-Dateien (sqlite, none) unverändert: Module ohne `ingress` bleiben byte-gleich.

Review-Punkte:
- security-1, Befund 1 (DNS-Abfluss) – behoben wie oben.
- security-1, Nebenbei docs/supervisor.md:288 – behoben.
- code-1, Befunde 1–3 (niedrig: Relay-Log-Drosselung, Sperre in `check()`, Architektur-Text für Menschen) – laut Auftrag nicht Teil dieser Runde, bleiben Folgearbeit/offen.

Hinweise für Reviewer:
- **Gegenrichtung geschlossen (fd1db97):** Das Relay löste `--to <id>:<port>` mit den Suchdomänen des Hosts auf; bei laufendem Relay, gestopptem Modul und `egress: true` hätten Anfragen der Oberfläche (mit Kopfzeilen der Nutzer) an `<id>.<suchdomäne>` gehen können. Jetzt dieselben zwei Einstellungen am Relay; fehlt das Modul, schlägt die Verbindung fehl.
- Bestandsmodule bekommen die Einstellungen wie `VOS_CORE_URL` erst mit neuer `compose.json` (Entfernen + Installation).
- Kriterium 11 (VM, Paket, rootless) bleibt offen; dort zusätzlich `/etc/resolv.conf` im Modul ansehen, da rootless Docker den Upstream anders erreicht.

Status: OK
