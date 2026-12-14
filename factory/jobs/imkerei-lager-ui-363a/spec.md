# Imkerei 2d-ii-a: Tierarzneimittel-Lager in der Oberfläche

## Ziel
Imkerinnen und Imker müssen den Erwerb von Tierarzneimitteln mit Lieferant und Charge belegen (Art. 108 VO (EU) 2019/6). Bisher geht das nur über die API (`/api/inventory/…`, Backend fertig). Danach führen sie ihr Lager auf der Seite `/inventory`: Posten aus Katalog oder eigenem Mittel anlegen, Erwerb und Korrekturen buchen, Bewegungen und Chargen ansehen, Posten archivieren. Die Mengen werden dabei nie gerundet gespeichert.

## Umfang
Nur `web/imkerei`. Kein Backend, keine Kern- oder Modul-Migration (0013 bleibt frei).
- **Typen** (`src/types/inventory.ts`, Export über `@/types`): `StockItem`, `StockMovement`, `StockLot`, `VeterinaryMedicine` wie README „Lager“ und `store/catalog.go`. Dazu `StockUnit = 'g'|'ml'|'pcs'`, Eingabeeinheiten `DISPLAY_UNITS` (`g`: kg, g; `ml`: l, ml; `pcs`) und Grenzen (Name 1–100, Notiz 1000, Lieferant 200, Charge 100, Menge ≤ 10⁹).
- **Exakte Mengen** (`src/lib/stock-units.ts`): `toBaseQuantity(text, displayUnit)` liest Dezimalkomma oder -punkt und rechnet kg/l → g/ml durch **Verschieben des Kommas im Text**, nicht mit `× 1000` (`"1,1"` l ergibt 1100, nicht 1100.0000000000002). `formatStockQuantity` zeigt ab 1000 g/ml in kg/l, höchstens 3 Nachkommastellen. Gesendet werden nur aus der Eingabe gewonnene Werte, nie eine Anzeige. Beim Ändern ist `minQuantity` mit dem ungerundeten Wert vorbelegt (Grundeinheit); unverändert wird es nicht mitgeschickt.
- **API/Hooks** (`src/lib/api.ts`, `src/api/hooks.ts`): `useVeterinaryMedicines()`, `useStockItems(includeArchived)`, `useStockMovements(itemId)`, `useStockLots(itemId)` (nur bei offenem Detail), `useCreateStockItem`, `useUpdateStockItem` (PATCH), `useDeleteStockItem`, `useCreateStockMovement`. Nach jedem Schreiben werden Liste, Bewegungen und Chargen des Postens neu geladen.
- **Seite** `/inventory` (`src/pages/inventory/`, Seite plus Dialoge, nach dem Muster `pages/treatment-products.tsx`, Vorlage im Dateikopf nennen). Titel „Behandlungsmittel & Lager“, Link „Eigene Mittel verwalten“ auf `/treatment-products`; dort umgekehrt ein Link auf `/inventory`.
  - **Liste:** Karte je Posten mit Name, Bestand, Wartezeit, Datum der letzten Bewegung und dem Hinweis „Mindestbestand unterschritten“, wenn `quantity < minQuantity`. Schalter „Archivierte zeigen“ (`?includeArchived=true`). Leerer Zustand mit Knopf „Posten anlegen“.
  - **Posten anlegen** (Modal): Herkunft „Aus dem Katalog“ (Auswahl aus `veterinary-medicines`, Name vorbelegt, Einheit fest aus dem Katalog, Wartezeit optional 0–365 mit Hinweis „steht in der Packungsbeilage“, Quelle des Katalogs klein darunter) oder „Vorhandenes Mittel“ (eingebaute und eigene aus `useOwnTreatmentProducts`, Einheit g/ml/Stück). Dazu Mindestbestand und Notiz, beide optional. `category` immer `TREATMENT`. `409` erscheint als „Name oder Mittel schon im Lager“.
  - **Ändern** (Modal): Name, Mindestbestand, Notiz.
  - **Bewegung buchen** (Modal): „Erwerb“ (`PURCHASE`: Menge > 0, Pflichtfelder Lieferant und Charge, optional Ablaufdatum, Gesamtpreis, Notiz) oder „Korrektur“ (`ADJUSTMENT`: Auswahl Zugang/Abgang plus Menge > 0, gesendet mit Vorzeichen; Charge und Notiz optional). Datum vorbelegt mit heute. Einheit nach `DISPLAY_UNITS`.
  - **Verlauf** (Modal): Bewegungen, neueste zuerst, mit Art, Datum, Menge mit Vorzeichen, Charge, Lieferant und Ablauf. `CONSUMPTION` zeigt das Volk (`hiveName`) als Link auf `/hives/{hiveId}`, wenn vorhanden. Darüber die offenen Chargen aus `…/lots` mit Rest und Ablauf. Abgelaufene Chargen bekommen den Hinweis „abgelaufen“, Chargen mit Ablauf in den nächsten 30 Tagen „läuft bald ab“.
  - **Archivieren:** Bestätigung „Der Posten verbraucht danach nichts mehr; das Mittel wird gelöst.“, dann PATCH `archived:true`. Archivierte Posten sind nur lesbar (kein Zurückholen). **Löschen** gibt es nur ohne Bewegungen (`lastMovementAt === null`); `409` erscheint als „Hat Bewegungen – bitte archivieren“.
