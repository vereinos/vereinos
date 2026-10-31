# Softwarefabrik

Claude Code baut Features in einer festen Schleife. Jede Station ist ein Subagent mit einer klaren Aufgabe und einer eigenen Ausgabedatei.

```
Feature ─▶ spec-writer ─▶ builder ─▶ ┌ reviewer-security ┐ ─▶ approver ─┬▶ merge nach main
            (opus)        (opus)     │ reviewer-ux       │    (opus)    └▶ needs-human
                            ▲        │ reviewer-ui       │
                            └────────┤ reviewer-code     │  höchstens 2 Nacharbeitsrunden
                       Änderungen    └───────────────────┘
```

## Benutzen

In Claude Code im Repo:

```
/factory Mitglieder als CSV exportieren     neuen Job starten
/factory next 3                             drei Einträge aus backlog.md parallel
/factory approve <id>                       eskalierten Job nach Prüfung mergen
/factory status                             Übersicht
```

Dashboard: `go run ./factory/serve` im Repo-Wurzelverzeichnis (Linux, macOS, Windows; braucht lokales Go), dann <http://127.0.0.1:8765/dashboard.html>.

## Dateien

| Datei | Wer schreibt |
| --- | --- |
| `.claude/skills/factory/SKILL.md` | Orchestrator-Anleitung (die Schleife) |
| `.claude/agents/<rolle>.md` | ein Subagent je Station |
| `factory/backlog.md` | Menschen; der Orchestrator markiert `[~]`/`[x]` |
| `factory/board.json` | **nur** der Orchestrator (nicht in Git, lokal je Entwickler) |
| `factory/jobs/<id>/` | `spec.md`, `build.md`, `review-<lens>-<runde>.md`, `decision.md` – je Agent nur seine Datei (nicht in Git) |
| `factory/dashboard.html` | liest `board.json` und die Job-Dateien |

## Browserprüfung

`./scripts/browsercheck [--module imkerei] [--flow <name>]` startet das echte Modul-Image hinter dem echten Ingress des Kerns (Testkern) und klickt die Abläufe aus `web/e2e/flows/` in Chromium durch; Exit 0 grün, 1 Befunde, 2 Prüfung lief nicht, Bericht `report.md` (siehe [docs/browserpruefung.md](../docs/browserpruefung.md)).

## Regeln

- Jeder Job hat Branch `factory/<id>` und Worktree `.worktrees/<id>`; nach dem Merge wird beides entfernt. So laufen mehrere Jobs gleichzeitig, ohne sich zu stören.
- Gemergt wird nur auf sauberes `main` (Änderungen an `backlog.md` sind erlaubt), nacheinander, nach erneuter Prüfung mit dem aktuellen `main`.
- Gemergt wird automatisch, sobald kein Review-Befund „hoch“ oder „mittel“ offen ist (Entscheidung 2026-10-26). Berührt ein Job Bezahlung, Zugangsrechte, Nutzerdaten, Migrationen, Deployment oder Abhängigkeiten, steht er danach unter „Nachträglich prüfen“ in `backlog.md`, bis ein Mensch ihn abhakt. Offene Spec-Fragen, ein gescheiterter Build, rote Prüfungen nach dem Merge von `main` und offene Befunde nach drei Runden gehen weiter vorher an einen Menschen.
- Die Fabrik pusht nie. Nach dem Merge entscheidet ein Mensch über `git push`.
