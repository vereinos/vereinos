# Security-Review Runde 1
## Befunde
1. [niedrig] modules/imkerei/internal/store/batches.go:714-730 – `batchReplay` liest `hive_id` der Durchsicht nicht mehr und gibt `HiveID: in.HiveID` zurück. `UpdateInspection` (store/inspections.go:505-527) kann eine Durchsicht aber auf ein anderes Volk (auch an einem anderen Stand desselben Eigentümers) verschieben; `batch_inspection_hives.inspection_id` bleibt dabei stehen. Fehlerfall: Bernd erfasst Volk H in der Sammel-Durchsicht, verschiebt die Durchsicht später auf Volk H2 an Stand B, verliert danach die Rolle an B; eine Wiederholung von `POST /api/batch-inspections/{id}/inspect` mit derselben ID antwortet jetzt 200 mit dem aktuellen `status`/`date` der Durchsicht an H2 und der falschen Angabe `hiveId: H` (vorher 409 `ErrIDTaken`). Geringe Wirkung (nur Status/Datum einer selbst angelegten Durchsicht, keine fremden Daten), aber die Annahme „`ours` prüft das Volk schon“ stimmt nach einer Verschiebung nicht. → `hive_id` wieder mitlesen und `hive != in.HiveID` als `ErrIDTaken` behandeln (oder `ours` zusätzlich gegen das gelesene `hive_id` prüfen); Tabellenzeile „moved to another hive“ in `TestBatchReplay`.

## Ohne Befund geprüft
- Zugriff: `CreateBatch` prüft `requireRole(…, RoleEditor)` weiterhin vor der neuen Doppelt-Prüfung und vor `createReplay`; die API lehnt doppelte `hiveIds` schon vorher mit 400 ab, keine neue Auskunft über fremde Batch-IDs (Test „viewer“/„no access“/„other apiary“ unverändert grün im Diff).
- `batchReplay` verlangt weiter Eintrag der eigenen Sammel-Durchsicht und `created_by_sub == actor.Sub`; kein Zugriff auf fremde Durchsichten.
- `ifOpen`: Rechteprüfung im Modul unverändert (`getInspection` mit `RoleEditor` vor der Vorbedingung); neue Testzeile „notes on cancelled“ → 409 ohne Schreiben.
- Client `closedAlready`: nur `plan.cancel` + Gruppe `batch:` + Status 409 wird verworfen; andere 409 bleiben Konflikt (Test vorhanden). Kein stilles Überschreiben fremder Änderungen, eher weniger (Runde und Sammel-Durchsicht jetzt mit `ifOpen`).
- `followReschedule`: übernimmt nur ein `updatedAt` vom Typ string aus der eigenen Serverantwort in Einträge gleicher `path`; der Server prüft `ifUpdatedAt` weiterhin, eine Änderung anderswo nach der Verschiebung bleibt Konflikt.
- `initQueue`: Normalisierung nur lokaler Zählwerte, keine Daten nach außen.
- DSGVO: `saveApiaries` löscht zusätzlich `batch:`-Schnappschüsse von Ständen, deren Freigabe entzogen ist (Datensparsamkeit verbessert); volle Gruppen bleiben nur bis zum nächsten Abgleich. Keine neuen Datenarten auf dem Gerät, keine IDs in Konflikt-Texten, keine Logs mit personenbezogenen Daten.
- Eingaben/Injection: keine neuen SQL-Strings mit Benutzereingaben (nur Spalte entfernt), Pfade weiter mit `encodeURIComponent`.
- Lieferkette: keine neuen Abhängigkeiten (Go und web).
- Härtung/Geheimnisse: keine Änderungen an Headern, Containern, Tokens oder Schlüsseln; Fehlermeldungen ohne Interna.
Urteil: OK
