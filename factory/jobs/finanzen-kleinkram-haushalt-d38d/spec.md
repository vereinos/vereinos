# Finanzen Kleinkram Haushalt: Restpunkte aus F5-i bis F5-iv, wackliger Test
## Ziel
Aus den Reviews von F5-i bis F5-iv sind kleine Lücken beim Haushaltsplan offen geblieben. Dazu gehören fehlende Testfälle, der Fokus nach der Übernahme, springende Spalten, lange leere Bereiche in der Übersicht, Browserfotos von wichtigen Zuständen und ein Test, der zufällig scheitert. Der Job schließt diese Lücken, ohne Vertrag, Migration oder Rechte anzufassen. Bei Kassenwarten wirkt die Seite danach ruhiger, und `./scripts/check` scheitert nicht mehr zufällig.

## Umfang
Alle sechs Backlog-Zeilen „(job finanzen-kleinkram-haushalt-d38d)“ sind am Code (Stand 73518106) geprüft. Gestrichenes steht unter „Nicht in diesem Job“.
- **Test** `api/entries_test.go` `TestEntriesExportErase`: Die Suche nach „4242“ im ganzen Body kann eine UUID treffen. Neu: kein Schlüssel `amount` bzw. `amount_cents` im Export, außerdem kein „Spende“. Ein Betrag ohne Ziffern ist unmöglich, deshalb geht es über Felder.
- **Store-Tests** `store/budgets_test.go`:
  - `TestBudgetReplace` bekommt die Fälle `INSERT … ON CONFLICT DO NOTHING` auf `budgets` (ID und Jahr/Version einer beschlossenen Version) und auf `budget_lines`. Der Trigger `budgets_insert` bzw. `budget_lines_insert` lehnt ab, die Version bleibt unverändert.
  - `TestBudgetCopyFromPrevious` bekommt den Fall „Version eines anderen Jahres“: 2028 wird eröffnet, die Quelle ist die gültige Version von 2026 → `ErrBudgetChanged`.
- **Store-Test** `store/budgetcompare_test.go`:
  - neuer Fall „Plan in Bereich A, Ist derselben Kategorie in Bereich B“ → zwei Zeilen mit Werten
  - die zu lange Kommentarzeile (113 Zeichen, um Z. 30) umbrechen
- **Druck** `printout/budget.go`: Jede Soll-Ist-Tabelle bekommt ein `aria-label`, statt einer `<caption>`. Kassenbericht: „Soll und Ist: <Bereich>“ bzw. „Soll und Ist: Gesamt“. Druck-Übersicht: „Soll und Ist nach Bereichen“. Das folgt dem Muster „Einnahmen und Ausgaben: {{.Name}}“ in `report.go`. **Ausdrücklich gewollte Golden-Änderung:** `testdata/report_budget.html` und die erwartete Übersicht ändern sich nur um diese Attribute. Alle anderen Goldens bleiben byte-gleich, `report.css` bleibt unberührt.
- **Planseite** `web/finanzen/src/pages/budget.tsx`:
  - Fokus: Nach „Aufstellen“, „Leer aufstellen“, „Übernehmen“ und „Nachtrag anlegen“ geht der Fokus auf die Erfolgsmeldung. Dafür bekommt `Message` in `BudgetPage` `focus` (Muster `ledger.tsx`). Heute landet er auf `body`.
  - `CopyOffer`: zwischen Zusammenfassung und „Leer aufstellen“ mindestens 16 px Abstand
  - Der Lade-Platzhalter hat die Höhe des Angebots: zwei Knopf-Blöcke h-12 und eine Textzeile, damit es keinen Layoutsprung gibt.
  - Einnahmen- und Ausgabentabelle eines Bereichs bekommen `table-fixed` und ein gemeinsames `<colgroup>` mit festen Anteilen. Das gilt nur für die Bildschirmansicht der Seite, nicht für `report.css`.
  - In `web/finanzen/src/index.css` kommt ein Kommentar dazu, dass die Druckregeln an `data-print-budget`, `section[data-area] > dl` und `section[aria-labelledby='budget-total']` hängen.
- **Übersicht** `pages/overview.tsx`: Ein Bereich ohne Zeilen (`overview.plan.empty`) zeigt nur diesen Satz, ohne `FigureSums` mit neun Nullzeilen. Bereiche mit Zeilen und die Jahressumme bleiben, wie sie sind.
- **vitest**:
  - `budget.test.tsx`: Ändern einer Position auf den Schlüssel einer anderen Zeile zeigt den Fehler und sendet kein `PUT`. Dazu kommt der Fokus-Fall.
  - `budget-compare.test.tsx`: Seitentest mit Defizit (Soll- und Ist-Überschuss negativ) und leerem Bereich
