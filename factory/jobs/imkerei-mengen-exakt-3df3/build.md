## Runde 1
Status: FERTIG
Commits: 4747f19 Keep exact treatment quantities when a treatment is edited
Geändert:
- `modules/imkerei/internal/api/treatments.go` – Antworten mit Menge tragen zusätzlich `enteredQuantity`/`enteredUnit` (gespeicherte Menge ungerundet); die Eingabe nimmt beide optional an (nur zusammen, nur mit `quantity`, gleiche Grenzen), dann speichert das Modul genau diese Menge.
- `modules/imkerei/internal/store/treatments.go` – `Treatment.Entered` (nicht gespeichert); neues `keepStoredQuantity`: eine gesendete Menge, die der Anzeige der gespeicherten entspricht und nicht als „entered“ kommt, wird zur gespeicherten; `sameTreatment` nutzt das und vergleicht eine eingegebene Menge nur mit sich selbst.
- `modules/imkerei/internal/store/actions.go` – `UpdateAction` wendet `keepStoredQuantity` an, bevor verglichen oder neu geschrieben wird (Schutz auch, wenn sich Charge/Dauer ändern).
- `web/imkerei/src/components/treatment-fields.tsx` – Dialog belegt Menge/Einheit aus `enteredQuantity`/`enteredUnit`; geänderte Details schicken `enteredQuantity`/`enteredUnit` mit; eine unveränderte Einheit geht wie gespeichert (`L` statt `l`).
- `web/imkerei/src/lib/actions.ts` – `toActionInput` setzt bei Behandlungen `quantity`/`unit` aus `enteredQuantity`/`enteredUnit` (wie bei Fütterungen).
- `web/imkerei/src/test/fake-server.ts` – Fake rundet Behandlungen jetzt wie das Modul (`shownTreatmentQuantity`) und liefert `enteredQuantity`/`enteredUnit`; vorher zeigte er ungerundet und verdeckte den Fehler.
- Tests: `internal/api/treatment_quantity_test.go` (neu, tabellengetrieben), `internal/api/ui_echo_test.go` (Spiegel von `toActionInput` + Fall „neue Charge an der Durchsicht“), `internal/store/treatments_test.go` (`TestKeepStoredQuantity`), Golden `action-create-treatment.json` (zwei neue Felder), `web/imkerei/src/treatments.test.tsx`, `web/imkerei/src/edit-offline.test.tsx`.
- `web/e2e/flows/imkerei/behandlungen.spec.ts` – wieder 2,5 ml; Liste zeigt 3 ml; nur Charge ändern, Dialog zeigt danach weiter 2.5.
- `modules/imkerei/README.md` – neue Felder, Regeln, Restrisiko.

Prüfungen:
- `./scripts/check` – grün (Exit 0).
- `./scripts/browsercheck --flow imkerei/behandlungen` – grün (Exit 0), 4 Projekte, 0 Befunde (Bericht `.cache/browsercheck/20261103T124359Z`).
- Akzeptanz 1: `TestTreatmentQuantityKept` – 2,5 ml, 1,234 l, 12,34 g, 2 pcs, 1500 ml (Anzeige 1.5 L), 0,0255 L (Anzeige 26 ml). Jeweils `PUT /api/actions/{id}` mit neuer Charge in drei Varianten: (a) Details genau wie die API sie liefert, (b) nur Anzeige-Menge ohne `entered*` (Altclient), (c) exakte Menge ohne `entered*`. Laut Export bleibt die gespeicherte Menge immer exakt. Außerdem: mit `enteredQuantity` lässt sich die Anzeige-Menge (3 ml) gezielt setzen.
- Akzeptanz 2: vitest „changing only the lot of 2.5 ml …“ (dazu 1500 ml, 1,25 L, 12,34 g): Dialog zeigt 2.5, gesendet werden `quantity`/`enteredQuantity` 2.5 ml.

Entscheidungen und Abweichungen:
- **Feldnamen** `enteredQuantity`/`enteredUnit`: Das ist dasselbe Muster wie `enteredAmount`/`enteredUnit` bei Fütterungen, und `toActionInput` behandelt beides gleich. `quantity`/`unit` bleiben für Stockkarte-Clients unverändert (gerundet).
- **Export:** keine `entered*`-Felder, denn dort sind `quantity`/`unit` schon die ungerundeten Werte. Das Bestandsbuch (`medicine-records`, CSV) war nie gerundet und bleibt unverändert.
- **Echo der Anzeige-Menge** gilt weiter als „gleich“, und zwar jetzt auch dann, wenn sich bei `PUT` anderes ändert. Grund: Clients, die nur die Anzeige kennen, sollen das Bestandsbuch nicht stillschweigend runden. Wer `enteredQuantity` schickt, wird exakt genommen. Nur so kann die Oberfläche 2,5 ml bewusst auf 3 ml ändern; ohne dieses Signal säße sie fest, weil 3 ml immer als Echo gälte. Restrisiko (README): Ein Altclient kann 2,5 ml nicht gezielt auf die angezeigten 3 ml setzen. Und an einer Durchsicht (`PATCH /api/inspections`) wird eine geänderte Behandlung neu geschrieben, dort lässt sich keine Zuordnung zur alten herstellen. Die eigene Oberfläche schickt dort immer `entered*` und ist davon nicht betroffen.
- **Offline-Kopien `insp:`:** speichern die Details so, wie die API sie liefert (inklusive `entered*`), und nach einer Änderung den Body (inklusive `entered*`). Damit startet der Dialog auch offline mit der exakten Menge (Test in `edit-offline.test.tsx`). Eine Code-Änderung war dort nicht nötig.
- **Keine Migration**, keine Kern-Änderung. `/vos/records` bleibt unverändert, weil keine neuen Daten gespeichert werden, nur Antwortfelder hinzukommen.
- Der vitest-Fall „sends product, amount with a comma …“ erwartete in der Liste „2,5 ml“. Das lag nur daran, dass der Fake nicht rundete; das echte Modul zeigt 3 ml. Die Erwartung ist jetzt „3 ml“ (laut Spec darf die Liste gerundet sein).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Die Liste zeigt eine Behandlung mit 2,5 ml als „3 ml“, so wie Stockkarte. Das ist laut Spec erlaubt, kann Imkerinnen aber irritieren. Ein Folgeschritt könnte die Liste aus `enteredQuantity` formatieren.
- Das Mengenfeld im Dialog zeigt den Wert mit Punkt (`2.5`), wie bisher `String(quantity)`; Eingaben mit Komma gehen weiter. Eine lokalisierte Vorbelegung wäre ein kleiner Folgeschritt.
- `keepStoredQuantity` greift nur bei `PUT /api/actions/{id}` (bestehende Aktion) und im Vergleich `sameTreatment`, nicht beim Anlegen.

