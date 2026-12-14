# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- **Alter Befund (F3a-ii, review-security-3, Nr. 1) ist behoben.** `closing` hängt nur noch an einer Zeile in `cash_box_closings`, die auf eine Buchung desselben `transfer_pair_id` zeigt (audits.go:515 f.). `accounts.name`, `accounts.active` und `CloseReturnText` kommen in der Abfrage nicht mehr vor. Umbenennen und Reaktivieren per `PATCH /api/accounts/{id}` ändern `facts_sha256` deshalb nicht mehr (`TestCashBoxClosingStable`, auch für ein abgeschlossenes Jahr mit Unterschrift eines älteren Entwurfs). Eine von Hand gebuchte Umbuchung mit demselben Text bekommt keine Zeile und keinen Vermerk (`TestCashBoxClosingByHand`).
- **Schreibwege:** Das Go-Paket schreibt `cash_box_closings` nur an zwei Stellen. INSERT steht nur in `CloseCashBox` (festkasse.go:203), in derselben IMMEDIATE-Transaktion wie die Buchung, mit Werten aus der gebuchten Zeile. DELETE steht nur im Fristlauf (purge.go:80). Keine Route erreicht die Tabelle direkt, und es gibt keine neuen oder geänderten Routen. Mit `einrichten` oder `buchen` entsteht eine Zeile also nur über die bestehende Schließung mit `allRights{einrichten, buchen}`.
- **Trigger als zweite Linie:** Beim INSERT muss die Buchung existieren, zum Konto passen und TRANSFER_OUT, MANUAL, Teil eines Paars und kein Storno sein. Tag und `retain_until` müssen stimmen, und das Konto muss eine Barkasse sein. Jedes UPDATE wird abgewiesen, ebenso ein DELETE vor `retain_until`. `entry_id` als PRIMARY KEY verhindert eine zweite Markierung. Wegen `foreign_keys(1)` lässt sich auch keine Buchung löschen, solange ihre Markierung noch besteht. Ein Storno bekommt ein neues `transfer_pair_id` (entries.go:573 ff.) und trägt deshalb keinen Vermerk (`TestCashBoxClosingReversed`).
- **Migration:** Statisches SQL ohne dynamische Teile, kein Go-Format-String. Der einmalige Nachtrag folgt der alten Regel und schließt zusätzlich Stornos aus und verlangt ein Paar, damit der Insert-Trigger die Migration nicht abbricht. Er hält `facts_sha256` gleich (`TestMigrateToCashBoxClosings`). Gefälschte Altfälle sind nur in unveröffentlichten Testdaten möglich und laut Spezifikation hingenommen.
- **Fristlauf:** Die Markierung wird vor ihrer Buchung gelöscht, unter derselben Bedingung wie `carry_corrections` (eigene `retain_until` und Buchung fällig, nach `min(cut, date('now'))`). Die Frist ist per Trigger an die der Buchung gebunden. Die Reihenfolge passt zum FK (`TestPurgeCashBoxClosings`).
- **DSGVO:** Die Tabelle hat kein `created_by_sub` und enthält keine personenbezogenen Daten. Export, Erase und Records sind deshalb zu Recht unverändert. `TestFestkasseClosingSubject` prüft, dass Export und Erase durchlaufen und die Tabelle weder im Export noch unter `retained` erscheint. `docs/datenschutz/finanzen.md` beschreibt das korrekt. Das neue Log-Feld `cash_box_closings` ist nur eine Zahl.
- **Eingaben:** Die neuen Abfragen sind parametrisiert, und es gibt keine neuen Eingaben von außen.
- **Lieferkette/Härtung:** keine neuen Abhängigkeiten, Container und Manifest bis auf die Version unverändert.
- `go test ./modules/finanzen/...` ist grün.
- Hinweis ohne Befund: Das Storno einer Rückbuchung bleibt erlaubt und bucht den Bestand in die inaktive Kasse zurück. Das ist bewusst außerhalb des Umfangs und steht als Folge im Backlog. Am Prüfwert ändert es nichts.

Urteil: OK
