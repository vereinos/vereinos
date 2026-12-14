# Logo von VereinOS einbauen

## Ziel
Das am 2026-12-14 beschlossene Logo (`docs/marke/logo.svg`, `logo-dunkel.svg`) steht bisher nur in `docs/marke/`. Tabs, PWA-Symbole, README und Repo-Vorschau zeigen noch das alte blaue V oder gar nichts. Danach sehen Browser, Handy-Startbildschirm, Push-Mitteilungen auf Android, Codeberg-README und geteilte Links überall dasselbe Zeichen.

## Umfang
- **SVG-Symbol:** `web/{app,beitraege,chat,finanzen,imkerei,spenden}/public/icon.svg` werden durch dieselbe Datei ersetzt: das Logo aus `logo.svg`, auf `viewBox 0 0 512 512` gebracht, das blaue Quadrat füllt die ganze Fläche. V und Stern liegen im mittleren Kreis mit 80 % Durchmesser (maskable-Sicherheitsrand). Annahme: Eine Quelle `docs/marke/symbol.svg` (vollflächig, maskable-tauglich) erzeugt alle Symbole. `logo.svg` mit abgerundetem Quadrat bleibt für README und Doku.
- **Skript `scripts/brand-icons`** (POSIX sh, nur Docker, gepinntes `debian:13`-Image wie in `scripts/release`, darin `librsvg2-bin` und `inkscape` aus Debian): erzeugt aus `docs/marke/symbol.svg` für jede Oberfläche `public/icon-192.png`, `icon-512.png`, `icon-maskable-512.png` und `apple-touch-icon.png` (180×180, ohne Transparenz). Dazu `docs/marke/vorschau.png`. Die PNGs liegen in Git. Keine neue Abhängigkeit in Kern, Modulen oder `web/package.json`.
- **Manifeste** (`public/manifest.webmanifest`, alle sechs): `icons` = SVG (`any`), 192 und 512 PNG (`any`), 512 maskable (`maskable`). `theme_color` und `background_color` bleiben, wie sie sind.
- **index.html** (alle sechs): `<link rel="icon" href="/icon.svg" type="image/svg+xml">`, zusätzlich `<link rel="icon" href="/icon-192.png" sizes="192x192" type="image/png">` und `<link rel="apple-touch-icon" href="/apple-touch-icon.png">`.
- **Service Worker:** Die Shell-Caches in beitraege, finanzen, imkerei und spenden nehmen die PNGs über die Dateiliste des Builds (`serviceWorker()` in `vite.config.ts`) schon von selbst auf. Prüfen, dass das stimmt, die `sw.test.ts` bleiben grün. `web/app/public/sw.js` nimmt für Push `icon: '/icon-192.png'` (der Kommentar „until PNG icons exist“ fällt weg), `push.test.tsx` wird angepasst. Chat hat keinen Service Worker.
- **Kern:** `core/internal/webui/webui_test.go` (Manifest-Prüfung, heute `len(Icons) == 1`) auf die neuen Einträge umstellen. PNGs außerhalb von `assets/` bekommen dort wie `icon.svg` `no-cache`, also keine Codeänderung.
- **Anmeldeseite** (`web/app/src/components/auth-layout.tsx`): Hier steht der Name schon als eigene Zeile (`app.name`), dort kommt das Logo davor (`/icon.svg`, 32 px, `alt=""`, weil der Name direkt daneben steht). Die Kopfleiste (`web/topbar`, Shadow-DOM, läuft auch in fremden Ursprüngen der Module) hat keinen Platz für ein Logo und wird nicht umgebaut.
- **README.md:** Über `# VereinOS` steht ein zentrierter Block `<p align="center"><picture>` mit `<source media="(prefers-color-scheme: dark)" srcset="docs/marke/logo-dunkel.svg">` und `<img src="docs/marke/logo.svg" width="120" alt="Logo von VereinOS: weißes V als Mensch mit erhobenen Armen, goldener Stern als Kopf, auf blauem Grund">`.
- **Vorschaubild:** Zuerst entsteht `docs/marke/vorschau-quelle.svg` (1280×640, Logo links, rechts „VereinOS“ und darunter „Vereinsarbeit soll Freude machen“, Schrift DejaVu Sans aus dem Debian-Image, Hintergrund weiß oder Logo-Blau). Das Skript macht daraus mit `inkscape --export-text-to-path` die Datei `docs/marke/vorschau.svg`, in der nur noch Pfade stehen, und daraus `vorschau.png`. Zum Bearbeiten dient die Quelle, die Pfad-Fassung ist das Ergebnis.
- **i18n:** Neuer Schlüssel `app.logoAlt` (de: „Logo von VereinOS“, en: „VereinOS logo“) in `web/app/src/locales`. Ihn nutzt jedes Logo, das ohne Namen daneben steht. Heute gibt es keine solche Stelle, der Schlüssel ist trotzdem schon da, damit `i18ncheck` ihn prüft.
- **docs/marke/README.md:** Die Liste „Offen“ wird ersetzt durch: wo das Logo eingebaut ist (Dateiliste), welche Datei die Quelle ist und wie die Bilder neu entstehen (`./scripts/brand-icons`). Dazu der Hinweis, dass ein Modul später ein eigenes `icon.svg` bekommen kann.
- **Test `web/e2e/src/icons.test.ts`** (in `unit` von `web/e2e/package.json` aufnehmen): Für jede Oberfläche unter `web/*/public/manifest.webmanifest` gilt: Jede `icons[].src` gibt es als Datei in `public/`. Es gibt einen Eintrag mit `purpose` `maskable` und mindestens eine PNG-Größe 192 und 512. `sizes` stimmt mit den Maßen im PNG-Kopf (IHDR) überein. Jede `index.html` verweist auf `apple-touch-icon.png`, und die Datei ist da.