## Runde 2
Status: FERTIG
Commits: 200c406 Keep exact treatment quantities for old copies and inspections
Geändert:
- `web/imkerei/src/components/treatment-fields.tsx` – `enteredQuantity`/`enteredUnit` gehen nur noch mit, wenn `initial` die genaue Menge hatte (`enteredQuantity`) oder Menge bzw. Einheit gegenüber dem Start geändert wurden; sonst `quantity`/`unit` wie gelesen, damit der Server-Abgleich greift.
- `modules/imkerei/internal/store/treatments.go` – `keepStoredQuantity` nur bei gleichem Mittel (`sameProduct`: gleiche `ProductID`, ohne beide gleicher `Product`); neues `keepStoredQuantities` für den `PATCH` einer Durchsicht.
- `modules/imkerei/internal/store/inspections.go` – `UpdateInspection` ordnet vor `insertInspectionActions` je Mittel eine neue Behandlung der einzigen nicht behaltenen alten zu (nur wenn je genau eine) und übernimmt die genaue Menge nach derselben Regel.
- Tests: `store/treatments_test.go` (`TestKeepStoredQuantityOtherProduct` inkl. Mittelwechsel mit bewusst eingetragenen 3 ml; `TestInspectionKeepsExactQuantity`: neue Charge, eine von zwei behalten, anderes Mittel, `Entered`, zwei gleichzeitig geändert = nicht eindeutig), `api/ui_echo_test.go` (PATCH mit Anzeige-Menge ohne `entered*` und neuer Charge → Export 2,5 ml), `web/imkerei/src/edit-offline.test.tsx` (alter `insp:`-Schnappschuss ohne `entered*`: nur Charge → kein `enteredQuantity`, `quantity: 3`; geänderte Menge/Einheit → mit), `web/imkerei/src/treatments.test.tsx` (Dialog mit Antwort ohne `entered*`; bestehender PATCH-Fall erwartet jetzt kein `entered*`, weil die Menge dort unverändert und nur als Anzeige bekannt war).
- `modules/imkerei/README.md` – Regel für Durchsichten und gleiches Mittel ergänzt, Restrisiko gekürzt (nur noch: Anzeige-Menge ohne `enteredQuantity` nicht gezielt setzbar; zwei gleichzeitig geänderte Behandlungen desselben Mittels an einer Durchsicht).
Prüfungen: ./scripts/check – grün (Exit 0). `./scripts/browsercheck --flow imkerei/behandlungen` – grün (Exit 0), 4 Projekte, 0 Befunde (Bericht `.cache/browsercheck/20261103T125333Z`). Gegenprobe: ohne `keepStoredQuantities` schlagen `TestInspectionKeepsExactQuantity` und `TestUIEchoQuantities` fehl.
Review-Punkte:
- Security 1 [mittel] (Oberfläche sendet `entered*` für nur gelesene Anzeige-Menge) – behoben wie vorgeschlagen; vitest auf Ebene `treatmentDetails` mit altem Schnappschuss und im Dialog. „Server behält 2,5“ ist in Go belegt (der Fake-Server der vitest bildet `keepStoredQuantity` nicht nach).
- Security 2 [niedrig] (PATCH Durchsicht ohne Zuordnung) – behoben; zusätzlich zur Vorgabe wird auch auf der neuen Seite Eindeutigkeit verlangt (genau eine neue Behandlung des Mittels), damit zwei neue nicht dieselbe alte Menge erben.
- Security 3 [niedrig] (Mittelwechsel) – behoben; Wechsel zwischen Name ohne `productId` und `productId` gilt als anderes Mittel.
- Code-Review 1/2 [niedrig] – nur Hinweise ohne verlangte Änderung (Urteil OK); nicht angefasst, Punkt 2 (`l` klein) ist vorbestehend und nicht Teil der Spec.
Hinweise für Reviewer:
- `sameTreatment` nutzt `keepStoredQuantity` weiter; mit anderem Mittel war es ohnehin ungleich, das Ergebnis ändert sich dort nicht.
- Die Zuordnung an der Durchsicht schaut nur auf das Mittel, nicht auf Charge o. Ä.; das ist gewollt, weil gerade die geänderte Behandlung gesucht wird.
