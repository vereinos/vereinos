# Marke

Das Logo von VereinOS: ein weißes V auf blauem Grund, das wie ein Mensch mit erhobenen Armen aussieht. Der goldene Stern ist sein Kopf. Entwurf von Claude, entschieden vom Maintainer am 2026-12-14.

- `logo.svg`: Standard, für hellen und mittleren Hintergrund.
- `logo-dunkel.svg`: für dunklen Hintergrund.

Farben: Blau `#2b5ea7`, Gold `#f2b134`, Weiß `#ffffff`. Die Farben gelten nur für das Logo. Die Oberfläche selbst nutzt weiter die Material-3-Tokens aus `web/ui`.

## Quelle und Bilder

Quelle aller App-Symbole ist `symbol.svg`: dasselbe Zeichen vollflächig auf 512 × 512, V und Stern im mittleren Kreis mit 80 % Durchmesser. So schneidet Android beim runden oder abgerundeten Zuschnitt (maskable) nichts ab. `logo.svg` mit abgerundetem Quadrat bleibt für README und Doku.

`./scripts/brand-icons` erzeugt daraus alle Bilder neu (nur Docker nötig, gepinntes Debian-Image mit `librsvg2-bin`, `inkscape` und `optipng`). Die Ergebnisse liegen in Git; ein zweiter Lauf ändert nichts. Nach einer Änderung an `symbol.svg` oder `vorschau-quelle.svg` das Skript laufen lassen und alles zusammen committen.

## Wo das Logo eingebaut ist

- `web/app/public/` und `modules/{beitraege,chat,finanzen,imkerei,spenden}/web/public/`:
  - `icon.svg` (Kopie von `symbol.svg`, Favicon und Manifest),
  - `icon-192.png`, `icon-512.png` (Manifest, `any`),
  - `icon-maskable-512.png` (Manifest, `maskable`),
  - `apple-touch-icon.png` (180 × 180, ohne Transparenz, für iOS).
- `web/*/index.html` und `modules/*/web/index.html` verweisen auf `icon.svg`, `icon-192.png` und `apple-touch-icon.png`, `public/manifest.webmanifest` auf SVG und PNGs.
- Push-Mitteilungen des Kerns (`web/app/public/sw.js`) zeigen `icon-192.png`.
- Anmeldeseite des Kerns (`web/app/src/components/auth-layout.tsx`): Logo vor dem Namen.
- `README.md` im Kopf: `logo.svg`, im dunklen Modus `logo-dunkel.svg`.
- Vorschaubild fürs Repo: `vorschau-quelle.svg` (zum Bearbeiten, Schrift DejaVu Sans) wird zu `vorschau.svg` (Schrift als Pfade) und `vorschau.png` (1280 × 640). Hochladen in den Repo-Einstellungen auf GitHub macht der Maintainer.

`web/e2e/src/icons.test.ts` prüft bei jedem `./scripts/check`, dass die Dateien zu den Manifesten passen.

Ein Modul kann später ein eigenes `icon.svg` bekommen: Dann trägt es seine Dateien selbst in `public/` und nimmt seinen Ordner aus der Schleife in `scripts/brand-icons` und aus dem Vergleich mit `symbol.svg` in `icons.test.ts` heraus.
