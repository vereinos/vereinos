# Imkerei 1c-ii-a: Aktionen und Zargen-Protokoll

## Ziel
Seit 1c-i steht in der Stockkarte, was bei einer Durchsicht gesehen wurde, aber nicht, was getan wurde: gefüttert, Rähmchen gegeben oder genommen, Boden gereinigt. Auch Umbauten an den Zargen hinterlassen keine Spur. Danach gibt es Aktionen an Durchsichten und als einzelne Einträge (`/api/actions`). Rähmchen-Aktionen halten die Brutzargen aktuell, und `PUT …/boxes` schreibt ein Zargen-Protokoll. Pfade und JSON-Formen sind wie in Stockkarte.

## Umfang
Entscheidungen und Annahmen:
- **Schnitt:** 1c-ii ist für einen Job zu groß, allein `actions.service.ts` hat 1300 Zeilen. Dieser Job baut nur die Aktionen. Bewertung, Sammel-Durchsicht und Schnellkontrolle stehen unter „Später“.
- **Arten:** `FEEDING`, `FRAME`, `BOX_CONFIGURATION`, `MAINTENANCE`, `NOTE` und `OTHER`. `TREATMENT` (1d), `HARVEST` (Etappe 3), `STATUS_CHANGE` und `SPLIT` ergeben `400` „<type> actions are not supported yet“. Der `CHECK` der Tabelle kennt trotzdem alle 10 Werte von `ActionType`, damit spätere Etappen die Tabelle nicht umbauen müssen. Weichen `type` und `details.type` voneinander ab, kommt `400`.
- **Fütterung** wie `feedingActionDetailsSchema` mit den alten und den v2-Feldern. Die 10 `BUILTIN_FEED_TYPES` sind fest im Code. `deriveFeeding` und `builtinFeedTypeId` werden nach Go übertragen: Der Server rechnet `amountG` und `sugarG` immer selbst. Eine `feedTypeId` als UUID (eigene Futtersorte) ergibt `400`, eigene Sorten kommen später. Grenzen: `feedType` 1–100 Zeichen, `unit` und `concentration` bis 20, `amount` und `enteredAmount` größer als 0 und höchstens 1e6, `density` größer als 0 und höchstens 2, `sugarContent` 0–100, `waterAddedMl` 0–1e6. Die Ausgabe folgt Stockkarte mit `units: metric` (`convertVolumeForUser`): `L`/`ml` unter 1 L als `ml`, sonst als `L` mit 2 Nachkommastellen. Imperiale Einheiten gibt es nicht.
- **Rähmchen:** `FRAME.quantity` ist eine ganze Zahl von −1000 bis 1000. Nur Aktionen an Durchsichten ändern Zargen, wie in Stockkarte. `applyFrameDeltaToBroodBoxes` arbeitet von der obersten Brutzarge abwärts und hält `maxFrameCount` und 0 ein. Ein Überschuss geht auf die oberste Brutzarge, aber höchstens bis 1000 (die Grenze der Zargen-Prüfung). Ein `PATCH` der Durchsicht mit `actions` wendet nur die Differenz (neu − alt) an, und zwar auf das Volk, das die Durchsicht nach dem `PATCH` hat. `DELETE /api/inspections/{id}?revertFrames=true` nimmt die Summe zurück, ohne den Parameter bleiben die Zargen. Einzelne Aktionen über `/api/actions` ändern keine Zargen.
- **`BOX_CONFIGURATION` bei `PUT …/boxes`:** Ändern sich Zahl der Zargen oder Summe der Rähmchen, legt dieselbe Transaktion eine Aktion an. Sie hat `boxesAdded/Removed`, `framesAdded/Removed`, `totalBoxes` und `totalFrames`, die Notiz kommt wie `signedCount` (englisch, „Box configuration updated: +1 boxes +10 frames“). Datum ist jetzt, `inspectionId` ist `null`. Neu gegenüber Stockkarte: `boxes:[{type,frameCount}]` wird mitgespeichert. Ein Verfasser wird wie in Stockkarte nicht gespeichert.
- **Aktionen an der Durchsicht:** `POST`/`PATCH /api/inspections` nehmen `actions:[{type,notes?,details}]` an, höchstens 50. Beim `PATCH` ersetzt `actions` alle Aktionen der Durchsicht (`updateActions`). Aktionen bekommen Datum und Volk der Durchsicht. Ändert ein `PATCH` `date` oder `hiveId`, ziehen ihre Aktionen mit; Stockkarte lässt sie dort stehen. Die Antwort der Durchsicht enthält `actions` (`date` aufsteigend, dann `id`). `weights` ergibt weiter `400`.
- **`NOTE`:** Der Inhalt steht in `actions.notes` (`actionNotes`) und kommt als `details.content` zurück. `notes` hat höchstens 10 000 Zeichen.
- **Verfasser** wie bei Durchsichten: Die Spalte `actions.created_by_sub` hält das pseudonyme Subject. `createdByUserName` entsteht beim Lesen. Erase und der 30-Tage-Abgleich lösen auch diese Verknüpfung: `otherAuthors` und `missing_authors` umfassen Durchsichten und Aktionen.

