# UI-Review Runde 1

## Befunde

Die Änderung betrifft ausschließlich `core/internal/auth`, `core/internal/access`, `core/internal/webui` (Go-Server) und `docs/konfiguration.md`. `web/` wird nicht angefasst (laut `build.md` und Diff bestätigt) – keine HTML-, CSS- oder Komponentenänderung, keine Material-3-Token-, Responsive-, Kontrast- oder i18n-relevanten Dateien.

Geprüft wurde zusätzlich gezielt der neue `Cache-Control: no-store` für `index.html` (`core/internal/webui/webui.go`), wie gewünscht, auf Auswirkung auf PWA/Offline und Laden der Oberfläche:

1. [niedrig] `core/internal/webui/webui.go:26,49,66` – `no-store` statt bisher `no-cache` auf der App-Shell (`/`, `/index.html`, SPA-Fallback, bereinigte Traversal-Pfade). Im Repo gibt es weder einen Service Worker noch ein Web-App-Manifest (`find web -iname "*manifest*" -o -iname "*service-worker*" -o -iname "*sw.*"` → keine Treffer; kein `vite-plugin-pwa`/`workbox` referenziert). Es existiert also noch keine echte Offline-Fähigkeit, die durch die Header-Änderung regressieren könnte: Schon `no-cache` verlangte vor jeder Navigation eine Revalidierung beim Server: ohne Netz scheiterte das Laden der Shell bereits vorher. `no-store` verschärft das nur dahin, dass der Browser die Antwort gar nicht erst ablegt (inkl. Verhinderung des Zurück/Vor-Caches, bfcache) – das ist genau der in `spec.md` beschriebene Zweck (keine alte angemeldete Seite nach „Zurück"). Assets unter `/assets/*` bleiben `immutable`/langfristig cachebar, `robots.txt` & Co. bleiben `no-cache`; die eigentliche Offline-Fähigkeit von Assets ist also unverändert. Es gibt daher keinen funktionalen Rückschritt beim Laden oder einer künftigen Offline-Strategie – nur der Hinweis, dass eine spätere PWA/Service-Worker-Einführung diesen Header kennen und ggf. eine eigene Offline-Fallback-Seite für die Navigationsanfrage vorsehen müsste, falls echte Offline-Nutzung gewünscht wird. Kein Handlungsbedarf in dieser Runde.
2. [niedrig] Keine externen Schriften/CDNs werden durch diesen Diff eingeführt oder entfernt; nicht betroffen.

Keine Befunde mit „hoch“ oder „mittel“.

Urteil: OK
