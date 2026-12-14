## Runde 1
Status: FERTIG
Commits: aeb16665 finanzen: Soll und Ist in cash report, printout and soll-ist.csv
Geändert:
- `modules/finanzen/internal/store/budgetcompare.go`, `store/overview.go`: interne Felder `BudgetComparison.AdoptedAt` und `OverviewAudit.CreatedAt` (beide `json:"-"`) für den Satz „nach der Kassenprüfung“; keine Migration, JSON byte-gleich.
- `printout/budget.go` (neu): Abschnitt „Soll und Ist {Jahr}“ aus `Overview.Budget` (Kopf, Sätze, Zeilen je Kategorie und Richtung, Summen, „Gesamt“; Vorzeichen/Wort wie `overview.plan.*`); Templates für Bericht und Druck-Übersicht.
- `printout/report.go`, `printout/overview.go`: Abschnitt nach „Gesamt“ bzw. nach „Einnahmen und Ausgaben nach Bereichen“ über `{{with .Plan}}`, ohne Plan kein Byte mehr.
- `printout/budgetcsv.go` (neu): `BudgetCSV`, `BudgetCSVName`, `ErrNoBudget`; Format wie `overview.csv`.
- `printout/report.css`: nur neuer Block `@media screen and (max-width: 37.5rem)` am Dateiende (ohne abschließenden Zeilenumbruch, damit `outsideScreen` byte-gleich bleibt).
- `api/overview.go`, `api/server.go`: Route `GET /api/years/{year}/soll-ist.csv` (`RightRead`, Teilkasse `partialDeny` per Vorgabe), 404 `not_found` ohne Plan; gemeinsames `writeCSV`.
- Tests: `printout/budget_test.go` (Golden `testdata/report_budget.html`, Prüfvermerk-Varianten, Byte-Gleichheit ohne Plan, Druck-Übersicht, `stack`/`data-label`, CSV inkl. `'=SUM(A1)`, `diffText`), `wording_test.go` (`TestPlanWording`), `narrow_test.go` (neuer Block nur dort, `printBlock`/`outsideScreen` unverändert), `api/sollist_test.go` (Route, Rechte 403/200, 404 auch mit Entwurf, Header, keine Fundstelle/sub, CSV centgenau gegen `budget`, Prüfwerte vor/nach Abruf und Nachtrag, kein Prüfprotokoll-Eintrag, JSON-Schlüssel von `audit`/`budget`); angepasst: `budgetcompare_test.go` (Bericht/Druck unterscheiden sich nur im Abschnitt, `overview.csv` byte-gleich), `budgets_test.go` (Bericht aus Snapshot genommen, zeigt jetzt Version 2), `store/audits_test.go` (neues Feld).
- Oberfläche: `web/finanzen/src/pages/overview.tsx` (Aktion „Soll und Ist als CSV“ nur mit `budget`), `lib/api.ts` (`budgetCSV`), `locales/{de,en}.json` (`overview.budgetCsv`, `overview.budgetCsvHint`), `test/fake-server.ts`, `overview.test.tsx` (fehlt ohne Plan, Aufruf, Dateiname, de/en).
- E2E: `web/e2e/src/printout.ts` (`planView`), `flows/finanzen/haushalt.spec.ts` (Bericht und Arbeitsstand mit Plan: 360 px gestapelt ohne Überlauf, Desktop und Druck 4 Spalten, hell/schwarz, axe).
- Doku: `docs/finanzen-verfahren.md` (Abschnitte 10, 14, Änderungsverzeichnis), `docs/hilfe/{de,en}/finanzen-haushalt.md#soll-ist`, `finanzen-auswertung.md#bericht`, `modules/finanzen/README.md`; `module.json` 2026.11.40.

