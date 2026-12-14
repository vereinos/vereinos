# Imkerei 1c-ii-e: Eigene Futtersorten

## Ziel
Wer mit einem bestimmten Fertigfutter arbeitet (etwa ein Invertsirup mit bekannter Dichte und Zuckergehalt), kann heute nur die 10 eingebauten Sorten wählen oder Freitext eingeben, für den das Modul keine `amountG`/`sugarG` rechnet; eine `feedTypeId` als UUID ergibt `400`. Nach diesem Job legt eine Person eigene Sorten wie in Stockkarte an, eine Fütterung mit `feedTypeId` oder passendem Namen rechnet damit, und der Verlauf bleibt stabil, weil die Fütterung Name, Dichte und Zucker als Kopie speichert.

## Umfang
- **Eigentum:** Sorten gehören der Person (`owner_sub`), nicht dem Verein (Maintainer-Entscheidung, wie Stockkarte: persönliche Bezugsdaten). Helfer nutzen an fremden Ständen die eingebauten Sorten und die der Halterin oder des Halters, nie eigene (Muster der Behandlungsmittel aus 1d-i).
- **Endpunkte** `/api/users/feed-types` (Pfade und JSON von Stockkarte, `userFeedTypeSchema`): `{id, label, form, density, sugarContent, archived}`, ohne `userId`.
  - `GET` (Recht lesen): die eigenen Sorten, nach `label` aufsteigend, auch archivierte. Mit `apiaryId`/`x-apiary-id` eines fremden erreichbaren Stands kommen **statt** der eigenen die Sorten der Halterin oder des Halters, denn nur die sind dort nutzbar; das gilt nur für Rolle `EDITOR` oder höher, ein `VIEWER` bekommt eine leere Liste (Folge-Befund aus 1d-i). Unerreichbar ergibt `404`, `all` oder kein Stand die eigenen.
  - `POST` (schreiben): `label` 1–80 (getrimmt, je Person einmalig, sonst `409`), `form` aus `FEED_FORMS` (`SYRUP`, `INVERT_SYRUP`, `FONDANT`, `CANDY`, `DRY_SUGAR`, `HONEY`, `PROTEIN`, `OTHER`), `density` `null` oder > 0 bis 2, `sugarContent` 0–100 (Pflicht). `201`.
  - `PUT /{id}` (schreiben): ändert die gesendeten Felder, dazu `archived`. `DELETE /{id}` (schreiben): `204`, setzt `feed_type_id` betroffener Fütterungen auf `NULL`; die Kopie bleibt. Fremde oder unbekannte Sorten ergeben `404`. Fehlertexte nennen Felder, nie Werte.
- **Fütterung mit eigener Sorte** (`resolveFeeding`, in derselben Transaktion wie `resolveTreatment`; gilt einzeln, an Durchsichten, beim `PATCH`, bei `PUT /api/actions/{id}` und in `inspect`):
  - `feedTypeId` darf eine UUID sein. Sie muss eine Sorte der Halterin oder des Halters des Volks sein, auch archiviert (wie Stockkarte per `id`), sonst `400` („Unknown feed type“). Eingebaute IDs wie bisher.
  - Ohne `feedTypeId` und ohne eingebauten Treffer (`builtinFeedTypeID` geht vor) wird `feedType` mit den nicht archivierten Sorten der Halterin verglichen (getrimmt, Groß/Klein egal; Stockkarte: `sameFeedLabel`) und `feedTypeId` gesetzt.
  - **Kopie beim Schreiben** (neu gegenüber Stockkarte, wie bei Mitteln): `feedType` wird das `label` der Sorte, `density` und `sugarContent` kommen aus der Sorte, sofern der Client sie nicht selbst sendet. Danach rechnet `deriveFeeding` `amountG` und `sugarG` wie heute. Ändern oder Löschen der Sorte und Erase ändern Fütterungen nicht.
  - Damit die Auflösung in der Transaktion läuft, wandern eingebaute Sorten und `deriveFeeding` von `api/feeding.go` nach `store/feeding.go` (reine Funktion, Tests ziehen mit); `api/feeding.go` behält Prüfung und Ausgabe (`feedingOut`).
  - `sameAction` bekommt `sameFeeding` wie `sameTreatment`: bei gleicher `feedTypeId` zählen die Kopien (`feedType`, `density`, `sugarContent`) und die abgeleiteten Werte nicht, außer der Client sendet `density`/`sugarContent` selbst. Dieselbe Liste per `PATCH` ändert also nichts.
- **Behandlungsmittel gleichziehen:** `TreatmentProducts` mit `apiaryId` liefert die Mittel der Halterin ebenfalls nur ab `EDITOR` (ein `VIEWER` bekommt eingebaute und eigene). Ein gemeinsamer Helfer `keeperFor(apiary, RoleEditor)` in `store/access.go` bedient beide; der Empfängertext in `/vos/records` für `treatment_products` nennt dann „Helfer mit Rolle EDITOR“.
- **Migration** `0009_feed_types.sql` (`STRICT`): `user_feed_types (id, owner_sub, label, form CHECK, density REAL CHECK (density > 0 AND density <= 2), sugar_content REAL CHECK 0–100, archived INTEGER CHECK IN (0,1), created_at, updated_at, UNIQUE (owner_sub, label))`. Kein FK von `feeding_actions.feed_type_id` (hält auch eingebaute IDs). 0001–0008 bleiben.
- **Pflicht-Endpunkte:** `/vos/export` bekommt `feedTypes` (eigene Sorten); `/vos/erase` löscht sie (Fütterungen fremder Stände verweisen nie darauf); `/vos/records` bekommt den Eintrag `user_feed_types` (Zweck, Löschfrist, Empfänger) und `feeding_actions` nennt die Kopie.
- **Lager:** `feedTypeId` an Lagerposten bleibt `400` (Kategorie `FEED` kommt mit Etappe 3).
- **Dateien:** neu `store/feeding.go`, `store/feeding_test.go`, `store/migrations/0009_feed_types.sql`, `api/feed_types.go`, `api/feed_types_test.go`, Golden `feed-types.json`, `feed-type-create.json`, `action-create-feeding-custom.json`; angepasst `api/feeding.go`, `api/actions.go`, `api/treatments.go`, `api/server.go`, `api/vos.go`, `store/actions.go`, `store/treatments.go`, `store/access.go`, `store/members.go`, `README.md` (API-Tabelle, Abschnitt „Fütterung“ und neuer Abschnitt „Futtersorten“, Rollen, Datenarten). `module.json` bleibt.

