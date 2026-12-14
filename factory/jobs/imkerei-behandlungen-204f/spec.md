# Imkerei 1d-i: Behandlungsmittel, Erwerb mit Charge, Anwendung und Sperre

## Ziel
Wer Varroa behandelt, muss nach Art. 108 VO (EU) 2019/6 Erwerb und Anwendung von Tierarzneimitteln aufzeichnen und mindestens 5 Jahre (Abs. 4) vorhalten. Heute lehnt das Modul `TREATMENT` mit `400` ab. Nach diesem Job gibt es Mittel mit Wartezeit, Erwerb mit Lieferant und Charge, Behandlungen mit Charge und Verbrauch sowie die Daten des Bestandsbuchs je Zeitraum als JSON. Wird ein Volk, ein Stand oder die Person gelöscht (`/vos/erase`), bleiben diese Einträge gesperrt bis zum Ende der Frist. Pfade und JSON wie in Stockkarte; Druck, CSV und Betriebsdaten folgen in 1d-ii.

## Umfang
- **Schnitt:** 1d-i speichert die Pflichtangaben und hält sie vor. 1d-ii gibt sie aus (HTML, CSV, Betriebsdaten, siehe „Später“). Wirkstoffe und Zusammensetzung fehlen hier: `ingredients` ist immer `[]`. Eine nicht leere Liste ergibt `400` („ingredients are not supported yet“).
- **Mittel** (`/api/treatment-products`, `treatmentProductSchema`). `GET` (lesen) liefert die 12 eingebauten Mittel von Stockkarte (`isBuiltIn:true`, `userId:null`) und die eigenen, sortiert nach `isBuiltIn` absteigend, dann `name`. Die eingebauten stehen mit festen UUIDs, Werten und Wartezeiten aus der Migration `add_treatment_products` fest im Code. Mit `apiaryId` (oder Header `x-apiary-id`) eines erreichbaren fremden Stands kommen die Mittel der Halterin oder des Halters dazu; das ist neu gegenüber Stockkarte, damit Helfer deren Mittel wählen können.
  - `POST`, `PUT /{id}` und `DELETE /{id}` brauchen das Recht „schreiben“ und gelten nur für eigene Mittel. Eingebaute Mittel ergeben `403`, fremde oder unbekannte `404`, ein doppelter Name je Person `409`.
  - Grenzen: `name` 2–120, `physicalForm` und `applicationMethod` als Enum, `defaultUnit` bis 16, `density` > 0 bis 10, `withdrawalPeriodDays` 0–365 oder `null`.
  - `DELETE` setzt `product_id` in Behandlungen und Lagerposten auf `NULL`, wie Stockkarte. Die Kopie in der Behandlung bleibt (siehe unten).
- **Katalog:** `GET /api/veterinary-medicines` (lesen, neu) liefert `VETERINARY_MEDICINES_DE` (22 Mittel) mit Quelle und Stand (Uni Leipzig/VETIDATA, 2023-10-05), fest im Code. Wartezeiten gibt es dort nicht; sie kommen aus der Packungsbeilage.
- **Lager nur für Tierarzneimittel** (`/api/inventory/items…`, `inventory.schema.ts`). Ein Lagerposten gehört der Person (`owner_sub`), Rechte „lesen“/„schreiben“, fremd `404`.
  - **Lagerposten:** `category` nur `TREATMENT`; andere Kategorien ergeben `400` („<category> items are not supported yet“), ebenso `feedTypeId`, `salePriceGross` und `vatRate`.
  - **Aus dem Katalog:** Mit `catalogId` legt das Modul ein eigenes Mittel mit dem Katalognamen an oder nimmt das vorhandene (`resolveCatalogProduct`). Die Einheit steht dann fest, und `withdrawalPeriodDays` geht an dieses Mittel. `withdrawalPeriodDays` ohne `catalogId` ergibt `400`.
  - **Ändern und Löschen:** `PATCH` wie `updateStockItemSchema` (mit `archived`). `DELETE` ergibt `409`, sobald es Bewegungen gibt.
  - **Bewegungen** (`…/movements`): `PURCHASE` braucht `quantity > 0`, `supplier` und `lotNumber` (sonst `400` mit dem Text von Stockkarte). `ADJUSTMENT` braucht `quantity ≠ 0`. Dazu `date`, `expiryDate`, `totalPrice` und `note` (bis 1000). Löschen lassen sich Bewegungen nicht.
  - **Verbrauch** (`syncActionConsumption`): Jedes Schreiben einer `TREATMENT`-Aktion mit `productId` ersetzt in derselben Transaktion ihre `CONSUMPTION`-Bewegung. Gebucht wird auf den nicht archivierten Posten der Halterin oder des Halters mit diesem Mittel, umgerechnet wie `toStockQuantity` und mit `lotNumber`. Wird die Aktion gelöscht, verschwindet die Bewegung mit.
  - **Chargen:** `…/lots` listet Chargen mit Rest > 1e-6, die zuerst ablaufende zuerst. `quantity` und `lastMovementAt` am Posten kommen aus den Bewegungen.
