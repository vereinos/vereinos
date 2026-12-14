# Imkerei 2a: Gerüst der Oberfläche

## Ziel
Wer die Imkerei öffnet, sieht heute nur eine Platzhalterseite aus Go. Danach liefert das Modul eine eigene React-Oberfläche (Workspace-Paket `web/imkerei`) mit der oberen Leiste des Kerns, Farben aus `web/ui` und Texten de/en aus. Nach einer Stunde läuft die Sitzung ab, und die Oberfläche erneuert sie still. Auf diesem Gerüst bauen 2b–2q die Fachseiten auf.

## Umfang
- **`web/imkerei`** (`@vereinos/imkerei`), nach dem Vorbild von `web/chat`: `package.json` mit denselben Versionen wie beim Chat und nur `react`, `react-dom`, `react-router`, `i18next`, `react-i18next`, `@vereinos/ui` (dazu dieselben devDependencies; `lucide-react` nur, wenn die Startseite ein Symbol braucht). Dazu `tsconfig.json`, `index.html`, `vite.config.ts` mit `cleanOutDir`, `assetsInlineLimit: 0` und Ausgabe nach `modules/imkerei/internal/webui/static`. Der Dev-Server läuft auf Port 5175 und leitet `/api /login /callback /logout` an `VOS_IMKEREI_DEV_SERVER` weiter (Standard `http://127.0.0.1:8080`).
- `public/manifest.webmanifest` (Name „Imkerei“, `start_url`/`scope` `/`, `display: standalone`) und ein eigenes `public/icon.svg`.
- `src/main.tsx`: `applyTheme(DEFAULT_SEED, hell/dunkel)` und Reaktion auf einen Wechsel des Farbschemas, Sprache aus `navigator.languages`, `I18nextProvider`, `RouterProvider`.
- `src/i18n.ts` und `src/locales/{de,en}.json`: Texte liegen im Bundle, Rückfall auf `de`.
- `src/routes.tsx`: React Router im Data-Modus (`createBrowserRouter`) mit **einer** Routentabelle, die ein Layout (obere Leiste, `<Outlet>`) enthält. Kinder sind in 2a nur `index` (Startseite) und `*` (Seite „nicht gefunden“). Die späteren Pfade folgen Stockkarte (`/apiaries`, `/apiaries/:id`, `/hives/:id` …) und kommen als weitere Kinder dazu, mit `lazy`.
- `src/lib/topbar.ts`: übernommen aus dem Chat (`coreOrigin`, `loadTopbar`). Die Komponente `TopBar` setzt `<vos-topbar current="imkerei" app-name=… lang=…>`.
- `src/lib/api.ts`: kleiner `fetch`-Helfer mit `credentials: 'same-origin'` und `ApiError(status)`, dazu `me()` für `GET /api/me` → `{name, rights, core_url}`.
- `src/lib/renew.ts` und `src/lib/session.tsx`: stille Erneuerung wie beim Chat. Bei 401 geht es nach `/login?silent=1`, höchstens ein Versuch je Tab in 2 Minuten (`imkerei.renew.at` in sessionStorage). Ist der Tab verborgen, wartet die Erneuerung auf `visibilitychange`. Die Route für den Rücksprung liegt nur in sessionStorage und wird nach der Rückkehr sofort gelöscht. „Abgemeldet“ steht in localStorage (`imkerei.signedOut`) und verhindert jede Erneuerung, bis die nächste Anmeldung gelingt. Zustände: `loading | ready | expired | signed-out | failed`, jeweils mit eigener Anzeige und dem Knopf „Anmelden“ (`/login`).
- **Startseite** (leer): Begrüßung mit Namen, Hinweis „Die Seiten folgen“ und Knopf „Abmelden“. Der Knopf setzt erst `signedOut`, schickt dann `POST /logout` per `fetch` und zeigt danach den Zustand `signed-out`.
- **Tests (vitest)**: `no-fixed-colors.test.ts` (wie beim Chat, auch das Verbot von `innerHTML`), `topbar.test.ts`, `renew.test.ts`, `i18n.test.ts` (de und en haben dieselben Schlüssel) und ein Test für die Sitzung (401 → Erneuerung; zweiter 401 → `expired`; `signedOut` → keine Erneuerung).
- **Go `modules/imkerei/internal/webui`**: Kopie von `modules/chat/internal/webui` samt Tests, mit Paketkommentar „copied from chat, to be merged into sdk/“. `reserved` umfasst zusätzlich `/oidc`, also `/api /vos /login /callback /logout /oidc`. Dazu `static/.gitkeep` und Einträge in `.gitignore`.
- **`internal/api`**: Statt `GET /{$}` → `s.home` gilt `mux.Handle("/", webui.Handler())`, und `home` entfällt. `Config.CoreURL` (öffentliche Adresse aus `VOS_OIDC_ISSUER`, setzt `cmd/imkerei`) erscheint in `/api/me` als `core_url`. `ui.PageHome` bleibt bis 2q im Paket `ui`. Die Seiten für Abmelden und Fehler bleiben ebenfalls.
- **`internal/session`**: `Login` liest `silent=1`, speichert das im `pending` und setzt dann `prompt=none`. Antwortet der Kern in `Callback` bei einer stillen Anmeldung mit `error=login_required`, leitet das Modul nach `/login` weiter (dann sichtbar, ohne `silent`); andere Fehler zeigen wie bisher die Fehlerseite. Nach Erfolg geht es weiter fest auf `/`, und es gibt keinen Rücksprung-Parameter am Server.
- **Dockerfile**: Node-Stufe wie beim Chat (gleicher Digest, `--filter "@vereinos/imkerei..."`, die Dateien einzeln kopiert), die Go-Stufe übernimmt nur das frische `static`. `Dockerfile.dockerignore` wird als Allowlist um `web/*` erweitert, ohne Tests und `node_modules`.
- `web/pnpm-workspace.yaml` (+`imkerei`), Script `build` in `web/package.json` (+`pnpm --filter @vereinos/imkerei build`), `pnpm-lock.yaml` aktualisiert.
- **README** des Moduls: Stand 2a, Tabelle Aufbau (`internal/webui`, `web/imkerei`), Abschnitt „Entwicklung“ (`pnpm dev`, Port, Umgebungsvariable), stille Erneuerung, Image mit Node-Stufe.
- `./scripts/check`: läuft bereits `pnpm -r typecheck` und `pnpm -r test` über den Workspace und nimmt das neue Paket damit automatisch auf. Das Skript ändert sich nicht. Zu prüfen ist nur, dass die Tests im Lauf erscheinen.