## Nicht im Umfang
Vereinsweite Sorten, Freigabe durch Admins, Lagerkategorie `FEED` und Verbrauch, Fütterungs-Berichte (`reports`), Einheiten-Vorlieben, Oberfläche (Etappe 2), Kern-Code, neue Abhängigkeiten.

## Akzeptanzkriterien
1. `./scripts/check` grün, `TestImports` gilt weiter. `TestMigration0009`: eine 0008-DB behält alle Zeilen, `user_version` ist 9.
2. Golden-Tests: `feed-types` (zwei Sorten, eine archiviert), `feed-type-create`, `action-create-feeding-custom` (mit `feedType` = Label, `density`, `sugarContent`, `amountG`, `sugarG`), `vos-export` mit `feedTypes`.
3. Sorten, tabellengetrieben: Label doppelt `409`; `label` leer oder 81 Zeichen, unbekannte `form`, `density` 0 oder 2,1, `sugarContent` 101 ergeben `400`; fremde Sorte `PUT`/`DELETE` `404`; `DELETE` liefert `204`, danach hat die Fütterung `feedTypeId` nicht mehr, aber unverändert `feedType`, `density`, `sugarContent`, `amountG`, `sugarG`.
4. Rechnen: Sorte „Mein Sirup“ (`INVERT_SYRUP`, Dichte 1,3, Zucker 70) mit 2 `l` ergibt `amountG` 2600, `sugarG` 1820. `feedType:"mein sirup "` ohne `feedTypeId` findet die Sorte; archiviert findet sie nur per `id`. Client-`density` 1,2 geht vor. Eine feste Sorte (`density:null`) mit `ml` ergibt kein `amountG`.
5. Nach `PUT` der Sorte (Zucker 60) bleiben alte Fütterungen bei 70; neue rechnen mit 60.
6. Helfer (`EDITOR`) am fremden Stand: eigene Sorte per `feedTypeId` `400` („Unknown feed type“), Sorte der Halterin `201`; `GET …/feed-types?apiaryId=` zeigt ihm genau deren Sorten. `VIEWER` bekommt dort `[]`, bei `treatment-products` nur eingebaute und eigene. Unbekannte UUID `400`, unerreichbarer Stand `404`.
7. `PATCH /api/inspections` mit der unveränderten Aktionsliste einer Fütterung mit eigener Sorte lässt `id` und Verfasser stehen.
8. Nach `/vos/erase` sind die Sorten weg, Fütterungen an Ständen anderer Halter bleiben unverändert. `TestRoleMatrix` deckt die vier Pfade ab; `TestNoNamesInDatabase` und der Log-Test tragen einen Marker im `label`: im Log steht keiner.

## Sicherheit & Datenschutz
- **Neu gespeichert:** eigene Sorten (Freitext `label`, Form, Dichte, Zucker, pseudonyme Kennung). Betroffene ist die Person selbst; die Kopie in der Fütterung gehört zur Stockkarte der Halterin oder des Halters.
- **Löschfristen:** Sorte bis `DELETE` oder `/vos/erase`; die Kopie endet wie die Fütterung (Aktion, Durchsicht, Volk, Stand, Erase der Halterin).
- **Rechte:** Kern-Rechte `imkerei.staende.lesen/schreiben`, dann `accessCTE`. Eigene Sorten sieht nur die Person; Sorten der Halterin sehen Helfer mit gültiger Freigabe ab `EDITOR`, ohne `owner_sub`. Fehlertexte und Logs enthalten keine Labels.
- **Modulgrenzen:** keine Kern-Importe, kein Netzzugriff, keine neue Abhängigkeit.

## Bedienung
Keine neue Oberfläche (Etappe 2). Fehlertexte bleiben englisch in NestJS-Form.

## Vorbild
Stockkarte (nur gelesen): `users/feed-types.service.ts`, `users.controller.ts` (`feed-types`), `shared-schemas/actions/feeding.ts` (`userFeedTypeSchema`, `FEED_FORMS`), `actions.service.ts` (`findUserFeedType`), `feeding-derivation.ts` (`sameFeedLabel`), Prisma `UserFeedType`. Übernommen: Pfade, Formen, Grenzen, Suche nach `id` und Label. Neu: Sorten der Halterin statt des Helfers, die Kopie von Label/Dichte/Zucker, `feed_type_id` wird beim Löschen `NULL`.

## Später
- Lagerkategorie `FEED` mit `feedTypeId` am Posten und Verbrauch durch Fütterungen (Etappe 3).
- Fütterungs-Auswertung je Stand und Jahr (`reports.service.ts`).
- Vereinsweite Sorten mit Freigabe, falls Vereine das wünschen (wie Rähmchenmaße, `PENDING`).
