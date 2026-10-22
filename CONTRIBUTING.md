# Mitmachen

## Arbeitsumgebung

Eine von drei Möglichkeiten, alle gleichwertig:

1. **Lokal:** Go 1.27 und Git. Node 22 erst für die Oberfläche (`web/`).
2. **Nur Docker:** `./scripts/go-run` startet Go automatisch im offiziellen Image, wenn kein Go installiert ist.
3. **Devcontainer:** `.devcontainer/devcontainer.json` (VS Code, JetBrains, DevPod, Codespaces) – Go, Node und Claude Code sind dann installiert.

`./scripts/check` muss vor jedem Commit grün sein.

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
3. **Prüfen:** Was die Fabrik eskaliert (Bezahlung, Zugangsrechte, Nutzerdaten, Deployment), sieht sich ein Mensch an und gibt es mit `/factory approve <id>` frei.
4. **Teilen:** `main` pushen bzw. Pull Request auf Codeberg. Arbeiten mehrere parallel, vorher `git pull --rebase`.

Änderungen an `docs/architektur.md`, `LICENSE`, `SECURITY.md` und `.claude/` brauchen immer eine zweite Person.

## Neues Modul

Ordner `modules/<id>/` mit `module.json` (Schema: `sdk/module.schema.json`), README und Code. Das Modul muss die Pflicht-Endpunkte aus `docs/architektur.md` Abschnitt 4 haben. Prüfen mit `./scripts/check`.

## Übersetzen

Über Codeberg Translate (Weblate), sobald die Oberfläche steht. Quelle sind Deutsch und Englisch.
