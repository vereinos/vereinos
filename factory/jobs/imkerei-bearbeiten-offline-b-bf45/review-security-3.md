# Security-Review Runde 3
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 2 (niedrig, `useQueuedCreate` ohne `ownEntries`) ist behoben, siehe `web/imkerei/src/api/hooks.ts:555-567`. Der `queryFn` liest wartende Einträge nur noch, wenn `ownEntries()` gilt. Andernfalls und bei Fehlern liefert er `null`. Der Abfrageschlüssel enthält den Kontozustand (`!`, gebundenes Konto oder `-`) genau wie `editState`. Nach einem 412 oder einem Kontowechsel wird also neu gelesen. Weil `isLoading` dabei auf `Loading` umschaltet, baut sich `InspectionForm` neu auf. A's Notizen stehen danach nicht mehr im Formularzustand.
- `web/imkerei/src/pages/inspection-form.tsx:548-549`: `discard(prefill.id)` läuft nach dem Speichern nur, wenn `ownEntries()` dann noch gilt. Der abgelehnte Eintrag eines anderen Kontos bleibt stehen. Zwischen der Prüfung und `discard` liegt nur ein kurzes Zeitfenster. Ein Missbrauch daraus würde trotzdem nur einen Eintrag verwerfen, den derselbe Tab angezeigt hat, und verlangt `editHives`. Das ist kein konkreter Fehlerfall.
- `web/imkerei/src/test/helpers.tsx`: Die Änderung betrifft nur Tests (`go` mit Zahl für Zurück/Vor). Sie wirkt sich nicht auf den Produktivcode aus.
- Der Commit ändert kein Backend, fügt keine Abhängigkeiten hinzu, enthält keine neuen i18n-Texte und keine Logs mit personenbezogenen Daten.
- `src/unsent-offline.test.tsx` lokal ausgeführt: 22/22 grün. Darunter sind die zwei neuen Tests für 412 mit Zurück/Vor und für den Kontowechsel bei offenem Formular.
Urteil: OK