## Nicht im Umfang
Fachseiten, App-Navigation und Stand-Umschalter (ab 2c). Ebenso UI-Bausteine, React Query, zod, Formulare (2b), Service Worker und Offline (2p). PNG-Icons, Vereinsfarbe als Seed, eine eigene CSP des Moduls (erst 2d). Ein gemeinsames SDK-Paket für `webui` und die Anmeldung (eigener Backlog-Eintrag). Keine Kern-Migration, keine neue Modul-Version (2q).

## Akzeptanzkriterien
1. `cd web && pnpm install && pnpm build` erzeugt `modules/imkerei/internal/webui/static/index.html` samt `assets/`. Danach zeigt `git status` keine Änderung (`.gitkeep` bleibt erhalten).
2. `./scripts/check` ist grün und führt die Tests aus `web/imkerei` aus (in der Ausgabe sichtbar).
3. Die Go-Tests für `webui` bestehen (übernommen aus dem Chat und für `/oidc` erweitert): `/`, `/hives/abc` → `index.html` mit `no-store`. Unter `assets/*` gilt `immutable`. `/api/x`, `/oidc/x`, `/vos/x`, `/.gitkeep` und `POST /` → 404 JSON. Fehlt der Build → `ui_not_built`.
4. Ein Test in der API zeigt: `GET /` ohne Sitzung liefert die Shell (200, keine Weiterleitung). `GET /api/me` ohne Sitzung → 401, mit Sitzung → `core_url` gleich dem Issuer.
5. Ein Test für die Sitzung zeigt: `/login?silent=1` leitet mit `prompt=none` weiter, `/login` ohne. Ein Callback mit `error=login_required` auf eine stille Anmeldung → 302 `/login`. Auf eine sichtbare Anmeldung → Fehlerseite, keine Weiterleitung (keine Schleife).
6. Ein vitest-Test für die Erneuerung: Gespeichert und zurückgegeben werden nur Routen nach `^/(?:[A-Za-z0-9_-]+(?:/[A-Za-z0-9_-]+)*)?$` mit höchstens 256 Zeichen, die nicht mit einem reservierten Präfix beginnen. `//evil.example`, `/\evil`, `https://…`, `/login`, `/api/x` → `null`. Ein Ausweg auf eine fremde Adresse ist damit ausgeschlossen.
7. Ein vitest-Test zeigt: Ein zweiter 401 innerhalb von 2 Minuten führt zu `expired` und nicht zu einer neuen Weiterleitung. Nach „Abmelden“ folgt keine Erneuerung, auch nicht in einem anderen Tab (localStorage).
8. Die Tests `no-fixed-colors` und `i18n` (gleiche Schlüssel de/en) sind grün. Alle Texte der Startseite und der Zustände kommen aus i18n.
9. `docker build -f modules/imkerei/Dockerfile .` baut. Das Image liefert unter `/` die Oberfläche aus und läuft weiterhin mit `--read-only`.
10. Ablauf von Hand unter Docker Desktop: Modul öffnen → obere Leiste mit „Imkerei“ markiert, Name auf der Startseite. Die Sitzung im Speicher löschen (Neustart des Containers) und neu laden → stille Anmeldung ohne Klick, zurück auf derselben Route.

