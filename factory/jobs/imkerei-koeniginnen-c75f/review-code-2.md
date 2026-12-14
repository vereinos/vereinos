# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Builder-Meldung); selbst ausgeführt: `go test -count=1 ./modules/imkerei/internal/store/ ./modules/imkerei/internal/api/` – grün (store 11 s, api 53 s)
## Befunde
1. [niedrig] modules/imkerei/internal/store/queens.go (returnQueenOnUndo) – pro Königin eine Zählabfrage und eine Verlaufsabfrage in der Schleife; die Menge ist praktisch 1, daher unkritisch → kein Handlungsbedarf.
2. [niedrig] queens.go (returnQueenOnUndo) – Kommen mehrere aktuelle Königinnen zurück, wird die erste wieder eingesetzt und die zweite REPLACED; durch ORDER BY id deterministisch, im Normalfall (eine Königin je Tochter) nicht erreichbar → nur zur Kenntnis.

Geprüft ohne Beanstandung: Jede per SPLIT gekommene Königin in der Tochter wird unabhängig vom Status zurückgeholt (Verlauf bleibt, Status bleibt), nur eine aktuelle wird bei bereits besetzter Mutter REPLACED. `rows` wird vor weiteren Abfragen in der Transaktion geschlossen. `moveQueenOnSplit` prüft die Halterin (403 wie bei transfer). `queenOnlyColumns` hat dieselbe Spaltenzahl wie `queenColumns`. Das Ausblenden von Linie/Notiz im Volksverlauf ist korrekt (Halterin sieht sie, andere nicht). Neue Tests (UNKNOWN/DEAD/REPLACED/VIRGIN, Mutter mit eigener Königin, fremde Halterin, VIEWER-Sicht) prüfen Verhalten über die API.
Urteil: OK
