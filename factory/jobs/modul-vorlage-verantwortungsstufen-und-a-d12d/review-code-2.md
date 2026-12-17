# Code-Review Runde 2
Prüfungen: ./scripts/check – grün laut build.md (Runde 2), nicht erneut ausgeführt. Geprüft: Commit 0b9b8f430 durch Lesen; `git diff --check main...HEAD` sauber, Worktree ohne Änderungen.

## Befunde aus Runde 1
- 1 [hoch] Store: behoben. `Remember` und `Erase` ändern eine Kopie und übernehmen sie erst nach erfolgreichem Speichern; `TestStoreFailedSave` prüft zweimaliges Scheitern und den unveränderten Stand im Speicher.
- 2 [mittel] Imkerei-Folge: behoben in Kern- und Imkerei-Changelog.
- 3 [mittel] CSP-Zusage: behoben, deckt sich mit docs/ingress.md, „Was die Obergrenze nicht verhindert“.
- 4 [niedrig] Kein Rückgang von Hand auf 2026.12.5: behoben, deckt sich mit docs/supervisor-schnittstelle.md; Anker vorhanden.
- 5 [niedrig] Temp-Dateien: behoben (fester Name, Entfernen bei Fehler und beim Start, Test).
- 6 [niedrig] README zu ingress/404: behoben.
- Security 1 [niedrig] `.dockerignore`: Allowlist passt zu den `COPY`-Zeilen des Dockerfiles; README-Satz vorhanden.

## Befunde
1. [niedrig] templates/module/cmd/beispiel/store.go:128 – Nach `os.Rename` wird der Ordner nicht synchronisiert. Bei Stromausfall direkt nach der Antwort `erased` kann der alte Stand zurückkommen. Kein Muss für diesen Job → bei Gelegenheit den Ordner öffnen und `Sync` aufrufen (unter Windows Fehler übergehen) oder im Modul mit SQLite erledigen lassen.

Hinweis für den Merge (aus Runde 1): Die Zeile unter „Nachträglich prüfen“ für `SECURITY.md` muss in `factory/backlog.md` landen.

Urteil: OK
