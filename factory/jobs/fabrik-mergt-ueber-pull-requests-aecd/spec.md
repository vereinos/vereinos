# Fabrik mergt über Pull Requests

## Ziel
Das Ruleset für `main` auf GitHub verlangt bald für alle einen Pull Request und einen grünen Pflicht-Check, ohne Admin-Bypass (0 Freigaben). Heute mergt `merge-job` lokal und pusht `main` direkt. Danach bringt die Fabrik Jobs und kleine Notizen nur noch über Pull Requests nach `main`, mit allen bisherigen Prüfungen und ohne dass ein Werkzeug je das Token sieht. Der neue Ablauf gilt sofort, auch bevor das Ruleset aktiv ist.

## Umfang
- **Gemeinsame Bibliothek** `factory/tools/lib/pr.sh` (von `merge-job` und `land` mit `.` geladen): Remote, Repo, Pflicht-Check, Push mit vorheriger Prüfung, PR anlegen/finden, Warten, Mergen, Fast-Forward. Annahmen:
  - Remote `github` (Überschreiben: `VOS_PR_REMOTE`), Ziel `main`. `owner/repo` aus dem Pfadteil der Remote-URL (SSH-Alias erlaubt), Überschreiben mit `VOS_PR_REPO`. Die Remote-URL wird nie ausgegeben.
  - **Pflicht-Check** nicht raten: zuerst `git config vos.prCheck` bzw. `VOS_PR_CHECK`, sonst die Kontexte der Regel `required_status_checks` aus `gh api repos/<o>/<r>/rules/branches/main` (braucht nur „Metadata: read“, das jedes feine Token hat). Kein Name gefunden → Abbruch mit Hinweis, nichts wird gemergt. Mehrere Namen → alle müssen grün sein.
  - **Warten** (GitHub-Doku geprüft: feine Tokens haben keine Berechtigung „Checks“; das Repo ist öffentlich, Lesen öffentlicher Ressourcen geht mit jedem Token): `gh api repos/<o>/<r>/commits/<sha>/check-runs?check_name=<name>` für den Kopf-Commit des PR, ergänzend `…/commits/<sha>/statuses` für Status-Kontexte. Grün heißt `conclusion=success` des neuesten Laufs; `failure`, `cancelled`, `timed_out`, `action_required`, `neutral`, `skipped` zählen als nicht grün. Abfrage alle `VOS_PR_POLL` s (Vorgabe 15), höchstens `VOS_PR_WAIT` s (Vorgabe 1800); danach Exit 3 „wartet“, ein erneuter Aufruf wartet weiter.
  - **Merge** nur mit `gh pr merge <nr> --merge --match-head-commit <sha> --subject … --body …`; nie `--squash`, `--rebase`, `--auto`, `--admin`. Danach `git fetch github main`, lokales `main` nur per `--ff-only` auf `github/main`; Änderungen an `factory/backlog.md`/`factory/board.json` in `ROOT` werden vorher gesichert und danach zurückgeschrieben (neuere lokale Stände parallel laufender Jobs gehen nicht verloren). Remote-Branch danach löschen (`git push github --delete`).
  - **Vor jedem Push** (auch dem ersten, der Push veröffentlicht): Dateiprüfung wie bisher und Geschichte `github/main..<branch>` mit `scan_history`. PR-Titel, PR-Text, Merge-Betreff und Merge-Text gehen als Datei in `.cache/` durch `fab scan --require-private` (volle Muster), bevor irgendetwas gepusht oder angelegt wird.
  - **Ohne gh** (nicht installiert oder `gh auth status` ≠ 0) und wenn `gh pr merge` abgelehnt wird (z. B. PR ändert `.github/workflows/`, Token hat kein „Workflows“): Branch trotzdem pushen (nach den Prüfungen), die Adresse `https://github.com/<o>/<r>/pull/new/<branch>` bzw. die PR-Adresse ausgeben, Job `needs-human` mit Note „PR im Browser mergen: <URL>“, Exit 3. Der nächste Aufruf erkennt den Merge ohne gh: Branch-Kopf ist Vorfahre von `github/main` nach `git fetch`.
  - Das Token wird nie gelesen, ausgegeben oder gespeichert: kein `gh auth token`, keine `GH_TOKEN`-Ausgabe, Ausgabe von `gh auth status` verworfen.
