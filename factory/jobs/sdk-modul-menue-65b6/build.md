## Runde 1
Status: FERTIG (ERFOLGREICH)
Commits: d389f21 sdk: shared module menu <vos-nav> (nav.v1)
Geändert:
- `web/topbar/src/nav.ts` – das Element `<vos-nav>`: liest `<a>`-Kinder (Text getrimmt, `href` nur http(s) derselben Origin gegen `document.baseURI`, `icon`, `aria-current`), MutationObserver, Bar < 600 px / Rail ab 600 px, max. 5 Ziele sonst 4 + „Mehr“ (Sheet modal mit Tab-Falle bzw. Panel neben der Rail, Pfeile/Pos1/Ende, Escape mit Fokus zurück, Klick daneben schließt), abbrechbares `vos-nav-navigate` mit absolutem `href` nur bei einfachem Linksklick, CSSOM-Variablen `--vos-nav-inset-left/-bottom` auf `<html>` (entfernt in `disconnectedCallback`, `0px` ohne gültige Einträge). Nur `createElement`/`textContent`.
- `web/topbar/src/nav-styles.ts` – Constructable Stylesheet, M3-Rollen mit Rückfall `--vos-nav-*` aus `FALLBACK_COLORS`, Ziele ≥ 48 px, z-index 30 (Rail/Bar) bzw. 35 (Panel) unter der Leiste (40/41); modales Sheet 44/45 über allem wie das Sheet der Leiste.
- `web/topbar/src/nav-icons.ts` – die 14 Symbole als Pfade (Material Symbols, Apache 2.0) per `createElementNS`; unbekannt → Anfangsbuchstabe.
- `web/topbar/src/nav-index.ts` – Einstieg für den IIFE-Build.
- `web/topbar/src/sizes.ts` – `TARGET_SIZE`, `SHEET_BELOW`, `BAR_HEIGHT` ausgelagert, damit `nav.v1.js` nicht die Stile der Leiste mitzieht; `styles.ts` exportiert sie weiter.
- `web/topbar/src/styles.ts` – `:host` der Leiste mit `margin-left: calc(-1 * var(--vos-nav-inset-left, 0px))` (siehe Abweichungen).
- `web/topbar/vite.config.ts`, `package.json` – zweiter Lib-Build über `vite build --mode nav` → `core/internal/webui/static/sdk/nav.v1.js` (`emptyOutDir: false`, `assetsInlineLimit: 0`); `pnpm build` in `web/` baut damit beides.
- `web/topbar/src/locales/{de,en}.json` – `navLabel`, `navMore`, `navClose`.
- `web/topbar/NOTICE` – Hinweis auf Material Symbols (Apache 2.0) für die Pfade in `topbar.ts` und `nav-icons.ts`.
- `web/topbar/src/nav.test.ts` (neu, 43 Tests), `no-fixed-colors.test.ts` (prüft jetzt auch `NAV_STYLES` mit `--vos-nav-`-Rückfall), `topbar.test.ts` (Regel für den Ausgleich der Rail).
- `core/internal/webui/webui_test.go` – `/sdk/nav.v1.js`: 200, `text/javascript`, `no-cache` (Tabelle + eingebetteter Build); `webui.go` unverändert, der `/sdk/`-Pfad liefert die Datei schon.
- `core/cmd/vos-testcore/` – Flag `-nav` (Standard `/sdk/nav.v1.js`), Route `GET /sdk/nav.v1.js` (gemeinsamer `script()`-Handler statt `topbarScript`), Prüfseite `GET /nav/{rest...}` (html/template, 6 Einträge, 40 Absätze + `#last`, nur Skripte aus Dateien) mit `/nav.js` (bricht `vos-nav-navigate` für „Karte“ ab, `pushState`, setzt `aria-current`) und `/nav.css` (die eine Body-Regel, `color-scheme: light dark`); Dockerfile kopiert `nav.v1.js`. Tests: Skripte, Prüfseite durch den Ingress mit Standard-CSP, 404 für unbekannte Unterseite, CORS der Leiste für den Prüfhost.
- `web/e2e/flows/sdk/nav.spec.ts` (neu), `web/e2e/playwright.config.ts` – Ablauf `sdk/nav` in allen 4 Projekten, Teil jedes Laufs ohne `--flow`, einzeln über `--flow sdk/nav`.
- `sdk/nav.md` (neu), `sdk/topbar.md`, `docs/browserpruefung.md`, `docs/ingress.md` – Vertrag und Doku.

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, go test, Manifeste, shellcheck per Docker, web typecheck + vitest + e2e unit).
- `./scripts/browsercheck --flow sdk/nav` – Exit 0, alle 4 Projekte grün, 0 Befunde, Selbsttest erkannt (axe, console, csp, overflow). Ordner `WT/.cache/browsercheck/nav1`.
- `./scripts/browsercheck` (komplett, nach dem Fix der Leiste) – Exit 0. report.md:
  ```
  # Browserprüfung imkerei: grün (Exit 0)
  | imkerei/grundablauf | desktop-dunkel, desktop-hell, mobile-dunkel, mobile-hell | grün | 0 |
  | imkerei/planung     | (alle 4)                                                 | grün | 0 |
  | sdk/nav             | (alle 4)                                                 | grün | 0 |
  Selbsttest: erkannt axe, console, csp, overflow.
  CSP des Moduls: default-src 'self'; script-src 'self' http://localhost:8399; connect-src 'self' http://localhost:8399; frame-ancestors 'none'
  Hinweise, kein Fehler: axe ungeprüft 9, Ziele < 48 px (mobil) 8
  Ordner: .cache/browsercheck/full1 · Dauer: 57 s
  ```
  (Tabelle hier zusammengefasst.) Die 8 Ziel-Hinweise stammen alle aus der Imkerei (wie vor diesem Job), **keiner aus `<vos-nav>`**. Hinweise aus `sdk/nav`: nur axe „aria-valid-attr-value (ungeprüft)“ an `vos-nav .more` (axe kann `aria-controls` ins Shadow DOM nicht auflösen) und im Dunkelmodus „color-contrast (ungeprüft)“ am Text der Prüfseite.
