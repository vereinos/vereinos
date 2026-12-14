# Imkerei 1c-i: Zargen und Durchsichten

## Ziel
Imkerinnen, Imker und ihre Helfer führen bisher in VereinOS nur Stände und Völker. Die eigentliche Stockkarte fehlt: Wie ist das Volk aufgebaut (Zargen), und was wurde bei jeder Durchsicht gesehen und notiert? Danach gibt es Zargen und Durchsichten mit Beobachtungen und Notizen. Pfade und JSON-Formen sind wie in Stockkarte, damit die Oberfläche in Etappe 2 passt. Aktionen, Sammel-Durchsicht und Schnellkontrolle folgen in 1c-ii.

## Umfang
Entscheidungen (mit Begründung):
- **Schnitt:** 1c ist für einen Job zu groß. Dieser Job (1c-i) baut Zargen, Rähmchenmaße (nur eingebaute), Durchsichten, Beobachtungen, Notizen und die Bewertung als Eingabe. Aktionen hängen in Stockkarte an Durchsichten, Zargen und Fütterungsrechnung; sie bilden eine eigene Einheit (siehe „Später“).
- **Rollen wie bei Völkern:** Lesen dürfen OWNER, EDITOR und VIEWER. Anlegen, ändern und löschen dürfen OWNER und EDITOR. Das Recht prüft `accessCTE` in SQL. Ohne Zugriff kommt `404`, sieht der Nutzer den Stand ohne passende Rolle, kommt `403`. Die Kern-Rechte `imkerei.staende.lesen/schreiben` gelten zuerst.
- **Verfasser:** Die Spalte `inspections.created_by_sub` (pseudonym, NULL erlaubt) speichert, wer die Durchsicht angelegt hat. Den Namen speichert das Modul nie. `createdByUserName` kommt zur Laufzeit aus dem Verzeichnis-Cache, beim eigenen `sub` aus der Sitzung, sonst `null`.
- **Betroffener einer Durchsicht ist die Halterin oder der Halter.** Durchsicht, Beobachtungen und Notizen gehören zur Stockkarte des Volks. Sie bleiben, solange das Volk besteht, und gehen mit dem Volk, dem Stand oder dem `/vos/erase` des Halters. Für Verfasser und Helfer ist nur die Verknüpfung „wer hat das geschrieben“ ein personenbezogenes Datum. Sie wird gelöscht (`created_by_sub = NULL`), wenn `/vos/erase` des Verfassers läuft oder seine Freigabe am Stand nach 30 Tagen Fehlen im Verzeichnis verfällt (im selben `Reconcile`-Schritt). Entfernt der Halter einen Helfer, bleibt die Verknüpfung erhalten (Nachvollziehbarkeit der Stockkarte).
- **Rähmchenmaße:** Nur eingebaute Maße, als feste Go-Tabelle mit festen UUIDs. Namen und Maße stammen aus den Stockkarte-Migrationen `20260213132940_add_frame_size_catalog`, `20260214120000_add_b_frame_sizes_and_backfill` und `20261021120000_german_frame_sizes`. Eigene Maße mit Admin-Freigabe kommen später. `frameSizeId` einer Zarge muss in dieser Tabelle stehen, sonst `400`.
- **Bewertung (`score`):** Die Werte der Eingabe werden gespeichert (vier Spalten, je 0–10 oder NULL). Berechnet wird nichts, das kommt in 1c-ii. Die Antwort enthält `score` nur, wenn Werte gespeichert sind und der Stand nicht `subjective` ist, dann mit `warnings:[]` und `confidence:0`.
- **Status:** Ohne `status` gilt: Datum in der Zukunft ergibt `SCHEDULED`, sonst `COMPLETED`. Vor jedem lesenden Durchsicht-Aufruf setzt ein `UPDATE` alle `SCHEDULED` mit Datum vor heute 00:00 UTC auf `OVERDUE`. Das ersetzt Stockkartes Cron, ohne Hintergrundjob.

