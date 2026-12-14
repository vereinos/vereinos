# Modulübersicht, Teil 4: Rückweg vom Modul zum Kern

## Ziel
Ein Modul mit `egress: false` hängt nur in seinem `internal`-Netz und erreicht den Kern nicht: Es kann den OIDC-Code nicht am Token-Endpunkt einlösen, den JWKS nicht laden und keine Modul-API (Benachrichtigungen, Kacheln, Termine, Postfach) aufrufen. Danach erreicht jedes Modul mit `ingress` den Kern unter `VOS_CORE_URL=http://core:8080`, über das Relay und einen Kern-Socket je Modul. Der Kern weiß dabei am Socket, welches Modul fragt. Mitglieder können sich damit in einem Modul anmelden.

## Umfang
**Entscheidung:** Für den Rückweg nutzt der Kern dasselbe Muster wie für den Ingress, nur umgekehrt. Das Relay lauscht im Modulnetz per TCP und reicht Bytes an `<ingress_dir>/<id>/core.sock` weiter. Diesen Socket legt der **Kern** an. Welcher Socket angesprochen wird, bestimmt das Modul: Er ist die Identität des Moduls, Header aus dem Modul zählen dafür nicht. Annahmen: keine Migration (0027 bleibt frei), keine neue Abhängigkeit. Der Supervisor importiert weiter nur `manifest`, der Kern nie `supervisor`.

**Gemeinsam (`core/internal/manifest`):** Die Konstante `CoreURL = "http://core:8080"` ist Teil des Modul-Vertrags. Beide Seiten nutzen sie. Der Netz-Alias `core` kollidiert nie mit einem Modul, weil die ID `core` reserviert ist. `vos_relay` scheidet als Host aus, denn den `_` lehnen manche HTTP-Clients ab (Java `URI`). Port 8080 ist unprivilegiert und braucht deshalb keinen sysctl.

**Supervisor (`core/internal/supervisor`)**
- **Relay:** neue optionale Flags `--core-listen :8080 --core-to /run/vos-ingress/core.sock`.
  - Auf der zweiten Strecke reicht das Relay jede TCP-Verbindung an den Unix-Socket weiter: `serveRelay` wird auf eine Dial-Funktion verallgemeinert, mit 2 s Dial-Zeitlimit, Half-Close und höchstens 16 Verbindungen zugleich.
  - Fehlt `core.sock`, schließt es die Verbindung und läuft weiter. Ins Log kommt nur `errKind`.
  - SIGTERM beendet beide Strecken.
- **Compose:** `vos_relay` bekommt im Netz `vos-mod-<id>` den Alias `core` und die beiden Flags. Das Modul bekommt `VOS_CORE_URL=http://core:8080`, und zwar jedes Modul mit `ingress`, unabhängig von `egress` und von der Anmeldung. Module ohne `ingress` bleiben byte-gleich.
- **Ordner `<id>/`:** Modus `01733` statt `0713`.
  - Kern (Gruppe) und Relay („andere“) dürfen je ihren Socket anlegen.
  - Das Sticky-Bit verhindert, dass einer den Socket des anderen löscht oder umbenennt. `RestrictSUIDSGID=` verbietet nur setuid/setgid, das Sticky-Bit ist erlaubt.
  - `install`, `start` und `serve` (`ensureRelayDir`) setzen den Modus auch bei vorhandenen Ordnern. `remove` kennt `core.sock` als eigene Datei; als Ordnerbesitzer darf er sie löschen.