Dateien unter `modules/imkerei/`:
- `internal/store/migrations/0005_actions.sql`:
  - `actions`: `id`, `hive_id` (FK, Kaskade), `inspection_id` (FK, Kaskade, NULL erlaubt), `type` (`CHECK` auf 10 Werte), `notes`, `date`, `created_by_sub`, `created_at`, `updated_at`. Indizes auf `(hive_id, date)`, `inspection_id`, `(type, hive_id)` und `created_by_sub`.
  - Detailtabellen 1:1 mit `action_id` als Primärschlüssel und FK mit Kaskade:
    - `feeding_actions` mit allen Feldern von `FeedingAction`
    - `frame_actions` mit `quantity`
    - `box_configuration_actions` mit den sechs Zahlen und `boxes` als JSON-Text
    - `maintenance_actions` mit `component` (`CHECK` `BOX`/`BOTTOM_BOARD`/`COVER`) und `status` (`CHECK` `CLEANED`/`REPLACED`)
- Neu: `internal/store/actions.go`, `internal/api/actions.go` und `internal/api/feeding.go` (Futtersorten, `deriveFeeding`).
- Angepasst:
  - `store/inspections.go` (Aktionen und Rähmchen-Differenz in derselben Transaktion)
  - `store/boxes.go` (`ReplaceBoxes` mit Protokoll)
  - `store/members.go` (`Reconcile`, `Export`, `Erase`)
  - `api/inspections.go`, `api/vos.go`, `api/server.go`
  - `README.md` (Aktionen, API-Tabelle, Rollen, Datenarten). `module.json` bleibt unverändert.
- **Endpunkte** (Formen aus `shared-schemas/src/actions`), jede Aktion als `{id,hiveId,inspectionId,harvestId:null,date,type,notes?,details,createdByUserName}`:
  - `GET /api/actions`: Recht „lesen“. Filter `hiveId`, `type`, `startDate`, `endDate` und der Stand wie bei Durchsichten (`x-apiary-id`/`apiaryId`, ein fremder Stand ergibt `404`). Sortiert nach `date` absteigend, dann `id`. Gleich viele Abfragen, egal wie viele Aktionen.
  - `POST /api/actions`: Body `{hiveId,date?,type,notes?,details}`, Antwort `201` mit der Aktion. Ohne `date` gilt jetzt.
  - `PUT /api/actions/{id}`: `{date?,type?,notes?,details?}`. Mit `details` werden die Details ersetzt, `hiveId` ergibt `400` (unbekanntes Feld). Antwort ist die Aktion.
  - `DELETE /api/actions/{id}`: `200` mit `{"message":"Action deleted successfully"}`.
  - Abweichung von Stockkarte: Eine unbekannte oder fremde Aktion ergibt `404` statt `403`.
- **`/vos/*`:**
  - `/vos/export` der Halterin: jedes Volk bekommt `actions:[…]` (alle, auch die an Durchsichten, mit `inspectionId`, statt Kennung `createdBySubject`).
  - `/vos/export` eines Helfers: `authoredActions:[{id,apiaryId,hiveId,inspectionId,date,type}]` für Aktionen an fremden Ständen, ohne Inhalt.
  - `/vos/erase` setzt `actions.created_by_sub` auf NULL.
  - `/vos/records`: neue Einträge für `actions` (Freitext in `notes`/`feedType`) und die vier Detailtabellen.

## Nicht im Umfang
- `TREATMENT`, `HARVEST`, `STATUS_CHANGE`, `SPLIT`
- Lager und Verbrauch (`StockMovement`)
- eigene Futtersorten (`UserFeedType`)
- Einheiten-Vorlieben
- Bewertung, Sammel-Durchsicht, Schnellkontrolle
- Gewichte
- Oberfläche
- `modules/chat`, `web/chat`, Kern-Code

## Akzeptanzkriterien
1. `./scripts/check` ist grün. `TestImports` gilt weiter.
2. `TestMigration0005`: Auf einer 0004-DB mit Ständen, Zargen und Durchsichten bleiben alle Zeilen gleich. `TestMigrations` erreicht `user_version` 5.
3. Golden-Tests: `action-create` (je eine Art), `action-list`, `inspection-get` mit `actions`, `boxes-put` samt der entstandenen `BOX_CONFIGURATION`-Aktion, `vos-export` mit `actions` und `vos-export-helper` mit `authoredActions`.
4. Fütterung, tabellengetrieben: `SYRUP_2_1` mit 2 `l` ergibt `amountG` 2660 und `sugarG` ≈ 1774,2. `feedType:"Syrup 3:2"` ohne `feedTypeId` wird als `SYRUP_3_2` erkannt. Eine Client-`amountG` wird überschrieben. `amount` 0.5 mit `L` kommt als 500 `ml` zurück. Eine UUID als `feedTypeId` ergibt `400`.
5. Rähmchen (Brutzargen 8/10 und 10/10):
   - +3 füllt die obere auf 10, der Rest geht über die Kapazität auf die oberste.
   - −12 leert von oben, keine Zarge fällt unter 0.
   - `PATCH` mit denselben Aktionen ändert nichts, `PATCH` von +2 auf +1 nimmt 1 zurück.
   - `DELETE ?revertFrames=true` stellt den Ausgangsstand her, ohne Parameter bleiben die Zargen.
   - `POST /api/actions` mit `FRAME` ändert keine Zarge.
