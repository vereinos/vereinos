# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (Web-Teil übersprungen, pnpm/node_modules fehlt im Worktree)

Geprüft: Commit fc54dc5a8. `TestToolsFlow` und `TestPRFlow` zusätzlich einzeln mit `-test.v` auf dem Host gelaufen (grün, die vier neuen Fälle nicht übersprungen). Nur Bare-Repos und falsches `gh`; GitHub nicht kontaktiert, nichts gepusht.

Runde-2-Befunde: alle behoben.
- 1 (hoch): `wrapped` verlangt den Abschluss als Spitze des Branches und `PR_BASE` als Vorfahren; Abschluss mit `--allow-empty`. Test „a fix after a red check gets a new wrap-up“ deckt rot, roten Fix (nichts gepusht), grünen Fix, Nachprüfzeile und Archiv ab.
- 2 (mittel): `pr_keep` ruft `git merge-file` nur bei Änderungen auf beiden Seiten auf; die drei anderen Fälle wählen die richtige Seite. Test „land a binary file“.
- 3 (niedrig): Nachprüfzeile nur unter „## Nachträglich prüfen“ (Überschrift gleich `reviewHeading` in `backlog.go`). Test vorhanden.

## Befunde
1. [niedrig] factory/tools/merge-job:123-124 und .claude/skills/factory/SKILL.md:97 – Ein neuer Abschluss nach „Check rot“ übernimmt die Nachprüfzeile nur, wenn `--review` erneut angegeben wird: Das Backlog im Worktree wird aus ROOT überschrieben, dort steht die Zeile vor dem Merge nicht. Ein Aufruf ohne `--review` mergt also ohne Nachprüfzeile (bisher blieb die Zeile des ersten Abschlusses stehen; bei weitergezogenem `main` galt die Regel schon). Die Doku verlangt „dieselben Optionen“ nur bei Exit 3. → In SKILL.md beim Satz zu „Check rot“ ergänzen: „mit denselben Optionen“.

Keine neuen Befunde „hoch“ oder „mittel“.

Urteil: OK
