# Build: imkerei-futter-7c71

## Runde 1
Status: FERTIG
Commits: b39c4c1 imkerei: feed types of one's own with copies in feedings (1c-ii-e)
Geändert:
- `store/migrations/0009_feed_types.sql` (neu): Tabelle `user_feed_types` (STRICT, CHECKs für `form`, `density`, `sugar_content`, `archived`, `UNIQUE (owner_sub, label)`) und ein Index auf `feeding_actions.feed_type_id` für das `NULL`-Setzen beim Löschen; kein FK, 0001–0008 unverändert.
- `store/feeding.go` (neu): eingebaute Sorten, `BuiltinFeedTypeID`, `DeriveFeeding` (reine Funktion, aus `api/feeding.go` gewandert), `UserFeedType` mit `FeedTypes`/`CreateFeedType`/`UpdateFeedType`/`DeleteFeedType`, `deleteFeedTypes` (NULL in Fütterungen, dann löschen), `resolveFeeding` (UUID → Sorte der Halterin, auch archiviert; sonst Label-Vergleich nur nicht archivierter; Kopie von Label/Dichte/Zucker, Client-Werte gehen vor), `sameFeeding`.
- `store/feeding_test.go` (neu): `TestMigration0009` (0008-DB mit Zeilen in allen 22 Tabellen, `user_version` 9, alte Fütterung bleibt), gewanderte `TestBuiltinFeedTypeID`/`TestDeriveFeeding`, `TestSameFeeding`, `TestFeedTypes`, `TestFeedingCopy` (Rechnen 2600/1820, Label, archiviert nur per id, Client-Dichte, feste Sorte, Helfer, Änderung/Löschen/Erase).
- `store/access.go`: `keeperFor(apiary, need)` – Halterin eines erreichbaren Stands ab Rolle `need`, `""` darunter, `ErrNotFound` unerreichbar.
- `store/actions.go`: `resolveDetails` (Fütterung + Behandlung) in `CreateAction`, `UpdateAction`, `insertInspectionActions`; `sameAction` nutzt `sameFeeding`; `UpdateAction` behält bei unveränderter Fütterung die Kopie wie bei Behandlungen.
- `store/treatments.go`: `TreatmentProducts` über `keeperFor(RoleEditor)` – Mittel der Halterin nur ab `EDITOR`.
- `store/members.go`: `Export.FeedTypes`, `Erase` löscht eigene Sorten.
- `store/store_test.go`, `store/treatments_test.go`: Migrationszahl 9, Viewer sieht 12 Mittel.
- `api/feeding.go`: nur noch Prüfung und Ausgabe; `feedTypeId` ist eingebaute ID oder UUID (kleingeschrieben), keine Ableitung mehr in der API.
- `api/feed_types.go` (neu): `/api/users/feed-types` GET/POST/PUT/DELETE, `userFeedTypeSchema` ohne `userId`, Fehlertexte nennen Felder.
- `api/feed_types_test.go` (neu): Golden `feed-type-create`, `feed-types`, `action-create-feeding-custom`; `TestFeedTypeRules` (409, 400-Tabelle, fremde 404, DELETE 204 und Kopie bleibt), `TestFeedingCustom` (Rechnen, Label, Archiv, Client-Werte, einzeln/Durchsicht/PUT/inspect, Sorte ändern → alt 70, neu 60, Export), `TestFeedTypeSharing` (EDITOR/VIEWER/Fremder, Header, Erase), `TestFeedingPatchSameList` (Kriterium 7, auch nach Änderung der Sorte).
- `api/server.go`, `api/apiaries.go`, `api/vos.go`, `api/vos_test.go`: Routen, Store-Interface, Fehlerzuordnung (`Unknown feed type` 400, Label 409), Export `feedTypes`, `/vos/records` mit `user_feed_types`, Kopie in `feeding_actions`, Empfänger der Mittel „Helfer mit Rolle EDITOR“.
- `api/sharing_test.go`: `TestRoleMatrix` um sechs Zeilen (Liste, Liste am Stand, Anlegen, PUT/DELETE der Halterin, Fütterung mit Sorte der Halterin); `TestNoNamesInDatabase` legt eine Sorte an und verlangt die Tabelle.
- `api/log_test.go`: Marker `Geheimsirup`, `SCHLEIM`, `1.987`, `71.23` in gültigen und abgelehnten Aufrufen, Routen `/api/users/feed-types{,/{id}}` im Log.
- `api/treatments_test.go`, Goldens `vos-export*.json`: Viewer-Gleichzug, neues Feld `feedTypes` (nur im `vos-export.json` mit Inhalt, Sorte am Ende von `TestGolden` angelegt, damit keine IDs wandern).
- `README.md`: Statuszeilen, API-Tabelle, Abschnitt „Fütterung“, neuer Abschnitt „Futtersorten“, „Behandlungen“ (Mittel ab `EDITOR`), Rollen, Pflicht-Endpunkte, Datenarten.
Prüfungen: `./scripts/check` – grün (gofmt, vet, Tests, Manifeste, shellcheck, web typecheck + vitest; `web/node_modules` im Worktree mit Node 22 installiert). `go test -race ./modules/imkerei/...` in `golang:1` mit `CGO_ENABLED=1` – grün.
Review-Punkte: keine (Runde 1).
Hinweise für Reviewer:
- `sameFeeding` ist rein (kein DB-Zugriff): Bei gleicher `feedTypeId` als UUID zählen Label, Dichte und Zucker nicht, außer der Client sendet `density`/`sugarContent`; bei eingebauten Sorten zählt der Freitext `feedType` weiter, weil er dort keine Kopie ist. Eine Fütterung, die beim ersten Schreiben nur über das Label aufgelöst wurde, gilt beim `PATCH` ohne `feedTypeId` als geändert (die gespeicherte hat die UUID, die gesendete nicht) – ein Client, der die Liste aus `GET` zurückschickt, sendet die `feedTypeId` mit. In README unter „Futtersorten“ beschrieben.
- Reihenfolge in `UpdateInspection`: neue Aktionen kommen hinter die behaltenen (bestehendes Verhalten); `TestFeedingPatchSameList` prüft das explizit.
- `POST` lehnt `archived` mit 400 ab (`createUserFeedTypeSchema` lässt es weg); `PUT` nimmt es.
- Migration 0009 legt zusätzlich einen Index `feeding_actions_feed_type` an (Spec nennt nur die Tabelle); er dient dem `UPDATE … SET feed_type_id = NULL` beim Löschen, wie `treatment_actions_product` in 0008.
- `resolveFeeding` lehnt auch eine `feedTypeId` ab, die weder eingebaut noch UUID ist (die API fängt das schon vorher mit 400 ab).
- Keine neuen Abhängigkeiten, keine Kern-Importe (`TestImports` grün), `module.json` unverändert.

Status: OK
