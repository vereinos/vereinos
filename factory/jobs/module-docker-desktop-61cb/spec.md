# Module unter Docker Desktop erreichbar (Entwicklung, TCP-Relay)

## Ziel
Wer auf Windows 11 oder macOS mit Docker Desktop entwickelt, kann heute kein Modul mit Oberfläche nutzen: Unix-Sockets per Bind-Mount gehen nicht über die VM-Grenze, also funktionieren weder der Ingress (`http.sock`) noch der Rückweg (`core.sock`). Unter Windows bricht `install` sogar vorher ab, weil `vos-supervisor.exe` kein Linux-ELF ist und deshalb nicht als Relay laufen kann. Danach lässt sich ein ausdrücklich eingeschalteter Entwicklungsmodus nutzen: Das Relay spricht TCP auf 127.0.0.1, und „Öffnen“ und `http://core:8080` funktionieren wie unter Linux. Produktion (rootless, Unix-Sockets) bleibt byte-gleich.

## Umfang
**Entscheidungen**
- **Feste Ports je Modul aus einem Bereich; der Kern vergibt sie.** Ab einer Basis `B` gibt es 100 Paare: `h = B+2k` ist der Ingress (Relay veröffentlicht `127.0.0.1:h`), `h+1` ist der Rückweg (Kern lauscht auf `127.0.0.1:h+1`).
  - Der Kern speichert nur `http://127.0.0.1:h` als Upstream in der vorhandenen Spalte und leitet `h+1` daraus ab. Es gibt keine Meldung vom Supervisor und keine Migration (0027 bleibt frei).
  - Dynamische Ports von Docker scheiden aus: Sie ändern sich beim Neuerzeugen des Containers, und der Kern müsste sie einer Antwort des Supervisors glauben.
- **Nur mit `--allow-rootful`** (Supervisor) bzw. eigenem Schlüssel (Kern), nie im Debian-Paket. Beim Start schreiben Kern und Supervisor je eine `WARN`-Zeile „development only“.
- **`host.docker.internal`** steht über `extra_hosts: ["host.docker.internal:host-gateway"]` in `/etc/hosts` des Relays. Das Relay ist rein Go, ohne cgo und ohne `nsswitch.conf`, und schaut deshalb zuerst in `/etc/hosts`: Es gibt keine DNS-Anfrage, auch kein Abfluss an fremde Resolver. Auch ohne diesen Eintrag störte die DNS-Sperre aus Teil 4 nicht: Der Name hat zwei Punkte (≥ `ndots:1`) und wird absolut gefragt, ohne Suchdomäne. `ndots` sperrt nur Namen ohne Punkt. `dns_search`/`dns_opt` bleiben unverändert.
- **Annahme:** Docker Desktop leitet Verbindungen zu `host.docker.internal` an den Loopback des Hosts weiter (Windows/macOS). Die Vorprobe in Kriterium 12 prüft das. Unter Linux erreicht der Weg einen Kern auf 127.0.0.1 nicht; dort gibt es Sockets.

**Supervisor (`core/internal/supervisor`)**
- **Neue Flags**, jedes nur zusammen mit `--allow-rootful`, sonst Exit-Code 2:
  - `serve --dev-relay-ports <B>` mit `1024 ≤ B ≤ 65336`.
  - `install --dev-relay-port <h>` für die Kommandozeile.
  - `install`/`serve --relay-binary <pfad>`: Statt `os.Executable()` wird eine statische Linux-Datei importiert. Die Prüfung ist dieselbe (ELF, kein `PT_INTERP`), dazu der Hinweis `GOOS=linux CGO_ENABLED=0 go build`.
- **`POST /v1/jobs` install:** neues Feld `relay_port` (Zahl).
  - Bei `--dev-relay-ports` ist es Pflicht für Module mit `ingress` und muss `B+2k` mit `0 ≤ k < 100` sein.
  - Ohne das Flag, bei Modulen ohne `ingress` oder bei falschem Wert: `400 invalid_request`.
