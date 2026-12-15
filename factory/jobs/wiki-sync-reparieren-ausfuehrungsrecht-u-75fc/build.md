## Runde 1
Status: FERTIG
Commits: c46286582 Make wiki-sync executable and accept any remote's main
Geändert:
- `scripts/wiki-sync` – Mode 100755 im Index (`git update-index --chmod=+x`) und auf der Platte (`chmod +x`); Vorprüfung „HEAD gleich origin/main“ ersetzt durch `git for-each-ref --contains HEAD 'refs/remotes/*/main'` (nur Remote-Tracking-Stand, kein Netz, kein fester Remote-Name). Leer → Exit 1 mit „Dein Stand ist noch nirgends veröffentlicht. Erst pushen.“ Die Meldung nennt weder Remote noch Adresse.
- `docs/wiki/wiki_test.go` – `setup` pusht `main` in ein lokales Bare-Repo als Remote `github` (kein `origin`); neue Fälle: „script is executable“ (Mode 100755 per `git ls-files -s`, `os.Stat`, Aufruf ohne `sh`), „published on a remote not named origin“ (mit veraltetem `origin/main` auf einem fremden Commit), „not pushed“, „no remote“, „pushed to another branch only“; „behind origin“ entfällt, weil die alte Regel nicht mehr gilt.
- `CONTRIBUTING.md` „Wiki pflegen“ – erklärt „veröffentlicht“ (irgendein Remote, Stand des letzten Push/Fetch, kein Netz), nennt die Meldung, Skript ist ausführbar, kein `sh` davor nötig.
Prüfungen: ./scripts/check – grün. TestWikiSync auf dem Host mit `VOS_TEST_WIKI_SYNC=1` grün (alle 15 Teilfälle). Gegenprobe: mit Mode 100644 schlägt „script is executable“ fehl; mit der alten Vorprüfung schlagen die vier neuen Remote-Fälle fehl.
Review-Punkte: Runde 1, keine.
Hinweise für Reviewer:
- Schutzmaßnahmen aus review-security-2 des Vorjobs unverändert: Ablehnung von Zugangsdaten im Remote, Symlink-Prüfung Quelle und Klon, `fab scan`, Bestätigung nur im Terminal, `--dry-run`, `trap`-Aufräumen. Diff am Skript: nur Mode und die drei Zeilen der Vorprüfung.
- Bewusste Lockerung laut Spec: Die alte Prüfung lehnte auch einen lokalen `main` ab, der hinter `origin/main` lag. Die neue verlangt nur, dass HEAD in irgendeinem Remote-`main` steckt; ein veralteter, aber veröffentlichter Stand würde also gespiegelt (Wiki zeigt dann ältere, aber öffentliche Seiten). Kein Geheimnis-Risiko, `fab scan` läuft weiter.
- Der Glob `refs/remotes/*/main` trifft keinen Schrägstrich (geprüft mit git 2.43): `refs/remotes/a/b/main` oder `refs/remotes/x/mainx` zählen nicht.
- Remote-Tracking-Refs sind lokal und vom Benutzer selbst setzbar; die Prüfung ist eine Erinnerung an den Push, keine Sicherheitsgrenze (wie vorher).
- Alle Tests nur gegen lokale Bare-Repos im Temp-Verzeichnis, kein Push ins echte Wiki.
