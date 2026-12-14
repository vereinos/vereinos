## Runde 1
Status: FERTIG
Commits: 86de28a9 finanzen: copy the first budget version from the year before
Geändert:
- `modules/finanzen/internal/store/budgets.go`: `CreateBudget(ctx, year, sub, from)`; mit `from` Version 1 als Kopie der höchsten beschlossenen Version von year − 1, `ErrBudgetExists`, sonst `ErrBudgetChanged`, keine UUID `ErrInvalid`; Kopie per `INSERT … SELECT` in derselben Transaktion.
- `store/audit.go`: Detail `CREATED_FROM_PREVIOUS` in `auditDetails` (21 Zeichen, passt zum CHECK der Spalte).
- `api/budgets.go`, `api/server.go`: Body `{"copy_from"}` (leer = `400 invalid`), Interface, `409 budget_exists`.
- Tests: `store/budgets_test.go` (`TestBudgetCopyFromPrevious`, `TestBudgetCopyDraftSource`), `api/budgets_test.go` (`TestBudgetCopyFromPrevious` mit Fehlertabelle, Rechten 401/403/Teilkasse/fremde Origin, Prüfprotokoll; `TestBudgetClosedYear` um die Übernahme in 2026 und die Kette 2026 erweitert); übrige Aufrufe auf `CreateBudget(…, "")` umgestellt.
- `web/finanzen/src/pages/budget.tsx`: `usePrevious` (Vorjahr nur mit `may.close`, nur wenn year − 1 ein Geschäftsjahr ist, Fehler = kein Angebot), `CopyOffer` (Knopf, Zusammenfassung per `aria-describedby`, „Leer aufstellen“ als Outline, bei 360 px untereinander), Fehlerkontext `budgetCopy`, Zusatz „deaktiviert“ (Badge) an Positionen in jeder Version; Fix: ein verworfener Entwurf wird nach dem Verwerfen nicht mehr abgefragt (vorher 404 in der Konsole, fiel im Browserlauf auf).
- `lib/api.ts`, `lib/errors.ts`, Locales de/en: `budget.copy.*` (mit `summary_one/_other`), `error.code.budget_exists`, `error.code.budget_changed_budgetCopy`.
- `test/fake-server.ts`, `budget.test.tsx`: copy_from im Fake-Server; neue vitest-Fälle für AK 5–7, Regressionstest für den 404 nach dem Verwerfen.
- E2E: Helfer aus `flows/finanzen/haushalt.spec.ts` nach `flows/finanzen/haushalt.ts`; im ersten Durchgang prüft `haushalt.spec.ts`, dass ohne Vorjahr nichts angeboten wird; neuer Ablauf `flows/finanzen-vorjahr/haushalt.spec.ts` (siehe Hinweise).
- Doku: Hilfe de/en `#aufstellen`, `docs/finanzen-verfahren.md` Abschnitt 14 (Satz „beginnt leer“ ersetzt, neuer Absatz, Routentabelle, Prüfprotokoll, Änderungsverzeichnis), `docs/datenschutz/finanzen.md` (Detail), `docs/browserpruefung.md` (neuer Ablauf), README und `module.json` auf 2026.11.41.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, „# skipped 0“). ./scripts/browsercheck --module finanzen – Exit 0, 80/80 grün, 171 Tests bestanden (Abläufe 138 s, Vorjahr 98 s), Ordner `.cache/browsercheck/20261129T203340Z`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **E2E nicht nur in `haushalt.spec.ts`:** Im ersten Durchgang gibt es nur das Jahr von heute (das erste Jahr legt der Assistent an), und Y+1 in der gemeinsamen Datenbank zu eröffnen hätte andere Abläufe gestört. Deshalb läuft die Übernahme im Durchgang „Vorjahr“: Quelle Y-3, Ziel Y-2 (beide abgeschlossen, kein anderer Ablauf liest ihre Pläne), unter der Sperre `finanzen-vorjahr-budget`. Jedes Projekt (360 px und Desktop, hell und dunkel) legt in Y-3 eine eigene Version an und beschließt sie, prüft Angebot und Zusammenfassung, übernimmt und ändert einen Betrag. Weil das nur in ein Jahr ohne Version geht, verwirft jedes Projekt den Entwurf wieder; das letzte (Y-3 hat dann 4 Versionen) beschließt. Danach ist Y-3 unverändert (`lines_sha256`) und lesbar. Den Beschluss der Übernahme macht also nur ein Projekt.
- Reihenfolge der Fehler mit `copy_from`: `budget_exists` geht vor `budget_changed` (ein Planjahr mit Version bekommt immer `budget_exists`).
- `categories.inactive` aus der Spec gibt es nicht; wiederverwendet ist `categories.mark.inactive` („deaktiviert“), wie auf der Kategorienseite.
- Beim Laden des Vorjahres zeigt die Seite einen Platzhalter (Skeleton) statt des Knopfs, damit nicht kurz „Haushaltsplan aufstellen“ erscheint und dann wechselt.
- Das Foto „übernommen“ zeigt den unteren Teil der Seite (Fokus bleibt nach dem Ändern am Knopf „Ändern“); die Meldung steht oben und wird im Test per `status` geprüft.
