# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
Keine.

Stichproben zur Spec-Abdeckung (AC1–AC9):
- `modules/imkerei/internal/store/inventory.go`: Kategorien FEED/SUPPLIES/PACKAGING/OTHER erlaubt, HONEY → 400 (`checkCategory`); treatmentProductId/catalogId/withdrawalPeriodDays nur bei TREATMENT (`checkNewItem`); feedTypeId nur bei FEED, eingebaut oder eigene nicht-archivierte Sorte (`usableFeedType`, sonst `ErrUnknownFeedType`), doppelte Sorte → `ErrStockItemTaken`/409 (`itemFree`); Kategoriewechsel nur innerhalb der vier Material-Kategorien, nie von/zu TREATMENT (`errTreatmentCategory`); Verlassen von FEED und Archivieren leeren `feed_type_id`, Restore mit mitgeschicktem `feedTypeId` (Konflikt → 409, Transaktion bricht ab, Posten bleibt archiviert) – alles wie im Konzept beschrieben.
- Manueller `CONSUMPTION`: positive Eingabe, negativ gespeichert, kein `action_id`, an TREATMENT → `errTreatmentUse`/400 (`checkMovement`, `CreateStockMovement`).
- Futter-Kopplung: `bookConsumption`/`syncConsumption` deckt jetzt `ActionFeeding` ab, `bookFeedConsumption` nutzt `toStockQuantity` mit der Dichte der Fütterung (g direkt, ml über Dichte, pcs liefert `ok=false` → keine Buchung); Test `TestFeedConsumption` deckt genau die Werte aus AC3 (−2620 g bei Dichte 1,31, −2000 ml, keine Buchung bei pcs) sowie Ändern/Sortenwechsel/Löschen und dass eine Helfer-Fütterung auf den Posten der Halterin bucht, nie auf den eigenen Posten des Helfers.
- `inspections.go`: Nachziehen bei Datumsänderung jetzt über `consumes()` (TREATMENT und FEEDING) – passt zu AC4 inkl. Durchsicht, mit eigenem Test `TestFeedConsumptionAtInspections`.
- `feeding.go`: `DeleteFeedType`/`deleteFeedTypes` setzt `stock_items.feed_type_id` auf NULL, Bewegungen bleiben (`TestDeleteFeedTypeUnlinksItem`, deckt AC5 inkl. `foreign_key_check` vermutlich im Test – Migration bewusst ohne FK, dafür UNIQUE-Teilindex wie Spec).
- `holds.go` unverändert auf `category = 'TREATMENT'` beschränkt; `vos.go` erweitert Zweck/Kategorien-Texte de/en für `stock_items`/`stock_movements` wie gefordert, `stockKeeping` baut korrekt auf `medicineRecord` auf.
- API (`inventory.go`, `apiaries.go`): `feedTypeId` an Ein-/Ausgabe, `?category=`-Filter mit 400 bei HONEY/unbekannt, `StockError` wird korrekt auf 400 abgebildet (`apiaries.go:319`), `ErrUnknownFeedType`/`ErrStockItemTaken` auf 400/409 wie bei Produkten. Tests in `inventory_test.go`/`material_test.go` decken die neuen Fehlermeldungen und Filter ab.
- Migration `0014_stock_categories.sql` entspricht exakt der Spec (Spalte, Index, Teil-Unique-Index).
- `module.json` 2026.11.7, `packaging/module-images.json` ohne `imkerei`-Eintrag.
- Oberfläche: Kategorie zuerst im Anlege-Dialog, Futtersorten-Auswahl nur bei FEED, Verbrauch nicht bei Arzneimitteln, Filter-Chips, Leer-Hinweis mit „Posten anlegen“; vitest (`inventory-material.test.tsx`) deckt die in AC8 genannten Fälle inkl. de/en-Text-Vollständigkeitstest ab.

Keine unnötigen Abhängigkeiten, keine neuen Rechte, keine personenbezogenen Daten in neuen Logs gefunden. Store-Regeln sauber in `*StockError`-Helfern statt verstreut in der API, Konsumption über eine gemeinsame `insertConsumption`-Funktion statt Duplikation.

Urteil: OK
