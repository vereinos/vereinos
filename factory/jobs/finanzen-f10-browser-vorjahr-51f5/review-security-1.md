# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Kein Produktivcode: Diff berührt nur `scripts/browsercheck`, `core/cmd/vos-testcore/browsercheck_test.go` (nur `_test.go`, nicht im Binary), `web/e2e/**`, `docs/browserpruefung.md`. Keine Änderung an `modules/`, `core/internal`, `sdk/`, `packaging/`, Dockerfiles, `.dockerignore`, `scripts/release`. `packaging_test.go` (verbietet `vos-testcore` in Paket-Dateien) und `digest_test.go` gelten unverändert; vos-testcore-Tests grün.
- Geheimnisse im zweiten Durchgang: `start_module` erzeugt für jeden Start einen neuen 32-Byte-Datenschlüssel aus `/dev/urandom` und eine neue Wiederherstellungsmarke, nur im bestehenden `mktemp -d`-Ordner (0700, beim Aufräumen gelöscht), read-only in den Container gemountet. Der alte Container wird vorher mit `docker rm -f` entfernt (/data als tmpfs mit ihm weg). Der Schlüssel landet nicht in `$out`, Logs, Bericht oder Repo; `report.json`/`report.md` des Gesamtberichts und die neuen `notes` laufen durch `redact()`.
- Härtung des Modul-Containers: der Neustart nutzt dieselbe Funktion mit identischen Flags (`--user 65532`, `--read-only`, `--cap-drop ALL`, `no-new-privileges`, `--pids-limit`, Speicher-/CPU-Limits, tmpfs `noexec,nosuid,nodev`); Runner unverändert gehärtet (ohne Root, `--cap-drop ALL`, Watchdog-Zeitlimit je Durchgang).
- Shell-Quoting/Injektion: `--flow` wird vor jeder Verwendung auf `[a-z0-9/-]` beschränkt; `finanzen-vorjahr/*/*` wird abgelehnt, `finanzen-vorjahr` nur mit `--module finanzen`. Alle Pfade und Variablen in Docker-Aufrufen gequotet; `$user` unquoted wie bisher (nur Zahlen aus `id`). Meldungen werden für JSON escaped wie bisher.
- Testdaten: Setup und Abläufe nutzen erfundene Konten/Jahre und den Testnutzer des Testkerns; Wiederöffnen-Grund ohne Namen; keine echten personenbezogenen Daten in Screenshots/Berichten.
- Keine neuen Abhängigkeiten (Lieferkette unverändert).
Urteil: OK
