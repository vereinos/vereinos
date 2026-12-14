# UI-Review Runde 1
## Befunde
1. [niedrig] web/app/src/components/desktop-only.tsx:126,146 – `type="button"` an beiden Knöpfen (Kurz- und Langform) ist korrekt und verhindert den ungewollten Form-Submit im Assistenten. Keine Änderung an Tokens, Größe, Fokus oder Texten; Komponenten werden weiter verwendet, keine festen Farben, keine Inline-Styles. → keine Aktion.
2. [niedrig] web/app/src/pages/admin-departments.tsx:80 – Reine Datenlogik (erst Rollenliste, dann scoped-Abfrage); keine sichtbare Änderung, kein Einfluss auf Layout, Theme, A11y oder Offline-Verhalten (Fehlerpfad bleibt erhalten). → keine Aktion.

Übrige Punkte (Responsiv, Hell/Dunkel, Barrierefreiheit, PWA, Sprachen): nicht berührt, keine neuen Texte, keine neuen Elemente. `aria-disabled` und Fokusverhalten der Knöpfe bleiben unverändert. Restliche Änderungen sind Tests und E2E-Specs.
Urteil: OK
