## Runde 1
Status: FERTIG
Commits: 2ac72aff finanzen: budget odds and ends from F5-i to F5-iv, steady export test
Geändert:
- `modules/finanzen/internal/api/entries_test.go` – `TestEntriesExportErase` prüft Schlüssel (`amount`, `amount_cents`) per `jsonHasKey` statt „4242“ im Body; Gegenprobe `doc_no` wird gefunden; „Spende“ bleibt als Textprüfung.
- `modules/finanzen/internal/store/budgets_test.go` – `TestBudgetReplace`: vier `ON CONFLICT DO NOTHING`-Fälle (budgets per ID und per Jahr/Version, budget_lines vorhandene und neue Position), jeweils mit Prüfung der Trigger-Meldung; `TestBudgetCopyFromPrevious`: 2028 (direkt in `fiscal_years`, weil `OpenYear` bei „heute 2026“ 2028 ablehnt) mit Quelle 2026 → `ErrBudgetChanged`, keine Zeile 2028; zwei Kommentare umbrochen.
- `modules/finanzen/internal/store/budgetcompare_test.go` – neuer `TestBudgetComparisonOtherArea` (Plan IDEELL, Ist ZB → zwei Zeilen mit Centwerten und Summe); überlange Kommentarzeile umbrochen (keine Kommentarzeile > 100 Zeichen mehr in beiden Dateien).
- `modules/finanzen/internal/printout/budget.go` – `aria-label` je Soll-Ist-Tabelle („Soll und Ist: <Bereich>“, „Soll und Ist: Gesamt“, Übersicht „Soll und Ist nach Bereichen“); E2 `planYearly`; E4 neue Konstante `planTotalHead = "Gesamt Soll und Ist"` für die h3 des Berichts. `planTotal` bleibt „Gesamt“, weil es auch die Zeilen der Druck-Übersicht („Gesamt – Einnahmen“) und die CSV (`budgetcsv.go`) benennt – beide sollten sich nicht ändern.
- `printout/budget_test.go`, `wording_test.go` – Erwartungen für aria-label, E2, E4; `TestPlanWording` bindet `overview.plan.total` an `planTotalHead`; `TestBudgetStack` verlangt Namen und verbietet `<caption>`.
- `printout/testdata/report_budget.html` – bewusst erneuert: nur drei `aria-label`, der E2-Satz und die h3 „Gesamt Soll und Ist“.
- `web/finanzen/src/pages/budget.tsx` – `Message` mit `focus` nach Aufstellen/Leer aufstellen/Übernehmen/Nachtrag (`Run` bekommt Optionen `{after, context, focus}`; das wirkungslose `useReturnFocus.remember` in `YearBudget` entfällt); `OfferPlaceholder` (zwei h-12-Blöcke, eine Textzeile, gleiche Abstände); `CopyOffer` gap-4 (16 px); Positionstabellen `table-fixed` mit `<colgroup>` (20 % / Rest / w-44 / w-64 Aktionen), im Druck `table-auto`/`w-auto`.
- `web/finanzen/src/pages/overview.tsx` – Bereich ohne Zeilen ohne `FigureSums`.
- `web/finanzen/src/index.css` – Kommentar zu den Selektoren, an denen die Druckregeln hängen.
- `web/finanzen/src/locales/{de,en}.json` – E1 `budget.copy.done`, E2 `overview.plan.yearly`, E4 `overview.plan.total`, E5 `error.code.restore_unconfirmed_budget` (ersetzt) und `budget.mayNot` (angehängt).
- `web/finanzen/src/budget.test.tsx` – Fokus-Fälle (Aufstellen, Leer aufstellen, Übernehmen, Nachtrag: `document.activeElement` ist `role=status` mit dem Text, tabindex -1), Ändern auf den Schlüssel einer anderen Zeile (Fehler am Feld, kein PUT), E1-Wortlaut.
- `web/finanzen/src/budget-compare.test.tsx` – Seitentest Defizit (Soll −100 €, Ist −50 € → „+50,00 € Überschuss höher als geplant“) und leere Bereiche ohne `[data-budget-sums]`.
- `web/e2e/flows/finanzen-vorjahr/haushalt.spec.ts` – Kategorie `probe_lang` (60 Zeichen, MAX_NAME) wird unter der Sperre `finanzen-vorjahr-budget` über die Kategorienseite angelegt (oder reaktiviert), falls die Y-3-Version sie nicht hat, mit 1.234.567,89 € geplant und nach dem Beschluss deaktiviert; neue Fotos „Soll und Ist mit langem Kategorienamen“, „Übersicht ohne beschlossenen Plan“, „Haushaltsplan aus dem Vorjahr: Meldung“ (Meldung fokussiert und im Bild), „Haushaltsplan mit deaktivierter Kategorie“; Abstand Zusammenfassung → „Leer aufstellen“ ≥ 16 px; Kommentar zur frischen Datenbank.
- `web/e2e/flows/finanzen/haushalt.spec.ts` – `budget.full` bricht mit „frischer Server nötig, 20 Versionen erreicht“ ab (am Anfang und vor dem zweiten Nachtrag); Desktop: Betragsspalten beider Tabellen ±1 px, beide Knöpfe einer Zeile nebeneinander.
- `docs/hilfe/{de,en}/finanzen-haushalt.md` – siehe Hinweise.
- `docs/finanzen-verfahren.md`, `docs/browserpruefung.md`, `modules/finanzen/README.md`, `module.json` – Wortlaut, neue Fotos, Version 2026.11.42.