- **E2E**:
  - `web/e2e/flows/finanzen-vorjahr/haushalt.spec.ts`:
    - Foto direkt nach „Übernehmen“, auf dem die Meldung sichtbar ist
    - vor der Übernahme `/overview?year=Y-2` ohne beschlossenen Plan (`data-budget-none`) mit Foto. In jedem Durchgang außer nach dem letzten hat Y-2 keinen beschlossenen Plan.
    - Eine Kategorie mit langem Namen (≥ 60 Zeichen) wird unter der vorhandenen Sperre einmal angelegt, falls sie fehlt. Sie bekommt in Y-3 eine Position über 1.234.567,89 € ohne Ist und wird nach dem Beschluss deaktiviert. Daraus folgen in Y-3 die Abweichung −1.234.567,89 € in der Übersicht und in Y-2 nach der Kopie das Kennzeichen „deaktiviert“, jeweils als Foto bei 360 px.
    - Kommentar, dass der Beschluss eine frische Datenbank voraussetzt
  - `finanzen/haushalt.spec.ts`: Erscheint `budget.full`, bricht der Test mit klarer Meldung ab („frischer Server nötig, 20 Versionen erreicht“). Dazu kommt ein Desktop-Test, dass die Spalten beider Tabellen eines Bereichs bündig sind.
- **Hilfe** `docs/hilfe/{de,en}/finanzen-haushalt.md`:
  - `#aufstellen`: Der lange Absatz zur Übernahme wird in Übernahme, deaktivierte Kategorien und Fehlerfälle geteilt.
  - `#soll-ist`: „Auf Papier und als Tabelle“ wird als Aufzählung gegliedert.
  - Beides nur Gliederung, keine neuen Aussagen
- **Entscheidungen** unten: Umgesetzt wird nur, was der Maintainer wählt. Ohne Antwort bleibt der Wortlaut unverändert.

## Nicht im Umfang
Stand-Schutz für `PUT …/lines` (eigener Job), Migration, neue Rechte, Vertragsänderungen und Änderungen an `report.css`.

## Nicht in diesem Job
- **Spaltenbreiten der Soll-Ist-Tabelle im Druck:** `table-layout: fixed` für `.stack` müsste außerhalb des 37,5rem-Blocks von `report.css` stehen und würde Goldens ändern. Backlog: „Finanzen Druck: gleiche Spaltenbreiten der Soll-Ist-Tabellen je Bereich (`table-layout: fixed` für `.stack`), sobald Regeln außerhalb des 37,5rem-Blocks erlaubt sind.“
- **Lücke vor dem Komma in „0,00 € , nicht geplant“ / `normal-nums`:** Am Code gibt es keine Ursache. In `NotPlanned` steht das Komma direkt hinter dem Span, ohne Leerraum. Im Druck steht `<span class="num">…</span>, nicht geplant`. `tabular-nums` betrifft nur Ziffern. Die Lücke kommt von der Ersatzschrift im Playwright-Image. Gestrichen.
- **Liste lädt je Version alle Positionen:** Die Übersicht nutzt die Liste nicht, sie holt `/overview`. Die Planseite braucht `in_cents`/`out_cents` der Liste, der Vertrag enthält `lines_sha256`. Höchstens 20 × 300 Zeilen sind vertretbar. Gestrichen.
- **UUID-Prüfung vor Jahresprüfung (400 statt 404):** Die Reihenfolge ist im Test bewusst festgelegt, das Review sagt „nichts zu tun“. Gestrichen.
- **„Wird unten angezeigt“ bricht um:** Die Zeile steht für sich, das Review sagt „nichts nötig“. Gestrichen.
- **Kassenbericht-Knopf nach Unterschrift in anderem Tab:** Die Übersicht lädt bei Fensterfokus neu (staleTime 10 s), der Bericht selbst ist immer aktuell. Gestrichen.
- **Seitenumbrüche im Druck der Planseite:** Sie lassen sich in Playwright nicht verlässlich prüfen. Der Job ergänzt nur den Kommentar.

## Akzeptanzkriterien
1. `go test -count=50 -run TestEntriesExportErase ./modules/finanzen/internal/api` ist grün. Der Test prüft Felder, nicht Ziffernfolgen im Body.
2. Ergänzte Store-Tests:
   - `TestBudgetReplace`: Jeder `ON CONFLICT DO NOTHING`-Fall endet mit Fehler, danach sind Status, `adopted_on` und `lines_sha256` unverändert.
   - `TestBudgetCopyFromPrevious`: Die Quelle 2026 für 2028 ergibt `ErrBudgetChanged`, und es entsteht keine Zeile in `budgets`.
