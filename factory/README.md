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
| `factory/tools/merge-job <id> [--review "<Kategorien>"] [--closes <Nr>]` | der Merge-Ablauf aus SKILL.md in einem Schritt, per Pull Request: `github/main` in den Job-Branch, Abschluss-Commit dort (Backlog und Board aus dem Hauptcheckout, Nachprüfzeile, archivierte Berichte), Push des Branches, Pull Request, Warten auf den Pflicht-Check, Merge-Commit auf GitHub, Backlog im Hauptcheckout nachziehen, Fast-Forward des lokalen `main`. Ist `github/main` inzwischen weiter, wiederholt der nächste Aufruf Merge, Abschluss und Prüfungen. Prüfung auf Privates vor jedem Push, auf dem committeten Stand (Dateien, Geschichte: jeder Commit samt Binärdateien und Konfliktauflösungen, Nachrichten, Autor und Committer, Dateinamen; Titel und Text des Pull Requests; immer mit der Liste aus dem Hauptcheckout). Exit 0 fertig, 1 Fehler (`needs-human` mit Notiz), 2 Aufruf oder Voraussetzung, 3 wartet; ein erneuter Aufruf setzt fort |
| `factory/tools/land <Branch> [-m "<Titel>"]` | einen Branch, der kein Fabrik-Job ist (kleine Korrektur), genauso per Pull Request nach `main` bringen: `github/main` hineinmergen, `./scripts/check`, Prüfung auf Privates, Push, Pull Request, Warten, Merge-Commit, Fast-Forward, Aufräumen. `factory/…`-Branches lehnt es ab (Exit 2) |
| `factory/tools/land --files <Pfad>… -m "<Nachricht>"` | Kleinkram aus dem Hauptcheckout (Backlog-Notizen, `factory/stand.md`): legt `land/<Datum>-<kurz>` in einem temporären Worktree von `github/main` an, übernimmt die Dateien als einen Commit, dann wie oben. Unterscheidet sich der Branch von `github/main` nur in `*.md` unter `factory/`, entfällt lokal `./scripts/check` (das Werkzeug sagt das); die Prüfung auf Privates läuft trotzdem vor dem Push, den vollen Check macht GitHub vor dem Merge. Bis zum Push baut jeder Aufruf den Branch neu (eine korrigierte Datei ersetzt den alten Commit), danach kommt eine Änderung als neuer Commit dazu. Pfade ohne `..`, `%` und Leerzeichen |
| `factory/tools/archive <id>… \| --all [--dry-run] [--into <Worktree>]` | Job-Berichte schwärzen, prüfen und mit `git add -f` vormerken (`--all` committet selbst); mit `--into` als Kopie im genannten Worktree, die Originale bleiben |
| `go run ./factory/tools/fab …` | Dateiarbeit dahinter: `board`, `backlog`, `id`, `select`, `scan`, `pr` (liest Antworten von `gh`; `fab` ohne Argumente zeigt die Hilfe). Board und Backlog schreibt es unter einer Sperre (`factory/.fab.lock`), gleichzeitige Aufrufe warten bis zu 10 s; bleibt die Sperre nach einem Absturz liegen, den Ordner löschen |

Ein Beispiel:

```sh
id=$(factory/tools/new-job "Mitglieder als CSV exportieren" --match "als CSV")
# … Stationen laufen, der Orchestrator setzt den Status:
factory/tools/set-status "$id" review round=1
factory/tools/merge-job "$id" --review "Nutzerdaten"
# merge-job: Pull Request https://github.com/vereinos/vereinos/pull/123
# merge-job: <id> gemergt als 1a2b3c4
factory/tools/land --files factory/stand.md -m "Update factory status"
```

### Pull Requests

Nach `main` kommt alles nur per Pull Request mit Merge-Commit; niemand pusht `main` direkt. `merge-job` und `land` nutzen dafür `factory/tools/lib/pr.sh`:

