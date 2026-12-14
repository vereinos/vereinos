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
| `factory/stand.md` | der Orchestrator am Ende jeder Sitzung: die eine Übergabedatei (Stand, offene Punkte, Entscheidungen) |
| `factory/backlog.md` | Menschen; der Orchestrator markiert `[~]`/`[x]` (über `factory/tools`) |
| `factory/board.json` | **nur** der Orchestrator über `factory/tools`; Archiv in Git |
| `factory/jobs/<id>/` | `spec.md`, `build.md`, `review-<lens>-<runde>.md`, `decision.md` – je Agent nur seine Datei. Archiv: nach dem Merge kommen alle `*.md` außer älteren Review-Runden geschwärzt in Git, der Rest bleibt lokal |
| `factory/scan-allow.txt` | Ausnahmen für die Prüfung auf Privates, je Zeile mit Grund |
| `factory/scan-private.txt` | private Begriffe für die Prüfung, **nicht in Git** (Vorlage `scan-private.example`) |
| `factory/dashboard.html` | liest `board.json` und die Job-Dateien |

## Werkzeuge

Der Orchestrator legt Jobs an, setzt den Status und mergt nur mit diesen Werkzeugen. Sie laufen im Hauptcheckout und in jedem Worktree (sie finden das Hauptverzeichnis über `git rev-parse --git-common-dir`) und rufen `fab` über `./scripts/go-run` auf, brauchen also kein lokales Go.

| Aufruf | Wirkung |
| --- | --- |
| `factory/tools/new-job "<Titel>" [--match <Backlog-Text>] [--migration NNNN]` | prüft `main`, erzeugt die id, Worktree und Branch, Job-Ordner, Board-Eintrag (`spec`, Runde 1), Backlog-Zeile `[~] … (job <id>)`; gibt die id aus |
| `factory/tools/set-status <id> <status> [round=N] [reviews.<lens>=ok\|changes\|skip\|null] [note=…] [decision=…]` | Board-Eintrag ändern; ungültige Werte werden abgelehnt |
| `factory/tools/merge-job <id> [--review "<Kategorien>"] [--closes <Nr>] [--push]` | der Merge-Ablauf aus SKILL.md in einem Schritt, mit Prüfung auf Privates vor dem Merge, vor dem Abschluss-Commit und vor dem Push (Dateistand und Geschichte: jeder Commit samt Binärdateien und Konfliktauflösungen, Nachrichten, Autor und Committer, Dateinamen; immer mit der Liste aus dem Hauptcheckout); schlägt ein Schritt fehl, steht der Job auf `needs-human` mit Notiz. Nach einem Fehler hinter dem Merge erledigt ein erneuter Aufruf die übrigen Schritte |
| `factory/tools/archive <id>… \| --all [--dry-run]` | Job-Berichte schwärzen, prüfen und mit `git add -f` vormerken (`--all` committet selbst) |
| `go run ./factory/tools/fab …` | Dateiarbeit dahinter: `board`, `backlog`, `id`, `select`, `scan` (`fab` ohne Argumente zeigt die Hilfe). Board und Backlog schreibt es unter einer Sperre (`factory/.fab.lock`), gleichzeitige Aufrufe warten bis zu 10 s; bleibt die Sperre nach einem Absturz liegen, den Ordner löschen |

Ein Beispiel:

```sh
id=$(factory/tools/new-job "Mitglieder als CSV exportieren" --match "als CSV")
# … Stationen laufen, der Orchestrator setzt den Status:
factory/tools/set-status "$id" review round=1
factory/tools/merge-job "$id" --review "Nutzerdaten"
# merge-job: <id> gemergt als 1a2b3c4
```

## Prüfung auf Privates

Das Repository ist öffentlich, und was einmal gepusht ist, bleibt. `./scripts/check` ruft deshalb `fab scan` auf. Geprüft werden `factory/board.json`, alle `*.md` unter `factory/` außerhalb von `jobs/` und in `jobs/` genau die Auswahl, die archiviert wird. Gesucht wird nach:

