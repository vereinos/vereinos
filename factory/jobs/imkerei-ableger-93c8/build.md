# Build imkerei-ableger-93c8

## Runde 1
Status: FERTIG
Commits: a31a95a imkerei: status changes and splits with lineage and undo
Geändert:
- `internal/store/migrations/0007_status_split.sql` (neu): `status_change_actions`, `split_actions` (mit `UNIQUE(split_id, role)`, Index auf `counterpart_hive_id` für das `SET NULL`), `hives.parent_hive_id` mit Index; 0001–0006 unverändert.
- `internal/store/actions.go`: Details `StatusChange`/`Split` lesen und schreiben, `fromStatus` ohne Angabe = aktueller Status (in SQL per `COALESCE`), `recomputeStatus` (neueste nach `date`, `id`; schreibt nur bei Änderung, dann mit `updated_at`), Neuberechnung bei Anlegen/Ändern/Löschen mit Statuswechsel, `SPLIT` nur über `SplitHive`, `hideCounterparts` (eine Abfrage) blendet unerreichbare `counterpartHiveId` aus, `sameAction` behandelt fehlendes `fromStatus` als gleich.
- `internal/store/split.go` (neu): `SplitHive`, `UndoSplit`, Paar-Logik für `PUT`/`DELETE` von `SPLIT` (`ErrBothApiaries`), `SplitError` (404/409/400), `lineageOf` über `accessCTE`.
- `internal/store/hives.go`: `ParentHiveID` in `hiveColumns`, `Lineage` nur bei `Hive` (Einzelvolk) geladen.
- `internal/store/inspections.go`: Neuberechnung beim Anlegen (auch `inspect`), `PATCH` (beide Völker bei Umzug) und `DELETE`.
- `internal/api/split.go` (neu): Prüfung von `splitHiveSchema`, `POST …/split`, `DELETE …/splits/{splitId}`.
- `internal/api/actions.go`: `STATUS_CHANGE`-Details, `SPLIT` → 400 „SPLIT actions are created by splitting a hive“, `PUT` auf `SPLIT` nur `date`/`notes` (`details` ignoriert, anderes `type` 400), Ausgabe beider Arten (`fromStatus`, `counterpartHiveId` fehlen bei `null` wie `mapPrismaToDto`).
- `internal/api/hives.go`: `parentHiveId`, `parentHive`, `offspring` in Einzelantworten (GET, PATCH, DELETE-Archiv, PUT boxes); Liste unverändert.
- `internal/api/apiaries.go` (`fail`), `server.go` (Routen, Store-Interface), `vos.go` (`parentHiveId` im Export, drei neue Records: `status_change_actions`, `split_actions`, `hives.parent_hive_id`).
- Tests: `store/split_test.go` (`TestMigration0007`, Rollback, Gleichstand nach `id`), `api/split_test.go` (Goldens `hive-split`, `hive-get-split`, `hive-get-offspring`, `action-list-split`, `vos-export-split`; Statuswechsel tabellengetrieben; Durchsicht/inspect/Umzug/PATCH/DELETE; Ableger; 400/403/404; Rückgängig; PUT/DELETE am Paar; Sichtbarkeit), Golden `action-create-status-change`, `TestRoleMatrix` um `split` und `splits/{splitId}`, Log-Test mit Markern in `newHiveName` und `notes`, `TestActionValidation` angepasst.
- Bestehende Tests: `TestMigrations` erwartet 7, `TestMigration0006` prüft `latest`; `dump` lässt `hives.parent_hive_id` bei `NULL` weg (`laterColumns`), damit die Migrationstests älterer Stufen die alten Zeilen vergleichen können. Goldens `hive-get`, `hive-update`, `boxes-put`, `hive-get-boxes` haben jetzt `parentHiveId:null, parentHive:null`, die Export-Goldens `parentHiveId:null`, `action-list` den Statuswechsel.
- `README.md`: Stand 1c-ii-d, API, Volk, Aktionen, neue Abschnitte Statuswechsel und Ableger, Rollen, Export, Datenarten.
Prüfungen: ./scripts/check – grün; `go test -race ./modules/imkerei/...` in Docker `golang:1` mit `CGO_ENABLED=1` – grün.
Review-Punkte: keine (Runde 1).
Hinweise für Reviewer:
- `PUT /api/actions/{id}` eines Statuswechsels ohne `fromStatus` behält das bisherige `fromStatus` (Stockkarte nähme den aktuellen Status, der dann oft schon `toStatus` ist). Neu angelegte nehmen wie gefordert den aktuellen Status.
- `updated_at` des Volks ändert sich bei der Neuberechnung nur, wenn sich der Status ändert („zurückdatiert ändert nichts“ gilt so auch für `updatedAt`).
- Rückgängig legt die Rähmchen wie Stockkarte auf die unterste Brutzarge (nicht auf die Herkunftszargen), auch über `maxFrameCount` hinaus bis 1000.
- Fremd-Stand der Tochter beim Ändern/Löschen eines `SPLIT` oder beim Rückgängig: `403` „A split needs write access to the apiaries of both hives“, auch wenn der Stand gar nicht erreichbar ist (die Spec sagt „sonst 403“). Eine unbekannte `splitId` oder eine Mutter außer Reichweite ergibt `404` „Split not found“, damit sich keine fremden Ableger erraten lassen.
- Ein Ableger in einen Stand anderer Halterin hat einen eigenen Text („A split can only go to an apiary of the same owner“), nicht den des Umzugs.
- `counterpartHiveId` und `fromStatus` fehlen bei `null` wie in Stockkarte; `parentHiveId`/`parentHive` stehen in Einzelantworten immer da (`null`, wenn fehlend oder nicht erreichbar).
- Eigene Futtersorten sind nicht enthalten (Schnitt); `feedTypeId` als UUID ergibt weiter `400`.

Status: OK
