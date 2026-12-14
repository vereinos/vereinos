## Runde 1
Status: FERTIG
Commits: b0a87e0 Add web UI scaffold with M3 tokens, embedded in vos-core
Geändert:
- `core/internal/webui/webui.go` (+ `_test.go`, `static/.gitkeep`): neues Paket; `//go:embed all:static`, `Handler()` über `fs.Sub`, intern `newHandler(fs.FS)`; `/assets/*` immutable, sonstige Dateien und `index.html` `no-cache`; SPA-Fallback nur für Pfade ohne Endung außerhalb von `/vos`, `/api`, `/assets`; Punktdateien (`.gitkeep`) → 404; ohne `index.html` eine CSP-taugliche Hinweisseite (de + en, Status 503, `no-store`, ohne Pfade/Version). Tabellengetriebene Tests mit `fstest.MapFS`.
- `core/internal/server/server.go`: `mux.Handle("GET /", webui.Handler())`; `server_test.go`: `TestUnknownPathAndMethod` auf `/vos/nope` und `/assets/fehlt.js` (404) sowie `POST /vos/health` (405) umgestellt, neuer Test für Sicherheits-Header auf UI-Antworten.
- `go.mod`: `ignore ./web`, damit `./...` nicht in `web/node_modules` sucht.
- `.gitignore`: `/core/internal/webui/static/*` außer `.gitkeep`.
- `scripts/check`: Schritt `web` (typecheck und test getrennt aufgerufen, damit `set -e` greift), sonst „→ web: übersprungen (pnpm/node_modules fehlt)“.
- `web/` (`package.json`, `pnpm-workspace.yaml`, `pnpm-lock.yaml`, `.npmrc` mit `save-exact=true`): Workspace mit den Paketen `ui` und `app`; Skripte `dev`, `build`, `test`, `typecheck` rufen nur pnpm, vite, vitest und tsc auf (kein `rm`/`cp`/Env).
- `web/ui`: `theme.ts` (`DEFAULT_SEED`, `COLOR_ROLES`, `buildTheme` mit `SchemeTonalSpot`, Kontrast 0, `applyTheme` per CSSOM plus Klasse `dark` und `color-scheme`); `tokens.css` (shadcn-Variablen → M3-Rollen, `@theme inline` für shadcn- und M3-Farbutilities, M3-Typo-Skala `text-display-large` … `text-label-small`, Formen `rounded-extra-small` … `rounded-extra-large`, Systemschriften, Breakpoints `medium` = 600 px und `expanded` = 840 px nach den M3-Fenstergrößen); `components/button.tsx` + `lib/utils.ts` (`cn`); `components.json`.
- `web/app`: `vite.config.ts` (Ausgabe nach `core/internal/webui/static`, `emptyOutDir: false` + Plugin, das bei `buildStart` alles außer `.gitkeep` löscht, `assetsInlineLimit: 0`, Proxy `/vos` → `127.0.0.1:8300`, vitest-Konfiguration); App-Rahmen mit einem `<nav>` (Bar unten < 600 px, Rail links ab 600 px), Ziele als Datenarray `DESTINATIONS`, Einstellungsmenü (Farbschema System/Hell/Dunkel, Sprache de/en, `localStorage`-Schlüssel `vereinos.settings`), Startseite mit Kernstatus (lädt / ok mit Version / Fehler mit „Erneut versuchen“, 10 s Zeitlimit), Seite „Nicht gefunden“, Sprunglink, `locales/{de,en}.json`.
- `CONTRIBUTING.md` Abschnitt „Oberfläche“, `CLAUDE.md` Befehle.

