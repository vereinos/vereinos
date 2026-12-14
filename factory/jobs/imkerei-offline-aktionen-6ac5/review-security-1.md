# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Rechte vor Kennung: `CreateActionOnce` ruft `writableHive(..., RoleEditor)` und `CreateHarvestOnce` ruft `requireRole(..., RoleEditor)` in derselben Transaktion vor `repeatOf` auf. Fremde Konten bekommen 404 und Viewer 403, egal ob die Kennung vergeben ist oder nicht. `TestActionClientIDRights` und `TestHarvestClientID` decken das ab.
- Keine Auskunft über fremde Kennungen: Bei Aktionen gilt die Kennung je `created_by_sub = actor.Sub`. Ein anderes Konto findet sie nicht und legt mit derselben UUID einen eigenen Datensatz an. Bei Ernten gilt die Kennung je Stand. Wer dort EDITOR ist, darf die Ernten des Stands ohnehin lesen. `client_id` und `client_hash` erscheinen in keiner Antwort (`actionOut` und `harvestOut` unverändert). Die 409-Antwort ist das feste `client_id_reused` ohne Interna.
- Eindeutigkeit (Migration 0020): partielle Unique-Indizes `(created_by_sub, client_id)` und `(apiary_id, client_id)` sowie `CHECK ((client_id IS NULL) = (client_hash IS NULL))`. SQLite läuft mit `_txlock=immediate`. Gleichzeitige Wiederholungen laufen dadurch nacheinander, und es entsteht weder ein doppelter Datensatz noch eine doppelte Buchung.
- Bestand wird nur einmal gebucht: Bei einer Wiederholung endet die Transaktion vor `resolveDetails`, `insertAction` und `bookConsumption`. Neue Datensätze durchlaufen weiter `validAction`, `resolveDetails`, `bookConsumption` und den Volksstatus. Bei der Ernte gibt es keine zweiten `harvest_hives`.
- Fingerabdruck: SHA-256 über die Eingabe (bei Aktionen vor dem Setzen des Datums, mit `HiveID`). Eine Kennung, die das Konto selbst an einem anderen Volk benutzt hat, ergibt deshalb 409 und nicht den fremden Datensatz.
- Eingaben: `clientId` muss eine UUID sein (`uuidField`), sonst 400. Bei PUT einer Ernte ist `clientId` 400. `repeatOf` setzt Tabellen- und Spaltennamen nur aus Konstanten des Pakets in die Abfrage, die Werte gehen als Parameter hinein.
- Erase und Ablauf: `dropUnlinkedClientIDs` leert `client_id` und `client_hash` von Aktionen ohne Verfasser, in `Erase` und in `unlinkMissingAuthors`. Ernten haben keinen Verfasser. Ihre Kennung ist eine zufällige UUID und geht beim Löschen mit dem Datensatz unter.
- Schnappschuss `treat:`: enthält nur `{id, name, unit, withdrawalPeriodDays, builtIn}`, ohne `userId`, Bestände und Chargen. Er wird nur bei Schreibrecht gespeichert: in `refreshRounds` über `canEditAt`, über `useKeepableApiary` und `ownStore`. Gelöscht wird er, wenn das Schreibrecht wegfällt (`saveApiaries` mit `canEditAt`), über `forgetApiary` und beim Kontowechsel. Die Frist von 7 Tagen gilt über `freshSnapshot`. Tests stehen in `offline-create.test.tsx`.
- `reasonOf` in `sync.ts` übernimmt nur bekannte Codes und speichert den Servertext nie. Die Warteschlange bleibt an das Konto gebunden (14 Tage).
- `/vos/records` `offline-queue`: Zweck und Kategorien umfassen jetzt eigenständige Aktionen, Ernte-Entwürfe und `treat:`.
- Modulgrenze: keine Kern-Pakete, kein Docker-Zugriff, keine neuen Abhängigkeiten. Keine Personendaten in Logs.
- `go test ./modules/imkerei/...` ist grün.
- `0019_varroa.sql` ist ein Platzhalter (wie vereinbart kein Befund).

Urteil: OK