- **Behandlung** (`treatmentActionDetailsSchema`): `TREATMENT` ist erlaubt einzeln, an Durchsichten und in `inspect`. `HARVEST` ergibt weiter `400`.
  - **Felder:** `product` 1–200, `productId?`, `quantity` > 0 bis 1 000 000 oder `null`, `unit` (`ml`, `l`, `L`, `g`, `pcs`), `lotNumber` (getrimmt, bis 100, leer wird `null`), `duration` bis 100, `miteCountMethod`, `miteCountBefore`/`miteCountAfter` 0–1 000 000, `miteSampleSize` 1–100 000.
  - **`productId`** muss ein eingebautes Mittel sein, ein eigenes (nur an eigenen Ständen) oder eines der Halterin oder des Halters des Stands. Alles andere ergibt `400` („Unknown treatment product“). Ein Helfer bringt also keine eigenen Mittel in eine fremde Stockkarte.
  - **Kopie beim Schreiben** (neu gegenüber Stockkarte): Mit `productId` werden `product` (der Name des Mittels) und `withdrawal_period_days` in die Behandlung kopiert. Ändert man später das Mittel, bleibt das Bestandsbuch richtig.
  - **Ausgabe** wie Stockkarte metrisch: `ml`/`L` nach der Regel der Fütterung, `g` auf 0,1 gerundet, `pcs` unverändert. Leere Felder fehlen.
  - **`PATCH`-Vergleich** an Durchsichten wie bei den übrigen Arten.
  - **Stand-Modus:** `lastTreatment` ist das Datum der letzten Behandlung.
- **Bestandsbuch-Daten:** `GET /api/inventory/medicine-records?from&to` (Recht `imkerei.nachweise.drucken`, `from > to` ergibt `400`) liefert `medicineRecordsResponseSchema`, aufsteigend nach Datum.
  - **Inhalt:** Erwerb und Korrekturen eigener `TREATMENT`-Posten und Behandlungen an Völkern eigener Stände. Dazu kommen die eigenen gesperrten Einträge (siehe unten) mit dem zusätzlichen Feld `held:true`.
  - **Wartezeit:** `withdrawalUntil` ist das Datum plus die kopierte Wartezeit.
  - **`administeredBy`:** der Anzeigename aus Sitzung oder Verzeichnis, sonst `null`.
  - **Mengen** sind die gespeicherten, ungerundet.
- **Sperre statt Löschen:** Neue Tabelle `medicine_record_holds`.
  - **Felder:** `owner_sub`, `kind` (`ACQUISITION`/`ADMINISTRATION`), `source_id` mit `UNIQUE(kind, source_id)`, Datum, Art der Bewegung, Mittel, Menge, Einheit, Charge, Lieferant, Ablaufdatum, Name von Stand und Volk, Wartezeit, Dauer und `held_until` = Datum + 5 Jahre.
  - **Bewusst nicht gespeichert:** keine Notizen, kein Verfasser, keine Koordinaten.
  - **Wann:** In derselben Transaktion vor dem Löschen sperrt das Modul alle Einträge mit `held_until > jetzt`. Das gilt bei `/vos/erase` (Erwerb und Behandlungen der Person), `DELETE /api/apiaries/{id}`, `DELETE /api/hives/{id}/permanent` und beim Rückgängig eines Ablegers mit `force`.
  - **Keine Sperre:** Löscht man einzelne Aktionen oder Durchsichten oder ersetzt man ihre Aktionen per `PATCH`, gilt das als Korrektur der Halterin oder des Halters.
  - **Ende:** Abgelaufene Sperren löscht das Modul beim Start und stündlich (eigener Ticker in `cmd/imkerei`, unabhängig vom Verzeichnis).
