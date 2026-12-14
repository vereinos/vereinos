## Runde 1
Status: FERTIG
Commits: 70c56f83 finanzen: budget per fiscal year with versions (F5-i)
Geändert:
- `modules/finanzen/internal/store/migrations/0014_budgets.sql` – Tabellen `budgets`, `budget_lines` (STRICT), Teilindex ein `DRAFT` je Jahr, Trigger: Start nur als `DRAFT`, `ADOPTED` unveränderlich (jedes UPDATE), Entwurf nur `→ ADOPTED` mit Beschlussfeldern (CHECK), `created_by_sub` eines Entwurfs nur leeren, Positionen nur am Entwurf und in Richtung der Kategorie, Löschen beschlossener Versionen/Positionen erst nach `retain_until`; bewusst **kein** Trigger gegen abgeschlossene Jahre.
- `internal/store/budgets.go` – Budgets/Budget/CreateBudget/SetBudgetLines/AdoptBudget/DiscardBudget/BudgetsBy, `lines_sha256`, Summen mit Überlaufprüfung (`checked`, `ErrOverflow` → 500).
- `internal/store/audit.go` – `BUDGET_CHANGED`, Details `LINES_SET`, `ADOPTED`.
- `internal/store/purge.go`, `internal/daily/daily.go` – Fristlauf löscht Pläne samt Positionen je Jahr nach `retain_until`, Zähler im Log.
- `internal/store/subjects.go` – Export `budgets` (id, year, version, state), Erase leert `created_by_sub` nur in Entwürfen.
- `internal/api/budgets.go`, `internal/api/server.go` – sechs Routen in der Routentabelle (ohne `partial`), Interface, Fehlercodes `budget_draft_exists`, `too_many_versions`, `budget_adopted`, `budget_empty`, `budget_changed`, `direction_mismatch`.
- `internal/api/vos.go`, `internal/api/records.go` – `retained: ["budgets"]`, neue Datenart `budgets` („Haushaltsplan“, lit. f, Frist aus `retention.RecordYears`), Prüfprotokoll-Zweck ergänzt.
- `internal/retention/retention.go` – nur Kommentare (Plan nutzt `RecordRetainUntil`).
- Tests: `internal/store/budgets_test.go` (Trigger, Migration 0013→0014, Fristlauf mit fester Uhr, Summen/Überlauf, Digest), `internal/api/budgets_test.go` (Ablauf, Fehler-Tabellen, abgeschlossenes Jahr, Rechte, Prüfprotokoll/Log, Export/Erase/Records); angepasst `store_test.go` (25 Tabellen, neue Trigger) und `cashboxclosing_test.go` (Rückbau auf 0012 entfernt jetzt auch die Tabellen von 0014).
- `module.json` 2026.11.37, `README.md` (Abschnitt „Haushaltsplan (F5-i)“, Rechte, Teilkassen-Routentabelle, Prüfprotokoll, Fristen, Pflicht-Endpunkte), `docs/finanzen-verfahren.md` (Abschnitt 14, Rollen-Tabelle, Änderungsverzeichnis), `docs/datenschutz/finanzen.md` (Zeile `budgets`, `audit_log`-Aktionen, Auskunft/Löschung, Logs, Maßnahmen).
Prüfungen: `./scripts/check` – grün (`# skipped 0`, „✓ all checks passed“); `./scripts/browsercheck --module finanzen` – grün, „Tests: 163 bestanden“, Summe 72/72 grün, Exit 0.
Review-Punkte: – (Runde 1)

### Entscheidungen des Maintainers (2026-11-28)
Prüfpunkte 1–5, 7, 8 wie empfohlen umgesetzt (`finanzen.abschliessen` für Aufstellen/Beschluss; Gremium `MEMBERS_MEETING`/`BOARD`/`OTHER` plus Fundstelle ≤ 200; Nachtrag = neue Version; je Kategorie, Bereich, Richtung; Beträge positiv; reine Teilkasse 403; Frist 31.12. Planjahr + 10 Jahre).

