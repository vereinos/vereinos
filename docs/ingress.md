# Modul-Oberflächen unter eigener Subdomain (Ingress)

Module haben eine eigene Oberfläche, laufen aber nur im internen Netz. Der Kern reicht sie unter einer Subdomain seiner eigenen Adresse weiter: Ist `public_url` `https://verein.example`, öffnet sich die Imkerei etwa unter `https://imkerei-k7m2qx9a.verein.example`, lokal unter `http://imkerei-k7m2qx9a.localhost:8300` oder, mit `public_url` `http://verein.localhost:8300`, unter `http://imkerei-k7m2qx9a.verein.localhost:8300`. Vorbild ist der Ingress von Home Assistant (Issue #15), die Trennung je App und den Zufallsteil im Hostnamen übernehmen wir von Sandstorm. Anders als bei Sandstorm bleibt der Zufallsteil gleich, solange das Modul installiert ist.

Begriffe in dieser Seite:

- **Kern-Host:** der Hostname aus `public_url`, etwa `verein.example`.
- **Modul-Host:** `<modul-id>-<zufall>.<kern-host>`, etwa `imkerei-k7m2qx9a.verein.example`. Die Modul-ID ist die `id` aus `module.json`. Der Zufallsteil hat 8 Zeichen aus `a–z` und `2–9` ohne die leicht verwechselbaren `0 o 1 l i`.
- **Adresse eines Moduls:** der linke Teil des Modul-Hosts, `<modul-id>-<zufall>`. Jede Installation bekommt eine neue (siehe [Warum ein Zufallsteil](#warum-ein-zufallsteil)). Installation heißt hier: die Registrierung als OIDC-Client. `vos-core oidc-client set` legt die Adresse an, `vos-core oidc-client remove` löscht sie. Ein erneutes `oidc-client set`, `ingress set` oder `ingress remove` behält sie.
- **Upstream:** die interne Adresse, unter der der Kern das Modul erreicht, etwa `http://imkerei:3000` oder `unix:/run/vereinos-supervisor/ingress/imkerei/http.sock`. Der Browser sieht sie nie.
- **Vorgelagerter Proxy:** der Webserver vor dem Kern (Caddy, nginx), der HTTPS annimmt und an `vos-core` weiterreicht.
- Die CLI ist englisch und nennt die Oberfläche eines Moduls *web surface*.

## Im Betrieb: über die Oberfläche

Wer ein Modul unter **Verwaltung → Module** installiert (siehe [Supervisor](supervisor-schnittstelle.md#verwaltung-im-kern)), braucht die Schritte 1, 2 und 5 unten nicht: Der Kern legt Adresse, OIDC-Client (Redirect-URI `<Modul-Host>/callback`) und Upstream selbst an und lädt den Ingress ohne Neustart neu. Der Upstream ist dann der Socket des [Relays](supervisor.md#relay), `unix:<Ordner von supervisor_socket>/ingress/<id>/http.sock`, im Paket also `unix:/run/vereinos-supervisor/ingress/<id>/http.sock`. Den Pfad leitet der Kern selbst aus der Modul-ID ab, nie aus einer Antwort des Supervisors. Beim Entfernen über die Oberfläche löscht der Kern Client, Upstream und Adresse; der Modul-Host antwortet sofort mit `404`, eine neue Installation bekommt eine neue Adresse. DNS (Schritt 3) und Proxy (Schritt 4) bleiben Sache der Administration.

## Rückweg

Ein Modul mit `egress: false` hängt nur in seinem `internal`-Netz. Damit es trotzdem den Code einer Anmeldung einlösen, den JWKS laden und die Modul-APIs aufrufen kann, erreicht jedes Modul mit `ingress` den Kern unter `VOS_CORE_URL=http://core:8080` (Vorbild: `http://supervisor/core/api` bei Home Assistant). Der Weg ist das [Relay](supervisor.md#relay), umgekehrt: Es lauscht im Netz des Moduls unter dem Alias `core` und reicht jede Verbindung an `<ingress_dir>/<id>/core.sock` weiter, im Paket `/run/vereinos-supervisor/ingress/<id>/core.sock`.

- **Identität:** Diesen Socket legt der Kern selbst an, einen je Modul, den Pfad leitet er aus der Modul-ID ab. Der Socket, auf dem eine Anfrage ankommt, ist die Identität des Moduls; Header aus dem Modul zählen dafür nicht. Mit den Client-Daten eines anderen Moduls bekommt ein Modul dort `401 invalid_client`, mit dessen Access-Token am UserInfo-Endpunkt `401 invalid_token`.
- **Erreichbar** ist nur diese Liste, alles andere ergibt `404 {"error":"not_found"}`, auch `/oidc/authorize`, die Admin-API, `/vos/*` und die Oberfläche:
  - `GET /.well-known/openid-configuration`, `GET /oidc/jwks`, `POST /oidc/token`, `GET`/`POST /oidc/userinfo`,
  - die Modul-APIs `POST /api/v1/module/notifications`, `POST /api/v1/module/tiles`, `/api/v1/module/calendar/…` und `/api/v1/module/inbox/…` (siehe [sdk/](../sdk/kern-erreichen.md)).
- **Discovery:** Über den Rückweg nennt `/.well-known/openid-configuration` `token_endpoint`, `userinfo_endpoint` und `jwks_uri` unter `http://core:8080`; `issuer` und `authorization_endpoint` bleiben öffentlich, denn die sieht der Browser (wie der Backchannel-Hostname von Keycloak). Die öffentliche Discovery ändert sich nicht.
- **Anfrage:** `Cookie`, `Forwarded`, `X-Forwarded-*` und `X-Real-IP` entfernt der Kern vorher. Höchstens 12 MiB Body (jede Route behält ihre engere Grenze), höchstens 16 Verbindungen und 20 Anfragen je Sekunde (Burst 100) je Modul, sonst `429` mit `Retry-After: 1`. Nur HTTP/1.1; Header müssen nach 5 Sekunden da sein. Der Weg führt nicht über diesen Ingress, die Erkennung der Client-Adresse oder die Sicherheits-Header der Oberfläche.
- **Abgleich:** Der Kern lauscht für jedes Modul, dessen Upstream der Socket seines Relays ist, nur mit `supervisor_socket`. Er prüft alle 5 Sekunden und bei jeder Installation oder Entfernung über die Oberfläche: Einen fehlenden Ordner `<id>/` legt er nie selbst an, er wartet; einer fremden Datei oder einem Symlink am Pfad folgt er nicht und lässt sie liegen (Warnung mit Modul-ID). Ins Log kommen nur Modul-ID, Route und Fehlerart.
- **Rechte:** `vos-core.service` darf unter `/run/vereinos-supervisor` schreiben (`ReadWritePaths=`); die Dateirechte lassen ihm dort nur `<id>/` (Modus `01733`, siehe [Supervisor](supervisor.md#relay)). Andere lokale Benutzer hält `ingress/` (`0750`) fern.
- **Grenzen:** Docker Desktop (macOS, Windows) reicht Unix-Sockets nicht in die VM. Für die Entwicklung gibt es dort das [Relay über TCP](supervisor.md#module-mit-oberfläche-relay-über-tcp) (`dev_relay_ports`): Der Kern lauscht dann je Modul auf `127.0.0.1:<h+1>` statt auf `core.sock`, der Port ist die Identität, Allowlist und Grenzen bleiben gleich; die Oberfläche erreicht er unter `http://127.0.0.1:<h>`. Das ist nur für die Entwicklung: Jeder lokale Prozess erreicht diese Ports. Module ohne `ingress` haben keinen Rückweg. Ein Modul, das vor dieser Version installiert wurde, bekommt ihn erst nach Entfernen und erneuter Installation.

## Einrichten von Hand in 6 Schritten

Ohne Oberfläche, etwa für ein Modul, das nicht der Supervisor betreibt. Die Befehle laufen auf dem Server als Eigentümer der Datenbank (`sudo -u vereinos`), wie `vos-core oidc-client`. Das Beispiel nutzt `public_url = https://verein.example` und das Modul `imkerei`.

1. **Modul für die Anmeldung registrieren.** Nur Module, die als OIDC-Client registriert sind und in `module.json` einen Eintrag `ingress` haben, bekommen eine Oberfläche. Dabei entsteht die Adresse des Moduls. Die Redirect-URI liegt auf dem Modul-Host, du gibst nur den Callback-Pfad an:

   ```sh
   sudo -u vereinos vos-core oidc-client set --manifest modules/imkerei/module.json \
     --redirect-uri /callback
   ```

   Der Kern speichert `https://imkerei-k7m2qx9a.verein.example/callback` und nennt den Modul-Host als `module_url`. Diesen Wert und `client_secret` bekommt das Modul.

2. **Upstream eintragen.** `--upstream` ist `http://<host>:<port>` (ohne Pfad, Query und Zugangsdaten) oder `unix:<absoluter Pfad>` zu einem Unix-Socket (höchstens 103 Byte; am Pfad muss der Socket selbst liegen, einem Symlink folgt der Kern nicht):

   ```sh
   sudo -u vereinos vos-core ingress set imkerei --upstream http://imkerei:3000
   ```

   Hat `vos-supervisor install` das Modul auf der Kommandozeile installiert, ist der Upstream der Socket seines Relays: `--upstream unix:/run/vereinos-supervisor/ingress/imkerei/http.sock` (die Ausgabe von `install` nennt den Pfad).

   Der Befehl nennt die Adresse im Browser und erinnert an den Neustart. Liegt keine Redirect-URI des Moduls auf seinem Modul-Host, nennt er den passenden `oidc-client set`-Befehl.

3. **DNS einrichten.** Jeder Modul-Host muss auf den Server zeigen. Nötig ist ein Wildcard-Eintrag `*.verein.example` (A bzw. AAAA, dieselbe Adresse wie `verein.example`), denn der Zufallsteil ändert sich bei jeder Neuinstallation. Einzelne Einträge gehen auch, dann muss nach jeder Neuinstallation ein neuer her. Lokal ist nichts zu tun: Browser lösen `*.localhost` von selbst auf, auch `imkerei-k7m2qx9a.verein.localhost`.

4. **Vorgelagerten Proxy einrichten.** Er muss auch die Modul-Hosts an den Kern weiterreichen und dabei den `Host`-Header **unverändert** lassen. Der Kern erkennt das Modul nur am `Host`, `X-Forwarded-Host` wertet er nicht aus.
   - Caddy (lässt `Host` von selbst unverändert):

     ```
     verein.example, *.verein.example {
         reverse_proxy 127.0.0.1:8300
     }
     ```

     Für `*.verein.example` braucht Caddy ein Zertifikat je Host oder ein Wildcard-Zertifikat, siehe [Zertifikate](#zertifikate).
   - nginx: `server_name verein.example *.verein.example;` und im `location`-Block `proxy_set_header Host $host;` (ohne diese Zeile schickt nginx den Host aus `proxy_pass`).

5. **Kern neu starten.** Änderungen über die Kommandozeile liest der Kern nur beim Start. Läuft er als systemd-Dienst: `sudo systemctl restart vos-core` (so heißt der Dienst im Debian-Paket, siehe [Installation](installation.md)). In der Entwicklung `vos-core` mit Strg+C beenden und wieder starten (`./scripts/go-run go run ./core/cmd/vos-core`).

6. **Testen.**
   - `sudo -u vereinos vos-core ingress list` zeigt je Modul die Adresse im Browser (Spalte `URL`).
   - Die Adresse aus der Spalte `URL` (etwa `https://imkerei-k7m2qx9a.verein.example`) im Browser öffnen: Die Oberfläche des Moduls erscheint.
   - Prüfen, ob der Proxy den Host richtig weitergibt: `curl -s -o /dev/null -w '%{http_code}\n' https://imkerei-k7m2qx9a.verein.example/vos/health` muss `404` ergeben (der Kern sperrt diesen Pfad am Modul-Host). `200` heißt: Die Anfrage kam beim Kern selbst an, der Proxy hat den `Host` umgeschrieben.

Nach `vos-core ingress remove imkerei` und einem Neustart antwortet der Modul-Host mit `404`, die Adresse bleibt aber reserviert: Ein späteres `ingress set` öffnet das Modul wieder unter demselben Modul-Host. `vos-core oidc-client remove` löscht Eintrag und Adresse. Wird das Modul danach wieder registriert, bekommt es eine neue Adresse.

## Fehlersuche

| Symptom | Ursache | Abhilfe |
| --- | --- | --- |
| Unter der Modul-Adresse erscheint die Startseite oder Anmeldung des Kerns | Der vorgelagerte Proxy schreibt `Host` um (etwa auf `127.0.0.1:8300`), der Kern hält die Anfrage für seine eigene | Proxy so einstellen, dass er `Host` unverändert lässt (nginx: `proxy_set_header Host $host;`), siehe Schritt 4 und den `curl`-Test in Schritt 6 |
| Wie oben, obwohl der Proxy `Host` durchreicht | Der Port im Browser passt nicht zu `public_url` (etwa `public_url` mit `:8300`, der Browser nutzt `443`) | `public_url` muss die Adresse sein, die Mitglieder im Browser sehen, siehe [Konfiguration](konfiguration.md#öffentliche-adresse) |
| „Seite nicht gefunden – Diese Adresse gehört zu keinem Modul“ | Kein Eintrag für dieses Modul, Tippfehler in der Adresse, oder `vos-core` wurde nach `ingress set` auf der Kommandozeile nicht neu gestartet | `vos-core ingress list` prüfen, dann den Kern neu starten (Schritt 5) |
| „Seite nicht gefunden“ unter `imkerei.verein.example` (ohne Zufallsteil) | Das ist die Adresse früherer Versionen. Sie führt zu keinem Modul, eine Weiterleitung gibt es nicht | Die Adresse aus `vos-core ingress list` (Spalte `URL`) verwenden und Lesezeichen anpassen |
| „Seite nicht gefunden“ nach Entfernen und Neuinstallation | Die neue Installation hat eine neue Adresse | Neue Adresse aus `vos-core ingress list` verwenden |
| Modul fehlt nach dem Update, im Log steht „has no address yet … Run `vos-core ingress set` again“ | Der Eintrag stammt aus der Zeit vor den Adressen mit Zufallsteil | `vos-core ingress set <id> --upstream …` wiederholen, danach `oidc-client set … --redirect-uri /callback` (der Befehl weist darauf hin) und den Kern neu starten |
| Der Browser findet den Server nicht | DNS-Eintrag für den Modul-Host fehlt | Wildcard-Eintrag anlegen (Schritt 3), mit `dig imkerei-k7m2qx9a.verein.example` prüfen |
| Zertifikatsfehler im Browser | Für den Modul-Host gibt es noch kein Zertifikat (beim Kern mit `"tls": "acme"` oder beim vorgelagerten Proxy) | Siehe [Zertifikate](#zertifikate) |
| `502` „Modul nicht erreichbar“ | Das Modul oder sein Relay läuft nicht, oder der Upstream ist falsch | `vos-supervisor list` zeigt, ob das Modul läuft (`docker compose … ps` auch `vos_relay`); Upstream mit `vos-core ingress list` prüfen. Über die Oberfläche: auf der Karte „Einrichten“ |
| `504` „Modul antwortet nicht“ | Das Modul braucht länger als 15 Sekunden für die Antwort | Logs des Moduls prüfen |
| Download oder Event-Stream bricht ab, im Log `ingress: request to a module ended early` mit `reason=idle` oder `max_duration` | 30 Sekunden (Event-Stream: 60) floss nichts, oder die Obergrenze von 10 Minuten (Event-Stream: 30) war erreicht | Modul schickt regelmäßig Daten bzw. Kommentarzeilen und teilt große Dateien in Stücke, siehe [Event-Streams](#event-streams) |
| `503` mit `Retry-After: 5` bei einem Event-Stream, im Log `ingress: request to a module refused` mit `reason=stream_limit` | Zu viele offene Streams (256 je Modul, 1024 insgesamt) | Prüfen, ob das Modul Streams offen lässt; der Browser versucht es selbst wieder. Die Zeile erscheint höchstens alle 10 Sekunden je Modul und Grund; `refused=<n>` zählt die Abweisungen seit der letzten |
| `503` „Modul ausgelastet“, im Log `ingress: request to a module refused` mit `reason=active_limit` | Zu viele gleichzeitig laufende Anfragen (512 je Modul, 2048 insgesamt) | Prüfen, ob das Modul Anfragen lange offen hält oder ob jemand den Server mit vielen langsamen Anfragen belastet (ein großes `refused=<n>` spricht dafür); die Seite nach ein paar Sekunden neu laden |
| `503` „Modul gestört“ | Nach 5 Fehlern in Folge fragt der Kern das Modul 30 Sekunden lang nicht (siehe [Störungen](#zeitlimits-und-störungen)) | Ursache wie bei `502`/`504` beheben; im Log des Kerns stehen `ingress: request to a module failed` und der Zustand `open` |
| Anmeldung am Modul scheitert mit „redirect_uri“ | Die Redirect-URI aus Schritt 1 liegt nicht auf dem Modul-Host | `oidc-client set … --redirect-uri /callback` wiederholen und dem Modul das neue `client_secret` geben |
| `oidc-client set` endet mit Exit-Code 2 und „the module opens under …“ | Die Redirect-URI liegt auf einer anderen Subdomain des Kern-Hosts, etwa der alten Adresse `imkerei.verein.example` | Nur den Pfad angeben: `--redirect-uri /callback` |
| `ingress set` endet mit Exit-Code 2 und „not registered for sign-in“ | Schritt 1 fehlt | Erst `vos-core oidc-client set`, die Meldung nennt den Befehl |

## Zertifikate

Ein Wildcard-Zertifikat ist nicht nötig, jeder Host bekommt sein eigenes.

- **Mit `"tls": "acme"`** holt der Kern die Zertifikate selbst bei Let's Encrypt, für den Kern-Host und jeden Modul-Host (siehe [TLS mit ACME](tls.md)). Einen vorgelagerten Proxy braucht es dann nicht, Schritt 4 entfällt. Der Kern liest die Hosts alle 5 Minuten neu aus der Datenbank. Nach `ingress set` liegt das Zertifikat des neuen Modul-Hosts deshalb meist schon bereit, bevor der Kern neu startet. Nach `remove` und dem nächsten Abgleich liefert er es nicht mehr aus und löscht es. `sudo -u vereinos vos-core tls status` zeigt den Stand je Host.
- **Mit `"tls": "off"`** hinter einem eigenen Proxy braucht dieser für jeden Modul-Host ein Zertifikat, etwa über die automatische Zertifikatsverwaltung von Caddy oder ein Wildcard-Zertifikat.

Welche Hosts das sind, zeigt `vos-core ingress list` in der Spalte `URL`, dazu kommt der Kern-Host. Die Liste zeigt den gespeicherten Stand sofort nach `set` oder `remove`. Nach `set` und `remove` auf der Kommandozeile leitet der laufende Kern ein Modul aber erst nach dem nächsten Neustart weiter bzw. nicht mehr weiter; ein Zertifikat kann also schon vor dem Neustart bereitliegen. Über die Oberfläche wirkt beides sofort.

## Grenzen

- **Ein Neustart ist nötig** nach `ingress set` und `ingress remove` auf der Kommandozeile. Installieren und Entfernen über die Oberfläche lädt den Ingress ohne Neustart neu.
- **Keine IP-Adresse:** Mit `public_url` auf eine IP-Adresse gibt es keine Subdomains und damit keine Modul-Oberflächen. Der Kern lehnt eine IP-Adresse dort ohnehin ab. Abhilfe: einen Hostnamen verwenden (siehe [Konfiguration](konfiguration.md#öffentliche-adresse)).
- **Kein Pfad-Modus:** `https://verein.example/m/imkerei/` gibt es nicht, jedes Modul braucht seinen Modul-Host.
- **Keine WebSockets:** Anfragen mit `Connection: Upgrade` ergeben `501`.
- **Kein Login vor dem Modul:** Jede Seite eines Moduls ist von außen erreichbar. Die Module prüfen selbst über OIDC, wer angemeldet ist.
- **Größe:** Eine Anfrage an ein Modul darf höchstens 10 MiB groß sein (10.485.760 Byte, etwa 10 Megabyte, zum Beispiel ein Datei-Upload), sonst `413`.
- **Dauer:** Eine Anfrage endet nach 30 Sekunden ohne Fortschritt, spätestens nach 10 Minuten; Event-Streams nach 60 Sekunden ohne Fortschritt, spätestens nach 30 Minuten (siehe [Zeitlimits](#zeitlimits-und-störungen)).
- **Gleichzeitig:** höchstens 512 laufende Anfragen je Modul und 2048 insgesamt, Event-Streams eingeschlossen (siehe [Zeitlimits](#zeitlimits-und-störungen)).

## Kommandozeile

```sh
sudo -u vereinos vos-core ingress set imkerei --upstream http://imkerei:3000
sudo -u vereinos vos-core ingress set imkerei --upstream unix:/run/vereinos/ingress/imkerei.sock
sudo -u vereinos vos-core ingress list            # ID, Adresse im Browser, Upstream, letzte Änderung
sudo -u vereinos vos-core ingress remove imkerei
```

- Alle drei Befehle laufen als Eigentümer der Datenbank (`vereinos`), sonst Exit-Code 2 mit dem passenden `sudo -u`-Befehl.
- **Modul-ID:** 2–32 Zeichen, Kleinbuchstaben, Ziffern und `-`, beginnt mit einem Buchstaben, endet nicht auf `-` (sonst ist sie kein gültiger Teil eines Hostnamens). `core` ist reserviert.
- `set` legt den Eintrag an oder ersetzt ihn. Ohne Argumente oder mit `--help` zeigt der Befehl Aufruf und Beispiel.
- `set` legt die Adresse an, falls das Modul noch keine hat (Einträge aus der Zeit vor den Adressen mit Zufallsteil).
- `set` und `remove` schreiben ins Prüfprotokoll: `ingress.set` (Detail `host`: die Adresse, etwa `imkerei-k7m2qx9a`) bzw. `ingress.remove`, Akteur `system/cli`, Ziel `module/<id>`, ohne den Upstream. Sie brauchen dafür die vorhandene `core.key`, `list` nicht.
- Wie der Upstream im Betrieb entsteht, regelt ein späterer Ausbau des Supervisors.
- Exit-Codes: `0` Erfolg, `1` Datenbankfehler, `2` falscher Aufruf, Modul nicht als OIDC-Client registriert, Manifest ohne `ingress`, ungültiger Upstream, ungültige Modul-ID, `public_url` mit IP-Adresse, kein Eintrag bei `remove`, fehlende `core.key` oder falscher Benutzer.

## Hintergrund: Warum eine Subdomain

- **Gleiche Site:** `verein.example` und `imkerei-k7m2qx9a.verein.example` gehören zur selben registrierbaren Domain („Site“). Beim Sprung vom Modul zu `/oidc/authorize` schickt der Browser das Sitzungs-Cookie des Kerns (`SameSite=Strict`) mit. Die Anmeldung am Modul klappt ohne zweite Anmeldung, auch mit `prompt=none` (siehe [Anmeldung an Modulen](module-anmeldung.md)). Mit `public_url` `http://verein.localhost:8300` gilt das ebenso: `imkerei-k7m2qx9a.verein.localhost` gehört zur selben Site wie `verein.localhost`, die obere Leiste im Modul zeigt Konto und App-Raster. Mit `http://localhost:8300` dagegen ist jeder `*.localhost`-Host eine eigene Site (siehe [Site und Sitzungs-Cookie](konfiguration.md#site-und-sitzungs-cookie)); dort springt die Anmeldeseite des Kerns mit bestehender Sitzung selbst zu `/oidc/authorize` zurück, die Anmeldung am Modul klappt also auch lokal (siehe [Anmeldung an Modulen](module-anmeldung.md#sitzungs-cookie-und-gleiche-site)).
- **Andere Origin:** Eine Origin ist Schema, Host und Port. Weil der Modul-Host eine andere Origin ist, kommt JavaScript des Moduls nicht an Sitzung, Web Storage und Seiten des Kerns.
  - Das Sitzungs-Cookie ist host-only (`__Host-vos_session`: `Path=/`, kein `Domain`, auch unter `http://localhost` und `http://<name>.localhost`). Eine Subdomain sieht es nicht und kann es nicht überschreiben.
  - Schreibende Anfragen an die Kern-API mit fremdem `Origin` lehnt der Kern ab (CSRF-Prüfung), lesende verhindert der Browser (kein CORS).
- **Module untereinander:** Jedes Modul hat seine eigene Origin, Seiten und Web Storage eines anderen Moduls erreicht es nicht. Bei Cookies sind Module aber nicht vollständig getrennt, siehe [Restrisiko](#restrisiko).

## Warum ein Zufallsteil

Browser speichern Cookies, Web Storage, IndexedDB und Service Worker je Origin. Hieße der Modul-Host nur `<id>.<kern-host>`, erbte ein Modul, das nach dem Entfernen eines anderen mit derselben ID installiert wird, dessen Browserdaten: alte Sitzungs-Cookies, zwischengespeicherte Daten, einen Service Worker, der Anfragen abfängt. Mit dem Zufallsteil hat jede Installation eine eigene Origin. Die alte Origin bleibt im Browser liegen, wird aber nie wieder aufgerufen.

- **Kein Geheimnis:** Die Adresse steht im DNS, in den öffentlichen Logs der Zertifikate (Certificate Transparency) und in Lesezeichen. Sie trennt Browserdaten zwischen Installationen, sie schützt nicht den Zugang. Wer die Oberfläche nutzen darf, prüft das Modul über OIDC.
- **Nicht vorhersagbar:** Der Zufallsteil kommt aus dem Kryptozufall des Betriebssystems, etwa 39 Bit. So kann niemand eine künftige Adresse im Voraus erraten und etwa ein Zertifikat oder einen DNS-Eintrag dafür vorbereiten.
- **Stabil je Installation:** Die Adresse bleibt, solange das Modul registriert ist, auch über Updates, Neustarts und `ingress remove` hinweg. Lesezeichen und Redirect-URIs bleiben gültig.

## Für Entwickler: Was der Proxy tut

### Zuordnung

- `<adresse>.<kern-host>` mit Eintrag geht an das Modul. Groß- und Kleinschreibung zählen nicht, ein Punkt am Ende auch nicht. Der Port muss der von `public_url` sein (fehlt er im `Host`, gilt der Standard-Port des Schemas).
- Jede andere Subdomain des Kern-Hosts (unbekanntes Modul, `<id>.<kern-host>` ohne Zufallsteil, falscher Zufallsteil, `a.imkerei-k7m2qx9a.verein.example`) bekommt `404` mit einer schlichten Seite, nie die Oberfläche des Kerns.
- Ein Eintrag ohne Adresse (aus der Zeit vor Migration `0016`) wird nicht ausgeliefert. Der Kern warnt beim Start mit der Modul-ID und „Run `vos-core ingress set` again“.
- Alle anderen Hosts, auch der Kern-Host selbst, gehen unverändert an den Kern.
- `GET /` am Modul-Host leitet mit `302` auf `ingress.path` aus dem Manifest weiter, wenn dieser nicht `/` ist. `ingress.path` muss mit genau einem `/` beginnen (nicht `//` oder `/\`, das wäre eine Weiterleitung auf einen fremden Host) und darf keine Steuerzeichen enthalten.
- Pfade gehen ohne Präfix weiter. Vorher bereinigt der Proxy sie (`.`, `..`, doppelte `/`, `\` als `/`). Das Modul bekommt genau den Pfad, den der Proxy geprüft hat.

### Anfrage an das Modul

- **Pflicht-Endpunkte gesperrt:** `/vos` und `/vos/*` jedes Moduls sind nur für den Kern da. Von außen antwortet der Proxy darauf mit `404` und fragt das Modul nicht. Er prüft dabei so, wie ein großzügiger Server den Pfad lesen könnte: nochmals bis zu dreimal dekodiert (gegen doppelte Kodierung wie `%252e`), `\` als `/`, Pfad-Parameter (`;…`) je Segment abgeschnitten (wie bei Servlet-Servern, `/vos;x/export`), Punkte und Leerraum am Ende eines Segments entfernt (`/vos./export`, `/vos%20/export`), Groß- und Kleinschreibung egal.
- **Steuerzeichen:** Pfade mit Steuerzeichen (`%00`–`%1F`, `%7F`), auch mehrfach kodiert (`%2500`), weist der Proxy mit `400` ab.
- `Host` bleibt der Modul-Host, etwa `imkerei-k7m2qx9a.verein.example`.
- `X-Forwarded-For` mit der Adresse des Browsers (so wie der Kern sie bestimmt, siehe [Reverse-Proxy](konfiguration.md#reverse-proxy)), `X-Forwarded-Proto` aus `public_url` und `X-Forwarded-Host` (der Modul-Host). Mitgeschickte `Forwarded`, `X-Forwarded-*` und `X-Real-IP` verwirft der Proxy vorher.
- Keine Angaben zur Person: Wer angemeldet ist, erfährt das Modul nur über OIDC.
- **Cookies:** Der Proxy entfernt nur Cookies im Namensraum des Kerns, also Namen, die ohne Rücksicht auf Groß- und Kleinschreibung mit `vos_`, `__Host-vos_` oder `__Secure-vos_` beginnen, falls ein Browser sie doch mitschickt. Alle anderen Cookies, auch `__Host-` und `__Secure-`, bekommt das Modul. Bleibt nichts übrig, fehlt der `Cookie`-Header ganz.
- Höchstens 10 MiB Anfrage-Body, sonst `413`. `Connection: Upgrade` ergibt `501`.

### Antwort an den Browser

- **Cookies des Moduls:** Namen im Namensraum des Kerns (`vos_`, `__Host-vos_`, `__Secure-vos_`, ohne Rücksicht auf Groß- und Kleinschreibung) verwirft der Proxy. Bei allen anderen fällt `Domain` weg: Sie gelten nur für den Modul-Host, ein Modul kann über `Set-Cookie` also keine Cookies auf `verein.example` setzen. `Path` bleibt, wie das Modul ihn setzt.
- **Immer gesetzt:** `X-Content-Type-Options: nosniff` und `X-Frame-Options: DENY`.
- **Standard, wenn das Modul nichts setzt:** `Content-Security-Policy: default-src 'self'; script-src 'self' <kern-origin>; connect-src 'self' <kern-origin>; frame-ancestors 'none'` (die CSP legt fest, woher eine Seite Skripte und andere Inhalte laden darf) und `Referrer-Policy: no-referrer`. `<kern-origin>` ist Schema, Host und Port von `public_url`, z. B. `https://verein.example`: So darf die Seite die gemeinsame obere Leiste `<kern>/sdk/topbar.v1.js` laden, die ihre Daten von `<kern>/api/v1/topbar` holt (siehe [sdk/topbar.md](../sdk/topbar.md)), und das Modul-Menü `<kern>/sdk/nav.v1.js` ([sdk/nav.md](../sdk/nav.md)). Ein Modul mit eigener CSP muss Skript und Abruf vom Kern selbst erlauben.
- **Obergrenze:** Auf jede Antwort eines Moduls setzt der Proxy eine zweite `Content-Security-Policy`, siehe [CSP der Modul-Seiten](#csp-der-modul-seiten).
- **Keine Zwischenantworten:** `1xx`-Antworten des Moduls (etwa `103 Early Hints` mit `Link: …; rel=preload`) gibt der Proxy nicht weiter. Ihre Header kämen sonst ohne Obergrenze beim Browser an.
- **Keine Berichte nach außen:** `Content-Security-Policy-Report-Only`, `Report-To`, `Reporting-Endpoints` und `NEL` verwirft der Proxy, aus der CSP des Moduls streicht er `report-uri` und `report-to`.
- **Verworfen** werden `Clear-Site-Data` (mit `"cookies"` würde es die Cookies der ganzen Site löschen, also auch die Sitzung des Kerns) und `Strict-Transport-Security` (das gehört dem Betreiber).
- Die Sicherheits-Header der Kern-Oberfläche landen nicht auf Antworten des Moduls.

### CSP der Modul-Seiten

Ein Modul darf seine eigene CSP schicken, aber nicht lockerer, als der Kern es zulässt. Dafür hängt der Proxy an jede Antwort eines Moduls eine zweite `Content-Security-Policy` an, die Obergrenze. Der Browser erzwingt beide: Was eine der beiden verbietet, ist verboten. Die CSP des Moduls bleibt stehen (bis auf `report-uri` und `report-to`) und kann nur weiter einschränken. Eine Ausnahme sind Seiten, die ein Service Worker selbst baut; Service Worker erlaubt der Kern deshalb nur Modulen mit der wirksamen [Fähigkeit](modul-faehigkeiten.md) `offline` (siehe [Service Worker](#service-worker)). Schickt das Modul keine CSP, kommt zusätzlich der [Standard](#antwort-an-den-browser) dazu.

```
default-src 'self'; script-src 'self' <kern> <wasm>; style-src 'self' 'unsafe-inline';
img-src 'self' data: blob: <ziele>; media-src 'self' data: blob:; font-src 'self' data:;
connect-src 'self' <kern> <ziele>; worker-src 'self'; frame-src 'self' blob:; manifest-src 'self';
object-src 'none'; base-uri 'self'; form-action 'self' <kern>; frame-ancestors 'none'
```

- `<kern>` ist die Origin von `public_url`.
- `worker-src 'self'` gilt für alle Module: Web Worker (Dedicated und Shared Worker) von der eigenen Adresse des Moduls sind erlaubt, etwa für einen PDF-Betrachter. Ein Worker, der über http(s) geladen wird, bekommt seine Richtlinie aus den Headern der Antwort auf sein Skript, und auch diese Antwort trägt die Obergrenze. Nur Worker aus `blob:`-, `data:`- oder `about:`-Adressen erben die Richtlinie der Seite, und genau die sperrt `worker-src 'self'`. Weil `worker-src` ausdrücklich gesetzt ist, zählen `child-src`, `script-src` und `default-src` für Worker nicht; `blob:` in `img-src`, `media-src` und `frame-src` wirkt nicht auf Worker. Schreibt ein Modul `worker-src blob:` in seine eigene CSP, hilft ihm das nicht, weil beide Richtlinien gelten. Fremde Skripte kann ein Worker mit `importScripts` oder `import` nicht laden (`script-src`). Service Worker regelt der Kern getrennt auf dem Server (siehe [Service Worker](#service-worker)).
- `<wasm>` ist `'wasm-unsafe-eval'`, aber nur für ein Modul mit der wirksamen Fähigkeit `wasm` (angefordert im Manifest und von der Verwaltung erlaubt, [Fähigkeiten](modul-faehigkeiten.md)); sonst steht dort nichts, und WebAssembly lässt sich weder in der Seite noch in einem Worker übersetzen (Tests `TestCeilingCSPWasm`, `TestWasmCeiling`; im Browser „Selbsttest: Fähigkeit wasm“ und „Selbsttest: Web Worker“). Dann steht `'wasm-unsafe-eval'` auch in der Standard-CSP. `'unsafe-eval'` gibt es nie. Ein Modul mit eigener CSP muss `'wasm-unsafe-eval'` auch selbst erlauben, weil beide Richtlinien gelten. Ohne `wasm` zeigt ein Betrachter wie PDF.js etwa JPEG-2000-Bilder in PDFs nicht an (sein Ersatz ohne WebAssembly käme als `blob:`-Skript und ist ebenso gesperrt); Text und andere Bilder gehen.
- `<ziele>` sind die **Browser-Ziele** aus `browser_origins` im Manifest, dem die Verwaltung zugestimmt hat (Installation oder Update). Ohne das Feld steht dort nichts: Bilder und Anfragen gehen dann nur an das Modul selbst und an den Kern. Die Imkerei nennt `https://tile.openstreetmap.org` (Kartenkacheln) und `https://nominatim.openstreetmap.org` (Adresssuche). Ein Betreiber, der der Imkerei einen anderen Kachel-Server (`IMKEREI_MAP_TILES`) oder einen anderen Geocoder (`IMKEREI_GEOCODER`) gibt, braucht dafür eine Modulversion mit diesem Ziel; sonst bleibt die Karte leer oder die Adresssuche scheitert.
- Eingebettete Stile sind erlaubt, weil alles, was CSS nachlädt, über `img-src` und `font-src` läuft. So bleiben die Stile der Druckseiten gültig, die ein Modul über ihren Hash erlaubt.
- `blob:` in `frame-src` und `img-src` braucht das Druckfenster.

**Was die Obergrenze nicht verhindert.** Sie sperrt das stille Absenden im Hintergrund, nicht eine absichtlich böse Seite:

- Navigation der ganzen Seite oder `window.open` zu einer fremden Adresse mit Daten in der URL (`navigate-to` gibt es in keinem Browser).
- DNS-Vorabauflösung (`dns-prefetch`, `preconnect`) mit Daten im Hostnamen.
- WebRTC zu fremden STUN- oder TURN-Servern (die Anweisung `webrtc` unterstützen die Browser nicht).
- Daten, die eine Person selbst kopiert oder herunterlädt.
- Missbrauch der Kern-APIs im Rahmen der Rechte, die das Modul hat.
- Bei Modulen mit wirksamem `offline`: Antworten, die ihr eigener Service Worker baut (siehe unten).

#### Service Worker

Ein Service Worker beantwortet Seitenaufrufe seines Moduls mit Antworten, die er selbst baut (`respondWith(new Response(…))`). Diese tragen weder die CSP des Moduls noch die Obergrenze; ein Modul mit Service Worker kann die Obergrenze damit umgehen. Seitenaufrufe abfangen kann nur ein Service Worker: Dedicated und Shared Worker haben kein `fetch`-Ereignis für Seiten. Deshalb gilt (Entscheidungen des Maintainers vom 2026-12-17 und 2026-12-21):

- **Service Worker nur mit der wirksamen Fähigkeit `offline`.** Wirksam ist sie, wenn das gespeicherte Manifest sie anfordert und die Verwaltung sie für den Herausgeber des Moduls erlaubt hat ([Fähigkeiten](modul-faehigkeiten.md)); die Liste fester Kennungen (`workerModules`) gibt es nicht mehr. Das setzt allein der Kern auf dem Server durch, nicht die CSP (sie erlaubt mit `worker-src 'self'` auch Web Worker). Jede Registrierung, ob aus der Seite oder aus einem Worker (Firefox und Safari kennen `navigator.serviceWorker` auch in Workern), holt das Skript des Service Workers mit dem Header `Service-Worker: script`, Browser mit Fetch-Metadaten zusätzlich mit `Sec-Fetch-Dest: serviceworker` (Test `TestIsServiceWorkerScript`). Trägt eine Anfrage an ein Modul ohne wirksames `offline` einen der beiden (Wert ohne Rücksicht auf Groß- und Kleinschreibung), antwortet der Proxy selbst, ohne das Modul zu fragen und noch vor Lastgrenze und Störungsschalter: mit einem kleinen Skript (`default-src 'none'`, ohne `fetch`-Handler), das die Caches der Modul-Subdomain leert und den Worker abmeldet (Tests `TestServiceWorkers`, `TestWorkerScriptCSP`; im Browser „Selbsttest: kein Service Worker“). Die Registrierung gelingt also kurz, dann meldet sich der Worker selbst ab; die Seite bekommt nie einen Controller. Ein Modul, das die Cache API nutzt, verliert dabei seine Caches. Das gilt auch für einen Worker, der registriert wurde, als `offline` noch wirksam war: Er meldet sich beim nächsten Update-Abruf ab, der den Kern erreicht („Selbsttest: Cache-Angriff beim Widerruf“). Bei einem Worker aus der Zeit vor dem Update des Kerns kann das dauern, siehe „Grenze beim Update“.
- **Cache-Lücke geschlossen, für Skripte, die dieser Kern ausgeliefert hat.** Ohne Abhilfe könnte eine Seite das Skript erst als gewöhnliches Skript laden (es landet im HTTP-Cache) und dann als Service Worker registrieren; der Browser nähme die Kopie aus dem Cache, ohne den Server zu fragen. Gemessen mit Chromium im Browsercheck: Eine neue Registrierung fragt immer den Server („Selbsttest: Cache-Angriff“ ist auch ohne Abhilfe grün). Die Lücke ist der Widerruf: Hat ein Modul einen Worker registriert, solange `offline` wirksam war, und wird `offline` dann ausgeschaltet, nimmt Chromium beim Update-Abruf binnen 24 Stunden mit `updateViaCache: 'all'` die Kopie aus dem HTTP-Cache, und der Worker bleibt („Selbsttest: Cache-Angriff ohne Abhilfe (Gegenprobe)“, ein Testmodul ohne `Vary`, muss den Worker behalten, und tut es). Abhilfe: Jede Antwort eines Moduls bekommt `Vary: Service-Worker`, angehängt an ein vorhandenes `Vary`, nie ersetzt, bei jedem Status (Test `TestVaryServiceWorker`: 200, 206, 304, 404, 502 und Fehlerantworten des Proxys). Der Browser sucht für die Anfrage mit `Service-Worker: script` dann keine Kopie aus einer Anfrage ohne diesen Header, fragt den Server und bekommt das Abmelde-Skript („Selbsttest: Cache-Angriff beim Widerruf“). Das Skript eines Service Workers eines Moduls mit wirksamem `offline` bekommt zusätzlich `Cache-Control: no-store`, damit nach dem Ausschalten keine alte Kopie zurückbleibt (Test `TestVaryServiceWorker`). Die Spec verlangte `Vary` nur für Module ohne wirksames `offline`; der Kern setzt es auf jede Antwort, weil sonst gerade die Antworten aus der Zeit vor dem Widerruf ohne `Vary` im Cache lägen.
- **Grenze beim Update: ein alter Worker kann nach dem Update noch rund einen Tag weiterlaufen.** Der Proxy meldet einen vorhandenen Service Worker nicht schon mit dem Update des Kerns ab, sondern erst, wenn der Browser das Skript wieder beim Kern abholt. Hat ein fremdes Modul seinen Worker unter einem Kern ohne `Vary: Service-Worker` angemeldet (v2026.12.5 oder älter) oder liegt dessen Skript noch von einem solchen Kern im HTTP-Cache, läuft der Worker nach dem Update weiter, solange der Browser diese alte Kopie nimmt. Nach spätestens 24 Stunden holt der Browser das Skript beim nächsten Öffnen des Moduls wieder beim Kern; diese erste Seite kann noch der alte Worker beantworten. Bis dahin kann er Seiten seines eigenen Moduls ohne die Obergrenze beantworten; andere Module und der Kern haben eigene Adressen, deren Seiten er nicht abfangen kann. Gemessen ist in Chromium nur, dass der Worker über den Wechsel aktiv bleibt (beim Öffnen von Seiten, bei `registration.update()` und nach einem Neustart des Browsers). Die 24 Stunden und der Ablauf beim nächsten Öffnen sind aus dem Browser-Standard abgeleitet, nicht gemessen: Nach dieser Frist umgeht der Update-Abruf den HTTP-Cache und bekommt das Abmelde-Skript. **Abhilfe:** im Browser die Websitedaten der Moduladresse löschen, auf jedem Gerät, das das Modul geöffnet hat. Damit gehen auch Eingaben verloren, die das Modul dort offline gespeichert und noch nicht gesendet hat.
- **Web Worker sind erlaubt.** Dedicated und Shared Worker von der eigenen Adresse tragen die Obergrenze aus der Antwort auf ihr Skript (siehe [CSP der Modul-Seiten](#csp-der-modul-seiten); „Selbsttest: Web Worker“). Shared Worker lassen sich in der CSP nicht getrennt sperren. Sie sind an die Origin der Installation gebunden (Zufallsteil im Host), fangen keine Seitenaufrufe ab und leben nur, solange ein Tab offen ist; gegenüber einem Dedicated Worker gewinnt ein Angreifer damit nichts.
- **Die vier Module des Projekts** `beitraege`, `finanzen`, `imkerei` und `spenden` fordern `offline` ab Version 2026.12.1 im Manifest an. Für ihre älteren Versionen (Vertrag 1) gilt `offline` als angefordert (`legacyOffline` in `core/internal/capability`), aber erlaubt ist es nur mit einer Erlaubnis wie bei jedem anderen Modul. Diese Erlaubnis erteilt der Kern selbst einmal ([Übernahme](modul-faehigkeiten.md#übernahme)), und nur, wenn das Modul aus dem Katalog des Projekts stammt (Herausgeber `vereinos` und ein vom Projekt veröffentlichter Image-Digest). Wer ein Modul mit einer dieser Kennungen von Hand installiert, bekommt den Offline-Betrieb nicht mehr geschenkt (Test `TestLoadCapabilities`).
- **Übergangsschutz.** Antwortet der Supervisor beim ersten Start eines Kerns mit der Übernahme nicht, behalten die vier Kennungen ihren Service Worker höchstens 24 Stunden lang wie unter 2026.12.6; danach gilt die sichere Voreinstellung ([Übergangsschutz](modul-faehigkeiten.md#übergangsschutz), Test `TestLoadCapabilities`).

Was der Container eines Moduls selbst ins Netz schicken darf, regelt nicht die CSP, sondern `egress`: Mit `"egress": true` erreicht das Modul das Internet und auch das eigene Netz des Servers (etwa den Router oder andere Geräte im Vereinsnetz). Ziele dafür gibt es noch nicht.

### Empfehlung für Module: `__Host-`-Cookies

Module sollten ihre Cookies, vor allem das Sitzungs-Cookie, mit dem Präfix `__Host-` setzen (`__Host-session=…; Path=/; Secure`, ohne `Domain`). Der Browser nimmt ein `__Host-`-Cookie nur vom eigenen Host an, nie von einer anderen Subdomain. So kann kein anderes Modul es vorgeben oder überschreiben (siehe [Restrisiko](#restrisiko)). Unter `http://localhost` gibt es kein `__Host-` (es braucht HTTPS), dort reicht in der Entwicklung ein Name ohne Präfix.

### Zeitlimits und Störungen

- Verbindungsaufbau höchstens 2 Sekunden, Antwort-Header nach höchstens 15 Sekunden. Leerlauf-Verbindungen zum Modul bleiben höchstens 90 Sekunden offen, je Modul höchstens 8. Insgesamt hat der Kern zu einem Modul höchstens 512 Verbindungen offen.
- **Leerlauf statt Gesamtzeit** (wie `client_body_timeout`, `send_timeout` und `proxy_read_timeout` bei nginx): Der Proxy bricht eine Anfrage ab, wenn 30 Sekunden lang kein Byte fließt, weder Body vom Browser noch Antwort vom Modul. Solange Daten fließen, läuft sie weiter, höchstens aber 10 Minuten (harte Obergrenze; für 10 MiB reichen etwa 140 kbit/s). So schaffen auch langsame Leitungen große Downloads und Uploads in Stücken.
- Nur Fortschritt verlängert die Frist, nie die bloße Verbindung. Die Fristen der Verbindung zum Browser (`ReadTimeout`/`WriteTimeout` des Kerns, 30 Sekunden) rücken mit jedem Fortschritt nach, höchstens bis zur harten Obergrenze. Für die Seiten des Kerns selbst bleibt es bei 30 Sekunden.
- **Gleichzeitige Anfragen:** Höchstens 512 Anfragen je Modul und 2048 insgesamt laufen zugleich, Event-Streams eingeschlossen (gezählt nur im Arbeitsspeicher). Jede hält im Kern etwa 50 KiB und zwei Verbindungen, insgesamt also höchstens etwa 100 MiB; so kann niemand mit vielen langsamen Anfragen den Kern oder ein Modul füllen. Darüber antwortet der Proxy sofort mit `503` „Modul ausgelastet“ und `Retry-After: 5`, ohne das Modul zu fragen. Das zählt nicht als Fehler des Moduls. Endet eine Anfrage, ist ihr Platz sofort wieder frei.
- Ist das Modul nicht erreichbar, antwortet der Proxy mit `502`; schickt es keine Antwort-Header, nach 15 Sekunden mit `504`.
- Schickt der Browser den Body nicht weiter (etwa Slowloris, ein Angriff mit absichtlich langsamen Anfragen), endet die Anfrage nach 30 Sekunden mit `408` und geschlossener Verbindung. Liest der Browser die Antwort nicht, endet sie nach 30 Sekunden ohne Fortschritt.
- **Circuit-Breaker je Modul** (eine Sicherung, die ein gestörtes Modul eine Weile nicht mehr fragt; nur im Arbeitsspeicher):
  - Verbindungsfehler, Zeitüberschreitungen vor den Antwort-Headern und die Statuscodes `502`, `503` und `504` des Moduls zählen als Fehler.
  - Nicht als Fehler zählen Abbrüche wegen Leerlauf oder Obergrenze, nachdem das Modul seine Header geschickt hat, ein Browser, der seinen Body nicht schickt, ein zu großer Body, abgewiesene Event-Streams und Anfragen über der Grenze gleichzeitiger Anfragen: Dann liegt es am Browser oder an der Leitung, nicht am Modul.
  - Nach 5 Fehlern in Folge antwortet der Proxy 30 Sekunden lang sofort mit `503` und `Retry-After: 30`, ohne das Modul zu fragen.
  - Danach lässt er eine einzelne Anfrage als Probe durch. Gelingt sie, ist alles wieder normal, sonst folgen weitere 30 Sekunden.
- Jedes Modul hat seine eigenen Verbindungen. Ein hängendes Modul bremst weder andere Module noch den Kern.
- Ins Log kommen nur Modul-ID, Statuscode, Zustand des Breakers (`open`, `half-open`, `closed`) und der Grund eines Abbruchs (`idle`, `max_duration`, `stream_limit`, `active_limit`, `retired`, `shutdown`), nie Pfade, Querys, Cookies oder Adressen.
- **Abweisungen gedrosselt:** `ingress: request to a module refused` (`stream_limit`, `active_limit`) erscheint höchstens einmal alle 10 Sekunden je Modul und Grund, die erste Abweisung sofort. Die 10 Sekunden misst der Kern mit der monotonen Uhr; stellt jemand die Systemuhr zurück (etwa ein NTP-Sprung), bleiben die Zeilen deshalb nicht länger aus. `refused=<n>` nennt die Abweisungen seit der letzten Zeile, die aktuelle eingeschlossen. So kann niemand mit vielen Anfragen das Journal fluten, dessen Ratenlimit sonst alle Logs des Kerns verwirft. Bekommt ein Modul einen neuen Eintrag im Proxy (etwa mit anderem Upstream oder Pfad) oder startet der Kern neu, beginnt die Zählung von vorn; noch nicht ausgegebene Abweisungen fallen dann weg.

### Event-Streams

Antworten mit `Content-Type: text/event-stream` (Server-Sent Events, etwa für neue Chat-Nachrichten) reicht der Proxy ohne Puffern sofort an den Browser weiter. Ab den Antwort-Headern gelten für sie andere Grenzen:

- **Leerlauf 60 Sekunden** statt 30, **höchstens 30 Minuten** statt 10 (gezählt ab dem Eingang der Anfrage).
- **Höchstens 256 offene Streams je Modul und 1024 insgesamt** (gezählt nur im Arbeitsspeicher). Ist die Grenze erreicht, antwortet der Proxy mit `503` und `Retry-After: 5`, ohne Fehlerseite; das zählt nicht als Fehler des Moduls. Endet ein Stream, ist sein Platz sofort wieder frei. Die Grenzen gelten nicht je Browser oder Sitzung: Ein einzelner Client kann alle Plätze eines Moduls belegen (siehe [Restrisiko](#restrisiko)).
- **Ende:** Wird ein Modul entfernt oder neu eingetragen (Neuladen über die Oberfläche), beendet der Kern seine laufenden Anfragen samt Streams. Beim Herunterfahren beendet er alle Streams, damit er nicht auf sie wartet. Ein `EventSource` im Browser verbindet sich danach von selbst neu.

**Empfehlung für Module:**

- Höchstens alle 30 Sekunden etwas schicken, notfalls eine Kommentarzeile (`:` und Zeilenende). Das hält auch Proxys und Router dazwischen wach.
- Einen Stream nur nach der Anmeldung öffnen, sonst `401` oder `403` antworten. So belegt niemand ohne Konto die Plätze der Streams.
- Den Stream nach höchstens 25 Minuten selbst beenden; der Browser verbindet sich neu (bei `EventSource` von selbst, mit `retry:` steuerbar).
- Große Dateien in Stücken von höchstens 4 MiB hoch- und herunterladen, wie der Chat. Der Body einer Anfrage darf ohnehin höchstens 10 MiB groß sein.

### Fehlerseiten

- Deutsch und Englisch, ohne Skripte. Die CSP ist `default-src 'none'`, erlaubt ist nur das eine eingebettete Stylesheet über seinen Hash (Links mit 48 px Zielgröße, Farben vom Browser über `color-scheme: light dark`).
- Der Link führt zur Startseite des Kerns (`public_url`), nicht zu `/` des Modul-Hosts.
- Die 404-Seite eines unbekannten Modul-Hosts nennt der Administration `vos-core ingress list` und den Neustart.
- **Bewusste Ausnahme von „jeder Text über i18n der Oberfläche“:** Die Texte kommen aus den eingebetteten Locale-Dateien des Kerns (`core/internal/i18n/locales`, Schlüssel `ingress.page.*`, Weblate-Komponente `core`), nicht aus der i18n der Oberfläche. Der Proxy antwortet vor und ohne die Oberfläche des Kerns (unbekannter Host, Modul gestört), die Seiten dürfen also nicht von deren Bundle und Spracherkennung abhängen. Sie bleiben zweisprachig (Deutsch, darunter Englisch); ein Fehler in den Locale-Dateien fällt beim Bauen und Starten auf, nicht erst beim Ausliefern einer Seite.

## Restrisiko

- **Cookie-Tossing zwischen Modulen:** Alle Modul-Hosts gehören zur selben Site. JavaScript eines Moduls (oder eine Sicherheitslücke darin) kann mit `document.cookie` ein Cookie ohne `__Host-` für die Eltern-Domain setzen, etwa `session=…; Domain=verein.example`. Der Browser schickt es dann auch an alle anderen Modul-Hosts. Das Entfernen von `Domain` im Proxy hilft hier nicht, es greift nur bei `Set-Cookie`-Headern. Ein Modul, das seine Sitzung in einem Cookie ohne `__Host-` führt, ist so für Session-Fixation oder Login-CSRF durch ein anderes Modul angreifbar. Schutz: `__Host-`-Cookies (siehe [Empfehlung](#empfehlung-für-module-__host--cookies)). Die Sitzung des Kerns ist davon nicht betroffen, sie ist `__Host-vos_session`.
- **Entwicklung:** Die Cookies des Kerns tragen auch unter `http://localhost` und `http://<name>.localhost` das Präfix `__Host-`; Browser behandeln diese Hosts als sicheren Kontext. Module, die ihr Präfix vom Schema abhängig machen, sind lokal ohne `__Host-` und damit dort für Cookie-Tossing angreifbar.
- **Kein Login-Gate:** siehe [Grenzen](#grenzen).
- **Grenzen nicht je Client:** Die Grenzen für Event-Streams und gleichzeitige Anfragen gelten je Modul und insgesamt, nicht je Browser, Adresse oder Sitzung. Ein einzelner Client kann sie ausschöpfen, dann bekommen andere `503`, bis seine Anfragen enden. Liefert ein Modul Event-Streams auch ohne Anmeldung, kann das jeder; deshalb sollen Module Streams nur nach der Anmeldung öffnen. Eine Grenze je Sitzung und ein Mindest-Durchsatz für Uploads kommen später.
- **Pflicht-Endpunkte:** Die Sperre im Proxy deckt die bekannten Lesarten eines Pfads ab (Kodierung, Pfad-Parameter, Groß- und Kleinschreibung). Ein Rest bleibt: weitere Unicode-Varianten, tiefere Kodierung oder ein Modul-Server, der Pfade noch großzügiger liest. Deshalb antworten Module auf `/vos/*` zusätzlich nur mit einem Aufruf-Token des Kerns: kurzlebig (60 Sekunden), mit dem Signaturschlüssel der Anmeldung signiert und an Modul, Methode und Pfad samt Query gebunden (siehe [Pflicht-Endpunkte](../sdk/pflicht-endpunkte.md)). Eine Anfrage von außen, die an der Sperre vorbeikäme, hätte kein solches Token und bekäme `401`. Beide Schranken wirken unabhängig voneinander; die Sperre bleibt.

## Daten

- Tabelle `module_ingress` (Migration `0015_module_ingress.sql`): Modul-ID, Upstream, Zeitpunkte von Anlage und letzter Änderung.
- Tabelle `module_addresses` (Migration `0016_module_address.sql`): Modul-ID, Adresse (`<id>-<zufall>`), Zeitpunkt der Anlage. Die Adresse lebt so lange wie die Registrierung als OIDC-Client: Ein Trigger löscht sie mit dem Client. Bestehende Einträge bekommen ihre Adresse erst beim nächsten `vos-core ingress set`, weil SQL keinen Kryptozufall hat.

Beide enthalten keine personenbezogenen Daten und brauchen keine eigene Löschfrist. Einen HTTP-Endpunkt zum Ändern gibt es nicht.
