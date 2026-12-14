# Security-Review Runde 1
## Befunde
1. [niedrig] web/imkerei/src/lib/stock-units.ts:8 – `DECIMAL` begrenzt die Zahl der Nachkommastellen nicht. Ab etwa 16 signifikanten Stellen weicht der gesendete Wert vom eingegebenen ab, z. B. „1,12345678901234567“ l ergibt `1123.4567890123458` statt …567. Für reale Erwerbsmengen spielt das keine Rolle, weil die Grenze der Genauigkeit von float64 im Backend erreicht ist. → Nachkommastellen in der Grundeinheit begrenzen, etwa auf 6 (`fraction.length - shift <= 6`, sonst `null`), damit nie stillschweigend gerundet wird.

## Ohne Befund geprüft
- Exakte Mengen (Art. 108): `toBaseQuantity` verschiebt das Komma im Text, ohne `× 1000`. „1,1“ l ergibt 1100, „0,0035“ l ergibt 3.5. „1,“ und „abc“ ergeben `null`. Gesendet wird nur, was aus der Eingabe gewonnen ist. Die Anzeige (`formatStockQuantity`, höchstens 3 Nachkommastellen) geht nie zurück an den Server. `quantityText` belegt das Feld ungerundet vor (mit Node geprüft: 0.35 ergibt „0,35“, 1e-7 ergibt „0,0000001“). Ein unveränderter Mindestbestand wird nicht gesendet.
- Grenzen: Menge > 0 und ≤ 10⁹ (auch Mindestbestand und Preis). Abgang wird mit Vorzeichen gesendet, Zugang oder Abgang muss bewusst gewählt werden. Der Server prüft dieselben Grenzen (inventory.go:389–393, 416).
- Pflichtfelder: Lieferant und Charge sind beim Erwerb Pflicht, mit Längen 200 und 100. Fehlen sie, schickt das Formular keinen Request (Test). Der Server erzwingt sie zusätzlich (inventory.go:428).
- Datum: Ablaufdatum geht als Mitternacht UTC (`dayToISO`), Anzeige mit `timeZone: 'UTC'`. `lotState` vergleicht den UTC-Kalendertag des Ablaufs mit dem lokalen heutigen Tag, also keine Verschiebung um einen Tag. Buchungsdatum ist Mittag lokal (`toInstant`). Der Server liefert UTC (`store.FormatTime`).
- Zugriff: Die Oberfläche blendet Schreib-Knöpfe nur über `usePermissions().write` aus. Archivierte Posten sind nur lesbar, Löschen gibt es nur bei `lastMovementAt === null`. Das Backend prüft Rechte und Besitz (fremd ergibt 404, mit Bewegungen 409). IDs gehen durch `id()` in den Pfad, es gibt keine Pfad-Injektion. Für Bewegungen gibt es weder Löschen noch Ändern.
- Keine Lagerdaten auf dem Gerät: nur Query-Cache ohne Persister. Keine neue `SaveKind`, `queue`/`sync`/`save` sind unverändert. Der Service Worker cacht kein `/api` (sw.ts unverändert). Der Test prüft, dass `localStorage` leer bleibt. Kein `console.*`, kein `dangerouslySetInnerHTML`. Lieferant, Charge und Notiz werden nur als Text gerendert.
- Gemeinsame Bausteine: `useOfflineReason({ text })` und `ConfirmDialog({ offlineText })` sind optional, ohne Angabe gilt das bisherige Verhalten. Die übrigen Aufrufer sind unberührt.
- hive-detail.tsx:448: `foreign` steuert nur den Hinweis auf fremde Behandlungsmittel und ist kein Schutz. Der Server prüft weiterhin.
- Lieferkette: keine neue Abhängigkeit (package.json und go.mod unverändert).
- Tests: `vitest` mit inventory.test.tsx, stock-units.test.ts und hive-foreign.test.tsx, 46 von 46 grün.
Urteil: OK
