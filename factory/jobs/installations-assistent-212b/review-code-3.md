# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (auf f33c8034); browsercheck --core `.cache/browsercheck/20261207T130631Z` – 160/160 grün, Exit 0, kein CSP-Verstoß

Umfang: nur Commit f33c8034 (build.md „## Runde 3“).

Geprüft ohne Befund:
- `keepFocusClear` (module-install-wizard.tsx:320): Callback-Ref mit Rückgabe einer Aufräumfunktion. Das ist ab React 19 vorgesehen, und das Projekt nutzt 19.3.1. Weil die Funktion auf Modulebene liegt, bleibt ihre Identität stabil, also kein Neuanhängen bei jedem Render. Beim Wechsel zwischen den beiden Leisten (Formular und Lauf) räumt React die alte Ref in der Mutation-Phase auf und hängt die neue erst danach an, deshalb überschreibt das Zurücksetzen nicht das neue Padding. Der Observer wird getrennt und das Padding zurückgesetzt. Ohne `ResizeObserver` (jsdom) wird das Padding einmal gesetzt. Gesetzt wird über das CSSOM, das ist CSP-unkritisch.
- `setStartedRoles` vor `await onInstall` (Z. 135): Schlägt der Start fehl, bleibt der Wert zwar stehen, `RunningSteps` erscheint aber nur mit laufendem Job. Der nächste Versuch setzt den Wert neu, `id`/`round` setzen ihn zurück. Unkritisch.
- `onlyOpenLeft` (module-next-steps.ts:120): `null`-Schritte zählen nicht als erledigt. Im Aufräum-Effekt (admin-modules.tsx:625) wird daher nichts gelöscht, solange die Rollen nicht lesbar sind oder noch laden. Der Effekt löscht nur `later`-Einträge, `dismissed` bleibt für die Modulseite erhalten. Den dismissed-Fall prüft die Tabelle in admin-modules-finish.test.tsx. Karten-Hinweis und Aufräumen folgen jetzt derselben Regel.
- e2e Mitfahrbörse (module-aktionen.spec.ts): Die Änderung verdeckt keinen Testfall. Die entfallenen Browser-Prüfungen für den Weg ohne Rollen sind in vitest abgedeckt: „Schritt 1/2 bzw. 2/2“ in admin-modules-manage.test.tsx:250/266/479, Fortschritt ohne Rollenschritt in admin-modules-finish.test.tsx:232, kein Karten-Hinweis bei nur „Öffnen“ in der neuen Tabelle. Neu im Browser geprüft werden dafür der Rollenschritt, „Rollen anlegen“ im Fortschritt und „role-hints genau einmal“.
- Die Tests für motion-reduce nutzen jetzt Klassenlisten statt Teilstrings (`w-full` vs. `motion-reduce:w-full`), das ist korrekt. `vi.restoreAllMocks()` im afterEach entfernt den `offsetHeight`-Spy wieder.

## Befunde
1. [niedrig] web/e2e/flows/core/module-aktionen.spec.ts:311 – Im Browser läuft der Assistent ohne vorgeschlagene Rollen (2 Schritte, Fortschritt ohne „Rollen anlegen“) jetzt in keinem e2e-Ablauf mehr. vitest deckt ihn ab, aber nur in jsdom. → Optional später: ein Modul ohne `role_hints` in einem bestehenden Ablauf kurz bis zur Zusammenfassung „Schritt 2 von 2“ führen. Für diesen Job nicht nötig.

Urteil: OK
