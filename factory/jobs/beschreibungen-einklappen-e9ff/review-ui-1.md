# UI-Review Runde 1
## Befunde
1. [niedrig] web/ui/src/components/expandable-text.tsx:~125 – Knopf hat nur `min-h-12`, keine Mindestbreite; bei kurzen Übersetzungen kann die Zielbreite unter 48 px fallen (derzeit "Mehr anzeigen"/"Show more" lang genug) → bei Gelegenheit `min-w-12` ergänzen.
2. [niedrig] web/app/src/components/right-sentence-list.tsx:~38 – Block-Modus verlässt sich darauf, dass Titel (20 px) + Abstand (4 px) + erstes Recht (20 px) in `2lh` (48 px) passen; `leading-6` am Container wird von den Typo-Klassen der Kinder überschrieben. Funktioniert (E2E belegt kein angeschnittenes Element), ist aber fragil bei Token-Änderung → Kommentar anpassen oder Höhe an Token koppeln.
3. [niedrig] expandable-text.tsx – Eingeklappter Inhalt bleibt per Tab erreichbar; Auf-Fokus-Aufklappen ist vorhanden (WCAG 2.4.11), dabei springt das Layout, was gewollt ist. Kein Handlungsbedarf.

## Geprüft
- Tokens: nur Material-3-Klassen (text-primary, text-label-large, outline-ring), keine festen Farben, keine Inline-Styles; Komponente liegt in web/ui, Labels über i18n (de/en vorhanden).
- Fokus: sichtbarer Ring wie summaryClass; Knopf per Tab, Enter und Leertaste bedienbar, `aria-expanded`/`aria-controls` korrekt; Klick im `<label>` löst die Checkbox nicht aus.
- Responsiv: Messung per ResizeObserver, Neumessung bei Breite/Drehen/Schrift; Knopf `min-h-12`, `min-w-0` am Container verhindert horizontales Scrollen; `line-clamp` und `wrap-anywhere` tragen lange Wörter (Finnisch) und CJK.
- Hell/Dunkel: ausschließlich Tokens (primary auf surface, on-surface-variant für Text), kein Sonderfall; Browsercheck laut build.md in beiden Themen grün.
- Barrierefreiheit: voller Text bleibt im DOM für Screenreader; Information nicht nur über Farbe (Beschriftung wechselt Mehr/Weniger). Warnungen/Status bewusst ausgenommen.
- Druck: Klemm-Klassen aufgehoben, Knopf `print:hidden`.
- PWA: keine Netzwerk-/Schriftabhängigkeit hinzugefügt.

Urteil: OK
