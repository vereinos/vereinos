# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (im WT neu gelaufen, e2e unit 102/102, Go, Web, i18n, shellcheck inkl. brand-icons)

Geprüft: Diff main...HEAD gegen spec.md/build.md. `scripts/brand-icons` nicht selbst ausgeführt (kein Docker-Lauf im Review); die Reproduzierbarkeit stützt sich auf die Angabe in build.md. Im Code sprechen dafür: gepinntes Image per Digest, `optipng -strip all` (entfernt Metadaten und Alpha), feste Schleife über Manifeste, kein Zeitstempel in den Ausgaben.

## Befunde
1. [niedrig] scripts/brand-icons:45 – `inkscape ... 2>/dev/null` verschluckt Fehlermeldungen. Bei einem Fehler bricht `set -e` zwar ab, die Ursache bleibt aber unsichtbar. → Stderr zulassen oder bei Fehlschlag ausgeben.
2. [niedrig] scripts/brand-icons:33-34 – Unter Windows Git Bash läuft der Container als Root und schreibt Dateien als Root. Das ist wie bei `scripts/release` und dokumentiert, nur zur Kenntnis.
3. [niedrig] web/e2e/src/icons.ts:`svgProblems` – Die Regex `\bon[a-z]+\s*=` könnte bei künftigen Attributen wie `...-on...=` falsch anschlagen. Heute ist das nicht der Fall, und der Gegentest mit `stroke-linejoin` deckt es ab. Kein Handlungsbedarf.
4. [niedrig] Die PNGs sind klein: je Oberfläche 3,1 + 3,2 + 9,8 + 9,8 KB, `icon-512` und `icon-maskable-512` sind byte-gleich. Insgesamt 24 Dateien (4 Arten × 6 Oberflächen) mit nur 4 verschiedenen Inhalten. Dazu `vorschau.png` mit 31 KB. Git speichert gleiche Blobs nur einmal, also etwa 56 KB im Repo-Gewicht. Das ist vertretbar. Spätere Änderungen am Symbol kosten jeweils etwa 56 KB neu.

Geprüft und in Ordnung:
- Alle sechs Manifeste haben dieselben vier Einträge (SVG any, 192 any, 512 any, 512 maskable). `index.html` verlinkt in allen sechs `icon.svg`, `icon-192.png` und `apple-touch-icon.png`. `theme_color` und `background_color` sind unverändert.
- Die Dateien sind identisch: `icon.svg` in allen sechs gleich, ebenso die PNGs je Art. `vorschau.svg` enthält kein `<text>`, `vorschau.png` ist 1280×640 RGB.
- Geometrie von `symbol.svg`: V und Stern liegen im 80-%-Kreis (Herleitung in build.md plausibel, Randpunkte stichprobenartig nachgerechnet).
- Tests: `icons.test.ts` prüft Verhalten (Dateien, IHDR, Alpha, maskable) und hat eine Fixture-Gegenprobe mit Temp-Verzeichnis, die aufgeräumt wird. Sie ist stabil, ohne Netz und ohne Zeitabhängigkeit. `sign-in.test.tsx` prüft src, alt und Position des Logos. `push.test.tsx` und `webui_test.go` prüfen das Manifest und `no-cache` für PNGs. Alle Akzeptanzkriterien 1–5 sind abgedeckt.
- README-`<picture>`: Die relativen Pfade `docs/marke/logo.svg` und `logo-dunkel.svg` stimmen und funktionieren auf Codeberg. `docs/marke/README.md` ist vollständig und stimmig.
- Anmeldeseite: keine feste Farbe, `alt=""`, `rounded-small` ist ein Token. `app.logoAlt` ist in de und en vorhanden und über `i18ncheck` geprüft.
- Stabilität und Ressourcen: keine Kern-Codeänderung, keine neue Abhängigkeit in Kern, Modulen oder `web/package.json`. Das Skript läuft nur auf Entwicklerrechnern.

Offen für die Abnahme (nicht Sache des Code-Reviews): `./scripts/browsercheck` und `--core`, Push auf Android, Codeberg-Darstellung, DevTools-Ansicht „minimum safe area“ (Kriterien 6, 7, 9).

Urteil: OK
