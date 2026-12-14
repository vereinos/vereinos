# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- **Linkfilter** (`web/topbar/src/nav.ts` `sameOriginHref`): Auflösen gegen `document.baseURI`, nur `http:`/`https:`, danach Origin-Vergleich mit `window.location.origin`; `javascript:`, `data:`, fremde Origins, leeres/fehlendes `href` fallen weg (vitest AK 3). Nur direkte `<a>`-Kinder werden gelesen, `icon` nur aus der festen Liste (`Object.hasOwn`, kein Prototyp-Schlüssel).
- **Kein Markup aus der Seite im Shadow DOM:** nur `createElement`/`createElementNS`, `textContent`/`append(string)`, `setAttribute`; kein `innerHTML`, kein `<slot>`, kein Klonen. Beschriftung `<img onerror>` bleibt Text. `label`-Attribut geht nur in `aria-label`. SVG-Pfade sind Konstanten im Bundle.
- **Keine Daten zum Kern:** kein `fetch`/XHR, kein Storage, keine Cookies im neuen Code; Ereignis `vos-nav-navigate` trägt nur den bereits gefilterten eigenen `href`. Kein Verarbeitungsverzeichnis-Eintrag nötig.
- **Auslieferung durch den Kern:** `core/internal/webui/webui.go` unverändert; `/sdk/nav.v1.js` läuft über den vorhandenen Dateizweig (`no-cache`, Content-Type aus Endung), Go-Test für eingebettete Datei und Tabelle vorhanden und grün. Kein neuer Endpunkt, keine Kern-API, keine Migration.
- **CSP:** Constructable Stylesheet (Rückfall `<style>` nur in Engines ohne Unterstützung), Variablen per CSSOM, keine `data:`-URIs (`assetsInlineLimit: 0`), kein `connect-src` nötig; Prüfseite ohne Inline-Skript/-Stil, durch den Ingress mit Standard-CSP getestet.
- **Testkern nicht im Release:** Prüfseite `/nav/{rest...}` (html/template, `rest` nur verglichen, unbekannt → 404), `/nav.js`, `/nav.css`, Flag `-nav` und der CORS-Eintrag `selftest` mit Recht `selftest.hidden` liegen nur in `core/cmd/vos-testcore`; `scripts/release` und `packaging/build-deb` bauen/packen nur `vos`, `vos-core`, `vos-supervisor` (durch `packaging/packaging_test.go` `TestTestCoreNotReleased` abgesichert, grün). Testkern lauscht nur auf 127.0.0.1:8399; Container weiter `USER 65532`, `FROM scratch`.
- **`script()`-Handler im Testkern:** Pfad kommt nur aus dem Flag, nicht aus der Anfrage; kein Pfad-Traversal.
- **Leiste `margin-left`** (`web/topbar/src/styles.ts`): reine Darstellung über eine CSS-Variable der Seite, kein Einfluss auf Rechte oder Datenfluss; ohne `<vos-nav>` 0.
- **Lieferkette:** keine neuen Abhängigkeiten; Material-Symbols-Pfade (Apache 2.0, EUPL-kompatibel) in `web/topbar/NOTICE` vermerkt.
- **Doku:** `sdk/nav.md` hält fest, dass das Element keine Sicherheitsgrenze ist und Rechte serverseitig im Modul geprüft werden.
- Tests `core/internal/webui`, `core/cmd/vos-testcore`, `packaging` lokal grün.

Urteil: OK
