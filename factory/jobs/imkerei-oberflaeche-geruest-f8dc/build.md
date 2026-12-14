## Runde 1
Status: FERTIG (ERFOLGREICH)
Commits: 778395c imkerei: serve a React shell with silent session renewal
Geändert:
- `web/imkerei/` (neu, `@vereinos/imkerei`): package.json mit den Versionen des Chats (ohne `lucide-react`, die Startseite braucht kein Symbol), tsconfig, index.html (viewport-fit=cover), vite.config.ts (`cleanOutDir`, `assetsInlineLimit: 0`, Ausgabe nach `modules/imkerei/internal/webui/static`, Port 5175, Proxy `/api /login /callback /logout` → `VOS_IMKEREI_DEV_SERVER`, Standard `http://127.0.0.1:8080`), `public/manifest.webmanifest` + eigenes `public/icon.svg` (Wabe)
  - `src/main.tsx`: Theme aus `DEFAULT_SEED` hell/dunkel mit Reaktion auf Schemawechsel, Sprache aus `navigator.languages`, `I18nextProvider`, `SessionProvider`, `RouterProvider`
  - `src/i18n.ts`, `src/locales/{de,en}.json`: Texte im Bundle, Rückfall `de`
  - `src/routes.tsx`: eine Routentabelle (`createBrowserRouter`), Layout mit Kindern `index` (Startseite) und `*` (nicht gefunden)
  - `src/components/`: `layout` (obere Leiste + Outlet bzw. Zustand), `top-bar` (`<vos-topbar current="imkerei" app-name lang core>`), `home`, `not-found`, `session-page` (abgelaufen / abgemeldet / Fehler mit „Anmelden“ → `/login`, bei Fehler zusätzlich „Erneut versuchen“)
  - `src/lib/topbar.ts` (aus dem Chat), `api.ts` (`request` mit `credentials: 'same-origin'`, `ApiError(status)`, `me()`, `logout()`), `renew.ts` (Schlüssel `imkerei.renew.at`, `imkerei.renew.route`, `imkerei.signedOut`; `isAppRoute` mit Allowlist, 256 Zeichen, reservierte erste Segmente), `session.tsx` (`SessionStore` + Provider/Hook: `loading | ready | expired | signed-out | failed`), `navigate.ts` (`goTo`, in Tests ersetzbar)
  - Tests: `no-fixed-colors.test.ts` (Farben, kein `innerHTML`, zusätzlich kein Verlassen über `location` außer in `navigate.ts`), `lib/topbar.test.ts`, `lib/renew.test.ts`, `i18n.test.tsx`, `session.test.tsx`, `layout.test.tsx` – 104 Tests
- `web/pnpm-workspace.yaml`, `web/package.json` (`build` + imkerei), `web/pnpm-lock.yaml` (nur neuer Importer, keine neuen Pakete)
- `modules/imkerei/internal/webui/` (neu): Kopie aus dem Chat mit Paketkommentar „Copied from chat, to be merged into sdk/“, `/oidc` zusätzlich reserviert; Tests übernommen und um `/hives/abc`, `/apiaries`, `/api/x`, `/oidc`, `/oidc/x` erweitert; `static/.gitkeep`
- `.gitignore`: `static/*` der Imkerei ignoriert, `.gitkeep` nicht
- `internal/api/server.go`: `mux.Handle("/", …)` statt `GET /{$}` → `home`; `home` entfernt; `Config.CoreURL`, `Config.UI`
- `internal/api/apiaries.go`: `/api/me` liefert `core_url`
- `cmd/imkerei/main.go`: `CoreURL: cfg.issuer`
- `internal/session/{session,oidc}.go`: `pending.silent`; `silent=1` → `prompt=none`; `login_required` auf stille Anmeldung → 302 `/login`; nach Erfolg weiter fest `/`
- `internal/api/{env_test,signin_test}.go`: `TestHome` → `TestShell` (Shell ohne Sitzung, 200, keine Weiterleitung; Serverpfade nie Shell), `TestSilentSignIn` (neu), `TestSignIn` prüft `core_url == issuer`, `TestSignInOnce` prüft Ziel `/`
- `modules/imkerei/Dockerfile` + `Dockerfile.dockerignore`: Node-Stufe wie beim Chat (gleicher Digest, `--filter "@vereinos/imkerei..."`, Dateien einzeln), Go-Stufe nimmt nur das frische `static`; Allowlist um `web/*` ohne Tests und `node_modules`
- `modules/imkerei/README.md`: Stand 2a, Aufbau (`internal/webui`, `web/imkerei`), Oberfläche, Image mit Node-Stufe, Abschnitte „Entwicklung“ und „Stille Erneuerung“, `/api/me` mit `core_url`

