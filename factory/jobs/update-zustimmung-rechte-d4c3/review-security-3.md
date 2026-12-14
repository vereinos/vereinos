# Security-Review Runde 3

## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 2 ist behoben. `installedVersion` (core/internal/modules/manage.go:625 ff.) antwortet bei einem Modul, das der Supervisor nicht listet, mit `409 not_installed`. Der Aufruf in Zeile 534 kommt vor `reserveUpdate` (541) und `StartJob` (558), es entsteht also weder eine Zeile noch ein Auftrag. Das WARN-Log enthält nur die Modul-ID und keine personenbezogenen Daten.
- Als zweite Absicherung greift die Versionsregel in `settleLocked` (updates.go:225) nur noch, wenn `from_version` nicht leer ist. Auch Zeilen älterer Kerne mit `''` übernehmen das Manifest damit nie über die Version. Sie fallen über failed oder die Frist von 7 Tagen weg. Die Tests decken beide Wege ab: `TestUpdateSameVersion` (nicht gelistet) und `TestSettleUnknownJob` (ohne Vorversion, mit und ohne `job_id`).
- Befund 2 aus Runde 2 ist behoben. `rollbackUpdate` (supervisor/update.go:655-660) ruft nach dem Zurückschreiben der Dateien immer `ComposeDown` mit der alten `compose.json` auf. Der Rollback hängt damit nicht mehr am Vergleich der Dateien, und das Netz der neuen Version wird auch nach einem gescheiterten ersten `down` entfernt. Den Fall prüft `TestUpdateConsentRollbackDownFails`.
- Fehlerpfad bei scheiterndem `down`: Der Kern gibt einen Fehler mit Hinweis auf `--rollback` zurück. Die Markierung behält ihre Phase und wird nicht zu `restore_pending`, und das Modul startet nicht. Der nächste Lauf wiederholt `stop`, das Zurückschreiben und `down`. Das Modul läuft in keinem Fall auf dem Netz der neuen Version weiter.
- Volumes: `CLI.ComposeDown` (docker.go:314-326) ruft `down --remove-orphans` ohne `-v` auf. Benannte Volumes, also SQLite-Dateien und Postgres-Daten, bleiben erhalten. `--remove-orphans` entfernt mit der alten Datei auch Container von Diensten, die nur die neue Version hatte. Das ist erwünscht.
- Datenbank-Module: Nach dem `down` startet `startDBForRestore` bei Postgres den Dienst `db` mit Netz und altem Volume neu. Das Modul selbst bleibt aus, bis der Restore gelaufen ist, wie bisher. Der Zweig `restorePending` am Anfang der Funktion ruft kein `down` auf. Ein wiederholtes `--rollback` während des offenen Restores reißt die Datenbank also nicht ab. Bei SQLite startet nichts, und das Volume bleibt.
- Verfügbarkeit: Durch das zusätzliche `down` werden Container und Netz neu angelegt. Die Ausfallzeit entsteht ohnehin, weil das Modul vorher gestoppt wird. Neue Rechte, Zugänge oder Netze kommen dadurch nicht hinzu.
- Die Tests mit dem Fake-Supervisor (`manage_test.go`, `modules_provision_test.go`) listen das Modul jetzt. Am Prüfpfad ändert das nichts.
- Keine neuen Abhängigkeiten, Geheimnisse, Eingaben oder Endpunkte.

Urteil: OK
