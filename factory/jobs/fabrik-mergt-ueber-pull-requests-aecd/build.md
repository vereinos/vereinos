## Runde 1
Status: FERTIG
Commits: 2eaba08cb Merge factory jobs and small changes through pull requests
Geändert:
- `factory/tools/lib/pr.sh` (neu): gemeinsamer PR-Ablauf – Remote/Repo aus der URL (nie ausgegeben, git-Fehler gefiltert), Pflicht-Check (VOS_PR_CHECK → `git config vos.prCheck` → Regel `required_status_checks`, sonst Exit 2), Scans (Dateien, Geschichte, PR-Texte), Push nur wenn nötig, PR finden/anlegen (`gh pr list --state all`), Warten (check-runs + statuses, POLL/WAIT), `gh pr merge --merge --match-head-commit`, Browser-Fallback (Exit 3), Fast-Forward mit Sichern/Zurückschreiben von Backlog/Board/PR_KEEP unter `factory/.fab.lock`, Löschen des Remote-Branches. Temporäre Dateien je Lauf in `.cache/pr.XXXXXX`.
- `factory/tools/merge-job`: neuer Ablauf (ohne `--push`); Abschluss-Commit „factory: wrap up <id>“ im Job-Branch; Wiederaufnahme an jedem Schritt; Exit 0/1/2/3.
- `factory/tools/land` (neu): `land <branch> [-m]` und `land --files … -m` (Branch `land/<Datum>-<slug>`, deterministisch, damit ein zweiter Aufruf denselben Branch/PR findet); lehnt `factory/*` mit Exit 2 ab.
- `factory/tools/archive`: `--into <worktree>` kopiert die Auswahl dorthin, schwärzt/prüft/merkt dort vor; Originale bleiben.
- `factory/tools/fab/pr.go` (+ `pr_test.go`): `fab pr rules|list|check` liest gespeicherte gh-Antworten (kein jq nötig, Logik tabellengetestet).
- `factory/tools/fab/backlog.go`, `main.go`: `fab backlog done … --commit <sha>` für die Nachprüfzeile mit dem Branch-Kopf vor dem Abschluss-Commit.
- `factory/tools/fab/flow_test.go`: auf gemeinsame `fixture`-Helfer umgebaut; merge-job-Fälle wandern nach `pr_flow_test.go`; neuer Test für `archive --into`.
- `factory/tools/fab/pr_flow_test.go` (neu): TestPRFlow mit lokalem Bare-Repo `<tmp>/vereinos-test/vereinos.git` als `github`, falschem `gh` (Shell-Skript, Zustand in Dateien, Log), pre-receive-Hook zum einmaligen Ablehnen eines Löschens.
- `scripts/check`: TestPRFlow im Host-Lauf, `land` und `lib/pr.sh` in shellcheck.
- Doku: `factory/README.md` (Werkzeuge, Abschnitt „Pull Requests“, Regeln), `.claude/skills/factory/SKILL.md` (Merge-Ablauf, Exit-Codes, Kleinkram per `land`, Statusausgabe), `docs/projektfuehrung.md` (Dauer-Erlaubnis), `CLAUDE.md` (Zusammenarbeit), `CONTRIBUTING.md` (gh-Anmeldung mit feinem Token, `vos.prCheck`, „Teilen“ nur per PR).
Prüfungen: ./scripts/check – grün
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abdeckung der Akzeptanzkriterien in `pr_flow_test.go`: 1 „merge“ (+ assertMerged), 2 assertNoForbiddenGH in allen Gutfällen, 3 fünf Fälle „private term …“ inkl. `--closes` (nur Textscan) und Geschichte, 4 „red check“, „check still running, then green“, 5 „no required check“, „check name from the rule, vos.prCheck first“, 6 „without gh“ (PATH ohne gh aus Symlinks) und „gh not logged in“, 7 „merge refused“, 8 vier „stop after …“-Fälle, 9 „board change of another job survives the fast-forward“, 10 „land files“, „land a branch“, „land refuses factory branches“.
- Tests rufen nie das echte gh: Fake zuerst im PATH, `GH_TOKEN`/`GITHUB_TOKEN` leer, `GH_CONFIG_DIR` temporär; im Fall „ohne gh“ ein PATH ohne jedes `gh`.
- Abweichung/Auslegung: Der Board-Status „merged“ steht nur im Board des Abschluss-Commits; das lokale Board in ROOT bleibt bis zum echten Merge beim alten Status (sonst zeigte das Dashboard während des Wartens „merged“). Die Nachprüfzeile nimmt den Kopf vor dem Abschluss-Commit über das neue `--commit`, nicht über `merge_commit`.
- Bei Exit 3 „Check läuft“ bleibt der Board-Status unverändert (kein needs-human); bei „PR im Browser mergen“ needs-human mit Note, wie in der Spec.
- Exit 2 „kein Pflicht-Check“ kommt vor dem Push, aber nach dem Abschluss-Commit im Job-Branch; ein erneuter Aufruf findet ihn.
- `--closes` wird nicht auf Ziffern geprüft (wie bisher); ein privater Begriff darin fällt durch den Textscan (AK 3).
- shellcheck fand während des Baus zwei echte Fehler (`n`/`start` nach Umbenennung in pr_lock/pr_wait); behoben, Test „waits until VOS_PR_WAIT runs out“ sichert das Warten mit mehreren Abfragen ab.
- Nicht im Umfang belassen: `.claude/settings.json` erlaubt weiter `git push` mit Rückfrage; `.claude/agents/builder.md` unverändert.