- privaten Schlüsseln (PEM- und PGP-Blöcke samt Inhalt, auch ohne END-Zeile; echte age-Schlüssel) und Tokens bekannter Dienste,
- Zuweisungen wie `password=`, `GITEA_TOKEN=` oder `api_key:` mit einem langen Wert, `Authorization:`-Zeilen und Bearer-Tokens (Platzhalter wie `${TOKEN}` oder `<token>` zählen nicht),
- E-Mail-Adressen (außer `example.org/.com/.net` und den Endungen `.example`, `.test`, `.invalid`, `.localhost`),
- privaten IPv4-Adressen (außer den Beispielbereichen der Dokumentation, Netzangaben wie `10.0.0.0/8` und Versionsnummern nach „v“ oder „Version“),
- Pfaden in Heimatverzeichnisse (geschwärzt wird der ganze Name bis zum nächsten Pfadtrenner) und in Arbeitsordner von Claude-Code-Sitzungen,
- den Begriffen aus `factory/scan-private.txt` (Klarname, Domains, Hostnamen; Groß- und Kleinschreibung egal).

Ausgabe je Treffer: `Datei:Zeile:Spalte Art` und höchstens drei Zeichen des Werts. Exit 0 sauber, 1 Treffer, 2 Fehler (zum Beispiel eine Ausnahme ohne Grund). `fab scan --redact` ersetzt jeden Treffer durch `[geschwärzt]`; ein zweiter Lauf ändert nichts mehr. `fab scan` findet die private Liste im aktuellen Verzeichnis, über `VOS_SCAN_PRIVATE` oder im Hauptcheckout (aus einem Worktree; nur mit lokalem Go, im Docker-Image fehlt git). Fehlt sie, ist sie leer oder enthält sie nur die Beispielwerte, prüft `scan` nur die allgemeinen Muster und sagt das. Mit `--require-private` (so rufen `archive` und `merge-job` es auf) ist das ein Fehler mit Exit 2. `--private-only` prüft nur die privaten Begriffe: `merge-job` nutzt das für Code und andere Dateien des Merges außerhalb von `factory/`, deren Testdaten die allgemeinen Muster treffen würden.

Ein Treffer, der stehen bleiben darf, kommt mit Grund in `factory/scan-allow.txt`, zum Beispiel:

```
email-domain noreply.codeberg.org # Commit-Adressen von Codeberg
```

## Browserprüfung

`./scripts/browsercheck [--module imkerei] [--flow <name>]` startet das echte Modul-Image hinter dem echten Ingress des Kerns (Testkern) und klickt die Abläufe aus `web/e2e/flows/` in Chromium durch; Exit 0 grün, 1 Befunde, 2 Prüfung lief nicht, Bericht `report.md` (siehe [docs/browserpruefung.md](../docs/browserpruefung.md)).

## Regeln

- Jeder Job hat Branch `factory/<id>` und Worktree `.worktrees/<id>`; nach dem Merge wird beides entfernt. So laufen mehrere Jobs gleichzeitig, ohne sich zu stören.
- Gemergt wird nur auf sauberes `main` (Änderungen an `backlog.md` und `board.json` sind erlaubt), nacheinander, nach erneuter Prüfung mit dem aktuellen `main`.
- Gemergt wird automatisch, sobald kein Review-Befund „hoch“ oder „mittel“ offen ist (Entscheidung 2026-10-26). Berührt ein Job Bezahlung, Zugangsrechte, Nutzerdaten, Migrationen, Deployment oder Abhängigkeiten, steht er danach unter „Nachträglich prüfen“ in `backlog.md`, bis ein Mensch ihn abhakt. Offene Spec-Fragen, ein gescheiterter Build, rote Prüfungen nach dem Merge von `main` und offene Befunde nach drei Runden gehen weiter vorher an einen Menschen.
- Die Fabrik pusht nur mit `merge-job --push` und nur, wenn der Maintainer das erlaubt hat (siehe [docs/projektfuehrung.md](../docs/projektfuehrung.md)).
