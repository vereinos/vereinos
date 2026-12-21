# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/app/src/lib/core-version.ts:15 – `resetCoreVersion` setzt `pending` zurück, aber ein noch laufender alter Abruf überschreibt danach `known`/`pending` (nur in Tests relevant, z. B. Reset im afterEach während ein Abruf hängt) → bei Bedarf Abruf mit Generationszähler verwerfen; kein Muss.
2. [niedrig] AK 6 nur teilweise im Browser: Testkern meldet `browsercheck` (12 Zeichen), die 17-Zeichen-Version ist nur per Vitest (wörtlich) belegt; Überlauf-Schutz `[overflow-wrap:anywhere]` ist im Code vorhanden. Abweichung vertretbar (kein Go-Eingriff im Umfang) → in der Spec/Doku als Einschränkung vermerken.
3. [niedrig] navigation.tsx: Bei Fehler bleibt ein leerer Abstandshalter-`div` statt „Block fehlt ganz“; Verhalten gleich (kein Text, Knopf bleibt unten), Test deckt es ab. Abweichung akzeptiert.
4. [niedrig] Testhilfen setup.ts/render.tsx (Reset des Zwischenspeichers) und Anpassung in club-wizard.test.tsx sind notwendig und knapp; die Änderung des Wizard-Tests (prüft jetzt `/api/v1/desk` statt `/vos/health`) behält die Absicht „Startseite nie gezeigt“. In Ordnung.
## Bewertung
AK 1–5, 7, 8, 10 durch Code und Vitest/e2e abgedeckt; Tooltip nur bei focus-visible, kein title, Info-Symbol aria-hidden, Mitgliederbereich ohne Abruf, ein gemeinsamer Abruf. Keine neue Abhängigkeit, kein toter Code, Fehler wird nicht zwischengespeichert, Abruf mit Zeitlimit über `fetchHealth`. AK 9 laut build.md grün (browsercheck --core), nicht erneut ausgeführt.
Urteil: OK