6. `PUT …/boxes` mit einer Zarge mehr legt genau eine `BOX_CONFIGURATION`-Aktion mit richtigen Zahlen an. Dieselben Zargen noch einmal senden legt keine an.
7. Validierung ergibt `400`: nicht unterstützte Arten, abweichende `type`/`details.type`, 51 Aktionen, Werte außerhalb der Grenzen, unbekannte Felder und Enum-Werte. Fehlertexte nennen nie den Wert.
8. `TestRoleMatrix` deckt `/api/actions` und Aktionen an Durchsichten ab: VIEWER liest, Schreiben ergibt `403`, ein Fremder bekommt `404`. IDOR, jeweils `404`: `GET`/`PUT`/`DELETE` einer Aktion aus Stand B, `POST` für ein Volk in B, `x-apiary-id` von B.
9. Kaskade: Das Löschen von Durchsicht, Volk (`permanent`) oder Stand entfernt Aktionen und Details (Zählung je Tabelle ist 0). Ein `PATCH` mit `hiveId` oder `date` nimmt die Aktionen mit.
10. Verfasser: Aktion eines EDITOR, Halterin sieht `createdByUserName`. Nach Erase des Helfers und nach dem 30-Tage-Abgleich (feste Uhr) ist `created_by_sub` NULL, die Aktion bleibt.
11. `TestNoNamesInDatabase` und der Log-Test decken Aktionen ab (Marker in `notes`, `feedType`, `NOTE.content`). Im Log steht keiner davon.

## Sicherheit & Datenschutz
- **Neu gespeichert:** Aktionen mit Freitext (`notes`, `feedType`, `concentration`, kann Personenbezug enthalten) und `created_by_sub` (pseudonym). Namen werden nie gespeichert. Betroffene ist die Halterin oder der Halter. Freitext eines Helfers bleibt Teil der Stockkarte, Berichtigung und Löschung laufen über die Halterin oder den Halter.
- **Löschfristen** wie Durchsichten: einzeln, mit Durchsicht, Volk oder Stand, oder mit `/vos/erase` der Halterin oder des Halters. Die Verfasser-Kennung geht mit `/vos/erase` des Verfassers oder 30 Tage nach seinem Fehlen im Verzeichnis ohne Freigabe.
- **Rechte:** Zuerst gelten die Kern-Rechte `imkerei.staende.lesen/schreiben`, dann die Rolle in SQL (`accessCTE`). `revertFrames` und das Protokoll laufen in derselben Transaktion wie die Änderung.
- **Modulgrenzen:** keine Kern-Importe, kein Netzzugriff, keine neue Abhängigkeit. Futtersorten sind fest im Code.

## Bedienung
Keine neue Oberfläche (Etappe 2). Fehlertexte bleiben englisch in NestJS-Form.

## Vorbild
Stockkarte:
- `actions.service.ts` (`createActionDetails`, `updateAction`, `mapPrismaToDto`, `actionNotes`)
- `feeding.ts` und `feeding-derivation.ts`
- `inspections.service.ts` (`applyFrameDeltaToBroodBoxes`, `getInspectionFrameDelta`, `remove` mit `revertFrames`)
- `hive.service.ts` `updateBoxes` (`signedCount`)
- Prisma-Modelle `Action`, `FeedingAction`, `FrameAction`, `BoxConfigurationAction` und `MaintenanceAction`

## Später
- [ ] 1c-ii-b, Bewertung berechnen: `score-calculator.ts` als Vorschlag zur gespeicherten Bewertung, `hiveScore`, `lastInspectionWarnings` und `confidence`.
- [ ] 1c-ii-c: Sammel-Durchsicht und Stand-Modus (`batch-inspections`), Schnellkontrolle (`quick-checks`).
- [ ] `STATUS_CHANGE` mit `recomputeHiveStatusFromChanges` und `SPLIT` (Ableger) mit Rückgängig.
- [ ] Eigene Futtersorten (`/api/feed-types`, `UserFeedType`), Fütterungsübersicht und Herbstfütterung gegen `settings.autumnFeeding`.
- [ ] `TREATMENT` mit 1d, `HARVEST` und Lagerverbrauch mit Etappe 3.