3. `TestBudgetComparison` (oder ein neuer Fall) belegt mit Centwerten: Plan in IDEELL, Ist in ZB → zwei Zeilen mit je richtigem Soll, Ist und Abweichung. In `budgetcompare_test.go` hat keine Kommentarzeile mehr als 100 Zeichen.
4. Druck:
   - In `report_budget.html` haben alle `table.stack` des Abschnitts Soll und Ist ein `aria-label` nach Umfang.
   - `git diff` der Goldens zeigt nur diese Attribute.
   - `narrow_test.go` und alle anderen Goldens sind unverändert grün.
5. vitest: Nach „Leer aufstellen“, „Übernehmen“ und „Nachtrag anlegen“ ist `document.activeElement` die Erfolgsmeldung (`role=status`).
6. vitest: Ändern einer Position auf den Schlüssel einer anderen Zeile zeigt den Fehler am Feld, `PUT …/lines` wird nicht aufgerufen.
7. vitest Übersicht:
   - Bei einem Bereich ohne Zeilen ist `overview.plan.empty` sichtbar, und es gibt kein `[data-budget-sums="<Bereich>"]`.
   - Bei Defizit (Soll −100 €, Ist −50 €) steht „+50,00 € Überschuss höher als geplant“.
8. E2E Vorjahr: Es gibt neue Fotos „Haushaltsplan aus dem Vorjahr: Meldung“ (Meldung sichtbar), „Übersicht ohne beschlossenen Plan“, „Haushaltsplan mit deaktivierter Kategorie“ (Badge `data-inactive` sichtbar) und „Soll und Ist mit langem Kategorienamen“ (−1.234.567,89 € in einer Zeile). Das gilt in allen vier Ansichten (360 px/Desktop, hell/dunkel), `scrollWidth − clientWidth = 0`.
9. E2E Planseite:
   - Der Abstand von der Unterkante der Zusammenfassung bis zur Oberkante von „Leer aufstellen“ ist ≥ 16 px.
   - Desktop: Die linken Kanten der Betragsspalte in Einnahmen- und Ausgabentabelle eines Bereichs liegen ±1 px gleich.
10. E2E `finanzen/haushalt`: Sichtbares `budget.full` beendet den Test mit der Meldung zum frischen Server, statt mit Zeitüberschreitung.
11. Hilfe de/en: `#aufstellen` und `#soll-ist` sind wie beschrieben gegliedert, Anker und Links bleiben gleich. Beide Sprachen sagen inhaltlich dasselbe wie vorher.
12. Gewählte Entscheidungen E1–E5 sind in de und en umgesetzt, `TestUIWording` und `./scripts/check` sind grün, `./scripts/browsercheck` hat keine neuen Befunde.

## Sicherheit & Datenschutz
Es gibt keine neuen Daten, Rechte oder Endpunkte. Der geänderte Test prüft weiter, dass der Export keine Beträge oder Texte von Buchungen enthält. Die E2E-Kategorie ist ein Sachname, keine Personen.

## Bedienung
Alle Texte laufen über i18n (de + en). Für Farben gibt es nur Tokens. Die Fokusmeldung ist eine Live-Region, `tabIndex=-1` nur solange Text da ist.

## Entscheidungen für den Maintainer
- **E1 Erfolgsmeldung nach Übernahme** (`budget.copy.done`):
  - (a) „Version 1 aus dem Haushaltsplan {{prev}} übernommen – Beträge bitte prüfen.“ / en „…from the {{prev}} budget…“
  - (b) so lassen
  - **Empfehlung (a):** gleicher Begriff wie am Knopf
- **E2 „Ist ist gebucht bis“** (`overview.plan.yearly` und `planYearly`, ändert `report_budget.html`):
  - (a) „Soll gilt für das ganze Jahr, das Ist umfasst die Buchungen bis {{day}}. …“
  - (b) so lassen
  - **Empfehlung (a)**
- **E3 „Version {n} wurde nach der Kassenprüfung beschlossen.“**:
  - (a) Anhängen: „Die Buchungen (Ist) sind davon nicht berührt.“
  - (b) so lassen (Entscheidung vom 2026-11-29)
  - **Empfehlung (b)**, außer der Maintainer möchte die Folge nennen
- **E4 „Gesamt“ doppelt im Bericht** (h2 Jahr, h3 im Soll-Ist-Abschnitt; ändert Golden und `overview.plan.total`):
  - (a) h3 „Gesamt Soll und Ist“
  - (b) so lassen
  - **Empfehlung (a)**
- **E5 Hinweistexte:**
  - `error.code.restore_unconfirmed_budget`: „Bitte bestätige zuerst im Kassenbuch die Belegnummern nach der Wiederherstellung.“
  - `budget.mayNot`: Anhängen „Bitte wende dich an den Kassenwart.“
  - **Empfehlung:** beide übernehmen

## Später
- Zusammenfassung des Angebots: „davon {{n}} mit deaktivierter Kategorie“
- Prüfung der Seitenumbrüche beim Druck der Planseite
