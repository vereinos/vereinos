# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff Lager-Routen: unverändert `s.api`; alle Store-Pfade (`StockItems`, `ownItem`, `CreateStockMovement`, `UpdateStockItem`) filtern auf `owner_sub = actor.Sub`, fremde und unbekannte IDs geben dasselbe `ErrNotFound`. Der neue `?category=`-Filter wird gegen die Positivliste geprüft und als Parameter gebunden (`(? = '' OR i.category = ?)`), keine Injection.
- Halterin vs. Helfer: `bookFeedConsumption` sucht den Posten über `apiaries.owner_sub` des Stands der Fütterung (nicht über den Akteur), nur nicht archivierte `FEED`-Posten. Ein Helfer kann damit nie auf eigene Posten buchen und bekommt keine Rückmeldung (fehlender Posten, `pcs`-Einheit → stilles `nil`). Fütterungs-Sorten löst `resolveFeeding` gegen die Sorten der Halterin auf; `CreateAction`/`UpdateAction` verlangen weiter `writableHive(..., RoleEditor)`.
- Futtersorten-Bindung: `usableFeedType` lässt nur eingebaute IDs oder eigene, nicht archivierte `user_feed_types` (`owner_sub = actor.Sub`) zu; fremde UUIDs → 400 „Unknown feed type“ (gleiche Antwort wie unbekannt, kein Orakel). API normalisiert UUIDs auf Kleinbuchstaben und prüft das Format. Doppelte Bindung → 409 über `itemFree` plus Teil-Unique-Index als Datenbank-Absicherung. Archivieren leert die Bindung, auch wenn beim Zurückholen mit Konflikt eine Sorte mitkommt.
- `deleteFeedTypes` leert `stock_items.feed_type_id` nur für die per Besitzer gewählten IDs; da Bindungen nur an eigene Sorten möglich sind, trifft das keine fremden Posten.
- Bestandsbuch/Sperre: `holds.go` (Zeilen 29–31, 84, 106–107, 294–295, 315) bleibt auf `i.category = 'TREATMENT'` bzw. `ac.type = 'TREATMENT'` beschränkt; Fütterungs-Verbrauch hängt an Aktionen vom Typ `FEEDING` und landet weder in `medicine-records` noch in `medicine_record_holds`. Kategorie-Wechsel von/zu `TREATMENT` wird im Store mit 400 abgewiesen, Material kann also nicht nachträglich ins Bestandsbuch oder aus ihm heraus wandern. Produkt-/Katalog-/Wartezeitfelder an Material → 400.
- Manueller `CONSUMPTION`: positive Menge Pflicht (`!(q > 0)` fängt auch NaN), Grenzen wie bisher (±1e9), an `TREATMENT` 400; Pflicht von Lieferant/Charge für Arzneimittel-Erwerb ist in den Store gewandert und gilt weiter.
- Fütterung ändern/löschen: `syncConsumption` löscht zuerst die Buchung der Aktion; Löschen der Aktion entfernt sie per `ON DELETE CASCADE` auf `stock_movements.action_id`; Datumsänderung über die Durchsicht zieht nach.
- `/vos/export`: `feedTypeId` über `itemColumns`/`scanItem` am Posten; `/vos/erase`: `DELETE FROM stock_items WHERE owner_sub = ?` erfasst alle Kategorien, Sperren nur für Arzneimittel. `/vos/records` um Zweck „Bestandsführung Arbeitsmaterial“ (de/en) und Futtersorte ergänzt; Rechtsgrundlage unverändert.
- Logs/Fehler: `StockError`-Meldungen sind feste Texte ohne Werte; keine neuen Log-Ausgaben mit Mengen oder Namen.
- Migration 0014: nur neue nullable Spalte, Index, Teil-Unique-Index; bestehende Daten unberührt.
- Oberfläche: keine `dangerouslySetInnerHTML`, nur interner Link `/feed-types`; online-only wie bisher.
- Lieferkette/Härtung: keine neuen Abhängigkeiten (go.mod/package.json unverändert), kein `egress`, keine neuen Manifest-Rechte; `module.json` nur Version, `module-images.json` nur Eintrag entfernt.
- `./scripts/go-run go test ./modules/imkerei/...` grün.

Urteil: OK