- Der Ablauf prüft: Bar am Handy unten über volle Breite, ≥ 80 px; letzter Absatz nach Scrollen vollständig über der Bar; am Desktop Rail x=0, 80 px breit, unter der Leiste, Leiste x=0 und volle Breite, h1 rechts der Rail; „Mehr“ fokussiert ersten Link, Tab-Falle am Handy, Escape mit Fokus zurück; „Karte“ ohne Neuladen (Fenster-Marke bleibt, URL und `aria-current` wechseln); „Einstellungen“ aus „Mehr“ lädt normal, „Mehr“ trägt `data-active`.

Abweichungen von der Spec / Entscheidungen:
1. **Leiste gleicht den Body-Abstand aus.** Mit der vorgeschriebenen Regel `body { padding-left: var(--vos-nav-inset-left) }` rückte die sticky Leiste (Kind von `body`) am Desktop ebenfalls 80 px ein – der erste Screenshot zeigte das. Spec verlangt „Die Leiste bleibt oben volle Breite“. Lösung ohne zweite Regel fürs Modul: `:host` der Leiste bekommt `margin-left: calc(-1 * var(--vos-nav-inset-left, 0px))` (ohne `<vos-nav>` 0). In `sdk/topbar.md` und `sdk/nav.md` beschrieben, im Ablauf geprüft.
2. **Aktiv in „Mehr“:** markiert über `data-active="true"` am Knopf (Indikator/Pille), nicht `aria-current` – ein Knopf ist nicht „die Seite“; der aktive Link in der Fläche trägt `aria-current="page"`. AK 4 erlaubt „bzw. Indikator“.
3. **CORS für die Prüfseite:** Damit `<vos-topbar>` auf `selftest-test2345.localhost` ihre Daten ohne Konsolenfehler bekommt, steht der Prüfhost im Testkern als Modul der Leiste mit dem Recht `selftest.hidden`, das niemand hat: CORS ja, keine Kachel (Imkerei-Abläufe unverändert, Test prüft es).
4. **„Schließen“** ist ein Textknopf im Kopf der „Mehr“-Fläche (beide Layouts); Escape und Klick daneben schließen ebenfalls.
5. `vos-nav-navigate` wird nur bei einfachem Linksklick ausgelöst; Mittelklick kommt in Browsern als `auxclick` und wird ohnehin nicht abgefangen.
6. Pfeiltasten wandern in der „Mehr“-Liste (wie im Raster der Leiste); in der Bar/Rail selbst gilt die normale Tab-Reihenfolge.

Umgebung: Auf diesem Rechner fehlt das Docker-Plugin `buildx`; `scripts/browsercheck` setzt `DOCKER_BUILDKIT=1`, der Bau scheiterte daher mit Exit 2. Für die Läufe lag ein Shim `docker` (setzt `DOCKER_BUILDKIT=0`, ruft `/usr/bin/docker`) nur im Scratchpad vorn im `PATH` – keine Änderung am System oder am Repository. Der Legacy-Builder beachtet `Dockerfile.dockerignore` nicht (größerer Kontext), die Images sind sonst gleich. Container `vos-test-core`/`vos-test-imkerei` wurden nicht angefasst, kein Prune.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `nav.v1.js` (~17 KB, gzip 6,4 KB) enthält über `i18n.ts` auch die Texte der Leiste; bewusst geteilt wie in der Spec gefordert.
- `readEntries` nimmt nur direkte `<a>`-Kinder; verschachtelte Links (etwa in `<div>`) erscheinen nicht.
- Mehrere `<vos-nav>` auf einer Seite sind nicht vorgesehen (die Variablen auf `<html>` gelten global).
- Bar-Beschriftungen kürzen mit Ellipse (eine Zeile, M3), in der Rail umbrechen sie.