**Kern**
- **Neues Paket `core/internal/backchannel`** (Unix in `_unix.go`, sonst Stub ohne Wirkung):
  - `Manager.Sync(ids)` hält je Modul-ID einen Listener auf `<ingressDir>/<id>/core.sock` mit eigenem `http.Server`. Ein Abgleich läuft alle 5 s und bei jedem `Sync`.
  - Abgleich:
    - Fehlt `<id>/` oder ist es ein Symlink oder kein Ordner, wartet der Manager. Den Ordner legt der Kern nie selbst an.
    - Eine alte Datei am Pfad ersetzt er nur, wenn sie ein Socket des eigenen Benutzers ist; andernfalls bleibt sie unangetastet (Warnung mit Modul-ID).
    - Nach `Listen` setzt er `chmod 0666`. Die Umask ändert er nicht, denn sie gilt für den ganzen Prozess.
    - Ist die Datei verschwunden oder ersetzt (Vergleich der Inode), lauscht der Manager neu.
  - Beim Entfernen und beim Beenden: `Shutdown` mit 5 s. Gelöscht wird nur die selbst angelegte Inode (`SetUnlinkOnClose(false)`).
  - Server: nur HTTP/1.1. Grenzen: `ReadHeaderTimeout` 5 s, `ReadTimeout` und `WriteTimeout` je 30 s, `IdleTimeout` 60 s, `MaxHeaderBytes` 16 KiB, höchstens 16 Verbindungen je Modul.
  - Jede Anfrage bekommt `oidc.WithModule(ctx, id)`.
- **Behandlung jeder Anfrage:**
  - Vorher entfernt der Kern `Cookie`, `Forwarded`, `X-Forwarded-*` und `X-Real-IP`. Der Body ist äußerstens 12 MiB groß; jede Route behält ihre eigene, engere Grenze.
  - Rate-Limit je Modul: Token-Bucket mit 20/s und Burst 100, sonst `429` mit `Retry-After: 1`. Die Warnung darüber kommt höchstens einmal je Minute und Modul.
  - Der Weg führt nie über `clientaddr`, `ingress.Wrap`, `securityHeaders` oder die Weboberfläche.
- **Allowlist (abschließend):**
  - `GET /.well-known/openid-configuration`, `GET /oidc/jwks`, `POST /oidc/token`, `GET`/`POST /oidc/userinfo`.
  - Die vorhandenen Modul-Handler (dieselben Instanzen wie im Haupt-Mux) unter `notify.ModulePath`, `tiles.ModulePath`, `calendar.ModulePrefix` und `inbox.ModulePrefix`.
  - Alles andere ergibt `404 {"error":"not_found"}`, auch `/oidc/authorize`, `/api/v1/*` außerhalb der Liste, `/vos/*` und `/`.
- **`oidc` (`http.go`):**
  - `VerifyClient` liefert `ErrInvalidClient`, wenn `ModuleFrom(ctx)` gesetzt ist und von `id` abweicht. Die Zeit bleibt dabei konstant, der Code wird nicht verbraucht. Das deckt Token-Endpunkt und alle Modul-APIs ab.
  - `userinfo` antwortet mit `401 invalid_token`, wenn das Token einem anderen Client gehört.
  - Discovery über den Rückweg: `issuer` und `authorization_endpoint` bleiben öffentlich, `token_endpoint`, `userinfo_endpoint` und `jwks_uri` bekommen die Basis `manifest.CoreURL` (wie das Backchannel-Hostname-Konzept von Keycloak). Die öffentliche Discovery bleibt unverändert.
- **`core/cmd/vos-core`:**
  - `newHandler` liefert zusätzlich den Rückweg-Handler.
  - `reloadModules` ruft nach dem Tausch `Sync` auf, mit den Modulen, deren Upstream der abgeleitete Relay-Socket ist. Das gilt nur mit `supervisor_socket`; `ingressDir` wird wie bei `provisioner` abgeleitet.
  - Beim Start folgt `Sync` nach dem ersten Laden, beim Beenden `Close`.
