# Entscheidung
Geprüft: Spec weitgehend erfüllt. Kriterien 1–5, 7 und 8 sind laut build.md und Reviews belegt. Kriterium 6 (manuell im Browser) haben Builder und UI-Review per Chromium nachgewiesen, Kriterium 2 unter Windows Git Bash ist aber nicht belegt. `./scripts/check` habe ich selbst grün laufen lassen: gofmt, vet, Go-Tests inkl. `webui` und `server`, Manifeste und Web-Schritt (ui 16/16, app 53/53). Runde 2: Code OK, Security OK, UI OK, UX OK. Der UI-Befund aus Runde 1 (unsichtbarer Fokusring) ist behoben und durch `focus-ring.test.ts` abgesichert.
Berührt:
- Neue Abhängigkeiten: kompletter npm-Stack in `web/package.json`, `web/app/package.json`, `web/ui/package.json` und `web/pnpm-lock.yaml` (1749 Zeilen), außerdem `packageManager: pnpm@12.14.0`.
- Deployment/Build/Release: Das Binary bettet `core/internal/webui/static/` ein (`//go:embed all:static`), sein Inhalt hängt also davon ab, ob vorher `pnpm build` lief. Dazu kommen `scripts/check` (neuer Web-Schritt) und `go.mod` (`ignore ./web`).
- HTTP-Oberfläche des Kerns: `core/internal/server/server.go` hängt einen Catch-all `GET /` an `webui.Handler()`. Die Abgrenzung zu `/vos` und `/api` steckt in `core/internal/webui/webui.go` und betrifft künftiges Routing bzw. den Ingress.
Begründung: Technisch ist der Job sauber. Alle Prüfungen sind grün, alle Reviews der letzten Runde sagen OK, und es sind nur Pakete aus der erlaubten Liste der Spec drin. Der Job bringt aber eine ganze neue Lieferkette ins Repo (npm/pnpm, Lockfile) und ändert, was im Kern-Binary steckt und wie es gebaut wird. Beides fällt unter „neue Abhängigkeiten“ und „Deployment“ und muss deshalb ein Mensch freigeben.
Für den Menschen:
- `web/app/package.json`, `web/ui/package.json`, `web/pnpm-lock.yaml`: Lieferkette freigeben. Zu prüfen sind Versionen und Lizenzen sowie ob der Lockfile nur erwartete Transitive enthält (react-router bleibt bewusst auf 7.x, typescript auf 5.9.3). `@testing-library/react` wurde nicht genutzt.
- `core/internal/webui/webui.go`: SPA-Fallback und reservierte Präfixe (`/vos`, `/api`). Ist die Liste vollständig für künftige Endpunkte (z. B. MCP, Modul-Proxy)? Passt 503 + `no-store` für die Hinweisseite „Oberfläche nicht gebaut“?
- `core/internal/server/server.go`: `mux.Handle("GET /", ...)` als Catch-all. Stimmt das mit `docs/architektur.md` und dem geplanten Ingress überein?
- Release/Build: Ohne `pnpm build` landet ein Binary ohne UI (nur Hinweisseite) im Release. Der Release-/CI-Prozess braucht einen Node-Schritt, laut Spec „Später“. Klären, ob das bis dahin so in Ordnung ist.
- `scripts/check` und `go.mod` (`ignore ./web`, Merge-Konflikt mit kern-speicher erwartet, trivial).
- Kriterium 2 unter Windows Git Bash ist nicht belegt. Bei Bedarf einmal `pnpm install --frozen-lockfile && pnpm build` unter Windows ausführen.
Entscheidung: MENSCH