- **Relay:** `--listen-tcp <[host]:port>` als Alternative zu `--listen` und `--core-to-tcp <host:port>` als Alternative zu `--core-to`, jeweils genau eines von beiden, sonst Exit-Code 2. Sonst bleibt alles gleich: 2 s Dial, Half-Close, 64/16 Verbindungen; ist der Kern nicht da, wird die Verbindung geschlossen und das Relay läuft weiter.
- **Compose im TCP-Modus:** `vos_relay` ändert sich gegenüber dem Socket-Modus nur so:
  - kein Mount;
  - Netze `vos-mod-<id>` (Alias `core`) und das neue `vos-relay-<id>` (nicht `internal`, Funktion `RelayNetwork`);
  - `ports: [{target 8081, host_ip 127.0.0.1, published h}]`;
  - `extra_hosts` wie oben;
  - `command relay --listen-tcp :8081 --to <id>:<port> --core-listen :8080 --core-to-tcp host.docker.internal:<h+1>`.

  Der Moduldienst ist byte-gleich zum Socket-Modus: nur das eigene Netz, `VOS_CORE_URL=http://core:8080`.
- **Lebenszyklus:**
  - `install` legt im TCP-Modus keinen `<ingress_dir>` an.
  - `relayDirOf`/`restoreRelays` erkennen das TCP-Relay (kein Mount, `ports`) und starten es ohne Ordner neu.
  - Die Ersatzdatei von `remove` (`.down-<id>.json`) nennt auch `vos-relay-<id>`.
  - Die Prüfung auf fremde Netze umfasst `vos-relay-<id>`.

**Kern (`core/internal/config`, `backchannel`, `cmd/vos-core`, `modules`)**
- **Konfiguration:** `dev_relay_ports` / `VOS_DEV_RELAY_PORTS` = `B`, leer heißt aus.
  - Es braucht `supervisor_socket`.
  - Der Port von `addr` darf nicht in `[B, B+200)` liegen, sonst Konfigurationsfehler.
- **Vergabe (`provisioner`):**
  - Bei Neuinstallation behält das Modul sein `h`, wenn sein Upstream schon `http://127.0.0.1:h` im Bereich ist.
  - Sonst bekommt es das kleinste Paar, das kein anderer Upstream belegt und dessen beide Ports sich auf 127.0.0.1 gerade binden lassen.
  - Ist kein Paar frei, gibt es einen Fehler vor dem Auftrag.
  - Der Job trägt `relay_port`, `Register` speichert `http://127.0.0.1:h`.
- **`backchannel` TCP** (neue Datei ohne Build-Tag, läuft also auch unter Windows/macOS):
  - Je Modul gibt es einen Listener auf genau `127.0.0.1:h+1`. Server-Grenzen, Guard, Allowlist und `oidc.WithModule` sind dieselben wie beim Socket.
  - Ist ein Port belegt, gibt es eine Warnung mit Modul-ID und Port; der nächste 5-s-Abgleich versucht es erneut.
  - `relayedModules` liefert im TCP-Modus die Module mit Upstream `http://127.0.0.1:h` im Bereich.
  - Im Socket-Modus bleibt alles unverändert.
- **Doku:**
  - `CONTRIBUTING.md` (Windows/macOS: Schritte aus Kriterium 12 samt Testmodul busybox-httpd);
  - `docs/supervisor.md` (Flags, Abschnitt „Entwicklung mit Docker Desktop“, Grenzen);
  - `docs/ingress.md`, `sdk/kern-erreichen.md` (Docker-Desktop-Satz ersetzen);
  - `docs/konfiguration.md` (neuer Schlüssel).

## Nicht im Umfang
Produktion und Debian-Paket, Linux mit TCP-Rückweg, Änderungen an `web/` und `docs/architektur.md`, Migrationen, neue Abhängigkeiten, Umstellen bestehender Module zwischen den Modi (das geht nur über Entfernen und Neuinstallation), manuelle Abnahme auf macOS.

## Akzeptanzkriterien
1. **Flags** (Tabellentest):
   - `--dev-relay-ports`, `--dev-relay-port` und `--relay-binary` ohne `--allow-rootful` ergeben Exit-Code 2, ebenso `B` außerhalb von 1024–65336.
   - Mit gültigen Flags gibt es genau eine `WARN`-Zeile (gefangener Logger).
   - Kern: `dev_relay_ports` ohne `supervisor_socket`, außerhalb des Bereichs oder mit `addr`-Port im Bereich ergibt einen Konfigurationsfehler; gültig gibt es die Warnung beim Start.
