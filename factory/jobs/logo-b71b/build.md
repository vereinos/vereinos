## Runde 1
Status: FERTIG
Commits: 85742598a Build the VereinOS logo into icons, manifests and README
Geändert:
- `docs/marke/symbol.svg` (neu): Quelle aller App-Symbole, 512×512 vollflächig blau, V und Stern aus `logo.svg` mit Faktor 3,2 skaliert und 6,5 Einheiten nach unten verschoben, damit beide im 80-%-Kreis liegen (weitester Punkt 196,8 px vom Mittelpunkt, Grenze 204,8 px).
- `docs/marke/vorschau-quelle.svg` (neu, zum Bearbeiten), `vorschau.svg` (Text als Pfade, kein `<text>`), `vorschau.png` (1280×640): Logo links, „VereinOS“ und „Vereinsarbeit soll Freude machen“ rechts, weißer Grund, DejaVu Sans.
- `scripts/brand-icons` (neu, POSIX sh, nur Docker): gepinntes `debian:13`-Image aus `scripts/release`; kopiert `symbol.svg` als `icon.svg` in jede Oberfläche mit Manifest, rendert `icon-192/512.png`, `icon-maskable-512.png`, `apple-touch-icon.png` (rsvg-convert), Vorschau per `inkscape --export-text-to-path`. Ohne Docker oder bei gestopptem Docker klare Meldung, Exit 1.
- `scripts/check`: `scripts/brand-icons` in die shellcheck-Liste aufgenommen.
- `web/{app,beitraege,chat,finanzen,imkerei,spenden}/public/`: `icon.svg` ersetzt (byte-gleich mit `symbol.svg`), vier PNGs neu; `manifest.webmanifest` mit SVG, 192, 512 (`any`) und 512 `maskable`, `theme_color`/`background_color` unverändert.
- `web/*/index.html`: zusätzlich `icon-192.png` und `apple-touch-icon.png` verlinkt.
- `web/app/public/sw.js`: Push-Symbol `/icon-192.png`, alter Kommentar ersetzt; `push.test.tsx` angepasst.
- `web/app/src/components/auth-layout.tsx`: Logo (`/icon.svg`, 32 px, `alt=""`, `rounded-small`) vor `app.name`, keine feste Farbe; Test in `sign-in.test.tsx`.
- `web/app/src/locales/{de,en}.json`: `app.logoAlt` („Logo von VereinOS“ / „VereinOS logo“), bisher ungenutzt wie verlangt.
- `core/internal/webui/webui_test.go`: Manifest-Prüfung auf die vier Einträge (Src, Sizes, Type, Purpose); neue Tabellenzeile: `/icon-192.png` wird mit `no-cache` ausgeliefert (keine Codeänderung).
- `web/e2e/src/icons.ts` + `icons.test.ts` (neu, in `unit` aufgenommen): pro Oberfläche Dateien zu `icons[].src`, `sizes` gegen IHDR, maskable vorhanden, PNG 192 und 512, `apple-touch-icon` verlinkt, vorhanden, 180×180 und ohne Alpha; `icon.svg` byte-gleich mit `symbol.svg` und ohne Skript/Verweis/`<text>`; Gegenproben mit einer Fixture (Kopie von `web/app` im Temp-Verzeichnis, gezielt beschädigt).
- `README.md`: zentrierter `<picture>`-Kopf über `# VereinOS`, Text wie in der Spec.
- `docs/marke/README.md`: „Offen“ ersetzt durch Quelle, Neuerzeugung, Dateiliste, Hinweis auf eigenes Modul-Symbol.
- `docs/benachrichtigungen.md`: Push-Symbol und Manifest-Symbole an den neuen Stand angepasst (Text sprach noch von „bis zu PNG-Symbolen“).

Prüfungen: ./scripts/check – grün (inkl. Web: typecheck, vitest, `pnpm --filter @vereinos/e2e unit` mit 102 Tests; `pnpm install` im Worktree vorher ausgeführt). Zusätzlich: `./scripts/brand-icons` zweimal hintereinander und nach dem Commit erneut – `git status` leer. Ohne Docker im PATH: Meldung „Docker is needed …“, Exit 1. Build von `web/beitraege`: die PNGs stehen in der Dateiliste des Service Workers (`/apple-touch-icon.png`, `/icon-192.png`, `/icon-512.png`, `/icon-maskable-512.png`); Build-Ausgabe danach wieder entfernt. Gleiches gilt für finanzen, imkerei, spenden (identische `serviceWorker()`-Logik, `files(outDir)` über das ganze Ausgabeverzeichnis). Die `sw.test.ts` der Module blieben unverändert grün.
Nicht gelaufen: `./scripts/browsercheck` und `--core` (Abnahme laut Spec), Push auf einem Android-Gerät, Codeberg-Darstellung des README, Chrome-DevTools-Ansicht „minimum safe area“ (geometrisch nachgerechnet, siehe oben).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Einfachere Lösungen, bewusst gewählt: `icon-512.png` und `icon-maskable-512.png` sind byte-gleich, weil die Spec beide aus derselben vollflächigen Quelle erzeugen lässt. `icon.svg` ist eine Kopie von `symbol.svg`, damit die Byte-Gleichheit vom Skript kommt. Die Fixture entsteht zur Laufzeit im Temp-Verzeichnis statt als eingecheckte Dateien.
- Zusätzlich zu den in der Spec genannten Paketen nutzt das Skript im Container `optipng` (verlustfrei; entfernt den Alpha-Kanal deckender Bilder, damit `apple-touch-icon.png` wirklich ohne Transparenz ist, und alle Metadaten, was die Wiederholbarkeit absichert) und `fonts-dejavu-core` (die Schrift der Vorschau, sonst nur über Abhängigkeiten von Inkscape vorhanden). Beides nur im Wegwerf-Container, keine Abhängigkeit im Produkt.
- Das Skript arbeitet im Container als Root nur für `apt-get`, gerendert wird per `setpriv` mit UID/GID des Aufrufers (unter Windows Git Bash 0, wie `scripts/release` dort ohne `-u`).
- `svgProblems` in `icons.ts` ist eine Regex-Prüfung für unsere statischen Dateien, kein allgemeiner SVG-Sanitizer.
- `factory/backlog.md` habe ich nicht angefasst (Aufgabe der Fabrik).
