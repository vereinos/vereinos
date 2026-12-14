## Runde 1
Status: FERTIG
Commits: 32fcca59 finanzen: compare adopted budget with actuals in overview
Geändert:
- `modules/finanzen/internal/store/budgetcompare.go` (neu): `BudgetComparison`, `BudgetCompareLine`, `BudgetFigures`/`BudgetAreaFigures`; `budgetComparison` liest genau eine Version (`state = 'ADOPTED' ORDER BY version DESC LIMIT 1`) und deren Positionen über das vorhandene `budgetLines` (eine Abfrage mit Kategorie-Join), rechnet in Go aus genau diesen Zeilen und `YearSums` (Vereinigung Plan/Ist je Bereich+Kategorie, Diff = Ist − Soll, `checked`-Arithmetik → `ErrOverflow`).
- `modules/finanzen/internal/store/overview.go`: Feld `Budget *BudgetComparison` (`json:"budget"`), berechnet in derselben Transaktion direkt nach `yearSums`.
- `modules/finanzen/internal/store/budgetcompare_test.go` (neu): AK 1/2 (zwei+ Bereiche, Einnahme, Tageslosung, Ausgabe, Storno, Kategorie nur im Plan, nur im Ist, inaktive Plan-Kategorie, Summe der Zeilen-Diffs = Gesamt-Diff), AK 3/7 (zwei beschlossene Versionen + jüngerer Entwurf → nur v2 und nur deren Positionen; nur Entwurf / kein Plan → nil), Überlauf.
- `modules/finanzen/internal/api/budgetcompare_test.go` (neu): AK 4 (Übersicht ohne `budget` identisch, `report`/`overview.html`/`overview.csv` byte-gleich mit und ohne Plan, Feldliste von `budget`, keine Fundstelle/sub), AK 5 (Teilkasse 403, `lesen` und Kassenprüfer-Rolle bekommen `budget`), AK 6 (geprüftes Jahr mit Plan: `facts_sha256`, Kettenkopf, Prüfvermerk gleich, keine Zeile im Prüfprotokoll).
- `modules/finanzen/internal/api/overview_test.go`: erwartete Top-Level-Felder um `budget` ergänzt (sonst unverändert).
- `web/finanzen/src/pages/overview.tsx`: Abschnitt „Soll und Ist {Jahr}“ unter „nach Bereichen“ (Kopf mit Version/Tag/Gremium, Satz zum Jahressoll mit Stand, Link `/budget?year=…`, Hilfe `finanzen-haushalt#soll-ist`, Karte je Bereich mit Kategorien, je Richtung Soll/Ist/Ist − Soll untereinander, Summen je Bereich und Gesamt); ohne Plan ein Satz mit Link im Abschnitt „nach Bereichen“; `Row` nimmt jetzt `ReactNode` als Wert; `diffText` für Vorzeichen + Wort.
- `web/finanzen/src/types.ts`, `src/test/fake-server.ts` (Standard `budget: null`), `src/locales/{de,en}.json` (`overview.plan.*`, nur hinzugefügt).
- `web/finanzen/src/budget-compare.test.tsx` (neu): AK 8–10 (de 360 px, en breit; ohne Plan; Vorzeichen/Wort; de ≠ en).
- `web/e2e/flows/finanzen/haushalt.spec.ts`: nach dem Beschluss Übersicht mit Plan prüfen (Abschnitt, Karte, keine Tabelle, Link, Hilfe, kein Überlauf, Prüfschritt „Übersicht Soll und Ist“) – AK 11.
- `docs/finanzen-verfahren.md` Abschnitte 10 und 14 + Änderungsverzeichnis; `docs/hilfe/{de,en}/finanzen-haushalt.md` neuer Abschnitt `#soll-ist`, `docs/hilfe/hilfe_test.go` Anker; `docs/browserpruefung.md` Zeile `finanzen/haushalt`; `modules/finanzen/module.json` 2026.11.39; `modules/finanzen/README.md` Stand.

