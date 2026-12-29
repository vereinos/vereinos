# Security-Review Runde 1
Commit 746d01ef7

## Befunde
Keine.

## Ohne Befund geprüft
- **Rechte der Zwischendateien:** SQLite (Treiber v1.61.0, Quelltext gelesen) öffnet sie mit `O_TMPFILE|O_EXCL`, Modus 0600, also ohne Namen im Ordner. Geht das nicht: zufälliger Name, `O_EXCL|O_NOFOLLOW`, 0600, Name sofort nach dem Öffnen gelöscht. `vos-core.service` hält den Datenordner auf 0700, `UMask=0077`.
- **Absturz:** Ohne Namen gibt das Betriebssystem die Blöcke beim Prozessende frei. Nur im Ersatzweg bliebe bei einem Absturz genau zwischen Öffnen und Löschen eine 0600-Datei im 0700-Ordner liegen. Freigegebene Blöcke werden nicht überschrieben, wie bisher in `/var/tmp`.
- **Backup und Export:** Das Backup nimmt nur den Schnappschuss, `core.key` und die im Schnappschuss genannten PDFs auf (`createCoreBackup`), keine Ordnerliste. Der Export ist nicht geändert.
- **Vererbung:** In `core/cmd/vos-core` und den von ihm genutzten Kern-Paketen fand die Suche keinen Start von Kindprozessen. `exec` steht nur im Supervisor und in `vos-upgrade`; beide öffnen keine Datenbank über `store`. Module bekommen die Variable nicht.
- **Mehrere Datenbanken:** Es zählt die zuerst geöffnete, im laufenden Kern `<data_dir>/core.db`. Der Pfad kommt aus der Konfiguration, nicht aus Anfragen. Ein vom Betreiber gesetzter Wert bleibt; `docs/backup.md` verlangt dafür einen privaten Ordner.
- **Restore, Befehle als root:** `backup create`, `restore`, `restore-staged`, Update und `recover` prüfen den Besitzer und lehnen root ab, wenn der Ordner `vereinos` gehört. `vos-core-restore.service` läuft als root, ruft `restore-staged` aber als `vereinos` auf. Beim Restore auf der Kommandozeile kann der zuerst gesetzte Ordner wegfallen; dann gilt die bisherige Suche (`/var/tmp`, `/tmp`) mit denselben Dateirechten.
- **`scripts/readonlycheck`:** kein Netz, `--read-only`, `--cap-drop ALL`, `no-new-privileges`, Benutzer 65532, `/data` als tmpfs 0700. Einziger Mount ist das Testprogramm, nur lesend; kein Docker-Socket. Image mit demselben Digest wie `scripts/go-run`. Selbst ausgeführt: grün.
- **CI:** läuft im Teil `extras` mit `contents: read`; der Workflow ist nicht geändert, keine neuen Geheimnisse.
- **Logs:** keine neuen Logzeilen; die neue Fehlermeldung nennt nur den Datenbankpfad. Der Test nutzt zufällige IDs und einen Null-Schlüssel.

## Änderungen an Rechten, Daten, Abhängigkeiten
- Rechte: keine.
- Gespeicherte Daten: keine neue Datenart oder Frist. Neu ist nur der Ort der kurzlebigen Zwischendateien (Datenordner statt `/var/tmp` oder `/tmp`).
- Ausgehende Daten: keine.
- Abhängigkeiten: keine; `go.mod`, `go.sum`, `.claude/`, `migrations/`, `modules/` und systemd-Units unverändert.

Urteil: OK