Prüfungen:
- Verzeichnis `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-iii-b-kassenbericht-e23e`, vorher `cd web && pnpm install --frozen-lockfile`.
- `./scripts/check` – grün („✓ all checks passed“, „# skipped 0“; finanzen vitest „Tests 885 passed (885)“), auf dem Stand von Commit aeb16665.
- `./scripts/browsercheck --module finanzen` – grün (Exit 0, „Summe 76/76 grün“, „Tests: 167 bestanden“, Bericht `.cache/browsercheck/20261129T122808Z`), Stand aeb16665. Ein erster Lauf war rot, weil die Messung den nur visuell versteckten `thead` als sichtbar zählte; die Messung misst jetzt den Kasten des `thead`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Maintainer-Entscheidungen umgesetzt: Prüfpunkt 1 B (Satz „Das Soll ist nicht Gegenstand der Kassenprüfung.“ immer; „Version {n} wurde nach der Kassenprüfung beschlossen.“ nur bei `adopted_at > audits.created_at`, beides Zeitstempel aus `formatTime`, daher als Strings vergleichbar; gleicher Zeitpunkt zählt nicht als „nach“), Prüfpunkt 2 A (ohne Plan kein Abschnitt, byte-gleich). Der Abschnitt steht auch im Entwurf. Die Druck-Übersicht zeigt dieselben Kopfsätze.
- `report.css` endet absichtlich ohne Zeilenumbruch: Jeder `@media`-Block bringt sonst ein `\n` in den Rest, den `outsideScreen` byte-genau vergleicht. Kommentar dazu in `narrow_test.go` (in CSS nicht möglich, weil `html/template` CSS-Kommentare entfernt und damit der Style-Hash nicht mehr passt).
- „+“ wird über `DiffPlus` im Template geschrieben, weil `html/template` ein „+“ in Werten als `&#43;` escapt.
- Eine kleine eigene Rechnung gibt es nur in der CSV: Soll/Ist/Abweichung des **Überschusses je Kategorie** (Einnahmen − Ausgaben, mit Überlaufprüfung), weil die verlangte Spalte im `Budget` je Kategorie nicht existiert; alle übrigen Zahlen kommen unverändert aus `Budget`. Bei Einnahmen und Ausgaben ohne Plan lautet der Hinweis „Einnahmen nicht geplant, Ausgaben nicht geplant“.
- CSV-Zeile `Haushaltsplan`: Name „Version n, beschlossen am TT.MM.JJJJ (Gremium)“ – das Gremium ist ergänzt, die Spec ließ das mit „…“ offen.
- Erste Spalte der Tabelle „Gesamt“ im Bericht heißt „Summe“ (Spec nennt keinen Kopf). Ein leerer Bereich zeigt den Satz als `<p>` vor der Tabelle (die Tabelle hat dann nur die drei Summenzeilen), damit jede Zelle ein sinnvolles `data-label` hat. Unter 37,5rem steht die erste Zelle fett ohne Präfix, die übrigen als „Soll: …“.
- Im Druck haben die vier Tabellen je Bereich unterschiedliche Spaltenbreiten (automatisches Tabellenlayout); eine feste Breite hätte neue Regeln außerhalb des 37,5rem-Blocks gebraucht.
- Nicht angefasst, aber veraltet (eigener Kleinkram-Job): `docs/hilfe/{de,en}/finanzen-auswertung.md#bericht` und `modules/finanzen/README.md` sagen noch, der Kassenbericht trage „immer“ den Vermerk „Entwurf“, obwohl er seit F4b den Prüfvermerk zeigt.

## Runde 2
Status: FERTIG
Commits: 47d2d766 finanzen: audited report label, CSV diff direction, review fixes
Geändert:
- `docs/hilfe/{de,en}/finanzen-auswertung.md#bericht`, `modules/finanzen/README.md` (Route `report`, Seite `/overview`): „immer Entwurf“ ersetzt – Entwurf bis zum Prüfvermerk, danach Prüfvermerk mit Tag und Ergebnis; Prüfvermerk gilt für das Ist, das Soll ist nicht Gegenstand der Prüfung.
- `web/finanzen/src/pages/overview.tsx`, `types.ts`, `locales/{de,en}.json`: Schaltfläche „Kassenbericht (Entwurf)“ war für geprüfte Jahre nachweislich falsch (Bericht zeigt dann den Prüfvermerk, Hinweis sagte „weil der Prüfvermerk noch fehlt“). Mit `overview.audit` (Feld gab es schon im JSON, nur nicht im TS-Typ) heißt sie „Kassenbericht“/„Cash report“ mit Hinweis „Für die Mitgliederversammlung, mit dem Prüfvermerk der Kassenprüfung.“; ohne Vermerk unverändert. Test in `overview.test.tsx` (de + en, Abruf).
- `printout/budgetcsv.go`: Köpfe „Abweichung Einnahmen/Ausgaben/Überschuss (Ist − Soll)“; Test, README, Verfahrensdoku und Hilfe de/en nachgezogen.
- `printout/budget.go`: leerer Bereich nur mit „Keine Planposition und keine Buchung.“, ohne Tabelle aus Nullen (Summen 0, „Gesamt“ unverändert); Druck-Übersicht mit Satz „Die Posten je Kategorie stehen im Kassenbericht.“; Golden `testdata/report_budget.html` erneuert (nur die zwei Nulltabellen fallen weg), Tests angepasst; Doku Abschnitt 14 und Hilfe ergänzt.
- `printout/narrow_test.go`: eigene Meldung, wenn `report.css` nicht mit dem Block endet bzw. ein Zeilenende angehängt wurde.
- `web/e2e/flows/finanzen/haushalt.spec.ts`: bei 360 px zusätzlich ein Foto des Kassenberichts mit dem Abschnitt „Soll und Ist“ oben (Überschrift per `scrollIntoView({block:'start'})`), hell und dunkel (`…/mobile-hell/haushaltsplan/09-kassenbericht-mit-soll-und-ist-abschnitt-soll-un.png`, `…/mobile-dunkel/haushaltsplan/08-…`).

Unverändert: Rechenlogik, Rechte, Prüfwerte, `report.css`, alle übrigen Golden-Dateien (`git diff main...HEAD --stat -- modules/finanzen/internal/printout/testdata` zeigt nur `report_budget.html`), Bericht/Druck ohne Plan, `overview.csv`, Übersichts-JSON.

Prüfungen (Verzeichnis `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-iii-b-kassenbericht-e23e`, Stand vor dem Commit 47d2d766 = Commit-Inhalt):
- `./scripts/check` – grün („# skipped 0“, „✓ all checks passed“; finanzen vitest „Tests 886 passed (886)“).
- `./scripts/browsercheck --module finanzen` – grün (Exit 0, „Summe 76/76 grün“, „Tests: 167 bestanden“, Vorjahr grün, Ordner `.cache/browsercheck/20261129T134429Z`).

Review-Punkte:
- UX 1 (mittel, Hilfe „immer Entwurf“): behoben, inkl. Beschriftung/Hinweis der Schaltfläche (s. o.).
- UX 8 (mittel, CSV-Richtung): behoben.
- UX 5 (Nullzeilen leerer Bereich): behoben.
- UX 7 (Satz zu Einzelposten in der Druck-Übersicht): behoben.
- Code 1 (Meldung Zeilenende): behoben.
- Code 3 (= UX 1): behoben.
- UI 1 („0,00 € , nicht geplant“ mit Leerraum): begründet nicht übernommen. Das Markup hat keinen Leerraum (`<span class="num">0,00 €</span>, nicht geplant`). Im Playwright-Image gegengeprüft: auch reiner Text „0,00 €, nicht geplant“ ohne Span und ohne `tabular-nums` zeigt dieselbe Lücke – sie kommt von der Laufweite des €-Zeichens der Ersatzschrift im Container (dieselbe Lücke steht auch bei „0,00 €  (fehlt)“ in „Bestände der Konten“). Golden daher in diesem Punkt unverändert.
- UI 2 (`<caption>` je Tabelle): nicht übernommen – visuell verstecken ginge nur mit CSS außerhalb des 37,5rem-Blocks (am Desktop/Druck wäre sie sichtbar); jede Tabelle folgt direkt ihrer `<h3>`.
- UX 4 („Gesamt“ zweimal): nicht übernommen – „Gesamt“ ist das Wort der Oberfläche (`TestPlanWording`, `overview.plan.total`) und der Spec („Tabelle „Gesamt““); h2 und h3 liegen in verschiedenen Ebenen.
- UX 2, UX 3 (Wortlaut der Prüfsätze): Maintainer-Entscheidung Prüfpunkt 1 B, nicht geändert.
- Code 2 (Spaltenbreiten im Druck): bleibt, braucht Regeln außerhalb des erlaubten Blocks.
- UX 12 (Hilfe-Absatz gliedern): optional, nicht umgesetzt.

Hinweise für Reviewer:
- Die Schaltfläche wechselt nur, wenn die geladene Übersicht zum gewählten Jahr gehört (`overview.data.year === year`), sonst bleibt „(Entwurf)“ – kein falscher Prüfvermerk während des Jahreswechsels.
- E2E-Abläufe klicken `overview.report` nur in ungeprüften Jahren; daher unverändert grün.
