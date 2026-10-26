# Mitmachen

## Arbeitsumgebung

Eine von drei Möglichkeiten, alle gleichwertig:

1. **Lokal:** Go 1.27 und Git. Node 22 erst für die Oberfläche (`web/`).
2. **Nur Docker:** `./scripts/go-run` startet Go automatisch im offiziellen Image, wenn kein Go installiert ist.
3. **Devcontainer:** `.devcontainer/devcontainer.json` (VS Code, JetBrains, DevPod, Codespaces) – Go, Node und Claude Code sind dann installiert.

`./scripts/check` muss vor jedem Commit grün sein.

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
   git config --global user.email "<name>@noreply.codeberg.org"
   git config --global core.longpaths true
   ```
3. SSH-Schlüssel für diesen Rechner anlegen und den Inhalt von `~/.ssh/id_ed25519.pub` auf Codeberg unter *Einstellungen → SSH-/GPG-Schlüssel* eintragen:
   ```sh
   ssh-keygen -t ed25519 -C "windows-pc"
   ssh -T git@codeberg.org
   ```
4. Klonen – **nicht** in einen OneDrive-Ordner (Dateisperren, lange Pfade bei Worktrees):
   ```sh
   mkdir -p ~/code && cd ~/code && git clone git@codeberg.org:oerm/vereinos.git && cd vereinos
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
6. Codeberg-Token (optional, für Issues/Wiki per API): Datei `%USERPROFILE%\.config\codeberg-token` anlegen, Token hineinkopieren, dann in PowerShell als Benutzervariable setzen und Claude neu starten:
   ```powershell
   [Environment]::SetEnvironmentVariable("CODEBERG_TOKEN", (Get-Content "$env:USERPROFILE\.config\codeberg-token" -Raw).Trim(), "User")
   ```

Alternative: WSL 2 mit Ubuntu – dann gilt alles wie unter Linux.

### Auf einem zweiten Rechner weiterarbeiten

Alles, was zählt, liegt in Git: Code, Doku, `factory/backlog.md` (was als Nächstes kommt) und die Codeberg-Issues. Nicht mit umzieht:

- **Fabrik-Zustand** (`factory/board.json`, `factory/jobs/`, `.worktrees/`): lokal je Rechner. Laufende Jobs vor dem Wechsel mergen oder ihren Branch pushen; die Fabrik startet auf dem neuen Rechner mit leerem Board.
- **Kern-Daten** (`VOS_DATA_DIR` mit Datenbank und `core.key`): jede Entwicklungsinstanz richtet sich selbst ein. Nie zwischen Rechnern kopieren.
- **Claude-Gedächtnis und Verlauf:** gehören zum Rechner. Eine neue Sitzung liest `CLAUDE.md` und `factory/backlog.md` – Entscheidungen deshalb immer dort oder in `docs/` festhalten.
- **Codeberg-Token:** je Rechner neu ablegen (Schritt 6).

Vor dem Wechsel: `git status` sauber und `git push`. Auf dem anderen Rechner: `git pull`.

## Oberfläche

Die Oberfläche liegt in `web/` (pnpm-Workspace: `web/app` ist die App, `web/ui` das gemeinsame UI-Paket mit Material-3-Tokens). Go-Entwicklung braucht kein Node: Ohne Build liefert der Kern unter `/` eine Hinweisseite, und `./scripts/check` überspringt den Web-Schritt.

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

Regeln: Farben nur über die Tokens aus `web/ui` (keine `#hex`-, `rgb(`- oder Tailwind-Palettenklassen – ein Test prüft das), jeder Text über `web/app/src/locales/{de,en}.json`, keine Inline-Skripte oder -Styles (CSP `default-src 'self'`), keine Webfonts oder CDNs. Neue Pakete nur mit Begründung; `.npmrc` pinnt Versionen exakt.

## Claude Code im Team

Claude Code ist das Werkzeug, mit dem VereinOS gebaut wird. Damit alle mit derselben Grundlage arbeiten – egal auf welchem Rechner oder mit welchem Konto:

| Datei | In Git | Zweck |
| --- | --- | --- |
| `CLAUDE.md` | ja | Projektwissen und Konventionen |
| `.claude/settings.json` | ja | gemeinsame Rechte: was erlaubt ist, was nachfragt, was verboten ist |
| `.claude/agents/`, `.claude/skills/` | ja | Agenten und Skill der Softwarefabrik |
| `.claude/settings.local.json`, `CLAUDE.local.md` | nein | persönliche Ergänzungen |
| `factory/board.json`, `factory/jobs/`, `.worktrees/` | nein | lokaler Zustand der eigenen Fabrik |

Jeder nutzt sein eigenes Claude-Konto; Schlüssel und Zugangsdaten gehören nie ins Repository.

## Ablauf

1. **Issue** auf Codeberg – oder ein Eintrag in `factory/backlog.md`.
2. **Bauen** mit der Softwarefabrik (`/factory <feature>`, siehe `factory/README.md`) oder von Hand auf einem eigenen Branch.
3. **Prüfen:** Die Fabrik mergt, sobald kein Review-Befund „hoch“ oder „mittel“ offen ist. Was Bezahlung, Zugangsrechte, Nutzerdaten, Migrationen, Deployment oder Abhängigkeiten berührt, steht danach unter „Nachträglich prüfen“ in `factory/backlog.md` – ein Mensch sieht es sich an und hakt es ab. Was die Fabrik vorher anhält (`needs-human`), gibt ein Mensch mit `/factory approve <id>` frei.
4. **Teilen:** `main` pushen bzw. Pull Request auf Codeberg. Arbeiten mehrere parallel, vorher `git pull --rebase`.

Änderungen an `docs/architektur.md`, `LICENSE`, `SECURITY.md` und `.claude/` brauchen immer eine zweite Person.

## Neues Modul

Ordner `modules/<id>/` mit `module.json` (Schema: `sdk/module.schema.json`), README und Code. Das Modul muss die Pflicht-Endpunkte aus `docs/architektur.md` Abschnitt 4 haben. Prüfen mit `./scripts/check`.

## Übersetzen

Über Codeberg Translate (Weblate), sobald die Oberfläche steht. Quelle sind Deutsch und Englisch.