### Abweichung von der Spec: Prüfpunkt 6 (abgeschlossenes Jahr)
- Kein `409 year_closed`: Anlegen, Positionen setzen, Beschließen und Verwerfen gehen auch für ein abgeschlossenes (auch geprüftes) Jahr. Kein Trigger auf `fiscal_years.state`.
- Folgen geprüft: Der Plan schreibt nur in `budgets`, `budget_lines` und `audit_log`. `BUDGET_CHANGED` steht weder in `changeActions` (Liste `changes` der Prüfseite, damit `facts_sha256`) noch in `bookkeeperActions`/`ENTRY_*` (Befangenheit nach R13-c), noch liest Prüfliste/`checklist_sha256`, Hash-Kette, Abschluss, Abschlussnachweis oder Prüfvermerk das Prüfprotokoll oder die Plantabellen. `TestBudgetClosedYear` vergleicht für ein abgeschlossenes und geprüftes Jahr die Antworten von `…/chain`, `…/closing`, `…/audit` (mit `facts_sha256`), `…/audit/report`, `…/report` sowie `year_closings`, `audits`, die Hashes der Buchungen und den Jahreszustand vor und nach Anlegen, Beschließen, Verwerfen und erneutem Beschließen – unverändert.
- Untere Grenze von `adopted_on` neu gefasst: 1.1. des Jahres **vor dem Planjahr** (statt vor dem laufenden Jahr), obere Grenze heute (Europe/Berlin). Begründung: Ein Haushalt wird im Herbst des Vorjahres oder im Planjahr beschlossen; der Bezug auf das Planjahr lässt nachgetragene Pläne alter Jahre mit ihrem echten Beschlussdatum zu und schließt offensichtlich falsche Tage weiter aus. Test für Plan 2026 (2024-12-31 abgelehnt, 2025-01-01 angenommen) und Plan 2025 im abgeschlossenen Jahr (2023-12-31 abgelehnt, 2024-01-01 angenommen).
- Sperre bei ausstehender Wiederherstellung bleibt für den Beschluss (`409 restore_unconfirmed`); Fristlöschung nach `retain_until` bleibt.
- AK 2 (Tabellentest `409 year_closed`) und AK 4 (`abgeschlossenes Jahr 409 year_closed`) entfallen entsprechend; stattdessen der positive Test oben.

### Weitere Auslegungen
- `POST /api/years/{year}/budgets` erwartet den Body `{}` (der Wrapper verlangt JSON für POST); andere Felder `400 invalid`.
- `LINES_SET` wird nur geschrieben, wenn sich `lines_sha256` ändert (wie andere PATCHes: ohne Änderung kein Eintrag).
- `adopted_ref` leer/nur Leerzeichen gilt als nicht angegeben (`null`).
- `restore_unconfirmed` nur beim Beschluss (wie in der Spec gelistet), nicht beim Entwurf.
- Prüfreihenfolge Beschluss: 404 → 409 `budget_adopted` → 409 `restore_unconfirmed` → 400 Tag → 409 `budget_changed` → 409 `budget_empty`.
- AK 7 „mit `finanzen.abschliessen` geht alles“ ist mit `finanzen.lesen` + `finanzen.abschliessen` getestet (die GET-Routen brauchen wie überall `finanzen.lesen`; README: alle Rechte außer Teilkasse setzen Lesen voraus).
- Positionen werden in der Reihenfolge von `lines_sha256` ausgegeben (category_id, area, direction); Sortierung für die Anzeige macht F5-ii.
- Überlauf ist mit ≤ 300 × 10^11 Cent praktisch unerreichbar; die Prüfung ist per Unit-Test (`TestBudgetSums`) abgedeckt.

Hinweise für Reviewer:
- Trigger `budgets_immutable` sperrt jedes UPDATE einer beschlossenen Version, auch `created_by_sub = NULL` – gewollt, Erase leert nur Entwürfe.
- Purge löscht Pläne im selben Jahres-Durchgang wie Buchungen/Abschluss; ein Jahr nur mit Plänen bekommt ebenfalls `RECORDS_PURGED`.
- `module.json`/README-Version 2026.11.37 kollidiert absehbar mit dem parallelen Job 2026.11.36 – beim Merge auflösen.

## Merge mit main
`git merge main` (finanzen 2026.11.36 „Kleinkram“, Spenden-Vereinsname u. a.), Merge-Commit `376293dc`. Konflikte: `modules/finanzen/module.json` → 2026.11.37; `modules/finanzen/README.md` → Version 2026.11.37, Reihenfolge F5-i, Kleinkram, F11, …; `docs/finanzen-verfahren.md` Änderungsverzeichnis → Zeile 2026.11.36 (Kleinkram) vor 2026.11.37 (F5-i). Prüfungen siehe Runde 2.

