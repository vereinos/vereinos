# CLAUDE.md

Anleitung für Claude Code (und Menschen) in diesem Repository. Gilt für alle Entwickler – persönliche Einstellungen gehören in `.claude/settings.local.json` oder `CLAUDE.local.md` (beide nicht in Git).

## Was das ist

VereinOS: Open-Source-Plattform für Vereine in Europa. Schlanker Go-Kern, viele kleine Module als eigene Container. **Lies `docs/architektur.md`, bevor du etwas Größeres änderst.** Leitplanken in dieser Reihenfolge: Stabilität, Sicherheit, Performance, Ressourcen, Datensparsamkeit.

## Befehle

```sh
./scripts/check                     # alles prüfen: gofmt, vet, Tests, Modul-Manifeste – muss vor jedem Commit grün sein
./scripts/go-run go test ./...      # Go-Befehle; ohne lokales Go automatisch im Docker-Image golang:1-alpine
./scripts/go-run gofmt -w core      # formatieren
./scripts/go-run go run ./core/cmd/vos-core          # Kern starten (127.0.0.1:8300, VOS_ADDR ändert das); mit lokalem Go: go run -buildvcs=true … zeigt den Commit als Version (dev+<commit>)
./scripts/go-run go run ./core/cmd/vos module validate modules/*/module.json
go run ./factory/serve              # Fabrik-Dashboard auf http://127.0.0.1:8765/dashboard.html
factory/tools/new-job "<Titel>"     # Fabrik-Job anlegen; dazu set-status, merge-job, land, archive (factory/README.md, „Werkzeuge“)
./scripts/go-run go run ./factory/tools/fab scan    # Fabrik-Dateien auf Geheimes und Privates prüfen (Teil von ./scripts/check)
./scripts/browsercheck              # Modul-Oberfläche im Browser prüfen (nur Docker): 360 px/Desktop, hell/dunkel, CSP, Konsole, axe; Exit 0/1/2, Bericht in .cache/browsercheck/ (docs/browserpruefung.md)
./scripts/browsercheck --core       # dasselbe für die Kern-Seiten am echten vos-core (Einrichtung mit Passkey eines virtuellen Authenticators)
./scripts/release 2026.10.0         # Release bauen (nur Docker): .deb für amd64/arm64, install.sh, SHA256SUMS in dist/<version>/ (docs/installation.md)

# Oberfläche (Node 22, pnpm; Workspace in web/, Details in CONTRIBUTING.md)
# pnpm immer in web/ aufrufen, nicht mit -C web: sonst nimmt Corepack die falsche pnpm-Version
cd web && pnpm install              # einmalig; danach prüft ./scripts/check auch Typen und Tests der Oberfläche
cd web && pnpm dev                  # Vite auf http://localhost:5173, /vos geht an den Kern auf 127.0.0.1:8300
cd web && pnpm build                # baut nach core/internal/webui/static/ (nicht in Git), danach Kern neu starten
cd web && pnpm test                 # vitest; pnpm typecheck für TypeScript
```

Läuft auf Linux, macOS und Windows (Git Bash). Einrichtung je System: `CONTRIBUTING.md`. Offene Einrichtungsschritte stehen oben in `factory/backlog.md`.

Neue Sitzung: zuerst `docs/projektfuehrung.md`, dann `factory/stand.md` lesen (Stand, offene Punkte, Entscheidungen).

## Aufbau

```
core/cmd/vos-core      Kern-Server            core/internal/<paket>   Kern-Pakete (nicht von Modulen importierbar)
core/cmd/vos           CLI                    sdk/                    Modul-Vertrag (Schema, Verträge)
modules/<id>/          ein Modul je Ordner: Go-Code, module.json, Oberfläche in web/
web/                   Kern-Oberfläche (app), ui, topbar, e2e; pnpm-Workspace, auch für modules/<id>/web
factory/               Softwarefabrik         docs/                   Architektur, Wiki-Quellen
packaging/             Debian-Paket, systemd-Units, install.sh
```

## Konventionen

- **Go:** Standardbibliothek zuerst. Neue Abhängigkeit nur mit Begründung im Commit (Lieferkette, CRA). `log/slog` für Logs, `net/http` mit Zeitlimits, Fehler mit `%w` einpacken. Tabellengetriebene Tests neben dem Code.
- **Module:** sprechen nur über die Kern-API (`sdk/`), nie über Kern-Pakete, fremde Datenbanken oder Docker. Pflicht-Endpunkte `/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records`.
- **Personenbezogene Daten:** nie in Logs; jede Datenart mit Zweck und Löschfrist; vor KI-Aufrufen pseudonymisieren.
- **Oberfläche:** Material-3-Tokens aus `web/ui`, keine festen Farben; jeder Text über i18n (Quelle de + en); Assistenten haben „Später“ und „Jetzt nicht“.
- **Sprache:** Code, Bezeichner, Kommentare und Commit-Nachrichten auf Englisch; Dokumentation unter `docs/` auf Deutsch.
- **Kommentare:** nur wenn das Warum nicht offensichtlich ist.
- **Versionen:** Kalenderversion `YYYY.M.N` (wie Stockkarte).

## Zusammenarbeit

- Features laufen über die Softwarefabrik: `/factory <feature>` (siehe `factory/README.md`). Jeder Job hat Branch `factory/<id>` und Worktree `.worktrees/<id>`. `factory/board.json` und die Job-Berichte kommen beim Merge geschwärzt in Git; `factory/scan-private.txt` nie.
- Kleine Korrekturen ohne Fabrik: eigener Branch, `./scripts/check`, Pull Request auf GitHub (im Hauptcheckout: `factory/tools/land <Branch>`).
- **Nie direkt auf `main` pushen**, kein `--force`, kein Bypass: nach `main` kommt alles per Pull Request. Branches pushen nur `factory/tools/merge-job` und `factory/tools/land` (nach ihren Prüfungen); sonst nie pushen ohne ausdrückliche Bitte.
- Geheimnisse (Schlüssel, Passwörter, `.env`) nie lesen, ausgeben oder committen.
- **Befehle einfach halten:** kurze Einzelbefehle statt langer Ketten mit Variablen. Veröffentlichende Befehle nie in eigene Skriptdateien verpacken.
