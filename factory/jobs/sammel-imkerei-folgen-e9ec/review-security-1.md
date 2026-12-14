# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- `api/server.go` `apiWith`/`emptyBody`: Sitzung (401), Origin (403), Konto (412) und Recht (403) laufen weiter vor der Body-Prüfung. `MaxBytesReader` liegt jetzt vor `emptyBody`, also gilt `MaxBody` auch für das eine gelesene Byte. Gelesen wird nur bei `noBody`-Routen ohne Content-Type und mit `ContentLength == -1`, und das höchstens ein Byte. Das Lesen begrenzen `ReadTimeout` 30 s und `ReadHeaderTimeout` 10 s (`cmd/imkerei/main.go:349-350`). Ein Body mit Inhalt und ohne Content-Type bekommt 415 und erreicht den Handler nie. Dass er nicht per `io.MultiReader` wieder zusammengesetzt wird, ist daher unschädlich. Routen mit Body brauchen weiter JSON, auch wenn sie chunked und leer sind (Test `TestBatchChunkedNoBody`).
- `api/hives.go` `listHives` mit `includeArchived`: Der Wert wird streng geprüft (nur ""/true/false, sonst 400). Der Filter ist eine feste SQL-Bedingung (`h.status <> 'ARCHIVED'`) ohne Nutzereingabe im SQL. `store.Hives` behält die Stand-Rechte des Actors. Der Filter liefert nur weniger Daten, nie mehr. Kein IDOR: Die Mutter bleibt in `hiveOut` weiter verborgen, wenn sie außerhalb der Reichweite liegt.
- `opt[T]` mit `MarshalJSON`/`IsZero`/`omitzero`: Die Ausgabe ist gleich geblieben (Liste ohne Felder, einzelnes Volk mit null oder Wert), es gibt keine neuen Felder.
- `store/split.go` `UndoSplit`: Der Datenverlust-Schutz ist schärfer geworden. Eine geänderte Tochter (`updated_at > created_at`, Millisekunden-Auflösung) und berührte Einträge in Sammel-Durchsichten (`status <> 'PENDING' OR skipped_count > 0`) ergeben ohne `force` 409, mit `force` darf weiter nur der OWNER. Die Abfrage nutzt benannte Parameter. Der Test deckt EDITOR in den Fällen unberührt, umbenannt, PENDING, übersprungen und ausgelassen ab.
- `store/inspections.go` `UpdateInspection`: `UPDATE actions` und `syncConsumption` laufen jetzt nur, wenn sich Volk oder Datum geändert haben. Die Rechte- und Eigentümerprüfung für ein neues Volk bleibt davor, die Verbrauchsbuchung bleibt bei neuem Datum richtig (Test mit Trigger-Zähler).
- `web/imkerei/src/lib/queue.ts` `clearAll` und `lib/offline.ts` `discardForeign`/`bindAccount`: Das Leeren läuft weiter unter `SYNC_LOCK`. `refreshQueue` in `finally` sorgt dafür, dass nach einem fehlgeschlagenen `putMeta` kein veralteter Zustand mit fremden Einträgen angezeigt wird. Es gibt keine weiteren Aufrufer.
- `pages/hive-list.tsx`: Der Client-Filter auf ARCHIVED ist entfallen, das filtert jetzt der Server. Die Gruppe „Weitere Völker“ gibt keine Namen fremder Stände preis. Alles wird über React gerendert, es gibt kein `dangerouslySetInnerHTML`.
- DSGVO: keine neuen personenbezogenen Daten, keine Logs mit Inhalten, keine Migration. Export und Löschung sind nicht betroffen.
- Lieferkette: keine neuen Abhängigkeiten (Go nur `errors` und `io` aus der Standardbibliothek, im Web keine neuen Pakete).
- Härtung: Fehlermeldungen sind feste Texte ohne Interna. Container und Header sind unverändert.
- `go test` für `modules/imkerei/internal/api` und `internal/store` ist grün.

Urteil: OK
