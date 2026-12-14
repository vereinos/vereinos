# Security-Review Runde 1
## Befunde
– keine

## Ohne Befund geprüft
- Reihenfolge in `InspectBatchHive` (modules/imkerei/internal/store/batches.go): `changeBatch` ruft zuerst `getBatch(..., RoleEditor)` auf, erst danach läuft `batchReplay`. Ein Viewer bekommt 403, ein Fremder 404, auch bei Wiederholung und nach `COMPLETED`. Der Test `TestBatchInspectReplay` deckt das ab und ist grün.
- `batchReplay`: Ein Treffer zählt nur, wenn alle drei Bedingungen gelten: Eintrag dieser Sammel-Durchsicht mit `inspectionId == id` und `hiveId == in.HiveID`, die gespeicherte Durchsicht gehört zum selben Volk und `created_by_sub` = Aufrufer (NULL zählt nicht). In jedem anderen Fall kommt `ErrIDTaken` (409) ohne Inhalt. Die Antwort enthält nur id/hiveId/status/date der eigenen Durchsicht. Die SQL-Abfrage ist parametrisiert und die `id` vorher als UUID geprüft und kleingeschrieben.
- Bei einer Wiederholung rollt `ErrReplay` die Transaktion zurück. Es gibt keine Nebenwirkungen auf Aktionen, Rähmchen oder `completed_at` (Test zählt nach). `next` kommt aus `current(b)` und nur bei `IN_PROGRESS`.
- `hive: null` nach Umzug: Alle Ausgaben laufen über `batchHiveOut(apiaryID, h)`, also `batchOut` (Liste, Einzelabruf, Auslassen) und `currentOut` (`current`, `skip`, `inspect`). `BatchCurrent` bekommt `ApiaryID` nur in `current()`. Der Export (`batchExportOut`) gibt `hive` nicht aus. `TestMoveHiveLeavesBatches` ist grün.
- Rollen in der Oberfläche: `batch-new.tsx` und `batch-inspect.tsx` zeigen ohne `editHives(role)` die `ForbiddenPage`, der Knopf und der Abschnitt am Stand erst ab EDITOR. Die Rechte prüft trotzdem der Server.
- Das `PATCH CANCELLED` an die geplante Durchsicht läuft über `submit`/`updateInspectionCommand`, und der Server prüft die Rechte.
- Browser-Speicher und Logs: Die neuen Seiten, Hooks und `save.ts` nutzen weder `localStorage`/`sessionStorage`/IndexedDB noch `console.*`. Daten liegen nur im React-Query-Cache im Speicher. Das Backend schreibt keine neuen Logs.
- Eingaben: Es gibt kein `dangerouslySetInnerHTML`. Die Pfad-IDs gehen in `lib/api.ts` durch `id()`, der Name hat serverseitig dieselben Grenzen wie bisher.
- DSGVO: Es gibt keine neue Datenart, keine Migration, `/vos/records`, `/vos/export` und `/vos/erase` sind unverändert.
- Lieferkette: Keine neue Abhängigkeit (go.mod, package.json und Lockfile unverändert).
- Modulgrenzen: Es wird nur die Modul-API genutzt, kein Kern-Paket importiert.

Urteil: OK
