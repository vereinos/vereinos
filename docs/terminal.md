# Terminal

Teil der Beschreibung von [`vos-supervisor`](supervisor.md).

Admins sollen `vos`-Befehle ausführen können, ohne SSH auf dem Server zu haben (#21). Das Terminal ist der heikelste Zugang im System, deshalb steht zuerst die Grenze (Teil 21a): Je Sitzung startet `serve` einen **Wegwerf-Container** mit einer BusyBox-Shell und `vos`. Er hat kein Netz, keinen Docker-Socket, keinen Supervisor-Socket und keine Daten des Hosts. Der einzige Weg hinaus ist `core.sock`; dort entscheidet der Kern mit einem Token, das nur für dieses Terminal gilt. Den Kern mit WebSocket beschreibt [Kern: WebSocket und `core.sock`](#kern-websocket-und-coresock) (21b). Die Seite im Browser beschreibt [Oberfläche](#oberfläche-verwaltungterminal) (21c), die Befehle `vos-supervisor` in der Shell [Supervisor-Befehle in der Shell](#supervisor-befehle-in-der-shell) (21d lesend, 21e `start`, `stop` und `backup create` mit Bestätigung im Browser). Sie setzen auf genau diese Schnittstelle auf. Vorbilder: Cockpit (eigene schmale Brücke statt SSH), das Add-on „Terminal & SSH“ von Home Assistant (eigener Container, `ha`-Befehle über die Supervisor-API mit Token), `kubectl debug` (Wegwerf-Shell).

**Entscheidungen des Maintainers (2026-11-10):**

1. Die Shell bekommt BusyBox **ohne Netz** (die Applet-Liste füllt nur `/bin` und ist keine Grenze, siehe [Restrisiken](#restrisiken)), `vos` mit den API-Rechten des Kontos und später (21d) eine feste Liste von `vos-supervisor`-Befehlen, die über den Kern laufen. Ergänzt am 2026-11-10: `busybox-static` bleibt, obwohl es jedes Applet über seinen Namen ausführt. Eine eigene BusyBox ohne diesen Modus kostete die Sicherheitsupdates über Debian und brächte eine eigene Pflegepflicht nach CRA. Geprüft wird deshalb: `wget` und `nc` scheitern, weil es außer dem Kern kein Netz gibt.
2. Befehle und Eingaben kommen nie ins Prüfprotokoll und in kein Log. Protokolliert werden nur Start, Ende, Dauer, Grund und Byte-Zahlen.
3. `@xterm/xterm` und `github.com/coder/websocket` sind für 21b/21c erlaubt. 21a bringt keine neue Go-Abhängigkeit, nur das Debian-Paket `busybox-static`.

## Image

`vos-terminal:<12 Hex-Zeichen des SHA-256 über das Archiv>` entsteht wie das Relay-Image per `docker import` aus einem im Speicher gebauten tar, ohne Pull:

| Pfad | Herkunft |
| --- | --- |
| `/bin/busybox` | `/bin/busybox` des Hosts aus dem Debian-Paket `busybox-static` (Abhängigkeit des Pakets; Sicherheitsupdates kommen über Debian, das nächste `POST` baut dann ein neues Image) |
| `/bin/<applet>` | Symlinks auf `busybox` (Bequemlichkeit, keine Grenze), nur für die feste Liste in [`terminal_applets.go`](../core/internal/supervisor/terminal_applets.go): `sh ls cat less more grep sed awk head tail wc sort uniq cut tr env date clear printf echo test [ true false mkdir rm cp mv vi find xargs basename dirname id pwd sleep stty reset` |
| `/usr/bin/vos` | `vos` neben dem eigenen Programm (`/usr/bin/vos`) |
| `/usr/bin/vos-supervisor` | Symlink auf `vos`, das unter diesem Namen nur die Befehle aus [Supervisor-Befehle in der Shell](#supervisor-befehle-in-der-shell) anbietet |
| `/vos-supervisor` | das eigene Programm, nur als Einstiegspunkt (`ENTRYPOINT ["/vos-supervisor", "terminal-agent"]`), nicht im `PATH` |

Dazu leere Ordner für die Mounts. Alle Dateien gehören root, die Zeit ist fest, gleiche Programme ergeben also dasselbe Image. Alle drei Programme müssen statisch gebundene Linux-Programme sein. Fehlt eines (etwa `/bin/busybox` ohne `busybox-static`), antwortet `POST` mit `503 terminal_unavailable`; `serve` läuft weiter. Ein Test prüft, dass die Applet-Liste nichts aus einer Sperrliste nach `/bin` legt (Netz: `wget`, `nc`, `telnet`, `ftp*`, `ping`, `ip`, `ifconfig`, `httpd`, ssh-artige; `su`, `mount`, `chroot`, Laden von Kernel-Modulen). `serve` baut das Image schon beim Start im Hintergrund, damit das erste `POST` nicht darauf wartet.

## Container

`docker run --rm -d` ohne Compose, Name `vos-term-<tid>` (`<tid>`: 16 zufällige Hex-Zeichen), Image über seine ID:

| Einstellung | Wert |
| --- | --- |
| Netz | `--network none` (nur `lo`) |
| Benutzer, Dateisystem | `--user 65532:65532`, `--read-only` |
| Rechte | `--cap-drop ALL`, `--security-opt no-new-privileges:true`, `--init` |
| Grenzen | `--pids-limit 64`, `--memory 64m --memory-swap 64m`, `--cpus 0.5` |
| tmpfs | `/tmp` 16 MiB und `/home` 8 MiB (Eigentümer 65532), beide `noexec,nosuid,nodev` |
| Log | `--log-driver none` |
| Mount | genau einer: `<run>/terminal/<tid>` nach `/run/vos-terminal` |
| Labels | `org.vereinos.role=terminal`, `org.vereinos.terminal=<tid>` |

`<run>` ist der Ordner des Sockets von `serve`, im Paket `/run/vereinos-supervisor`. `<run>/terminal` legt im Paket tmpfiles mit `2750 vereinos-supervisor:vereinos` an (`packaging/tmpfiles.conf`); der Supervisor selbst darf kein setgid-Bit setzen (`RestrictSUIDSGID=`) und ändert den Modus nur, wenn er nicht `0750` ist, das setgid-Bit bleibt also. Darum erbt jeder `<tid>/` die Gruppe `vereinos`. Hat `<tid>/` eine andere Gruppe als `<run>/terminal` (setgid fehlt), antwortet `POST` mit `503 terminal_unavailable`, bevor ein Container startet; das Log nennt beide Gruppen und `systemd-tmpfiles --create vereinos.conf` als Abhilfe. In der Entwicklung (ein Benutzer) sind beide Gruppen gleich. `<tid>/` bekommt zuerst `01733` wie die Ingress-Ordner: Der Agent (UID 65532, unter rootless Docker eine Sub-UID, also „andere“) legt darin `pty.sock` an. Sobald der Socket da ist, nimmt `serve` „anderen“ das Schreibrecht (`01731`). Die Shell kann so weder Dateien in `/run` des Hosts schreiben (ein tmpfs im Arbeitsspeicher) noch Sockets ersetzen; der Kern legt `core.sock` über die Gruppe `vereinos` (`3`) weiterhin an. Zugriff auf `pty.sock` hat nur die Gruppe `vereinos` über den Elternordner (2750), wie bei den Relays.

## Agent und Rahmenformat

Der interne Befehl `vos-supervisor terminal-agent` ist der Einstiegspunkt im Container (nur Standardbibliothek und `syscall`, PTY über `/dev/ptmx`). Er nimmt keine Optionen. Er:

- lauscht auf `/run/vos-terminal/pty.sock` (`0666`; gibt es die Datei schon, endet er: ein Agent, eine Sitzung) und nimmt **genau eine** Verbindung an; danach schließt er den Listener;
- leitet `127.0.0.1:8300` im Container an `/run/vos-terminal/core.sock` weiter (Code des Relays, höchstens 16 Verbindungen). Den Socket legt der Kern an (21b). So erreicht `vos` den Kern über seine Standardadresse, ohne Änderung;
- schreibt nach dem Init-Rahmen `~/.config/vereinos/session.json` (`0600`) für `http://127.0.0.1:8300` mit dem Token, gültig bis zur Höchstdauer der Sitzung, und startet erst danach `/bin/sh -l` (ash) in einer PTY als Leiter einer eigenen Sitzung, in `/home` mit nur `HOME=/home`, `PATH=/bin:/usr/bin` und `TERM=xterm-256color`. Das Token sieht der Supervisor nie.

Rahmen auf `pty.sock`: 1 Byte Typ, 4 Byte Länge (big-endian), dann höchstens 32 KiB Nutzdaten. Agent und Kern nutzen dafür dasselbe Paket `core/internal/termframe` (nur Standardbibliothek).

| Typ | Richtung | Nutzdaten |
| --- | --- | --- |
| `0x01` Eingabe | Kern → Agent | Bytes für die PTY |
| `0x02` Ausgabe | Agent → Kern | Bytes aus der PTY |
| `0x03` Größe | Kern → Agent | Zeilen und Spalten, je `uint16` (big-endian), 1–500 |
| `0x04` Init | Kern → Agent | nur als erster Rahmen und nur einmal: JSON `{"token":"…"}`, höchstens 1 KiB, Token aus sichtbaren ASCII-Zeichen |
| `0x05` Ende | Agent → Kern | Exit-Code der Shell als `int32` (big-endian); nach einem Signal 128 + Signal, ohne Shell `-1` |

Die Sitzung endet, wenn die Shell sich beendet, die Verbindung schließt, ein Rahmen ungültig ist (unbekannter Typ, Länge über 32 KiB, Init nicht zuerst oder doppelt, Größe 0 oder über 500), 15 Minuten keine Eingabe kommt (Größen zählen nicht) oder 60 Minuten vergangen sind. Kommt der Init-Rahmen nicht binnen 30 Sekunden nach der Verbindung, endet sie ebenfalls. Dann schickt der Agent SIGHUP an die Prozessgruppe der Shell und nach höchstens 2 Sekunden SIGKILL, sendet danach den Rahmen `0x05` und beendet sich; `--rm` entfernt den Container. Ins Log (das ohnehin nirgends landet, `--log-driver none`) kommen nur Grund, Exit-Code, Dauer und Byte-Zahlen, nie Eingabe, Ausgabe oder Token.

## Endpunkte

Gleiche Regeln wie bei `/v1/jobs`: Peer-Prüfung, Host `supervisor`, genaue Pfade, `POST` und `DELETE` ohne `SO_PEERCRED` nur mit `--allow-unverified-peer`. `serve` nimmt keine Optionen aus der Anfrage an: Image, Applets, Grenzen und Mounts liegen fest.

- `POST /v1/terminals` mit leerem Body (sonst `400 invalid_request`) → `201 {"id":"<tid>","socket":"terminal/<tid>/pty.sock"}`. `socket` ist relativ zum Ordner des Sockets von `serve`; der Kern leitet den Pfad selbst ab, wie beim Relay. Höchstens **2** Terminals zugleich, sonst `409 terminal_limit`. `serve` wartet höchstens 10 Sekunden auf `pty.sock`; kommt er nicht, entfernt es Container und Ordner und antwortet `503 terminal_start_timeout`. Fehlt ein Programm des Images: `503 terminal_unavailable`. Das erste `POST` nach einem Update kann das Image importieren; dafür hat es bis zu 60 Sekunden statt des `WriteTimeout`.
- `GET /v1/terminals` → `{"terminals":[{"id":"<tid>","started_at":"2026-11-10T12:00:00Z"}]}`, älteste zuerst.
- `DELETE /v1/terminals/{id}` → `docker rm --force`, Ordner löschen, `204`. Ein unbekannter Eintrag ergibt `404 not_found`.

Ins Log von `serve` kommen nur die ID des Terminals und der Grund des Endes.

## Aufräumen

`serve` merkt sich die Terminals nur im Speicher. Beim Start entfernt es alle Container mit `org.vereinos.role=terminal` (also auch jeden ohne Ordner) und alle Ordner unter `<run>/terminal`: Ein Neustart des Supervisors beendet alle Terminals. Antwortet Docker beim Start noch nicht, holt `serve` das jede Minute nach, bis es gelingt. Danach jede Minute: Container, die älter als 61 Minuten sind, und Ordner ohne Container. Endet eine Sitzung von selbst (der Agent beendet sich, `--rm` entfernt den Container), vergisst `serve` das Terminal beim nächsten `GET`, `POST` oder Durchlauf und löscht seinen Ordner.

## Kern: WebSocket und `core.sock`

Teil 21b verbindet den Container mit dem angemeldeten Konto (Paket `core/internal/terminal`, Verdrahtung in `core/cmd/vos-core/terminal_wiring.go`). Ohne `supervisor_socket` antwortet der Endpunkt immer `503 supervisor_off`. Vorbilder: Cockpit (`cockpit-ws`, WebSocket hinter der Cookie-Sitzung mit strenger Origin-Prüfung), Kubernetes `exec` (Größe als eigene Nachricht neben dem Datenstrom), Home Assistant „Terminal & SSH“ (Token je Container).

**Recht:** `core.terminal.use` (siehe [Rollen](rollen.md)). `admin` hat es wie jedes Recht des Katalogs, andere Rollen nur, wenn jemand es ausdrücklich vergibt.

**Endpunkt** `GET /api/v1/terminal`, WebSocket nur über HTTP/1.1 (Go schaltet das erweiterte `CONNECT` von HTTP/2 ab Werk ab, Browser nehmen dann HTTP/1.1). Die Prüfungen laufen in dieser Reihenfolge, Fehler kommen als JSON vor dem Upgrade:

1. `Origin` ist genau der eigene Origin (`public_url`), und `Sec-Fetch-Site` ist, wenn gesetzt, `same-origin`. Sonst `403 origin_mismatch`. Das ist der Schutz gegen CSRF: Browser senden `Origin` bei jedem WebSocket, ein fehlender gilt als fremd.
2. Sitzung per Cookie (Bearer geht auch), sonst `401 unauthenticated`.
3. Recht, sonst `403 forbidden`.
4. Bestätigung innerhalb der letzten 10 Minuten, sonst `403 reauth_required`. Ein Konto ohne zweiten Faktor ist nie frisch.
5. Kein Upgrade-Request: `426 upgrade_required`.
6. Höchstens ein Terminal je Konto, sonst `409 terminal_open`.
7. Supervisor: `503 supervisor_off`, `503 supervisor_unavailable`, `409 terminal_limit`, `503 terminal_unavailable`, `503 terminal_start_timeout` wie bei den Modulen.

Der Kern prüft den Origin selbst; `github.com/coder/websocket` läuft deshalb mit `InsecureSkipVerify`. Kompression ist aus, eine Nachricht hat höchstens 32 KiB. Vor dem Start setzt der Kern Lese- und Schreib-Deadline der Verbindung auf jetzt + 80 Sekunden (`POST` höchstens 70 Sekunden plus 10 Sekunden Puffer, über `http.ResponseController`): Das erste `POST` nach einem Update importiert das Image und dauert länger als `ReadTimeout` und `WriteTimeout` von 30 Sekunden. Ohne das brach die Verbindung ab, und auch eine JSON-Fehlerantwort kam nicht mehr an. Vor dem Upgrade setzt er beide Deadlines zurück, sonst kappte der `WriteTimeout` den WebSocket. Keine Middleware im Weg umhüllt den `ResponseWriter`, `Hijack` erreicht also die Verbindung. `http.Server.Shutdown` kennt übernommene Verbindungen nicht: Beim Herunterfahren beendet der Kern alle Terminals selbst (`shutdown`) und wartet auf ihr Aufräumen höchstens so lange, wie eines im schlimmsten Fall braucht (`DELETE` 10 s + `terminal.ended` 5 s + Endnachricht 10 s), plus 5 Sekunden Puffer. Die Goroutinen einer Sitzung (WebSocket lesen, `pty.sock` lesen, Ping) hängen an einer `sync.WaitGroup`; erst wenn sie nach dem Schließen von `pty.sock` und WebSocket beendet sind, gilt die Sitzung als beendet.

**Nachrichten:**

| Richtung | Art | Inhalt |
| --- | --- | --- |
| Browser → Kern | binär | Eingabe, höchstens 32 KiB, geht als Rahmen `0x01` an den Agenten |
| Browser → Kern | Text | `{"type":"resize","rows":24,"cols":80}`, genau diese Felder, je 1–500, höchstens 128 Byte, geht als Rahmen `0x03` an den Agenten |
| Kern → Browser | binär | Ausgabe aus dem Rahmen `0x02` |
| Kern → Browser | Text | zum Schluss `{"type":"end","reason":"…"}`, danach Close 1000 |

Jede andere Nachricht beendet die Sitzung (`invalid`). Alle 30 Sekunden schickt der Kern einen Ping. Kommt binnen 30 Sekunden kein Pong oder hängt ein Schreibvorgang länger als 10 Sekunden, endet die Sitzung (`client_gone`).

**Start:**

1. `terminal.started` ins Prüfprotokoll. Scheitert das, antwortet der Kern `500` und fragt den Supervisor nicht.
2. `POST /v1/terminals` (höchstens 70 Sekunden, losgelöst vom Request: geht der Browser während des Starts, erfährt der Kern trotzdem die ID und räumt auf).
3. Pfade leitet der Kern ab, nie aus der Antwort: `<Ordner von supervisor_socket>/terminal/<tid>/{pty,core}.sock`, jeder höchstens 103 Byte. Die ID muss 16 Hex-Zeichen haben.
4. `core.sock` mit `0666` anlegen; gibt es die Datei schon, ist das ein Fehler.
5. `pty.sock` per `Lstat` prüfen (Socket, kein Symlink) und verbinden.
6. Init-Rahmen mit dem Token, dann Upgrade.

Scheitert ein Schritt nach 1, antwortet der Kern mit dem passenden Fehler und räumt auf wie am Ende (Grund `start_failed`).

**Token:** 32 Zufallsbyte, base64url. Der Kern hält nur den SHA-256 im Speicher, nie in der Datenbank oder im Log; jeder Neustart des Kerns macht es ungültig. Es gehört zu Konto, Sitzung und Terminal und läuft spätestens 60 Minuten nach dem Start ab. Es gilt nur als Bearer auf dem `core.sock` seines Terminals: Der Listener markiert jede Anfrage, die Anmeldung prüft dort nur Terminal-Tokens, Cookies und Sitzungstokens zählen dort nicht, und auf dem normalen Listener gilt ein Terminal-Token nie. Bei jeder Anfrage muss die Sitzung, die das Terminal geöffnet hat, noch gültig sein. In der Shell ist die Sitzung nie frisch, und `last_seen_at` bewegt sich nicht: Das Terminal hält die Sitzung im Browser nicht am Leben. Was eine frische Bestätigung braucht (Rollen von Admins, Module, KI, Sperren), geht also nicht über das Terminal.

**`core.sock`:** eigener `http.Server` je Terminal mit den Zeitlimits des Kerns.

- `Host` muss genau `127.0.0.1:8300` sein (die Standardadresse von `vos`, die der Agent weiterleitet), sonst `403 not_for_terminal`; ebenso bei `X-Forwarded-*` oder `Forwarded`.
- Erlaubt sind nur saubere Pfade unter `/api/v1/` (ohne `..`, `//` oder kodierte Zeichen), aus der Anmelde-API nur `GET /api/v1/auth/status`. Abmelden, Bestätigen, die CLI-Anmeldung und `/api/v1/terminal` sind nicht erreichbar, ebenso Oberfläche, `/oidc`, `/vos/health` und Modul-Adressen: `404`.

**Ende:** Die Sitzung endet bei

| Grund | Anlass |
| --- | --- |
| `exit` | die Shell hat sich beendet (Rahmen `0x05`, nur ein Hinweis) |
| `closed` | `pty.sock` ist zu |
| `client_gone` | der WebSocket ist zu, kein Pong, Schreiben hängt |
| `idle` | 15 Minuten keine Eingabe (Größenänderungen zählen nicht) |
| `max_duration` | 60 Minuten nach dem Start |
| `session_ended` | die Sitzung ist abgemeldet (auch „überall abmelden“) oder abgelaufen |
| `account_locked` | das Konto ist gesperrt oder gelöscht |
| `right_revoked` | dem Konto fehlt `core.terminal.use` |
| `invalid` | eine Nachricht des Browsers oder ein Rahmen des Agenten passt nicht |
| `shutdown` | der Kern fährt herunter |

Sitzung, Konto und Recht prüft der Kern alle 15 Sekunden; eine Prüfung darf höchstens 5 Sekunden dauern. Scheitert die Prüfung selbst (etwa die Datenbank oder dieses Zeitlimit), bleibt das Terminal offen und der Kern versucht es beim nächsten Mal (Stabilität zuerst); Höchstdauer und Leerlauf greifen trotzdem. Danach immer in dieser Reihenfolge: Token widerrufen, `core.sock` schließen und löschen, `DELETE /v1/terminals/{id}` (losgelöst vom Request, Versuche je höchstens 3 Sekunden, zusammen höchstens 10 Sekunden; `404` gilt als erledigt), `terminal.ended`. Die Endnachricht an den Browser geht parallel dazu.

**Waisen:** Beim Start entfernt der Kern jedes Terminal, das `GET /v1/terminals` meldet und das keiner seiner Sitzungen gehört, und schreibt dazu höchstens eine Log-Zeile mit der Anzahl.

**Prüfprotokoll:** Auslöser ist das Konto, Ziel `terminal/<sitzung>` (16 Hex-Zeichen, die der Kern selbst vergibt: Die ID des Containers kennt er erst nach dem ersten Eintrag). `terminal.started` hat keine Details, `terminal.ended` genau `reason`, `duration_s`, `bytes_in` und `bytes_out` (siehe [Prüfprotokoll](datenschutz/pruefprotokoll.md)). Ins Log des Kerns kommen Sitzung, ID des Terminals, Grund, Dauer und Byte-Zahlen, nie Konto, Eingaben, Ausgaben oder Token.

**Vorprüfung** `GET /api/v1/terminal/check`: Ein Browser liest den Status eines gescheiterten Upgrades nicht (nur `onerror` und Close 1006). Die Seite fragt deshalb vorher mit normaler Sitzung, ob ein Start jetzt möglich wäre. Die Prüfung startet nichts, ruft den Supervisor nicht auf, schreibt nichts ins Prüfprotokoll und antwortet mit `Cache-Control: no-store`. Reihenfolge: ohne Sitzung `401 unauthenticated`, ohne Recht `403 forbidden` (verrät also nichts über den Supervisor), ohne `supervisor_socket` `503 supervisor_off`, beim Herunterfahren `503 terminal_unavailable`, bei offenem Terminal des Kontos `409 terminal_open`, nicht frisch bestätigt `403 reauth_required`, sonst `204`. Die Bestätigung kommt zuletzt, damit die Seite nur dann danach fragt, wenn ein Start überhaupt möglich ist. `Origin` prüft sie nicht: Sie hat keine Wirkung, und der WebSocket prüft ihn danach wie oben.

**Abhängigkeit:** `github.com/coder/websocket` (ISC, selbst ohne Abhängigkeiten, Entscheidung des Maintainers vom 2026-11-10). RFC 6455 mit Masking, Fragmenten, Close-Handshake und Ping selbst zu bauen wäre fehleranfälliger als eine kleine, gepflegte Bibliothek. Sie steht in SBOM und `LICENSE-3RD-PARTY` des Kerns.

## Oberfläche: `/verwaltung/terminal`

Teil 21c (`web/app/src/pages/admin-terminal.tsx`, `web/app/src/terminal/`). Die Seite steht hinter `core.terminal.use`; ohne das Recht zeigt sie „Dafür fehlt dir die Berechtigung“, und die Kachel auf der Startseite der Verwaltung fehlt. Das Terminal ist eine Kachel (`ADMIN_TILES` in `destinations.ts`), kein Ziel der Navigation: Die Leiste unter 600 px zeigt höchstens fünf Ziele.

**Ablauf:** Einstiegskarte mit dem Hinweis für Laien (Befehle wirken sofort, mit den eigenen Rechten; höchstens 60 Minuten, nach 15 Minuten ohne Eingabe Ende, ein Terminal je Konto), „Terminal öffnen“ und „Jetzt nicht“ (zurück zur Verwaltung). „Später“ gibt es nicht, es gibt nichts zu merken. Dann `GET /api/v1/terminal/check`; bei `reauth_required` der Bestätigungsdialog (Abbrechen führt zurück zur Einstiegskarte), danach die Prüfung noch einmal. Erst nach `204` öffnet die Seite den WebSocket (`binaryType = arraybuffer`, Ein- und Ausgabe binär). Zustände: `intro`, `checking`, `reauth`, `connecting` („beim ersten Mal nach einem Update bis zu einer Minute“), `connected`, `ended` mit eigenem Text je Grund (`exit` und `closed` gleich), `unavailable` (`supervisor_off`), `already_open` (`409`) und `error` (jeder andere Grund, ein Close ohne Endnachricht). Scheitert das Upgrade trotz `204` (Wettlauf), läuft die Prüfung einmal neu und zeigt ihren Grund; sagt sie wieder `204`, zeigt die Seite `error`. In `ended`, `already_open` und `error` gibt es „Neu verbinden“, wieder ab der Prüfung. Nach `session_ended` liest die Seite den Anmeldestatus neu, die Anmeldeseite folgt. „Beenden“ ist ein normaler Knopf unter dem Terminal und schließt mit Close 1000. Nach dem Ende bleibt die Ausgabe lesbar, Eingaben gehen nicht mehr.

**xterm.js:** `@xterm/xterm` 6.0.0 (MIT, Freigabe des Maintainers vom 2026-11-10), exakt gepinnt, ohne Addon. Gerendert wird mit dem DOM-Renderer. Zeilen und Spalten berechnet die Seite selbst: Sie misst eine Zeichenzelle in der Terminal-Schrift, beobachtet die Größe mit `ResizeObserver` und schickt `{"type":"resize"}` entprellt (150 ms) und beim Öffnen. Seite und xterm liegen in einem eigenen Chunk (`React.lazy`); nur Dateien unter `web/app/src/terminal/` importieren xterm (ein Test prüft das). `xterm.css` kommt als Datei dieses Chunks (`<link>`).

**CSP:** bleibt `default-src 'self'; frame-ancestors 'none'`, ohne `unsafe-inline`, Nonce oder Hash. xterm 6.0.0 fügt drei `<style>`-Elemente ein (Viewport: Farben der Bildlaufleiste; DomRenderer: Maße und Theme; xterm.js Issue 4445), jeweils mit `document.createElement('style')` und `appendChild` auf ein eigenes Element. Ein Shim (`web/app/src/terminal/styles.ts`) fängt genau diese Elemente ab, solange das Terminal offen ist: Ein `<style>`, das in den Container des Terminals gehängt würde, landet nicht im DOM, sein Text kommt in ein konstruiertes `CSSStyleSheet` in `document.adoptedStyleSheets` (erlaubt die CSP). Ändert xterm den Text, zieht ein `MutationObserver` nach; beim Schließen verschwinden die Stylesheets, `createElement` und `appendChild` sind wieder die ursprünglichen. Style-Attribute setzt xterm über CSSOM, das ist erlaubt. Der Shim fällt weg, sobald xterm selbst konstruierte Stylesheets nutzt; bei einem Update von xterm die Stellen im Code der neuen Version neu prüfen.

**Tastatur und Barrierefreiheit:** Das Terminal ist eine benannte Gruppe, beschrieben vom Hinweis über ihm. Tab und Umschalt+Tab gehen an die Shell. Esc und dann innerhalb einer Sekunde Tab bzw. Umschalt+Tab verlässt das Terminal (wie in CodeMirror; WCAG 2.1.2): Das Esc geht an die Shell, der Tab danach nicht, der Fokus geht zu „Beenden“ bzw. zum Schalter „Bildschirmleser-Modus“. Der Schalter setzt `screenReaderMode` von xterm und wird nicht gespeichert. Das Eingabefeld von xterm heißt „Eingabe im Terminal“ (`Terminal.strings`). Auf schmalen Bildschirmen sagt ein Hinweis, dass das Terminal auf dem Handy nur eingeschränkt nutzbar ist.

**Farben:** aus den Material-3-Tokens per `getComputedStyle`: Hintergrund `surface-container`, Text `on-surface`, Cursor `primary`, Auswahl `primary-container`/`on-primary-container`, Bildlaufleiste `outline-variant`/`outline`. Wechselt das Theme (Stil oder Klasse an `<html>`), setzt die Seite es neu. Die ANSI-Palette bleibt die von xterm.

**Datenschutz:** Ein- und Ausgaben bleiben im Speicher des Tabs: kein `localStorage`, keine Logs, keine Telemetrie.

**Bestätigungsdialog (21e,** `terminal-confirm-dialog.tsx`**):** Kommt über den WebSocket `confirm`, zeigt die Seite einen Dialog mit `role="alertdialog"`: Titel „Im Terminal angefordert“, die Aktion in Worten („Modul imkerei anhalten“, „Alle Module sichern“) und „gültig bis 14:32“ (Ortszeit, ohne laufenden Countdown). Es ist ein Bestätigungsdialog, kein Assistent, daher „Bestätigen“ und „Ablehnen“ statt „Später“/„Jetzt nicht“. Der Fokus liegt zuerst auf „Ablehnen“. „Bestätigen“ schickt `POST` mit Aktion, Modul und `all`; bei `reauth_required` öffnet sich der Dialog für den zweiten Faktor (`useReauth`), danach wird einmal wiederholt. Während der Anfrage ist der Knopf deaktiviert. „Ablehnen“ und Escape schicken `DELETE`. `confirm_closed` schließt den Dialog, danach liegt der Fokus wieder im Terminal. Ergebnisse und Fehler (`410` abgelaufen, `409` schon beantwortet oder Supervisor beschäftigt) stehen in einer `aria-live`-Region. `parseConfirm` und `parseConfirmClosed` (`lib/terminal.ts`) sind streng; unbekannte oder fehlerhafte Textnachrichten ignoriert die Seite, ohne das Terminal zu beenden.

**Entwicklung:** Der Vite-Proxy leitet `/api` mit `ws: true` weiter, das Terminal geht also auch unter `pnpm dev`.

## Supervisor-Befehle in der Shell

Teil 21d und 21e. Admins sehen in der Shell, welche Module laufen und welche Backups es gibt, und können Module anhalten, starten und sichern, ohne SSH. Dafür liegt im Image `/usr/bin/vos-supervisor` als Symlink auf `vos`. Ist `filepath.Base(argv[0])` gleich `vos-supervisor`, bietet `vos` einen eigenen, festen Befehlssatz an (`core/cmd/vos/supervisor.go`, `supervisor_actions.go`), mit derselben Sitzung (`session.json`) und Adresse (`--url`, `VOS_URL`) wie `vos`. Der echte Supervisor (`/vos-supervisor`, der Agent) bleibt außerhalb des `PATH`.

**Positivliste, lesen** (21d):

| Befehl | Weg | Ausgabe |
| --- | --- | --- |
| `list [--json]` | `GET /api/v1/modules` | Tabelle `ID  VERSION  STATE`; bei `supervisor` `off` oder `unavailable` ein Hinweis auf stderr |
| `status <id> [--json]` | `GET /api/v1/modules`, gefiltert in `vos` | Name (en, sonst de), Version, Zustand, installiert seit, URL, Anmeldung, Störung, Speicher und CPU. Ein unbekanntes Modul ergibt `module <id> is not installed` und Exit-Code 1 |
| `backup list [<id>] [--json]` | `GET /api/v1/modules/backups[?module=<id>]` | Tabelle `MODULE  FILE  SIZE  CREATED` (Zeit in UTC, Größe lesbar, etwa `1.5 MiB`) |
| `help`, `-h`, `--help` | – | Hilfe |

**Positivliste, ändern** (21e), jeweils nur mit `--url` als Option:

| Befehl | Anfrage |
| --- | --- |
| `start <id>` | `POST /api/v1/modules/<id>/start` |
| `stop <id>` | `POST /api/v1/modules/<id>/stop` |
| `backup create <id>` | `POST /api/v1/modules/backups` mit `{"module":"<id>"}` |
| `backup create --all` | `POST /api/v1/modules/backups` mit `{"all":true}` |

`backup create` ohne Argument, mit ID und `--all` zugleich oder mit einer Option der echten Kommandozeile (`--out-dir`, `--keep-days`, `--recipients`, `--dir`) ist ein Bedienfehler (Exit-Code 2, keine Anfrage). Ein Backup aus dem Terminal nimmt immer die Standardwerte des Servers.

**Bestätigung je Aktion** (Entscheidungen 2026-11-10). Die Shell kann nur **anfragen**. Ausführen kann nur die Browser-Sitzung, die das Terminal geöffnet hat, mit frischem zweitem Faktor; das Terminal-Token wird nie frisch. Vorbild: polkit/`pkexec` und die Rechteabfrage von Cockpit, bei denen eine getrennte, vertrauenswürdige Oberfläche genau die angefragte Aktion zeigt und einmalig bestätigt.

1. Der Befehl schickt die Anfrage über `core.sock`. Der Kern prüft `core.modules.manage` (Token), ohne Supervisor kommt `503 supervisor_off`, für ein Modul, das der Supervisor nicht führt, `404 not_installed` (bei `--all` entfällt das). Sonst legt er eine Bestätigung an und antwortet `202 {"confirmation":{"id","action","module","all","expires_at"}}`. Ist schon eine offen oder startet ihr bestätigter Auftrag gerade: `409 confirmation_pending`. Liegt die letzte Anfrage des Terminals keine 2 Sekunden zurück: `429 too_many_requests`.
2. Über den WebSocket des Terminals geht `{"type":"confirm","id","action","module","all","expires_at"}` an den Browser. Die Seite zeigt einen Dialog („Im Terminal angefordert“, etwa „Modul imkerei anhalten“, gültig bis 14:32). „Bestätigen“ ist nach jedem Öffnen und jedem Wechsel des Inhalts 1 Sekunde lang gesperrt, damit ein Prozess in der Shell den Dialog nicht kurz vor dem Klick gegen eine andere Aktion tauschen kann. Der Befehl schreibt „Please confirm in the browser next to the terminal (until HH:MM UTC) …“ auf stderr und fragt jede Sekunde `GET /api/v1/terminal/confirmations/<id>` ab.
3. „Bestätigen“ schickt `POST /api/v1/terminal/confirmations/<id>` mit `{"action","module","all"}` (bei einem Transport mit Struktur dazu `confirm_structure` und `confirm_reach`), „Ablehnen“ (oder Escape) `DELETE`. Der Kern prüft in dieser Reihenfolge: Origin und `Sec-Fetch-Site` wie beim WebSocket (`403 origin_mismatch`), Sitzung und `core.terminal.use` (`401` bzw. `403`), die Bestätigung gehört zu einem Terminal, das genau diese Sitzung geöffnet hat (`404 not_found`), `core.modules.manage`, bei einem Transport `core.transport.apply` (`403 forbidden`), frische Bestätigung (`403 reauth_required`, nur `POST`), Body gleich der gespeicherten Aktion (`409 confirmation_mismatch`, nur `POST`), abgelaufen (`410 confirmation_expired`), nicht mehr offen (`409 confirmation_closed`). Erst dann wechselt die Bestätigung atomar auf `confirmed`, und der Kern startet genau die gespeicherte Aktion als Konto der Sitzung: `202 {"job":{…}}`. Lehnt der Supervisor ab, wird sie `failed` mit Code (`409 busy`, `503 supervisor_unavailable`). `DELETE` setzt `rejected` und antwortet `204`.

   **Transport** ([Stand – Transport anwenden](stand.md#transport-anwenden)): `vos stand apply` fragt über `POST /api/v1/transport/apply` an (Recht `core.transport.apply`). Die Nachricht an den Browser hat dann `"action":"transport"`, `"module":""` und zusätzlich `"plan_id"`, `"steps"` (höchstens 32 Einträge `{"module","from","to"}`) und `"roles"` (höchstens 64 Einträge `{"kind","role","name","add","remove"}`, bei wegfallenden Rechten mit `"holders"`, der Zahl der Konten mit der Rolle); der Dialog zeigt die Rollen-Schritte, die Liste „Modul X: von → nach“ und den Hinweis, dass der Supervisor vorher alle Module sichert. „Bestätigen“ schickt `{"action","module","all","plan_id"}`; eine andere `plan_id` ergibt `409 confirmation_mismatch`, eine fehlende `400`. Die Zieldatei selbst geht nie an den Browser. Beim Bestätigen rechnet der Kern den Plan gegen seinen dann aktuellen Stand neu; hat er sich geändert, wird die Bestätigung `failed` mit `plan_changed`, und nichts startet. Ein Plan nur mit Rollen hat keinen Auftrag: Die Bestätigung ist dann `confirmed` ohne `job`, mit `"done": true`. Sind die Rollen angepasst, startet der Auftrag aber nicht, wird sie `failed` mit `roles_applied_only`. **Mit Struktur:** Die Nachricht hat außerdem `"with_departments"` und `"structure"` (höchstens 200 Einträge `{"kind","department","fee_type","group","parent","group_kind","role","name","rule","sensitive"}`, bei einem Schritt mit Reichweite dazu `"reach"` und `"confirm"`; Rollen-Schritte mit sensiblem Recht an einer Regelgruppe tragen ebenfalls `"reach"` und `"confirm"`). Personen stehen nie darin. Der Dialog zeigt die Struktur-Schritte mit einem Kästchen „Wirkt für N Personen – bestätigt“ je Schritt mit Reichweite; „Bestätigen“ bleibt aus, bis alle gesetzt sind, und schickt dann zusätzlich `"confirm_structure": true` und `"confirm_reach": {"<confirm>": N}` mit genau den Zahlen der Nachricht. Beim Bestätigen plant der Kern mit `with_departments` neu und prüft `plan_id` und Bestätigung, auch noch einmal in der schreibenden Transaktion; passt eine Zahl nicht, wird die Bestätigung `failed` mit `confirmation_required`, ändert sich eine Reichweite, mit `plan_changed`. Mehr als 200 Struktur-Schritte lehnt der Kern schon bei der Anfrage ab (`409 too_many_structure_steps`).

4. Danach geht `{"type":"confirm_closed","id","state"}` an den Browser, und der Dialog schließt sich. Der Befehl wartet auf das Ende des Auftrags über `GET /api/v1/modules/jobs`, höchstens das Zeitlimit des Auftrags plus eine Minute, und meldet das Ergebnis: Exit-Code 0 bei Erfolg, 1 bei `rejected`, `expired`, `failed` oder einem fehlgeschlagenen Auftrag, mit einer Meldung je Code.

**Zustände:** `pending`, `confirmed` (mit `job`; ohne `job`, solange der Kern den Auftrag beim Supervisor startet), `rejected`, `expired` (nach 2 Minuten), `cancelled` oder `failed` (mit `code`). Je Terminal gibt es höchstens eine Bestätigung, nur im Arbeitsspeicher des Kerns. Ist sie abgeschlossen, bleibt sie danach 2 Minuten für `GET` stehen; `DELETE` auf eine bestätigte ergibt `409 confirmation_closed` und ändert nichts; eine neue Anfrage ersetzt sie. Endet das Terminal, wird eine offene `cancelled`. `GET` und `DELETE` (`cancelled`) erreicht nur die Shell über `core.sock` und nur für ihr eigenes Terminal; der Pfadfilter von `core.sock` lässt unter `/api/v1/terminal` genau diese zwei Methoden auf `/api/v1/terminal/confirmations/<32 hex>` durch. Aus dem Browser gibt es nur `POST` und `DELETE`.

**Ctrl-C:** vor der Bestätigung schickt der Befehl `DELETE` und endet mit Exit-Code 130. Danach hört er nur auf zu warten („the job continues“), ebenfalls mit 130; der Auftrag läuft weiter.

**Gesperrt** (Exit-Code 2, „not available in the web terminal; use the browser or SSH on the server“): `install`, `update`, `remove`, `backup restore`, `backup verify`, `logs`, `serve`, `relay`, `terminal-agent`. Installieren und Entfernen gehen über die Oberfläche; Wiederherstellen und Prüfen brauchen den Schlüssel, der nicht in eine Shell im Browser gehört; Logs können personenbezogene Daten enthalten; die übrigen sind interne Befehle des Supervisors.

Jede andere Option (`--dir`, `--out-dir`, `--recipients`, …) und jeder unbekannte Befehl sind ein Bedienfehler mit Exit-Code 2. Keiner dieser Fälle schickt eine Anfrage. Exit-Codes und Fehlermeldungen sind die von `vos` (siehe [Kommandozeile](cli.md#vos-supervisor-im-web-terminal)).

**Grenze ist der Kern, nicht `vos`.** Die Positivliste dient nur der Bedienung: Wer in der Shell sitzt, kann über `core.sock` jede Anfrage selbst schicken. Der Container bekommt keinen neuen Kanal. Es gelten Terminal-Token, Pfadfilter und „nie frisch“ aus 21b unverändert. Lesen braucht `core.system.read` oder `core.modules.manage`, anfragen `core.modules.manage` (Transport: `core.transport.apply`), bestätigen `core.terminal.use` und dasselbe Recht in der Browser-Sitzung. Weil die Bestätigung an ID, Aktion, Modul, Terminal und Sitzung gebunden ist, lässt sie sich nicht gegen eine andere Aktion tauschen; sie gilt einmal und 2 Minuten. Weil je Terminal nur eine offen sein kann und höchstens eine Anfrage alle 2 Sekunden, lässt sich der Browser nicht mit Dialogen fluten. Nichts geht direkt an den Supervisor. Vorbild: die `ha`-CLI im Add-on „Terminal & SSH“ von Home Assistant, die mit Token über die Supervisor-API geht und nicht mit Docker spricht.

**Datenschutz:** Backup-Dateinamen enthalten nur Modul-ID und Zeit. Befehlszeilen kommen in kein Log und kein Protokoll (Entscheidung 2). Ins Prüfprotokoll kommt nur der Auftrag (`*_requested` mit `via` und der ID der Terminal-Sitzung); abgelehnte oder abgelaufene Anfragen nicht, denn dann ist nichts passiert. Logs enthalten nur IDs, Aktionen und Codes. Bestätigungen liegen nur im Arbeitsspeicher, höchstens 4 Minuten; ein Neustart des Kerns löscht sie. Personenbezogene Daten kommen nicht hinzu.

**Restrisiken der Bestätigung:**

- Wer die Shell übernimmt, kann beliebig viele Anfragen nacheinander stellen; jede erscheint als eigener Dialog, und keine läuft ohne Klick mit frischem Faktor. Der Dialog nennt Aktion und Modul, damit niemand blind bestätigt.
- Läuft die Bestätigung im Browser, aber der Supervisor antwortet nicht rechtzeitig, kann er den Auftrag trotzdem angenommen haben (wie bei `install`); die Bestätigung steht dann auf `failed` mit `supervisor_unavailable`.
- Geht eine Nachricht an den Browser verloren (Warteschlange von 8 voll), sieht die Person keinen Dialog; die Anfrage läuft nach 2 Minuten ab.

## Restrisiken

- **Ausbruch aus dem Container:** Die Shell läuft als UID 65532. Unter rootless Docker ist das am Host eine Sub-UID aus dem Bereich von `vereinos-supervisor`, ohne Rechte an dessen Dateien. UID 0 im Container wäre unter rootless Docker dagegen `vereinos-supervisor` selbst; das Terminal läuft deshalb nie als 0. Wer über eine Lücke im Kernel ausbricht, landet so als Sub-UID, nicht als root. Den Supervisor-Benutzer und damit Docker schützt das nicht vollständig.
- **Applets:** BusyBox aus `busybox-static` ist als „standalone shell“ gebaut (`FEATURE_SH_STANDALONE`): `ash` führt jedes eingebaute Applet über seinen Namen aus, auch ohne Symlink (`wget`, `nc`, `dd`, `setsid`, `nsenter`, …), ebenso `busybox <applet>`. **Die Applet-Liste füllt nur `/bin` und ist keine Grenze.** Die Grenze bilden der Container und Docker: kein Netz außer dem Kern (`wget` und `nc` melden „Network is unreachable“, erreichbar ist nur `127.0.0.1:8300`, also der Kern mit dem Token der Sitzung), keine Capabilities und `no-new-privileges` (`su`, `mount`, `chroot`, `insmod`, `nsenter` scheitern; `unshare` sperrt das Seccomp-Profil von Docker), schreibgeschütztes Dateisystem, alle beschreibbaren Mounts `noexec`, rootless Docker. Selbst beliebiger Code in der Shell hätte nicht mehr als ein Modul-Container, sogar weniger: kein Netz. So hat es der Maintainer am 2026-11-10 entschieden; Akzeptanzkriterium 3 heißt seitdem „`wget` und `nc` scheitern ohne Netz“, und so prüft es der Integrationstest.
- **Shell gegen Agent:** Shell und Agent laufen unter derselben UID 65532. Die Shell kann den Agenten deshalb mit `kill -STOP $PPID` anhalten oder mit `kill -9 $PPID` beenden. Dann setzt er Leerlauf, Höchstdauer, SIGHUP/SIGKILL und den Rahmen `0x05` nicht mehr durch, und mit `setsid` gestartete Prozesse laufen weiter. Mehr Rechte gewinnt die Shell nicht: Die Weiterleitung zum Kern steht dann ebenfalls still, und `session.json` enthält nur das Token, das sie ohnehin hat. Der Container belegt aber einen der zwei Plätze, bis `serve` ihn beim Aufräumen entfernt (älter als 61 Minuten, also nach spätestens etwa 62 Minuten). Eine andere UID für die Shell ginge nur mit `CAP_SETUID` im Container; die bekommt er bewusst nicht. Die Grenzen des Agenten gelten gegen die eigene Shell daher nur nach bestem Bemühen. **Erledigt mit 21b** (verbindlich für 21b): Der Kern setzt Leerlauf und Höchstdauer selbst durch, widerruft das Terminal-Token, sobald WebSocket oder `pty.sock` enden, und ruft danach immer `DELETE /v1/terminals/{id}` auf. Er verlässt sich nicht auf den Rahmen `0x05` (siehe [Kern: WebSocket und `core.sock`](#kern-websocket-und-coresock)). Was dann noch bleibt, beendet das Aufräumen von `serve`.
- **`pty.sock`:** Wer ihn öffnen darf, steuert die Shell. Zugriff hat nur die Gruppe `vereinos`; der Agent nimmt nur die erste Verbindung an.
- **`/vos-supervisor` im Image** kann ohne Docker und Netz nichts verwalten; ruft die Shell es auf, ist das harmlos (ein zweiter Agent startet nicht, weil `pty.sock` schon da ist).
- **Personenbezogene Daten** liegen nur im tmpfs der Sitzung (etwa die Ausgabe von `vos member list`) und verschwinden mit dem Container. Es gibt keine Logs und nichts auf der Platte, also auch keine Löschfrist. Eingaben werden nirgends gespeichert.
