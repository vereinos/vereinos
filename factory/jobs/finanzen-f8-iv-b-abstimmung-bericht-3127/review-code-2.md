# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (selbst gelaufen auf a3215e75, Log: [geschwärzt] "all checks passed", Exit 0; keiner der bekannten wackligen Tests rot, keine Wiederholung nötig). Browsercheck nicht gestartet; Bericht 20261202T074528Z laut Build 100/100.

## Prüfung der Schwerpunkte
- Berichtstexte (`printout/audit.go`): alle fünf Urteile vorhanden, jedes über `ReconcileVerdict` mit "Stand {Zeitpunkt}:" und "Spätere Änderungen sind nicht berücksichtigt."; vier davon mit "Zu diesem Zeitpunkt" bzw. gleichwertigem Satz, no_sources sagt "Geprüft wurde darum nichts". Ein Bereich ohne Antwort endet nie in "passten zusammen" (Urteil wird aus den Quellen neu gebildet). Vergleichsdateien `*_reconciled.html` passen zum Wortlaut (TestAuditReconciliation grün). `audit_draft.html`/`audit_note.html`: `git diff 11ebb536...HEAD --stat` leer, also byte-gleich zu main.
- `TestReconcileHelp` und `TestReconcileWording`: sinnvoll, nicht brüchig. Die Hilfe ist die Beschreibung für Prüfer und Versammlung, der Bericht ist Teil des Vertrags; ein Auseinanderlaufen soll rot werden. Der Test bindet nur auf Konstanten und feste Kernsätze, nicht auf Layout. Er liest die Hilfe über relativen Pfad (`../../../../docs/...`), das ist wie bei anderen Doku-Tests im Repo. Das Wording-Test bindet nur noch die Gründe an die Seite. Kein Befund.
- Zustände als Konstanten: `store.ReconcileBusy/TooMany/Changed/Timeout` in `store`, `inbox.State*` verweisen darauf, `printout` nutzt `store.*`. Importrichtung inbox -> store und printout -> store, kein Zyklus (Build grün). Befund 3 aus Runde 1 erledigt.
- `auditheld_test.go`: TestHeldEvicts (257. Eintrag verdrängt nur den ältesten, Ersetzen verdrängt niemanden, Uhr injiziert) und TestHeldParallel (32 Goroutinen, `-race` laut Build einmalig grün) belegen die Begrenzung. Befund 1 aus Runde 1 erledigt.
- Oberfläche `audit-reconciliation.tsx`: "schon festgehalten" wird über `rec.checked_at === r.checked_at` entschieden. Beide Werte sind derselbe RFC3339-Text (Server speichert `in.CheckedAt` unverändert, `checked_at` kommt aus der Held-Kopie), der Vergleich ist exakt. Nach dem Neuladen der Seite entsteht ein neuer Abgleich mit neuem `checked_at`, die Seite zeigt dann korrekt "neueres Ergebnis" mit "Festgehaltenen Stand ersetzen". Nur zwei Abgleiche in derselben Sekunde wären nicht unterscheidbar; unerheblich, weil dann auch der Inhalt praktisch gleich ist. Sekundenanzeige nur bei gleicher Minute und ungleichem `checked_at` (`formatTime(..., seconds)`), korrekt. Fokus: Satz in `Message` mit `focus={recordedHere}`, vitest prüft `activeElement`. "Erneut abgleichen" unter 409 ruft `refetch` und räumt die Meldung. Kein Befund.
- vitest: prüft Verhalten (Sätze, Knöpfe, Fokus, gleiche Minute, 409, Sperrsätze), nicht Interna. finanzen vitest laut check grün.
- i18n de/en: vom Check auf Deckungsgleichheit geprüft (grün). `done` entfernt, neue Schlüssel `replaceButton/replaceTitle/replaceConfirm/current/newer` in der Seite verwendet; kein verwaister Schlüssel gefunden, den der Check nicht schon fängt.
- Hilfeseiten: festhalten 49, abstimmung 52, pruefung 58 Zeilen je Sprache, alle <= 60.
- E2E `finanzen-vorjahr/pruefung.spec.ts`: nimmt "festhalten" oder "ersetzen" an (bleibender Stand der gemeinsamen Datenbank), kein `route.fetch`, keine neuen Zeitlimits, gewollte 409 über `vos.expectAnswer`. Akzeptiert.
- Abweichung "Ergebnis festhalten" statt "Stand festhalten": gebilligt, kein Befund.

## Merge-Vorschau (HEAD gegen main e681e36d)
Echte Textkonflikte (`git merge-tree`): 
1. `modules/finanzen/module.json` – Version 2026.11.67 gegen main 2026.11.66 (Zeile 3; beim Merge .67 behalten).
2. `modules/finanzen/README.md` – Zeile 3 (Stand "Version **2026.11.67**") und Zeile ~170 (Migration `0026_audit_reconciliations.sql` -> `0028_audit_reconciliations.sql`), dazu Änderungs-/Tabellenzeilen.
3. `docs/finanzen-verfahren.md` – Zeile ~565 (Änderungsverzeichnis, .67 / F8-iv-b hinter .66 einsortieren) und Zeile ~563 mit Migrationsnummer 0026 -> 0028; Abschnitte 13/17 mit Textnachbarn.
4. `docs/datenschutz/finanzen.md` – R13-i/Aktionsliste neben den Zeilen von F8-ii-e.
5. `modules/finanzen/internal/store/audit.go` – Aktionskonstanten (beide Seiten hängen Konstanten an derselben Stelle an; beide behalten).
Automatisch gemischt: `api/records.go`, `api/server.go`, `store/approvals_test.go`, `store/store_test.go`, `locales/de.json`, `en.json`, `types.ts`, `fake-server.ts`.
Dateien, die Nummer oder Version nennen: Dateiname `store/migrations/0026_audit_reconciliations.sql` (umbenennen zu `0028_…`; main hat 0026_approvals_setting_change, 0027_ledger_inbox_unlink), `README.md:170`, `docs/finanzen-verfahren.md:563`, Version in `module.json:3`, `README.md:3`, `docs/finanzen-verfahren.md:565`. Tests nutzen Namensmuster `*_audit_reconciliations.sql`; `TestMigrateToReconciliations` geht von "Stand 0025" aus und muss auf den Stand 0027 (letzte Migration vor der neuen) angepasst werden, falls sie die Nummer fest nennt. `store_test.go` zählt Tabellen (31): nach dem Merge prüfen, ob F8-ii-e/F4d-ix keine Tabelle ergänzt haben.

## Befunde
Keine mit Stufe hoch oder mittel. Keine niedrigen Befunde zu falschen Aussagen, Sicherheit/Datenschutz oder Bedienblockade. Stabilität (Mutex ohne I/O, begrenzter Speicher, TTL ohne Timer) unverändert wie in Runde 1.

Urteil: OK
