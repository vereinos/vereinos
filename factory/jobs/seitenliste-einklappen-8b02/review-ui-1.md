# UI-Review Runde 1
## Befunde
1. [niedrig] web/app/src/components/navigation.tsx:~136 – `title` mit der Beschriftung steht nur bei Maus-Hover, nicht bei Tastaturfokus oder Berührung. Das ist in der Spec als Übergang bis zum Tooltip-Bauteil vorgesehen. Name und Symbol bleiben zugänglich → so lassen, später durch das Tooltip-Bauteil ersetzen.
2. [niedrig] web/app/src/components/navigation.tsx:~133 – Bei gespeichertem `icons` setzt der Link unter 600 px ebenfalls `title`, obwohl die Beschriftung dort sichtbar ist. Harmlos, im Build vermerkt → optional `medium:`-abhängig lösen oder beim Tooltip-Umbau entfernen.
3. [niedrig] web/app/src/components/navigation.tsx:~96 – Bei sehr niedrigen Fenstern (Verwaltung, 7 Ziele plus Knopf, ca. 600 px Höhe) kann der Knopf an die Ziele stoßen. Das ist vorbestehend, die Leiste scrollte schon vorher nicht → später `overflow-y-auto` auf der Leiste erwägen.

Geprüft ohne Befund:
- Material 3 und Tokens: nur Tokenklassen (`text-on-surface-variant`, `bg-on-surface/8`, `outline-ring`, `accent-primary`), keine festen Farben, keine Inline-Styles. Bestehende Klassen und Bausteine (`navItemClass`, `optionClass`, Fieldset wie beim Farbschema) werden wiederverwendet. 80 px entspricht der M3-Leiste.
- Zielgrößen: Knopf `size-12` (48 px), Links `min-h-14` und volle Leistenbreite, Radiobuttons `min-h-12`.
- Fokus: der Knopf hat denselben sichtbaren Fokusring wie die Links (3 px, `outline-ring`, nach innen versetzt). Das Menü nutzt `has-focus-visible`. Der Fokus bleibt beim Umschalten auf dem Knopf, weil dasselbe Element bestehen bleibt.
- Barrierefreiheit: natives `<button>` mit `aria-expanded`, `aria-controls` (auf die `<ul>`) und festem `aria-label`; Symbole `aria-hidden`; die Beschriftung bleibt als `sr-only` im DOM, also bleibt der Linkname gleich; `aria-current` unverändert; der Zustand hängt nicht an der Farbe.
- Responsiv: Knopf und Fieldset `max-medium:hidden`, die untere Leiste bleibt unverändert. Die Label-Klasse `medium:sr-only` greift nur ab 600 px. `<main>` hat `pl-26` bei einer 80-px-Leiste und `pl-30` bei 96 px, also 24 px Abstand in beiden Fällen. Keine Querrolle zu erwarten, der Browsercheck mit 360 px und Desktop ist laut Build grün.
- Hell/Dunkel: es werden nur Tokens verwendet, der Browsercheck mit axe lief in allen vier Projekten grün.
- Bewegung: der Übergang von Breite und Padding läuft nur mit `motion-safe:`.
- Sprachen: de und en haben dieselben Schlüssel. Eingeklappt gibt es keine Beschriftung, die das Layout sprengen könnte; die Texte im Menü brechen im Menü normal um.
- PWA: keine externen Ressourcen, die Einstellung liegt lokal in `localStorage` und funktioniert offline.

Urteil: OK
