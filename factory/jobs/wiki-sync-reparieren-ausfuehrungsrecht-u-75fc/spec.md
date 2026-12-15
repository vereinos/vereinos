# Spec: wiki-sync reparieren (Fehler aus dem ersten Einsatz, 2026-12-15)

Auslöser: Der Maintainer konnte `scripts/wiki-sync` nicht benutzen.

## Fehler
1. `scripts/wiki-sync` ist in Git als 100644 gespeichert, nicht ausführbar (`Keine Berechtigung`). Muss 100755 sein.
2. Die Vorprüfung „HEAD gleich origin/main“ nimmt feste Remote-Namen an. Im Alltag heißt der Remote des Maintainers anders (`origin` zeigt auf ein archiviertes Repo, GitHub heißt `github`). Ergebnis: falsche Meldung „HEAD ist nicht gleich origin/main“.

## Soll
- Ausführungsrecht in Git (Mode 100755) setzen; ein Test prüft den Modus im Index (`git ls-files -s`) bzw. `os.Stat` im Test-Repo, damit es nicht wieder verloren geht.
- Vorprüfung ersetzen: HEAD muss bereits in `main` mindestens eines eingerichteten Remotes enthalten sein (`git for-each-ref --contains HEAD 'refs/remotes/*/main'` nicht leer, Remote-Tracking-Stand ohne Netzwerk). Sonst Abbruch Exit 1 mit klarer Meldung auf Deutsch: „Dein Stand ist noch nirgends veröffentlicht. Erst pushen.“ Kein Zugriff aufs Netz für diese Prüfung, keine Annahme über Remote-Namen.
- Fehlermeldung nennt nie eine Adresse mit Zugangsdaten (Regeln aus dem bisherigen Skript bleiben).
- Alle anderen Eigenschaften unverändert (Symlink-Schutz, Bestätigung nur im Terminal, --dry-run, Aufräumen mit trap).
- Tests in `docs/wiki/wiki_test.go` (TestWikiSync): (a) Modus 100755; (b) Repo mit Remote namens `github` (nicht `origin`), dessen `main` HEAD enthält → Prüfung besteht; (c) HEAD nicht in irgendeinem Remote-`main` → Exit 1 mit der Meldung; (d) die bisherigen Fälle laufen weiter.
- CONTRIBUTING.md „Wiki pflegen“: Aufruf als `scripts/wiki-sync …` mit Hinweis, dass die Prüfung „veröffentlicht“ meint (irgendein Remote), keine Ausführungsrecht-Umgehung mit `sh` nötig.

## Prüfer
reviewer-security (Vorprüfung, Skriptänderung), reviewer-code. Kein ux, kein ui.
## Nicht im Umfang
Kein Push ins Wiki durch Agenten.
