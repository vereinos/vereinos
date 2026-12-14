# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Diff `main...HEAD` (fbdd4a8) betrifft nur `web/imkerei/src/batch-offline.test.tsx`. Kein Produktcode, keine Abhängigkeiten, keine Konfiguration und keine Container- oder Header-Härtung sind geändert.
- Keine Prüfung abgeschwächt: Alle `expect`-Zusicherungen bleiben unverändert. Das betrifft die Reihenfolge der gesendeten Anfragen, die gleichen Bodies bei Wiederholung (Idempotenz), die Statusangaben am Server und die Befehlsarten in der Warteschlange. `atHive` wartet zusätzlich auf den Abschnitt und den Knopf, prüft also mehr. `sendAll` ändert nur, wie lange gewartet wird. Es wartet weiter auf eine leere Warteschlange und erlaubt keine anderen Anfragen.
- Keine Zeitlimits hochgesetzt, keine Tests übersprungen (`skip`/`only`), keine Mocks für Authentifizierung oder Rechte gelockert.
- Keine Geheimnisse und keine echten personenbezogenen Daten in den Testdaten, nur Platzhalter wie „Volk 1“ oder „Garten am Bach“.
- Lieferkette: Es gibt keine neuen Pakete.
- Der in build.md genannte Produkt-Hinweis zu `syncNow({ force: true })`, das `force` während eines laufenden Sende-Laufs verwirft, betrifft Verfügbarkeit und Zustellzeitpunkt, nicht die Sicherheit. Der Eintrag bleibt in der Warteschlange und geht beim nächsten Auslöser raus. Für das Backlog ist das sinnvoll, sicherheitsrelevant ist es nicht.

Urteil: OK