## Runde 2
Status: FERTIG
Commits: bd781e167 Fix review findings of the pull request flow
Geändert:
- `factory/tools/lib/pr.sh`: Fast-Forward neu (`pr_keep`): unveränderte Dateien werden nicht gesichert, geänderte per `git merge-file` dreifach zusammengeführt (Basis: der gemergte Branch, wenn seine Dateien aus ROOT stammen, sonst HEAD), Konflikt → Abbruch vor dem Fast-Forward mit Dateinamen; Sicherungen als `k%<Pfad>` mit Marke `ready`, erst nach allen Kopien wird zurückgesetzt, Aufräumen per `rmdir`; `pr_start` stellt unter dem Lock wieder her; `pr_scan_files <branch> <base>` prüft den committeten Stand (Blobs nach `.cache/pr.*/tree`); `pr_find` mit `--base main` und Kopf/Fork-Feldern, offener PR mit fremdem Kopf → `fail`; fehlende Statuses → `[]`; Browser-Hinweis nennt „Create a merge commit“.
- `factory/tools/merge-job`: Vorbereitung läuft erneut, wenn `github/main` kein Vorfahre des Branches ist oder der Abschluss fehlt; Merge mit `--no-commit`, Konflikte nur in Backlog/Board zählen nicht (beide kommen aus ROOT); `backlog done` nur im Worktree, in ROOT erst nach dem Merge (Commit und Kategorien aus der Nachprüfzeile des Branches, unabhängig von den Aufrufoptionen); Abschluss-Commit desselben Laufs wird bei einem Scan-Treffer zurückgenommen.
- `factory/tools/land`: `--files` baut den Branch bis zum Push bei jedem Aufruf neu, danach neuer Commit; `github/main` wird vor `./scripts/check` eingemergt; `%` in Pfaden abgelehnt.
- `factory/tools/fab/pr.go`, `main.go`: `PickPR(data, owner, head)`, `fab pr list <Datei> <Owner> <Commit>` gibt Nummer, Status, Kopf aus.
- `factory/tools/fab/backlog.go`: Nachprüfzeile wird ohne Commit verglichen und ersetzt (Markierung bleibt).
- Tests: `pr_test.go` (Forks, fremder Besitzer, gemergt/geschlossen mit anderem Kopf), `backlog_test.go` (`TestBacklogDoneNewCommit`), `pr_flow_test.go` (falsches `gh` mit Kopf/Fork-Feldern und `statuses-broken`; neue Fälle siehe unten; Browser-Note angepasst; `assertMerged` zählt PRs je Branch).
- Doku: `.claude/skills/factory/SKILL.md` (Schritte 2–6 neu, Wiederholung bei weitergezogenem main, Browser-Merge mit Merge-Commit, `land`-Verhalten), `factory/README.md` (Werkzeugtabelle, Abschnitt „Pull Requests“).
Prüfungen: ./scripts/check – grün (Web-Teil übersprungen, pnpm/node_modules fehlt im Worktree; shellcheck per Docker)
Review-Punkte:
- Code 1 (hoch, Rücknahme durch Fast-Forward): behoben, Test „backlog of the remote survives the fast-forward“ (lokal unverändert per `land`, lokal geändert per `merge-job`). Abweichung vom Vorschlag: kein eigener JSON-Merge für `board.json`, sondern `git merge-file` mit dem gemergten Branch als Basis; im Normalfall ist dort nur lokal etwas geändert, also kein Konflikt. Konflikt → Abbruch (Datei wird genannt).
- Code 2 (hoch, Punkt-Pfade): behoben (Präfix `k%`, `rmdir`), Test „land a file in a dot folder while main is behind“.
- Code 3 / Security 1 (hoch, PR-Suche): behoben (`--base main`, nur `isCrossRepository=false` mit Owner aus `PR_REPO`; gemergt/geschlossen nur mit eigenem Kopf; offener PR mit Kopf, der kein Vorfahre des eigenen ist → `fail`, keine Browser-URL). Ein offener eigener PR mit älterem eigenem Kopf gilt weiter (GitHub zieht nach dem Push nach). Tests: `TestPickPR`, „a fork's pull request with the same branch name“, „land the same message twice a day“.
- Code 4 (hoch, main weitergezogen): behoben, Test „main moved while a job waits“ (Job b ändert die Nachbarzeile im Backlog und das Board).
- Code 5 (mittel, Backlog in ROOT zu früh / doppelte Nachprüfzeile): behoben; Tests: Zusatzprüfung in „check still running, then green“, `TestBacklogDoneNewCommit`, Zählung in „main moved while a job waits“.
- Code 6 (mittel, `land --files` übernimmt Dateien nicht neu): behoben, Tests „land files: a corrected file replaces the commit“ (auch: erste Fassung nicht in der Geschichte) und „land files after the push: a new commit“. Eine Datei, die beim späteren Aufruf nicht mehr in der Liste steht, bleibt nach dem Push im Branch (vor dem Push nicht).
- Code 7 (niedrig, Restore ohne Lock): behoben (`pr_start`); ohne eigenen Test, Parallelität im Test nicht sinnvoll nachstellbar.
- Code 8 (niedrig, Statuses): behoben, Test „statuses not readable“.
- Code 9 (niedrig, Browser-Hinweis): behoben in Meldung, Note und Doku; Tests prüfen die neue Note.
- Code 10 (niedrig, `land <branch>` ohne aktuelles main): behoben, Test „land a branch behind the remote“.
- Security 2 (mittel, Arbeitskopie statt Commit geprüft): behoben, Test „what is pushed is what was committed“.
- Security 3 (niedrig, Checkout nach gescheiterter Sicherung): behoben (erst alle Kopien plus `ready`, dann zurücksetzen; Fehler → Sicherung verwerfen, Dateien unberührt); ohne eigenen Test (volle Platte nicht nachstellbar).
Hinweise für Reviewer:
- Bewusste Vereinfachung: Backlog und Board des Job-Branches schreibt der Abschluss immer aus ROOT (beim Board war das schon in Runde 1 so, über `archive`). Ändert ein Job selbst `factory/backlog.md`, geht das verloren; dokumentiert in SKILL.md, Schritt 3. Dafür lösen sich Konflikte dort beim erneuten Einmergen von selbst.
- Der Abschluss nach einem weitergezogenen `main` ist ein Merge-Commit mit Betreff „factory: wrap up <id>“; die Nachprüfzeile nennt dann den Kopf davor (ersetzt, nicht doppelt).
- Restfall: Merged ein Job im Browser und läuft vor seinem `merge-job` ein anderer, kann dessen Fast-Forward am Backlog des ersten Jobs mit Konflikt abbrechen (dieselbe Zeile lokal `[~]`, entfernt `[x]`). Abhilfe: erst `merge-job` des gemergten Jobs aufrufen; die Meldung nennt die Datei.
- Übergabe/Bootstrap (siehe Code-Review „Erster Merge“): Die ersten Merges laufen noch mit dem alten `merge-job` aus ROOT – erst dd15 (`ci-codeowners-und-vorlagen-auf-github-dd15`), dann dieser Job (Konflikt in `scripts/check`, Zeile `scripts=`, beide Seiten behalten), `main` ein letztes Mal nach heutiger Erlaubnis pushen. Erst danach `git config vos.prCheck check` bzw. das Ruleset einschalten. Die neuen Werkzeuge wurden nur gegen Bare-Repos und das falsche `gh` in Tests ausgeführt, nie gegen ROOT oder GitHub.

