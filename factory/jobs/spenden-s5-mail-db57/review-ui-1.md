# UI-Review Runde 1
Geprüft: Diff `web/`, `pages/mine.tsx`, Screenshots `.cache/browsercheck/20261126T133205Z` (Ablauf spenden/mine: mobil hell/dunkel, Desktop hell). Fehler 503 und leere Zustände nur im Code geprüft (gemeinsame Komponenten `ErrorView`/`Empty`), nicht als Screenshot vorhanden.

Positiv: nur Token-Klassen (`bg-surface-container-low`, `border-outline-variant`, `rounded-medium`, `text-title-*`), keine festen Farben, keine Inline-Styles; Karten statt Tabelle, bei 360 px nichts abgeschnitten, kein Seitenrollen; Beträge rechts, `tabular-nums`; gemeinsamer `Button` mit `min-h-12`; Zustand „gültig/widerrufen“ als Text, nicht nur Farbe; `aria-label` des Knopfs beginnt mit dem sichtbaren Text (WCAG 2.5.3); Überschriften über `aria-labelledby`; Hinweis als `role="note"`; hell und dunkel lesbar; Menülose Ansicht leitet auf `/mine` um.

## Befunde
1. [niedrig] web/spenden/src/pages/mine.tsx:82,84,129,131 – Der Betrag hat kein `whitespace-nowrap`; bei sehr langem Text oder großer Schrift kann `flex-wrap` den Betrag links in die zweite Zeile setzen, statt rechtsbündig zu bleiben → Betrag mit `whitespace-nowrap` und `ml-auto` versehen.
2. [niedrig] web/spenden/src/pages/mine.tsx:97 – Offline ist der Knopf nur deaktiviert, ohne Erklärung → kurzen Hinweistext („Abschrift braucht eine Verbindung“) bei `!online` anzeigen, oder prüfen, ob `useOnline` schon einen globalen Hinweis liefert.
3. [niedrig] web/spenden/src/pages/mine.tsx:86,133 – Metazeilen mit `gap-x-3`, aber ohne `gap-y`; bei Umbruch (Finnisch, lange Zustandstexte wie „widerrufen, ersetzt durch Nr. …“) kleben die Zeilen eng → `gap-y-1`; lange Texte mit `break-words` absichern.
4. [niedrig] web/spenden/src/pages/mine.tsx:93 – Knopf „Abschrift ansehen“ ist bei 360 px nur so breit wie sein Inhalt; Zielgröße ≥ 48 px Höhe erfüllt, Breite ok. Keine Änderung nötig, nur Hinweis: bei sehr langer Übersetzung bricht `whitespace-nowrap` des Buttons nicht um, bei 360 px prüfen (Finnisch) → ggf. `max-w-full`.
5. [niedrig] Desktop: Karten laufen über die volle Inhaltsbreite (~1120 px), Betrag und Text liegen weit auseinander → optional `max-w-3xl` für die Listen. Kein Fehler.

Keine Befunde der Stufen hoch oder mittel.
Urteil: OK
