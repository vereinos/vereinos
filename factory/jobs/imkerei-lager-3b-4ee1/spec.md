# Imkerei 3b – Lager für Arbeitsmaterial

## Ziel
Eine Halterin führt im Lager bisher nur Tierarzneimittel; Gläser, Deckel, Etiketten, Rähmchen, Mittelwände und Futter verwaltet sie außerhalb. Danach führt sie alle Arbeitsmaterialien mit Zugang, Verbrauch, Bestand und Mindestbestand auf einer Seite, und Futter wird bei Fütterungen automatisch abgebucht (Konzept `docs/konzept-imkerei-etappe3.md`, Job 3b, E1–E15 wie empfohlen).

## Umfang
- **Migration `0014_stock_categories.sql`:** `stock_items.feed_type_id TEXT` (ohne FK: eingebaute ID oder `user_feed_types.id`, wie `feeding_actions.feed_type_id`), Index darauf, `UNIQUE (owner_sub, feed_type_id)` (Teilindex `WHERE feed_type_id IS NOT NULL`). Die übrigen Spalten aus Konzept Abschnitt 4 (`honey_type`, `jar_type_id`, Preise, `REVERSAL`, `created_by_sub`) kommen erst mit 3c.
- **`internal/store/inventory.go`:** Kategorien `FEED`, `SUPPLIES`, `PACKAGING`, `OTHER` zulassen; `HONEY` bleibt `400` („… not supported yet“). Regeln:
  - `treatmentProductId`, `catalogId`, `withdrawalPeriodDays` nur bei `TREATMENT` (`400`); `TREATMENT` braucht weiter ein Mittel.
  - `feedTypeId` nur bei `FEED` und optional; muss eingebaut (`BuiltinFeedType`) oder eine eigene, nicht archivierte Futtersorte sein (`400` „Unknown feed type“); belegt ein anderer Posten diese Futtersorte, gibt es `409`.
  - Kategorie ändern: zwischen den vier Material-Kategorien ja, von/zu `TREATMENT` `400` (das Bestandsbuch hängt an `category = 'TREATMENT'`). Beim Wechsel weg von `FEED` wird `feed_type_id` geleert.
  - Archivieren leert `feed_type_id` (wie das Mittel); Zurückholen nimmt ein mitgeschicktes `feedTypeId` (Konflikt → `409`, Posten bleibt archiviert).
  - `salePriceGross`, `vatRate` bleiben `400`.
- **Bewegungen:** `PURCHASE` (Menge > 0; Lieferant und Charge nur bei `TREATMENT` Pflicht), `ADJUSTMENT` (≠ 0) und neu **manueller `CONSUMPTION`** für die Material-Kategorien: Der Client schickt eine positive Menge, gespeichert wird sie negativ, ohne `action_id`. Manueller Verbrauch an `TREATMENT` gibt `400`, denn der kommt nur aus Behandlungen. Mengen- und Textgrenzen wie heute. Manuelle Bewegungen bleiben unlöschbar; Fehler bucht man mit einer Korrektur aus.
- **Futter-Kopplung:** `syncConsumption` deckt auch `FEEDING` ab (wie `syncActionConsumption` in Stockkarte). Gibt es einen nicht archivierten `FEED`-Posten der Halterin des Stands mit der `feed_type_id` der Fütterung, wird `amount_g` mit `toStockQuantity` und der Dichte der Fütterung in seine Einheit umgerechnet (`g` direkt, `ml` über die Dichte, `pcs` nie) und als `CONSUMPTION` mit `action_id` gebucht, auch bei Fütterungen von Helfern. `bookConsumption` und das Nachziehen bei Datumsänderung in `inspections.go` gelten dann für Fütterungen wie für Behandlungen; Ändern und Löschen der Fütterung ersetzen bzw. entfernen die Buchung. Ältere Fütterungen werden nicht nachgebucht.
- **Futtersorte löschen** (`DeleteFeedType`, auch bei `/vos/erase`) setzt `stock_items.feed_type_id` auf `NULL`. Der Posten und seine Bewegungen bleiben.
- **API:** bestehende Routen `/api/inventory/items…` mit erweitertem Schema (`feedTypeId`, Bewegungsart `CONSUMPTION`) und den Rechten wie heute (`s.api`). Dazu `GET /api/inventory/items?category=` als optionaler Filter (`400` bei unbekannter Kategorie).
- **`/vos/export`:** `feedTypeId` am Posten. **`/vos/records`:** Zweck von `stock_items`/`stock_movements` um „Bestandsführung Arbeitsmaterial“ erweitern (de/en). Die Sperre (`holds.go`) bleibt auf `TREATMENT` beschränkt.
- **Oberfläche (`web/imkerei/src/pages/inventory/*`, `lib/inventory.ts`, `types/inventory.ts`, `api/hooks.ts`):** eine Lager-Seite für alle Kategorien. Filter-Chips „Alle / Futter / Arzneimittel / Material / Verpackung / Sonstiges“, Karten nach Kategorie gruppiert, Hinweis „unter Mindestbestand“ für alle Kategorien. Der Anlege-Dialog fragt zuerst die Kategorie ab; bei `FEED` gibt es eine Auswahl der Futtersorten (eingebaute und eigene, Link zu `/feed-types`), bei `TREATMENT` bleibt alles wie heute. Der Buchungs-Dialog hat Zugang, Verbrauch (nicht bei Arzneimitteln) und Korrektur. Der Verlauf zeigt bei Futter-Verbrauch „aus Fütterung“. Die Seite bleibt online-only wie heute (`useOfflineReason`, keine Warteschlange). Kopf- und Navigationstext „Lager“ statt „Arzneimittel-Lager“, alle Texte in `locales` de + en.
- **Doku/Version:** README-Abschnitt „Lager“ aktualisieren. `module.json` 2026.11.6 → 2026.11.7, Eintrag `imkerei` aus `packaging/module-images.json` entfernen (CONTRIBUTING, Modul-Images).