## Runde 3
Status: FERTIG
Commits: fc54dc5a8 Redo the wrap-up after a fix and keep unchanged files
Geändert:
- `factory/tools/merge-job`: `wrapped` verlangt den Abschluss-Commit als Spitze des Branches (plus `github/main` als Vorfahre); jeder spätere Commit löst einen neuen Abschluss aus. Abschluss mit `commit --allow-empty`, weil Backlog und Board nach einem Fix unverändert sein können. Die Nachprüfzeile für ROOT wird nur unter „## Nachträglich prüfen“ gesucht.
- `factory/tools/lib/pr.sh`: `pr_keep` ruft `git merge-file` nur auf, wenn beide Seiten gegenüber der Basis geändert sind; sonst gewinnt die geänderte Seite (gleich auf beiden Seiten → lokal). `gh pr list` mit `--limit 200`; Meldung bei gescheitertem `gh pr create` nennt Fork-PRs mit gleichem Branch-Namen.
- `factory/tools/fab/pr_flow_test.go`: vier neue Fälle (siehe unten), alle vorher rot, jetzt grün.
- `.claude/skills/factory/SKILL.md`: ein Satz zu „Check rot“: Fix-Commit, dann neuer Abschluss beim nächsten Aufruf.
Prüfungen: ./scripts/check – grün (Web-Teil übersprungen, pnpm/node_modules fehlt im Worktree)
Review-Punkte:
- Code 1 (hoch, Fix-Commit nach „Check rot“): behoben mit der einfachsten Regel (Abschluss = Spitze). Test „a fix after a red check gets a new wrap-up“: rot → Fix-Commit, der `./scripts/check` rot macht → Exit 1, nichts gepusht → zweiter Fix → gemergt, Nachprüfzeile nennt den Fix, neue `build.md` archiviert.
- Code 2 (mittel, `merge-file` bei Binärdateien/identischen Ständen): behoben wie vorgeschlagen. Test „land a binary file“ (NUL-Byte, zweimal hintereinander, `main` jeweils sauber und auf `github/main`).
- Code 3 (niedrig, offene Backlog-Zeile mit Jobtitel): behoben (nur unter der Überschrift). Test „an open backlog line with the job title is no review line“.
- Security 1 (niedrig, `gh pr list` ohne Limit): behoben (`--limit 200`, Hinweis auf Fork-PRs). Test „pull requests: a high limit, a hint on a failed create“.
Hinweise für Reviewer:
- Ein von Hand in den Branch gemergtes `main` nach dem Abschluss gilt jetzt auch als „nicht abgeschlossen“ und löst einen neuen Abschluss aus; das ist gewollt konservativ (prüft lieber einmal mehr).
- Wieder nur gegen Bare-Repos und das falsche `gh` getestet, nie gegen ROOT oder GitHub.

