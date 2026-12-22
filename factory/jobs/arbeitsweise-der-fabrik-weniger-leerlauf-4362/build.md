## Runde 1
Status: FERTIG
Umfang: nur Teil 3 der Spec (Kriterien 11 und 12, ohne das einmalige Archivieren).
Commits: 89c796a65 factory: skip the local check for notes, batch low findings
Geändert:
- `factory/tools/land` – `--files` lässt `./scripts/check` lokal weg, wenn der Branch nur `*.md` unter `factory/` ändert, und sagt das
- `factory/tools/fab/pr_flow_test.go` – sieben neue Fälle in `TestPRFlow`
- `factory/README.md` – Verhalten von `land --files`
- `.claude/skills/factory/SKILL.md`, `.claude/agents/builder.md`, `docs/projektfuehrung.md` – bestätigter Wortlaut, per Skript wortgleich aus `spec.md` übernommen
Prüfungen: ./scripts/check – grün. Der Web-Teil wurde dabei übersprungen (kein pnpm/node_modules im Worktree); unter `web/` ist nichts geändert. Gegenproben: ohne `--no-renames` wird „land a script moved to a note“ rot, ohne die Beschränkung auf `--files` „land a branch with notes only is checked“.
Review-Punkte: keine (Runde 1)
Hinweise für Reviewer:
- Entschieden wird am Diff der Commits gegen `github/main`, nicht an den Argumenten: Ein schon gepushter Branch kann mehr enthalten. Umbenennungen zählen mit altem Pfad; leerer Diff, Fehler von git und Pfade, die git in Anführungszeichen setzt, führen zur vollen Prüfung.
- `pr_scan_files` und `scan_history` sind unverändert und laufen immer vor dem Push.
- Nicht im Branch: Archivieren der erledigten Zeilen und der Satz im Kopf von `factory/backlog.md` (Orchestrator nach dem Merge). Bis dahin widerspricht dieser Satz („behebt der Builder im selben Job oder sie entfallen“) der neuen Regel.

## Runde 2
Status: FERTIG
Umfang: nur die zwei vom Maintainer freigegebenen Punkte.
Commits: 16489c8e1 factory: no merge with open security findings, test pushed notes
Geändert:
- `.claude/skills/factory/SKILL.md` – Schleife Schritt 5 um den freigegebenen Halbsatz ergänzt, sonst unverändert
- `factory/tools/fab/pr_flow_test.go` – neuer Fall „land notes on a pushed branch that holds more is checked“ in `TestPRFlow`
Prüfungen: ./scripts/check – grün, Web-Teil übersprungen (kein pnpm/node_modules im Worktree). Gegenprobe: Entscheidet `only_factory_notes` testweise nach den Argumenten statt nach dem Diff, wird der neue Test rot; `factory/tools/land` danach wiederhergestellt, im Commit unverändert.
Review-Punkte (review-code-1.md):
- Befund 1: behoben, Wortlaut vom Maintainer freigegeben
- Befund 2: nicht in diesem Branch; der Kopf von `factory/backlog.md` folgt laut Spec nach dem Merge
- Befund 3: behoben
Hinweise für Reviewer:
- `scripts/check` im Test wird über die Datei `check-red` im Ordner des falschen `gh` rot geschaltet: erster Aufruf grün mit Push (Exit 3), zweiter Aufruf rot (Exit 1). Der Test prüft auch, dass der Branch auf dem Remote unverändert bleibt und nicht gemergt wird.
- Im Go-Image fehlt git, dort wird `TestPRFlow` übersprungen; `scripts/check` führt ihn danach mit dem git des Systems aus.
