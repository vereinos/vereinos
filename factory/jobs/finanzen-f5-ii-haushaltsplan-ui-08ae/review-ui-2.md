# UI-Review Runde 2
Geprüft im Worktree `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-ii-haushaltsplan-ui-08ae`, Commit 19e9dd42. Befehle: `git rev-parse --short HEAD`, `git diff b64e6749..HEAD -- web/`. Browserbericht des Builders gelesen und Bildschirmfotos angesehen (`.cache/browsercheck/20261128T211322Z`, Exit-Code 0, nicht neu ausgeführt): `desktop-dunkel/.../05-haushaltsplan-druckansicht.png`, `mobile-dunkel/.../03-haushaltsplan-nachtrag-beschlossen.png`, `mobile-hell/.../03-beschluss-eintragen.png`.

## Behoben aus Runde 1
- Druckregeln (mittel): behoben. `index.css` nutzt `:is([data-print-closing], [data-print-budget])` für helles Farbschema, Canvas/CanvasText, Rand und Breite von `#main`; Umbruchregeln für Überschriften, Zeilen, Bereichs- und Gesamtblock. Regeln des Abschlussnachweises unverändert. Das Druckfoto im dunklen Thema zeigt schwarz auf weiß, Kopf mit Verein, Version, Beschluss, Druckdatum, keine Bedienelemente, nichts über den Rand.
- E2E-Druckprüfung (mittel): behoben. `haushalt.spec.ts` setzt `emulateMedia('print')` in allen vier Projekten (hell/dunkel, 360 px/Desktop), prüft color-scheme, Hintergrund, Textfarbe, Überlauf 0 und dass kein Link, Knopf oder Feld sichtbar ist.
- „Wird unten angezeigt“, Hilfe-Link „Beschluss in der Hilfe“, Satz unter „Nachtrag anlegen“: Bei 360 px bricht der Satz sauber um, Hilfe-Link und Knopf sind groß genug, kein waagrechter Überlauf. Alle Texte über i18n (de/en).

## Befunde
1. [niedrig] web/finanzen/src/pages/budget.tsx:413 – „Wird unten angezeigt“ nutzt `text-primary`; bei langen Übersetzungen (Finnisch) kann die Zeile umbrechen, was aber unkritisch ist, da sie eine eigene Zeile hat → nichts nötig.

Keine neuen Befunde mit Stufe hoch oder mittel. Die Nacharbeit verursacht keine Regression im Layout.

Urteil: OK
