# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Stille Anmeldung (`internal/session/oidc.go`): `silent` steht nur im serverseitigen `pending` und wird nicht aus dem Callback gelesen. `login_required` wird erst nach der Prüfung von Login-Cookie, `state` und `iss` ausgewertet, ein gefälschter Callback kann also keine Weiterleitung auslösen. `login_required` führt nur bei stiller Anmeldung zu 302 `/login` (sichtbar, ohne `silent`). Eine sichtbare Anmeldung und andere Fehler (`interaction_required`, `consent_required` …) enden auf der Fehlerseite. Dadurch entsteht serverseitig keine Schleife (Test `TestSilentSignIn`).
- Schleifenschutz im Client (`renew.ts`, `session.tsx`): ein Versuch je Tab in 2 Minuten (`imkerei.renew.at`). Ein zweiter 401 führt zu `expired`. `renewing` verhindert doppelte Weiterleitungen. Ein verborgener Tab wartet auf `visibilitychange`. `signedOut` liegt in localStorage, wird vor `POST /logout` gesetzt, wirkt über das `storage`-Event auch in anderen Tabs und wird erst nach einem erfolgreichen `/api/me` gelöscht.
- Open Redirect: Der Server leitet nach dem Callback fest auf `/` (303). Es gibt keinen Rücksprung-Parameter. Die Route aus sessionStorage prüft `isAppRoute` (Allowlist-Regex, 256 Zeichen, erstes Segment nicht reserviert, ohne Rücksicht auf Groß/Klein) und steuert sie nur über `navigate()` des Routers an. `//evil`, `/\evil`, `https://…`, `/login`, `/api/x` → `null` (vitest). `location` verwendet nur `navigate.ts`, abgesichert durch `no-fixed-colors.test.ts`.
- SPA-Fallback (`internal/webui/webui.go`): `/api /vos /login /callback /logout /oidc` sind nach `path.Clean` reserviert, ebenso Dotfiles, Nicht-GET/HEAD und fehlende Dateien mit Endung oder unter `assets/` → 404 JSON. Die spezifischeren Mux-Muster haben Vorrang. Unbekannte `/api/*` liefern ohne Sitzung nur `not_found`, sonst nichts. Ein Pfad-Traversal ist über `embed.FS`/`fs.Sub` nicht möglich.
- Caching und Header: `index.html` und Shell mit `no-store`, `assets/*` `immutable`, sonst `no-cache`. `nosniff` auf allen Antworten. `/api/*` und `/vos/*` behalten `no-store` aus `logged`. Die Shell enthält keine Daten.
- CSP-Verträglichkeit: `assetsInlineLimit: 0`, kein Inline-Skript in `index.html`, kein `innerHTML` (Test). Das Skript der Leiste wird nur über `coreOrigin` geladen (http/https, ohne Userinfo, Query und Fragment). `core_url` stammt aus der Konfiguration (`VOS_OIDC_ISSUER`) und nicht aus einer Eingabe.
- Zugriff: `/api/me` verlangt weiterhin eine Sitzung (401 ohne). `POST /logout` bleibt an `SameOrigin` gebunden, und `request()` schickt nur `same-origin`-Credentials an das eigene Modul.
- Logs: `logged` protokolliert nur Methode, Routenmuster, Status und Dauer. Shell-Pfade erscheinen als `/`. Im Frontend gibt es kein `console.*`. Die neue Warnung gibt es nicht, `fail` loggt nur feste Gründe.
- Browser-Speicher: nur Zeitstempel, Route (nur IDs, keine Namen) und das Kennzeichen „abgemeldet“. Name und Rechte liegen nur im React-Zustand. Damit gibt es keine neue Datenart, und `/vos/export`, `/vos/erase` und `/vos/records` bleiben unberührt.
- Lieferkette: Die Node-Stufe hat denselben Digest wie beim Chat (`node:22-alpine@sha256:0a7108bf…`). Die Go-Stufe bleibt per Digest gepinnt. `pnpm install --frozen-lockfile`. Im Lockfile kommt nur ein neuer Importer hinzu, mit denselben Versionen wie beim Chat und keinen neuen Paketen. Das statische Verzeichnis des Hosts wird vor dem `COPY --from=web` gelöscht. Die Dockerignore-Allowlist schließt `node_modules` und Tests aus.
- Härtung des Containers: unverändert `scratch`, `USER 65532:65532`, ohne Shell. Laut Build läuft er mit `--read-only`.
- Dev-Proxy nur für `pnpm dev`, Standardziel ist Loopback.
- Tests: `go test ./modules/imkerei/...` grün, vitest `web/imkerei` 104/104 grün.

Urteil: OK