2. **Relay-Binary:** `--relay-binary` auf eine Nicht-ELF- oder dynamische Datei ergibt Exit-Code 2. Eine statische ELF ergibt den Tag aus ihrem SHA-256. Ohne Flag ist das Verhalten unverändert.
3. **Relay TCP** (Go-Test, nur 127.0.0.1-Listener):
   - `--listen-tcp` → `--to` und `--core-listen` → `--core-to-tcp` reichen Bytes in beide Richtungen mit Half-Close weiter.
   - Fehlt der Kern, wird geschlossen; die nächste Verbindung klappt, sobald er da ist. Die 17. Verbindung wartet.
   - `--listen` zusammen mit `--listen-tcp` oder `--core-to` zusammen mit `--core-to-tcp` ergibt Exit-Code 2.
4. **Compose:**
   - Neue Golden-Datei für den TCP-Modus mit genau den Abweichungen oben.
   - Der Moduldienst ist darin byte-gleich zur Socket-Variante.
   - Alle bisherigen Golden-Dateien und die Socket-`compose.json` bleiben unverändert.
5. **Jobs** (`serve` mit `--dev-relay-ports 18400`):
   - `400` bei fehlendem, ungeradem, zu großem oder zu kleinem `relay_port`, bei `relay_port` ohne Flag und bei Modulen ohne `ingress`.
   - Ein gültiger Wert landet in `ports` und `--core-to-tcp`.
6. **Lebenszyklus** (Fake-Docker):
   - `install` im TCP-Modus legt keinen Ingress-Ordner an.
   - `serve` startet ein gestopptes TCP-Relay neu.
   - `remove` auch ohne `compose.json` entfernt `vos-relay-<id>`.
   - Ein fremdes Netz `vos-relay-<id>` ergibt Exit-Code 2; der Namenstest umfasst es.
7. **Vergabe** (Kern mit Fake-Supervisor):
   - Das erste Modul bekommt `relay_port=B`, das zweite `B+2`.
   - Hält der Test `127.0.0.1:B+1` belegt, geht es weiter zu `B+2`.
   - Eine Neuinstallation behält `h`; der Upstream ist `http://127.0.0.1:h`.
   - Ohne `dev_relay_ports` sind Job und Upstream wie bisher (bestehende Tests grün).
8. **Rückweg TCP:**
   - Nach `Register` antwortet `127.0.0.1:h+1` ohne Neustart; `Addr()` ist genau `127.0.0.1`.
   - Die Allowlist- und Bindungstabellen aus Teil 4 laufen auch über TCP: Port von A mit den Daten von B ergibt `401 invalid_client`, `/api/v1/members` ergibt `404`.
   - Nach `Unregister` ist der Port zu.
   - Bei belegtem Port gibt es eine Warnung und ein späteres Lauschen beim Tick.
   - Der Race-Test (`-race`) mit `Sync` ist grün.
9. **Andere Systeme:** `GOOS=windows go build ./... && go vet ./core/...` und `GOOS=darwin go vet ./core/...` sind grün; der TCP-Rückweg-Test läuft ohne Build-Tag.
10. **Paket:** `packaging_test` prüft: keine Unit und keine erste `core.json` enthält `--allow-rootful`, `--dev-relay-*`, `--relay-binary` oder `dev_relay_ports`.
11. **Integration** (Docker, Linux, nicht `-short`, überspringbar):
    - Ein busybox-Modul mit `ingress` und `egress: false` im TCP-Modus: `http://127.0.0.1:h/` vom Host erreicht das Modul.
    - Laut `docker inspect` hat das Relay nur `127.0.0.1:h→8081`, genau die zwei Netze, keinen Mount und `ExtraHosts` mit `host-gateway`. Das Modul hängt nur im `internal`-Netz.
    - Nach `remove` ist `vos-relay-<id>` weg.