## Sicherheit & Datenschutz
- Die Shell enthält keine Daten und liegt deshalb ohne Sitzung aus. Alle Daten kommen nur über `/api` mit Sitzungs-Cookie. Die CSP setzt der Ingress (`default-src 'self'`), deshalb gibt es keine `data:`-URIs, kein Inline-Skript und kein `innerHTML`. Das Skript der Leiste kommt nur von einer geprüften `http(s)`-Kernadresse.
- Kein Open Redirect: Der Server leitet nach dem Callback immer auf `/`. Die Rücksprung-Route liegt nur im eigenen sessionStorage, wird per Allowlist geprüft und mit dem Router angesteuert, nicht über `location`.
- Schutz vor Schleifen: ein stiller Versuch je Tab in 2 Minuten. `login_required` führt zur sichtbaren Anmeldung, nicht zu einer neuen stillen. Nach Abmelden gibt es keine Erneuerung.
- Im Browser-Speicher liegen nur ein Zeitstempel, eine Route und die Markierung „abgemeldet“: kein Name, keine Rechte, keine Fachdaten. Name und Rechte bleiben nur im React-Zustand. Damit gibt es keine neue Datenart und keine neue Löschfrist, und `/vos/records` bleibt unverändert.
- `POST /logout` bleibt an `Origin` gebunden. Modulgrenze: Die Oberfläche spricht nur mit dem eigenen Modul und lädt `topbar.v1.js` vom Kern, sonst nichts. Neue npm-Abhängigkeiten gibt es nur aus dem Workspace (dieselben Versionen wie beim Chat).

## Bedienung
Es gibt keinen Assistenten (daher entfällt „Später“/„Jetzt nicht“). Die Startseite und die Zustände (lädt, Sitzung abgelaufen, abgemeldet, Fehler) haben Texte in de/en über i18n und nutzen nur M3-Tokens. Auf dem Handy ist die Seite lesbar (viewport, `viewport-fit=cover`).

## Vorbild
Chat (`web/chat`, `modules/chat/internal/webui`, `modules/chat/internal/login`, Dockerfile): Wir übernehmen das Muster für Shell und Caching, die stille Erneuerung mit Schleifenschutz und den Docker-Build mit Node-Stufe. Von Stockkarte (`apps/frontend/src/routes.ts`) übernehmen wir die Layout-Route mit Kindern und die Pfadnamen, nicht aber den Framework-Modus von `@react-router/dev`.

## Später
Die Platzhalterseite `ui.PageHome` entfernen (2q). `webui` und die stille Anmeldung mit dem Chat ins SDK ziehen. Vereinsfarbe als Seed vom Kern übernehmen. PNG-Icons und Service Worker (2p).