Prüfungen: `./scripts/check` – grün, mit Node (inkl. Web-Schritt: ui 16 Tests, app 46 Tests) und ohne Node. Zusätzlich:
- Frischer Klon des Branches (nur `.gitkeep` in `static/`), PATH ohne Node: `./scripts/check` grün mit „→ web: übersprungen …“, `go build ./core/cmd/vos-core` gelingt.
- `rm -rf node_modules && pnpm install --frozen-lockfile && pnpm typecheck && pnpm test && pnpm build` grün; danach `git status` sauber. Ein zweiter Build löscht veraltete Dateien in `static/`, `.gitkeep` bleibt erhalten.
- Build-Ausgabe: JS 439 kB, **gzip 133 kB** (≤ 200 kB), CSS gzip 4,5 kB. Im Bundle stehen keine externen URLs, die geladen werden (nur XML-Namensräume und Links in Fehlermeldungen), und keine `data:`-URIs als Assets.
- Kern-Binary im Container gebaut (linux/amd64, statisch, entspricht dem Host), lokal mit `VOS_ADDR=127.0.0.1:<freier Port>` gestartet: `/` → 200 HTML mit `no-cache` und CSP; `/vos/health` → `{"status":"ok","version":"dev"}`; `/mitglieder` → 200 HTML; `/assets/index-*.js` → 200 `immutable`; `/assets/fehlt.js` und `/vos/nope` → 404; `POST /vos/health` → 405. Prozess danach beendet, Binary entfernt.
- Im eingebauten Browser gegen den laufenden Kern: bei 1024 px eine Rail links, bei 360 px eine Bar unten, keine horizontale Scrollleiste. Dunkel und English wirken sofort und sind nach dem Neuladen noch aktiv. Die Konsole ist leer (keine CSP-Verstöße), und im Netzwerk gibt es nur Anfragen an den eigenen Ursprung.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abhängigkeiten / Versionen:** Alle exakt gepinnt. `react-router` steht bewusst auf 7.18.4 (wie Stockkarte, deklarativer Modus bewährt) und nicht auf 8.x. `typescript` steht auf 5.9.3 (wie Stockkarte) statt 7.x. `packageManager: pnpm@12.14.0` steht in `web/package.json` (Corepack).
- **`@testing-library/react` nicht verwendet:** Version 16 braucht das Peer-Paket `@testing-library/dom`, und das steht nicht auf der Liste der erlaubten Pakete. Die Tests rendern deshalb mit `react-dom/client` und `act`; der kleine Helfer liegt in `web/app/src/test/render.tsx`. `react`/`react-dom` sind in `web/ui` als devDependencies eingetragen (für die Button-Tests), `react` außerdem als Peer.
- **material-color-utilities 0.4.0** enthält einen ESM-Import ohne Dateiendung, an dem Node scheitert. In vitest wird das Paket deshalb über `server.deps.inline` von Vite transformiert; der Vite-Build ist nicht betroffen.
- **Hinweisseite mit 503** statt 200: Die Oberfläche fehlt wirklich, und so cacht nichts die Seite als gültige App. `/vos/health` bleibt davon unberührt.
- **`/index.html`** wird direkt mit `no-cache` ausgeliefert, ohne Weiterleitung. Nicht gehashte Dateien außerhalb von `/assets` (heute keine) bekommen ebenfalls `no-cache`.
- **Nicht typgeprüft:** `vite.config.ts` und `web/ui/vitest.config.ts` laufen nicht durch `tsc`, weil `@types/node` nicht erlaubt ist. Vite lädt die Dateien zur Laufzeit; Build und Tests decken sie ab.
- **Kriterium 7** sichert zusätzlich ein vitest-Test ab (`web/app/src/no-fixed-colors.test.ts`): Er prüft per `import.meta.glob` alle Quelldateien der App auf `#hex`, `rgb(`/`hsl(`/`oklch(` und Tailwind-Palettenklassen. `web/ui/src/tokens.css` enthält ebenfalls keine Farbwerte. Die einzige feste Farbe ist `DEFAULT_SEED` in `web/ui/src/theme.ts`, so wie die Spec es vorsieht.
- **Einstellungsmenü:** Es ist ein nicht modales Panel (`role="dialog"`) mit nativen Radio-Gruppen in `fieldset`/`legend`. Beim Öffnen springt der Fokus auf die gewählte Option, Escape schließt es und gibt den Fokus an den Auslöser zurück, ein Klick daneben schließt es ebenfalls. Alle Bedienelemente sind mindestens 48 px hoch. Ein Favicon gibt es nicht (wäre eine feste Farbe), der Browser hat im Test auch keins angefragt.
- **Merge-Hinweis:** `go.mod` wird parallel von kern-speicher geändert. Hier kommt nur der `ignore ./web`-Block am Ende dazu, der Konflikt ist also trivial. `main.go` ist unverändert.

## Runde 2
Status: FERTIG
Commits: 36b1d8d Restore visible keyboard focus ring on buttons and navigation
Geändert:
- `web/ui/src/components/button.tsx`, `web/app/src/components/nav-styles.ts`: `outline-none` entfernt (es setzte `--tw-outline-style: none`, das `focus-visible:outline-3` mitlas), dafür `focus-visible:outline-solid` ergänzt. Ohne Tastaturfokus gibt es keinen Ring; bei einem Mausklick greift `:focus-visible` nicht.
- `web/app/src/components/settings-menu.tsx`, `app-shell.tsx` (Sprunglink): Stil `outline-solid` ebenfalls ausdrücklich gesetzt, damit jeder Fokusring unabhängig vom Startwert der Variable ist. `<main>`: `outline-none` → `focus:outline-hidden`, damit im Forced-Colors-Modus ein Ring bleibt.
- `web/app/src/focus-ring.test.ts` (neu): Der Test sucht alle String-Literale in `web/app/src` und `web/ui/src`, die per Fokus-Variante eine Outline-Breite setzen (heute 4 Stück: Button, Nav-Ziel/Einstellungen-Auslöser, Radio-Option, Sprunglink). Jedes davon kompiliert er mit dem echten Tailwind-Compiler (`compile` aus `tailwindcss` plus `tokens.css`). Aus der Ausgabe ermittelt er, welche `outline-style` und `outline-width` das fokussierte Element bekommt, und löst dabei `var(--tw-outline-style)` samt `@property`-Startwert auf. Ein Selbsttest zeigt, dass er den Fehler erkennt (`outline-none focus-visible:outline-3` → `none`). Zusätzlich ist `outline-none` in allen Quellen verboten. Gegenprobe: Mit dem Stand aus Runde 1 schlagen 3 von 7 Tests fehl.

