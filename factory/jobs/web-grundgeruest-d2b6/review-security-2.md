# Security-Review Runde 2
## Befunde
Keine.
## Ohne Befund geprüft
- **Umfang seit Runde 1 (`36b1d8d`):** `git diff b0a87e0 HEAD` betrifft nur `web/`: Tailwind-Klassenlisten in `app-shell.tsx`, `nav-styles.ts`, `settings-menu.tsx`, `web/ui/src/components/button.tsx` und den neuen Test `web/app/src/focus-ring.test.ts`. `core/`, `webui.go`, der Server, die Security-Header/CSP, Dockerfiles, `scripts/check`, `package.json`, `pnpm-lock.yaml` und `.npmrc` sind unverändert.
- **CSP/XSS:** Die Änderungen tauschen nur statische Utility-Klassen (`outline-solid`, `focus:outline-hidden`). Es gibt keine neuen Inline-Styles, kein `style=`, kein `dangerouslySetInnerHTML` und keine dynamisch aus Eingaben gebauten Klassen. Die CSP `default-src 'self'` bleibt also wirksam.
- **Neuer Test:** Er läuft nur in Vitest und wird nicht vom App-Einstieg importiert, deshalb landet er nicht im Bundle. `import.meta.glob` liest zur Testzeit nur Quelldateien aus dem Repo (`?raw`). Es gibt keine Netzwerkzugriffe, keine Shell und keine Schreibzugriffe. `tailwindcss` (4.3.3, MIT) war schon gepinnte devDependency. `@vereinos/ui/tokens.css` ist ein vorhandener Export des Workspace-Pakets. Die Lieferkette ist damit unverändert.
- **Geheimnisse / DSGVO:** keine Schlüssel oder personenbezogenen Daten im Diff. Es gibt weder neue Speicherorte noch neue Netzwerkaufrufe.
- **Zugriff/Modulgrenzen:** Es gibt keine neuen Endpunkte oder Datenflüsse. Die Bewertung aus Runde 1 gilt weiter.
- **Tests:** `pnpm -C web test` ist grün (ui 16, app 53). Der Arbeitsbaum ist danach sauber. `go test` war hier nicht ausführbar, weil `go` nicht im PATH ist. Da `core/` seit Runde 1 nicht geändert wurde, gilt der grüne Lauf aus Runde 1.
Urteil: OK
