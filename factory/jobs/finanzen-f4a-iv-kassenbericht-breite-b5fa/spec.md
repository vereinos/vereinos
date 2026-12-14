# Finanzen F4a-iv: Druckseiten der Kasse bei 360 px ohne Überlauf

## Ziel
Wer den Kassenbericht am Handy öffnet (z. B. Kassenwart vor der Versammlung), bekommt eine Seite, die 534–580 px breit ist: In „Bestände der Konten“ brechen Konto und Art Buchstabe für Buchstabe um, die rechten Spalten liegen außerhalb des Fensters. Danach passen Kassenbericht, Jahresübersicht und Zählbericht bei 360 px auf die Bildschirmbreite. Breite Tabellen scrollen in einem eigenen Rahmen mit Hinweis. Der A4-Druck bleibt gleich.

## Umfang
Setzt auf K-S2 auf (Vereinsname über der Überschrift, finanzen 2026.11.32). Der Builder startet erst, wenn K-S2 auf main ist. Version danach **2026.11.33** (`module.json`, `README.md`, `docs/finanzen-verfahren.md` mit Änderungszeile). Berührungspunkte mit K-S2: Kopf der Vorlagen in `report.go`, `overview.go`, `day.go` und `audit.go`, `report.css` (CSP-Hash) und alle Golden-Dateien in `printout/testdata/`. Golden-Dateien deshalb erst auf dem neuen main mit `-update` erzeugen und den Diff prüfen.

**Ursache je Seite** (der Builder misst nach und schreibt die Werte in build.md):
- Kassenbericht, „Bestände der Konten“ (6 Spalten): Vier `.num`-Spalten haben `white-space: nowrap`. Das gilt auch für die Köpfe, z. B. „Anfangsbestand 1.1.“ in einer Zeile. Zusammen sind sie schon breiter als 328 px Inhaltsbreite. Die Tabelle schiebt den Rest auf Konto und Art. Deren kleinste Breite ist wegen `overflow-wrap: anywhere` (globale th/td-Regel) nur ein Buchstabe, deshalb brechen sie Buchstabe für Buchstabe um, und die Tabelle läuft trotzdem über. Mit Vorjahr gilt dasselbe für „nach Bereichen“: 4 Beträge, die Köpfe „Einnahmen <Jahr>“ stehen in einer Zeile.
- Jahresübersicht: dieselbe Mechanik in „nach Bereichen“, „Kostenstellen“ (je 3 Beträge) und „Ampeln“ (8 Spalten, davon 3 Beträge). Gemessen 360 px nur, weil die Textspalten buchstabenweise brechen. Bei längeren Beträgen oder Namen läuft die Seite über.
- Zählbericht: Die Tabellen haben höchstens einen Betrag und lange Zeilenköpfe. Gemessen 360 px, keine Änderung, nur Prüfung.
- Warum nicht die globale th-Regel ändern: F4c-iv hat gemessen, dass Kassenbericht und Jahresübersicht dadurch breiter werden (580 → 654 px, 360 → 667 px).

**Korrektur: horizontales Scrollen nur der Tabelle.** Wir nehmen keine gestapelte Darstellung. Gründe: Der Kassenbericht vergleicht Spalten (Jahr/Vorjahr, Anfang/Zugang/Abgang/Ende), und gestapelt geht diese Ausrichtung verloren. Außerdem bräuchte Stapeln Beschriftungen je Zelle und eine zweite Darstellung, die vom Druck getrennt bleiben muss. Ohne Skript (CSP) geht das nur mit doppelten Texten.
- Vorlagen: Diese Tabellen liegen in `<div class="wide" role="region" tabindex="0" aria-label="<Text der h2>">…</div>`:
  - Kassenbericht: „Bestände der Konten“ und „Einnahmen und Ausgaben nach Bereichen“
  - Jahresübersicht: „nach Bereichen“, „Kostenstellen“ und „Ampeln“

  Direkt davor steht `<p class="wide-hint">Breite Tabelle: zum Weiterlesen seitlich wischen.</p>`. Die übrigen Tabellen bleiben, wie sie sind: Gesamt, Übertrag und Zählbericht.
- `report.css`: `.wide-hint { display: none; }`. Alle anderen neuen Regeln stehen in **einem** Block `@media screen { … }`:
  - `.wide { overflow-x: auto; }`
  - `.wide th, .wide td { overflow-wrap: normal; }`: Textspalten brechen nur an Wortgrenzen. Ist die Tabelle zu breit, scrollt der Rahmen.
  - `.wide th.num { white-space: normal; }`: Köpfe brechen an Wortgrenzen, z. B. „Anfangsbestand / 1.1.“. Beträge in `td.num` bleiben in einer Zeile.
  - `@media screen and (max-width: 40rem) { .wide-hint { display: block; font-size: 0.85rem; color: GrayText; } }` (verschachtelt oder als eigener Block)

  Bestehende Regeln und `@media print { … }` bleiben unverändert. Keine `style`-Attribute, kein Skript. Der CSP-Hash ergibt sich weiter aus `report.css`.