- **Paket:** `vos-core.service` bekommt `ReadWritePaths=-/run/vereinos-supervisor`. Schreiben kann der Kern dort trotzdem nur, wo die Rechte es erlauben, also nur in `<id>/`. `packaging_test` und `check-units` werden angepasst.
- **Doku:**
  - `docs/supervisor.md` (Relay, Ordnermodus, Umgebung, Härtungstabelle), `docs/ingress.md` (kurzer Abschnitt „Rückweg“), `docs/module-anmeldung.md` (Absatz „Grenze“ ersetzen, `VOS_CORE_URL` in der Tabelle, Discovery mit erwartetem Issuer, z. B. go-oidc `InsecureIssuerURLContext` und oauth4webapi `expectedIssuer`).
  - Neue Seite `sdk/kern-erreichen.md`.
  - `sdk/pflicht-endpunkte.md` (JWKS über `VOS_CORE_URL`), dazu je ein Satz zur Basis-URL in `sdk/{notifications,tiles,calendar,inbox}.md`.
  - Hinweis zu Docker Desktop in der Doku. Bereits installierte Module bekommen den Rückweg erst nach Entfernen und Neuinstallation; vor dem ersten Release gibt es keine Bestandsanlagen.

## Nicht im Umfang
Docker Desktop (macOS, Windows), Module ohne `ingress`, `client_credentials` und Access-Token für Modul-APIs, Zustand des Rückwegs in der Übersicht, Änderungen an `web/` und an `docs/architektur.md`, Neuerzeugen der `compose.json` bestehender Module.

## Akzeptanzkriterien
1. **Relay** (Go-Test, kurzer `MkdirTemp`): TCP → Unix reicht Bytes in beide Richtungen weiter, mit Half-Close. Ohne `core.sock` wird die Verbindung geschlossen, und die nächste klappt, sobald der Socket da ist. Die 17. Verbindung wartet. Ohne die neuen Flags verhält sich das Relay wie bisher.
2. **Compose:** `vos_relay` hat den Alias `core` nur in `vos-mod-<id>`, die Flags `--core-listen :8080 --core-to /run/vos-ingress/core.sock`, weiter keine `ports` und genau einen Mount. Das Modul hat `VOS_CORE_URL=http://core:8080`, auch ohne Anmeldung und mit `egress: true`. Ohne `ingress` ist die Datei byte-gleich.
3. **Ordner:** `<id>/` hat `01733`, auch nach `start` und `serve` auf einem alten `0713`-Ordner. `remove` mit und ohne `--purge` löscht `<id>/` samt `core.sock` ohne Meldung über fremde Dateien.
4. **Manager** (Unix, Tests ohne Docker):
   - Ist der Ordner da, entsteht `core.sock` mit `0666`.
   - Ein später angelegter Ordner wird beim nächsten Abgleich bedient (Takt im Test einspeisbar).
   - Nach `Sync` ohne die ID ist der Socket weg; offene Verbindungen enden nach höchstens 5 s.
   - Eine reguläre Datei oder ein fremder Symlink am Pfad bleibt unangetastet.
   - Ein eigener alter Socket wird ersetzt.
   - Ein von dritter Seite ersetzter Socket wird beim Schließen nicht gelöscht.
5. **Allowlist** (Tabellentest über einen Test-Socket): Die Pfade der Liste antworten wie im Haupt-Mux. `/oidc/authorize`, `/api/v1/members`, `/api/v1/modules`, `/api/v1/auth/…`, `/vos/health`, `/` und `/verwaltung` ergeben `404`. Ein gültiges Sitzungs-Cookie und `X-Forwarded-For` ändern nichts.
6. **Bindung:**
   - Über den Socket von A mit den Client-Daten von B gibt es am Token-Endpunkt `401 invalid_client`, und B kann denselben Code danach über seinen eigenen Socket einlösen.
   - Dasselbe gilt für `POST` an `notify.ModulePath` (`401`).
   - Userinfo mit dem Token von B über den Socket von A ergibt `401`.
   - Über das öffentliche `/oidc/token` ändert sich nichts.
