# Modulübersicht, Teil 3: Installierte Module ohne Neustart erreichbar

## Ziel
Ein Modul, das über `/verwaltung/module` installiert wurde, läuft heute zwar, ist aber nicht erreichbar. Unter rootless Docker kommt der Kern (Benutzer `vereinos`) nicht in das Netz der Container, Adresse und OIDC-Client muss man per CLI anlegen, und danach braucht der Kern einen Neustart. Danach legt der Kern bei der Installation Adresse, Client und Upstream selbst an und lädt Ingress und Rechte-Katalog zur Laufzeit neu. Der Supervisor macht das Modul über einen Unix-Socket je Modul erreichbar. „Öffnen“ funktioniert so direkt nach dem Auftrag, auch auf dem Debian-Server.

## Umfang
**Entscheidung zur Erreichbarkeit: Relay je Modul an einem Unix-Socket, kein Port.**
- Ein veröffentlichter Port fällt aus, denn Docker veröffentlicht keine Ports von Containern, die nur in `internal`-Netzen hängen (moby#36174). Bei `egress: false` sind Module aber genau so angebunden.
- Ein Port auf 127.0.0.1 wäre außerdem für jeden lokalen Benutzer erreichbar, an der `/vos`-Sperre und der Header-Bereinigung des Ingress vorbei. Hinzu kämen Portvergabe und eine Meldung über den Socket, der der Kern nicht trauen darf.
- Der Socket-Pfad wird dagegen abgeleitet, nicht gemeldet. Der Kern übernimmt nie einen Upstream vom Supervisor, so kann ein falscher Pfad nicht auf `supervisor.sock` zeigen.
- Der Modul-Vertrag bleibt gleich: Das Modul lauscht weiter auf `ingress.port` in seinem eigenen Netz.

Annahmen:
- Keine Migration; 0027 bleibt frei.
- Keine neue Abhängigkeit.
- Der Callback-Pfad ist fest `/callback`.
- Automatisch eingerichtet werden nur Module mit `ingress`, und nur wenn `public_url` keine IP-Adresse ist.
- Der Supervisor importiert weiter nur `manifest`, der Kern nie `supervisor`.

**Supervisor (`core/internal/supervisor`, `core/cmd/vos-supervisor`)**
- **Relay:** neuer interner Befehl `vos-supervisor relay --listen <socket> --to <host>:<port>`.
  - Er setzt Umask 0 und legt den Socket mit `0666` an. Einen alten Socket ersetzt er nur, wenn die Datei ein Socket ist.
  - Je Verbindung: Dial mit 2 s Zeitlimit, Kopieren in beide Richtungen mit Half-Close, höchstens 64 Verbindungen zugleich. SIGTERM beendet sauber.
  - Ins Log kommen keine Adressen und keine Inhalte.
- **Relay-Image:** `install` importiert das eigene, statisch gelinkte Binary (`os.Executable()`) per `docker import` als Image aus genau einer Datei (Tag `vos-relay:<12 hex sha256>`). Ein vorhandenes Image wird wiederverwendet. Ist das Binary nicht statisch (ELF mit `PT_INTERP`), bricht `install` mit Exit-Code 2 und dem Hinweis `CGO_ENABLED=0` ab. Kein Pull, keine fremde Lieferkette.
- **Compose:** Module mit `ingress` bekommen den Dienst `vos_relay`. Wegen `_` kann er nie wie eine Modul-ID heißen, und auch der Containername bleibt kollisionsfrei.
  - Gehärtet wie das Modul: `user 65532`, `read_only`, `cap_drop ALL`, `no-new-privileges`, `init`.
  - Grenzen: `mem_limit` = `memswap_limit` 32 MiB, `cpus` 0.25, `pids_limit` 32.
  - Netz nur `vos-mod-<id>`, keine `ports`. Bind-Mount nur `<ingress_dir>/<id>` nach `/run/vos-ingress`, `command` fest `relay --listen /run/vos-ingress/http.sock --to <id>:<ingress.port>`.
  - Image per Image-ID, Label `org.vereinos.role=ingress`. `install` und `start` warten auch, bis `vos_relay` läuft.
- **Ordner `<ingress_dir>`:** Bei `serve` ist er `dirname(--socket)/ingress`, im Paket also `/run/vereinos-supervisor/ingress`. Dieser Wert ist auch der Standard der neuen Option `--ingress-dir` von `install`.
  - Anlegen mit `0750`; die Gruppe `vereinos` kommt über das setgid-Bit des Elternordners.
  - Prüfen wie den Socket-Ordner: echtes Verzeichnis, eigener Benutzer, für die Gruppe nicht schreibbar, kein Zugriff für andere.
  - `<id>/` bekommt `0713`. Das Relay (UID 65532, am Host eine Sub-UID, also „andere“) darf hineinschreiben, der Kern (Gruppe) nur durchgehen. Den Schutz gegen fremde lokale Benutzer übernimmt der Elternordner.
- **`POST /v1/jobs` install** nimmt optional `module_url`, `issuer` und `client_secret` an, nur alle drei zusammen und nur für Manifeste mit `ingress`, sonst `400 invalid_request`. Der Body darf höchstens 2 KiB groß sein.
  - Prüfungen: `issuer` ist eine http(s)-Basis-URL; `module_url` hat dasselbe Schema und denselben Port, als Host `<id>-<8 Zeichen>.<issuer-host>`, ohne Pfad, Query und Zugangsdaten. `client_secret` passt auf `^[A-Za-z0-9_-]{43}$`.
  - Das Secret landet als `secrets/<id>/oidc_client_secret` (`0644` im `0700`-Ordner wie `db_password`) und erreicht das Modul als Compose-Secret, nie über Umgebung, Log, `GET /v1/jobs` oder ein Backup.
  - Umgebung des Moduls: `VOS_MODULE_URL`, `VOS_OIDC_ISSUER`, `VOS_OIDC_CLIENT_ID=<id>`, `VOS_OIDC_CLIENT_SECRET_FILE=/run/secrets/oidc_client_secret`.
- **`GET /v1/catalog/{id}`:** liefert `{"manifest": …}` des Katalogeintrags (≤ 64 KiB, ohne Pfade), sonst `404 not_in_catalog`.
- **`remove`:** löscht nach `down` immer `<ingress_dir>/<id>/` und `secrets/<id>/oidc_client_secret`, auch ohne `--purge`, denn das sind keine Moduldaten. Die CLI-Hinweise nennen `--redirect-uri /callback` und `ingress set <id> --upstream unix:<ingress_dir>/<id>/http.sock`.
- **Systemd-Units:** `vos-docker.service` und `vos-supervisor.service` nur ändern, wenn die VM-Prüfung es verlangt. `ReadWritePaths` deckt `/run/vereinos-supervisor` schon ab. Zu prüfen ist, ob der Ordner im `/run` von rootlesskit (`--copy-up=/run`) sichtbar ist.

**Kern (`core/internal/modules`, `oidc`, `ingress`, `roles`, `core/cmd/vos-core`)**
- **Install:** `modules.Options` bekommt einen `Provisioner` (Schnittstelle, umgesetzt in `modules_wiring.go`). Ablauf von `POST …/{id}/install` nach `install_requested`:
  1. Manifest über `GET /v1/catalog/{id}` holen und wie jede Antwort prüfen (`manifest.Parse`, `id` gleich).
  2. `EnsureAddress`, Secret erzeugen.
  3. Auftrag mit `module_url`, `issuer` (= `public_url`) und `client_secret` starten.
  4. Erst nach `202`: in **einer** Transaktion den Client mit diesem Secret (Redirect-URI `<module_url>/callback`) und den Upstream `unix:<dirname(supervisor_socket)>/ingress/<id>/http.sock` speichern, dann neu laden. Ein Client wird so nie umgeschlüsselt, ohne dass das laufende Modul das neue Secret bekommt. Bei `busy` und anderen Fehlern folgt `DropUnusedAddress`.
- **Remove:** Nach `202` löscht der Kern den Client (Kaskade: Ingress, Adresse) und lädt neu. Eine Neuinstallation bekommt eine neue Adresse.
- **Neu laden** (`reloadModules`, mit Mutex serialisiert):
  - Liest `ingress.Load` und `ClientManifests`, baut alles vollständig neu und tauscht erst dann. Bei Fehler bleibt der alte Stand, nie ein halber.
  - Reihenfolge: zuerst den Rechte-Katalog tauschen (`roles.Service` über `atomic.Pointer`), dann einen gemeinsamen Schnappschuss `{Ingress-Routen, Topbar-Module, URLs}` als ein `atomic.Pointer`.
  - Den Schnappschuss nutzen Proxy, Topbar, Kacheln, Kalender, Benachrichtigungen und `GET /api/v1/modules` über einen Getter statt der Liste vom Start.
  - Unveränderte Module (gleiche ID, Adresse, Upstream, Pfad) behalten Transport und Circuit-Breaker. Bei entfernten Modulen wird `CloseIdleConnections` aufgerufen; laufende Anfragen laufen zu Ende.
  - OIDC-Clients liest der Provider schon je Anfrage, dort ist nichts neu zu laden.
- **Teilzustände:**
  - Scheitert die Transaktion nach `202`, bleibt die Antwort `202` mit `sign_in_failed: true`; der Fehler steht im Log.
  - Wiederholen geht mit `POST install`: gleiche Version, also Neustart mit neuem Secret.
  - Meldet `GET …/jobs` eine fehlgeschlagene Installation und der Supervisor führt das Modul nicht als installiert, entfernt der Kern Client und Adresse. Akteur ist dann `system/modules` mit `requested_by`, danach wird neu geladen.
  - Sieht niemand das Ergebnis, bleiben die Einträge bis zum nächsten Install oder Remove des Moduls. Beide räumen auf.
- **Oberfläche (`web/app`):**
  - Die Hinweise `notReachable` und `removedHint` entfallen.
  - Karten mit `managed` und `sign_in: false` zeigen „Anmeldung nicht eingerichtet“ und den Knopf „Einrichten“: `POST install`, mit `ReauthDialog`.
  - Nach einem erfolgreichen Auftrag lädt die Seite die Übersicht neu; „Öffnen“ erscheint ohne Neustart.
- **Doku:**
  - `docs/supervisor.md`: Relay, `<ingress_dir>`, Umgebung, Endpunkte, Härtungstabelle `ports`.
  - `docs/ingress.md`: Upstream im Betrieb, Grenze „Neustart nötig“ nur noch für die CLI.
  - `docs/module-anmeldung.md`: was das Modul bekommt, `/callback`.
  - `docs/hilfe/{de,en}/module.md`: **nur** den Absatz unter „Nach dem Installieren“ ersetzen.

## Nicht im Umfang
- Rückweg Modul → Kern: Token-Endpunkt, JWKS und Modul-APIs aus einem `internal`-Netz.
- Neu laden nach CLI-Änderungen (`oidc-client set`, `ingress set` brauchen weiter einen Neustart).
- Docker Desktop unter macOS und Windows (Unix-Sockets gehen nicht über die VM-Grenze; natives Linux, auch rootful mit `--allow-rootful`, geht).
- Ein eigener Zustand des Relays in der Übersicht.
- Aufräumen alter `vos-relay`-Images.
- Module ohne `ingress`.
- Timer-Units, Maintainer-Skripte und `install.sh` (Job backup-timer-paket-e715).

## Akzeptanzkriterien
1. **Relay** (Go-Test, echter Socket im kurzen `MkdirTemp`): Er reicht Bytes in beide Richtungen weiter und behandelt Half-Close. Die 65. Verbindung wartet bzw. wird geschlossen. Eine reguläre Datei am Socket-Pfad bleibt unangetastet (Exit-Code 2). Der Socket hat `0666`.
2. **Compose-Test:** Ein Modul mit `ingress` hat `vos_relay` gehärtet wie oben, nur im Netz `vos-mod-<id>`, ohne `ports`, mit genau einem Bind-Mount. Module ohne `ingress` haben eine byte-gleiche `compose.json` wie bisher. Der Namenstest umfasst `vos_relay`.
3. **Ordner:** Ein `<ingress_dir>` mit Schreibrecht für die Gruppe, Rechten für andere oder als Symlink ergibt Exit-Code 2. `<id>/` hat `0713`. `remove` (mit und ohne `--purge`) löscht `<id>/` und `oidc_client_secret`, `db_password` bleibt ohne `--purge`.
4. **`POST /v1/jobs`:** Felder einzeln, ungültiges Secret, `module_url` auf fremdem Host oder Port, Felder bei einem Manifest ohne `ingress` und ein Body über 2 KiB ergeben `400`/`413`. Das Secret steht in keiner Antwort und keiner Log-Zeile (Test mit gefangenem Logger), nicht in `compose.json` und nicht in der Umgebung.
5. **Kern, Install** (Fake-Supervisor): Nach `202` gibt es Client und Upstream, und `GET /api/v1/modules` liefert `url` und `sign_in: true` ohne Neustart. Der Modul-Host antwortet über einen Test-Socket. Bei `busy` gibt es weder Client noch Adresse, ein vorhandenes Secret bleibt unverändert.
6. **Kern, Remove:** Nach `202` sind Client, Adresse und Route weg, der Host antwortet mit `404`. Eine Neuinstallation hat einen anderen Zufallsteil.
7. **Neu laden:** Ein Race-Test (`-race`) schickt parallele Anfragen an den Proxy, während neu geladen wird. Es gibt keinen Fehler, und ein unverändertes Modul behält seinen Breaker-Zustand. Neue Modul-Rechte lassen sich sofort einer Rolle geben, entfernte zählen nicht mehr. Schlägt das Laden fehl (kaputter Eintrag), bleibt der alte Stand.
8. **Teilzustand:** Scheitert die Transaktion nach `202`, gibt es `sign_in_failed`. Ein fehlgeschlagener Install-Auftrag in `GET …/jobs` entfernt Client und Adresse genau einmal (Eintrag `oidc.client_remove`, Akteur `system/modules`).
9. **Prüfprotokoll:** Bei Install `install_requested` → `job_started` → `oidc.client_set` und `ingress.set` (Akteur das Konto) → `job_finished`. Bei Remove zusätzlich `oidc.client_remove` (Akteur das Konto). Kein Eintrag enthält das Secret.
10. **Oberfläche (vitest):** Der Neustart-Hinweis ist weg. Mit `sign_in: false` erscheint „Einrichten“, das `reauth_required` behandelt. i18n-, `no-fixed-colors`- und Hilfe-Link-Tests sind grün.
11. **Integration** (Docker vorhanden, nicht `-short`): busybox-Modul mit `ingress`, `egress: false`. `curl --unix-socket <ingress_dir>/<id>/http.sock` erreicht das Modul. Das Modul selbst hat keinen Mount und kein Internet. Nach `remove` ist der Socket weg.
12. **Manuell auf der Debian-13-VM** (Paket, rootless): Imkerei-Testmodul in der Oberfläche installieren. „Öffnen“ zeigt die Oberfläche ohne `systemctl restart vereinos`. Ein anderer lokaler Benutzer bekommt `Permission denied` am Socket. Nach dem Entfernen antwortet der Host mit `404`.
13. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Wer den Socket erreicht:**
  - Den Socket des Moduls erreichen nur `vereinos-supervisor` und die Gruppe `vereinos`, über den Elternordner `2750`; andere lokale Benutzer nicht.
  - Jedes Relay sieht nur seinen eigenen Ordner, das Modul gar keinen. Module erreichen weder fremde Sockets noch den Supervisor-Socket.
  - Das Relay verbindet nur fest zu `<id>:<port>` im eigenen `internal`-Netz.
- **Upstream:** Der Kern leitet den Upstream selbst ab (ID nach `manifest.ValidID`, Länge ≤ 103), nie aus einer Antwort. Antworten des Supervisors bleiben nicht vertrauenswürdig.
- **Client-Secret:**
  - Im Kern liegt es nur als SHA-256. Über den Socket geht es mit Peer-Prüfung (`SO_PEERCRED`), nur in Richtung Supervisor.
  - Beim Supervisor liegt es unter `secrets/<id>` (`0700`) und wird beim Entfernen gelöscht.
  - Es steht nie in Logs, Antworten, Umgebung oder Backups.
- **Übernommener Kern:** Er kann zusätzlich einem Katalogmodul beliebige URLs und Secrets mitgeben. Das Format ist geprüft, und das Modul vertraut ohnehin dem Kern. Ein übernommener Supervisor konnte schon vorher alles.
- **Rechte und Prüfprotokoll:** `core.modules.manage` mit frischer Bestätigung (wie bisher), Prüfprotokoll wie in Kriterium 9.
- **Daten:** keine personenbezogenen Daten (IDs, Adressen, Zustände), keine neue Datenart und keine Löschfrist. Logs nennen nur Modul-ID, Aktion und Fehlerart.
- **Architektur:** Abschnitt 2 (Kern im Netz `vos-core`) beschreibt den Weg nicht mehr. Die Anpassung legt der Job der Prüfung durch einen Menschen vor, er ändert `architektur.md` nicht selbst.

## Bedienung
Kein Assistent, nur Kartenzustände und der vorhandene Bestätigungsdialog („Abbrechen“). Alle Texte über i18n (de + en), Material-3-Tokens, WCAG 2.2 AA: Hinweise mit Text und Symbol, der Knopf hat mindestens 48 px.

## Vorbild
- **Home Assistant Ingress:** Der Supervisor stellt den Weg zum Add-on bereit, Core reicht nur weiter.
- **YunoHost:** Bei `app install` entstehen der SSO-Eintrag und der Weg (dort Port + nginx) automatisch, `remove` räumt beides ab.
- **Podman rootless / systemd socket activation:** Unix-Socket statt Port, Zugriff über Dateirechte.

## Später
- **Teil 4, Rückweg Modul → Kern:** Das Relay lauscht zusätzlich auf `vos_relay:80` im Modulnetz und leitet an einen Kern-Socket je Modul in `<ingress_dir>/<id>/core.sock` weiter. Der Socket identifiziert das Modul. Ohne diesen Weg kann ein Modul mit `egress: false` den Code nicht am Token-Endpunkt einlösen.
- Neu laden auch nach CLI-Änderungen (SIGHUP oder alle 60 s), dann entfällt der Neustart ganz.
- Docker Desktop: Relay zusätzlich in einem nicht-internen Netz mit Port auf 127.0.0.1 (nur mit `--allow-rootful`).
- Zustand des Relays in `GET /v1/modules`, Aufräumen alter Relay-Images.
- Callback-Pfad im Manifest; Clients für Module ohne `ingress`; Secret-Übergabe bei `vos-supervisor install` auf der Kommandozeile.
