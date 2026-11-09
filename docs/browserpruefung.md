# Browserprüfung

`./scripts/browsercheck` klickt die Abläufe einer Modul-Oberfläche (oder mit `--core` der Kern-Seiten, siehe [Kern-Seiten](#kern-seiten)) in einem echten Browser durch, so wie es sonst ein Mensch von Hand tut („Handablauf bei 360 px, CSP-Konsole, axe“). Die Prüfung braucht nur Docker. Auf dem Rechner wird nichts installiert und nichts heruntergeladen, und `node_modules` des Rechners wird nicht benutzt. Die Fabrik-Stationen (builder, approver) können sie selbst aufrufen.

## Aufruf

```sh
./scripts/browsercheck                          # Imkerei: Selbsttest + alle Abläufe (auch sdk/nav), Ergebnis in .cache/browsercheck/<zeit>/
./scripts/browsercheck --flow planung           # nur ein Ablauf (auch imkerei/planung)
./scripts/browsercheck --flow sdk/nav           # nur das Modul-Menü <vos-nav> auf der Prüfseite des Testkerns
./scripts/browsercheck --module chat            # Chat: Selbsttest + chat/grundablauf + sdk/nav (auch --flow grundablauf)
./scripts/browsercheck --out /tmp/bc            # eigener Ergebnisordner
./scripts/browsercheck --selftest               # nur der Selbsttest: Exit 1 mit genau csp, console, axe, overflow
./scripts/browsercheck --break-secret           # Modul mit falschem Secret: prüft, dass der Aufbau mit Exit 2 scheitert (nur Imkerei, siehe unten)
./scripts/browsercheck --core                   # Kern-Seiten am echten vos-core: Einrichtung + alle Abläufe unter flows/core/
./scripts/browsercheck --core --flow core/mitglieder  # Einrichtung und nur dieser Ablauf (auch --flow mitglieder)
./scripts/browsercheck --help                   # kurze Hilfe, Exit 0
```

Läuft unter Linux und unter Windows (Git Bash mit Docker Desktop), wie `scripts/go-run`. Ein warmer Lauf (Images im Docker-Cache) dauert rund 2½ Minuten; der erste Lauf baut drei Images und lädt das Playwright-Image (etwa 3,5 GB), das dauert je nach Leitung 5 bis 15 Minuten. Der Chat-Lauf (`--module chat`) ist viel kürzer: warm 12 s (gemessen am 2026-11-04, Selbsttest, `chat/grundablauf` und `sdk/nav` in vier Projekten), nach einer Änderung am Chat mit Neubau seines Images rund 45 s.

**BuildKit nötig.** Die Prüfung baut mit BuildKit (`DOCKER_BUILDKIT=1`), denn nur BuildKit liest die `Dockerfile.dockerignore` neben jedem Dockerfile; ohne sie gelangte zu viel in den Build. Ob es da ist, zeigt `docker buildx version`. Fehlt es, meldet `docker build` „BuildKit is enabled but the buildx component is missing or broken“, und die Prüfung endet mit Exit 2. Nachinstallieren: unter Debian und Ubuntu mit Docker aus dem Docker-Repository `sudo apt install docker-buildx-plugin`, mit Docker aus dem Repository der Distribution `sudo apt install docker-buildx`; unter Fedora `sudo dnf install docker-buildx-plugin`; unter Arch `sudo pacman -S docker-buildx`. Docker Desktop (Windows, macOS) bringt es mit; dort genügt ein aktuelles Docker Desktop.

**Für Agenten:** Viele Werkzeuge brechen einen Befehl nach wenigen Minuten ab. Deshalb `./scripts/browsercheck` im Hintergrund starten und auf sein Ende warten, nicht in einer Schleife abfragen. Spätestens nach 15 Minuten im Browser-Teil ist Schluss (Zeitlimit, Exit 2). Das Ergebnis steht dann in `report.md` des Ausgabeordners, die letzte Zeile der Ausgabe nennt ihn.

**Exit-Code**

| Exit | Bedeutung |
| --- | --- |
| `0` | grün: alle Abläufe in allen Projekten ohne Befund (bekannte Befunde aus `allow.ts` ausgenommen, siehe unten) |
| `1` | Befunde: die Oberfläche hat Fehler (oder ein Schritt ging nicht) |
| `2` | Die Prüfung lief nicht: Docker aus, Build, Start, `/vos/health`, falsches Secret, Zeitlimit, ein kaputter Selbsttest oder ein falscher Aufruf |

So können Agenten „Oberfläche kaputt“ (1) von „Prüfung lief nicht“ (2) unterscheiden. Was bei 1 und 2 zu tun ist, steht unter [Fehler verstehen](#fehler-verstehen).

**Ergebnis** im Ausgabeordner:

- `report.md`: höchstens 40 Zeilen, deutsch, zuerst die Befunde. Derselbe Befund in mehreren Läufen ist eine Zeile, mit den betroffenen Projekten („in 2 Läufen: desktop-dunkel, mobile-dunkel“ oder „alle 4 Projekte“). Darunter eine Tabelle Ablauf × Projekt mit `grün`, `rot (n)` (n Befunde) oder `–` (lief dort nicht) und einer Summenzeile; reicht der Platz nicht, stehen die in allen Projekten grünen Abläufe gesammelt in einer Zeile „Grün in allen Projekten“, so bleibt jeder gelaufene Ablauf genannt. Danach die Zahl der Hinweise und der ausgenommenen bekannten Befunde und die Zeile `Ordner:` mit dem Ausgabeordner; die Pfade der Screenshots sind relativ dazu.
- `report.json`: `result` (`ok`, `findings`, `setup_failed`), `duration_s`, `csp.module` (der CSP-Header, den die Modul-Seite wirklich bekam), `selftest`, und je Ablauf und Projekt `status`, `findings[]` (`kind`, `page`, `step`, `detail`, `screenshot`), `hints[]`, `allowed[]` (ausgenommene bekannte Befunde) und `screenshots[]`.
- `screenshots/<ablauf>/<projekt>/NN-<schritt>.png`, ein Bild je Prüfschritt, nach einem Fehler zusätzlich `NN-fehler.png`.
- `traces/<ablauf>/<projekt>/trace.zip` je rotem Lauf und `trace.zip` (der erste davon). Ansehen ohne Installation: die Datei auf <https://trace.playwright.dev> ziehen (der Viewer läuft im Browser, die Datei verlässt den Rechner nicht). Oder mit dem Runner-Image, dann unter <http://localhost:9323>:
  ```sh
  MSYS_NO_PATHCONV=1 docker run --rm -p 127.0.0.1:9323:9323 -v "$(pwd -W 2>/dev/null || pwd)/<ordner>:/out:ro" \
    --entrypoint /src/web/e2e/node_modules/.bin/playwright "vereinos-browsercheck/runner:$(cat <ordner>/image-tag)" \
    show-trace --host 0.0.0.0 --port 9323 /out/trace.zip
  ```
  Für Agenten genügen meist `report.md` und der Screenshot des Befunds.
- `build.log`, `testcore.log`, `module.log`: was beim Bauen und Starten passierte (`build.log` beginnt mit `docker info`). Mit `--core` stattdessen `build.log` und `core.log` (das Log von vos-core, der Einmal-Code geschwärzt).
- `image-tag`: der Tag der drei Images dieses Laufs (siehe [Images, Container und Netze je Worktree](#images-container-und-netze-je-worktree)).

Berichte, Screenshots und Traces enthalten nur Testdaten. `.cache/` ist nicht in Git.

## Aufbau

```
Chromium (Runner) ──► 127.0.0.1:8399  vos-testcore ──► Ingress des Kerns ──► 127.0.0.1:8080  Modul-Image
                       localhost:8399           (core/internal/ingress)
                       imkerei-test2345.localhost:8399
```

Drei Container teilen sich einen Netz-Namensraum in einem internen Docker-Netz, also ohne Weg nach draußen:

1. **Testkern** `core/cmd/vos-testcore` (Go, nur Standardbibliothek und Kern-Pakete). Er lauscht nur auf `127.0.0.1:8399` und verweigert jede andere Adresse. `public_url` ist `http://localhost:8399`, das Modul liegt unter `http://<id>-test2345.localhost:8399` (Chromium löst `*.localhost` selbst auf Loopback auf). Davor sitzt der **echte** Ingress des Kerns: dieselbe Standard-CSP, dieselben Cookie- und Header-Regeln, `/vos/*` am Modul-Host ist `404`. Nachgebaut sind nur:
   - OIDC: Discovery, `/oidc/jwks` (Schlüssel bei jedem Start neu, nur im Speicher), `/oidc/authorize` (meldet die Testperson ohne Rückfrage an, prüft `redirect_uri`, PKCE S256 und `nonce`) und `/oidc/token` (Basic-Auth mit dem Secret aus der Datei, Code nur einmal). Die Claims folgen [Modul-Anmeldung](module-anmeldung.md#angaben-claims).
   - `/api/v1/module/members` mit drei erfundenen Mitgliedern.
   - `POST /api/v1/module/notifications` und `POST /api/v1/module/counters` als Attrappen für den Chat: Basic-Auth wie beim Mitgliederverzeichnis (sonst `401`), den Body liest der Testkern höchstens 64 KiB weit und verwirft ihn, dann `202`. Nichts wird gespeichert oder geloggt, die Antwort enthält nichts aus dem Body. Ohne sie bekäme der Chat bei jeder Nachricht eine `404` und schriebe Warnungen in `module.log`. Den Zähler gibt der Testkern nicht an die Leiste weiter.
   - `/sdk/topbar.v1.js` und `/sdk/nav.v1.js` (gebaut aus `web/topbar`) und `/api/v1/topbar` (der Handler des Kerns mit festen Daten, also dieselben CORS-Regeln).
   - Eine Hinweisseite „Testumgebung: Hier wäre der Kern des Vereins“ (de/en nach `Accept-Language`, Link „Zurück zum Modul“, CSP `default-src 'none'`) für die Kern-Adressen, auf die die Leiste verlinkt: `/`, `/konto/…`, `/anmelden`, `/verwaltung/…`. Jeder andere unbekannte Pfad am Kern-Host bleibt `404`.
   - Zwei Prüfseiten am Host `selftest-test2345.localhost:8399`, wie ein Modul hinter dem Ingress: `/` für den Selbsttest (siehe unten) und `/nav/…` für das Modul-Menü, ohne Fehler: `<vos-topbar>`, `<vos-nav>` mit sechs Einträgen, langer Inhalt, nur Skripte aus Dateien. Damit die Leiste dort ihre Daten bekommt, steht die Prüfseite mit einem Recht, das niemand hat, in den Daten der Leiste: CORS ja, Kachel im Raster nein.
   - Ein Kachel-Host `tiles-test2345.localhost:8399` für die Karte der Imkerei: jede `/{z}/{x}/{y}.png` ist dieselbe graue 256×256-PNG, alles andere `404`. `scripts/browsercheck` setzt `IMKEREI_MAP_TILES` darauf. Das Testnetz hat keinen Weg nach draußen, und die Policy von `tile.openstreetmap.org` verbietet automatische Abrufe; die eigene Origin prüft zugleich die CSP des Moduls mit fremdem Kachel-Host.
   - Ein Geocoder `geocoder-test2345.localhost:8399` für die Adresssuche online der Imkerei: `GET /search` liefert für jeden Suchbegriff dieselbe jsonv2-Antwort (ein Waldweg und die Stadt Chemnitz) mit `Access-Control-Allow-Origin: *`, alles andere `404`. `scripts/browsercheck` setzt `IMKEREI_GEOCODER` darauf; die Policy von `nominatim.openstreetmap.org` verbietet automatische Abfragen, und `karte.spec.ts` prüft, dass keine Anfrage an andere Hosts als Modul, Kern, Kachel-Host und Geocoder des Testkerns geht.
   - Testperson „Anna Imkerin“ mit den Rechten, die `scripts/browsercheck` je Modul nennt (Imkerei: `imkerei.staende.lesen`, `imkerei.staende.schreiben`, `imkerei.nachweise.drucken` für `imkerei/bestandsbuch`; Chat: keine Rechte, denn jedes Konto darf chatten). Leere Rechte nimmt der Testkern nur für ein Manifest ohne `provides.rights` an, sonst wäre ein Tippfehler bei der Imkerei still „keine Rechte“. Bernd Bienenfreund und Clara Wabenfee aus dem Verzeichnis sind die Partner für Freigaben und Direktgespräche; angemeldet ist immer nur Anna.
2. **Modul**: das echte Image aus `modules/<id>/Dockerfile`, gestartet wie vom Supervisor: `--read-only`, `--cap-drop ALL`, `no-new-privileges`, Benutzer 65532, Speicher- und CPU-Grenzen aus `module.json`, das Secret als Datei, `/data` als tmpfs. Jeder Lauf beginnt also mit einer leeren Datenbank.
3. **Runner** `web/e2e/Dockerfile`: `mcr.microsoft.com/playwright` (per Digest gepinnt, Browser im Image) mit `@playwright/test` und `@axe-core/playwright` aus `pnpm-lock.yaml`.

Das Secret entsteht bei jedem Lauf neu in einer Temp-Datei, die am Ende gelöscht wird. Ein `trap` räumt Container und Netz auch bei Abbruch weg (`docker ps` ist danach leer).

### Images, Container und Netze je Worktree

Die Fabrik lässt mehrere Jobs gleichzeitig laufen, jeden in seinem Worktree. Damit kein Lauf das Image eines anderen Worktrees prüft oder dessen Container entfernt, trägt alles eine Kennung des Checkouts: acht Hex-Zeichen aus der Prüfsumme (`cksum`) des absoluten Pfads, dazu der Ordnername, etwa `8eefc263-browsercheck-tags-78d9`.

- **Images:** `vereinos-browsercheck/<modul>:<kennung>`, `vereinos-browsercheck/testcore:<kennung>`, `vereinos-browsercheck/runner:<kennung>`, mit `--core` statt Modul und Testkern `vereinos-browsercheck/core:<kennung>`. Die Kennung steht in `image-tag` im Ausgabeordner und in der Ausgabe („Images bauen … Tag …“). Ein neuer Lauf im selben Checkout ersetzt nur dessen Tags; das alte Image bleibt ohne Tag im Cache. Die Prüfung löscht keine Images und ruft nie `docker image prune` auf. Alle Tags zeigt `docker images vereinos-browsercheck/runner`.
- **Container und Netz:** `vos-bc-<hash>-<pid>-core`, `-<modul>` (nicht mit `--core`), `-runner` und `-net`, also Prüfsumme des Checkouts und Prozessnummer des Laufs. Der `trap` entfernt nur diese Namen.

**Bau wiederholen bei fehlendem Snapshot.** Laufen mehrere Builds gleichzeitig, meldet BuildKit gelegentlich `parent snapshot … does not exist`: Ein paralleler Build oder die Speicherbereinigung von BuildKit hat einen Zwischenstand aus dem Cache entfernt, auf den sich der andere Build schon gestützt hatte. Ein zweiter Versuch baut den Zwischenstand neu und gelingt. Genau bei dieser Meldung (`snapshot … does not exist` in der Ausgabe) baut `scripts/browsercheck` das Image deshalb einmal neu und schreibt das in `build.log`; jeder andere Fehler beim Bauen endet sofort mit Exit 2.

Der Testkern ist ein Testwerkzeug. `scripts/release` baut ihn nicht, `packaging/build-deb` packt ihn nicht ein (ein Test in `packaging/packaging_test.go` hält das fest).

**Warum für Module nicht der echte Kern?** Module hinter dem echten Kern brauchen den Supervisor mit Docker-Socket, und die Anmeldung am Modul ginge über die Einrichtung des Kerns. Der Testkern nimmt das echte Modul-Image und den echten Ingress, also genau die Stelle, an der die CSP des Moduls entsteht, und meldet die Testperson ohne Rückfrage an. Die Seiten des Kerns selbst prüft `--core` dagegen am echten, unveränderten vos-core (siehe [Kern-Seiten](#kern-seiten)); dafür genügen Einrichtung und Passkey, ein Supervisor ist nicht nötig.

## Kern-Seiten

`./scripts/browsercheck --core` prüft die Oberfläche des Kerns (`web/app`) mit denselben Prüfungen wie Module: vier Projekte, CSP, Konsole, axe, Überlauf, Screenshots, derselbe Bericht („Browserprüfung core“) und dieselben Exit-Codes. `--core` und `--module` schließen sich aus, ebenso `--selftest` und `--break-secret`; `--flow core/<ablauf>` (oder nur `<ablauf>`) startet die Einrichtung und diesen einen Ablauf.

```
Chromium (Runner) ──► 127.0.0.1:8300  vos-core (unverändert, Image core/cmd/vos-core/Dockerfile.browsercheck)
                       localhost:8300
```

**Aufbau.** Zwei Container in einem internen Docker-Netz (`--internal`, kein Weg nach draußen), der Runner im Netz-Namensraum des Kerns:

1. **vos-core** aus `core/cmd/vos-core/Dockerfile.browsercheck`, Tag `vereinos-browsercheck/core:<kennung>`. Das Image baut `web/app` und `web/topbar` nach `core/internal/webui/static` (Node-Stufe mit den gepinnten Images von `core/cmd/vos-testcore/Dockerfile`) und `vos-core` mit den Flags von `scripts/release`, `FROM scratch`, Benutzer 65532. Weil `scratch` keine Zeitzonen hat, liegt `zoneinfo.zip` aus dem Go-Image daneben (`ZONEINFO`); das Paket bekommt sie von `tzdata`. Gestartet mit `--read-only`, `--cap-drop ALL`, `no-new-privileges`, `/data` als tmpfs, `VOS_ADDR=127.0.0.1:8300`, `VOS_PUBLIC_URL=http://localhost:8300`, ohne Konfigurationsdatei, ohne Supervisor und ohne Docker-Socket: Der Kern startet dann mit leerer Modulliste. Das Image ist nur zum Testen da; `scripts/release` und `packaging/build-deb` verwenden es nicht (Test in `packaging/packaging_test.go`).
2. **Runner** wie bei Modulen.

Das Skript wartet höchstens 60 s auf die Zeile `vos-core listening` und liest den Einmal-Code aus dem Log. Der Runner bekommt ihn als Umgebungsvariable `VOS_E2E_SETUP_CODE` (nicht auf der Kommandozeile). Danach meldet das Skript mit den Befehlen eines Betreibers eine Modul-Route ohne Modul an (`vos-core oidc-client set` mit `modules/imkerei/module.json`, `vos-core ingress set imkerei --upstream http://127.0.0.1:9`; das Client-Secret geht nach `/dev/null`). Der Kern liest Routen nur beim Start, keine Seite zeigt das Modul. Nur die Löschung eines Kontos bekommt dadurch einen Teil für `imkerei`, der nie gelingt und offen bleibt: So gibt es einen offenen Löschantrag, ohne den Kern zu ändern.

**Einrichtung** (`web/e2e/flows/core/setup.ts`, Playwright-Projekt `core-setup`, von dem alle vier Darstellungen abhängen):

1. Virtuellen WebAuthn-Authenticator von Chromium anlegen (CDP `WebAuthn.addVirtualAuthenticator`, Plattform-Authenticator, bestätigt sofort).
2. Echte Einrichtung über `/einrichten`: Einmal-Code, Admin „Erika Vorstand“, Passkey.
3. Testdaten über die HTTP-API des Kerns mit der Admin-Sitzung, aus der Seite heraus wie die Oberfläche (gleiche Origin; heikle Änderungen bestätigt der Passkey über `/api/v1/auth/reauth`):
   - drei erfundene Mitglieder: Anna Beispiel, Bernd Muster, Clara Probe;
   - die Rolle „Kassenprüfung“ (`kassenpruefung`) mit dem Recht „Mitglieder lesen“ neben admin;
   - ein offener Löschantrag: Mitglied „Dora Antrag“ bekommt eine Einladung, die ein zweiter Browser-Kontext mit eigenem Authenticator annimmt (Konto mit Passkey), dann löscht der Admin das Mitglied auf Antrag. Die Löschung des Kontos wartet auf den Teil der Route ohne Modul.
4. Sitzung (storageState) und Passkey (aus `WebAuthn.getCredentials`) nach `/tmp/vos-e2e-core/` im Runner, nie in den Ausgabeordner.

„Meine Daten“ braucht kein mit dem Konto verknüpftes Mitglied: Die Datenauskunft gilt dem Konto. Eine API zum Verknüpfen gibt es auch nicht.

Abläufe ändern keine Daten, die andere lesen, und melden die gemeinsame Sitzung nicht ab. Nur `core/anmelden` meldet sich in einem frischen Kontext selbst an und ab. Zwei Grenzen des Kerns bestimmen dabei den Takt:

- **Signaturzähler:** Der Kern weist einen Passkey ab, dessen Zähler nicht wächst (geklonter Authenticator). Die vier Darstellungen melden sich deshalb nacheinander an (Sperre `withLock` in `src/core.ts`), jede mit dem Passkey samt aktuellem Zähler, und legen ihn danach mit dem neuen Zähler zurück.
- **Ratenbegrenzung:** POST-Anfragen unter `/api/v1/auth` sind je Adresse auf 5 sofort und 10 je Minute begrenzt (`core/internal/auth/ratelimit.go`); alle Anfragen des Runners kommen von 127.0.0.1. `pace()` in `src/core.ts` führt denselben Eimer mit (etwas langsamer) und wartet vor jeder solchen Anfrage, statt eine `429` zu riskieren, die Chromium als Konsolenfehler meldet.

**Warum virtueller Authenticator statt Testmodus?** Ein Testmodus (Anmeldung ohne Passkey, Build-Tag, eigenes Testbinary) wäre ein zweiter Anmeldeweg, der aus Versehen in einen Produktivbuild gelangen könnte, und er prüfte nicht, was Nutzer erleben. Der virtuelle Authenticator existiert nur im Chromium des Runners; der Kern ist derselbe wie im Paket und durchläuft die echte Passkey-Zeremonie (Einrichtung, Anmeldung, erneute Bestätigung). Ein Admin mit Passkey hat einen Faktor, TOTP ist nicht nötig. So machen es auch die WebAuthn-Tests von Chromium und Playwright; die Einrichtung als erster Schritt folgt dem Onboarding-Test von Home Assistant.

**Geheimnisse.** Einmal-Code und privater Schlüssel des Passkeys stehen in keinem Artefakt: `core.log` entsteht aus dem Roh-Log (Temp-Ordner, am Ende gelöscht) mit `code=<geschwärzt>` und ohne den Code in beiden Schreibweisen. Der Reporter schwärzt Code und Schlüssel in `report.json` und `report.md` (`src/redact.ts`, Tests in `src/report.test.ts`). Einrichtung und `core/anmelden` laufen ohne Trace, weil dort Code und Schlüssel durch Playwright gehen; die Einrichtung macht auch keine Screenshots. Testdaten sind erfunden, liegen auf tmpfs und sind mit dem Container weg.

**Gegenprobe (AK „Befund wird erkannt“).** Lokal, nie committen: in `web/app/src/pages/my-data.tsx` ein `useEffect(() => { document.body.setAttribute('style', 'outline: 1px solid red'); console.error('browsercheck test'); }, [])` einbauen, dann `./scripts/browsercheck --core --flow core/meine-daten`. Richtig ist Exit 1 mit den Befunden **CSP** (`style-src-attr blockiert inline`) und **Konsole** (`browsercheck test`) in allen vier Projekten. Danach die Änderung zurücknehmen (`git checkout web/app/src/pages/my-data.tsx`). Einen Selbsttest wie bei Modulen gibt es mit `--core` nicht, seine Prüfseite gehört zum Testkern.

**Exit 2 mit `--core`:** „vos-core hat sich beendet“ oder „ist nach 60 s nicht bereit“ (`core.log` lesen), „Der Einmal-Code steht nicht im Log“ (der Kern hatte schon ein Konto, oder die Logzeile hat sich geändert), „Die Anmeldung/Route für imkerei ließ sich im Kern nicht anlegen“ (`build.log`), „Die Einrichtung des Kerns … ist gescheitert“ (die fett gedruckte Meldung nennt den Schritt; die Abläufe liefen dann nicht). Container und Netz räumt der `trap` auch hier weg.

## Was geprüft wird

Vier Projekte, nur Chromium: `mobile-hell`, `mobile-dunkel` (360 × 780), `desktop-hell`, `desktop-dunkel` (1280 × 800), Sprache Deutsch, Zeitzone Europe/Berlin, die Uhr läuft normal.

Nach jedem Schritt und bei jedem offenen Dialog ruft ein Ablauf `vos.check(name)` auf:

- **axe** mit den Tags `wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa`, `wcag22aa`: `serious` und `critical` sind Befunde, `moderate` und `minor` nur Hinweise (in `report.json` unter `hints`). Was axe nicht entscheiden kann (`incomplete`, etwa Kontrast über einem Bild oder Verlauf), ist ebenfalls ein Hinweis mit `(ungeprüft)` im Text: Ein Mensch sieht sich dann den Screenshot an, besonders im Dunkelmodus.
- **Waagrechtes Scrollen:** `scrollWidth` größer als die Breite des Viewports ist ein Befund.
- **Ziele unter 48 px** (nur in den Mobil-Projekten): Jedes sichtbare Bedienelement (`button`, `a[href]`, Eingabefelder, `select`, `summary` und die Rollen button, tab, menuitem, checkbox, switch, radio, link), auch im Shadow-DOM der Leiste, wird mit seiner Box gemessen. Breite oder Höhe unter 48 px ist ein **Hinweis** (`kind: target`), noch kein Befund. Links im Fließtext zählen nicht (WCAG 2.5.8 nimmt sie aus), bei optisch versteckten Eingaben (Checkbox im Label) zählt das Label. Sobald die bestehenden Oberflächen die 48 px einhalten, soll daraus ein Befund werden (Folgejob).
- **Screenshot** `NN-<name>.png` der ganzen Seite.

Die ganze Zeit gesammelt und dem nächsten Schritt zugeordnet:

- **csp:** jedes `securitypolicyviolation`-Ereignis (per `addInitScript`). Chromiums eigene Konsolenzeile zur selben Verletzung zählt nicht doppelt.
- **console:** Konsolenmeldungen vom Typ `error`, auch „Failed to load resource“ für 4xx-Antworten.
- **pageerror:** nicht gefangene Fehler im Skript.
- **http:** Antworten ab 500 und fehlgeschlagene Anfragen. Nicht dazu zählen `ERR_ABORTED` (der Browser bricht eine Anfrage selbst ab, etwa bei einer Navigation) und `ERR_BLOCKED_BY_CSP` (steht schon unter csp). Schaltet ein Ablauf das Netz mit `vos.offline(true)` selbst ab, zählen ab dann auch `ERR_INTERNET_DISCONNECTED` und die zugehörigen Konsolenzeilen nicht; alles andere bleibt ein Befund.
- **step:** ein Schritt ging nicht (Element nicht gefunden, Zeitlimit), mit Fehlerbild und Trace.

Gleiche Befunde (Art und Text) zählen in einem Lauf einmal, auch wenn sie auf mehreren Seiten auftreten (die Leiste ist auf jeder Seite). Ein Befund, der zusätzlich auf einer weiteren Seite steckt, taucht erst nach seiner Behebung auf der ersten Seite auf.

**Selbsttest.** Vor jedem Lauf öffnet der Runner eine Prüfseite des Testkerns, die wie ein Modul hinter dem Ingress liegt. Sie hat absichtlich ein Inline-Skript, ein `console.error`, ein Feld ohne Label und ein 500 px breites Element. Kommen dabei nicht genau die Befunde csp, console, axe und overflow heraus, je mit Screenshot, ist die Prüfung selbst kaputt, und der Lauf endet mit Exit 2.

## Bekannte Befunde und `allow.ts`

Ausnahmen gibt es nur über die kommentierte Liste in `web/e2e/allow.ts`. **Sie ist nur für echte Befunde da, die ein Lauf belegt hat und die schon als Folgejob in `factory/backlog.md` stehen.** Sie ist kein Weg, einen roten Lauf grün zu machen: Wer einen neuen Befund findet, behebt ihn oder meldet ihn, trägt ihn aber nicht selbst ein. Jeder Eintrag ist so eng wie möglich (Art, verankertes Muster für den Text, wo nötig die Seite), nennt seinen Grund und `Backlog: Folgejob <Titel>` und **wird mit dem Fix entfernt**. `src/allow.test.ts` hält die Liste auf genau diese Einträge fest, eine Änderung fällt also auf. Ausgenommene Befunde verschwinden nicht ganz: `report.md` zählt sie („Ausgenommen: …“), `report.json` führt sie unter `allowed`.

Derzeit ist kein Befund eingetragen.

## Fehler verstehen

**Exit 1 (Befunde), Vorgehen für Agenten:**

1. `report.md` im Ausgabeordner lesen. Jede Zeile nennt Art, Ablauf und Projekte, Seite, Schritt und den Screenshot.
2. Den Screenshot ansehen, bei `step` (ein Schritt ging nicht) auch `NN-fehler.png` und, wenn nötig, `trace.zip` (siehe oben).
3. Den Fehler in der Oberfläche beheben, nicht in der Prüfung. `allow.ts` ist dafür tabu (siehe oben).
4. Mit `--flow <ablauf>` gezielt neu starten, zum Schluss einmal ohne `--flow`.

Liegt der Befund in fremdem Code (etwa der Leiste) und nicht im eigenen Job, wird er als Folgejob gemeldet, nicht still übergangen.

**Exit 2 (Prüfung lief nicht):** Die fett gedruckte Zeile in `report.md` sagt, woran es lag.

| Meldung | Ursache und was tun |
| --- | --- |
| „Docker läuft nicht oder ist nicht installiert …“ | Docker Desktop starten (unter Linux: `systemctl start docker`), warten, bis `docker info` antwortet, neu aufrufen. |
| „Image … ließ sich nicht bauen (…, siehe build.log)“ | Meist ein Fehler im Code des Moduls oder ein veraltetes `pnpm-lock.yaml` (`--frozen-lockfile`). Ende von `build.log` lesen. Steht dort zweimal `snapshot … does not exist`, hat auch die Wiederholung nicht geholfen: später noch einmal aufrufen, wenn weniger Builds parallel laufen. |
| „Das interne Docker-Netz ließ sich nicht anlegen“ | Docker hat keine freien Adressbereiche mehr: `docker network prune`. |
| „Der Testkern ließ sich nicht starten“ / „Der Testkern hat sich beendet“ | `testcore.log` lesen. Steht dort `address already in use` für **Port 8399**, belegt im Netz-Namensraum des Testkerns schon etwas den Port. Der Port des Rechners spielt keine Rolle, denn es wird nichts veröffentlicht. Meist hängt ein alter Lauf: `docker ps --filter name=vos-bc-` zeigt alle Läufe, `docker ps --filter name=vos-bc-<hash>-` nur die dieses Checkouts (`<hash>` sind die ersten acht Zeichen aus `image-tag`). Nur die eigenen hängenden Container mit `docker rm -f` entfernen, nie die eines laufenden Jobs in einem anderen Worktree. |
| „Das Modul … ließ sich nicht starten“ / „Der Container des Moduls … hat sich beendet“ | `module.log` lesen (Absturz beim Start, fehlende Umgebungsvariable). |
| „Das Modul … meldet sich mit einem falschen Secret …“ | Das Modul liest das Secret nicht aus `VOS_OIDC_CLIENT_SECRET_FILE`. Bei `--break-secret` ist das gewollt. |
| „--break-secret geht nur mit der Imkerei …“ | Der Chat ruft das Mitgliederverzeichnis beim Start nicht ab, erst wenn jemand eine Person sucht. Bereit ist er für den Testkern deshalb schon, wenn `/vos/health` antwortet (`vos-testcore probe -members-optional`), und ein falsches Secret fiele erst in den Abläufen auf (Exit 1, nicht 2). `scripts/browsercheck` lehnt `--module chat --break-secret` deshalb mit Exit 2 ab. |
| „Das Modul … ist nach 60 s nicht bereit“ | `/vos/health` antwortet nicht. Die letzte Zeile von `probe.txt` steht in der Meldung, dazu `module.log` lesen. |
| „Der Runner hat keinen Bericht geschrieben“ | Playwright brach vor dem Bericht ab, meist ein Syntax- oder Typfehler in `web/e2e` oder `allow.ts`. Die Ausgabe des Runners steht über `report.md` im Terminal. Vorher `pnpm --filter @vereinos/e2e typecheck`. |
| „Die Prüfung hat ihr Zeitlimit von 600 s überschritten“ / „Der Runner lief länger als 900 s …“ | Ein Ablauf oder der Browser hängt. Einzeln mit `--flow` laufen lassen, im Trace nachsehen. |
| „Selbsttest: erwartet …, gefunden …“ | Die Prüfung selbst ist kaputt (etwa `check.ts` geändert). Erst das beheben, vorher sind grüne Läufe nichts wert. |
| „Unbekannte Option …“ / „… braucht einen Wert“ | Falscher Aufruf, `--help` zeigt die Optionen. |

## Was nicht geprüft wird

- Bei Modulen der echte Kern: Die Leiste lädt aus dem Testkern und zeigt dessen feste Daten; Module hinter dem echten Kern (Supervisor, Docker-Socket) und die Modul-Leiste mit Kern-Sitzung prüft niemand.
- Bei `--core`: TOTP, Wiederherstellung, Einladung als Ablauf, externer OIDC-Anbieter, eine zweite Person ohne Admin-Rechte und alle Kern-Seiten außer den acht Abläufen unten (etwa Konten, Postfach, Kalender, Module, Verein, Sicherheit). Ein Selbsttest läuft mit `--core` nicht.
- Chromes „Installieren“-Angebot (headless nicht verlässlich). Offline-Neuladen über den Service Worker prüft nur `imkerei/offline`, und nur mit der Stand-Liste und der Runde; `imkerei/sammel-offline`, `imkerei/sammel-faellig`, `imkerei/volk-offline`, `imkerei/bearbeiten-offline` und `imkerei/loeschen-offline` arbeiten ohne Neuladen (ohne Netz).
- Firefox und WebKit, die übrigen Imkerei-Abläufe, CI auf Codeberg.
- **Chat:** Angemeldet ist nur Anna. Live zugestellte Nachrichten (SSE zwischen zwei Kontexten), Lesezeiger, Ungelesen-Zähler und Stummschalten prüft niemand; Stummschalten würde zwischen den vier parallelen Projekten hin- und herschalten. Ebenso wenig Dateien und Bilder (Fortschritt, Vorschaubild, EXIF-Hinweis), Gruppen, Bearbeiten und Löschen, das Abzeichen „Chat“ in der Leiste (der Testkern gibt den gemeldeten Zähler nicht an `/api/v1/topbar` weiter), die stille Erneuerung der Sitzung (`/login?silent=1`) und ein falsches Secret (siehe [Fehler verstehen](#fehler-verstehen)). Imkerei und Chat laufen nicht in einem Aufruf.
- Inhaltliche Gestaltung (Material 3, Texte): Die Screenshots sind für Menschen und Reviewer da. Ob die Dunkel-Projekte wirklich dunkel sind, zeigt nur der Blick auf die Screenshots.
- **Tastatur und Fokus:** kein Durchlauf mit Tab und keine Prüfung auf einen sichtbaren Fokusrahmen (WCAG 2.4.7, 2.4.11). axe prüft das nicht verlässlich. Nur der Löschdialog der Imkerei (`imkerei/grundablauf`), der Dialog „Freigabe entfernen“ (`imkerei/freigaben`) und die beiden Menüs ⋮ des Chats (`chat/grundablauf`) prüfen Fokus und Escape in ihrem Ablauf; `imkerei/lageplan` füllt Reihe und Platz im Volk-Formular nur mit Tab, Eingabe und Enter.
- **Andere Sprachen:** Es läuft nur Deutsch. Lange Texte (Finnisch) und andere Schriften (Chinesisch, Griechisch, Bulgarisch) werden nicht auf Umbruch und Überlauf geprüft.
- **Zoom und Reflow:** keine Prüfung bei 200 % Zoom oder vergrößerter Schrift (WCAG 1.4.4, 1.4.10).
- **48 px** sind nur ein Hinweis, kein Befund (siehe oben). Ein grüner Lauf heißt also nicht, dass alle Ziele groß genug sind.
- **Stand verlassen:** Der Testkern meldet nur eine Person an; ein Helfer, der einen fremden Stand verlässt, lässt sich im Browser deshalb nicht prüfen. Das deckt nur vitest ab (`web/imkerei/src/sharing.test.tsx`).
- **„Überfällig“ am Stand:** Bei laufender Uhr lässt sich kein Tag vor heute planen. Der Ablauf `imkerei/planung` prüft deshalb „Heute“, der Zustand „Überfällig“ bei 360 px bleibt ungeprüft.
- **Mitternacht:** Läuft `imkerei/planung` genau über Mitternacht, kann der Ablauf an „Heute“ scheitern. Den Vorschlag „heute“ im Dialog prüft er mit Spielraum (`todayPattern`), Tage zählt `day()` in Kalendertagen der Zeitzone Europe/Berlin (Sommerzeit-fest). Einen solchen Lauf einfach wiederholen.

Ein grüner Lauf ist also eine Mindestprüfung, keine vollständige UI-Abnahme.

## Abläufe

| Ablauf | Inhalt |
| --- | --- |
| `imkerei/grundablauf` | anmelden → Übersicht mit Leiste → Menü „Stände“ (so beginnen alle Imkerei-Abläufe, `signIn` in `flows/imkerei/steps.ts`) → Stand → Volk → Durchsicht anlegen, ansehen, bearbeiten, löschen (Löschdialog: Fokus auf „Abbrechen“, Escape schließt, Fokus zurück); Leiste volle Breite über der Rail; Menü mit vier Zielen (Übersicht, Stände, Völker, Lager) und „Mehr“ mit Futtersorten und Bestandsbuch, weil die Testperson drucken darf (`openMenuEntry` und `expectMenuActive` in `steps.ts` gehen bei Bedarf über „Mehr“); Futtersorten nur über das Menü, der Kopf von „Stände“ hat keinen Link dorthin |
| `imkerei/bestandsbuch` | Menü „Bestandsbuch“ (aktiv) → Jahr vorbelegt mit dem laufenden UTC-Jahr, Links mindestens 48 px hoch → Vorjahr wählen: Druckansicht- und CSV-Link zeigen darauf (`target="_blank"`, `download`), die CSV antwortet `text/csv` → „Druckansicht öffnen“ öffnet einen neuen Tab mit der Seite des Servers (nicht der App-Hülle) → „Betriebsdaten bearbeiten“, Name, zweizeilige Anschrift und Registriernummer speichern → zurück im Bestandsbuch stehen die Werte da. Alle Projekte speichern dieselben Werte, weil sie sich die Testperson teilen |
| `imkerei/planung` | Häufigkeit 3 → Durchsicht planen (Vorschlag „heute“) → am Stand unter „Heute“ → Verschieben → Absagen → Durchsicht mit Stärke 8 und „Königin gesehen: ja“ erfassen → neu planen (Vorschlag heute + 3, für heute) → aus der Zeile „Durchsicht erfassen“: Abgeschlossen, heute, Stärke 8, „Königin gesehen“ leer, Hinweis „Vorbelegt aus …“ → Speichern → am Volk die Karte „Nächste Durchsicht planen“ mit heute + 3 → „Planen“ legt sie unter „Demnächst“ an |
| `imkerei/offline` | Stand mit zwei Völkern online öffnen → „Runde starten“ → Netz aus (`vos.offline(true)`) → Volk 1 „Speichern und weiter“ („Ohne Netz gespeichert“) → Schnellkontrolle an Volk 2 → Chip „2 warten auf Übertragung“ → Seite „Warteschlange“ mit zwei Einträgen → Netz an → Chip verschwindet, Seite leer → Durchsicht an Volk 1 und Schnellkontrolle an Volk 2 stehen da → mit aktivem Service Worker ohne Netz neu laden: Stand-Liste „Ohne Netz – Stand vom …“ und Runde aus dem Schnappschuss |
| `imkerei/planung-offline` | Stand mit zwei Völkern, Volk 1 für heute, Volk 2 für morgen geplant, Stand mit Netz öffnen (Völker und Planungen gespeichert) → Netz aus → Stand zeigt Volk 1 unter „Heute“ (mit „Durchsicht erfassen“) → Volk 1 auf übermorgen verschieben („ohne Netz gespeichert“) → Volk 2 absagen und neu für heute planen (Hinweis „Ohne Netz kein Vorschlag“) → Chip „3 warten auf Übertragung“, Stand zeigt Volk 2 unter „Heute“ mit „wartet“ → Netz an → Chip verschwindet, Stand und Völker zeigen den Stand des Servers. Zweiter Ablauf: Absagen ohne Netz in einem zweiten Browser-Kontext, dieselbe Durchsicht hier mit Netz erfassen → zweiter Kontext wieder mit Netz → `/queue` dort „Durchsicht ist inzwischen erledigt oder abgesagt“ (der zweite Kontext wird nicht überwacht: sein `409` ist gewollt). Dritter Ablauf: mit Netz eine Durchsicht mit Stärke 8 und „Königin gesehen: ja“, dann für heute mit Notiz planen, Stand öffnen (Völker, Planungen und letzte Durchsichten gespeichert) → Netz aus → Volk: „Durchsicht erfassen“ öffnet das Formular mit der Notiz, Status „Abgeschlossen“, heute, Stärke 8, „Königin gesehen“ leer, speichern („ohne Netz gespeichert“) → Karte „Nächste Durchsicht planen“ mit heute + 7 (Häufigkeit aus `hives:`), „Planen“ wartet → neu planen mit Notiz → Chip „3 warten“ → Netz an → ohne Neuladen zeigt das Volk zwei abgeschlossene Durchsichten und beide Planungen unter „Demnächst“. Vierter Ablauf: geplante Durchsicht ohne Netz in einem zweiten Kontext erfassen, dieselbe Planung hier mit Netz am selben Tag mit anderer Notiz erledigen → zweiter Kontext wieder mit Netz → `/queue` „Die Planung wurde inzwischen erledigt, abgesagt oder geändert“ → „Neu erfassen“ legt mit der Eingabe eine zweite Durchsicht an, die Warteschlange ist leer |
| `imkerei/sammel-offline` | Stand mit drei Völkern, „Sammel-Durchsicht“ online öffnen (Runde und Völker gespeichert) → Netz aus → „Starten“ (Anlegen und Start in der Warteschlange) → Volk 1 mit dem Formular „Speichern und weiter“ („ohne Netz gespeichert“) → Volk 2 „Jetzt nicht“ → Volk 3 „Volk auslassen“ (Dialog) → Volk 2 speichern → „Sammel-Durchsicht fertig“, Chip „6 warten auf Übertragung“ → Netz an → Hinweis „Keine Verbindung“ verschwindet ohne Neuladen, Chip verschwindet → am Stand keine offene Sammel-Durchsicht, Volk 1 und Volk 2 je eine Durchsicht, Volk 3 keine |
| `imkerei/sammel-faellig` | Stand mit zwei Völkern, Volk 1 für heute geplant → am Stand unter „Heute“ „Sammel-Durchsicht starten“ (mindestens 48 px hoch, zugänglicher Name nennt die Gruppe) → Volk 1 angekreuzt, Volk 2 nicht, Hinweis „Vorausgewählt sind die fälligen Völker“ → „Starten“, Volk 1 mit vorangekreuztem „Geplante Durchsicht … damit erledigen“ speichern → „Sammel-Durchsicht fertig“ → Stand: „Heute ist nichts fällig“, Volk 1 hat eine Durchsicht und die Planung mit „Abgesagt“, keine offene Planung. Zweiter Ablauf: dasselbe mit einem neuen Stand, Sammel-Durchsicht einmal mit Netz öffnen und abbrechen (Runde, Völker und Planungen gespeichert) → Menü „Übersicht“ → Netz aus → unter dem Stand „Sammel-Durchsicht starten“ an „Heute“ → Vorauswahl wie oben → „Starten“, Volk 1 speichern → Chip „4 warten auf Übertragung“ → Netz an → Chip verschwindet, am Stand nichts mehr fällig, Volk 1 hat eine Durchsicht |
| `imkerei/volk-offline` | Stand mit zwei Völkern online neu laden (Völker gespeichert) → Netz aus → Volk 1 aus dem Schnappschuss („Weitere Angaben zum Volk gibt es nur mit Netz.“, keine Durchsicht-Liste) → „Durchsicht erfassen“ mit Notiz und Fütterung (eingebaute Sorte; die eigenen Futtersorten kommen aus `feed:`, kein Hinweis „konnten nicht geladen werden“) → zurück am Volk „Durchsicht für … ohne Netz gespeichert“ → Schnellkontrolle an Volk 1 („Schnellkontrolle für … ohne Netz gespeichert“) → Chip „2 warten auf Übertragung“ und Link „2 Einträge dieses Volks …“ → Netz an → Chip verschwindet, Volk 1 zeigt die Durchsicht, die Fütterung unter Aktionen und die Schnellkontrolle |
| `imkerei/bearbeiten-offline` | Eigene Futtersorte anlegen → Stand und Volk → Durchsicht mit Notiz und Fütterung der eigenen Sorte → Stand mit Netz öffnen (Durchsicht, Futtersorten und Völker gespeichert) → Netz aus → Volk zeigt „Letzte Durchsichten“ → Durchsicht mit „Löschen“ (geht seit `imkerei/loeschen-offline` auch ohne Netz) → „Bearbeiten“, Notiz ändern („Ohne Netz – wird später übertragen.“) → „Änderung ohne Netz gespeichert“, „wartet“, Chip „1 wartet auf Übertragung“ → ein zweites Mal ändern, weiter „1 wartet“ → Netz an → Chip verschwindet, neu geladen zeigt die Durchsicht die zweite Notiz und die Fütterung unverändert. Zweiter Ablauf: dieselbe Durchsicht in einem zweiten Browser-Kontext ohne Netz ändern, hier mit Netz ändern → zweiter Kontext wieder mit Netz → `/queue` dort „Die Durchsicht wurde inzwischen anderswo geändert“ mit „Server-Stand übernehmen“ und „Meine Änderung anwenden“ → Dialog nennt „Notizen“ → „Anwenden“ → hier zeigt die Durchsicht die Notiz des zweiten Kontexts (der zweite Kontext wird nicht überwacht: sein `409` ist gewollt; deshalb bekommt der Dialog dort kein `vos.check`). Dritter Ablauf: Stand und Volk → Stand mit Netz öffnen → Netz aus → „Durchsicht erfassen“ mit Notiz A (Chip „1 wartet“) → Volk listet sie mit „wartet“ → Durchsicht zeigt „Noch nicht übertragen – nur auf diesem Gerät gespeichert.“ mit „Löschen“ → „Bearbeiten“, Notiz B → „Änderung ohne Netz gespeichert“, weiter „1 wartet“ → Netz an → Chip verschwindet, die Durchsicht zeigt Notiz B, das Volk genau eine Durchsicht |
| `imkerei/loeschen-offline` | Stand und Volk → Durchsicht mit Notiz → Stand mit Netz öffnen (Durchsicht und Völker gespeichert) → Netz aus → Volk zeigt die Durchsicht vom Gerät → Durchsicht → „Löschen“, Dialog mit Fokus auf „Abbrechen“ → „Wird gelöscht, sobald Netz da ist.“, Marke „wird gelöscht“, „Nicht löschen“, „Löschen“ aus, Chip „1 wartet auf Übertragung“ → Volk markiert die Durchsicht „wird gelöscht“ → Netz an (das Volk ist offen, keine Seite fragt die gelöschte Durchsicht ab) → Chip verschwindet, neu geladen hat das Volk keine Durchsicht mehr. Zweiter Ablauf: dieselbe Durchsicht in einem zweiten Browser-Kontext ohne Netz löschen, hier über die API ändern (`PATCH` mit neuer Notiz) → zweiter Kontext wieder mit Netz → `/queue` dort „Durchsicht löschen“ mit „Die Durchsicht wurde inzwischen anderswo geändert“, „Server-Stand übernehmen“ und „Trotzdem löschen“ → „Server-Stand übernehmen“, die Warteschlange ist leer → hier zeigt die Durchsicht die neue Notiz (der zweite Kontext wird nicht überwacht: sein `409` ist gewollt) |
| `imkerei/lager` | Menü „Lager“ (aktiv) → „Eigene Mittel verwalten“ → eigenes Mittel anlegen → über die Brotkrumen zurück → Posten aus „Vorhandenes Mittel“ (Einheit ml vorbelegt) → ohne Bewegungen löschen (Dialog) → Posten aus dem Katalog (je Projekt ein anderes Mittel, weil Name und Mittel je Person einmalig sind) mit Wartezeit 0 und Mindestbestand 2 l („Mindestbestand unterschritten“) → Erwerb 1,1 l mit Lieferant, Charge und Ablauf in 20 Tagen („Bestand: 1,1 l“) → Korrektur Abgang 100 ml aus der Charge („Bestand: 1 l“) → Verlauf mit Charge, „läuft bald ab“ und Korrektur → Stand und Volk anlegen → „Behandlung“ mit dem Mittel des Postens: „Charge“ bietet die Charge mit Rest „1 l“ und „Im Lager: 1 l.“ → wählen, 10 ml, speichern → im Verlauf des Postens ein Verbrauch mit Volk und Charge → zurück zum Volk, Netz aus: im Behandlungsdialog ist „Charge“ ein Textfeld → Netz an → Bearbeiten (Mindestbestand vorbelegt „2“ l) → Netz aus: „Buchen“ aus mit „Lager nur mit Netz“ → Netz an → Archivieren (Dialog) → Posten weg, mit „Archivierte zeigen“ wieder da mit „Archiviert“, ohne „Buchen“ → „Zurückholen“ (Dialog) → Posten wieder aktiv mit „Buchen“ |
| `imkerei/freigaben` | Stand anlegen → Abschnitt „Helfer“ mit „Noch keine Helfer.“ → „Helfer hinzufügen“ (Fokus im Suchfeld) → „Bernd Bienenfreund“ aus dem Verzeichnis des Testkerns, Rolle „Ansehen“ vorgewählt → in der Liste mit „Ansehen“ → Rolle „Bearbeiten“ (Meldung, nach Neuladen noch „Bearbeiten“) → Netz aus: „Helfer hinzufügen“, Rolle und „Entfernen“ aus, per `aria-describedby` „Freigaben nur mit Netz.“ → Netz an → „Entfernen“ (Dialog: Fokus auf „Abbrechen“, Escape schließt) → bestätigt, „Noch keine Helfer.“. Alle Projekte geben ihren eigenen Stand an dieselbe Person frei |
| `imkerei/uebersicht` | Stand und Volk anlegen → Häufigkeit 3 → Durchsicht planen (Vorschlag „heute“) → Stand mit Netz öffnen (Völker und Planungen gespeichert) → Menü „Übersicht“ (aktiv): unter dem Stand „Heute“ mit dem Volk → „Durchsicht erfassen“ öffnet das Formular → eigenes Mittel und Lagerposten mit Mindestbestand 1 ml ohne Bestand → Übersicht zeigt den Hinweis „Mindestbestand“ mit Link auf `/inventory` → mit aktivem Service Worker ohne Netz neu laden: „Ohne Netz – Stand vom …“, das Volk unter „Heute“ aus dem Schnappschuss, „Hinweise gibt es nur mit Netz.“. Alle Projekte teilen sich die Testperson: der Ablauf sucht nur seinen Stand und sein Mittel |
| `imkerei/verlauf` | Stand und Volk anlegen → zwei abgeschlossene Durchsichten mit Stärke vor 20 und vor 5 Tagen über die API (`POST /api/inspections`) → Volk neu laden: Abschnitt „Verlauf“ mit „12 Monate“ gewählt, Diagramm „Volksstärke“ als `svg` mit Rolle `img` (Titel und Beschreibung), keine waagerechte Scrollleiste → „Als Tabelle zeigen“ öffnet die Tabelle mit Spalte „Stärke“ und zwei Zeilen → Zeitraum „Alle“ |
| `imkerei/lageplan` | Stand mit drei Völkern anlegen → Volk 1 im Formular nur per Tastatur (Tab bis „Reihe“, „1“, Tab, „2“, Enter) auf Reihe 1 / Platz 2 → Volk zeigt „Reihe 1 · Platz 2“ → Volk 2 über die API (`PATCH /api/hives/{id}` mit `positionRow: 0, positionCol: 0`) links daneben, Volk 3 ohne Platz → Stand: „Liste“ gedrückt, „Lageplan“ setzt `?view=plan` → Volk 2 links von Volk 1 in derselben Reihe, Volk 3 unter „Ohne Platz“, jede Kachel mindestens 48 × 48 px, keine waagerechte Scrollleiste der Seite → Volk 3 über die API auf den Platz von Volk 1 (`0, 1`), neu laden: „2 Völker auf diesem Platz“, „Ohne Platz“ fehlt → `hives:<apiaryId>` hält die Plätze → `/hives` neu laden (damit der Stand nicht im Cache der Seite liegt) → Netz aus, ohne Neuladen über das Menü zum Stand: „Ohne Netz – Stand vom …“, „Lageplan“ aus dem Schnappschuss mit derselben Anordnung, kein „Bearbeiten“ |
| `imkerei/karte` | Stand anlegen → „Ort auf der Karte wählen“ (bis dahin keine Anfrage an den Kachel-Host) → Klick in die Karte setzt Marker, Breite und Länge → Anlegen → Stand-Seite mit Koordinaten → „Karte anzeigen“ (vorher keine weitere Kachel-Anfrage) zeigt Marker und „© OpenStreetMap-Mitwirkende“ mit Link; jede Kachel-Anfrage trägt den Origin des Moduls als `Referer` |
| `chat/grundablauf` | `/login` → Gesprächsliste mit Leiste (`signIn` in `flows/chat/steps.ts`) → „Neues Gespräch“: Suche „bernd“ findet Bernd Bienenfreund, Anna selbst steht nicht in der Liste → Klick öffnet `/c/:id` mit Bernd im Kopf → „Hallo Grundablauf <projekt>“ über „Senden“ schicken (in allen Projekten der Knopf) → steht als eigene Nachricht da, auch nach Neuladen → Menü „Optionen zum Gespräch“ nur per Tastatur (Enter öffnet, Fokus auf dem ersten Eintrag, Pfeile, Pos1 und Ende bewegen ihn, Escape schließt, Fokus zurück auf ⋮), kein Eintrag wird gewählt → am Handy „Zurück zu den Gesprächen“, am Desktop Liste und Verlauf nebeneinander; das Gespräch mit Bernd steht in der Liste → Menü „Weitere Optionen“ per Tastatur, „Abmelden“ mit Enter → „Abgemeldet aus dem Chat …“ mit „Wieder anmelden“. Alle Projekte sind Anna und landen im selben Gespräch mit Bernd (`POST /conversations/direct` ist idempotent): Der Ablauf sucht nur seine eigene Nachricht, prüft keine Ungelesen-Zahlen und schaltet nicht stumm. Abmelden beendet nur die Sitzung des eigenen Browser-Kontexts. Kein `networkidle`, der Ereignis-Stream bleibt offen |
| `core/anmelden` | neuer Kontext ohne Sitzung, Passkey der Einrichtung eingespielt → `/` leitet auf die Anmeldeseite → „Mit Passkey anmelden“ → Schreibtisch mit Navigation → „Profil und Einstellungen“ („Angemeldet als Erika Vorstand“) → „Abmelden“ → Anmeldeseite (nur die eigene Sitzung) |
| `core/schreibtisch` | Startseite `/`: Navigation mit „Schreibtisch“ aktiv, Abschnitt „Kacheln“ mit dem Hinweis „Noch keine Module …“ → ans Ende scrollen, Navigation bleibt sichtbar |
| `core/mitglieder` | `/verwaltung/mitglieder` mit den drei Testmitgliedern → Anna Beispiel öffnen: Vorname, Nachname, Eintrittsdatum vorbelegt → zurück zur Liste |
| `core/meine-daten` | `/konto/meine-daten`: Überschrift, Abschnitt „Datenauskunft“, „Auskunft anfordern“ sichtbar (nicht angefordert, sonst sähen die anderen Darstellungen eine laufende Auskunft) |
| `core/loeschungen` | `/verwaltung/loeschungen`: „Offen (n)“ mit dem Antrag („auf Antrag“), Verlauf |
| `core/rollen` | `/verwaltung/rollen`: admin mit „Alle Rechte …“ → Karte „Kassenprüfung“ mit Kennung `kassenpruefung` und dem Recht „Mitglieder lesen“ |
| `core/verarbeitungsverzeichnis` | `/verwaltung/verarbeitungsverzeichnis`: Überschrift „Verarbeitungsverzeichnis“, Abschnitt „Kern“ mit mindestens einer Verarbeitung, Abschnitt mit den Maßnahmen (TOM). Drucken und Herunterladen klickt der Ablauf nicht |
| `core/import` | `/verwaltung/import`: „Datei wählen“ mit „Automatisch erkennen“ → CSV mit Fehlerzeile → „Spalten zuordnen“ mit dem Vorschlag des Kerns, Abschnitt „Mit KI zuordnen“ (Status und Vorschlag per `page.route`, kein KI-Dienst wird erreicht) → Kopfzeile bestätigen → „Vorschlag holen“: zwei Felder mit „Vorschlag der KI“ → „Vorschau prüfen“ mit Fehlern, kein „Importieren“. Importiert und speichert nichts |
| `core/ki` | `/verwaltung/verein` → Kachel „KI“ → `/verwaltung/verein/ki`: „KI-Anbieter“, „Noch nichts eingerichtet …“, Schlüsselfeld leer, Aufgabe „Import: …“ angehakt, kein „Verbindung testen“ → „Bei einem Anbieter“, Land „Vereinigte Staaten“: Hinweis zur Drittlandübermittlung, Pflichtfeld „Garantie für die Übermittlung“ und Hinweis zu Art. 28 DSGVO → Land „Deutschland“: kein Garantiefeld → „Auftragsverarbeitungsvertrag liegt vor“ angehakt: Hinweis weg. Speichert nichts und testet keine Verbindung (kein KI-Dienst wird erreicht, das Verzeichnis der anderen Abläufe bleibt unverändert) |
| `core/mitteilungen` | `/einstellungen/benachrichtigungen`: „Auf diesem Gerät einschalten“ → Zustimmungsdialog, der Einwilligungssatz beschreibt „Erlauben“ → Escape. Dann antwortet die Geräteliste (per `page.route`) mit diesem Gerät ohne aktuelle Zustimmung: „Zustimmung nötig“ → „Zustimmen“ → Dialog mit dem Satz zur erneuten Zustimmung → Escape. „Erlauben“ klickt der Ablauf nicht (der Browser des Runners erreicht keinen Push-Dienst); weil die Headless-Shell Benachrichtigungen immer verweigert, sieht die Seite `Notification.permission` als „default“ |
| `sdk/nav` | Modul-Menü [`<vos-nav>`](../sdk/nav.md) auf der Prüfseite `/nav/` des Testkerns (Prüfseite mit Preflight-artigem Reset, Leiste volle Breite): 4 Ziele und „Mehr“, am Handy Bar unten über die volle Breite (letzter Absatz nach dem Scrollen ganz sichtbar), am Desktop Rail links unter der Leiste → „Mehr“ öffnen (Fokus auf dem ersten Link, am Handy bleibt Tab in der Fläche), Escape (Fokus zurück) → „Karte“ ohne Neuladen (die Seite bricht `vos-nav-navigate` ab) → „Einstellungen“ aus „Mehr“ normal laden, „Mehr“ trägt den Aktiv-Indikator |

Abläufe unter `flows/core/` laufen nur mit `--core`, nach der Einrichtung. Abläufe unter `flows/sdk/` prüfen die gemeinsamen Elemente des SDK auf den Prüfseiten des Testkerns. Sie gehören zu jedem Lauf, egal für welches Modul; `--flow sdk/<ablauf>` startet einen allein.

## Neuen Ablauf anlegen

1. Datei `web/e2e/flows/<modul>/<ablauf>.spec.ts`. Der Ablaufname ist der Pfad ohne `.spec.ts`, also `<modul>/<ablauf>`.
2. `test` und `expect` aus `../../src/check.ts` nehmen. Das Fixture `vos` sammelt die Befunde, `vos.check('<Schritt>')` prüft und fotografiert. **Regel: Jeder Dialog bekommt ein `vos.check`, solange er offen ist**, jede Variante (etwa Löschen, Verschieben, Absagen) für sich. Nur so prüft axe ihn mit; ein Dialog ohne `check` bleibt ungeprüft, und niemand merkt es.
3. Selektoren über Rolle und zugänglichen Namen (`getByRole`, `getByLabel`). Texte nie abschreiben, sondern aus der Locale-Datei holen: `texts('<paket>')` aus `src/i18n.ts` liest `web/<paket>/src/locales/de.json`. Für Namen mit Datum hilft `upToDate` in `flows/imkerei/steps.ts`. Aus `web/<modul>` wird sonst nichts importiert.
4. Daten legt der Ablauf selbst über die Oberfläche an, mit Namen, die Ablauf und Projekt enthalten: Alle Läufe teilen sich eine Datenbank und laufen parallel.
5. Ein neues Modul braucht in `scripts/browsercheck` einen Eintrag in `case $module` mit den Rechten der Testperson (leer nur ohne `provides.rights`), im Runner-Dockerfile und in `Dockerfile.dockerignore` seine Locale-Datei und einen Eintrag hier. Ruft es das Mitgliederverzeichnis nicht beim Start ab, braucht die Probe `-members-optional` (wie der Chat).
6. `cd web && pnpm --filter @vereinos/e2e typecheck` (macht auch `./scripts/check`), dann `./scripts/browsercheck --flow <ablauf>`.

`web/e2e` hat bewusst kein Skript `test`: `pnpm -r test` in `./scripts/check` startet Playwright nie. Die Logik des Berichts hat Unit-Tests ohne Browser (`pnpm --filter @vereinos/e2e unit`, läuft in `./scripts/check` mit).

**Versionen.** `@playwright/test` in `web/e2e/package.json` und der Tag des Runner-Images in `web/e2e/Dockerfile` müssen gleich sein. Zum Aktualisieren beide zusammen ändern, das Image per `docker pull` holen und den Digest mit `docker image inspect <image:tag> --format '{{index .RepoDigests 0}}'` eintragen.
