## Runde 1
Status: FERTIG (mit einer Abweichung bei Zusatz A, siehe Hinweise)
Commits: c885f309 finanzen: log panic type and stack, print and help touch-ups
Geändert:
- `modules/finanzen/internal/coredir/coredir.go` – Panik im Rollenabruf loggt `type` (`%T`) und `stack` (`debug.Stack()`), nie den Wert; Kommentar nennt den Grund.
- `modules/finanzen/internal/coredir/coredir_test.go` – `TestRolesOfPanic`: Panikwert enthält `secret-holder`; Log hat `type=string`, `stack=` mit `refreshHolders`, nicht `secret-holder`; fail-closed wie bisher (AK 1).
- `web/finanzen/src/pages/closing.tsx` – `[data-print-club]` mit `font-semibold` (AK 2).
- `web/finanzen/src/closing.test.tsx` – prüft `font-semibold`; neuer Test: abgeschlossenes Jahr lädt `GET /api/years/2025/closing` genau einmal, auch nachdem `/api/me` da ist (AK 2, 4).
- `docs/hilfe/{de,en}/finanzen-abschluss.md` – Absatz „Drucken“/„Print“ wörtlich aus der Spec (AK 3).
- `web/finanzen/src/index.css` – nur der Kommentar umbrochen, längste Zeile jetzt 74 Zeichen wie die übrigen (AK 5).
- `modules/finanzen/internal/printout/{report.go,overview.go}` – neuer Hinweistext; `report.go`: Kopf- und Datenzellen der Spalte „Art“ in „Bestände der Konten“ mit Klasse `kind` (Zusatz A).
- `modules/finanzen/internal/printout/report.css` – in `@media screen`: `.wide { margin: 0.4rem 0 0.8rem; }`, `.wide > table { margin: 0; }`; in `@media screen and (max-width: 40rem)`: `.kind { display: none; }`. `@media print` byte-gleich (AK 8, Zusatz A).
- `modules/finanzen/internal/printout/narrow_test.go` – `wideHint` neu, Konstante `outsideScreen` (CSS ohne Print- und Screen-Blöcke, wörtlich) ersetzt die alte Prüfung; Screen-Block prüft die neuen Regeln und `.kind` im schmalen Block; neue Hilfsfunktion `kindColumn`: Kopf und jede Zeile der Konten tragen `kind`, sonst keine Zelle (AK 7, Zusatz A).
- `modules/finanzen/internal/printout/testdata/report_{audited,club,draft}.html` – neu erzeugt; Diff nur Hinweistext (je 2 Zeilen) und `class="kind"` an Kopf und Zellen der Kontentabelle (je 3 Zeilen). Die Goldens enthalten das CSS nicht, daher erscheinen die Screen-Regeln dort nicht (AK 9).
- `web/e2e/flows/finanzen/steps.ts` – `menu()` über `vos-nav[group="finanzen"]` und Rolle `navigation`, ohne Namen; Kommentar zum Fehlschlag in allen Abläufen (AK 10).
- `web/e2e/flows/finanzen/gruppe.spec.ts` – prüft „Finanzen“ ausdrücklich: genau eine Navigation mit diesem Namen, und `menu()` hat ihn als zugänglichen Namen.
- `web/e2e/flows/finanzen-vorjahr/uebertrag.spec.ts` – „Kassenbericht Y-1 ohne Überlauf“ misst die Kontentabelle (`accountsView`): Spalte Art am Handy 0 sichtbare Zellen, am Desktop und im Druck alle; Endbestand am Desktop vollständig im Bild; am Handy rückt der Endbestand gemessen nach links (Position mit und ohne Art).
- `docs/hilfe/{de,en}/finanzen.md` – Satz „Im Menü steht die Vereinskasse unter **Finanzen**.“ / „In the menu the club treasury is under **Finances**.“ im Einleitungsabsatz (Zusatz B).
- `docs/hilfe/{de,en}/finanzen-auswertung.md` – ein Satz: am Handy fehlt am Bildschirm die Spalte **Art**, der Ausdruck hat sie.
- `modules/finanzen/module.json`, `modules/finanzen/README.md`, `docs/finanzen-verfahren.md` – Version 2026.11.36, Zeile im Änderungsverzeichnis (AK 11).