- **`factory/tools/merge-job <id> [--review "<Kategorien>"] [--closes <Nr>]`** (Option `--push` entfällt): main sauber (nur Backlog/Board geändert) und gleich oder Vorfahre von `github/main` (sonst erst Fast-Forward; abweichende lokale Commits → Abbruch mit Hinweis auf `land`) → `github/main` in den Worktree mergen → `./scripts/check` → Prüfung auf Privates (Dateien und Geschichte, wie heute) → **Abschluss-Commit im Job-Branch**: Backlog `[x]`, Nachprüfzeile (statt Merge-Commit steht dort der Kopf-Commit des Branches vor dem Abschluss-Commit, der nach dem Merge in `main` liegt), Board-Eintrag `merged`, archivierte Berichte (`archive` bekommt dafür `--into <worktree>`: schwärzt, prüft und merkt dort mit `git add -f` vor) → Prüfungen → Push → PR (Titel `factory: <Titel> (<id>)`, Text mit id, Kategorien, `Closes #<Nr>`) → Warten → Merge (Betreff wie Titel) → Fast-Forward → `merge_commit` lokal aufs Board (reist mit dem nächsten PR) → Worktree und lokalen Branch entfernen.
- **Neu: `factory/tools/land <branch> [-m "<Titel>"]`** und **`factory/tools/land --files <Pfad>… -m "<Nachricht>"`** für Nicht-Job-Commits (Backlog-Notizen, `factory/stand.md`, kleine Korrekturen). Die zweite Form legt einen Branch `land/<Datum>-<kurz>` in einem temporären Worktree von `github/main` an, übernimmt die genannten Dateien aus `ROOT`, committet. Danach derselbe Ablauf: `./scripts/check`, Prüfung der geänderten Dateien (`factory/*.md` und `board.json` voll, Rest private Begriffe), Geschichte, PR-Texte, Push, PR, Warten, Merge-Commit, Fast-Forward, Aufräumen. `factory/*`-Branches lehnt `land` ab (dafür `merge-job`).
- **Wiederholbar:** Jeder Schritt erkennt, was schon erledigt ist: Abschluss-Commit vorhanden, Branch schon gepusht und gleich, PR offen (`gh pr list --head <branch> --state all`, kein zweiter PR), PR gemergt, `main` schon vorgespult, Worktree/Branch weg. Nach jedem Fehler setzt ein erneuter Aufruf fort. Exit-Codes: 0 fertig, 1 Fehler (`needs-human` mit Note), 2 Aufruf/Voraussetzung, 3 wartet (Check läuft oder Merge im Browser offen).
- **Tests** `factory/tools/fab/pr_flow_test.go` im Stil von `TestToolsFlow`: lokales Bare-Repo als Remote `github`, ein falsches `gh` (Shell-Skript im `PATH`, Zustand in Dateien, protokolliert Aufrufe), `VOS_PR_POLL=0`.
- **Doku:** `factory/README.md` (Werkzeuge, Regeln), `.claude/skills/factory/SKILL.md` (Merge-Ablauf, Kleinkram per `land`, Statusausgabe), `docs/projektfuehrung.md` (Dauer-Erlaubnis wird „nach grünen Prüfungen per Pull Request nach `main` mergen, nie direkt auf `main` pushen, kein `--force`, kein Bypass“; wer was entscheidet, bleibt), `CLAUDE.md` (Zusammenarbeit: nie direkt auf `main` pushen; Branches pushen nur `merge-job`/`land`), `CONTRIBUTING.md` (gh-Anmeldung des Maintainers mit feinem Token: nur dieses Repo, Contents r/w, Pull requests r/w, Actions read; keine Administration, keine Workflows; `git config vos.prCheck` als Ausweg). `.claude/agents/builder.md` bleibt („nie pushen“ gilt weiter).

