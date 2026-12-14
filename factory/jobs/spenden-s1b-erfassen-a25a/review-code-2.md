# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (`✓ all checks passed`)

Geprüft: Commit 37b548a2 gegen review-code-1, review-security-1, die Klarstellung am Ende der Spec und build.md „Runde 2“.

## Befunde
1. [niedrig] modules/spenden/internal/api/donors.go (`erasedMeanwhile`) – Die zweite Registerprüfung ist best effort: Antwortet der Kern nicht, gilt die erste Prüfung, und der Wettlauf bleibt dann offen. Das Fenster ist schmal, es wird nur ein Pseudonym gespeichert, und der Lauf löscht die Zeile nach einem Jahr. Das ist die Variante, die Security 2 vorgeschlagen hat, und die Doku nennt den Fall. → Kein Handlungsbedarf.
2. [niedrig] modules/spenden/internal/api/donors_test.go (`TestEraseRace`) – Der Test deckt nur den Fall „zweite Frage verneint“ ab. Der Fall „Kern antwortet nicht, Zeile bleibt“ hat keinen Test. → Optional ergänzen.

## Bewertung der Einzelpunkte
- **Code 1 und Security 3 (AK 5, Name):** Die Klarstellung ist umgesetzt. `records.go`, `docs/datenschutz/spenden.md` und `README.md` nennen den Namen im Klartext und die Anschrift (Straße, PLZ, Ort, Land) verschlüsselt, mit Risikohinweis zu Art. 9. Der AK-5-Test prüft die Anschriftfelder. Das passt zur Klarstellung.
- **Code 2 und 3:** Der Testzähler ist entfernt. `TestDuplicates` setzt den Adress-Schlüssel auf `nil`, sodass jedes Öffnen scheitern würde. Das prüft das Verhalten, nicht die Implementierung. `ExternalDonor` ist ein benannter Typ.
- **Code 4:** `IMPORT` ohne `import_id` wird in Go (`ErrInvalid`, Feld `import_id`) und im CHECK `(source='IMPORT') = (import_id IS NOT NULL)` abgewiesen. Die Spalte `source = MANUAL` mit `import_id` scheitert ebenfalls. Da 0002 noch nicht auf main ist, braucht es keine Migrationsfolge. Tests sind ergänzt.
- **Security 1:** Der Trigger `donations_immutable` verbietet `NEW.retain_until < OLD.retain_until`. Verlängern geht, ein Test deckt beide Richtungen ab. Der Trigger bleibt als Einzeiler einfach.
- **Keine Verkürzungssperre für `donors.retain_until` (Begründung bewertet):** Die Begründung trägt. `DonorRetainUntil` setzt die Frist aus den Zuwendungen neu und kann nach R13-d legitim kürzer werden, etwa bei einer alten Zuwendung auf einen jungen Spender ohne Zuwendungen. Eine Sperre würde diesen Weg blockieren. Es entsteht keine Umgehung der Aufbewahrung, weil der Trigger `donors_in_use` das Löschen eines Spenders mit Zuwendungen verbietet und `PurgeDonations` die Spender-Zeile nur ohne Zuwendungen löscht. Eine Zuwendung ist über ihr eigenes `retain_until` geschützt (neuer Trigger). Eine Sperre bei Spendern wäre deshalb falsch, nicht nur unnötig.
- **Erase-Wettlauf (Security 2):** Nach dem Anlegen (`created == true`) fragt der Handler das Register noch einmal. Bei einem eindeutigen „unbekannt“ löscht er die Zeile über `DeleteDonor` (Audit `DONOR_CHANGED`/deleted, kein Sub-Leck) und antwortet `422 unknown_member`. `/vos/erase` leert den Cache vor der Löschung, deshalb fragt die zweite Prüfung nach dem Erase den Kern wirklich ab. Ein Fehler des Kerns zählt nicht als „unbekannt“, das ist richtig, weil sonst ein Ausfall echte Spender löschen würde. Zeitlimit `coreCheckLimit` gilt. Ein neuer Spender hat keine Zuwendungen, `DeleteDonor` kann daher nicht an `ErrInUse` scheitern. `TestEraseRace` prüft 422, genau zwei Registerfragen und eine leere Tabelle.
- **Tests und Hilfen:** `env.withDirectory` und `cfg` im Testaufbau sind klein und nur im Test. Kein toter Code gefunden.

Urteil: OK