- **Remote** `github` (anderes: `VOS_PR_REMOTE`), Ziel `main`. `owner/repo` kommt aus dem Pfad der Remote-Adresse (ein SSH-Host-Alias geht), sonst `VOS_PR_REPO`. Die Remote-Adresse erscheint nie in der Ausgabe.
- **Pflicht-Check:** `VOS_PR_CHECK` oder `git config vos.prCheck <Name>`, sonst die Namen der Regel `required_status_checks` für `main` (`gh api repos/<o>/<r>/rules/branches/main`). Ohne Namen Exit 2, nichts wird gemergt. Mehrere Namen müssen alle grün sein. Grün heißt: der neueste Lauf endet mit `success`; alles andere Abgeschlossene ist rot.
- **Warten:** Abfrage alle `VOS_PR_POLL` Sekunden (Vorgabe 15), höchstens `VOS_PR_WAIT` Sekunden (Vorgabe 1800), danach Exit 3; der nächste Aufruf wartet weiter.
- **Merge** nur mit `gh pr merge --merge --match-head-commit <Kopf>`: nie Squash, Rebase, Auto-Merge oder Admin-Bypass, nie auf Rot, und nur der geprüfte Stand. Danach `main` per Fast-Forward. Lokal geänderte `backlog.md` und `board.json` (parallele Jobs; bei `land --files` auch die Dateien) werden dreifach zusammengeführt: die lokalen Änderungen seit dem gemergten Stand auf `github/main`. Ändern beide dieselben Zeilen, bricht das Werkzeug vor dem Fast-Forward ab und nennt die Datei. Unveränderte Dateien bekommen einfach den Stand von `github/main`. Das Board bekommt `merge_commit` lokal, er reist mit dem nächsten Pull Request.
- **Ohne `gh`** (nicht installiert oder nicht angemeldet) oder wenn GitHub den Merge ablehnt (etwa weil der Branch `.github/workflows/` ändert): Der Branch wird nach den Prüfungen trotzdem gepusht, das Werkzeug nennt die Adresse des Pull Requests, der Job steht auf `needs-human` mit „PR im Browser mit „Create a merge commit“ mergen: <Adresse>“, Exit 3. Im Browser mit „Create a merge commit“ mergen (Squash oder Rebase erkennt das Werkzeug nicht); danach erledigt der nächste Aufruf den Rest.
- **Pull Request finden:** `gh pr list --head <Branch> --base main` zählt nur Pull Requests aus diesem Repository, nie aus Forks mit gleichem Branch-Namen. Gemergte oder geschlossene zählen nur mit dem eigenen Kopf-Commit, sonst gibt es einen neuen. Zeigt ein offener auf einen fremden Stand, bricht das Werkzeug ab.
- Das Token liest kein Werkzeug: Sie rufen nur `gh` auf, nie `gh auth token`; die Ausgabe von `gh auth status` wird verworfen. Rechte des Tokens: CONTRIBUTING.md, „Maintainer und Softwarefabrik“.

## Prüfung auf Privates

Das Repository ist öffentlich, und was einmal gepusht ist, bleibt. `./scripts/check` ruft deshalb `fab scan` auf. Geprüft werden `factory/board.json`, alle `*.md` unter `factory/` außerhalb von `jobs/` und in `jobs/` genau die Auswahl, die archiviert wird. Gesucht wird nach:

