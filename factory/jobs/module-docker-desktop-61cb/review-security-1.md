# Security-Review Runde 1
## Befunde
1. [niedrig] core/internal/supervisor/ingress.go:245-252 (relayOverTCP) und core/internal/supervisor/relay.go:161 (dialTo) – Im TCP-Modus hängt das Relay zusätzlich im nicht-internen Netz `vos-relay-<id>`. Damit leitet der eingebettete DNS von Docker Namen, die er nicht kennt, an die Resolver des Hosts weiter. Im Socket-Modus geschieht das nicht, weil das Relay dort nur im `internal`-Netz hängt. `--to <id>:<port>` wird bei jeder Verbindung neu aufgelöst. Läuft der Modul-Container gerade nicht (Absturz, `restart: unless-stopped`-Schleife, Start), geht die Anfrage `"<id>."` nach außen. Der Fehlerfall: Ein Router-dnsmasq löst einen LAN-Host mit gleichem Namen auf (z. B. „kalender“), oder eine TLD-Apex hat einen A-Eintrag. Dann reicht das Relay Besucheranfragen samt Modul-Cookies und Autorisierungscode an diesen Host weiter. Damit stimmt der Satz in docs/supervisor.md:600 „verbindet aber nur fest zu `<id>:<port>`“ nur, solange das Modul läuft. Folgen hat das nur in der Entwicklung mit Testdaten. → Im TCP-Modus beim Relay das Wählziel von `--to` prüfen: nur Adressen aus dem Subnetz einer direkt angebundenen Schnittstelle, die nicht zu `vos-relay-<id>` gehört; sonst Verbindung schließen und die Fehlerart loggen. Mindestens den Satz in docs/supervisor.md:600 um dieses Restrisiko ergänzen.
2. [niedrig] docs/supervisor.md:597 – Laut Doku ist 127.0.0.1 „für jeden lokalen Prozess offen“. Es fehlt, dass auch jede Webseite im Browser des Entwicklers `http://127.0.0.1:<h>` erreicht. Per DNS-Rebinding kann sie Antworten der Modul-Oberfläche auch lesen, denn weder das Relay noch das Modul prüfen den `Host`-Header. `h+1` ist unkritisch: Cookie wird entfernt, Token und Modul-APIs brauchen das Secret. → Den Satz um „auch Webseiten im lokalen Browser (DNS-Rebinding)“ ergänzen. Optional später: Im TCP-Modus nur `Host: 127.0.0.1:<h>`/`localhost:<h>` oder den Modul-Host aus `module_url` annehmen.

## Ohne Befund geprüft
- **Einschalten nur ausdrücklich:**
  - Supervisor: `--dev-relay-ports`, `--dev-relay-port` und `--relay-binary` ohne `--allow-rootful` ergeben Exit 2 (serve.go, supervisor.go). Der Bereich ist geprüft: `B` von 1024 bis 65336, `h` von 1024 bis 65534.
  - Kern: eigener Schlüssel `dev_relay_ports`, nur zusammen mit `supervisor_socket`; der Port von `addr` (bzw. `tls_http(s)_addr`) liegt nicht in `[B, B+200)`.
  - Beide schreiben eine `WARN`-Zeile.
  - `packaging_test.TestNoDevelopmentFlags` deckt Units, Maintainer-Skripte, `build-deb`, `install.sh` und `tmpfiles.conf` ab und ist grün.
- **Socket-Modus byte-gleich:**
  - Alle bisherigen Golden-Dateien sind unverändert, nur `compose-relay-tcp.golden.json` ist neu.
  - Der Relay-Befehl im Socket-Modus ist unverändert, die Flag-Prüfung ist inhaltlich gleich (`listenAddrOK`/`dialAddrOK` = alte Prüfung).
  - `relay_port` geht nur bei Wert ≠ 0 in den Auftrag (modules/jobs.go).
  - `Prepare`/`noAddress` verhalten sich ohne `dev_relay_ports` wie bisher.
  - `checkOwnership` nimmt `vos-relay-<id>` nur im TCP-Modus auf.
  - Die Ersatzdatei von `remove` nennt `vos-relay-<id>` zusätzlich. `compose down` entfernt nur Netze mit Projekt-Label, ein fremdes Netz bleibt also unberührt.