12. **Manuell, Windows 11** (Git Bash, Docker Desktop, eigener Ordner `~/vos-dd`, Kern auf 8310, die normale Instanz bleibt unberührt):
    1. `go build -o ~/vos-dd/vos-supervisor.exe ./core/cmd/vos-supervisor` und `GOOS=linux CGO_ENABLED=0 go build -o ~/vos-dd/vos-supervisor-linux ./core/cmd/vos-supervisor`.
    2. Testmodul `hallo` nach CONTRIBUTING anlegen (Katalog `~/vos-dd/catalog`, `docker build -t localhost/vos-hallo:2026.10.0 …`).
    3. `~/vos-dd/vos-supervisor.exe serve --socket "$(cygpath -w ~/vos-dd/s/s.sock)" --dir "$(cygpath -w ~/vos-dd/state)" --catalog "$(cygpath -w ~/vos-dd/catalog)" --no-pull --allow-rootful --allow-unverified-peer --dev-relay-ports 18400 --relay-binary "$(cygpath -w ~/vos-dd/vos-supervisor-linux)"`
    4. Zweites Fenster: `VOS_ADDR=127.0.0.1:8310 VOS_PUBLIC_URL=http://localhost:8310 VOS_DATA_DIR="$(cygpath -w ~/vos-dd/core)" VOS_SUPERVISOR_SOCKET="$(cygpath -w ~/vos-dd/s/s.sock)" VOS_DEV_RELAY_PORTS=18400 go run ./core/cmd/vos-core`. Beide zeigen die Warnung.
    5. Vorprobe: `docker run --rm --add-host host.docker.internal:host-gateway busybox wget -qO- http://host.docker.internal:8310/vos/health` antwortet.
    6. In `/verwaltung/module` `hallo` installieren. „Öffnen“ zeigt die Testseite.
    7. `docker exec vos-hallo-hallo-1 wget -qO- http://core:8080/.well-known/openid-configuration` liefert `issuer` = `http://localhost:8310`; `…/api/v1/members` ergibt `404`.
    8. `netstat -an | grep 1840` zeigt nur `127.0.0.1:18400/18401`.
    9. Nach dem Entfernen sind beide Ports zu, und `docker network ls` zeigt kein `vos-relay-hallo`.
13. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Nur Entwicklung:** doppelt eingeschaltet (Supervisor mit `--allow-rootful`, Kern mit eigenem Schlüssel), Warnung im Log, nie im Paket (Kriterium 10). Der Socket-Modus bleibt byte-gleich (Kriterien 4 und 7).
- **127.0.0.1 ist für jeden lokalen Prozess offen.** Das wird dokumentiert.
  - Über `h` erreicht ein lokaler Prozess die Modul-Oberfläche an `/vos`-Sperre und Header-Bereinigung des Kerns vorbei. Über `h+1` erreicht er nur die Allowlist; Token und Modul-APIs brauchen weiter das Client-Secret.
  - Ist Kern bzw. Relay aus, kann ein lokaler Prozess `h+1` bzw. `h` belegen und bekommt dann Token-Anfragen samt Secret bzw. Anfragen der Besucher.
- **Modulgrenzen:** Unter Docker Desktop erreichen Module mit `egress: true` jeden Loopback-Port des Hosts, auch `h+1` fremder Module. Die Bindung an den Port gilt dort nur für Module ohne `egress`; sonst schützt das Secret, denn die Bindung im Kern prüft `ModuleFrom == client_id`. Das kommt in die Doku.
  - Das Relay bekommt mit `vos-relay-<id>` ein Netz mit Internet, verbindet aber nur fest zu `<id>:<port>` und `host.docker.internal:<h+1>`.
  - Das Modul bleibt im `internal`-Netz.
- **Vertrauen:** Den Upstream leitet der Kern weiter selbst ab und vergibt den Port selbst. Der Supervisor prüft `relay_port` gegen seinen Bereich, ein übernommener Kern kann also keine beliebigen Ports veröffentlichen lassen.
- **Daten:** keine neuen personenbezogenen Daten, keine Löschfrist. Logs nennen nur Modul-ID, Port und Fehlerart, nie Inhalte oder Secrets.

## Vorbild
- **Docker Desktop, `host.docker.internal`/`host-gateway`:** der dokumentierte Weg vom Container zum Host.
- **Home Assistant:** Add-ons sehen in Entwicklung und Betrieb denselben festen Namen (`http://supervisor`), nur der Transport darunter wechselt. Hier bleibt es ebenso bei `http://core:8080`.

## Später
- Die Architektur der Relay-Binary gegen `docker info` prüfen (arm64/amd64).
- Integrationstest des TCP-Rückwegs unter Linux.
- Relay-Netz ohne Internet (Masquerading aus), falls Docker Desktop das trägt.
- Automatische Portwahl für `install` auf der Kommandozeile.
- Port in `GET /v1/modules` und in der Übersicht anzeigen.
- WSL mit gespiegeltem Netz; manuelle Abnahme auf macOS.