7. **Discovery** über den Rückweg: `issuer` = `public_url`, `authorization_endpoint` öffentlich, die drei anderen Endpunkte unter `http://core:8080`. Die öffentliche Discovery ist unverändert.
8. **Grenzen:** Ein Body über 12 MiB ergibt `413`. Wer die Header nicht sendet, wird nach 5 s getrennt. Nach dem Burst gibt es `429` mit `Retry-After`, ein anderes Modul bleibt dabei unbeeinflusst. Keine Log-Zeile enthält Pfad mit Query, Header, Secret oder Token (Test mit gefangenem Logger).
9. **Neu laden:** Fake-Supervisor, Install: Nach `Register` bedient der Kern `core.sock` ohne Neustart, Remove entfernt ihn. Ein Race-Test (`-race`) mit parallelen Anfragen während `Sync` ist grün.
10. **Integration** (Docker, nicht `-short`): busybox-Modul mit `ingress` und `egress: false`. Ein Test-Server am `core.sock` antwortet; `wget -qO- http://core:8080/x` aus dem Modul erreicht ihn. Das Modul hat kein Internet und keinen Mount.
11. **Manuell auf der Debian-13-VM** (Paket, rootless):
    - `docker exec … wget -qO- http://core:8080/.well-known/openid-configuration` liefert `issuer` = `public_url`; `…/api/v1/members` ergibt `404`.
    - Ein anderer lokaler Benutzer bekommt `Permission denied` an `core.sock`.
    - Mit dem Imkerei-Testmodul gelingt die Anmeldung im Modul, sofern es OIDC schon kann.
12. `./scripts/check` ist grün, auch der Build für `GOOS=windows`.

## Sicherheit & Datenschutz
- **Identität:** Sie kommt allein aus dem Socket, auf dem eine Anfrage ankommt. Der Kern leitet den Pfad selbst aus der Modul-ID ab (`manifest.ValidID`, ≤ 103 Byte), nie aus einer Antwort des Supervisors. Ein Modul, das ein fremdes Secret kennt, kann es über den Rückweg nicht nutzen.
- **Erreichbarkeit:** Ein Modul erreicht nur die Allowlist, nie die Verwaltungsoberfläche, die Anmeldeseiten, die Admin-API oder den Supervisor-Socket. Das Relay verbindet fest zu einem einzigen Pfad.
- **Ordner:** `ingress/` (`0750`) hält fremde lokale Benutzer fern. Das Sticky-Bit schützt `core.sock` vor dem Relay, und der Kern folgt keinem Symlink. Kopien von `<id>/` gibt es nur im Relay des Moduls.
- **Rechte:** Die Modul-APIs prüfen wie bisher die Rechte aus dem Manifest. Neue Rechte, neue Einträge im Prüfprotokoll oder neue Datenarten entstehen nicht; `oidc.login` bleibt.
- **Daten:** keine neuen gespeicherten Daten, keine Löschfrist. Logs nennen nur Modul-ID, Route und Fehlerart.
- **Architektur:** Abschnitt 2 (Pfeil „nur Kern-API“) beschreibt den Weg nicht konkret. Eine Ergänzung legt der Job einem Menschen vor.

## Bedienung
Keine Oberfläche betroffen.

## Vorbild
- **Home Assistant Supervisor:** Add-ons erreichen den Kern unter einem festen internen Hostnamen (`http://supervisor/core/api`) und bekommen die Adresse als Umgebungsvariable. Die Identität stellt die Plattform fest, nicht das Add-on.
- **Keycloak** (`hostname-backchannel-dynamic`): Token und JWKS kommen über eine interne Adresse, Issuer und Login bleiben öffentlich.
- **systemd/Podman:** Unix-Sockets mit Dateirechten als Zugangsgrenze.

## Später
- Docker Desktop: dasselbe Handler-Paket an einem TCP-Listener auf 127.0.0.1 mit Token je Modul statt Socket-Identität. Der Manager ist so geschnitten, dass das ohne Umbau geht.
- Module ohne `ingress` mit Relay nur für den Rückweg.
- Zustand des Rückwegs in `GET /api/v1/modules`.
- `client_credentials` für Modul-APIs.
- `compose.json` bestehender Module beim `start` nachziehen.