Dateien unter `modules/imkerei/`:
- `internal/store/migrations/0003_inspections_boxes.sql` mit drei Tabellen:
  - `boxes`: `id`, `hive_id` (FK mit Kaskade), `position` (`UNIQUE(hive_id, position)`), `frame_count`, `max_frame_count` (Standard 10), `has_excluder`, `type` (`CHECK` BROOD|HONEY|FEEDER), `variant` (`CHECK` auf die 19 `BoxVariant`-Werte, NULL erlaubt), `frame_size_id`, `color`, `added_at`, `winterized`.
  - `inspections`: `id`, `hive_id` (FK mit Kaskade), `date`, `is_all_day`, `temperature`, `weather_conditions`, `notes`, `status` (`CHECK` auf die 4 Werte), `created_by_sub`, `overall_score`, `population_score`, `stores_score`, `queen_score`, `created_at`, `updated_at`. Indizes auf `(hive_id, date)`, `(status, date)` und `created_by_sub`.
  - `inspection_observations`: wie Stockkarte `Observation` als Typ/Wert-Zeilen (`type`, `numeric_value`, `text_value`, `boolean_value`), FK mit Kaskade, `UNIQUE(inspection_id, type)`. Die Typnamen sind die von Stockkarte (`strength`, `capped_brood`, `additional_calm`, `reminder_needs_super` …), damit ein späterer Import aus Stockkarte 1:1 passt.
  - Notizen sind die Spalte `inspections.notes`, keine eigene Tabelle (Stockkarte nutzt nur die erste Notiz).
- Neu: `internal/store/boxes.go`, `inspections.go`, `internal/api/boxes.go`, `inspections.go`, `framesizes.go`. Angepasst: `store/members.go` (`Reconcile`, `Export`, `Erase`), `api/hives.go`, `api/vos.go`.
- **Endpunkte** (Formen aus `shared-schemas` `hives/box.schema.ts`, `frame-sizes`, `inspections`):
  - `GET /api/frame-sizes` liefert `[FrameSize]` mit `isBuiltIn:true`, `status:"APPROVED"`, `createdByUserId:null`. Recht: lesen.
  - `PUT /api/hives/{id}/boxes` mit `{"boxes":[…]}` ersetzt alle Zargen (Stockkarte `updateBoxes`). `addedAt` bleibt über `id` oder `position` erhalten. Eine Variante, die nicht zur Zarge an Position 0 passt (`isVariantCompatible`), ergibt `400`, ebenso doppelte Positionen und mehr als 20 Zargen. Die Antwort ist das Volk wie bei `GET /api/hives/{id}`.
  - Völker: `POST /api/hives` nimmt `boxes` an, `PATCH` ignoriert sie wie Stockkarte. Einzelabruf, `PATCH` und `PUT …/boxes` liefern `boxes` mit `frameSize`, die Liste nur mit `includeBoxes=true`. Aus den letzten zwei `COMPLETED`-Durchsichten kommen `lastInspectionDate`, `lastInspectionStrength`, `lastInspectionTotalFrames`, `previousInspectionStrength` und `lastInspectionOverallScore` (gespeicherter Wert); konstante Zahl Abfragen je Liste (kein N+1).
  - `POST /api/inspections` antwortet `201` mit `{id,hiveId,status,date}`. Eine `id` aus der Eingabe muss eine UUID sein; ist sie schon vergeben, kommt `409`.
  - `GET /api/inspections` mit den Filtern `hiveId`, `startDate`, `endDate`, `status`, `apiaryId` oder Header `x-apiary-id` (Semantik wie bei Völkern) liefert die Durchsichten nach `date` absteigend.
  - `GET /api/inspections/{id}`: Abweichung von Stockkarte, bei unbekannter oder fremder ID kommt `404` statt `null`.
  - `PATCH /api/inspections/{id}` antwortet mit `{id,hiveId,status,date,isAllDay}`. `observations` und `notes` ersetzen den alten Wert, `notes:null` oder `""` löscht ihn. Ein Wechsel von `hiveId` ist nur mit der Regel des Volk-Umzugs aus 1b erlaubt (Rolle an Quelle und Ziel, gleicher Halter).
  - `DELETE /api/inspections/{id}` antwortet `200` mit dem Text wie Stockkarte (`revertFrames` wird ignoriert). Dazu `GET /api/inspections/status/overdue` und `…/status/due-today` (UTC-Tag).
  - Durchsicht in der Antwort: `{id,hiveId,date,isAllDay,temperature,weatherConditions,notes,observations,status,score?,actions:[],createdByUserName}`.
  - Validierung wie `observations.schema.ts` plus Obergrenzen: Brut/Futter/Pollen 0–10, Rähmchen-, Zellenzahlen und `strength` 0–1000, Enums nur mit ihren Werten, `temperature` −50…60, `weatherConditions` ≤ 50 Zeichen, `notes` ≤ 10 000 Zeichen. Nicht leere `actions` oder `weights` ergeben `400` „… are not supported yet“, leere Listen sind erlaubt.
