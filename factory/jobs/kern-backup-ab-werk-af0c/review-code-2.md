# Code-Review Runde 2
Prüfungen: ./scripts/check – vom Builder grün gemeldet, nicht vollständig wiederholt. Selbst geprüft: `go test -count=1 ./core/internal/backup/...` grün, `gofmt -l core` leer, vitest admin-backup (--testTimeout=30000) 17/17 grün.
## Befunde
1. [niedrig] core/internal/backup/install.go:46 – `defer root.Remove` steht jetzt erst nach `root.Stat(".")` plus `os.SameFile` mit dem per Lstat geprüften Ordner. Ein getauschter Ordner wird weder gelesen noch gelöscht; `TestInstallRecipientDirSwapped` deckt das ab (Test-Naht `openRequestDir` klein, vertretbar). Korrekt.
2. [niedrig] web/app/src/components/backup-setup-dialog.tsx:90 – `later()` fragt nur bei Identität ohne Speichern/Drucken/Bestätigung, sperrt während „waiting“, `kept` wird bei Speichern, Drucken und richtiger Bestätigung gesetzt. `restart`/`reload` setzen den Zustand vollständig zurück (`reset`). Fehlerpfade (keyExists/invalid/timeout/failed) zeigen den passenden Knopf; Befehl nur bei Timeout. Logik stimmig, durch Tests belegt.
3. [niedrig] Das Speichern/Drucken zählt sofort als „gesichert“ (auch wenn der Browser den Download verwirft). Für eine Rückfrage vertretbar, da „Bestätigt“ ohnehin die eigentliche Absicherung ist. Kein Handlungsbedarf.
4. [niedrig] AK 4 (VM-Ablauf) bleibt nach Merge auf der VM zu prüfen.
## Bewertung
Korrektheit und Tests der Nacharbeit überzeugen; keine neue Abhängigkeit, kein toter Code, keine Ressourcenprobleme.
Urteil: OK
