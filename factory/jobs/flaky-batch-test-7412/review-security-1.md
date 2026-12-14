# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Umfang: nur `web/imkerei/src/batch.test.tsx`, `web/imkerei/src/test/helpers.tsx` (Testhelfer) und `docs/tests-unter-last.md`; kein Produktcode, keine Abhängigkeit, kein Container, keine Konfiguration.
- Rechte: „is a forbidden page for viewers“ wartet jetzt auf „Keine Berechtigung“ und prüft danach weiter, dass „Speichern und weiter“ fehlt (vorher konnte die Abwesenheit schon vor dem Laden trivial wahr sein, jetzt strenger). VIEWER-/DEAD-Fälle am Stand prüfen ihre Abwesenheiten erst nach `apiaryLoaded`; alle `not.toContain` bleiben.
- Offline-Daten: beide Offline-Tests (mit und ohne IndexedDB) unverändert in ihren Prüfungen (`disabled`, `aria-describedby`, Hinweistexte); nur das Warten auf den Ausgangszustand wurde durch `atHive` (Überschrift und Formular) ersetzt.
- Löschung: „Auslassen“ prüft weiter exakt `['DELETE …/hives/h1']`; „lists only open ones“ prüft jetzt zusätzlich das zweite DELETE in exakter Reihenfolge; `server.sent` vor der Validierung bleibt `[]`.
- Idempotenz-/Kennungsprüfungen (UUID v4, neue actionId/id nach 409, Wiederholung ändert nichts) unverändert vorhanden.
- Helfer: `until` misst mit `performance.now()` (Zeitlimit greift jetzt auch bei eingefrorenem `Date`), `eventually` wirft nach Zeitlimit den letzten Fehler – keine Prüfung wird verschluckt; Zeitlimits nicht erhöht.
- Lauf: `pnpm --filter imkerei exec vitest run src/batch.test.tsx` – 24/24 grün.
Urteil: OK