## Nicht im Umfang
- Abbuchung bei Abfüllung, Glasarten/Stückliste, `HONEY`, Verkaufspreise, `PRODUCTION`/`SALE`/`REVERSAL` (3c). Eine eigene Schnittstelle wird nicht vorbereitet: 3c bucht über dieselbe Store-Funktion für Bewegungen.
- Belege/Fotos an Bewegungen (3d), Kern-Benachrichtigung bei Mindestbestand, Offline-Buchungen.
- Rechte der bestehenden Lager-Routen ändern (Lesen mit `staende.lesen` bleibt; die Daten sind ohnehin nur eigene).

## Akzeptanzkriterien
1. Store-Tests (tabellengetrieben) decken ab: Anlegen je Kategorie, `HONEY` → 400, `feedTypeId` an Nicht-`FEED` → 400, unbekannte/fremde Futtersorte → 400, doppelte Futtersorte → 409, Kategorie-Wechsel `TREATMENT`↔Material → 400, Wechsel weg von `FEED` leert die Kopplung.
2. Manueller `CONSUMPTION` an einem `PACKAGING`-Posten mit Menge 50 senkt `quantity` um 50; an `TREATMENT` → 400; Menge ≤ 0 → 400.
3. Eine Fütterung mit `SYRUP_3_2`, 2 l, an einem Volk der Halterin bucht beim gekoppelten `g`-Posten −2620 g (Dichte 1,31) und beim `ml`-Posten −2000 ml; beim `pcs`-Posten gibt es keine Buchung.
4. Wird die Fütterung geändert (Menge, Sorte, Datum, auch über die Durchsicht), ersetzt das die Buchung; Löschen entfernt sie. Eine Helfer-Fütterung (EDITOR) bucht auf den Posten der Halterin, nie auf einen eigenen Posten des Helfers.
5. Löschen einer eigenen Futtersorte leert `feed_type_id`; `PRAGMA foreign_key_check` bleibt leer, Bewegungen bleiben.
6. Bestandsbuch (`medicine-records`, Druck, CSV) und `medicine_record_holds` enthalten keine Material-Posten (Test mit einem `FEED`- und einem `SUPPLIES`-Posten).
7. Rollentest: Helfer und Gast bekommen auf `/api/inventory/items` der Halterin keine Daten (404 bzw. 403 wie heute). `/vos/export` enthält `feedTypeId`; `/vos/erase` löscht alle Kategorien.
8. vitest: Kategorie-Filter, Futtersorten-Auswahl nur bei Futter, kein „Verbrauch“ bei Arzneimitteln, Mindestbestand-Hinweis bei einem Material-Posten, Texte de/en vorhanden.
9. `./scripts/check` grün und `./scripts/browsercheck` ohne Befund für `/inventory` (360 px/Desktop, hell/dunkel, axe).

## Sicherheit & Datenschutz
- Lagerposten gehören `owner_sub`; fremde und unbekannte IDs geben dasselbe `404`. Helfer greifen nur indirekt über die Abbuchung durch Fütterung/Behandlung auf das Lager zu und bekommen keine Rückmeldung zu Posten oder Bestand.
- Personenbezogen ist höchstens der Lieferant (Freitext). Löschfrist wie heute: mit dem Posten oder per `/vos/erase`; nur Arzneimittel-Erwerb bleibt gesperrt. Keine Mengen oder Namen in Logs.
- Keine neuen Abhängigkeiten, kein `egress`, keine neuen Rechte.

## Bedienung
Kein Assistent: Dialoge mit „Abbrechen“. Bei leerer Liste je Kategorie gibt es einen kurzen Hinweis mit Knopf „Posten anlegen“. Material-3-Tokens, alle Texte über i18n (de, en).

## Vorbild
Stockkarte `20261019113306_inventory` und `…_inventory_categories_catalog`: Kategorien ohne `EQUIPMENT`, `feedTypeId` je Person eindeutig, `syncActionConsumption` mit `toStockQuantity`. Übernommen werden Kopplung und Umrechnung. Neu gegenüber Stockkarte ist der manuelle Verbrauch für Material.

## Später
3c: Glasarten-Stückliste aus `PACKAGING`-Posten, Abbuchung bei Abfüllung, `HONEY`. 3d: Belege an Zugängen. Mindestbestand als Kern-Benachrichtigung.
