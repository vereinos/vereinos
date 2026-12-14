# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] modules/finanzen/internal/api/entries_test.go (amountLeak) – Die Map-Iteration ist ungeordnet, daher kann der gemeldete Pfad wechseln. Das Ergebnis (leer oder nicht leer) bleibt stabil, nur die Fehlermeldung variiert → nichts zu tun.
2. [niedrig] entries_test.go (amountLeak) – Die Zahl 4242 und der Schlüsselteil "amount" gelten für den ganzen Export. Heute trifft das kein legitimes Feld (doc_no ist ein String, UUIDs sind Strings, years_opened ist 2026). Ein künftiges Feld mit "amount" im Namen schlägt an, und das ist hier gewollt → nichts zu tun.
3. [niedrig] haushalt.spec.ts – Der 900-px-Schritt setzt die Fenstergröße mit `setViewportSize(size)` zurück. Schlägt eine Erwartung vorher fehl, bleibt der Test ohnehin abgebrochen und jeder Test hat eine eigene Seite. Folgeschritte sind nicht betroffen, weil sie Rollen und Locators nutzen und `line` neu aufgelöst wird → nichts zu tun.
## Prüfung der Punkte
- (1) Der Walker prüft Schlüssel mit `_cents` oder `amount` und die Zahl 4242 in Objekten und Arrays. Er läuft auch nach erase. `TestAmountLeak` deckt positive Fälle (`in_cents`, `out_cents`, `total_amount`, verschachtelt, Array-Wurzel) und negative Fälle (UUID mit 4242, 4243) ab. Er ist deterministisch, weil er keine Textsuche nach Ziffern macht.
- (2) budget.tsx: unter xl gilt w-28, w-40, w-40, ab xl gelten w-1/5, w-44, w-64 wie vorher. Die print:-Klassen sind unverändert.
- (3) Der Schritt gilt nur auf dem Desktop und prüft Breite, Überlauf und Querscrollen. Er endet mit der Rückstellung der Größe.
Urteil: OK
