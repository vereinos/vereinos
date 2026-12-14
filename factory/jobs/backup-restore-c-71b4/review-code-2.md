# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (geprüft: Commit b315fb0ef)
## Befunde
1. [niedrig] web/e2e/flows/core/backup-wiederherstellen.spec.ts:166 – Das Leeren des Felds im `finally` läuft vor dem Playwright-Screenshot am Testende; ein Screenshot eines roten Schritts durch `vos.check` im Ablauf selbst fällt davor. Das ist nicht abgedeckt, aber ohne Trace und mit geschwärztem Reporter ein Restrisiko für Wegwerf-Schlüssel → kein Handlungsbedarf.

Behoben:
- Runde 1 Befund 1 (Retry): `test.describe.configure({ retries: 0 })` plus Kommentar mit Begründung (globale Konfiguration steht ohnehin auf 0).
- Security Befund 1 (Trace): `test.use({ trace: 'off' })`, Feld wird im `finally` geleert (mit Zeitlimit, Fehler abgefangen, Seite-geschlossen-Fall berücksichtigt); `docs/browserpruefung.md` beschreibt es.
- Links im Dialog: `HELP_FOR` hält jetzt `href` statt Abschnitt; `schema_too_new` führt auf `/hilfe/kern-update`, `other_installation` auf `/hilfe/backup-wiederherstellen#probleme`. Der Test prüft den Link je Code (auch ohne Link bei den übrigen) und den Linktext.
- Hilfeseite de/en: Abschnitt „Identität verloren“, Hinweis für „Anderer Server“, Kartentitel zitiert; Doku-Änderung passt zur Oberfläche.

Urteil: OK