- **Nur mit Netz:** Die Seite liest über React Query ohne Kopie in IndexedDB. Ohne Netz sind alle Schreib-Knöpfe aus, mit dem Hinweis „Lager nur mit Netz“ (`useOfflineReason`, `aria-describedby`). Keine neue `SaveKind`: Das Lager ist keine Offline-Erfassung. `lib/save.ts`, `queue.ts` und `sync.ts` bleiben unverändert.
- **Menü** (`src/lib/nav.ts`): Der Eintrag „Behandlungsmittel“ wird **„Lager“** (en „Stock“) mit `/inventory`, Symbol `inventory`, Recht `imkerei.staende.lesen`, aktiv auf `/inventory` und `/treatment-products`. Grund für die Kürze: `<vos-nav>` kennt nur einen Text (sdk/nav.md), und mobil kürzt die Bar „Behandlungsmittel“. Den vollen Namen trägt die Seite. Route in `src/app.tsx`.
- **Fehlerbehebung** `pages/hive-detail.tsx:448`: `foreign={a !== undefined && a.role !== 'OWNER'}`, solange der Stand lädt. Das ist nur diese Zeile, weil der Parallel-Job imkerei-loeschen-offline-8044 die Seite ebenfalls berührt.
- **i18n** de und en, **Tests** (vitest, `test/fake-server.ts` um Lager, Bewegungen, Chargen und Katalog erweitern), README-Abschnitt „Oberfläche“ (Weg-Tabelle, Menü) anpassen.

## Nicht im Umfang
Chargen-Vorschlag im Behandlungsdialog, Bestandsbuch-Seite (Druck/CSV) und Betriebsdaten, Zurückholen archivierter Posten, Ändern oder Löschen von Bewegungen (das Backend erlaubt es nicht), andere Kategorien (Futter, Honig), Offline-Kopien des Lagers, Backend sowie `action-form.tsx`, `inspection-form.tsx`, `batch/`, `queue`/`sync`.

