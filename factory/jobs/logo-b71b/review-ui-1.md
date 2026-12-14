# UI-Review Runde 1
Geprüft: auth-layout.tsx, locales (de/en), index.html und Manifeste aller sechs Oberflächen, symbol.svg, logo.svg, vorschau-quelle.svg, vorschau.svg/png, icon-maskable-512.png, apple-touch-icon.png. Nicht im Browser gelaufen (Abnahme über `./scripts/browsercheck` bleibt Akzeptanzkriterium 9).

## Befunde
1. [niedrig] web/app/src/components/auth-layout.tsx:27 – Logo 32 px, `alt=""`, `shrink-0`, `items-center gap-3`, Radius über Token `rounded-small`, keine festen Farben im TSX. Passt bei 360 px und 200 % Zoom (Name kurz, Zeile bricht nicht). Dunkelmodus: blaue Fläche auf `surface-container-low` ist rein dekorativ, kein Kontrastproblem. Kein Befund, nur bestätigt.
2. [niedrig] web/app/src/locales/{de,en}.json – `app.logoAlt` vorhanden, de/en konsistent, noch ohne Nutzung (laut Spec gewollt, damit i18ncheck den Schlüssel prüft).
3. [niedrig] web/*/index.html, Manifeste – Icons (SVG, 192, 512, maskable 512), apple-touch-icon und Links sind in allen sechs Oberflächen gleich und vollständig. Die Module haben teils andere `theme_color` (chat grün, app blau) bei blauem Symbol; laut Spec bewusst nicht im Umfang. Keine `<meta name="theme-color">` in den index.html (war schon vorher so) → bei Gelegenheit ergänzen, nicht blockierend.
4. [niedrig] docs/marke/symbol.svg – Maskable-Sicherheitsrand nachgerechnet (Kreis r = 204,8 um 256/256): Sternspitze oben 196,8; Sternflügel ca. 159; V-Enden inkl. halber Strichbreite ca. 167; V-Spitze unten inkl. Strichbreite 196,8. Alles innerhalb, Reserve nur etwa 8 px (1,6 %), aber ausreichend. Das 512er-Maskable-PNG bestätigt das optisch: nichts angeschnitten.
5. [niedrig] Kontrast Symbol – Weiß auf #2b5ea7 ca. 6,6:1, Gold #f2b134 auf #2b5ea7 ca. 3,4:1; beides über 3:1 für Grafikobjekte (WCAG 1.4.11). Information hängt nicht allein an Farbe (Form V plus Stern).
6. [niedrig] Lesbarkeit klein – Bei 192 px und 32 px klar (V und Stern getrennt, Strich dick). Bei 16 px ist der Stern etwa 6 px breit und das V etwa 2 px stark: als Tab-Symbol erkennbar (blauer Grund, weißes V, gelber Punkt), aber Details gehen verloren. Für ein Favicon üblich und akzeptabel. Das SVG ist vollflächig eckig (kein rx); als Favicon unkritisch, als `any`-Symbol auf Desktop wirkt es als Quadrat – bewusst laut Spec.
7. [niedrig] apple-touch-icon.png 180 px – deckend, ohne Transparenz, Stern und V mit Rand zu den von iOS abgerundeten Ecken. Gut.
8. [niedrig] docs/marke/vorschau.png (1280×640) – Logo links, „VereinOS“ und Tagline rechts, links und rechts je etwa 130 px Rand, nichts abgeschnitten. Text in Blau/Dunkelgrau auf Weiß, Kontrast hoch, auch bei Verkleinerung auf 640 px Breite lesbar. Bei Zuschnitt auf 1,91:1 (z. B. 1200×630) bleibt der Inhalt wegen der Ränder heil. `vorschau.svg` enthält kein `<text>` (geprüft).
9. [niedrig] Offline/PWA – Symbole kommen vom eigenen Ursprung, keine CDNs oder externen Schriften. Die Anmeldeseite zeigt das Logo offline nur, wenn der Shell-Cache es hat; der Fehlerfall ist harmlos, da `alt=""` und der Name daneben steht.

Keine Befunde „hoch“ oder „mittel“.

Urteil: OK
