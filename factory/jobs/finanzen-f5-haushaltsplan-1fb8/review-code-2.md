# Code-Review Runde 2
Lauf im Worktree /home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-haushaltsplan-1fb8, Commit c5ab0b70 (HEAD, Arbeitsbaum sauber vor und nach allen Sonden).
Prüfungen: ./scripts/check – grün (`# pass 78`, `# fail 0`, `# skipped 0`, „all checks passed“). `./scripts/browsercheck --module finanzen` – Exit 0, „Tests: 163 bestanden“, Summe 72/72 grün, Durchgänge: Abläufe grün (Exit 0), Vorjahr grün (Exit 0).
`go test -count=5` für store und api – grün (ca. 24 s je Paket). `-race` mit CGO_ENABLED=1 im lokalen Image golang:1 (ohne Netz, Modulcache gemountet), `-run Budget` für store und api – grün.
Merge: `git diff main...HEAD --stat` zeigt 19 Dateien, alle F5 (Finanzen-Modul, docs/finanzen-verfahren.md, docs/datenschutz/finanzen.md, module.json); nichts von main verloren, keine fremden Dateien.

## Nachgestellte Sonde (temporärer Test, wieder gelöscht)
Beschlossene Version 1 als einzige des Jahres 2026; alle folgenden Anweisungen werden abgelehnt, der Plan bleibt ADOPTED:
- `INSERT OR REPLACE` per id (mit anderer Version) und per (year, version) mit neuer id
- UPSERT `ON CONFLICT (year, version) DO UPDATE` zurück auf DRAFT
- `UPDATE OR REPLACE` auf DRAFT zurück bzw. Version ändern
- `UPDATE OR REPLACE` und `DELETE` auf Positionen, `DELETE` des Plans (Aufbewahrung)
- `INSERT OR REPLACE` direkt als ADOPTED
Normales Anlegen, Nachtrag (Version 2) und Beschluss laufen weiter (TestBudgetReplace, TestBudgetParallel, API-Tests).

## Befunde
1. [niedrig] 0014_budgets.sql, `budgets_adopt_empty` – Der Trigger greift bei jedem UPDATE mit `NEW.state = 'ADOPTED'`. Für beschlossene Zeilen sperrt `budgets_immutable` zuerst (Reihenfolge der BEFORE-Trigger nicht garantiert, beide brechen aber ab), daher folgenlos. Positionen eines beschlossenen Plans lassen sich während der Aufbewahrung nicht löschen (`budget_lines_retained`), der Plan bleibt also nicht leer. Nach Ablauf der Frist ist das Löschen gewollt. Kein Handlungsbedarf.
2. [niedrig] TestBudgetParallel hängt für die Aussagekraft von der Serialisierung durch IMMEDIATE-Transaktionen ab. Er ist mehrfach (5x) und unter -race stabil. Er prüft Verhalten (genau ein Erfolg, genau ein ADOPTED im Prüfprotokoll). Kein Handlungsbedarf.

## Bewertung der Punkte
1. REPLACE-Lücke geschlossen, selbst belegt (siehe Sonde).
2. `budgets_adopt_empty` korrekt; nicht umgehbar, da Positionen eines Entwurfs nur über SetBudgetLines wechseln und nach dem Beschluss gesperrt sind. Ein Entwurf ohne Position kann nicht beschlossen werden.
3. TestBudgetReplace (fünf Fälle, danach Zustand und lines_sha256 unverändert, Nachtrag geht), TestBudgetParallel und TestBudgetAuditorNotBiased (Beschluss vor dem Abschluss im Prüffenster, danach Beschluss durch zweiten Prüfer, `conflict` bleibt false, facts_sha256 stabil) prüfen Verhalten, sind nicht wackelig.
4. `categoryDirections` korrekt: eine Abfrage, alle Kategorien inkl. inaktiver, `rows.Err` geprüft, Close per defer; unbekannte Kategorie → ErrUnknownCategory, Richtung BOTH erlaubt beides.

Urteil: OK
