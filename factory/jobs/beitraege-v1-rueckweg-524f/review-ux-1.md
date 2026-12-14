# UX-Review Runde 1

Geprüft: Texte im Diff (Berechtigung `core.departments.read` in de/en, `sdk/kern-erreichen.md`).

## Befunde
1. [niedrig] web/app locales de/en `core_departments_read` – „Abteilungen und Beitragsarten lesen“ ist klar und kurz, sagt aber nicht, dass keine personenbezogenen Daten gelesen werden und dass es nur Lesen ist → optional Zusatz wie „(keine Personendaten)“, analog zu den ausführlicheren Nachbartexten.
2. [niedrig] sdk/kern-erreichen.md, Abschnitt Abteilungen – Begriffe ETag/Query-Parameter sind für Modulentwickler passend; der Verweis „wie beim Mitgliederverzeichnis“ zwingt zum Springen → optional die drei Fehlercodes (401, 403, 400) kurz nennen.
3. [niedrig] sdk/kern-erreichen.md, Zugehörigkeiten/Register – Hinweis „Ab V1-2 erteilbar“ ist deutlich; „V1-2“ ist interner Backlog-Jargon → bei Veröffentlichung durch „einer späteren Version“ ersetzen.
4. [niedrig] Fehlercode-Schreibweise: `400 invalid` bei Cursor vs. `400 invalid_request` sonst – prüfen, ob beabsichtigt.

Positiv: i18n vollständig (de+en), Test sichert Text für jede Berechtigung; Berechtigungen, die V1-2 bringt, erscheinen bewusst noch nicht im Dialog; Beispiele und Datenschutzhinweis (keine personenbezogenen Daten) vorhanden.

Urteil: OK
