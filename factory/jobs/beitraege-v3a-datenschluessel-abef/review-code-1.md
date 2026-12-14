# Code-Review Runde 1
Prüfungen: ./scripts/check – grün; go test -count=1 (supervisor, modules, oidc, manifest, sdk/...) – grün
## Befunde
1. [niedrig] core/internal/supervisor/state.go:186 – Kommentar von `removeSecretsDir` ist über die Zeilenlänge der übrigen Kommentare hinaus umbrochen → neu umbrechen.
2. [niedrig] core/internal/supervisor/update.go (`updateDataKey`) – Der Schlüssel wird vor Backup/Docker geschrieben; scheitert das Update danach bei einem Modul, dessen Vorversion keinen `data_key` hatte, bleibt die Datei stehen. Harmlos (deterministisch, bei remove gelöscht) und im Build begründet → keine Änderung nötig.
3. [niedrig] Abweichung 400 für `data_key` bei Modul ohne `data_key` im Katalog: sinnvolle zusätzliche Schranke, begründet.

Geprüft ohne Beanstandung: Ableitung (Label, ID-Prüfung, Golden-Test), Versand nur bei install/update, Fehler bei Ableitung vor `reserveUpdate`, Musterprüfung und Aktionsregel (400), `data_key_changed` vor jeder Änderung, in-place Schreiben (O_TRUNC, gleiche Inode) vor `startModule` bei Postgres-, SQLite-Restore und `rollbackWithData`, Modul bleibt bei Markenfehler gestoppt, `composeInputs` liest Schlüsseldateien zurück, remove/purge-Semantik, kein Schlüssel in Logs/Fehlern (Fehler nennen nur Pfade), Supervisor öffnet `core.key` nie (AST-Test). Abweichung 0644 im 0700-Ordner ist begründet und entspricht der Spec. Rootless-Lesbarkeit im Container ist nur auf der VM prüfbar (vom Builder benannt).
Urteil: OK
