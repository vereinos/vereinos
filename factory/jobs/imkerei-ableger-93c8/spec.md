# Imkerei 1c-ii-d: Statuswechsel und Ableger

## Ziel
Bisher kann man den Status eines Volks (eingegangen, verkauft …) nur überschreiben. Die Stockkarte zeigt dann nicht, wann und warum er sich geändert hat. Einen Ableger muss man von Hand anlegen und die Rähmchen selbst umbuchen, und die Herkunft geht verloren. Mit diesem Job gibt es Aktionen `STATUS_CHANGE` (der Status folgt der neuesten) und `SPLIT` über `POST /api/hives/{id}/split`: ein Ableger in einer Transaktion, mit Herkunft und Rückgängig. Pfade und JSON-Formen sind wie in Stockkarte.

## Umfang
- **Schnitt:** Eigene Futtersorten machen einen eigenen Job: neue Tabelle, CRUD und Eigentumsfrage (siehe „Später“). Eine UUID als `feedTypeId` ergibt hier weiter `400`.
- **`STATUS_CHANGE`** (`statusChangeActionDetailsSchema`): `details` ist `{type, fromStatus?, toStatus}`, beide Werte aus `store.Statuses`. Fehlt `fromStatus`, speichert das Modul den aktuellen Status des Volks (`createActionDetails`). Erlaubt einzeln (`/api/actions`), an Durchsichten und in `inspect` einer Sammel-Durchsicht.
  - **Status des Volks** (`recomputeHiveStatusFromChanges`): `hives.status` ist `toStatus` der neuesten `STATUS_CHANGE`-Aktion (nach `date`, dann `id`), `updated_at` geht mit. Das läuft in derselben Transaktion nach jedem Anlegen, Ändern, Löschen und Ersetzen, an dem eine solche Aktion beteiligt ist. Das gilt auch für `DELETE`/`PATCH /api/inspections` und `PUT /api/actions/{id}` mit einem Wechsel der Art in eine oder aus einer `STATUS_CHANGE`.
  - **Umzug:** Zieht eine Durchsicht zu einem anderen Volk, werden beide Völker neu berechnet. Ihre Aktionen ziehen bei uns mit, anders als in Stockkarte.
  - **Keine Aktion mehr:** Bleibt keine `STATUS_CHANGE`-Aktion übrig, bleibt der Status, wie er ist (wie Stockkarte). `PATCH /api/hives` mit `status` schreibt weiter keine Aktion.
  - **`PATCH` der Durchsicht mit gleichen Aktionen:** Fehlt `fromStatus`, zählt es beim Vergleich als gleich. Sonst würde das erneute Senden die Aktion mit falschem `fromStatus` neu anlegen.
- **`SPLIT`** (`split.service.ts`, `splitHiveSchema`): `POST /api/hives/{id}/split` mit Recht „schreiben“ antwortet `201` mit `{splitId, sourceHiveId, newHiveId}`.
  - **Body:** `{date, newHiveName, apiaryId?, framesMoved:[{boxId,count}], queenDisposition, queenId?, followUpDays?, notes?}`.
  - **Grenzen:** `newHiveName` wie der Name eines Volks, `notes` bis 10 000 Zeichen. `framesMoved` hat 1–20 Einträge ohne doppelte `boxId` (Stockkarte prüft das nicht, dann ginge eine Zarge unter 0). `count` ist 1–1000, die Summe höchstens 1000.
  - **Zargen:** Jede Zarge muss eine `BROOD`-Zarge des Muttervolks sein und genug Rähmchen haben, sonst `400` mit dem Text von Stockkarte ohne IDs und Zahlen.
  - **`queenDisposition`:** `STAYED_WITH_SOURCE`, `MOVED_TO_NEW` oder `NEW_IS_QUEENLESS`. Der Wert wird nur gespeichert, denn Königinnen kommen mit Etappe 3. `queenId` ergibt deshalb `400` („queens are not supported yet“).
  - **`followUpDays`:** wird geprüft (ganze Zahl 0–365 oder `null`) und ignoriert. Die Erinnerung kommt mit dem Kalender oder den Benachrichtigungen des Kerns.
  - **Ablauf** in einer Transaktion:
    - Neues Volk mit Status `ACTIVE`, `installationDate = date`, `parent_hive_id` = Muttervolk und kopierten `settings`.
    - Das neue Volk bekommt eine `BROOD`-Zarge an Position 0 mit der Summe der Rähmchen. `maxFrameCount`, `variant` und `frameSizeId` kommen von der untersten Brutzarge der Mutter, sonst gilt 10. `hasExcluder` ist `false`.
    - Die Zargen der Mutter verlieren die umgebuchten Rähmchen. Ein `BOX_CONFIGURATION`-Protokoll entsteht nicht (wie Stockkarte).
    - Zwei `SPLIT`-Aktionen mit gemeinsamer `splitId` (Rollen `SOURCE` und `NEW`), mit `counterpartHiveId`, `framesMoved`, `queenDisposition`, `notes`, dem Aufrufer als Verfasser und `inspectionId:null`.
  - **Ziel-Stand:** Ohne `apiaryId` gilt der Stand der Mutter. Ein anderer Stand folgt der Regel des Umzugs: `EDITOR` oder `OWNER` an Quelle und Ziel, dieselbe Halterin oder derselbe Halter, sonst `403`. Ein Stand, den der Aufrufer nicht erreicht, ergibt `404`.
  - **Anlegen sonst:** `SPLIT` über `/api/actions`, an Durchsichten oder in `inspect` ergibt `400` („SPLIT actions are created by splitting a hive“). Stockkarte legt hier eine Aktion ohne Details an.
  - **`PUT /api/actions/{id}` auf `SPLIT`** (`updateSplitActionPair`): Nur `date` und `notes` lassen sich ändern. `details` wird ignoriert wie in Stockkarte, ein anderes `type` ergibt `400`. Ein neues `date` geht auch auf die Gegen-Aktion und auf `installationDate` der Tochter.
  - **`DELETE /api/actions/{id}` auf `SPLIT`:** löscht beide Hälften. Völker und Zargen bleiben, `parent_hive_id` auch. Ändern und Löschen brauchen eine schreibende Rolle an den Ständen beider Völker, sonst `403`.
  - **Rückgängig:** `DELETE /api/hives/{id}/splits/{splitId}?force=true` antwortet `200` mit `{"success":true}`.
    - Die Rähmchen gehen zurück auf die unterste Brutzarge der Mutter, höchstens bis 1000.
    - Danach werden beide Aktionen und die Tochter gelöscht, mit der Kaskade wie bei `…/permanent`.
    - Fehler: unbekannte `splitId` `404` „Split not found“, `{id}` nicht die Mutter `400`.
    - Hat die Tochter eigene Einträge, kommt ohne `force` `409` mit dem Text von Stockkarte. Als Einträge zählen Durchsichten, andere Aktionen, Schnellkontrollen und eigene Ableger.
    - **Rechte:** Ohne eigene Einträge reicht `EDITOR` an beiden Ständen. Mit `force` und eigenen Einträgen braucht es `OWNER`, weil das endgültiges Löschen ist (siehe Rollen).