## Runde 2
Status: FERTIG
Commits: 376293dc Merge branch 'main' into factory/finanzen-f5-haushaltsplan-1fb8 · c5ab0b70 finanzen: close REPLACE gap in budget triggers, more budget tests
Geändert:
- `internal/store/migrations/0014_budgets.sql` – `budgets_insert` lehnt zusätzlich eine vorhandene `id` oder `(year, version)` ab (REPLACE/UPSERT); neuer Trigger `budgets_adopt_empty`: Beschluss nur mit mindestens einer Position. Direkt in 0014 (unveröffentlicht).
- `internal/store/budgets.go` – `categoryDirections`: Richtungen aller Kategorien in einer Abfrage statt einer je Position.
- `internal/store/budgets_test.go` – `TestBudgetTriggers` um REPLACE des Entwurfs, `UPDATE OR REPLACE` von Version und Positionen sowie leeren Beschluss ergänzt (und `INSERT OR REPLACE` einer Entwurfsposition als erlaubt); neuer `TestBudgetReplace` (beschlossene Version als einzige des Jahres: `INSERT OR REPLACE`/`REPLACE` per id und per Jahr/Version, UPSERT auf `budgets`, REPLACE/UPSERT auf `budget_lines`; danach weiter ADOPTED mit gleichem `lines_sha256`, Nachtrag als Version 2 geht); neuer `TestBudgetParallel` (8 gleichzeitige Anlagen → genau 1, Rest `ErrBudgetDraftExists`; 8 gleichzeitige Beschlüsse → genau 1, Rest `ErrBudgetAdopted`, genau ein `ADOPTED` im Prüfprotokoll).
- `internal/api/budgets_test.go` – `TestBudgetAuditorNotBiased`: zwei Konten mit lesen + pruefen + abschliessen; das erste beschließt vor dem Abschluss 2025 einen Plan (im Prüffenster), legt nach dem Abschluss den Prüfvermerk-Entwurf an und unterschreibt; das zweite beschließt im abgeschlossenen Jahr einen Nachtrag und unterschreibt ebenfalls → Vermerk; `me.conflict` bleibt false, `facts_sha256` bleibt gleich.
- `docs/finanzen-verfahren.md` – Abschnitt 14: Trigger sperren auch den Weg über `INSERT OR REPLACE` und den Beschluss ohne Position.
Prüfungen: `./scripts/check` – grün (`# pass 78`, `# fail 0`, `# skipped 0`, „✓ all checks passed“). `./scripts/browsercheck --module finanzen` – Exit 0, „Tests: 163 bestanden“, Summe 72/72 grün, „Durchgänge: Abläufe grün (Exit 0, 95 s) · Vorjahr grün (Exit 0, 85 s, vorjahr/report.md)“.
Review-Punkte:
- Code 1 / Security 1 (REPLACE) – behoben. Gegenprobe mit der alten Migration: `TestBudgetReplace` (replace by id, upsert, replace line) und `TestBudgetTriggers/replace_draft_by_id` schlagen fehl, mit der neuen grün.
- Code 2 (ADOPTED ohne Position) – behoben (`budgets_adopt_empty`, Test in `TestBudgetTriggers`).
- Code 3 (300 Einzelabfragen) – behoben.
- Code 4 (Liste lädt alle Positionen in einer IMMEDIATE-Transaktion) – bewusst belassen; Hinweis für F5-ii/iii: Summen per SQL, Hash nur auf Anfrage, falls die Liste häufig geladen wird.
- Code 5 (Nebenläufigkeit) – behoben (`TestBudgetParallel`, Store-Ebene).
- Security 2 (Befangenheit) – behoben. Gegenprobe: mit `AuditBudgetChanged` in `bookkeeperActions` schlägt `TestBudgetAuditorNotBiased` fehl (`conflict true`); deshalb liegt ein Beschluss vor dem Abschluss im Test, nach dem Abschluss läge er außerhalb des Prüffensters und bewiese nichts.
Hinweise für Reviewer:
- `budgets_insert` meldet jetzt „a budget starts as a new draft“ auch bei Kollision; Go fügt nie mit vorhandener id/Version ein (IMMEDIATE-Transaktion, `MAX+1`), daher keine neue Fehlerabbildung.
- `budgets_adopt_empty` prüft `NEW.state = 'ADOPTED'` bei jedem UPDATE; für schon beschlossene Zeilen greift vorher ohnehin `budgets_immutable`.