- **Migration** `0008_treatments.sql` (`STRICT`) mit `treatment_products`, `stock_items`, `stock_movements` (`action_id` FK mit Kaskade, **ohne** Verfasser-Spalte), `treatment_actions` und `medicine_record_holds`. 0001–0007 bleiben unverändert.
- **Dateien:**
  - Neu: `internal/store/` `treatments.go`, `inventory.go`, `holds.go`; `internal/api/` `treatments.go`, `inventory.go`; Katalogdaten in `internal/store/catalog.go`; alle mit Tests.
  - Angepasst: `store/actions.go`, `store/hives.go`, `store/apiaries.go`, `store/split.go`, `store/members.go` (Export/Erase), `api/actions.go`, `api/round.go`, `api/server.go`, `api/vos.go`, `cmd/imkerei`, `README.md` (API, Behandlungen, Lager, Sperre, Rollen, Datenarten) und `NOTICE` (Katalogdaten von Stockkarte).
  - `module.json` bleibt; `imkerei.nachweise.drucken` steht schon dort.

## Nicht im Umfang
HTML/Druck und CSV des Bestandsbuchs, Betriebsdaten, Wirkstoffe und `treatment-summary`/`treatment-ingredient-totals`, andere Lagerkategorien, Hinweise zur Wartezeit, Oberfläche, Kern-Code (`core/`, `sdk/`), neue Abhängigkeiten.

## Akzeptanzkriterien
1. `./scripts/check` ist grün, `TestImports` gilt weiter. `TestMigration0008`: Eine 0007-DB behält alle Zeilen, `user_version` ist 8.
2. Golden-Tests: `treatment-products` (eingebaut und eigen), `veterinary-medicines`, `action-create` `TREATMENT`, Lagerposten aus dem Katalog, `PURCHASE`, `lots`, `medicine-records`, `round` mit `lastTreatment` und `vos-export`.
3. Mittel (tabellengetrieben):
   - Eingebaute ändern ergibt `403`, fremde `404`, ein doppelter Name `409`.
   - Nicht leere `ingredients` ergeben `400`.
   - `DELETE` lässt `product` und die Wartezeit der Behandlung stehen.
   - Eine geänderte Wartezeit des Mittels ändert `withdrawalUntil` bestehender Behandlungen nicht.
4. `productId`: Unbekannt ergibt `400`. Ein Helfer mit eigenem Mittel an einem fremden Stand bekommt `400`, mit dem Mittel der Halterin `201`. `GET /api/treatment-products?apiaryId=` zeigt ihm deren Mittel, ohne erreichbaren Stand kommt `404`.
5. Lager:
   - `PURCHASE` ohne `supplier` oder `lotNumber` ergibt `400`, ebenso `ADJUSTMENT` mit 0 und die Kategorie `FEED`.
   - `DELETE` eines Postens mit Bewegungen ergibt `409`.
   - `withdrawalPeriodDays` ohne `catalogId` ergibt `400`.
   - Zweimal derselbe Katalogeintrag nutzt dasselbe eigene Mittel.
6. Verbrauch: 10 ml mit Posten in `ml` buchen −10 mit Charge. `PUT` auf 12 ml ersetzt die Buchung, `DELETE` der Aktion entfernt sie. Eine Behandlung durch einen Helfer bucht auf den Posten der Halterin. Zwei Chargen: Die früher ablaufende steht vorn, eine verbrauchte fehlt.
7. `medicine-records` für ein Jahr:
   - Enthält genau Erwerb und Korrekturen sowie die Behandlungen eigener Stände dieses Jahres.
   - `withdrawalUntil` = Datum + Tage.
   - Ohne `imkerei.nachweise.drucken` kommt `403`. Ein Helfer sieht die Einträge fremder Stände nicht.
8. Sperre:
   - Nach `/vos/erase` der Halterin (Behandlung vor 1 Jahr, Erwerb, Behandlung vor 6 Jahren) liefert `/api` nichts mehr. `/vos/export` zeigt `heldMedicineRecords` mit genau 2 Einträgen, ohne Notiz und ohne Verfasser.
   - Ein zweites Erase legt nichts doppelt an.
   - Mit einer Uhr nach `held_until` löscht der Lauf die Sperren.
9. `DELETE …/permanent`, `DELETE /api/apiaries/{id}` und Rückgängig mit `force` sperren die Behandlungen. `medicine-records` zeigt sie danach mit `held:true`. `DELETE /api/actions/{id}` sperrt nichts.
10. `TestRoleMatrix` deckt die neuen Pfade ab: `VIEWER` legt keine Behandlung an (`403`), ein Fremder bekommt `404`. Der Log-Test mit Markern in Mittelname, Charge, Lieferant und Notiz: Im Log steht keiner. Fehlertexte nennen keinen Wert.

## Sicherheit & Datenschutz
- **Betroffene** ist die Halterin oder der Halter.
- **Neu gespeichert:**
  - eigene Mittel (Name, Wartezeit), Lagerposten, Bewegungen mit `supplier` (Freitext, kann eine natürliche Person sein), Charge, Preis und Notiz
  - Behandlungen (Mittel, Menge, Charge, Dauer, Milbenzählung) und Sperren