## Nicht im Umfang
Neue Marke, eigene Schrift für das Wortzeichen, eigene Zeichen je Modul, Logo in der Kopfleiste `web/topbar`, andere `theme_color` der Module, `favicon.ico`, Logo in E-Mails, PDFs (Spendenquittung) oder im Debian-Paket.

## Akzeptanzkriterien
1. `./scripts/check` ist grün, auch `webui_test.go`, die `sw.test.ts` der Module, `push.test.tsx` und `pnpm --filter @vereinos/e2e unit` mit dem neuen `icons.test.ts`.
2. `icons.test.ts` schlägt fehl, wenn eine in einem Manifest genannte Datei fehlt oder die PNG-Maße nicht zu `sizes` passen (Gegenprobe im Test mit einer Fixture).
3. Die sechs `icon.svg` sind byte-gleich. Sie enthalten keine Skripte, keine externen Verweise und keine `<text>`-Elemente.
4. `./scripts/brand-icons` erzeugt alle PNGs und `vorschau.svg`/`vorschau.png` neu. Ein zweiter Lauf auf demselben Stand lässt `git status` leer. Ist Docker nicht da, bricht das Skript mit einer verständlichen Meldung ab.
5. `vorschau.svg` enthält kein `<text>`, `vorschau.png` misst 1280×640.
6. Die maskable PNG im Kreis-Zuschnitt (Chrome DevTools > Application > Manifest, „Show only the minimum safe area“) schneidet weder V noch Stern an.
7. Auf Codeberg zeigt das README das Logo zentriert über dem Titel, im dunklen Modus die dunkle Variante.
8. Die Anmeldeseite zeigt das Logo vor „VereinOS“, hell wie dunkel, ohne feste Farbe im TSX.
9. Abnahme: `./scripts/browsercheck` und `./scripts/browsercheck --core` laufen ohne neue CSP-, Konsolen- oder axe-Befunde. Ein Push auf einem Android-Gerät zeigt das neue Symbol.

## Sicherheit & Datenschutz
Keine personenbezogenen Daten, keine Rechte, keine Endpunkte. Die Symbole kommen vom eigenen Ursprung (`img-src 'self'`), die CSP ändert sich nicht. Die SVGs sind statisch und ohne Skript. Das Skript läuft nur auf Entwicklerrechnern, nicht im Release oder auf dem Server. Das Image ist per Digest gepinnt, die Pakete kommen aus Debian (Lieferkette). Modulgrenzen bleiben: Jedes Modul liefert seine Symbole aus dem eigenen `public/`.

## Vorbild
Home Assistant und YunoHost: eine SVG-Quelle, daraus per Skript erzeugte PNGs fürs Manifest, maskable mit Sicherheitsrand, apple-touch-icon. Codeberg/GitHub-READMEs mit `<picture>` und `prefers-color-scheme`.

## Später
Eigene Zeichen je Modul. Logo in der Kopfleiste (dafür braucht `web/topbar` einen Platz und eine Quelle über alle Ursprünge). Logo in Mails, PDFs und auf der Installationsseite. Die Vorschau in den Repo-Einstellungen auf Codeberg hochladen (Schritt des Maintainers).
