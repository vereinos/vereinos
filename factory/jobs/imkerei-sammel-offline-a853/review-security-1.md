# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- **Rechte vor Replay:** `CreateBatch` ruft `requireRole(…, RoleEditor)` am angefragten Stand vor `createReplay` auf. `StartBatch`, `SkipBatchHive` und `CancelBatchHive` laufen über `changeBatch`, das `getBatch(…, RoleEditor)` vor dem Callback mit der Wiederholungsprüfung ausführt. Die API-Tests (`batches_replay_test.go`: viewer → 403, no access → 404, bei allen vier Schritten) decken das ab.
- **Existenz-Orakel:** Eine fremde `id` oder `actionId` ergibt nur `409` „This id is taken already“ ohne Inhalt. Das geht nur mit Schreibrecht am eigenen Stand bzw. an der eigenen Sammel-Durchsicht und setzt eine bekannte UUID v4 voraus (wie in der Spec akzeptiert). Bei einer Wiederholung liest das Modul die Sammel-Durchsicht über `s.Batch(ctx, actor, id)`, also mit den Rechten der aufrufenden Person. Weil der Stand übereinstimmen muss (`stored != apiary` → 409), gibt es keinen Inhalt aus fremden Ständen.
- **Abweichung 4 (Anlegen-Wiederholung ohne Verfasser-Prüfung):** Es entsteht kein Leck. Wer `200` bekommt, hat `EDITOR` am selben Stand und darf die Sammel-Durchsicht ohnehin lesen. Es wird nichts geändert.
- **Auslassen 404:** `Hive not in this batch` kommt erst nach der Rechteprüfung an der Sammel-Durchsicht und verrät nichts über Völker außerhalb. `hiveId` aus dem Pfad wird nur in Go verglichen. Das UPDATE läuft jetzt über die Eintrags-ID, parametrisiert.
- **Eingaben:** `id`, `hiveId` und `actionId` gehen über `uuidField` (kleingeschrieben, UUID-Prüfung). Ist ein Body vorhanden, sind beide Felder Pflicht. `decodeOptional` liest hinter `MaxBytesReader` und verlangt weiter JSON-Content-Type (`apiWith`). SQL ist durchgehend parametrisiert. Schreibende Anfragen haben weiter die Same-Origin-/CSRF- und Konto-Prüfung (`accountMatches`).
- **Nebenläufigkeit:** Eine Doppelvergabe der `actionId` verhindert zusätzlich der partielle UNIQUE-Index. Ein Verstoß ergäbe `500` ohne Wert in der Fehlermeldung (SQLite nennt nur die Spalte).
- **Migration 0011:** nur `ADD COLUMN` (nullable) und ein partieller Index, keine Datenänderung. Der Migrationstest ist vorhanden.
- **Logs:** `log_test.go` prüft, dass die `actionId` nicht im Log steht (auch bei 201/200/409). Die neuen Pfade loggen nichts zusätzlich.
- **DSGVO:** `last_skip_id` ist eine Zufallskennung ohne Personenbezug. `/vos/records`, `/vos/export` und `/vos/erase` bleiben unverändert, was hier passt.
- **Oberfläche:** `newId` nutzt `crypto.randomUUID` bzw. `getRandomValues`. `Held` hält die IDs nur im Speicher, ohne Persistenz.
- **Lieferkette:** keine neuen Abhängigkeiten (go.mod/package.json unverändert).
- **Tests:** `go test ./...` im Modul grün.

Urteil: OK