Prüfungen:
- Verzeichnis `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-iii-soll-ist-d8e0`, vor Commit 32fcca59:
- `./scripts/check` – grün: „# pass 78 / # fail 0 / # skipped 0“, „✓ all checks passed“; finanzen-Web: „Tests  882 passed (882)“, „Test Files 31 passed (31)“.
- `./scripts/browsercheck --module finanzen` – grün, Exit 0: „Summe 76/76 grün“, „Tests: 167 bestanden“, Abläufe und Vorjahr grün, `finanzen/haushalt` in allen vier Projekten grün (Bericht `.cache/browsercheck/20261129T093955Z`).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Maintainer-Entscheidungen vom 2026-11-29 umgesetzt: ohne beschlossene Version `budget: null` (nie Entwurf), Jahressoll, Diff mit Vorzeichen + Wort ohne Farbe/Prozent, „nicht geplant“ mit Soll 0.
- Eine Kategorie mit `IN`- und `OUT`-Position im selben Bereich ist **eine** Zeile in `lines` (Schlüssel Bereich+Kategorie, wie in der Spec); deshalb liefert der Plan aus `budgetBooks.lines()` (5 Positionen) 4 Zeilen.
- `areas`/`totals` haben zusätzlich zu Soll/Ist/Diff für Einnahmen und Ausgaben auch `planned_surplus_cents`, `surplus_cents`, `diff_surplus_cents` (Spec: „Soll, Ist und Abweichung für Einnahmen, Ausgaben und Überschuss“). Ist-Werte von `areas`/`totals` sind die von `YearSums`, Soll-Summen aus genau den gelesenen Positionen.
- Ohne Plan steht der Hinweissatz bewusst ohne eigene h2 innerhalb von „nach Bereichen“, damit `overview.test.tsx` (Liste der Überschriften) unverändert bleibt (AK 9); mit Plan kommt die eigene Section `overview-budget`.
- Hilfelink des Abschnitts zeigt auf die Hilfeseite „Haushaltsplan“ (`#soll-ist`), die der Verfahrensdoku Abschnitt 14 entspricht.
- Keine Migration, keine neue Route, keine neue Abhängigkeit; kein `adopted_ref`/`*_by_sub` in der Antwort (Test).

