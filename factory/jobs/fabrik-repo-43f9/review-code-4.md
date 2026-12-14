# Code-Review Runde 4
Prüfungen: ./scripts/check – grün (Flow-Test mit 21 Fällen, sh -n, shellcheck)
## Befunde
1. [niedrig] factory/tools/merge-job:59 – `--diff-merges=first-parent` braucht git ab 2.31. Ältere git-Versionen (Debian 10/11) lassen `scan_history` fehlschlagen. Das ist fail-closed, der Merge bricht also ab, aber die Meldung nennt die Ursache nicht → git-Mindestversion in der README nennen oder die Fehlermeldung ergänzen.
2. [niedrig] factory/tools/merge-job:60 – Dateinamen mit Zeilenumbruch oder Tabulator bleiben trotz `core.quotePath=false` maskiert. Für den Scan ist das unkritisch, weil der Name als Text in der Liste steht. Die Schritte 4 und `scan_main` verarbeiten pro Zeile, solche Namen würden dort zerlegt. Das ist ein extremer Randfall → nur beobachten.
3. [niedrig] factory/tools/fab/flow_test.go (Konfliktfall) – Der Test hängt von der Standardausgabe von `git merge` bei Konflikt und von `commit --no-edit` ab. Er lief mit git 2.43 stabil, ist sonst aber ein wenig umgebungsabhängig (user.name/-email kommen aus `env`) → kein Handlungsbedarf.
## Prüfung im Einzelnen
- Quoting: `qgit` ist ein Funktionswrapper mit `"$@"`, alle Aufrufe sind korrekt gequotet, `qgit -C "$WT"` ergibt gültiges `git -c … -C …`. `$hist` ist ein mktemp-Pfad unter `.cache`.
- set -e: `scan_history` kettet mit `&&` und liest `rc=$?`. Das passt zur Verwendung in `if !`. Ein Fehler von `git log` oder `fab scan` (Exit 2) zählt als Fehlschlag, also fail-closed. `trap` und `rm` laufen auf jedem Weg. Die Pipes in `factory_files` und `wt_factory` haben `|| true` nur für grep.
- `--text`: `fab scan` liest die Datei als Ganzes, ohne Binärfilter (scan.go). Ein NUL-Byte stört also nicht.
- Committer-Zeile, `--name-only` und `-p` mit first-parent-Diff decken die vier Lücken aus Runde 3 ab. Der Merge von main in den Job-Branch gehört jetzt zur Geschichte. Das ist beabsichtigt und in build.md erklärt.
- Gegenproben: sauberer Branch („push“) und Datei mit Umlaut im Endstand laufen durch. Die vier neuen Fälle haben je einen eigenen erfundenen Begriff (jürgenhof ist neu in der Testliste). Laut build.md schlagen sie mit der alten Zeile fehl.
- Stabilität der Tests: temporäre Repos pro Fall, keine Uhrzeit- oder Netzabhängigkeit, Side-Branches werden gelöscht.
- Doku (README, SKILL.md) passt zum Verhalten.
Urteil: OK
