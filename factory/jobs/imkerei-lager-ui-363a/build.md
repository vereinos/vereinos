## Runde 1
Status: FERTIG
Commits: 4c967e9 imkerei: stock of veterinary medicines in the UI (2d-ii-a)
Geändert:
- `web/imkerei/src/types/inventory.ts` (neu, Export über `types/index.ts`): `StockItem`, `StockMovement`, `StockLot`, `VeterinaryMedicine(Catalog)`, Ein-/Ausgabetypen, `StockUnit`, `DISPLAY_UNITS`, Grenzen (Name 1–100, Notiz 1000, Lieferant 200, Charge 100, Menge ≤ 10⁹).
- `web/imkerei/src/lib/stock-units.ts` (neu): `toBaseQuantity` verschiebt das Komma im Text (kein `× 1000`), `formatStockQuantity` (ab 1000 in kg/l, ≤ 3 Nachkommastellen, optional mit Vorzeichen), `quantityText` (ungerundete Vorbelegung, 0.35 → „0,35“).
- `web/imkerei/src/lib/api.ts`, `src/api/hooks.ts`: Lager- und Katalog-Aufrufe; `useVeterinaryMedicines`, `useStockItems(includeArchived)` (mit `keepPreviousData` beim Umschalten), `useStockMovements`/`useStockLots` (nur mit `itemId`, also nur bei offenem Verlauf), Mutationen invalidieren `['inventory']` (Listen, Bewegungen, Chargen) und `['treatment-products']` (Katalog legt ein Mittel an, Archivieren löst es). Nur Query-Cache.
- `web/imkerei/src/pages/inventory/` (neu): `inventory-page.tsx`, `stock-item-card.tsx`, `stock-item-dialog.tsx` (Anlegen/Ändern), `stock-movement-dialog.tsx` (Erwerb/Korrektur), `stock-history-dialog.tsx` (Chargen + Bewegungen); Vorlagen im Dateikopf.
- `web/imkerei/src/components/offline-reason.tsx`, `confirm-dialog.tsx`: optionaler eigener Grundtext (`text` bzw. `offlineText`) für „Lager nur mit Netz“; Standardverhalten unverändert.
- `web/imkerei/src/lib/nav.ts`, `src/app.tsx`: Menüeintrag „Lager“/„Stock“ auf `/inventory`, aktiv auch auf `/treatment-products`; Route.
- `web/imkerei/src/pages/treatment-products.tsx`: Brotkrumen Lager › Behandlungsmittel (Link auf `/inventory`).
- `web/imkerei/src/pages/hive-detail.tsx`: nur die Zeile `foreign={a !== undefined && a.role !== 'OWNER'}`.
- `web/imkerei/src/locales/de.json`, `en.json`: Abschnitt `inventory`, `nav.inventory` statt `nav.treatmentProducts`, neue Validierungstexte.
- Tests: `src/lib/stock-units.test.ts`, `src/inventory.test.tsx` (14 Fälle), `src/hive-foreign.test.tsx`, `src/lib/nav.test.ts` (+ Test „jede Menü-Beschriftung ≤ 12 Zeichen“ in de und en), `src/app-nav.test.tsx`; `src/test/fake-server.ts` um Katalog, Posten, Bewegungen, Chargen erweitert.
- `web/e2e/flows/imkerei/lager.spec.ts` (neu), `grundablauf.spec.ts` und `behandlungen.spec.ts` folgen dem neuen Menü.
- `modules/imkerei/README.md` (Stand, Menü, Weg-Tabelle `/inventory`), `docs/browserpruefung.md` (Ablauf `imkerei/lager`).
Prüfungen:
- `./scripts/check` – grün (Exit 0), ohne Wiederholung.
- `./scripts/browsercheck --flow imkerei/lager` – grün, `--flow imkerei/behandlungen` – grün, kompletter Lauf – grün (73 passed, Exit 0). Hinweise ohne Befund: axe „color-contrast ungeprüft“ an Dialogen (Backdrop, wie in bestehenden Abläufen) und 20-px-Radio/Checkbox-Eingaben in 48 px hohen Labels (gleiches Muster wie Ableger-Assistent und Durchsicht).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- AK 11: `HiveActions` hat bei geladenem Stand ohne Bearbeitungsrecht keinen Dialog, deshalb prüft `hive-foreign.test.tsx` die an `HiveActions` übergebene Prop über `vi.mock` mit verzögertem `GET /api/apiaries/a1`; ohne die Korrektur schlagen beide Fälle fehl (geprüft).
- Abweichungen/Entscheidungen: Mindestbestand wird beim Anlegen wie beim Ändern in der Grundeinheit (g/ml/Stk.) eingegeben, nicht mit kg/l-Auswahl. Korrektur verlangt eine bewusste Wahl Zugang/Abgang (kein Standard, eigener Feldfehler), damit kein Vorzeichen versehentlich falsch ist. Ablaufdatum geht als Mitternacht UTC (`dayToISO`), Buchungsdatum als Mittag lokal (`toInstant`). `null`-Wartezeit am Posten zeigt „Wartezeit nicht angegeben“ (nicht „ohne Wartezeit“), weil der Katalog keine Wartezeiten kennt. „Posten anlegen“ steht im Kopf nur, wenn es Posten gibt; sonst im leeren Zustand. Archivierte erscheinen bei „Archivierte zeigen“ in einem eigenen Abschnitt „Archiviert“ mit nur „Verlauf“.
- Der Schlüssel `nav.treatmentProducts` ist entfernt (nur Menü nutzte ihn).
- e2e `lager`: jedes Projekt nimmt ein anderes Katalogmittel (Name und Mittel je Person einmalig, alle Projekte teilen die Testperson).