- privaten Schlüsseln (PEM- und PGP-Blöcke samt Inhalt, auch ohne END-Zeile; echte age-Schlüssel) und Tokens bekannter Dienste,
- Zuweisungen wie `password=`, `GITEA_TOKEN=` oder `api_key:` mit einem langen Wert, `Authorization:`-Zeilen und Bearer-Tokens (Platzhalter wie `${TOKEN}` oder `<token>` zählen nicht),
- E-Mail-Adressen (außer `example.org/.com/.net` und den Endungen `.example`, `.test`, `.invalid`, `.localhost`),
- privaten IPv4-Adressen (außer den Beispielbereichen der Dokumentation, Netzangaben wie `10.0.0.0/8` und Versionsnummern nach „v“ oder „Version“),
- Pfaden in Heimatverzeichnisse (geschwärzt wird der ganze Name bis zum nächsten Pfadtrenner) und in Arbeitsordner von Claude-Code-Sitzungen,
- den Begriffen aus `factory/scan-private.txt` (Klarname, Domains, Hostnamen; Groß- und Kleinschreibung egal).

Ausgabe je Treffer: `Datei:Zeile:Spalte Art` und höchstens drei Zeichen des Werts. Exit 0 sauber, 1 Treffer, 2 Fehler (zum Beispiel eine Ausnahme ohne Grund). `fab scan --redact` ersetzt jeden Treffer durch `[geschwärzt]`; ein zweiter Lauf ändert nichts mehr. `fab scan` findet die private Liste im aktuellen Verzeichnis, über `VOS_SCAN_PRIVATE` oder im Hauptcheckout (aus einem Worktree; nur mit lokalem Go, im Docker-Image fehlt git). Fehlt sie, ist sie leer oder enthält sie nur die Beispielwerte, prüft `scan` nur die allgemeinen Muster und sagt das. Mit `--require-private` (so rufen `archive`, `merge-job` und `land` es auf) ist das ein Fehler mit Exit 2. `--private-only` prüft nur die privaten Begriffe: `merge-job` und `land` nutzen das für Code und andere geänderte Dateien außerhalb von `factory/`, deren Testdaten die allgemeinen Muster treffen würden.

Ein Treffer, der stehen bleiben darf, kommt mit Grund in `factory/scan-allow.txt`, zum Beispiel:

```
email-domain noreply.codeberg.org # Commit-Adressen von Codeberg
```

## Browserprüfung

`./scripts/browsercheck [--module imkerei] [--flow <name>]` startet das echte Modul-Image hinter dem echten Ingress des Kerns (Testkern) und klickt die Abläufe aus `web/e2e/flows/` in Chromium durch; Exit 0 grün, 1 Befunde, 2 Prüfung lief nicht, Bericht `report.md` (siehe [docs/browserpruefung.md](../docs/browserpruefung.md)).

## Regeln

- Jede Spec enthält eine Horst-Probe: Was will Horst tun, schafft er es ohne Hilfe, was nehmen wir ihm ab? Wer Horst ist, steht in [docs/projektfuehrung.md](../docs/projektfuehrung.md#feste-regeln).
- Jeder Job hat Branch `factory/<id>` und Worktree `.worktrees/<id>`; nach dem Merge wird beides entfernt. So laufen mehrere Jobs gleichzeitig, ohne sich zu stören.
- Gemergt wird nur auf sauberes `main` (Änderungen an `backlog.md` und `board.json` sind erlaubt), nacheinander, nach erneuter Prüfung mit dem aktuellen `github/main`, immer per Pull Request mit Merge-Commit.
- Gemergt wird automatisch, sobald kein Review-Befund „hoch“ oder „mittel“ offen ist (Entscheidung 2026-10-26). Berührt ein Job Bezahlung, Zugangsrechte, Nutzerdaten, Migrationen, Deployment oder Abhängigkeiten, steht er danach unter „Nachträglich prüfen“ in `backlog.md`, bis ein Mensch ihn abhakt. Offene Spec-Fragen, ein gescheiterter Build, rote Prüfungen nach dem Merge von `main` und offene Befunde nach drei Runden gehen weiter vorher an einen Menschen.
- Die Fabrik pusht nie `main`, kein `--force`, kein Bypass. Branches pusht nur `merge-job` bzw. `land`, nach allen Prüfungen auf Privates (Regel in [docs/projektfuehrung.md](../docs/projektfuehrung.md)).