- `/vos/export`: Jedes Volk eigener Stände bekommt `boxes` und `inspections` (mit Notizen und Beobachtungen, statt Verfasser-Kennung `createdBySubject: true|false`). Neu: `authoredInspections:[{id,apiaryId,hiveId,date,status}]` für Durchsichten des Subjects an fremden Ständen. `/vos/erase` setzt zusätzlich `created_by_sub = NULL` für das Subject. `/vos/records`: neue Einträge `inspections` (Hinweis: Freitext kann Personenbezug enthalten, Verfasser-Kennung endet beim Austritt), `inspection_observations`, `boxes`.
- `README.md`: Zargen, Durchsichten, Verfasser, Datenarten. `module.json` bleibt unverändert.

## Nicht im Umfang
Aktionen (Fütterung, Behandlung, Rähmchen, Zargen-Protokoll `BOX_CONFIGURATION`), Sammel-Durchsicht und Stand-Modus, Schnellkontrolle, Berechnung der Bewertung und `hiveScore`, eigene Rähmchenmaße, Gewichte und Messungen, Fotos, Audio, Diktat und KI (Etappe 4), Wetterabruf (`egress:false`, Temperatur nur von Hand), Königinnen, Behandlungen und Bestandsbuch (1d), Oberfläche (Etappe 2). Ebenfalls nicht: Kern-Code, `modules/chat`, `web/chat`.

## Akzeptanzkriterien
1. `./scripts/check` ist grün. `TestImports` gilt weiter: keine neue Abhängigkeit, keine Kern-Pakete.
2. Migration: 0003 läuft auf einer 1b-DB mit Ständen, Völkern und Freigaben, und die alten Zeilen bleiben gleich (`TestMigration0003`). `TestMigrations` erreicht `user_version` 3.
3. Golden-Tests (`testdata/`) für `frame-sizes`, `boxes-put`, `hive-get` mit Zargen, `inspection-create`, `inspection-get` (alle Beobachtungsfelder, Notiz, `score`, `createdByUserName`), `inspection-list` und `vos-export` mit `boxes`, `inspections` und `authoredInspections`.
4. Beobachtungen: Hin- und Rückweg über alle Felder von `observationSchema` ergeben denselben JSON (tabellengetrieben). Ein `PATCH` mit `observations` ersetzt alle Zeilen. Werte außerhalb der Grenzen, ein unbekannter Enum-Wert oder ein unbekanntes Feld ergeben `400`.
5. Zargen: Eine inkompatible Variante (`ZANDER` über `DEUTSCH_NORMAL`), eine unbekannte `frameSizeId`, doppelte Positionen und 21 Zargen ergeben `400`. `addedAt` bleibt beim erneuten Senden ohne `addedAt` erhalten. `DELETE …/permanent` am Volk entfernt Zargen und Durchsichten (Kaskade).
6. Status (feste Uhr): ein Datum in der Zukunft ergibt `SCHEDULED`, in der Vergangenheit `COMPLETED`. Am nächsten Tag liefert `GET` die Durchsicht als `OVERDUE`, und sie steht in `status/overdue`. `due-today` enthält nur `SCHEDULED` von heute.
7. `TestRoleMatrix` wird um alle neuen Endpunkte erweitert (OWNER/EDITOR/VIEWER/Fremder). VIEWER kann lesen, Schreiben ergibt `403`. Ein Fremder bekommt immer `404`.
8. IDOR, jeweils `404`: GET/PATCH/DELETE einer Durchsicht aus Stand B, `POST /api/inspections` für ein Volk in B, `PATCH` mit `hiveId` aus B, `PUT /api/hives/{B-Volk}/boxes`, `x-apiary-id` von B. `hiveId`-Wechsel zu einem anderen Halter mit Rolle an beiden: `403` wie `TestMoveHive`.
9. Verfasser: Ein EDITOR legt eine Durchsicht an, der Halter sieht `createdByUserName` (bei veraltetem Verzeichnis `null`). Nach `/vos/erase` des Helfers bleibt die Durchsicht mit `created_by_sub` NULL; ebenso nach verfallener Freigabe (30 Tage, feste Uhr). Entfernt der Halter den Helfer, bleibt die Verknüpfung.
10. `/vos/export` des Halters enthält Zargen, Durchsichten und Notizen, aber kein fremdes `sub`. Der Export des Helfers enthält `authoredInspections` ohne Notizen. `/vos/erase` des Halters entfernt alle Zeilen in `boxes`, `inspections` und `inspection_observations` seiner Stände (Zählung je Tabelle ist 0). Der Records-Test findet alle Tabellen.
11. `TestNoNamesInDatabase` wird um Durchsichten erweitert: Kein Anzeigename steht in einer Spalte.
12. Der Log-Test deckt Zargen, Durchsichten (mit Notiz-Text und Temperatur als Marker), Export und Erase ab. Im Log stehen kein Notiz-Text, kein Beobachtungswert, kein `sub` und kein Name.

