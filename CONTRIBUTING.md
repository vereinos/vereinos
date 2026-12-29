# Mitmachen

## Ein Problem melden oder etwas vorschlagen

Du hast einen Fehler gefunden, eine Frage oder einen Wunsch? Dafür brauchst du keinen Code. Lege ein [Issue auf GitHub](https://github.com/vereinos/vereinos/issues) an: Das ist eine öffentliche Meldung im Projekt, für Fehler, Fragen oder Wünsche. Dafür brauchst du ein kostenloses GitHub-Konto. Ohne Konto schreibst du eine E-Mail an **kontakt@vereinos.org**. Sicherheitslücken meldest du nur per E-Mail an diese Adresse und nie öffentlich, siehe [`SECURITY.md`](SECURITY.md).

## Beitragen

Der Rest dieser Seite richtet sich an Menschen, die am Code oder an der Doku mitarbeiten.

1. **Issue:** Vorhandene Issues auf [GitHub](https://github.com/vereinos/vereinos/issues) lesen; für einen Fehler oder eine größere Änderung zuerst ein Issue anlegen und abstimmen.
2. **Forken** auf GitHub, den eigenen Fork klonen und einen Branch anlegen (`git switch -c <thema>`).
3. **Bauen und prüfen:** Einrichtung siehe [Arbeitsumgebung](#arbeitsumgebung); vor jedem Commit muss `./scripts/check` grün sein.
4. **Committen:** Commit-Nachrichten, Code und Kommentare auf Englisch, Dokumentation unter `docs/` auf Deutsch (alle Konventionen, für Menschen wie für Claude Code: [`CLAUDE.md`](CLAUDE.md), Abschnitt „Konventionen“).
5. **Pull Request** (ein Änderungsvorschlag am Code) gegen `main` auf GitHub, mit Verweis auf das Issue.

Wo eine Änderung bewusst etwas verbietet oder eng regelt, gehört der Grund an Ort und Stelle: kurz in der Oberfläche, ausführlich in der Hilfe ([Erklärt, warum](docs/erklaert-warum.md)).

Beiträge stehen unter der [EUPL-1.2](LICENSE), der Lizenz des Projekts. Sicherheitslücken nicht als Issue oder Pull Request, sondern wie in [`SECURITY.md`](SECURITY.md) beschrieben melden. Claude Code ist erlaubt, aber nicht nötig; wie der Maintainer damit arbeitet, steht unter [Maintainer und Softwarefabrik](#maintainer-und-softwarefabrik).

## Arbeitsumgebung

Eine von drei Möglichkeiten, alle gleichwertig:

1. **Lokal:** Go 1.27 und Git. Node 22 erst für die Oberfläche (`web/`).
2. **Nur Docker:** `./scripts/go-run` startet Go automatisch im offiziellen Image, wenn kein Go installiert ist.
3. **Devcontainer:** `.devcontainer/devcontainer.json` (VS Code, JetBrains, DevPod, Codespaces) – Go, Node und Claude Code sind dann installiert.

`./scripts/check` muss vor jedem Commit grün sein.

Das Repository hat zwei Go-Module: das Wurzelmodul `vereinos.org/vereinos` und das SDK `vereinos.org/vereinos/sdk` in `sdk/` (eigenes `go.mod`, nur Standardbibliothek; die Wurzel bindet es per `replace` auf `./sdk` ein). `go test ./...` in der Wurzel sieht das SDK nicht; dessen Tests laufen mit `./scripts/go-run go -C sdk test ./...` (Teil von `./scripts/check`, ebenso `go -C sdk vet ./...`).

### Windows 11

Claude Code nutzt unter Windows die Git Bash; die Skripte unter `scripts/` laufen dort unverändert.

1. In PowerShell installieren:
   ```powershell
   winget install --id Git.Git -e
   winget install --id GoLang.Go -e
   ```
   Für die Oberfläche außerdem Node und pnpm (pnpm über npm, nicht über `corepack enable` – das braucht unter Windows Administratorrechte):
   ```powershell
   winget install --id OpenJS.NodeJS.LTS -e
   ```
   Danach PowerShell neu öffnen und `npm install -g pnpm` ausführen. pnpm holt sich die in `web/package.json` festgelegte Version selbst. Docker ist nicht nötig, wenn Go installiert ist.
2. Git einrichten (einmalig, in Git Bash):
   ```sh
   git config --global user.name "<name>"
   git config --global user.email "<id>+<name>@users.noreply.github.com"
   git config --global core.longpaths true
   ```
3. SSH-Schlüssel für diesen Rechner anlegen und den Inhalt von `~/.ssh/id_ed25519.pub` auf GitHub unter *Settings → SSH and GPG keys* eintragen:
   ```sh
   ssh-keygen -t ed25519 -C "windows-pc"
   ssh -T git@github.com
   ```
4. Klonen – **nicht** in einen OneDrive-Ordner (Dateisperren, lange Pfade bei Worktrees):
   ```sh
   mkdir -p ~/code && cd ~/code && git clone git@github.com:vereinos/vereinos.git && cd vereinos
   ./scripts/check
   ```
   Mit Oberfläche (danach prüft `./scripts/check` auch sie):
   ```sh
   (cd web && pnpm install --frozen-lockfile && pnpm build)
   ./scripts/check
   ```
   Kern starten (eigener Datenordner; beim ersten Start steht der Einmal-Code für `/einrichten` in der Ausgabe), dann <http://localhost:8300> öffnen – Windows Hello dient als Passkey:
   ```sh
   VOS_PUBLIC_URL=http://localhost:8300 VOS_DATA_DIR="$HOME/vereinos-daten" go run -buildvcs=true ./core/cmd/vos-core
   ```
   Dieselben Schritte in PowerShell (Windows PowerShell 5 kennt kein `&&`, daher einzeln; immer zuerst ins Repo wechseln):
   ```powershell
   cd $HOME\code\vereinos
   cd web; pnpm build; cd ..
   $env:VOS_PUBLIC_URL = "http://localhost:8300"; $env:VOS_DATA_DIR = "$HOME\vereinos-daten"
   go run -buildvcs=true ./core/cmd/vos-core
   ```
   Nach `git pull` oder einem Merge: Oberfläche neu bauen und den Kern neu starten (Strg+C, dann `go run` erneut); neue Migrationen laufen beim Start. Mit `-buildvcs=true` zeigt der Kern auf der Startseite und unter `/vos/health` den Stand als `dev+<commit>` (`.dirty` bei nicht committeten Änderungen); ohne das Flag steht dort nur `dev`.
5. In der Claude-App (Code) den Ordner `C:\Users\<name>\code\vereinos` öffnen.
6. GitHub-CLI (optional, für Issues und Pull Requests aus der Kommandozeile): `winget install --id GitHub.cli -e`, dann `gh auth login` und Claude neu starten. Die Anmeldung legt `gh` selbst ab; ein Token gehört nicht in Dateien im Repository.

Alternative: WSL 2 mit Ubuntu – dann gilt alles wie unter Linux.

### Module mit Oberfläche unter Docker Desktop

Nur für die Entwicklung, unter Windows 11 oder macOS mit Docker Desktop. Unix-Sockets reichen dort nicht in die VM; darum spricht das Relay der Module hier TCP auf 127.0.0.1, und Supervisor und Kern schalten das ausdrücklich ein (Hintergrund, Ports und Grenzen: [Supervisor, „Relay über TCP“](docs/supervisor.md#module-mit-oberfläche-relay-über-tcp)). Alles liegt in einem eigenen Ordner `~/vos-dd`, der Kern läuft auf Port 8310; die normale Instanz (Port 8300, `~/vereinos-daten`) bleibt unberührt. Die Oberfläche muss gebaut sein (`cd web && pnpm build`). Befehle für Git Bash im Repo; unter macOS ohne `.exe` und statt `"$(cygpath -w …)"` einfach den Pfad.

1. Supervisor für Windows und das Relay für Linux bauen (die Linux-Datei läuft im Container; `go build` nimmt die Architektur des Rechners, die zu Docker Desktop passt):
   ```sh
   mkdir -p ~/vos-dd/s ~/vos-dd/catalog/hallo ~/vos-dd/hallo
   go build -o ~/vos-dd/vos-supervisor.exe ./core/cmd/vos-supervisor
   GOOS=linux CGO_ENABLED=0 go build -o ~/vos-dd/vos-supervisor-linux ./core/cmd/vos-supervisor
   ```
2. Testmodul `hallo` anlegen: ein busybox-httpd mit einer Seite, ohne Internet:
   ```sh
   printf '%s\n' 'FROM busybox' "RUN mkdir /www && echo 'Hallo aus dem Modul' > /www/index.html" \
     'CMD ["httpd", "-f", "-p", "3000", "-h", "/www"]' > ~/vos-dd/hallo/Dockerfile
   docker build -t localhost/vos-hallo:2026.10.0 ~/vos-dd/hallo
   cat > ~/vos-dd/catalog/hallo/module.json <<'JSON'
   {
     "id": "hallo", "version": "2026.10.0", "name": { "de": "Hallo", "en": "Hello" },
     "image": "localhost/vos-hallo", "ingress": { "port": 3000, "path": "/" },
     "permissions": [], "database": "", "resources": { "memory_mb": 64, "cpu": 0.5 }, "egress": false
   }
   JSON
   ```
3. Supervisor starten (erstes Fenster); er warnt „development only“:
   ```sh
   ~/vos-dd/vos-supervisor.exe serve --socket "$(cygpath -w ~/vos-dd/s/s.sock)" --dir "$(cygpath -w ~/vos-dd/state)" \
     --catalog "$(cygpath -w ~/vos-dd/catalog)" --no-pull --allow-rootful --allow-unverified-peer \
     --dev-relay-ports 18400 --relay-binary "$(cygpath -w ~/vos-dd/vos-supervisor-linux)"
   ```
4. Kern starten (zweites Fenster); auch er warnt „development only“. Beim ersten Start steht der Einmal-Code für `/einrichten` in der Ausgabe:
   ```sh
   VOS_ADDR=127.0.0.1:8310 VOS_PUBLIC_URL=http://localhost:8310 VOS_DATA_DIR="$(cygpath -w ~/vos-dd/core)" \
     VOS_SUPERVISOR_SOCKET="$(cygpath -w ~/vos-dd/s/s.sock)" VOS_DEV_RELAY_PORTS=18400 go run -buildvcs=true ./core/cmd/vos-core
   ```
5. Vorprobe: Erreicht ein Container über `host.docker.internal` den Loopback des Rechners? Davon hängt der Rückweg vom Modul zum Kern ab:
   ```sh
   docker run --rm --add-host host.docker.internal:host-gateway busybox wget -qO- http://host.docker.internal:8310/vos/health
   ```
   Kommt keine Antwort, funktioniert die Oberfläche trotzdem, der Rückweg aber nicht; dann bitte ein Issue mit Betriebssystem und Version von Docker Desktop.
6. Unter <http://localhost:8310/verwaltung/module> das Modul `hallo` hinzufügen. „Öffnen“ zeigt „Hallo aus dem Modul“.
7. Rückweg prüfen: Discovery mit `issuer` = `http://localhost:8310`, die Mitgliederliste ist dort nicht erreichbar (`404`):
   ```sh
   docker exec vos-hallo-hallo-1 wget -qO- http://core:8080/.well-known/openid-configuration
   docker exec vos-hallo-hallo-1 wget -qO- http://core:8080/api/v1/members   # meldet 404 Not Found
   ```
8. `netstat -an | grep 1840` zeigt nur `127.0.0.1:18400` (Relay) und `127.0.0.1:18401` (Kern), nichts auf `0.0.0.0`.
9. Modul in der Oberfläche entfernen: Danach sind beide Ports zu (`netstat` wie oben), und `docker network ls` zeigt kein `vos-relay-hallo`.

Aufräumen: beide Fenster mit Strg+C beenden, `docker image rm localhost/vos-hallo:2026.10.0`, die Relay-Images unter `docker image ls vos-relay` löschen, dann `rm -rf ~/vos-dd`.

### Auf einem zweiten Rechner weiterarbeiten

Alles, was zählt, liegt in Git: Code, Doku, `factory/backlog.md` (was als Nächstes kommt) und die GitHub-Issues. Nicht mit umzieht:

- **Fabrik-Zustand** (`factory/board.json`, `factory/jobs/`, `.worktrees/`): lokal je Rechner. Laufende Jobs vor dem Wechsel mergen oder ihren Branch pushen; die Fabrik startet auf dem neuen Rechner mit leerem Board.
- **Kern-Daten** (`VOS_DATA_DIR` mit Datenbank und `core.key`): jede Entwicklungsinstanz richtet sich selbst ein. Nie zwischen Rechnern kopieren.
- **Claude-Gedächtnis und Verlauf:** gehören zum Rechner. Eine neue Sitzung liest `CLAUDE.md` und `factory/backlog.md` – Entscheidungen deshalb immer dort oder in `docs/` festhalten.
- **GitHub-Anmeldung:** je Rechner neu mit `gh auth login` (Schritt 6).

Vor dem Wechsel: `git status` sauber und alles per Pull Request in `main` (`factory/tools/land`). Auf dem anderen Rechner: `git pull`.

## Befehle

`vos-core`, `vos` und `vos-supervisor` folgen derselben Regel: `-h`, `--help` oder `help` als einziges Argument zeigt die Hilfe mit Exit 0, ebenso `-h` oder `--help` direkt nach einem Unterbefehl (`vos members --help`). Das bloße `help` gilt nur auf oberster Ebene: nach einem Unterbefehl kann es ein Argument sein, etwa die Modul-ID in `vos-supervisor stop help` oder `vos-core module-health help`. Ein unbekannter Befehl meldet `<programm>: unknown command "<x>"` auf stderr (`vos` meldet einen Befehl ohne nötigen Unterbefehl als `vos: missing subcommand for "<x>"`), darunter die Hilfe oder der Hinweis auf sie, mit Exit 2. Wer einen Befehl ergänzt, hält sich daran und deckt es im Tabellentest des Programms ab.

## Oberfläche

Die Oberfläche liegt in `web/` (pnpm-Workspace: `web/app` ist die App, `web/ui` das gemeinsame UI-Paket mit Material-3-Tokens). Die Oberfläche eines Moduls liegt in seinem Ordner unter `modules/<id>/web` und gehört zum selben Workspace; `pnpm` ruft man trotzdem immer in `web/` auf. Go-Entwicklung braucht kein Node: Ohne Build liefert der Kern unter `/` eine Hinweisseite, und `./scripts/check` überspringt den Web-Schritt.

Voraussetzung: Node 22 und pnpm (`corepack enable` aktiviert die in `web/package.json` festgelegte pnpm-Version; alternativ `npm install -g pnpm`).

```sh
cd web
pnpm install --frozen-lockfile   # Abhängigkeiten exakt nach pnpm-lock.yaml
pnpm dev                         # http://localhost:5173 mit Hot Reload; /vos/* und /api/* gehen an den Kern auf 127.0.0.1:8300
pnpm typecheck && pnpm test      # TypeScript und vitest (macht ./scripts/check automatisch, sobald web/node_modules existiert)
pnpm build                       # schreibt nach core/internal/webui/static/ (von Git ignoriert)
cd ..
./scripts/go-run go run ./core/cmd/vos-core   # Kern mit eingebetteter Oberfläche auf http://localhost:8300/
```

Für `pnpm dev` muss der Kern parallel laufen (zweites Terminal), und zwar mit `VOS_PUBLIC_URL=http://localhost:5173`: Anmeldung (Passkeys) und CSRF-Schutz akzeptieren nur die eingestellte öffentliche Adresse. Aus demselben Grund die Oberfläche über `http://localhost:…` öffnen, nicht über `127.0.0.1` (siehe [Konfiguration](docs/konfiguration.md#öffentliche-adresse)). Beim ersten Start ohne Konto steht der Einmal-Code für `/einrichten` in der Ausgabe des Kerns. Nach `pnpm build` den Kern neu starten bzw. neu bauen, denn die Oberfläche wird beim Kompilieren eingebettet.

Abläufe einer Modul-Oberfläche im echten Browser (360 px und Desktop, hell und dunkel, CSP, Konsole, axe) prüft `./scripts/browsercheck`, nur mit Docker; Abläufe liegen in `web/e2e/flows/` (siehe [Browserprüfung](docs/browserpruefung.md)).

Ein Test, der einzeln grün und im Gesamtlauf rot ist, lässt sich mit `scripts/flaky-repeat <paket> <testdatei>` wiederholt und unter Last laufen (siehe [Tests unter Last](docs/tests-unter-last.md)).

Regeln: Farben nur über die Tokens aus `web/ui` (keine `#hex`-, `rgb(`- oder Tailwind-Palettenklassen – ein Test prüft das), jeder Text über `web/app/src/locales/{de,en}.json`, keine Inline-Skripte oder -Styles (CSP `default-src 'self'`), keine Webfonts oder CDNs. Neue Pakete nur mit Begründung; `.npmrc` pinnt Versionen exakt.

## Maintainer und Softwarefabrik

### Claude Code im Team

Claude Code ist das Werkzeug, mit dem VereinOS gebaut wird. Damit alle mit derselben Grundlage arbeiten – egal auf welchem Rechner oder mit welchem Konto:

| Datei | In Git | Zweck |
| --- | --- | --- |
| `CLAUDE.md` | ja | Projektwissen und Konventionen |
| `.claude/settings.json` | ja | gemeinsame Rechte: was erlaubt ist, was nachfragt, was verboten ist |
| `.claude/agents/`, `.claude/skills/` | ja | Agenten und Skill der Softwarefabrik |
| `.claude/settings.local.json`, `CLAUDE.local.md` | nein | persönliche Ergänzungen |
| `factory/board.json`, `factory/jobs/`, `.worktrees/` | nein | lokaler Zustand der eigenen Fabrik |

Jeder nutzt sein eigenes Claude-Konto; Schlüssel und Zugangsdaten gehören nie ins Repository.

### Ablauf

1. **Issue** auf GitHub – oder ein Eintrag in `factory/backlog.md`.
2. **Bauen** mit der Softwarefabrik (`/factory <feature>`, siehe `factory/README.md`) oder von Hand auf einem eigenen Branch.
3. **Prüfen:** Die Fabrik mergt, sobald kein Review-Befund „hoch“ oder „mittel“ offen ist. Was Bezahlung, Zugangsrechte, Nutzerdaten, Migrationen, Deployment oder Abhängigkeiten berührt, steht danach unter „Nachträglich prüfen“ in `factory/backlog.md` – ein Mensch sieht es sich an und hakt es ab. Was die Fabrik vorher anhält (`needs-human`), gibt ein Mensch mit `/factory approve <id>` frei.
4. **Teilen:** nur per Pull Request auf GitHub; `main` wird nie direkt gepusht. Die Fabrik macht das mit `factory/tools/merge-job`, Kleinkram des Maintainers geht mit `factory/tools/land` (siehe `factory/README.md`, „Pull Requests“). Arbeiten mehrere parallel, vorher `git pull --ff-only`.

**Anmeldung von `gh` für die Fabrik.** `merge-job` und `land` rufen `gh` auf und lesen dessen Anmeldung nie. Der Maintainer meldet sich mit einem feinen Token (fine-grained personal access token) an: nur dieses Repository; Rechte *Contents* lesen und schreiben, *Pull requests* lesen und schreiben, *Actions* lesen (*Metadata* lesen kommt von selbst). Keine *Administration*, keine *Workflows*: Pull Requests, die `.github/workflows/` ändern, mergt der Maintainer deshalb im Browser, das Werkzeug nennt die Adresse. Anmelden mit `gh auth login --with-token` (Token einfügen, nicht in eine Datei im Repo legen). Findet das Werkzeug den Pflicht-Check nicht über die Regeln von `main`, hilft `git config vos.prCheck <Name des Checks>`.

Änderungen an `docs/architektur.md`, `LICENSE`, `SECURITY.md`, `.claude/` und den übrigen Pfaden in `.github/CODEOWNERS` (`sdk/`, `packaging/`, `.github/`) brauchen die ausdrückliche Freigabe des Maintainers und eine Zeile unter „Nachträglich prüfen“ in `factory/backlog.md`, solange es nur einen Maintainer gibt. Sobald eine zweite Person mitprüft, gilt dafür wieder das Vier-Augen-Prinzip.

Jeder Pull Request und jeder Push auf `main` durchläuft auf GitHub die Prüfung `check` (`.github/workflows/check.yml`); dieselben Schritte laufen lokal mit `./scripts/ci` (Linux mit Docker). Auf GitHub laufen die Teile nebeneinander, jeder in einem eigenen Job; `check` ist nur grün, wenn jeder Teil erfolgreich war. Einen Teil allein startet `./scripts/ci <Teil>`:

| Teil | Inhalt |
|---|---|
| `go` | gofmt, vet, Tests (Wurzel, `sdk`, `templates/module`); auch `./scripts/check go` |
| `extras` | Fuzz-Tests, Tests mit Werkzeugen des Rechners (`ssh-keygen`, `git`), `fab scan`, Modul-Manifeste, veröffentlichte Modul-Digests gegen den Git-Verlauf, i18n, Datenbank des Kerns ohne `/tmp` (`./scripts/readonlycheck`), Shell-Skripte; auch `./scripts/check extras` |
| `windows` | vet und Bau für Windows |
| `web-app` | `web/ui`, `web/topbar`, `web/app`, `web/e2e`: Typen, Tests, Bau |
| `web-module` | die Oberflächen der Module: Typen, Tests, Bau |

Ein neuer Teil gehört in `scripts/ci`, als Job in `check.yml` und dort ins `needs` von `check`; ein neues Paket in `web/pnpm-workspace.yaml` in genau eine der Paketlisten in `scripts/ci`. `packaging/workflow_test.go` prüft beides.

### Wiki pflegen

Das [Wiki auf GitHub](https://github.com/vereinos/vereinos/wiki) hat kurze Seiten für Vereinsleitungen. Ihre Quelle liegt in `docs/wiki/`; `scripts/wiki-sync` spiegelt sie ins Wiki. Nur der Maintainer führt es ohne `--dry-run` aus, nie ein Agent oder die Fabrik.

**Einmalig im Browser**, bevor es das Wiki-Repo gibt:

1. Das Repo auf GitHub öffnen, oben **Settings** (Einstellungen) wählen.
2. Im Bereich **Features** den Haken bei **Wikis** setzen.
3. Oben den Reiter **Wiki** öffnen und **Create the first page** klicken.
4. Irgendeinen Text eintragen und **Save page** klicken. Erst jetzt gibt es das Wiki-Repo; die nächste Spiegelung ersetzt die Seite.

**Spiegeln** auf `main`, ohne offene Änderungen und mit veröffentlichtem Stand: Dein `HEAD` muss schon im `main` irgendeines deiner Remotes stecken, egal wie es heißt (`origin`, `github` …). Das Skript schaut dafür nur auf den Stand deines letzten Push oder Fetch, nicht ins Netz; sonst meldet es „Dein Stand ist noch nirgends veröffentlicht. Erst pushen.“ Das Skript ist ausführbar, ein `sh` davor ist nicht nötig. Vorher prüft das Skript `docs/wiki/` mit `fab scan` auf Geheimes und Privates. Zuerst ansehen, was sich ändern würde:

```sh
scripts/wiki-sync --dry-run
```

Erwartet: eine Liste der Seiten, `A` heißt neu, `M` geändert, `D` entfernt. Etwa so:

```text
 Installation.md | 2 +-
 1 file changed, 1 insertion(+), 1 deletion(-)
M	Installation.md
```

Ist nichts zu tun, steht dort nur:

```text
Wiki ist aktuell
```

Dann übertragen:

```sh
scripts/wiki-sync
```

Erwartet: dieselbe Liste und eine Frage. Gib `j` ein und drück Enter:

```text
Ins Wiki übertragen? [j/N] j
Wiki übertragen (<commit>)
```

Der Wiki-Commit entsteht immer unter `VereinOS <kontakt@vereinos.org>`, nie unter deinem Namen oder deiner Adresse; eine eigene Git-Identität brauchst du dafür nicht.

**Anderes Ziel.** Das Ziel, das Remote (die Git-Adresse des Wikis), ist `git@github.com:vereinos/vereinos.wiki.git`; das Skript erreicht es mit deinem SSH-Schlüssel. Ein anderes Remote, etwa einen eigenen SSH-Host-Alias, gibst du mit `scripts/wiki-sync <remote>` oder `VOS_WIKI_REMOTE=<remote>` an; er kommt nicht ins Repo. Adressen mit Zugangsdaten (`https://name:passwort@…`) lehnt das Skript ab.

Meldet es, dass sich das Wiki nicht klonen lässt, fehlt meist Schritt 2 oder 4 oben.

Hinweise:

- Seiten nur unter `docs/wiki/` ändern. Was jemand im Wiki-Editor ändert, überschreibt die nächste Spiegelung.
- Beim Release die Versionsnummer im Befehl in `docs/wiki/Installation.md` prüfen; ein Test vergleicht sie mit `docs/installation.md`.
- In `docs/wiki/` kein eigenes README anlegen: Jede `.md`-Datei dort wird zur Wiki-Seite.

## Neues Modul

Den kleinsten Anfang zeigt die [Modul-Vorlage](templates/module/README.md): nur Standardbibliothek und SDK, Pflicht-Endpunkte, Konformitätstest. Ein Modul in diesem Repository liegt im Ordner `modules/<id>/` mit `module.json` (Schema: `sdk/module.schema.json`), README und Code. Das Modul muss die Pflicht-Endpunkte aus `docs/architektur.md` Abschnitt 4 haben. Prüfen mit `./scripts/check`. Wer ein Modul außerhalb dieses Repositorys baut und Vereinen über einen eigenen signierten Katalog anbietet, folgt [Module anbieten](docs/module-anbieten.md).

Das Image eines Moduls enthält `/LICENSE`, `/NOTICE` (Herkunft, übernommene Vorlagen) und `/LICENSE-3RD-PARTY` mit den Lizenztexten aller Go-Module und npm-Pakete darin, dazu `/sbom.cdx.json` (CycloneDX); Vorbild sind `modules/chat/Dockerfile` und `modules/imkerei/Dockerfile` (`pnpm list --prod --json --depth Infinity --filter @vereinos/<id>` in der Node-Stufe, `go run ./packaging/notices go <programm> npm <liste>` und `go run ./packaging/sbom -name vos-<id> … go <binary> npm <liste> -lock <pnpm-lock.yaml>` in der Go-Stufe; `Dockerfile.dockerignore` lässt `packaging/notices` und `packaging/sbom` durch). Die Stufen vor `FROM scratch` laufen mit `FROM --platform=$BUILDPLATFORM`, Go baut mit `GOOS=linux GOARCH=$TARGETARCH` und `-ldflags "-s -w -buildid="`: So baut `scripts/release` amd64 und arm64 ohne Emulation und reproduzierbar.

## Images per Digest

Dieser Abschnitt samt „Modul-Image festlegen“ und „Katalog signieren“ betrifft vor allem den Maintainer; für einen Beitrag ist er nicht nötig.

Jedes Image, das ein Bau, ein Test oder ein Skript zieht, steht mit Digest da (`name:tag@sha256:…`): `FROM`-Zeilen der Dockerfiles, `*_IMAGE=`, `docker run`, `docker create` und `docker pull` in `scripts/`, `COPY --from=` und `RUN --mount=from=` mit einem Image, `image:`-Zeilen und `docker run` in `.github/workflows/` und `scripts/ci`, die Image-Konstanten in `core/internal/supervisor` – auch `scripts/go-run`. Ein verschobener Tag bringt so keinen fremden Code unbemerkt in Bau oder Tests. `packaging/digest_test.go` (läuft in `./scripts/check`) schlägt bei einer Referenz ohne `@sha256:` fehl; Ausnahmen sind nur `scratch` sowie Namen und Nummern von Bau-Stufen.

Aktualisieren, bewusst und in einem eigenen Commit:

```sh
docker pull golang:1-alpine
docker image inspect golang:1-alpine --format '{{index .RepoDigests 0}}'
```

Den Digest an allen Stellen mit demselben Image eintragen (`grep -rn 'golang:1-alpine@' scripts modules core web/e2e .github`; die CI nutzt `scripts/go-run`) und das Datum im Kommentar daneben anpassen. `golang:1.27` steht mit demselben Digest in `scripts/release` (`GO_IMAGE`) und in den Build-Stufen von `modules/chat/Dockerfile` und `modules/imkerei/Dockerfile`; diese drei gemeinsam ändern. Bei `scripts/release` gehören `BUILDINFO` und ein Probelauf (`./scripts/release --no-publish <version>`) dazu, beim Playwright-Image die Version in `web/e2e/package.json` (siehe `docs/browserpruefung.md`).

### Modul-Image festlegen

Die Images der Module im Katalog zieht der Supervisor nur per Digest ([Supervisor-Schnittstelle, Katalog](docs/supervisor-schnittstelle.md#katalog)). `scripts/release` baut und veröffentlicht die Images aller Module mit `image` und erzeugt die Datei selbst (`dist/<version>/module-images.json`, über `packaging/write-pins`; `docs/installation.md`, Modul-Images). Weicht sie von `packaging/module-images.json` ab, übernimmt der Maintainer sie danach per Pull Request – das Skript sagt es am Ende, ändert den Checkout aber nicht.

Für ein Modul, das zwischen zwei Releases neu veröffentlicht wird (etwa für den signierten Katalog), bleibt der Handweg: den Digest des Multi-Arch-Index in `packaging/module-images.json` eintragen, in einem eigenen Pull Request. Die Modul-Images liegen öffentlich in der GitHub Container Registry (`ghcr.io/vereinos/vereinos-<id>`), wie der Code auf GitHub; bis 2026.12.4 lagen sie bei Codeberg.

```sh
docker buildx imagetools inspect ghcr.io/vereinos/vereinos-imkerei:2026.10.1 --format '{{json .Manifest.Digest}}'
```

```json
{
  "imkerei": {"version": "2026.10.1", "digest": "sha256:<64 hex>"}
}
```

**Wann die Modulversion steigt:** bei jeder Änderung an einer Bau-Eingabe des Moduls, also an einem Pfad in `modules/<id>/Dockerfile.inputs` (der Ordner des Moduls samt README und `module.json`, aber auch gemeinsame Teile wie `go.mod`/`go.sum`, `sdk/vosauth`, `packaging/notices`, `packaging/sbom`, `web/ui/src`, `web/package.json`, `web/pnpm-lock.yaml`). Die Zeit des letzten solchen Commits ist die `SOURCE_DATE_EPOCH` des Images (`docs/installation.md`, Modul-Images); jede solche Änderung ändert also den Digest, und `scripts/release` bricht ab, solange die alte Version schon veröffentlicht ist. Ausgenommen sind nur Tests und Testdaten, die `Dockerfile.dockerignore` aus dem Bau hält. Commits anderswo (`core/`, `docs/`, `factory/`) brauchen keine neue Modulversion. Ein neues Modul mit Image braucht seine `Dockerfile.inputs`; liest der Bau einen neuen Pfad (neues `COPY`), gehört er dort hinein – `packaging/epoch_test.go` schlägt sonst fehl. Ein neues `BUILDKIT_IMAGE` in `scripts/release` ändert die Digests aller Module, ohne dass sich eine Bau-Eingabe ändert: Dann steigen alle Modulversionen.

Ein Modul je Zeile, nach ID sortiert, genau in dieser Form: `packaging/write-catalog` liest die Datei beim Bau des Pakets ohne JSON-Parser. `packaging/pins_test.go` (läuft in `./scripts/check`) prüft Form, Modul-ID, Version gegen `modules/<id>/module.json` und das Digest-Format. Wer die `version` in `module.json` erhöht, muss den Eintrag mitziehen oder bis zur Veröffentlichung entfernen; solange ein Image fehlt, fehlt auch sein Eintrag.

### Katalog signieren

Neue Modul-Versionen kommen auch ohne neues Paket auf die Server, als signierter Katalog ([Supervisor-Schnittstelle, Signierter Katalog](docs/supervisor-schnittstelle.md#signierter-katalog)). Der Maintainer baut und signiert ihn auf seinem Rechner aus `modules/*/module.json` und `packaging/module-images.json`, nur aus eingetragenen Pins:

```sh
./scripts/catalog-sign dist/vereinos-catalog.json                               # Schlüssel ~/.ssh/vereinos-release
./scripts/catalog-sign dist/vereinos-catalog.json ~/.ssh/vereinos-release.pub   # Schlüssel im ssh-agent
```

Das Skript braucht OpenSSH 8.1 oder neuer, Docker und einen vollständigen Klon: Aus einem Teilklon (Partial Clone, `extensions.partialclone`, `remote.<name>.promisor` oder `remote.<name>.partialclonefilter` gesetzt) signiert es nicht (Exit-Code 1), denn ein präparierter Teilklon startet beim Nachholen fehlender Objekte einen Befehl aus seiner Konfiguration. Diese Prüfung liest nur die Git-Einstellungen und hängt nicht von der Git-Version ab. Zusätzlich setzt das Skript `GIT_NO_LAZY_FETCH=1`; Git wertet die Variable seit den Sicherheits-Releases vom 14.05.2024 aus (2.39.4, 2.40.2, 2.41.1, 2.42.2, 2.43.4, 2.44.1, 2.45.1 und neuer oder mit zurückportierter Korrektur der Distribution), ältere Versionen ignorieren sie stillschweigend. Nur signieren, wenn keine Fabrik-Jobs laufen. Es ist gebaut wie `scripts/release-sign` und

- prüft, dass der öffentliche Schlüssel in `packaging/allowed_signers` mit dem Namensraum `vereinos-catalog` steht (sonst Exit-Code 1 mit Fingerabdruck und fertiger Zeile; die Zeile wirkt auf einem Server erst mit einem Paket, das sie enthält);
- schreibt `{"format":1,"publisher":"vereinos","issued":"<jetzt, UTC>","modules":[…]}` mit je Pin ID, Version, Digest und dem ganzen `module.json`; eine Pin-Version, die nicht zu `module.json` passt, gibt Exit-Code 1, eine leere `module-images.json` Exit-Code 2;
- lehnt einen Pin für ein Modul aus `packaging/unreleased-modules` ab (Exit-Code 1, wie `packaging/write-catalog`);
- liest die **Untergrenze** aus `packaging/catalog-floor`, eine Zeile `<version> <commit>` (zurzeit `2026.11.14 9a174209…`): die älteste Kernversion, deren Supervisor den Katalog annehmen muss, und der volle Commit ihres Tags. Fehlt die Datei oder der Tag `v<untergrenze>`, oder zeigt der Tag auf einen anderen Commit (verschobener Tag, manipulierter Klon), endet es mit Exit-Code 1 und signiert nichts (in einem flachen Klon ohne Tags zuerst `git fetch --tags`);
- holt bei jedem Lauf den Tag in ein frisches Repository in einem neuen Arbeitsordner unter `$TMPDIR` (ohne Einstellungen, Attribute und Ersatzobjekte des Checkouts und dieses Benutzers; git prüft dabei jedes Objekt gegen seinen Hash), packt dort die Quellen **dieses Commits** (nicht des Tag-Namens) aus, löscht den Ordner bei jedem Ende wieder und übersetzt daraus `vos` und `vos-supervisor` im Go-Image von `scripts/go-run` (Quellen nur lesbar, feste Go-Umgebung ohne Einstellungen dieses Rechners). Dafür braucht es **Docker**; ohne Docker bricht es ab, denn der Code des Tags soll nie auf dem Rechner laufen, auf dem der Release-Schlüssel bereitliegt;
- prüft jedes festgelegte Manifest mit dem `vos module validate` dieses Commits, in einem Container ohne Netz, ohne Capabilities, mit nur lesbarem Wurzeldateisystem und nur lesbaren Kopien der Manifeste. Ein Manifest, das dort durchfällt, **lässt es weg** und meldet es auf stderr, etwa
  `catalog-sign: left out spenden 2026.11.14: needs a core newer than 2026.11.14: manifest: json: unknown field "self_service"`
  (bei einem unbekannten Feld oder Recht; sonst `refused by the core 2026.11.14`), am Ende mit einer Zeile `… 2 of 3 pinned modules signed, 1 left out` und in der Erfolgszeile auf stdout mit `left out: spenden 2026.11.14 (…)`. Der Exit-Code bleibt 0. Fällt jedes Manifest durch, Exit-Code 2 ohne Dateien. Abbrechen statt Weglassen gibt es nicht, ebenso keine Option, die Prüfung zu überspringen;
- baut den Katalog danach aus den **Originalen** in `modules/` und `packaging/module-images.json`, nicht aus den geprüften Kopien, und bricht mit Exit-Code 1 ab, wenn sich Pins, ein Manifest oder `allowed_signers` seit dem Start geändert haben (SHA-256 vor und nach der Prüfung, der Probe und dem Bau des Katalogs);
- signiert mit `ssh-keygen -Y sign -n vereinos-catalog` (Passphrase fragt `ssh-keygen`, das Skript liest den privaten Schlüssel nie) und prüft sofort mit `ssh-keygen -Y verify`;
- spielt eine Kopie des signierten Katalogs zur **Probe** mit dem `vos-supervisor catalog import` dieses Commits und dessen `packaging/allowed_signers` in einen Wegwerf-Zustandsordner ein, ebenfalls im Container ohne Netz. So prüft der Code, der auf den ältesten Servern läuft, Inhalt und Schlüssel. Signierter Katalog und Signatur dürfen sich dabei nicht ändern (SHA-256 vorher und nachher);
- legt erst nach bestandener Probe beide Dateien an den Zielort, zuerst die `.sig`, dann die `.json`, jeweils per Umbenennen aus einer Kopie im selben Ordner. Scheitert vorher irgendetwas, auch durch Ctrl-C, bleibt ein schon vorhandener Katalog am Zielort unverändert, und es bleibt keine halbe Datei liegen.

Jeder Lauf übersetzt die beiden Programme des Tags neu (mit dem Go-Cache von `scripts/go-run` wenige Sekunden; ohne Cache lädt der erste Lauf die Go-Module des Tags über `proxy.golang.org`, geprüft gegen dessen `go.sum`).

**Restrisiko: aus einem frischen Klon signieren.** Wer den Checkout oder dessen `.git` ändern kann, ändert, was signiert wird: Pins, Manifeste, `packaging/catalog-floor`, das Skript selbst. `git status` zeigt nicht alles davon, etwa Konfiguration, Attribute in `.git/info/attributes`, Ersatzobjekte (`git replace`) und Hooks. Deshalb aus einem frischen Klon von GitHub signieren, der außerhalb der Fabrik-Ordner liegt und in dem keine Agenten arbeiten, nicht aus dem Arbeits-Checkout. Der Tag `v<untergrenze>` wird dabei gegen den Commit in `packaging/catalog-floor` geprüft. Den gemeinsamen Go-Modul-Cache prüft das Skript vor dem Bau mit `go mod verify`. Den gemeinsamen Build-Cache, den auch Läufe aus Fabrik-Worktrees beschreiben, prüft Go nicht. Ein vergifteter Eintrag kann aber höchstens dazu führen, dass Prüfung und Probe fälschlich bestehen und alte Server den Katalog ablehnen. Eine fremde Signatur entsteht so nicht, denn die Programme des Tags sehen weder Schlüssel noch Signatur. Ein eigener Build-Cache je Lauf würde den Bau von etwa 2 auf 9 Sekunden verlängern, auch in `./scripts/check`.

**Weggelassene Module gehören in den Release-Hinweis.** Ein weggelassenes Modul bekommen Installationen unter dem Kern, den sein Manifest braucht, erst nach einem Kern-Update – auch dessen Sicherheitskorrekturen. Server mit neuerem Kern bekommen es über ihr nächstes Paket bzw. ihren Paket-Katalog. Stand das Modul schon in einem früheren signierten Katalog, gilt auf einer alten Installation nach dem Import des neuen Katalogs wieder der ältere Eintrag ihres Paket-Katalogs: Eine schon installierte neuere Version bleibt installiert und läuft weiter, bekommt aber kein Update mehr angeboten, bis der Kern aktualisiert ist; gab es das Modul nur im signierten Katalog, verschwindet es dort ganz aus dem Katalog, eine installierte Version läuft weiter (`docs/installation.md`, Neue Modul-Versionen ohne neues Paket). Deshalb nennt der Hinweis zum Katalog jedes weggelassene Modul: „<Modul> <Version> braucht Kern <X> oder neuer: erst den Kern aktualisieren, dann den Katalog einspielen.“

**Untergrenze anheben.** Nur per Pull Request, der `packaging/catalog-floor` (Version und Commit aus `git rev-parse 'v<X>^{commit}'`) und den Test `TestCatalogFloor` ändert, und nur zusammen mit einem Hinweis in den Release-Notizen: „Installationen unter <X>: erst den Kern aktualisieren, dann den Katalog einspielen.“ Anheben lohnt sich, wenn ein wichtiges Modul sonst dauerhaft weggelassen würde. Die Untergrenze ist eine Zusage zur Betriebsfähigkeit älterer Installationen, keine zu Sicherheitsupdates (`SECURITY.md`).

Herausgegeben werden `vereinos-catalog.json` und `vereinos-catalog.json.sig` zusammen. Jeder neue Katalog braucht ein späteres `issued` als der vorige, sonst lehnen ihn die Server ab; das Skript setzt die aktuelle Zeit. Nur für Tests ersetzen `VOS_CATALOG_ROOT` das Repository, `VOS_ALLOWED_SIGNERS` die `allowed_signers` (auch die des Tags für die Probe), `VOS_CATALOG_FLOOR_VALIDATE` das `vos module validate` und `VOS_CATALOG_FLOOR_IMPORT` den `vos-supervisor` des Tags; die Ersatzbefehle laufen ohne Container. Ist eine davon gesetzt, verweigert das Skript jeden Schlüssel aus `packaging/allowed_signers` des Repositorys (Exit-Code 2): vorher anhand des öffentlichen Schlüssels, nachher anhand der Signatur selbst (`ssh-keygen -Y find-principals`), dann ohne Dateien am Zielort. Mit Testvariablen signierte Dateien nie aufbewahren: Wird der Schlüssel später in `allowed_signers` eingetragen, wären sie gültig. `TestCatalogSign` in `core/internal/supervisor` nutzt eigens erzeugte Schlüssel und läuft in `./scripts/check` mit dem `ssh-keygen` des Systems; der Teiltest `floor tag` nutzt den echten Tag (Docker nötig) und wird in einem Klon ohne den Tag übersprungen.

## Lizenzhinweise der Fremdteile

`packaging/notices` (Go, nur Standardbibliothek, wird nicht ausgeliefert) schreibt `LICENSE-3RD-PARTY`: je Go-Modul und npm-Paket die Dateien im Wurzelverzeichnis, deren Name mit `LICENSE`, `LICENCE`, `COPYING`, `NOTICE` oder `PATENTS` beginnt, dazu die Lizenz der Go-Standardbibliothek. Die Texte kommen aus dem Modul-Cache und `node_modules`, nicht aus einer gepflegten Liste.

```sh
./scripts/go-run go run ./packaging/notices go ./core/cmd/vos-core
(cd web && pnpm list --prod --json --depth Infinity --filter @vereinos/app) >.cache/npm.json
./scripts/go-run go run ./packaging/notices npm .cache/npm.json
```

Hat ein Fremdteil keine Lizenzdatei, bricht der Generator mit Exit-Code 1 und Name und Version ab. Dann zuerst prüfen, ob eine neuere Version die Datei mitbringt; sonst eine begründete Ausnahme in `packaging/notices/exceptions.txt` eintragen (Name, Lizenz, Begründung, Fundstelle des Texts).

## SBOM

`packaging/sbom` (Go, nur Standardbibliothek, wird nicht ausgeliefert) schreibt eine SBOM im Format CycloneDX 1.6 (JSON) für ein Programm: die Go-Module aus `go version -m` der gebauten Binaries (mehrere Architekturen werden vereinigt, `=>`-Ersetzungen gelten) und die npm-Pakete aus `pnpm list` mit SHA-512 aus dem Lockfile; mit `deb <paket>` außerdem Debian-Pakete, deren Dateien das Programm zur Laufzeit nutzt (bei `vos-supervisor` `busybox-static` für das Terminal), als `pkg:deb/debian/<paket>` ohne Version. Gleiche Eingaben ergeben dieselben Bytes.

```sh
./scripts/go-run go build -o .cache/vos ./core/cmd/vos
./scripts/go-run go run ./packaging/sbom -name vos -version dev -time "$(git log -1 --format=%ct)" go .cache/vos
./scripts/go-run go run ./packaging/sbom -name vos-core -version dev -time 0 npm .cache/npm.json -lock web/pnpm-lock.yaml
```

Exit-Code 1 bei kaputter Eingabe (Binary ohne Build-Info, kaputtes JSON), 2 bei falschem Aufruf.

## Übersetzen

Quelltexte schreiben wir auf Deutsch und Englisch, alle weiteren Sprachen kommen über [Codeberg Translate](https://translate.codeberg.org) (Weblate). Dabei sind die Hauptoberfläche `web/app`, der Chat `modules/chat/web`, die Imkerei `modules/imkerei/web`, die Topbar `web/topbar`, die ersten Go-Texte des Kerns (`core/internal/i18n/locales`: Test-Mail, Auskunftsbericht, Verarbeitungsverzeichnis) und die eingebaute Hilfe (`docs/hilfe`); Module ohne TypeScript-Oberfläche, die übrigen Go-Texte des Kerns und die der Module folgen.

**Dateien:** `web/<paket>/src/locales/<code>.json` (`app`, `topbar`), `modules/<id>/web/src/locales/<code>.json` (`chat`, `imkerei`) und `core/internal/i18n/locales/<code>.json` (Kern, in Go eingebettet) im Format i18next JSON v4, verschachtelt. Es gibt in jedem Paket eine Datei je EU-Amtssprache und `zh-Hans` (Chinesisch, vereinfacht); die Liste steht in `web/ui/src/lib/languages.ts` (`LANGUAGES`) und in `scripts/i18ncheck`. Eine neue Sprache beginnt als `{}`. Fehlende oder leere Texte zeigt die Oberfläche auf Englisch, nie als Schlüssel; der Kern (`i18n.T`) fällt auf Englisch, dann Deutsch zurück. Platzhalter heißen `{{name}}`, Plurale `<schlüssel>_one`, `_other` und je nach Sprache `_zero`, `_two`, `_few`, `_many`.

**Hilfe:** `docs/hilfe/<code>/<seite>.md`, Markdown, in Go eingebettet. Quelle sind `de/` und `en/`; weitere Sprachen haben keine Platzhalterdateien, Weblate legt eine Seite aus der Vorlage `en/` an, sobald jemand sie übersetzt. Fehlt eine Seite in einer Sprache, liefert der Kern sie auf Englisch, dann auf Deutsch, Seite für Seite; `lang` in der Antwort nennt die gelieferte Sprache. Überschriften `## Titel {#id}` behalten ihre `{#id}`: Die Oberfläche verlinkt darauf.

**Prüfung:** `./scripts/check` ruft `go run ./scripts/i18ncheck web/app/src/locales modules/chat/web/src/locales modules/imkerei/web/src/locales modules/beitraege/web/src/locales modules/spenden/web/src/locales modules/finanzen/web/src/locales web/topbar/src/locales core/internal/i18n/locales` auf und bricht ab bei

- Schlüsseln nur in `de.json` oder nur in `en.json` und bei leeren Texten in diesen beiden,
- Schlüsseln einer anderen Sprache, die `en.json` nicht kennt (zusätzliche Pluralformen sind erlaubt, wenn `<schlüssel>_other` in Englisch existiert),
- Platzhaltern, die nicht genau denen des englischen Texts entsprechen (auch für Deutsch),
- ungültigem JSON, Werten außer Text und Objekt und unbekannten Sprachcodes.

Am Ende steht die Abdeckung je Sprache, z. B. `pl 0 %`.

### Codeberg Translate einrichten

Codeberg Translate ist nur das Übersetzungs-Werkzeug, ein eigener Dienst. Das Projekt selbst mit Code, Issues und Releases liegt auf GitHub.

Einmalig durch einen Menschen mit Admin-Rechten am GitHub-Repository:

1. In Codeberg Translate ein Projekt `VereinOS` anlegen; Website ist das GitHub-Repository.
2. Je Paket eine Komponente anlegen, Quelle ist das Git-Repository (`https://github.com/vereinos/vereinos.git`, Branch `main`). Die weiteren Komponenten können die erste als Quelle nutzen (`weblate://vereinos/web-app`), damit Weblate das Repository nur einmal klont.

   | Komponente | Dateimaske | Monolinguale Basisdatei und Vorlage für neue Übersetzungen |
   |---|---|---|
   | `web-app` | `web/app/src/locales/*.json` | `web/app/src/locales/en.json` |
   | `web-chat` | `modules/chat/web/src/locales/*.json` | `modules/chat/web/src/locales/en.json` |
   | `web-imkerei` | `modules/imkerei/web/src/locales/*.json` | `modules/imkerei/web/src/locales/en.json` |
   | `web-topbar` | `web/topbar/src/locales/*.json` | `web/topbar/src/locales/en.json` |
   | `core` | `core/internal/i18n/locales/*.json` | `core/internal/i18n/locales/en.json` |

   Für alle JSON-Komponenten gleich:
   - Dateiformat: **i18next JSON file v4**
   - Quellsprache Englisch; neue Sprachen nur auf Anfrage, denn der Code muss in der festen Liste stehen
   - Sprachcode-Stil: **BCP 47** (ergibt z. B. `pt`, `zh-Hans`)
   - Sprachfilter: `^(?!de$).*$`, damit Deutsch nicht in Weblate bearbeitet wird
   - Lizenz der Übersetzungen: die Projektlizenz **EUPL-1.2**; Beitragende stimmen ihr in Weblate zu
3. Für die Hilfe eine Komponente je Seite im Format **Markdown file** (`markdown`, ab Weblate 5.0). Sie entstehen über das Add-on **Component discovery** an der ersten Komponente:
   - Dateimaske: `docs/hilfe/(?P<language>[^/]+)/(?P<component>[^/]+)\.md`
   - Monolinguale Basisdatei und Vorlage für neue Übersetzungen: `docs/hilfe/en/{{ component }}.md`
   - Name der Komponente: `hilfe-{{ component }}`; Dateiformat Markdown file
   - Quellsprache, Sprachcode-Stil, Sprachfilter `^(?!de$).*$` und Lizenz wie oben
4. Schreiben nur über Pull Requests: Push-URL auf einen Fork oder einen eigenen Branch **`weblate`** setzen und unter „Versionskontrolle“ die Pull-Request-Integration für GitHub wählen. Weblate bekommt keinen Schreibzugriff auf `main` (Lieferkette, CRA).
5. Im GitHub-Repository unter Settings → Webhooks einen Webhook auf `https://translate.codeberg.org/hooks/github/` anlegen (Content type `application/json`, Ereignis Push), damit Weblate neue Texte aus `main` sofort holt.
6. Den Pull Request von `weblate` prüft ein Mensch; `./scripts/check` muss grün sein.

### Regeln

- `de.json` und `en.json` sowie `docs/hilfe/de/` und `docs/hilfe/en/` ändern wir nur per Pull Request im Code, nie in Weblate.
- Maschinelle Übersetzung (z. B. DeepL in Weblate) nur als Vorschlag, den ein Mensch prüft. Nie automatisch übernehmen, keine maschinellen Übersetzungen ins Repository.
- Jedes Paket hat eine eigene Liste `OFFERED` (`web/app/src/i18n.ts`, `modules/chat/web/src/i18n.ts`, `modules/imkerei/web/src/i18n.ts`, `web/topbar/src/i18n.ts`). Nur diese Sprachen wählt die Oberfläche aus der Browser-Sprache, in der Hauptoberfläche stehen nur sie zur Auswahl (Einstellungen, Einrichtungsassistent); sonst gilt Englisch. Eine Sprache kommt in einem Paket dazu, wenn `scripts/i18ncheck` für sie mindestens **90 %** meldet; das trägt ein Mensch von Hand ein, ebenso das Entfernen, wenn sie dauerhaft darunter fällt.
- Übersetzungen sind fremder Inhalt: Sie werden nie als HTML gerendert, und die Prüfung lässt nur Text zu. Hilfe-Markdown rendert der Kern ohne Raw-HTML; ein Go-Test in `docs/hilfe` (läuft in `./scripts/check`) lehnt eine übersetzte Seite ab, deren Ordner kein Sprachcode ist, die es in `en/` nicht gibt, deren `##`-IDs nach Menge oder Reihenfolge von `en` abweichen, die Raw-HTML oder Bilder enthält oder ein Linkziel, das nicht auch in der `en`-Seite steht.
