# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- **webui** (`modules/finanzen/internal/webui/webui.go`): Kopie von spenden ohne die Style-Hashes. Shell (`/`, `/index.html`, App-Routen) mit `no-store` und eigener CSP `default-src 'self'; script-src 'self' <core>; connect-src 'self' <core>; img-src 'self'; frame-ancestors 'none'`, ohne `unsafe-*` und ohne fremde Hosts. Die Kern-Origin wird über `origin()` auf Schema und Host gekürzt. `assets/*` sind immutable, die übrigen Dateien bekommen die Ingress-CSP. `nosniff` und `Referrer-Policy: same-origin` sind gesetzt (IDs in der Adresse bleiben im Origin). Nur GET/HEAD. `/api`, `/vos`, `/login`, `/callback` und `/logout` samt Unterpfaden fallen nie auf die Shell zurück, Punktdateien liefern 404, `path.Clean` plus `fs.FS` verhindern Path Traversal. Ohne Build kommt `404 ui_not_built`.
- **`/` an die UI statt 404:** Die Shell enthält keine Daten und darf ohne Sitzung ausgeliefert werden. Unbekannte `/api/*` antworten weiter mit `404 not_found` als JSON (`TestUIShell`, `TestVosErrors`). Die Methoden-Routen des Mux haben Vorrang vor `/`.
- **GET /api/me** (`internal/api/ui.go`): Die Route läuft über die Routentabelle mit `finanzen.lesen` (401 ohne Sitzung, 403 ohne Recht). Die Antwort enthält genau `rights`, `coreUrl` (aus der Konfiguration) und `today`, keinen Namen, kein Subject und kein Konto. Das prüft `TestMe`.
- **Rechte serverseitig:** Entwürfe (`/api/drafts*`), Buchen und Storno verlangen `finanzen.buchen`, `POST /api/restore/ack` verlangt `finanzen.abschliessen`. Die Routen sind unverändert aus F1. Die UI blendet nur aus (`lib/rights.ts`). Den Bestätigungsdialog zeigt die UI nur mit `may.close` (`restore-banner.tsx`).
- **Service Worker** (`web/finanzen/public/sw.js`): Er cacht nur die Liste `FILES` aus dem Build. Nicht-GET, fremde Origins und die Server-Pfade gibt er nie an den Cache, Navigationen gehen zuerst ans Netz. Er schreibt keine Antworten nachträglich in den Cache.
- **Client:** Es gibt kein `localStorage`. In `sessionStorage` steht nur ein Zeitstempel der Anmeldung. Kein `dangerouslySetInnerHTML`, kein `innerHTML`, keine `console.*`. Die URLs enthalten nur Konto- und Entwurfs-IDs (mit `encodeURIComponent`) und das Jahr. Fehlertexte kommen aus i18n statt aus der Serverantwort. Anfragen laufen über `lib/api.ts` als same-origin JSON. `vos-nav`-Navigation folgt nur Zielen im eigenen Origin.
- **Lieferkette:** `web/finanzen/package.json` hat dieselben Pakete und Versionen wie `web/spenden`. `pnpm-lock.yaml` bekommt nur den Importer `finanzen` und keine neuen Pakete. Das Node-Image ist per Digest gepinnt, `pnpm install --frozen-lockfile`. Die npm-Pakete stehen in `LICENSE-3RD-PARTY` und in der SBOM.
- **Container:** Die Web-Stufe läuft nur beim Bauen. Das Endimage ist weiter `scratch` mit `USER 65532:65532`. Das statische Verzeichnis kommt nur aus dem frischen Build (`rm -rf`, danach `COPY --from=web`). Die Dockerignore schließt `node_modules`, Tests und Testhilfen aus.
- **DSGVO:** Keine neue Datenart, keine neue Frist, kein neuer Eintrag in `/vos/records`. Das Verarbeitungsverzeichnis ist ergänzt. Der Datenschlüssel der Browserprüfung kommt aus `/dev/urandom` und wird gelöscht (`TestBrowsercheckFinanzen`).
- Tests: `go test` für `webui` und `api` (`TestHandler`, `TestCSP`, `TestMe`, `TestUIShell`, `TestRights`, `TestEmbedded`) sind grün.

Urteil: OK
