# Security-Review Runde 1
Stand: 60f018d8a, nur Teil 1 der Spec.

## Befunde
Keine.

## Ohne Befund geprüft
- **Produktivcode:** Der Diff enthält nur `*_test.go` und die sechs `storetest`-Pakete. `go list -deps` über `core/cmd/...` und die `cmd` der fünf Module: kein `storetest`, kein `testing`. `store.Open`, Migrationen, `go.mod` und `go.sum` sind unverändert, keine neue Abhängigkeit.
- **Migrationen:** `TestSchema`, `TestSchemaTooNew` und `TestMigrations` migrieren weiter wirklich (direktes `Open` oder `openPlain`). `TestTemplate` vergleicht je Modul und im Kern die Vorlage mit dem echten `migrate` (Schema, `user_version`, alle Zeilen; ausgenommen nur Zeitstempel im Kern und in chat).
- **Alte Datenbanken:** `Migrated` legt mit `O_EXCL` an und lässt eine vorhandene Datei unverändert (`TestMigrated`). Stichproben, die über umgestellte Helfer öffnen (imkerei `TestMigration0010`, spenden `TestMigration0007`, beitraege `TestMigration0003`): Die alte Datei liegt vorher am selben Pfad, wird also migriert; die Tests prüfen deren alte Zeilen.
- **Verschlüsselung:** `key_check`, `epoch`, `settings` und Audit-Trigger stehen nicht in der Vorlage, sie schreibt das `Open` des einzelnen Tests. Tests mit falschem, fehlendem oder gewechseltem Schlüssel öffnen die vorhandene Datei erneut, wie vorher.
- **Dateirechte:** Die Prüfungen auf 0600 in `core/internal/store` und chat laufen weiter auf Dateien, die `Open` selbst anlegt. Kopien haben 0600, das Verzeichnis der Vorlage ist privat und wird sofort gelöscht.
- **Löschen ohne Spuren (DSGVO):** `secure_delete` und `journal_size_limit` gelten je Verbindung und kommen weiter aus `Open`, nicht aus der Datei. Die Tests auf Reste in der Datei prüfen damit dasselbe wie vorher.
- **Zugriff und Rechte:** Keine Prüfung entfernt oder abgeschwächt; die entfernten Zeilen sind nur `Open`-Aufrufe, kein neues `t.Skip` oder `t.Parallel`.
- **Modulgrenzen:** Die Testhilfen der Module importieren weder Kern-Pakete noch andere Module.
- **Geheimnisse und Daten:** keine Schlüssel, keine Personen in Vorlage oder Testhilfen.
- **Tests selbst ausgeführt** (`-count=1`): `core/internal/store/...`, `members`, `erasure`, `vos-core` und alle Module, 74 Pakete grün, 0 rot. Nicht nachgemessen: Vergleich der Testnamen und Laufzeiten aus `build.md`; `./scripts/check` nicht wiederholt.

Urteil: OK