Prüfungen: `./scripts/check` – grün, mit Node (ui 16 Tests, app 53 Tests) und ohne Node (PATH ohne node22, „→ web: übersprungen …“). `pnpm -C web build` – grün, JS gzip 133,04 kB, CSS gzip 4,62 kB. `git status` danach sauber.
Abschluss im eingebauten Browser (Chromium) auf dem Build per `vite preview`, mit echten Tab-/Shift+Tab-Tasten, gemessen über `getComputedStyle(document.activeElement)`:
- 1024 px (Rail): Sprunglink, „Start“, „Einstellungen“, „Erneut versuchen“, Schließen-Knopf im Einstellungsmenü und die Radio-Option jeweils `solid 3px`, Ring im Screenshot sichtbar.
- 375 px (Bar): „Start“, „Einstellungen“ und „Erneut versuchen“ jeweils `solid 3px`, keine horizontale Rolle.
- Nach einem Mausklick erscheint kein Ring (`:focus-visible` greift nicht). `<main>` hat nach dem Sprunglink `outline-style: none`.

Review-Punkte:
- UI 1 [hoch], Fokus unsichtbar: behoben, siehe oben, abgesichert durch `focus-ring.test.ts`.
- Code 1 [niedrig], Glob in `no-fixed-colors.test.ts`: nicht übernommen. Der Glob `./**/*.{ts,tsx,css}` schließt nur `*.test.*` aus. `src/test/render.tsx` und `src/test/setup.ts` werden also schon geprüft, der Befund trifft nicht zu.
- Code 2 [niedrig], `isFile` und `Open` getrennt: nicht übernommen. `embed.FS` ist unveränderlich, eine Race-Condition ist nicht möglich, und der Reviewer sieht ebenfalls keinen Handlungsbedarf.
- UX 1 [niedrig], deutsche Skip-Meldung in `scripts/check`: nicht übernommen, weil die Spec genau diesen Wortlaut vorgibt („→ web: übersprungen (pnpm/node_modules fehlt)“).
- UX 2 [niedrig], „Kern“ als Fachbegriff: nicht übernommen, weil der Text wörtlich dem Beispiel aus der Spec entspricht. Sinnvoll für einen späteren Feinschliff der Texte.
- Begründung zur Testwahl: Die Spec schließt Playwright aus („Nicht im Umfang“), deshalb gibt es keinen Browser-Test als neue Abhängigkeit. Der Test nutzt nur das vorhandene Dev-Paket `tailwindcss`, prüft also gegen das, was Tailwind wirklich erzeugt, und nicht gegen eine Liste von Klassennamen. Die Kaskade bildet er vereinfacht nach: Basisregeln, danach Fokusregeln, Media-Queries bleiben außen vor.

Hinweise für Reviewer:
- Bisherige Schwäche, nicht Teil dieser Runde: Nach „Erneut versuchen“ wird der Knopf während des Ladens ausgeblendet, und der Fokus fällt auf `<body>`. Das lässt sich in einem Folgejob ändern (Knopf stehen lassen und `disabled`/`aria-busy` setzen, oder den Fokus auf den Statusbereich legen).
- `focus-ring.test.ts` erkennt Fokus-Klassenlisten nur in String-Literalen. Klassen, die per Template-Interpolation zusammengesetzt werden, deckt der Test nicht ab. Heute gibt es keine solchen.

## Merge mit main
Status: FERTIG
Commits: ae2ba87 Merge branch 'main' into factory/web-grundgeruest-d2b6
Konflikt: nur `go.mod`. Aufgelöst, indem beide Seiten erhalten bleiben: der `ignore ./web`-Block dieses Branches (samt Kommentar) und `require modernc.org/sqlite v1.61.0` mit den indirekten Abhängigkeiten aus main (Job kern-speicher). `go.sum` kam konfliktfrei aus main.
Automatisch gemergt, geprüft: `core/cmd/vos-core/main.go` (config.Load, Startprotokoll aus main) hat dieser Branch nicht verändert. Die Web-UI hängt weiter am `server`-Paket bzw. an `core/internal/webui`, es gibt also keine inhaltliche Überschneidung. `core/internal/config`, `core/internal/store`, `docs/architektur.md` (Absatz Datenhaltung), `docs/konfiguration.md` und `factory/backlog.md` sind neu aus main bzw. berühren keine Stelle dieses Branches.
Prüfungen: `./scripts/check` – grün, mit Node (PATH um node22 ergänzt): gofmt, vet, Go-Tests inkl. config/store/webui, Modul-Manifeste, web typecheck, ui 16 Tests, app 53 Tests. Danach `.cache/` entfernt, `git status` sauber.
Hinweise für Reviewer: Im WT liegt noch gitignortes UI-Build-Ergebnis aus einer früheren Runde (`core/internal/webui/static/index.html`, `static/assets/`, Stand 10:57). Das stammt nicht aus dem Merge. Die `node_modules` unter `web/` bleiben für die Web-Prüfungen liegen.