## Akzeptanzkriterien
1. Ein Posten aus dem Katalog mit Wartezeit 0 sendet `POST /api/inventory/items` mit `catalogId`, `category:"TREATMENT"`, `unit` aus dem Katalog und `withdrawalPeriodDays:0`. Die Liste zeigt ihn mit Bestand 0 (Test).
2. Ein Posten aus einem eigenen Mittel sendet `treatmentProductId` ohne `catalogId`. `409` zeigt „Name oder Mittel schon im Lager“ (Test).
3. Erwerb mit „1,1 l“ sendet `quantity: 1100` (exakt), dazu `supplier`, `lotNumber` und `expiryDate`. Ohne Lieferant oder Charge erscheint ein Feldfehler und es geht kein Request raus (Test).
4. Unit-Tests für `toBaseQuantity`: „0,0035“ l → 3.5, „2,5“ ml → 2.5, „1.1“ kg → 1100, „1,“ und „abc“ ungültig; `formatStockQuantity` für 1500 ml → „1,5 l“ (Test).
5. Korrektur „Abgang 2,5 g“ sendet `type:"ADJUSTMENT"`, `quantity:-2.5` (Test).
6. Ändern nur der Notiz sendet kein `minQuantity`. Ein Mindestbestand von 0,35 ml erscheint im Feld als „0,35“ (Test).
7. Der Verlauf zeigt eine `CONSUMPTION` mit Link aufs Volk und die Chargen in der Reihenfolge des Servers mit „abgelaufen“ oder „läuft bald ab“ (Test).
8. Archivieren nach Bestätigung sendet `archived:true`. Der Posten verschwindet und erscheint mit „Archivierte zeigen“ ohne Schreib-Knöpfe. Löschen steht nur ohne Bewegungen bereit (Test).
9. Ohne Netz sind alle Schreib-Knöpfe aus und tragen den Hinweis „Lager nur mit Netz“. Ohne `imkerei.staende.schreiben` gibt es keine Schreib-Knöpfe (Test).
10. Das Menü zeigt „Lager“ auf `/inventory`, aktiv auch auf `/treatment-products`. `nav.test.ts` und `app-nav.test.tsx` sind angepasst, und ein Test prüft, dass jede Menü-Beschriftung in de und en höchstens 12 Zeichen hat.
11. Auf der Volk-Seite der Halterin ist `foreign` falsch, solange der Stand noch lädt (Test mit verzögertem `GET /api/apiaries/{id}`).
12. `no-fixed-colors.test.ts` und `i18n.test.tsx` sind grün, `./scripts/check` endet mit Exit 0.

## Sicherheit & Datenschutz
- Der Server prüft alle Rechte; die Oberfläche blendet nur aus. Lesen braucht `imkerei.staende.lesen`, Schreiben `imkerei.staende.schreiben`. Das Lager gehört der Person: Helfer sehen nur ihr eigenes, fremde Posten ergeben `404`.
- Lieferant, Charge, Preis und Notiz sind Betriebsdaten. Ein Lieferant kann eine Person sein. Nichts davon landet in Logs, im Local Storage oder in IndexedDB, und der Service Worker cacht keine API.
- Löschfristen und Sperre der Bestandsbuch-Einträge regelt das Backend (README „Sperre“). Die Oberfläche bietet für Bewegungen kein Löschen an.

## Bedienung
Kein Assistent. Modale wie bei Behandlungsmitteln mit „Abbrechen“. Material-3-Tokens, mobil zuerst, Karten statt Tabelle, Felder mit Beschriftung, Fehler und Hinweise über `aria-describedby`. Mengen mit `inputMode="decimal"`, Datum als `<input type="date">`.

## Vorbild
Stockkarte `apps/frontend/src/pages/inventory/` (`inventory-page.tsx`, `stock-item-card.tsx`, `stock-item-dialog.tsx`, `stock-movement-dialog.tsx`, `stock-history-dialog.tsx`, `stock-units.ts`). Wir übernehmen die Karten, die Dialogaufteilung, die Anzeigeeinheiten und die Katalog-Herkunft. Neu sind die Umrechnung ohne Fließkomma-Multiplikation, Korrektur mit Zugang/Abgang und der Netz-Hinweis. Weg fallen Honig- und Futterposten.

## Später
- **2d-ii-b Chargen-Vorschlag:** Im Behandlungsdialog (`treatment-fields.tsx`) die Charge aus `…/lots` des Lagerpostens zum gewählten Mittel vorschlagen (nur `OWNER`, denn Helfer sehen das Lager der Halterin nicht), mit Wechsel zu Freitext wie Stockkarte `treatment-lot-field.tsx`. Erst nach imkerei-loeschen-offline-8044, wegen der Durchsicht-Formulare.
- **2d-iii** Bestandsbuch-Seite und Betriebsdaten (siehe imkerei-behandlungen-ui-d0e7 „Später“).
- Archivierte Posten zurückholen, eigenes Symbol für Futtersorten (beide Einträge nutzen `inventory`).
