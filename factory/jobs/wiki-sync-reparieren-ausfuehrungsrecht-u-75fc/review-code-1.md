# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (inkl. Host-Test TestWikiSync, alle Teilfälle einzeln PASS)

Nachgestellt: im Worktree `scripts/wiki-sync --dry-run <lokales Bare-Repo im Temp-Verzeichnis>` ohne `sh` aufgerufen. Das Skript startet (kein „Keine Berechtigung“) und bricht erwartungsgemäß mit „nicht auf main“ ab, weil der Worktree auf dem Fabrik-Zweig steht. Index-Modus: `git ls-files -s` zeigt 100755.

## Befunde
1. [niedrig] scripts/wiki-sync:62 – `--contains HEAD` mit Glob `refs/remotes/*/main` ist korrekt, kein Netz, kein fester Remote-Name, Meldung ohne Adresse. Die Lockerung gegenüber „behind origin“ (veralteter, aber veröffentlichter Stand wird gespiegelt) ist laut Spec gewollt und im Build dokumentiert. Kein Handlungsbedarf.
2. [niedrig] docs/wiki/wiki_test.go (script is executable) – Der Test läuft ohne Git-Repo (z. B. Quellarchiv) nur mit Log statt Fehler, unter VOS_TEST_WIKI_SYNC=1 aber hart. Das ist vertretbar. Die übrigen Fälle laufen gegen eine Kopie des Skripts, nur dieser Fall ruft das echte Skript ohne `sh` auf. Das reicht für den Fehler 1.
3. [niedrig] Der entfernte Fall „behind origin“ ist durch „not pushed“, „no remote“, „pushed to another branch only“ und den Fall mit veraltetem `origin/main` ersetzt. Die Tests prüfen Verhalten (Exit-Code, Meldung, Wiki unverändert), nicht die Implementierung.

CONTRIBUTING.md „Wiki pflegen“ stimmt mit dem Verhalten überein (irgendein Remote, kein Netz, Meldung wörtlich, kein `sh` nötig). Symlink-Schutz, Terminal-Bestätigung, --dry-run und trap sind unverändert (Diff am Skript: nur Mode und die Vorprüfung).
Urteil: OK
