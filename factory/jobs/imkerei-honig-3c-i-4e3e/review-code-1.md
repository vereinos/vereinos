# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
Keine Befunde mit hoch/mittel. Stichproben:

- Migration `0015_honey.sql`: Tabellen `STRICT`, Unique-Constraints, Fremdschlüssel wie spezifiziert (`honey_lots` CASCADE von `harvests` über `SET NULL`, `jar_type_parts`/`honey_fillings` ohne `ON DELETE` auf Items wie gefordert). Entspricht Spec Abschnitt „Migration 0015“.
- Losnummer-Vorschlag (`HoneyTypeCode`, `nextLotNumber`, `SuggestLotNumber`) und Wassergehalt-Ampel (`RateWaterContent`) tabellengetrieben getestet (`TestHoneyTypeCode`, `TestNextLotNumber`, `TestSuggestLotNumber`).
- Rückverfolgungs-Fenster: `TraceWindowDays = 365`, Berechnung `from = harvestDay.AddDate(0,0,-365)`, Bereich `[from, harvestDay]` (also 365 Tage vor plus Erntetag) – Grenztest `TestTrace` prüft explizit −365 (im Fenster), −366 (davor) und den Tag danach; passt zur vom Maintainer bestätigten Auslegung und zu den im build.md genannten Grenzen.
- Wartezeit-Bestätigung (E1): `ConfirmWithdrawal` verlangt vorhandene Konflikte (`errNoConflicts` sonst), setzt `withdrawal_ack_*`; `assignHarvests`/`UpdateHoneyLot` setzen `Ack = nil` bei geänderter Ernte-Liste zurück; `CreateFillings` verweigert mit `ErrWithdrawalUnconfirmed`, solange `NeedsAck()`. API gibt `confirmedBySelf` statt Kennung aus (im build.md als Auslegung dokumentiert, nachvollziehbar wegen fehlender Subject-Anzeige unter `/api`).
- Lagerregeln: `checkMovement`/`CreateStockMovement` verweigern `PURCHASE` auf `HONEY`, verlangen eine Losnummer mit Bestand (`openLots`, Epsilon-sicher) für `ADJUSTMENT`/`CONSUMPTION`, `UpdateStockItem` verweigert Kategoriewechsel von/zu `HONEY`; `DeleteStockItem` liefert `ErrStockItemLinked` für Posten in Glasart/Abfüllung. Deckt AC 9 ab.
- Abfüllung (`CreateFillings`): Transaktion mit Toleranzprüfung (`FillTolerance`, Epsilon), `resolveProduct` legt/entarchiviert Fertigware, `PRODUCTION`+`CONSUMPTION`-Bewegungen inkl. `lot_number`/`expiry_date`; fehlender Materialbestand nur `StockWarning`, keine Sperre (AC5, E13). `DeleteFilling` prüft Lagerbestand des Loses vor dem Löschen (`errFillingOutOfStock`), entspricht AC7.
- API-Routen (`server.go`): alle 14 Pfade aus der Spec vorhanden, ausschließlich mit `apiRight(RightWrite, …)`, kein Eintrag in `helperRoutes`/`helperPrefixes`, keine Pfade unter `/api/harvests`.
- Rollen-Tabellentest (`TestHoneyRoles`) deckt Halterin (200/201), Helfer EDITOR/VIEWER auf eigene Chargen-Pfade (404), Sitzung nur `staende.lesen`/`helfen` (403, auch GET) und fremde Origin bei Schreiben (403) ab; `TestHoneyLogs` bestätigt, dass Losnummer, Sorte, Menge, Notizen und Subject nicht im Log landen.
- Export/Erase (`members.go`, `vos.go`): neue Datenarten im Export mit `createdBySubject`/`confirmedBySubject` statt Kennung; `Erase` löscht `honey_lots`/`jar_types` vor `stock_items` (FK-sicher durch CASCADE/SET NULL-Reihenfolge), `/vos/records` nennt `honey_lots`, `honey_fillings`, `jar_types`, `jar_type_parts`; Stelle mit `R4` markiert wie von Spec verlangt. `TestHoneyExportErase`, `TestEraseHoney`, `TestMigration0015` prüfen `foreign_key_check` leer.
- Ernte-Anpassung: `ReopenHarvest` liefert `409 harvest_in_lot` bei zugeordneter Charge (AC8); `honeyLotId`/`honeyLotNumber` an Ernte-JSON und Export.
- Einfachheit: keine neue Abhängigkeit; Akzentfaltung über eigene `strings.Replacer`-Tabelle statt `x/text`, wie im build.md begründet.

Keine Abweichungen von spec.md oder docs/konzept-imkerei-etappe3.md gefunden, die nicht im build.md als Auslegung dokumentiert und nachvollziehbar wären. Die im build.md genannten Auslegungen (E1-Antwortform, „offenes Los“, Glasart-Löschung mit `SET NULL` bei Handbuchungen, archivierte Teile werden bei Abfüllung übersprungen) sind sachgerecht und mit Tests belegt.

Urteil: OK