## Sicherheit & Datenschutz
- **Neu gespeichert:** Zargen (Betriebsmittel, Personenbezug nur über den Stand), Durchsichten mit Freitext-Notizen (können Personenbezug haben), `created_by_sub` (pseudonym). Anzeigenamen nie.
- **Notizen** nie im Log, auch nicht bei Validierungsfehlern (Fehlertexte nennen nur das Feld); keine KI in diesem Job.
- **Löschfristen:** Durchsichten und Zargen bis der Halter sie löscht, Volk oder Stand endgültig gelöscht werden oder `/vos/erase` des Halters läuft. Verfasser-Kennung bis `/vos/erase` des Verfassers oder 30 Tage nach seinem Fehlen im Verzeichnis. Bewusst: Freitext eines Helfers bleibt Teil der Stockkarte des Halters; Berichtigung und Löschung über den Halter (steht so in `/vos/records`).
- **Modulgrenzen:** Keine Kern-Importe und kein neuer Netzzugriff. Rähmchenmaße sind im Code fest eingebaut.

## Bedienung
Keine neue Oberfläche, die Formulare kommen mit Etappe 2. Fehlertexte bleiben englisch in der NestJS-Form wie in 1a und 1b.

## Vorbild
Stockkarte: `Inspection`, `Observation` (Typ/Wert-Zeilen), `Box`, `FrameSize` (Prisma); `inspections.service.ts` (`create`, `update`, `findAll`, `mapObservationsToDto`, `buildObservationRecords`); `hive.service.ts` `updateBoxes`; `box.schema.ts` `isVariantCompatible`; `inspection-status-updater.service.ts`; `createdByUser` mit `onDelete: SetNull`. Das übernehmen wir als NULL-Setzen beim Erase.

## Später
- [ ] Imkerei 1c-ii, Aktionen: `Action` mit Fütterung (`feeding.ts`), Rähmchen (`applyFrameDeltaToBroodBoxes`, `revertFrames`), Wartung, `NOTE`/`OTHER`; über `actions` der Durchsicht und `/api/actions`; Zargen-Protokoll `BOX_CONFIGURATION` bei `PUT …/boxes`. `TreatmentAction` erst mit 1d.
- [ ] 1c-ii: Sammel-Durchsicht und Stand-Modus (`batch-inspections`), Schnellkontrolle (`quick-checks`).
- [ ] 1c-ii: Bewertung berechnen (`score-calculator.ts`), `hiveScore`, `lastInspectionWarnings`.
- [ ] Eigene Rähmchenmaße (`POST /api/frame-sizes`, `PENDING`) mit Freigabe durch Vereins-Admins (Recht im Manifest).
- [ ] Gewichte und Messungen (`weights`, `Measurement`), Import aus Stockkarte (Typnamen passen bereits).
