# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (laut build.md, nicht erneut gestartet)

## Befunde

1. [niedrig] `web/imkerei/src/index.css:20-61` – Die neue Spezifität `.apiary-map.leaflet-container …` löst den Gleichstand mit `leaflet.css` zuverlässig: Die Basisregel für `.leaflet-bar a` (drei Klassen + Element) hat höhere Spezifität als Leaflets `.leaflet-bar a:focus` (zwei Klassen + Element inkl. Pseudoklasse) und gewinnt deshalb auch im nicht per Tastatur ausgelösten `:focus`-Zustand (nur `:hover`/`:focus-visible` sind explizit in der eigenen Regel genannt, die Basisregel deckt den Rest ab). Das passt zur Erklärung in `build.md` und ist durch `karte.spec.ts` (`expectTokens`) für Hintergrund/Text der Attribution, Zoom-Knopf-Hintergrund und Zoom-Leisten-Rand abgedeckt, inklusive aller vier Projekte (Hell/Dunkel × Desktop/Mobil). Kein Handlungsbedarf, nur zur Nachvollziehbarkeit festgehalten.
2. [niedrig] `modules/imkerei/cmd/imkerei/main.go:89-131` – `validHost`/`validPort` schließen Sonderzeichen für die CSP korrekt aus (DNS-Name per Regex in Kleinschreibung oder `netip.ParseAddr` ohne Zone; Port 1–65535 ohne führende Null via `strconv.Itoa(n) == port`-Rückvergleich). Die Prüfung sitzt vor der `https`/`http`-Verzweigung und gilt damit für beide Schemata. `main_test.go:224-236` deckt `;`, `'`, `,`, `*.example`, Leerzeichen, `%20`, `_`, IPv6-Zone, Port 0/65536/führende Null sowie einen gültigen https-IP-Fall ab – alle aus dem vorherigen Security-Befund genannten Fälle sind vorhanden. Kein Handlungsbedarf.
3. [niedrig] `web/e2e/flows/imkerei/karte.spec.ts:84-108` – `expectTokens` vergleicht die vom Browser aufgelösten Token-Werte (über ein per CSSOM gesetztes Hilfselement) mit den tatsächlich berechneten Stilen der Leaflet-Elemente, statt feste Farbwerte zu hart zu kodieren – robust gegenüber Theme-Wechseln und läuft in allen vier Projekten. Das deckt genau den in Runde 1 gemeldeten Kontrastfehler ab und verhindert ein Wiederauftreten durch künftige Leaflet- oder CSS-Änderungen.

Kein Befund mit Schweregrad „hoch“ oder „mittel“. Die Nacharbeit entspricht exakt den offenen Punkten aus `review-ui-1.md` Nr. 1 und `review-security-1.md` Nr. 1; beide sind nach eigener Prüfung des Diffs sowie der zugehörigen Tests sauber behoben, ohne neue Abhängigkeiten, ohne Änderungen an Kern, SDK oder Rechten.

Urteil: OK