Prüfungen:
- `./scripts/check` – grün: „✓ all checks passed“, `# skipped 0`.
- `./scripts/browsercheck --module finanzen` – grün (Exit 0): „Tests: 163 bestanden“, „Summe 72/72 grün“, Durchgänge: Abläufe grün (Exit 0), Vorjahr grün (Exit 0). Ordner `.cache/browsercheck/20261128T170126Z`.
- AK 7 ausprobiert: `.prior { color: GrayText; }` lokal in `.prior { color: #777; }` geändert → `TestPrintoutNarrow` rot; zurückgesetzt → grün.
- AK 6: `grep "seitlich wischen\."` in `modules/` und `web/` (ohne node_modules) findet nichts mehr.
- AK 8: Screenshot `vorjahr/screenshots/finanzen-vorjahr/uebertrag/mobile-hell/kassenbericht-y-1-ohne-uberlauf/02-…png`: der Rahmen schließt direkt unter der letzten Zeile ab, Abstand zum folgenden Absatz wie vorher (0,8rem).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung Zusatz A (Endbestand bei 360 px):** Wenn „Art“ ausgeblendet ist, liegt der Endbestand bei 360 px trotzdem **nicht** ganz im Bild. Gemessen: Der erste Durchgang mit der Prüfung „alle Endbestand-Zellen im Bild“ war am Handy rot (Endbestand, 80,00 €, 1.040,00 € außerhalb). Mit Beispieldaten der Golden-Tests ist die Tabelle ohne Art 509 px breit, der Rahmen 328 px. Ein Versuch mit kleinerer Schrift (0,85rem), weniger Zellabstand und Silbentrennung kam auf 430 px bei 336 px Rahmen. Das reicht also auch nicht, und ich habe es nicht übernommen. Ohne weitere Spalten (Zugänge/Abgänge) oder eine Kartenansicht passt der Endbestand nicht. Deshalb prüft der Test am Handy jetzt die Messung, die stimmt (der Endbestand rückt um die Breite von „Art“ nach links), statt still grün zu sein oder dauerhaft rot. Am Desktop prüft er „alle Endbestände im Bild“. Mit den Daten im Browsercheck fehlen nach dem Ausblenden etwa 70 px: Der Endbestand erscheint nach kurzem Wischen (Screenshot 02). Zu entscheiden: Kartenansicht je Konto oder weitere Spalten am Handy ausblenden (Folgezeile).
- Die Hilfe sagt deshalb „damit der Endbestand näher rückt“ und nicht „ins Bild passt“.
- `display: none` nimmt Kopf und Zellen gemeinsam aus dem Barrierefreiheitsbaum. Die Spalten des Screenreaders bleiben also stimmig. Die Zeile „Keine Konten.“ behält `colspan="6"`, das ist unschädlich.
- `.wide { margin … }` steht wörtlich wie in der Spec als eigene Regel neben dem bestehenden `.wide { overflow-x … }`.

## Runde 2
Status: FERTIG
Commits: 1f57771c Clarify narrow-screen cash report help and move menu hint
Geändert:
- `docs/hilfe/de/finanzen-auswertung.md`, `docs/hilfe/en/finanzen-auswertung.md` – Satz zur Spalte „Art“ neu: „schmale Bildschirme“ statt Handy, Bedeutung der Spalte, ehrlicher Hinweis aufs seitliche Scrollen/Wischen.
- `docs/hilfe/de/finanzen.md`, `docs/hilfe/en/finanzen.md` – Menü-Satz wörtlich unverändert ans Ende des Einleitungsabsatzes verschoben.

Neuer Wortlaut:
- de: „Auf schmalen Bildschirmen lässt der Kassenbericht die Spalte **Art** (Bankkonto oder Kasse) weg, damit mehr Platz bleibt; den Endbestand siehst du trotzdem erst, wenn du die Tabelle seitlich scrollst oder wischst. Auf dem Ausdruck steht die Spalte.“
- en: „On narrow screens the cash report leaves out the column **Art** (bank account or cash box) to save space; you still see the closing balance only when you scroll or swipe the table sideways. The printout has the column.“

Prüfungen: ./scripts/check – grün („✓ all checks passed“, `# skipped 0`). Browserprüfung nicht erneut (kein Code geändert; läuft im Merge-Ablauf).

Review-Punkte:
- UX 1 (mittel, Wisch-Hinweis und Bedeutung von „Art“): behoben, siehe Wortlaut.
- UX 2 (niedrig, Platzierung Menü-Satz): behoben, Satz steht jetzt am Ende des Einleitungsabsatzes (de/en), Wortlaut unverändert.
- UX 3, UX 4 (niedrig): kein Handlungsbedarf laut Review.
- Code 1 (niedrig, „schmale Bildschirme“, Spaltenname im Englischen): behoben. Die Druckseite ist nur deutsch (`<html lang="de">`, Kopf `<th … class="kind">Art</th>`), deshalb heißt die Spalte auch in der englischen Hilfe **Art**; die Klammer erklärt sie mit den Werten der Druckseite (Bankkonto/Kasse → bank account or cash box).
- Code 2 (Folgezeile Endbestand bei 360 px), Code 3: unverändert, Entscheidung beim Maintainer bzw. kein Handlungsbedarf.

Hinweise für Reviewer: Version bleibt 2026.11.36; nur Hilfe-Texte geändert.
