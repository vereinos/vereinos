# Code-Review Runde 2
Worktree: /home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-iii-soll-ist-d8e0, Commit 0badcd66, Nacharbeit `git diff 32fcca59..HEAD`.
Prüfungen: `./scripts/check` (im Worktree) – grün, "# skipped 0", 78/78 Knotentests, "all checks passed".
`./scripts/browsercheck --module finanzen` (im Worktree) – grün, Exit 0, 167 Tests, Abläufe und Vorjahr grün, Bericht .cache/browsercheck/20261129T101039Z.

## Geprüft
- Wortwahl: `diffText(cents, kind, lang, t)` wählt `more|less.<kind>`. Ist−Soll > 0 heißt bei in "mehr eingenommen", bei out "mehr ausgegeben", beim Überschuss "höher". Bei < 0 gilt das Gegenteil, bei 0 "wie geplant". Das stimmt mit den Vorzeichen der Serverwerte überein (diff_out = out − planned_out, diff_surplus = Ist-Überschuss − Soll-Überschuss).
- Tests: tabellarisch über de/en × in/out/surplus für positiv, negativ und null. Sie prüfen, dass alle 7 Wörter verschieden sind und dass de und en für alle Schlüssel abweichen. Die Seitentests lesen den echten Text der Zeilen.
- `lib/help.ts`: `overview.tsx` importiert die Planseite nicht mehr. `budget.tsx` nutzt `BUDGET_HELP` lokal weiter. `HELP` hat außer overview und budget keinen Nutzer, Typecheck und Tests sind grün.
- aria-labelledby: `useId()` je `Compare`, jedes `dl` zeigt auf seine eigene Überschrift (Test Zeile 129). Die ids sind eindeutig je Bereich und Richtung.
- Go: `git diff 32fcca59..HEAD --stat` zeigt außerhalb von Tests keinen Go-Code. Nur `budgetcompare_test.go` ist geändert. Rechenlogik, Routen, Rechte, report, overview.html und overview.csv bleiben unverändert.
- Der neue Go-Fall (Kategorie in beiden Richtungen im selben Bereich, plus Ausgabe 1.500 gegen Soll 1.200) prüft konkrete Werte für Zeile, Bereich und Summe: Out 1.500, Diff +300, Summe Out 3.500.
- Texte de/en: gleiche Schlüssel (more/less je in/out/surplus, latest, noneWhy), vollständig übersetzt.

## Befunde
1. [niedrig] web/finanzen/src/budget-compare.test.tsx:191 – Der Fall "Überschuss negativ" (Defizit, z. B. Soll −100, Ist −50, Diff +50 → "Überschuss höher") ist nur über die Wortzuordnung abgedeckt, nicht über einen Seitentest mit negativem Ist-Überschuss. Die Zuordnung hängt allein am Vorzeichen von diff, ein Fehler ist nicht zu erwarten. → Bei Gelegenheit eine Zeile mit negativem Überschuss ergänzen.
2. [niedrig] modules/finanzen/internal/store/budgetcompare_test.go:30 – Die Kommentarzeile ist deutlich länger als die übrigen. → Beim nächsten Anfassen umbrechen.

Urteil: OK