- Go-Test `TestPrintoutNarrow` in `printout/` nach dem Muster von `TestAuditNarrow`:
  - Die neuen Regeln stehen in `report.css`.
  - Der Block `@media print { … }` ist wörtlich gleich dem bisherigen (Konstante im Test).
  - Außerhalb von `@media screen` kommt nur `.wide-hint { display: none; }` neu hinzu.
  - Kassenbericht und Jahresübersicht haben genau die genannten Tabellen in `.wide` mit Hinweis davor, mit und ohne Vorjahr. Zählbericht und Prüfbericht enthalten kein `class="wide"`.
- e2e (Durchgang Vorjahr):
  - `web/e2e/src/printout.ts` bekommt einen Helfer `printWidth(win)`. Er liefert `scrollWidth`/`clientWidth` des Dokuments und je `.wide`-Rahmen dessen Scrollbreite, die Sichtbarkeit des Hinweises und ob die letzte Spalte nach `scrollLeft = scrollWidth` im Fenster liegt.
  - In `uebertrag.spec.ts` wird „Kassenbericht Y-1 ohne Überlauf“ hart: `knownBug`-Zeile und unbenutzten Import entfernen. Neu kommen „Jahresübersicht Y-1 ohne Überlauf“ (Knopf `overview.print`) und „Zählbericht ohne Überlauf“ (Seite „Kasse zählen“ der Kasse aus dem Setup, Knopf `count.printAgain`) dazu, mit `printWindow` und Screenshot je Projekt.
  - `known.ts` bleibt unverändert im Repo.
- Doku: `docs/browserpruefung.md` (der Durchgang Vorjahr hat keinen bekannten Fehler mehr, die neuen Tests stehen in der Tabelle).

## Nicht im Umfang
Keine Migration, keine Routen, keine API-Änderung. Prüfbericht/Entwurf (`audit.go`, `.facts`) bleiben unverändert. Die globale th/td-Regel bleibt, ebenso die Oberfläche der Seiten in `web/finanzen` und der Inhalt der Berichte.

## Akzeptanzkriterien
1. `./scripts/browsercheck --module finanzen` endet mit Exit 0. Im Durchgang Vorjahr ist „Kassenbericht Y-1 ohne Überlauf“ ohne `knownBug` in allen 4 Projekten grün: `scrollWidth ≤ clientWidth`. Die Ausgabe und beide `report.json` nennen keine bekannten Fehler.
2. „Jahresübersicht Y-1 ohne Überlauf“ und „Zählbericht ohne Überlauf“ prüfen dasselbe und sind in allen 4 Projekten grün. Konsole, CSP und axe ohne Befund, auch `scrollable-region-focusable`.
3. Bei 360 px gilt in jedem `.wide`-Rahmen: Läuft er über, ist der Hinweis sichtbar. Nach dem Scrollen liegt die letzte Spalte vollständig im Fenster. Die Konto-Zelle der ersten Zeile von „Bestände der Konten“ ist höchstens zwei Zeilen hoch, bricht also nicht buchstabenweise. Jede Zelle `td.num` ist einzeilig. Am Desktop ist kein Hinweis sichtbar und kein Rahmen läuft über.
4. A4 bleibt gleich:
   - `TestPrintoutNarrow` ist grün (Print-Block wörtlich gleich, neue Regeln nur in `@media screen`).
   - Im Desktop-Projekt mit `emulateMedia({ media: 'print' })` ist der Hinweis unsichtbar und kein `.wide` hat `scrollWidth > clientWidth`.
   - Die Gegenprobe des Go-Tests mit dem alten `report.css` scheitert.
5. Golden-Dateien sind auf dem main nach K-S2 neu erzeugt. Der Diff enthält nur die Rahmen und Hinweise in `report_*.html` (Zählbericht- und Prüf-Golden unverändert). `./scripts/check` ist grün.
6. build.md enthält vorher/nachher-Messwerte (scrollWidth je Seite, 360 px und Desktop) und die Screenshot-Pfade (360 px hell/dunkel, Desktop) der drei Druckfenster. Version 2026.11.33 steht in `module.json`, `README.md` und `finanzen-verfahren.md`.

## Sicherheit & Datenschutz
Keine neuen Daten, keine neuen Rechte. Die CSP der Druckseiten bleibt `default-src 'none'; style-src <hash>`, der Hash wird neu errechnet und gilt auch für die Oberfläche (`webui.go`). Keine Inline-Styles, kein Skript. Die e2e-Prüfung „kein `sub-…` im Dokument“ bleibt.

## Bedienung
Kein Assistent. Die Druckseiten sind deutsche Dokumente vom Server (wie bisher ohne i18n), deshalb steht der Hinweissatz fest in der Vorlage. Der Rahmen ist per Tastatur fokussierbar und mit der Überschrift der Tabelle benannt.

## Vorbild
OpenJVerein und hitobito: Breite Berichtstabellen behalten am Bildschirm ihre Spalten und scrollen seitlich. Gedruckt wird unverändert.

## Später
- Den Hinweis nur zeigen, wenn der Rahmen wirklich überläuft. Das geht ohne Skript nicht sauber.
- Eine gemeinsame Druck-CSS für Kern und Module, falls K-S2 weitere Druckseiten bringt.
