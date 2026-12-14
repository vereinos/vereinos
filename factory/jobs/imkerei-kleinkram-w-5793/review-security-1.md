# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: keine neuen Endpunkte, Rechte oder Go-Änderungen. Die einzige Go-Änderung ist die feste Versionsnummer in `mcptool_test.go`. Rückgängig (`DELETE /api/hives/{id}/moves/{moveId}`) und Umsetzen laufen weiter über die bestehenden Server-Prüfungen. Die Oberfläche blendet nur Knöpfe aus (`canEdit`, `online`).
- Router-State: `InspectionCreatePage` übernimmt `action` nur beim exakten Wert `'TREATMENT'`, alles andere wird ignoriert. `move` wird nur bei `=== true` ausgewertet, öffnet den Dialog nur bei `canEdit` und wird danach geleert. Er ist kein Sicherheitsmerkmal und gibt keine Rechte.
- Eingaben/Pfade: Die Links auf `/hives/<id>/inspections/create` (3×) und der neue Link `/hives/<id>` im Formular kodieren die ID mit `encodeURIComponent`. Das Dekodieren je Segment in `fake-server.ts` betrifft nur den Test.
- XSS: Volks- und Standnamen erscheinen in der Statusmeldung `move.undo.done` und in den Karten der Jahresbilanz als React-Text, nicht als HTML. Es gibt kein `dangerouslySetInnerHTML`.
- Fehlermeldungen: `MoveUndoError` zeigt nur übersetzte Gründe (`move.undo.conflict.*`, `error.offline`/`error.save`) und den Ernte-Link aus `harvestId`, keine Server-Interna.
- Doppelklick: Der Knopf „Rückgängig“ ist `aria-disabled` und sendet nichts, solange der Aufruf läuft. Ein zweites DELETE würde der Server ohnehin mit 409 `notLatest`/404 ablehnen.
- Jahresbilanz: Die Karten zeigen dieselben Daten wie die Tabelle, also nur Zahlen und Namen, keine Notizen. Die Daten fließen nicht weiter ab.
- DSGVO: Die Hilfeseiten (de/en) enthalten keine personenbezogenen Beispiele, nur „Raps“ als Notiz-Beispiel. Die Regel „anderer Stand“ für Helfer ist richtig erklärt. Es entstehen keine neuen Datenarten und keine Logs.
- Lieferkette: keine neuen Abhängigkeiten (`package.json`, `go.mod` und Lockfiles unverändert). Der Pin `imkerei` fällt laut Spec aus `packaging/module-images.json` heraus. Der Chat-Pin mit Digest bleibt unverändert, `web/ui` ist unverändert.
- Härtung: keine Änderungen an Headern, CSP oder Containern. Es gibt keine Inline-Styles oder -Skripte, nur Tailwind-Klassen.
Urteil: OK
