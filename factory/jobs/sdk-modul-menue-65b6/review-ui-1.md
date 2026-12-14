# UI-Review Runde 1

## Geprüft
- `web/topbar/src/nav.ts`, `nav-styles.ts`, `nav-icons.ts`, `nav-index.ts`, `sizes.ts`, `styles.ts` (Diff gegen `main`)
- `sdk/nav.md`
- Screenshots `WT/.cache/browsercheck/full1/screenshots/sdk/nav/{desktop,mobile}-{hell,dunkel}/*.png` (Menü, Seitenende, „Mehr“ offen, Navigation ohne Neuladen, Aktiv in „Mehr“)

## Befunde
Keine Befunde mit Schwere hoch oder mittel gefunden.

1. [niedrig] `web/topbar/src/nav-styles.ts` – `.row[aria-current='page']` markiert den aktiven Eintrag in der „Mehr“-Liste nur über Hintergrundfarbe + Fettschrift (kein Icon-Unterschied); ebenso `.item[aria-current='page']` nur über Pille + Fettschrift. Das ist zulässig (Farbe + Gewicht + `aria-current`, keine reine Farbcodierung), aber bei sehr geringem Kontrast zwischen `secondary-container` und `surface-container` in manchen Themes könnte der Unterschied schwer erkennbar sein. In den geprüften Screenshots (hell/dunkel, Desktop/Mobil) ist die Pille jedoch gut sichtbar. Kein Handlungsbedarf, nur als Hinweis für künftige Themes.
2. [niedrig] Spec erwähnt RTL explizit als „nicht im Umfang“; das ist im Build korrekt umgesetzt (keine RTL-Logik), nur zur Kenntnis genommen, kein Mangel.

## Einzelprüfung
- **Material 3 / Tokens:** Alle Farben laufen über `--md-sys-color-*` mit `--vos-nav-*`-Fallback (`c()`-Helfer), kein fester Farbwert, keine Inline-Styles; Constructable Stylesheet statt `'unsafe-inline'`. Test `no-fixed-colors.test.ts` deckt `NAV_STYLES` jetzt mit ab. Abstände/Formen (12 px/16 px/28 px Radius, 4/8/12/16 px Gaps) konsistent mit dem Vorbild `vos-topbar`. Die Leiste bleibt bei aktiver Rail volle Breite (`margin-left: calc(-1 * var(--vos-nav-inset-left))`), in den Desktop-Screenshots bestätigt.
- **Responsiv:** Bar unten < 600 px (80 px + `env(safe-area-inset-bottom)`), Rail ab 600 px (80 px breit, beginnt unter der 64 px hohen Leiste) – in allen vier Screenshot-Sätzen sichtbar korrekt. Ziele ≥ 48 px (`TARGET_SIZE`/`TARGET_SIZE+8`). Bei 6 Einträgen werden 4 + „Mehr“ gezeigt (Screenshot `03-mehr-offen`), „Mehr“ öffnet am Handy als Sheet von unten mit abgerundeten oberen Ecken + safe-area-Padding, am Desktop als Panel neben der Rail. Letzter Absatz bleibt laut Screenshot `02-ende-der-seite` vollständig über der Bar sichtbar, keine Überdeckung.
- **Hell/Dunkel:** Beide Themes in den Screenshots geprüft, Kontrast wirkt in allen vier Kombinationen ausreichend (Text, Icons, Pille/aktiver Zustand gut lesbar); `browsercheck`-Bericht laut `build.md` meldet keinen echten Kontrastbefund, nur ein axe-„ungeprüft“ am Prüfseitentext (nicht am Element).
- **Barrierefreiheit:** `<nav aria-label>`, `aria-current="page"` an aktiven Links, „Mehr“ als `button` mit `aria-expanded`/`data-active`, Tab-Reihenfolge = Kindreihenfolge, sichtbarer Fokusring (`:focus-visible`, 3 px `primary`-Outline), Tastaturbedienung von „Mehr“ (Pfeile, Pos1/Ende, Escape mit Fokusrückgabe, Tab-Falle am Handy) laut `build.md`/Tests vorhanden. Aktiv-Zustand wird nicht nur über Farbe, sondern auch über `aria-current`/`data-active` und Fettschrift/Pille vermittelt.
- **PWA / CSP:** Keine externen Schriften, `system-ui`-Stapel; keine CDN-Aufrufe; Symbole als eigene SVG-Pfade im Element (kein `innerHTML`, kein Fremd-Markup); Constructable Stylesheet statt Inline-Style passt zu `style-src 'self'`.
- **Sprachen:** Beschriftung in der Bar kürzt per Ellipse (eine Zeile), in der Rail und in der „Mehr“-Liste bricht sie um (`overflow-wrap: anywhere`, `hyphens: auto`) – das verträgt lange deutsche/finnische Komposita und andere Schriften (Chinesisch, Griechisch, Bulgarisch), ohne das Layout zu sprengen, da die Icon-/Symbolbreite fix bleibt und nur die Beschriftung reagiert.

## Fazit
Die Umsetzung folgt sauber dem Vorbild `<vos-topbar>`, nutzt durchgehend Design-Tokens, erfüllt die Zielgrößen, ist tastaturbedienbar und funktioniert in den geprüften Screenshots in beiden Themes und beiden Formfaktoren ohne erkennbare Layout- oder Kontrastprobleme. Kein hoher oder mittlerer Befund.

Urteil: OK