- **Nur 127.0.0.1:**
  - Das Relay veröffentlicht `host_ip 127.0.0.1` → 8081.
  - Der Kern lauscht genau auf `127.0.0.1:<h+1>` (backchannel/tcp.go, mit `ValidID` und Portbereich geprüft).
  - Die Bindprobe läuft nur auf 127.0.0.1.
  - Innerhalb des Containers lauschen `:8080`/`:8081` nur in den eigenen Netzen. Das Modul erreicht über 8081 nur sich selbst.
- **Identität am Port `h+1`:**
  - Je Modul gibt es einen eigenen Guard (`newGuard(id, …)` → `oidc.WithModule`), denselben `newServer` und dasselbe `limitListener`.
  - Die Identität hängt nur am Port und nie an Headern: Cookie, `Forwarded`, `X-Forwarded-*` und `X-Real-Ip` werden entfernt.
  - Für die Allowlist ist es derselbe Handler.
  - Allowlist- und Bindungstests laufen über Socket **und** TCP (`backchannel_shared_test.go`: fremdes Secret → `401 invalid_client`, `/api/v1/members` → 404).
  - Module-APIs (`notify` u. a.) verlangen weiter Basic-Auth mit dem Client-Secret.
- **Vergabe und Validierung von `relay_port`:**
  - Der Supervisor nimmt nur `B+2k` mit `k < 100` an, nur bei `install` mit `ingress` und gesetztem Flag. Sonst antwortet er `400 invalid_request`, auch bei `remove` mit `relay_port`.
  - Der Kern leitet den Upstream selbst ab und prüft den Bereich in `Register` erneut.
  - `relayPortOf` verlangt den exakten String.
  - Doppelt vergebene Ports bekommen keinen Rückweg (Warnung).
  - Die Parität verhindert, dass ein `h` auf ein `h+1` fällt.
- **`--relay-binary`:**
  - Der Pfad wird absolut gemacht, die Datei muss existieren.
  - Es gilt dieselbe ELF-Prüfung ohne `PT_INTERP`; der Image-Tag kommt aus dem SHA-256.
  - Im Log steht nur ein Bool, nicht der Pfad.
  - Ohne das Flag ist das Verhalten unverändert.
- **Relay-Netz mit Internet:**
  - Feste Ziele: `--to <id>:<port>` und `--core-to-tcp host.docker.internal:<h+1>`.
  - Das Modul bleibt im `internal`-Netz, der Moduldienst ist byte-gleich zum Socket-Modus.
  - Siehe Befund 1 zur Namensauflösung.
- **DNS-Sperre aus Teil 4 erhalten:** Modul und Relay behalten `dns_search ["."]` und `ndots:1`. `host.docker.internal` kommt über `extra_hosts` aus `/etc/hosts`.
- **Logs:** Sie nennen nur Modul-ID, Port, Fehlerart (`errKind`) und Bools. Es gibt keine Secrets, Inhalte oder personenbezogenen Daten. `serverLog` verwirft die Zeilen von net/http.
- **Restrisiken dokumentiert** (docs/supervisor.md, Abschnitt „Sicherheit und Grenzen“, und docs/ingress.md):
  - lokale Prozesse an `h` und `h+1`;
  - Ports belegen, wenn Kern oder Relay aus sind;
  - `egress`-Module erreichen `h+1` fremder Module, wo das Secret mit der Bindungsprüfung `ModuleFrom == client_id` schützt.
- **Lieferkette:** keine neuen Abhängigkeiten.
- **DSGVO:** keine neuen personenbezogenen Daten.
- **Container-Härtung des Relays unverändert:** Benutzer 65532, read-only, `cap_drop ALL`, `no-new-privileges`, Limits.
- **Tests:** `./scripts/go-run go test -short -count=1` für `backchannel`, `config`, `supervisor`, `cmd/vos-core` und `packaging` ist grün.

Urteil: OK