## Merge mit main
Status: FERTIG
Commits: 1ea5b3f68 Merge main into factory/fabrik-mergt-ueber-pull-requests-aecd
Geändert:
- `scripts/check`: Konflikt in der shellcheck-Liste; beide Seiten behalten (`scripts/ci` und der neue Kommentar zu `VOS_PINNED_TOOLS` von main, `factory/tools/land` und `factory/tools/lib/pr.sh` vom Job).
- `CONTRIBUTING.md`, `.claude/skills/factory/SKILL.md`: automatisch gemergt, Absicht beider Seiten geprüft (GitHub Actions von main, Pull-Request-Ablauf des Jobs).
- `.claude/skills/factory/SKILL.md`: „Check rot“ sagt jetzt, dass der erneute Aufruf dieselben Optionen (`--review`, `--closes`) braucht.
- `factory/backlog.md`, `factory/board.json`: Stand von main übernommen.
Prüfungen:
- `./scripts/check` im Worktree – grün.
- `./scripts/ci` wie auf dem GitHub-Runner ubuntu-24.04 nachgestellt (Go 1.26 und shellcheck 0.9.0 im PATH, kein pnpm, keine git-Identität, leeres HOME, `gh` vorhanden, aber nicht angemeldet; Checkout `git init` + `fetch --depth 1 <sha>` + Floor-Tag, Repo flach) – grün in 5:57 min, „✓ ci passed“.
- TestPRFlow: Im Go-Image fehlt git, dort überspringt `go test ./...` alle Teiltests (`newFixture`: „git fehlt“). Wirklich laufen sie im Schritt „→ test factory tools (git of this system)“ von `scripts/check` (Testbinärdatei aus dem Image, ausgeführt auf dem Runner). Dort nachgeprüft mit `-test.v` in derselben Umgebung: 58 × PASS, 0 × SKIP (TestToolsFlow und TestPRFlow samt Teiltests). Keine Verbindung zu GitHub; das falsche `gh` der Tests und lokale Bare-Repos.
Review-Punkte: –
Hinweise für Reviewer: Nichts gepusht. Der Testlauf ging gegen ein lokales Bare-Repo im Scratchpad, nicht gegen GitHub.