## Runde 2
Status: FERTIG
Commits: 0badcd66 finanzen: word budget differences per direction, explain the plan
Geändert:
- `web/finanzen/src/pages/overview.tsx`: `Compare` bekommt `kind` (`in`/`out`/`surplus`) statt Beschriftung; `diffText(cents, kind, lang, t)` wählt das Wort je Richtung; Richtungsüberschrift per `useId` mit `<dl aria-labelledby>` verbunden; „0,00 €, nicht geplant“ als `NotPlanned` (Betrag in `whitespace-nowrap`, Wörter drum herum aus der Übersetzung, kein Zwischenraum vor dem Komma); Abschnittsanfang: erst Jahressoll-Satz (kurz, oben), dann Kopf + „zuletzt beschlossene Fassung, Nachtrag ersetzt die frühere“; Hinweis ohne Plan als abgesetzte Karte mit Grund, Button „Zum Haushaltsplan {Jahr}“ und Hilfelink `#soll-ist`; `BUDGET_HELP` aus `@/lib/help`.
- `web/finanzen/src/lib/help.ts` (neu): `BUDGET_HELP`, damit die Übersicht die Planseite nicht mehr importiert; `pages/budget.tsx` nutzt die Konstante (`HELP` nicht mehr exportiert).
- `web/finanzen/src/locales/{de,en}.json`: `overview.plan.more|less.{in,out,surplus}`, `latest`, `noneWhy`, neuer `yearly`, `head` mit Punkt.
- `web/finanzen/src/budget-compare.test.tsx`: Reihenfolge Jahressoll/Kopf+Fassung, Wörter je Richtung (Einnahmen, gleich, Überschuss), `aria-labelledby` der Listen, Hinweis ohne Plan mit Grund/Link/Hilfe, neuer Fall −1.234.567,89 € mit langem Kategorienamen (nowrap-Beträge, `break-words`, `min-w-0`, „0,00 €, nicht geplant“ ohne Lücke), alle 7 Wörter verschieden, de ≠ en.
- `modules/finanzen/internal/store/budgetcompare_test.go`: Kategorie „Kassendifferenz“ mit IN- und OUT-Position im Bereich VV plus Ausgabe 15,00 € → eine Zeile mit beiden Richtungen und Werten; Bereichs- und Gesamtsummen angepasst.
- `docs/hilfe/{de,en}/finanzen-haushalt.md` (#soll-ist): zuletzt beschlossene Fassung, Nachtrag, „Entwürfe und frühere Fassungen zählen nicht“, Wörter je Richtung, Jahressoll-Folge, Überschuss (auch negativ) erklärt, „Tageslosungen“ → „gezählte Tageseinnahmen einer Barkasse (etwa der Theke)“, Hinweis ohne Plan mit Grund.
- `docs/finanzen-verfahren.md` Abschnitt 14: Wörter je Richtung, Fassungs- und Grund-Hinweis.

Prüfungen (Verzeichnis `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-iii-soll-ist-d8e0`, Stand = Commit 0badcd66):
- `./scripts/check` – grün: „# pass 78 / # fail 0 / # skipped 0“, „✓ all checks passed“; finanzen-Web „Test Files 31 passed (31)“, „Tests 884 passed (884)“.
- `./scripts/browsercheck --module finanzen` – grün, Exit 0: „Summe 76/76 grün“, „Tests: 167 bestanden“, Abläufe und Vorjahr grün (Bericht `.cache/browsercheck/20261129T100125Z`). Ein Zwischenlauf hatte den neuen Textlink „Zum Haushaltsplan“ im Hinweis ohne Plan als zu kleines Ziel (axe target-size, < 48 px) gemeldet; jetzt ist er ein Outline-Button.

Review-Punkte:
- UX 1 (mittel): behoben – „mehr/weniger eingenommen als geplant“, „mehr/weniger ausgegeben als geplant“, „Überschuss höher/niedriger als geplant“, „wie geplant“ (en: received/spent/surplus higher/lower); Vorzeichen bleibt, keine Farbe, keine Prozente.
- UX 2 (mittel): behoben – Satz „Verglichen wird die zuletzt beschlossene Fassung; ein Nachtrag ersetzt die frühere.“ hinter dem Kopf; Hilfe „Entwürfe und frühere Fassungen zählen nicht“.
- UX 3 (mittel): behoben – „Erst nach dem Beschluss wird mit dem Plan verglichen; ein Entwurf zählt noch nicht.“, eigene Karte (abgesetzt vom Übertrag-Satz), Button zum Plan, Hilfelink. Linktext bleibt „Zum Haushaltsplan {Jahr}“ (neutral, wie vom Review als Alternative genannt), weil nicht jeder Leser beschließen darf.
- UX 4 (niedrig): behoben – Jahressoll-Satz kürzer, als erster Satz, mit Folge „Mitten im Jahr liegt das Ist deshalb meist unter dem Soll.“
- UX 5 (niedrig): behoben – „Soll gilt für das ganze Jahr, Ist ist gebucht bis {Tag}.“
- UX 6 (niedrig): mit UX 1 behoben, in der Hilfe als Beispiel erklärt.
- UX 7 (niedrig): behoben – Überschuss und negativer Fall in der Hilfe erklärt.
- UX 8 (niedrig): behoben – „Tageslosung“ in der Hilfe ersetzt; Nachtrag-Hinweis ergänzt.
- UI 1: behoben (`dl aria-labelledby`, Test).
- UI 2 und 4: behoben (Beträge nowrap, kein Zwischenraum vor dem Komma; vitest mit −1.234.567,89 € und langem Namen). jsdom hat kein Layout, darum prüft der vitest die Klassen (nowrap, `break-words`, `min-w-0`); den echten Überlauf bei 360 px prüft weiter die E2E in `haushalt.spec.ts` (scrollWidth − clientWidth = 0). Den großen Betrag dort mit echten Buchungen einzubauen hätte den gemeinsamen E2E-Datenbestand verändert, darum nicht übernommen.
- UI 3 (optional, leere Bereiche als ein Satz): nicht übernommen – das hätte die Darstellung verändert, und die Summen von Bereichen ohne Bewegung sind für Prüfer eine Aussage („0 geplant, 0 gebucht“); bleibt als mögliche Folge.
- Code 1: behoben (Store-Test mit IN und OUT einer Kategorie und Werten).
- Code 2: behoben (`lib/help.ts`).
- Code 3 (optional, Planposition und Ist in verschiedenen Bereichen): nicht übernommen, ist optional; das Verhalten (zwei Zeilen) folgt direkt aus dem Schlüssel Bereich+Kategorie.

Hinweise für Reviewer:
- Keine Änderung an Rechenlogik, Routen, Rechten oder Server-Ausgaben; `report`, `overview.html`, `overview.csv` unberührt (nur Test-Fixture und Oberfläche/Doku geändert).
- `diffText` hat jetzt die Signatur `(cents, kind, lang, t)`.
- `NotPlanned` sucht den Betrag im übersetzten Text; findet es ihn nicht (andere Übersetzung), zeigt es den Text unverändert.