Prüfungen:
- `./scripts/check` – grün, Web-Teil lief wirklich (`imkerei typecheck: Done`, `imkerei test: Test Files 6 passed, Tests 104 passed`).
- `cd web && pnpm install` (pnpm 12.14.0 aus ~/.local/node22/bin) und `pnpm --filter @vereinos/imkerei build`: erzeugt `static/index.html`, `assets/*.js|css`, `icon.svg`, `manifest.webmanifest`; `git status` danach sauber, `.gitkeep` bleibt.
- `docker build -f modules/imkerei/Dockerfile .` – baut. Container mit `--read-only` (tmpfs `/data`): `GET /` → 200 Shell `no-store`, `/hives/abc` → Shell, `/manifest.webmanifest` → `application/manifest+json`, `/api/me` → 503 (Anmeldung im Test nicht eingerichtet). Image danach entfernt.
- Kriterium 10 (Ablauf von Hand unter Docker Desktop mit Kern) nicht durchgeführt – braucht einen laufenden Kern mit OIDC; durch Tests abgedeckt (Go: prompt=none, login_required → /login; vitest: 401 → `/login?silent=1`, Route zurück über den Router).

Review-Punkte: – (Runde 1)

Abweichungen von der Spec:
- `api.Config.UI http.Handler` (nil → `webui.Handler()`): Ohne das wäre Kriterium 4 („GET / ohne Sitzung liefert die Shell, 200“) in CI nicht testbar, weil dort nur `.gitkeep` eingebettet ist und `/` dann `ui_not_built` (404) liefert. Produktiv unverändert `webui.Handler()`.
- Der Sitzungstest aus Kriterium 5 liegt in `internal/api/signin_test.go` (`TestSilentSignIn`), weil dort die Umgebung mit Fake-Kern, Callback und Cookies schon steht; geprüft wird die Logik von `internal/session`.
- „Anmelden“ zeigen die Zustände `expired`, `signed-out` und `failed`; `loading` zeigt nur „Lädt …“ (ein Anmelde-Knopf während des Ladens wäre irreführend). `failed` hat zusätzlich „Erneut versuchen“.
- Reservierte Präfixe der Rücksprung-Route werden segmentweise geprüft (erstes Segment, ohne Groß/Klein), damit `/apiaries` nicht an `/api` scheitert.

Hinweise für Reviewer:
- `POST /login`, `GET /logout` und andere falsche Methoden auf Serverpfaden landen jetzt im Fallback `/` und bekommen von `webui` 404 JSON statt 405 vom Mux. `/vos` und `/api` ohne Schrägstrich leiten wie bisher per 307 auf `/vos/`, `/api/` (Mux-Verhalten).
- `POST /logout` liefert weiter die Server-Seite „Abgemeldet“ (HTML 200); die Oberfläche ignoriert den Rumpf und zeigt ihren eigenen Zustand.
- Das Bundle ist ~487 KB (148 KB gzip), ähnlich wie beim Chat (React, React Router, i18next).
- Nach dem Docker-Test habe ich `docker image prune -f` laufen lassen; das entfernt nur hängende (unbenannte) Images auf dem Rechner.
