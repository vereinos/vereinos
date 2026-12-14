# UI-Review Runde 1

Geprüft: `web/app/src/components/module-origin-filter.tsx`, `module-catalog.tsx`, `pages/admin-modules.tsx`, `locales/{de,en}.json`, `e2e/flows/core/modul-herkunft.spec.ts`; Browserprüfung `.cache/bc-herkunft` (der Ordner heißt so, nicht `bc-modul-herkunft`), `bc-module-aktionen`, `bc-modul-anbieter`, alle mit Exit 0 und je 4/4 grün; Screenshots mobil hell und Desktop dunkel angesehen.

- Material 3: nur Tokens (`bg-secondary-container`, `border-outline-variant`, `text-label-large`, `rounded-small`, `outline-ring`), keine festen Farben, keine Inline-Styles. Gewählter Chip zeigt einen Haken, die Information hängt also nicht nur an der Farbe.
- Responsiv: `min-h-12` (48 px), `flex-wrap`, `wrap-anywhere` für lange Kurznamen; bei 360 px bricht die Reihe sauber um (Screenshot mit 31 Zeichen langem Kurznamen), `scrollWidth <= clientWidth` wird im Ablauf geprüft. Auf dem Desktop steht die Reihe kompakt über dem Raster.
- Barrierefreiheit: echte `<button>` mit `aria-pressed` in `role="group"` mit `aria-label`, Fokusrahmen über `focus-visible:outline-ring`, Icon `aria-hidden`. axe ohne Befunde.
- Hell/Dunkel: beide geprüft, Kontrast laut axe in Ordnung. Nicht gewählte Chips haben dieselbe `outline-variant`-Kante wie im Kalender und sind über ihren Text erkennbar.
- i18n: alle Texte über `modules.origin.*` in de und en, Pluralformen vorhanden; Kurznamen der Anbieter sind ASCII-Kennungen, andere Schriften betreffen nur „Alle“/„Herkunft“ und sind durch den Umbruch abgedeckt.
- PWA: keine externen Ressourcen, keine neuen Abrufe.

## Befunde
1. [niedrig] web/app/src/components/module-origin-filter.tsx:69 – `Chip` ist eine Kopie des Filter-Chips aus `web/app/src/pages/calendar.tsx` (~Z. 450, gleiche Klassen und gleicher Haken) → bei Gelegenheit als gemeinsamen `FilterChip` nach `web/ui` heben, damit beide gleich bleiben.
2. [niedrig] web/app/src/components/module-origin-filter.tsx:51 – Ein Klick auf das schon gewählte „Alle“ ruft `onSelect(null)` auf und legt über `setParams` einen weiteren, gleichen Eintrag in der Browser-Historie an (Zurück scheint dann wirkungslos) → bei `selected === null` nichts tun.
3. [niedrig] .cache/bc-herkunft/report.md – „axe ungeprüft 1“ wird als Hinweis gemeldet, `hints` in report.json ist leer → nur zur Kenntnis; kein Fehler.

Urteil: OK
