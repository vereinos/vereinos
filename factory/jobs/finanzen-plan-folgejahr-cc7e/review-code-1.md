# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (der erste Lauf scheiterte im Oberflächentest mit SIGKILL von pnpm, offenbar Speicher/Last bei parallelem Lauf; Wiederholung und `pnpm --filter finanzen test` mit 902 Tests grün)

## Befunde
1. [niedrig] modules/finanzen/internal/api/budgetnext_test.go:64-70 – Buchen in 2027 wird nur als „nicht 2xx, keine Buchung“ geprüft. `entries.go:203` nutzt `yearState`, die Ablehnung ist also `404 year_not_found`. → Den genauen Status/Code prüfen (`wantError(..., 404, "year_not_found")`), sonst fiele auch eine Ablehnung aus anderem Grund (400 wegen Konto/Text) durch. Kein Blocker.
2. [niedrig] web/finanzen/src/pages/budget.tsx (`choose`) – Das innere `const next = new URLSearchParams(...)` verdeckt jetzt das neue äußere `next` (Folgejahr). Es funktioniert, ist aber eine Stolperfalle. → Inneres in `params` umbenennen.
3. [niedrig] modules/finanzen/internal/store/budgets.go `budgetYear` – Zwei Abfragen in einem Statement sind in Ordnung. Aber `Budgets.Opened` ist bei `CreateBudget` unbenutzt (`_`), das ist gewollt. Kein Handlungsbedarf, nur zur Kenntnis.
4. [niedrig] web/e2e/flows/finanzen/folgejahr.spec.ts – Setzt voraus, dass das aktuelle Jahr das letzte Geschäftsjahr ist. Das gilt, weil kein Ablauf ein Jahr abschließt oder eröffnet (`abschluss.spec.ts` schließt ausdrücklich nichts, nur lesend), und weil `haushalt.spec.ts` nur Pläne des laufenden Jahres anlegt. Das ist robust; der Ablauf ist reihenfolgeunabhängig, auch bei `fullyParallel`, weil er nichts schreibt und beide Angebote (aufstellen/übernehmen/Versionen) zulässt. Eine Zeile im Kommentar „setzt voraus: kein Ablauf eröffnet das Folgejahr“ würde das festhalten.

## Prüfung der Schwerpunkte
- Migration 0015: Spalten, CHECKs, UNIQUE, STRICT, WITHOUT ROWID wie 0014; Reihenfolge (Trigger weg, neue Tabellen, Kopie, `budget_lines` vor `budgets` löschen, Umbenennen, Indizes, Trigger) stimmt. `budgets_year`: `NEW.year IS NOT (max+1)` ist bei leerer Tabelle NULL-sicher (IS NOT mit NULL ist wahr, also Abbruch). Der Migrationstest ist aussagekräftig: Datenbank wirklich auf 0014 (`openFS` mit gefilterten Migrationen), befüllt über Store-Methoden (Entwurf und beschlossen), vorher/nachher zeilengleich (budgets, lines, audit), Trigger-SQL aus `sqlite_schema` vorher/nachher wörtlich, Indizes, Fremdschlüssel (`budget_lines`→`budgets`, `budgets` keiner), `foreign_key_check` leer, STRICT, keine `_new`-Reste, `lines_sha256`. AK 1 und 2 abgedeckt.
- `budgetYear` vs. `yearState`: Nur `Budgets` und `CreateBudget` umgestellt; alle übrigen Stellen (Übersicht, Berichte, Abschluss, Buchen, Prüfung, Zählen) behalten `yearState` und liefern 404 (API-Test deckt Übersicht, CSV/HTML, Soll-Ist, Report, Closing ab). Eröffnen danach: `TestBudgetNextYear` prüft id/Version/Beschluss unverändert, `opened: true`, Übersicht vergleicht, 2028 erlaubt (AK 7).
- `copy_from` für das Folgejahr: unverändert und richtig (Vorjahr = letztes eröffnetes Jahr); API-Test 2026→2027 sowie Fehlerfälle vorhanden.
- Angepasste Bestandstests berechtigt: `TestMigrateToBudgets` setzt `version >= 14` zurück, weil 0015 sonst auf der neuen Tabelle lief, und prüft den Endstand statt „14“; `TestBudgetCopyFromPrevious` 2029 statt 2028, weil 2028 jetzt das erlaubte Folgejahr ist (Fehlerfall bleibt erhalten); `TestPurgeBudgets` wird um Folgejahr erweitert, die Prüfung auf „0 Zeilen übrig“ wurde präzisiert, nicht aufgeweicht. Nichts wird verdeckt.
- `store.go` `Open → openFS`: minimal, nur für den Test, sinnvoll.
- Oberfläche: Folgejahr nur über Adresse (`budgetYear` mit `asked`), nie vorausgewählt; Hinweis nur bei `year === next`; keine Links; `max-w-80` am Kasten ist plausibel und vom Browserablauf (360 px, Überlauf 0) gedeckt.
- Rechte unverändert; keine neuen personenbezogenen Daten.

## Konfliktstellen mit finanzen-plan-standschutz-d82e
- `module.json` (Version 2026.11.43 vs. .44), `modules/finanzen/README.md` (Stand), `docs/finanzen-verfahren.md` (Änderungsverzeichnis, Zeile 43/44; Abschnitt 14 beide Jobs).
- `store/budgets.go`: nur nahe `SetBudgetLines`/`Budgets` zu erwarten, hier nur `Budgets`, `CreateBudget`, Typ und Helfer geändert; `api/budgets.go`: bei mir nur Kommentar von `listBudgets`; `budget.tsx` und `types.ts`/Locales: je nach Standschutz (Hash an PUT) ggf. Berührung in `BudgetPage`/`locales`-JSON (benachbarte Schlüssel). `fake-server.ts` und `budget.test.tsx` ebenfalls möglich (PUT mit Hash, hier `opened`). Migrationsnummer: falls Standschutz eine Migration 0015 hat, kollidiert sie; sonst keine.

Urteil: OK