## Runde 2
Status: FERTIG
Commits: 4b8a40e imkerei: minimum stock with unit choice, refuse over-precise amounts
Geändert:
- `web/imkerei/src/lib/stock-units.ts`: `MAX_BASE_DECIMALS = 6`; `toBaseQuantity` gibt bei mehr Nachkommastellen in der Grundeinheit `null` zurück (in kg/l also höchstens 9 eingegebene), `tooPrecise` für einen eigenen Feldfehler; neu `quantityTextIn(menge, anzeigeeinheit, sprache)` verschiebt das Komma im Text (2000 ml → „2“ l, 0.35 g → „0,00035“ kg), damit die Vorbelegung exakt zurückgeht.
- `web/imkerei/src/pages/inventory/stock-item-dialog.tsx`: Mindestbestand mit Einheiten-Auswahl wie im Buchungsdialog (`DISPLAY_UNITS`: kg/g, l/ml, Stk.), gemeinsamer Baustein `MinimumFields` für Anlegen und Bearbeiten. Anlegen: Auswahl aus, solange kein Mittel/keine Einheit gewählt ist; wechselt die Einheit des Postens, beginnt die Auswahl in der Grundeinheit. Bearbeiten: vorbelegt in der Einheit der Karte (`shownUnit`, ab 1000 in kg/l), ungerundet; sind Wert **und** Einheit unverändert, wird weder geprüft noch `minQuantity` gesendet (so bleibt auch ein gespeicherter Wert mit mehr als 6 Stellen unangetastet). Sichtbare Beschriftung „Einheit“, zugänglicher Name „Einheit des Mindestbestands“ (`aria-label`, enthält die sichtbare Beschriftung), weil beim Anlegen „Vorhandenes Mittel“ schon ein Feld „Einheit“ hat.
- `web/imkerei/src/pages/inventory/stock-movement-dialog.tsx`: Menge mit zu vielen Nachkommastellen zeigt „Zu viele Nachkommastellen …“ statt „Bitte eine Menge größer als 0“.
- `web/imkerei/src/locales/de.json`, `en.json`: `inventory.field.minQuantity` ohne `{{unit}}`, neu `inventory.field.minUnit`, `validation.stockPrecision`; `inventory.movement.price` ohne „€“.
- Tests: `src/lib/stock-units.test.ts` (Grenze 6/9 Stellen inkl. „1,12345678901234567“ l → `null`, `tooPrecise`, `quantityTextIn` mit Rundreise über `toBaseQuantity`), `src/inventory.test.tsx` (+3 Fälle: Anlegen „2“ l → 2000 und Auswahl aus ohne Mittel; Bearbeiten vorbelegt „2“ l, unverändert nicht gesendet, nur Einheit geändert → 2, Präzisionsfehler; gespeicherter Wert 1e-7 bleibt unangetastet; Präzisionsfehler im Buchungsdialog).
- `web/e2e/flows/imkerei/lager.spec.ts`, `docs/browserpruefung.md`, `modules/imkerei/README.md`: Mindestbestand jetzt „2“ l statt „2000“ ml, Vorbelegung „2“ l; README beschreibt Auswahl, Vorbelegung, Stellen-Grenze, Preis ohne Währung.
Prüfungen: `./scripts/check` – grün (Exit 0). `./scripts/browsercheck --flow imkerei/lager` – grün (5 passed, alle vier Projekte 0 Befunde, Exit 0; Hinweise ohne Befund wie Runde 1: axe ungeprüft 9, Ziele < 48 px mobil 2).
Review-Punkte:
- review-ux-1 #1 (Mindestbestand ohne Einheiten-Auswahl): behoben wie oben.
- review-ux-1 #2 (festes „€“): behoben durch neutrale Beschriftung „Gesamtpreis (optional)“ / „Total price (optional)“. Begründung: Der Server speichert `totalPrice` als bloße Zahl ohne Währung, es gibt keine Vereins- oder Moduleinstellung für eine Währung, und die Oberfläche zeigt den Preis nirgends an (kein Formatieren nötig). Eine aus `Intl`/Sprache abgeleitete Währung wäre geraten (Sprache ≠ Land ≠ Währung) und könnte falsch sein; neutral ist bis zu einer Vereinswährung im Kern ehrlicher.
- review-security-1 #1 (Nachkommastellen unbegrenzt): behoben, höchstens 6 Stellen in der Grundeinheit, mehr ergibt `null` und den Feldfehler „Zu viele Nachkommastellen“ (Buchen und Mindestbestand), nie stilles Runden.
Hinweise für Reviewer:
- Beim Anlegen beginnt der Mindestbestand in der Grundeinheit (ml/g), wie die Menge im Buchungsdialog; beim Bearbeiten in der Einheit der Karte.
- Nur die Einheit zu ändern (Wert gleich) gilt als Änderung und wird gesendet – „2“ in ml statt l ist ein anderer Wert.
- Im Anlegen-Formular gibt es bei „Vorhandenes Mittel“ zwei sichtbare „Einheit“-Beschriftungen (Posten und Mindestbestand); die zugänglichen Namen unterscheiden sich, die zweite steht direkt neben dem Feld „Mindestbestand“.