## Nicht im Umfang
- `.github/workflows/check.yml`, CODEOWNERS, der Satz zur „zweiten Person“ in `CONTRIBUTING.md` (Job `ci-codeowners-und-vorlagen-auf-github-dd15`).
- Ruleset selbst anlegen oder schalten, Token anlegen (Maintainer).
- Alter Ablauf als Rückfall, Migration alter Board-Einträge, Spiegel nach Codeberg (`origin`).

## Akzeptanzkriterien
1. Gutfall: `merge-job` pusht den Branch ins Bare-Repo, legt genau einen PR an, wartet auf `success`, ruft `gh pr merge` mit `--merge --match-head-commit <Kopf-SHA>` auf; lokales `main` ist danach ein Fast-Forward auf das Remote-`main`, Backlog `[x]`, Archiv und Board-Eintrag stecken im gemergten Branch, auf `main` gibt es keinen eigenen Commit der Fabrik.
2. Das falsche `gh` protokolliert nie `--squash`, `--rebase`, `--auto`, `--admin` oder `auth token`.
3. Privater Begriff in einem Commit, in einer Datei oder im Titel (`--closes`/Board-Titel) → Exit 1, `needs-human`, im Bare-Repo existiert der Branch nicht.
4. Check rot → kein Merge-Aufruf, `needs-human` „Check rot“. Check läuft über `VOS_PR_WAIT` → Exit 3; zweiter Aufruf mit grünem Check mergt, ohne zweiten PR.
5. Kein Pflicht-Check-Name (keine Konfiguration, Regel-Antwort ohne `required_status_checks`) → Exit 2, nichts gemergt. Name aus der Regel-Antwort wird benutzt, `vos.prCheck` hat Vorrang.
6. Ohne `gh` im `PATH`: Branch gepusht, URL ausgegeben (ohne lokale Pfade und ohne Remote-URL), Exit 3. Nach Merge im Bare-Repo von Hand erledigt ein zweiter Aufruf Fast-Forward und Aufräumen, Exit 0.
7. `gh pr merge` schlägt fehl (Workflow-Fall) → wie 6.
8. Abbruch nach jedem Schritt (Push, PR, Merge, Fast-Forward) und erneuter Aufruf → Endstand wie 1, Backlog-Zeilen nicht doppelt.
9. Ungesicherte Board-Änderung eines anderen Jobs in `ROOT` bleibt nach dem Fast-Forward erhalten.
10. `land --files factory/stand.md -m "…"` und `land <branch>` laufen wie 1; `land factory/x` → Exit 2.
11. `./scripts/check` grün; Doku nennt nirgends mehr „`main` pushen“ als Dauer-Erlaubnis oder `merge-job --push`.

## Sicherheit & Datenschutz
- Push veröffentlicht: alle Prüfungen auf Privates laufen vor dem ersten und jedem weiteren Push, auch für PR- und Merge-Texte. Ausgaben enthalten keine lokalen Pfade, Host-Aliase oder Remote-URLs.
- Token: Werkzeuge rufen nur `gh` auf und lesen nie dessen Anmeldung. Rechte minimal (s. o.); kein Admin-Bypass, nie auf Rot mergen, `--match-head-commit` verhindert das Mergen fremder nachgeschobener Commits.
- Keine personenbezogenen Daten außer Git-Autor (wie heute, durch `scan_history` geprüft).

## Später
- `vos.prCheck` überflüssig machen, sobald das Ruleset überall aktiv ist; Kommentar an teilweise erledigte Issues automatisch.