- **Datensparsam:** Bewegungen haben keine Verfasser-Kennung, der Verbrauch hängt an der Aktion. Sperren enthalten nur, was Art. 108 Abs. 2 verlangt.
- **Löschfristen:**
  - Mittel, Lagerposten und Bewegungen enden mit `/vos/erase`.
  - Behandlungen enden wie Aktionen; Verfasser mit Erase oder 30-Tage-Abgleich.
  - Sperren enden 5 Jahre nach dem Datum des Eintrags, automatisch.
- **Rechtsgrundlage der Sperren** (`/vos/records`): Art. 6 Abs. 1 lit. c DSGVO i. V. m. Art. 108 Abs. 4 VO (EU) 2019/6. Die Löschung ist nach Art. 17 Abs. 3 lit. b ausgesetzt, die Verarbeitung eingeschränkt (Art. 18): kein Zugriff über `/api` außer für die Person selbst, Herausgabe über `/vos/export` (Auskunft, Kontrolle durch die Behörde).
  - **Annahme, für den Menschen zu prüfen:** Die Pflicht trifft die Halterin, der Verein führt das Buch für sie. Ob Art. 17 Abs. 3 lit. b für den Verein trägt, gehört in die Datenschutz-Prüfung (Label `needs-human`).
- **Rechte:** Jede Abfrage geht über `accessCTE`. Lager und eigene Mittel sind nur für die Person selbst. Mittel der Halterin sehen nur Helfer mit gültiger Freigabe.
- **Logs:** keine Mittelnamen, Chargen, Lieferanten, Notizen und Mengen.
- **Modulgrenzen:** keine Kern-Importe, kein Netzzugriff.

## Bedienung
Keine neue Oberfläche (Etappe 2). Fehlertexte bleiben englisch in NestJS-Form.

## Vorbild
Stockkarte (nur gelesen):
- `treatment-products.service.ts` und Migration `add_treatment_products` (eingebaute Mittel)
- `inventory.service.ts` (`createMovement`, `syncActionConsumption`, `listLots`, `medicineRecords`) und `consumption.ts`
- `actions.service.ts` (`assertTreatmentProductUsable`)
- `shared-schemas`: `treatments/`, `inventory/` (`veterinary-medicines.ts`), `actions/details.schema.ts`

Wir übernehmen Formen, Regeln und Katalogdaten. Neu gegenüber Stockkarte: die Kopie der Wartezeit, die Sperre und die Mittel der Halterin für Helfer.

## Später
- [ ] **1d-ii: Bestandsbuch-Ausgabe.**
  - `GET /api/inventory/medicine-records/{year}.html`: serverseitig, Print-CSS, keine Skripte, Texte de/en.
  - `…/{year}.csv` mit den Spalten von `buildMedicineRecordsCsv`.
  - Betriebsdaten `GET`/`PUT /api/holding/profile` (`beekeeperProfileSchema`) im Modul. Was fehlt, druckt eine Linie zum Ausfüllen von Hand.
  - **Entscheidung zu Name und Anschrift:** Die Halterin oder der Halter gibt sie selbst im Modul ein. Es gibt keinen Kern-Endpunkt.
    - **Datensparsam:** Der Kern öffnet keine Anschriften-Schnittstelle zu Modulen. Gespeichert wird nur, was die Person für diesen Zweck einträgt.
    - **Rechtlich tragfähig:** Maßgeblich ist der Halter, wie er beim Veterinäramt mit Registriernummer geführt wird. Das kann eine andere Anschrift oder eine Betriebsgemeinschaft sein als das Mitglied im Kern.
    - **Löschen:** Die Betriebsdaten enden mit Erase. Die Sperren brauchen sie nicht.
    - **Backlog:** Die Zeile „enger Endpunkt für Name und Anschrift des Halters“ in „Folgen aus modul-mitglieder-api-b8d8“ entfällt dann für die Imkerei.
- [ ] Wirkstoffe und Zusammensetzung (`active-ingredients`, `treatment-summary`, `treatment-ingredient-totals`, `units.ts`).
- [ ] Tierärztin oder Tierarzt bei verschreibungspflichtigen Mitteln (Art. 108 Abs. 2 lit. g); dafür ist ein neues Feld nötig.
- [ ] Korrekturen im Bestandsbuch als Storno sichtbar statt gelöscht.
- [ ] Hinweis auf das Ende der Wartezeit und auf fehlende Chargen über die Benachrichtigungen des Kerns.
- [ ] Datenschutz-Prüfung der Sperre (siehe oben), danach `docs/datenschutz/imkerei.md`.