- **Herkunft am Volk:** `GET /api/hives/{id}` und die Antwort von `PATCH` liefern `parentHiveId`, `parentHive:{id,name,status}` und `offspring:[{id,name,status}]` (nach Name). Ein Volk, das der Leser nicht erreicht, fehlt: Es ist `null` oder steht nicht in der Liste. Dasselbe gilt für `counterpartHiveId` in Aktionen. Die Liste der Völker bleibt unverändert.
- **Migration** `internal/store/migrations/0007_status_split.sql` (`STRICT`):
  - `status_change_actions`: `action_id` (PK, FK mit Kaskade), `from_status` (NULL oder `CHECK` auf die 6 Werte), `to_status` (`CHECK`).
  - `split_actions`: `action_id` (PK, FK mit Kaskade), `split_id`, `role` (`CHECK` `SOURCE`/`NEW`), `counterpart_hive_id` (FK `ON DELETE SET NULL`), `frames_moved` (0–1000), `queen_disposition` (`CHECK`). Dazu `UNIQUE(split_id, role)`.
  - `ALTER TABLE hives ADD COLUMN parent_hive_id TEXT REFERENCES hives(id) ON DELETE SET NULL` und Index.
- **Dateien:**
  - Neu: `internal/store/split.go`, `internal/api/split.go`, beide mit Tests.
  - Angepasst: `store/actions.go`, `store/inspections.go`, `store/batches.go`, `store/hives.go`, `store/members.go` (Export), `api/actions.go`, `api/hives.go`, `api/server.go`, `api/vos.go` und `README.md` (Aktionen, Ableger, API, Rollen, Datenarten).
  - `module.json` bleibt unverändert.
- **`/vos/*`:**
  - Der Export enthält am Volk `parentHiveId` und die Details beider Arten.
  - `/vos/records` bekommt neue Einträge für `status_change_actions`, `split_actions` und `hives.parent_hive_id`.
  - Erase braucht nichts Neues: Die Kaskade und `SET NULL` erledigen es.

## Nicht im Umfang
- Eigene Futtersorten
- Königinnen und Umweiselung
- Folge-Erinnerung
- `TREATMENT`, `HARVEST`
- Oberfläche, `modules/chat`, `web/chat`, Kern-Code

