# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Commit 40661664, Exit 0, „all checks passed“); ./scripts/xsdcheck-pain008 – grün (12/12 Dateien). Browsercheck nicht erneut gestartet.

## Geprüft
- AK 1/2: `creditorNote`/`bookMandate` und `TestCreditorChangedTwice` (BOOKED/REJECTED), Golden `collection_creditor_twice.xml`; bestehende Golden-Dateien unverändert (im Diff nur die neue Datei).
- AK 3: Migration 0010, Trigger wie 0006 plus `creditor_id`; `TestMigration0010`, `…OldCollectionChangedAfter`; `undo0010` stellt Spalte, Trigger und `schema_migrations` passend zurück.
- AK 4: `PutCreditor`, `TestCreditorBackAndForth`.
- AK 5/6: `collectionItems`, API- und Store-Tests; Liste ohne Posten; `returnFee` prüft gegen die Posten.
- AK 7/8: Dialog und vitest; die gelöschten i18n-Schlüssel werden nirgends mehr benutzt.
- AK 9: README, Datenschutz, Hilfe de/en, Version 2026.11.24.
- AK 10: bewusst nicht im Branch; Orchestrator muss `factory/ideen.md` und die Backlog-Zeile (Wortlaut in build.md) noch nachziehen.
- Durchgerechnet: X→Y→Z (gebucht Y, abgewiesen X); X→Y, L1, Y→X (Y); A→B→A vor dem Buchen (leer, späteres Buchen eines B-Laufs setzt B, Abweisen lässt leer); L1(Y), Y→Z, L2(Z) in beiden Buchungsreihenfolgen mit verschiedenen Tagen; später gebuchter Einzug (Wegwerf-Test in einer Kopie: Feld bleibt leer); Läufe ohne ID wie bisher.
- E2E `ruecklastschrift.spec.ts`: `route.fulfill` mit erfundenem Lauf-Detail, ohne `route.fetch`, Schreibzugriffe auf der Route werden abgebrochen; übliches Muster im Repo. Er belegt nur die Darstellung (mit echten Namen aus dem Register), den Server-Vertrag belegen die Go-Tests zu AK 5/6. Das ist ausreichend.

## Befunde
1. [niedrig] modules/beitraege/internal/store/booking.go:169-175 – Die Sperre `!later` (späterer Einzug schon gebucht) hat keinen Test: In einer Kopie ohne die Bedingung bleiben alle Tests von `modules/beitraege` grün. Das Verhalten selbst ist richtig. → Fall ergänzen: L1(X), X→Y, L2(Y, späterer Tag), L2 vor L1 buchen, `amend_old_creditor_id` bleibt leer.
2. [niedrig] modules/beitraege/internal/store/booking.go:145 – Zwei Läufe mit demselben Ausführungstag gelten nicht als „später“. Nachgestellt: L1(X), X→Y, L2(Y, gleicher Tag), erst L2, dann L1 gebucht → das Mandat meldet wieder X, obwohl L2 den Wechsel schon gemeldet hat (vorher blieb das Feld leer). Die Folge ist eine doppelte Meldung, sehr seltene Konstellation. → Bei Gleichstand zusätzlich nach einem schon gebuchten, jünger angelegten Lauf des Mandats fragen, oder so lassen und im Kommentar nennen.
3. [niedrig] modules/beitraege/README.md:68 – Der Satz zum Buchen nennt die Ausnahme nicht, dass ein schon gebuchter späterer Einzug das Feld unangetastet lässt. → Halbsatz ergänzen.
4. [niedrig] docs/browserpruefung.md:355 – Die Ablauftabelle führt jeden Ablauf der Beiträge, `beitraege/ruecklastschrift` fehlt (samt Hinweis auf das gespielte Lauf-Detail). → Zeile ergänzen.
5. [niedrig] web/beitraege/src/components/return-dialog.tsx:71, 179 – `members` ist nach Pseudonym sortiert, die Radioknöpfe stehen also ohne erkennbare Ordnung (bei den Zahlern bisher ebenso). Die Namen kommen aus `/api/members`; bis die Liste da ist oder wenn sie ausfällt, stehen rohe Pseudonyme im Dialog, ohne Lade- oder Fehlerhinweis (Rückfall schon vorher vorhanden, jetzt auch sofort beim Öffnen sichtbar). → Später nach Namen sortieren und die Gebühr erst bei geladenem Register wählen lassen.

Urteil: OK
