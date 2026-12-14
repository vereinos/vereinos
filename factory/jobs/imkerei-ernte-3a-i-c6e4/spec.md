# Imkerei 3a-i: Honigernte im Backend mit Wartezeit-Prüfung

## Ziel
Imkerinnen können heute keine Ernte festhalten (`HARVEST` ergibt `400`), und niemand sieht, ob ein Volk während einer laufenden Wartezeit beerntet wurde. Nach diesem Job legt die Halterin oder ein Helfer mit Schreibrecht eine Ernte am Stand an (Völker, Waben, Gewicht, Sorte, Wassergehalt), schließt sie ab und bekommt Wartezeit-Konflikte angezeigt. Erster Job aus `konzept.md` (Abschnitt 10, 3a-i); Oberfläche folgt in 3a-ii.

## Umfang
- **Migration** (nächste freie Nummer in `modules/imkerei/internal/store/migrations/`, heute `0013_harvests.sql`): `harvests`, `harvest_hives`, `harvest_actions`, Spalte `actions.harvest_id` (→ `harvests` `ON DELETE SET NULL`), Felder wie `konzept.md` Abschnitt 4 ohne `honey_lot_id` (kommt mit 3c-i). `harvest_hives.hive_id` → `hives` `ON DELETE SET NULL`, dazu `hive_name` als Kopie beim Schreiben. `harvests.apiary_id` → `apiaries` `ON DELETE CASCADE`.
- **Store** `internal/store/harvests.go`, Rolle in SQL über `accessCTE` wie bei Durchsichten.
- **API** `internal/api/harvests.go`, Pfade und JSON-Formen wie Stockkarte (`harvest.schema.ts`, `harvests.service.ts`):
  - `POST /api/harvests` (Stand über `x-apiary-id` oder `apiaryId`, fehlt beides oder widersprechen sie sich `400`) mit `{date, notes?, harvestHives:[{hiveId, framesTaken}], honeyType?, waterContent?}` → `DRAFT`.
  - `GET /api/harvests?apiaryId&status&startDate&endDate` (Listenform mit `hiveCount`, `totalFrames`), `GET /api/harvests/{id}`.
  - `PUT /api/harvests/{id}` (nicht bei `COMPLETED`: `400` „Reopen it first“), ersetzt `harvestHives`, wenn gesendet; den Stand ändert er nie (`apiaryId` im Body `400`).
  - `PUT /api/harvests/{id}/weight` `{totalWeight, totalWeightUnit?}` → `IN_PROGRESS`, Verteilung auf die Völker anteilig nach `framesTaken`, auf 0,1 gerundet, `honeyPercentage` dazu.
  - `POST …/finalize` (ohne Gewicht `400`) → `COMPLETED`, legt je Volk mit Menge > 0 eine Aktion `HARVEST` mit `harvestId`, Datum der Ernte, `details {type:"HARVEST", amount, unit}` und dem Aufrufer als Verfasser an; `POST …/reopen` → `IN_PROGRESS`, löscht diese Aktionen. `DELETE /api/harvests/{id}` nur bei `DRAFT`/`IN_PROGRESS` (`409` sonst).
  - Antwort zusätzlich `honeyType`, `waterContent`, `waterContentRating` (`ok`|`aboveQualityMark`|`aboveLimit`, Regel `rateWaterContent` aus Stockkarte `honey-rules.ts`), `withdrawalConflicts:[{hiveId, hiveName, product, treatmentDate, until, harvestDate}]`, `honeyLotId:null`, `honeyLotNumber:null`.
- **Wartezeit-Regel** (`internal/store/withdrawal.go`, ohne Datenbank testbar): Konflikt, wenn für ein Volk der Ernte eine Behandlung mit `withdrawal_period_days > 0` existiert und Behandlungstag ≤ Erntetag < Behandlungstag + Tage, gerechnet in Kalendertagen in `VOS_TIMEZONE`. Abweichung von Stockkarte: der Behandlungstag zählt mit. Berechnet beim Lesen, nicht gespeichert.
- **Aktionen:** `HARVEST` über `POST`/`PUT /api/actions`, an Durchsichten und in `inspect` → `400` („HARVEST actions are created by finishing a harvest“, wie `errSplitAction` in `internal/api/actions.go`); `PUT`/`DELETE` einer `HARVEST`-Aktion → `409`. `harvestId` in Aktions-Antworten jetzt gesetzt. **Bestehenden Test ersetzen:** `internal/api/actions_test.go` (Fälle `HARVEST` um Zeile 593/655, Prüfung Zeile 682) erwartet heute „HARVEST actions are not supported yet“ – auf die neue Meldung umstellen; README Abschnitt Aktionen (Zeile 307) ebenso.
- **Validierung:** `harvestHives` 1–200 Einträge (zusätzlich zu `MaxBody`); `framesTaken` ganze Zahl 1–100, je Volk einmal; Völker müssen zum Stand der Ernte gehören – unbekanntes, fremdes und zu einem anderen eigenen Stand gehörendes Volk ergeben **dieselbe** `400` mit demselben Text (`harvestHives: unknown hive`), damit die Antwort keine fremden Volk-IDs bestätigt; `totalWeight` > 0 bis 100 000; Einheiten `kg`|`g` (Vorgabe `kg`); `honeyType` 1–60 Zeichen getrimmt, einzeilig; `waterContent` 10–30; `notes` bis 2000, mehrzeilig; Datum ISO. `honeyType` und `notes` ohne Steuerzeichen **und ohne Bidi-Steuerzeichen** (U+200E/F, U+202A–U+202E, U+2066–U+2069): `keeperValue` in `internal/api/keeper.go` prüft heute nur `unicode.IsControl` und wird um Bidi ergänzt (gilt damit auch für Betriebsdaten; `honeyType` landet ab 3c auf Etiketten). Fehlertexte nennen Felder, nie Werte.
- **Pflicht-Endpunkte:** `/vos/export` je Stand `harvests` mit Völkern; `/vos/erase` löscht Ernten mit den Ständen der Halterin, Verfasser an `HARVEST`-Aktionen wie bei Aktionen; `/vos/records` Einträge `harvests`, `harvest_hives` (de, en).
- **Doku:** README-Abschnitt „Ernten“, Rollen-Tabelle, Datenarten; `docs/datenschutz/imkerei.md`; Konformitätstest grün.