Prüfungen:
- `./scripts/check` – grün („✓ all checks passed“, „# skipped 0“; finanzen-vitest 31 Dateien / 897 Tests).
- `go test -count=50 -run TestEntriesExportErase ./modules/finanzen/internal/api` – ok.
- `./scripts/browsercheck --module finanzen` – Exit 0, 80/80 grün (je Projekt 20/20), „Tests: 171 bestanden“, beide Durchgänge grün (Abläufe 104 s, Vorjahr 88 s), keine Befunde, Hinweise „axe ungeprüft 36“ wie bisher. Ordner `.cache/browsercheck/20261130T073332Z`.
- Fotos selbst angesehen (in `vorjahr/screenshots/finanzen-vorjahr/haushalt/<projekt>/haushaltsplan-aus-dem-vorjahr/`): Meldung nach Übernahme sichtbar mit Fokusrahmen; „deaktiviert“-Badge neben dem langen Namen bei 360 px, nichts läuft über; −1.234.567,89 € in einer Zeile neben dem umbrochenen Namen; Übersicht Y-2 mit „Für 2024 ist kein Haushaltsplan beschlossen.“. Desktop-Entwurf: Spalten bündig, „Ändern“/„Entfernen“ nebeneinander.

Golden-Dateien: geändert hat sich nur `modules/finanzen/internal/printout/testdata/report_budget.html` (3 × aria-label, E2-Satz, h3 E4). `report_draft.html`, `report_audited.html`, `report_club.html`, `audit_*.html`, `day_*.html` sind byte-gleich; `report.css` unberührt. Die „erwartete Übersicht“ (`TestOverviewPageBudget`) ändert sich nur um das aria-label und den E2-Satz (der Satz steht dort nicht in den Erwartungen).

Review-Punkte: – (Runde 1)

Entscheidungen umgesetzt: E1 (a), E2 (a), E3 (b, unverändert), E4 (a), E5 beide – de und en.

Hinweise für Reviewer:
- Hilfe: `TestContent` erlaubt höchstens 60 Zeilen je Seite, die Seite hatte genau 60. Damit die neue Gliederung passt, ohne die Grenze anzuheben oder Anker zu ändern: die Teilung in `#aufstellen` ist ein Absatz „Aus dem Vorjahr übernehmen“ mit zwei Unterpunkten („Deaktivierte Kategorien“, „Wenn die Übernahme nicht geht“); `#soll-ist` „Auf Papier und als Tabelle“ ist ein Absatz mit den gemeinsamen Aussagen und dann drei Punkten (Kassenbericht, Arbeitsstand, CSV). Zusätzlich drei Leerzeilen direkt vor Listen entfernt (gleiches HTML in goldmark) und in `#nachtrag` den Ein-Satz-Absatz an den vorigen gehängt. Inhalt unverändert, außer der Tabelle „Gesamt“ → „Gesamt Soll und Ist“ (Folge von E4).
- E5 `restore_unconfirmed_budget`: der vorgegebene Satz ersetzt den alten ganz (der Grund „Beschluss erst nach bestätigten Belegnummern“ steht nicht mehr darin); falls nur angehängt werden sollte, ist das eine Zeile.
- Spaltenbreiten: Aktionsspalte w-64, weil bei w-56 „Ändern“ und „Entfernen“ im Browser untereinander brachen (Foto des ersten Laufs); jetzt prüft der Desktop-Test das.
- Die E2E-Kategorie bleibt danach deaktiviert in der Vorjahr-Datenbank; andere Vorjahr-Abläufe zählen keine Kategorien.

## Runde 2
Status: FERTIG
Commits: abc00734 finanzen: stricter export amount check, budget table at 900 px
Geändert:
- `modules/finanzen/internal/api/entries_test.go` – `jsonHasKey`-Prüfung auf `amount`/`amount_cents` ersetzt durch den Walker `amountLeak`. Er lehnt jeden Schlüssel ab, der auf `_cents` endet oder `amount` enthält, und jeden JSON-Zahlenwert 4242. Er läuft jetzt auch auf dem Export nach `/vos/erase`. Neuer Tabellentest `TestAmountLeak`, u. a. `in_cents`, `out_cents`, `total_amount`, verschachtelte 4242 und eine UUID mit „4242“ (kein Treffer).
- `web/finanzen/src/pages/budget.tsx` – Spalten unter 1280 px schmaler: Schlüssel `w-28`, Betrag `w-40`, Aktionen `w-40` (Knöpfe brechen untereinander um, `flex-wrap` war schon da). Ab `xl` gelten wie bisher `w-1/5`, `w-44` und `w-64`. Die `print:`-Klassen sind unverändert.
- `web/e2e/flows/finanzen-vorjahr/haushalt.spec.ts` – Auf dem Desktop zusätzlich ein Schritt bei 900 px. Er prüft: Kategoriezelle ≥ 300 px, Kennzeichen „deaktiviert“ sichtbar, kein Element ragt aus seiner Zelle, kein Querscrollen. Danach entsteht das Foto „Haushaltsplan mit deaktivierter Kategorie bei 900 px“ (hell und dunkel).
Prüfungen:
- `./scripts/check`: grün („✓ all checks passed“, „# skipped 0“).
- `go test -count=50 -run 'TestEntriesExportErase|TestAmountLeak' ./modules/finanzen/internal/api`: grün.
- Gegenprobe: Mit vorübergehend `in_cents` in `store.EntryRef` war `TestEntriesExportErase` rot („export holds an amount at data.entries_booked.0.in_cents“, vor und nach erase). Danach habe ich den Zustand zurückgesetzt.
- `./scripts/browsercheck --module finanzen`: Exit 0. Abläufe 80/80 grün, Vorjahr 16/16 grün, 171 Tests bestanden. Ordner `.cache/browsercheck/20261130T074815Z`.
Review-Punkte:
- Security 1 (mittel): behoben, siehe oben.
- UI 1 (mittel): behoben. Angesehen habe ich das Foto `vorjahr/screenshots/finanzen-vorjahr/haushalt/desktop-hell/haushaltsplan-aus-dem-vorjahr/06-haushaltsplan-mit-deaktivierter-kategorie-bei-90.png`. Der 60-Zeichen-Name steht in zwei Zeilen, „deaktiviert“ inline dahinter, die Knöpfe untereinander, nichts läuft über. Die Kopfleiste mitten im Bild entsteht durch die Ganzseitenaufnahme.
- UI 2 (niedrig, Live-Region und Fokus): nicht geändert. Das ist das Muster aus `ledger.tsx` und gehört nicht zu Texten oder Doku.
- UI 3 (niedrig, Minuszeichen): nicht Teil des Diffs, nicht geändert.
- UI 4 (niedrig, Platzhalterhöhe): laut Review vertretbar, nichts zu tun.
- Code/UX niedrig: laut Review „nichts zu tun“.
- UX 2 (`#nachtrag` trennen): nicht übernommen. Beide Hilfedateien haben genau 60 Zeilen, eine Trennung braucht 2 Zeilen mehr. Dafür müsste ich an anderer Stelle Absätze zusammenlegen.
Hinweise für Reviewer: Das Foto bei 900 px liegt neben 05 (1280 px). Bei 1280 px ist das Layout unverändert, weil `xl` genau bei 1280 px greift.
