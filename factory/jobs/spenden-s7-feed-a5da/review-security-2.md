# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (mittel) ist behoben. `records.go` `ledger_feed` de/en nennt jetzt „jede Änderung als neue Revision“. Dort steht auch, dass sich aus aufeinanderfolgenden Revisionen die Beträge einzeln erfasster und stornierter Spenden ergeben, und dass alle Einträge „pseudonyme personenbezogene Daten“ sind. Die Formulierung „einzeln erfasst“ ist richtig: Ein Import in einer Transaktion ergibt nur eine Revision.
- `docs/datenschutz/spenden.md`: Die Zeile `ledger_feed` enthält jetzt die Revisionsaussage mit Rechenbeispiel. Die zweite Stelle zu Export/Erase war „weil er keinen Personenbezug speichert“. Sie lautet jetzt „kein Eintrag nennt eine Person oder Zuwendung, Zuordnung nur mit den Spenden im Modul“. Das stimmt und widerspricht nicht mehr der Einstufung `personal: true`. Aufbewahrung nach Erase bleibt wie in Runde 1 mit § 63 Abs. 3 AO begründet.
- README, Hilfe de/en (neuer Abschnitt `#vereinskasse`, „Was die Kasse sieht“ mit Beispiel 50 → 70 €) sowie Kommentar `LedgerKinds` in `ledger.go` sind berichtigt. In `module.json` gibt es keinen Freitext zum Feed, nur Artnamen. Die neuen Artnamen „(ohne Zweckbindung)“ sind unbedenklich. Eine Suche nach den alten Falschaussagen über Modul, Datenschutzdoku, Hilfe und `sdk/` findet nichts mehr.
- `ledgerDocumented` in `TestRecordsDocumented` verlangt die Revisionsaussage positiv in `/vos/records` (de und en, samt „pseudonyme personenbezogene Daten“/„pseudonymous personal data“), im Verarbeitungsverzeichnis, im README und in der Hilfe de/en. Zusätzlich verbietet der Test die alten Formulierungen in allen fünf Texten. Damit lässt sich die Falschaussage nicht unbemerkt zurückbringen. Lokal ausgeführt: `go test ./modules/spenden/... -run 'TestRecordsDocumented|TestLedger'` ist grün.
- Migration 0009: Der Teilindex `donations_returned_at ON donations (created_at) WHERE cancel_reason = 'RETURNED'` ist ein reiner Leseindex, ohne neue Daten oder Spalten. 0009 ist noch nicht ausgeliefert, deshalb gibt es kein Problem mit einer geänderten Migration. Die Abfragen in `ledger.go:180/349` sind parametrisiert.
- Feed-Texte aus `ledgerText`: Sie enthalten nur Storno-Präfix, Art, Zahlungsweg, „ohne Zweckbindung“/„zweckgebunden“ und die Anzahl („1 Spende“/„N Spenden“). Es gibt keinen Namen, keinen Zwecktext und keine Kennung. Der längste Text bleibt unter dem CHECK von 140 Zeichen.
- Eine geänderte Textvorlage schreibt keine Revision (`TestLedgerTextChange`). Dadurch wird nichts zusätzlich übermittelt.
- Kern, `sdk/`, Zugriffsschutz der Endpunkte und Abhängigkeiten sind seit Runde 1 unverändert.
Urteil: OK