## Nicht im Umfang
Oberfläche (3a-ii), Offline-Entwurf, Honigchargen und `honeyLotId` (3c-i), Lager, Verkauf, Belege, Freigabe an Gäste (Gäste-Job 4), MCP-Werkzeuge, Vereins-Export.

## Akzeptanzkriterien
1. Migration läuft auf leerer und auf bestehender Datenbank (Test mit Altbestand inkl. Aktionen); `PRAGMA foreign_key_check` leer.
2. Tabellentest Rollen: OWNER und EDITOR dürfen anlegen, ändern, Gewicht setzen, abschließen, wiedereröffnen, Entwurf löschen; VIEWER liest, schreibt `403`; fremder Stand `404`; unbekanntes Volk, Volk eines fremden Stands und Volk eines anderen eigenen Stands → gleiche `400` mit gleichem Text; `apiaryId` im `PUT`-Body und widersprüchliche `x-apiary-id`/`apiaryId` `400`; 201 Völker `400`.
3. Ablauf `DRAFT` → `weight` → `finalize` → `reopen` → `finalize`: Status, Verteilung (z. B. 3 + 1 Waben, 20 kg → 15 / 5 kg, 75 / 25 %) und genau eine `HARVEST`-Aktion je Volk mit Menge > 0 nach jedem Abschluss; `finalize` ohne Gewicht `400`, `PUT` auf `COMPLETED` `400`, `DELETE` auf `COMPLETED` `409`.
4. Tabellentest Wartezeit: Behandlung am Erntetag → Konflikt; Erntetag = Behandlung + Tage → kein Konflikt; Wartezeit 0 oder `null` → kein Konflikt; Tagesgrenze in `Europe/Berlin` (Behandlung 23:30 Ortszeit) korrekt.
5. `HARVEST` über `/api/actions` und an Durchsichten `400` mit „HARVEST actions are created by finishing a harvest“ (der alte Test mit „not supported yet“ ist ersetzt, nicht übersprungen); `PUT`/`DELETE` einer Ernte-Aktion `409`; Aktions-Liste zeigt `harvestId`.
6. Tabellentest Texte: `honeyType`/`notes` mit Steuerzeichen oder Bidi-Zeichen (z. B. U+202E) `400`, Zeilenumbruch nur in `notes` erlaubt; Betriebsdaten lehnen U+202E jetzt ebenfalls ab.
7. Endgültiges Löschen eines Volks lässt die Ernte mit `hiveId:null` und `hiveName` stehen; Löschen des Stands löscht seine Ernten.
8. `/vos/export` enthält die Ernten der Halterin; nach `/vos/erase` sind sie weg, Verfasser-Kennungen eines Helfers `NULL`; `TestVosConformance` grün; Logs enthalten keine Sorte, Notiz, Menge.
9. `./scripts/check` grün.

## Sicherheit & Datenschutz
Ernten gehören dem Stand der Halterin; Rechte wie Durchsichten (`accessCTE`, fremd `404`, Origin-Prüfung bei Schreiben); Volk-Prüfung ohne Orakel (gleiche `400` für unbekannt/fremd). Personenbezug nur über den Stand, Notizen als Freitext; Verfasser `created_by_sub` nur an `HARVEST`-Aktionen. Rechtsgrundlage Art. 6 Abs. 1 lit. b und f DSGVO; Löschung durch die Halterin, mit dem Stand oder `/vos/erase`. Die Wartezeit-Regel ist fachlich (Mensch-Prüfpunkt R5 in `konzept.md`) und bleibt eine Warnung, keine Sperre.

## Vorbild
Stockkarte `apps/backend/src/harvests`, Migrationen `20250823115053_add_harvest_tracking` und `20250915181816_add_harvest_unit_fields`, `honey/withdrawal-conflicts.ts`, `honey-rules.ts` (`rateWaterContent`). Übernommen: Pfade, Status, Verteilung, Abschluss mit Aktionen. Neu: Sorte und Wassergehalt an der Ernte, Konflikte schon an der Ernte, Kopie des Volk-Namens, Verfasser an Ernte-Aktionen.

## Später
3a-ii Oberfläche und Offline-Entwurf; alle weiteren Jobs aus `konzept.md` Abschnitt 10.

Review 2026-11-16: eingearbeitet