## Akzeptanzkriterien
1. `./scripts/check` ist grün, `TestImports` gilt weiter. `TestMigration0007`: Eine 0006-DB behält alle Zeilen, `parent_hive_id` ist NULL, `user_version` ist 7.
2. Golden-Tests: `action-create` für `STATUS_CHANGE`, `hive-split`, `hive-get` mit `parentHive`/`offspring`, `action-list` mit dem `SPLIT`-Paar, `vos-export` mit Herkunft und den neuen Details.
3. Statuswechsel (tabellengetrieben): Ein Wechsel auf `DEAD` setzt das Volk auf `DEAD`, `fromStatus` ist `ACTIVE`. Ein zurückdatierter Wechsel auf `SOLD` ändert nichts. Löscht man den neuesten, gilt der vorige. Löscht man den letzten, bleibt der Status stehen.
4. Statuswechsel in weiteren Wegen:
   - Ein Wechsel über die Durchsicht und über `inspect` setzt den Status.
   - Zieht die Durchsicht um, werden beide Völker neu berechnet.
   - Dieselbe Liste noch einmal per `PATCH` ändert nichts.
   - `DELETE` der Durchsicht berechnet neu.
5. Ableger (Brutzargen 8 und 10): 3 + 2 Rähmchen ergeben eine Tochter mit einer Brutzarge, 5 Rähmchen und der Bauform der Mutter. Die Mutter hat 5 und 8, beide `SPLIT`-Aktionen teilen die `splitId`. Scheitert ein Schritt, ändert sich nichts.
6. Ableger, `400` jeweils: Honigzarge, zu viele Rähmchen, doppelte `boxId`, Zarge eines anderen Volks, `queenId`, `SPLIT` über `/api/actions` und an Durchsichten. Ein Fremd-Stand als Ziel ergibt `404`, ein Stand anderer Halterin `403`.
7. Rückgängig:
   - Stellt die Zargen der Mutter her und löscht Tochter und Aktionen.
   - Mit einer Durchsicht an der Tochter: `409`, mit `force` als OWNER `200`, mit `force` als EDITOR `403`.
8. `PUT` auf eine `SPLIT`-Aktion mit neuem `date` verschiebt die Gegen-Aktion und `installationDate` der Tochter. `DELETE` löscht beide, die Tochter bleibt.
9. Rollen: `TestRoleMatrix` deckt `split` und `splits/{splitId}` ab, VIEWER bekommt `403`, ein Fremder `404`. Ein VIEWER nur an Stand A sieht `parentHive` und `counterpartHiveId` einer Tochter an Stand B nicht.
10. Der Log-Test mit einem Marker in `newHiveName` und `notes` des Ablegers: Im Log steht keiner. Fehlertexte nennen keinen Wert.

## Sicherheit & Datenschutz
- **Neu gespeichert:** Statuswechsel (zwei Codes), Ableger (Rolle, Rähmchenzahl, Code der Königin, Verweise auf Völker) und `hives.parent_hive_id`. Freitext gibt es nur in `actions.notes`, wie bisher. Betroffene ist die Halterin oder der Halter.
- **Löschfristen und Verfasser:** wie bei Aktionen, Verfasser in `created_by_sub` mit Erase und 30-Tage-Abgleich.
- **Rechte:** Jeder Zugriff geht über `accessCTE`. Ein Ableger bleibt bei derselben Halterin oder demselben Halter, damit keine Daten an Fremd-Stände gehen. Rückgängig mit Löschen fremder Einträge ist dem OWNER vorbehalten, strenger als in Stockkarte. Verweise auf unerreichbare Völker werden nicht ausgegeben.
- **Modulgrenzen:** keine Kern-Importe, kein Netzzugriff, keine neue Abhängigkeit. 0001–0006 bleiben unverändert.

## Bedienung
Keine neue Oberfläche (Etappe 2). Fehlertexte bleiben englisch in NestJS-Form.

## Vorbild
Stockkarte:
- `hives/split.service.ts`
- `actions.service.ts` (`recomputeHiveStatusFromChanges`, `updateSplitActionPair`, `deleteAction`)
- `shared-schemas` `hive.schema.ts` und `details.schema.ts`
- Prisma `SplitAction` und `StatusChangeAction`

## Später
- [ ] **1c-ii-e Eigene Futtersorten** (`/api/users/feed-types`, `UserFeedType`: `label` 1–80, `form`, `density`, `sugarContent`, `archived`; `feedTypeId` als UUID und Erkennung am Namen in `deriveFeeding`).
  - **Empfehlung zum Eigentum:** je Person (`owner_sub`) wie in Stockkarte, nicht je Verein. Das Modul kennt keine Vereins-Admins, und Sorten sind persönliche Bezugsdaten.
  - **Helfer** nehmen an fremden Ständen nur die Sorten der Halterin oder des Halters, wie Stockkarte es bei Behandlungsmitteln macht. Eigene Sorten eines Helfers bringen dort nichts in die Stockkarte, was sonst nirgends steht.
  - **Fütterung** speichert Name, Dichte und Zucker als Kopie. Löschen der Sorte und Erase lassen den Verlauf unberührt.
  - **Export und Erase** betreffen die eigenen Sorten.
- [ ] Königinnen: `MOVED_TO_NEW` bewegt die Königin, `queenId`.
- [ ] Folge-Erinnerung (`followUpDays`) über Kalender und Benachrichtigungen des Kerns.
