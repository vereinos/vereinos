# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- `scripts/brand-icons`: Image `debian:13` per Digest gepinnt, derselbe wie in `scripts/release`. Die Pakete (`librsvg2-bin`, `inkscape`, `optipng`, `fonts-dejavu-core`) kommen über apt aus Debian, signiert mit den Debian-Schlüsseln im gepinnten Image. Netzwerk nur für `apt-get` im Wegwerf-Container (`--rm`). Kein Docker-Socket, kein `--privileged`, keine Capabilities, kein Host-Netz. Gemountet wird nur das Repo-Verzeichnis nach `/src`. Gerendert wird per `setpriv --reuid/--regid --clear-groups` als aufrufender Benutzer, die erzeugten Dateien haben Eigentümer und Modus des Aufrufers (0644 geprüft). Variablen sind gequotet, keine Eingaben von außen, shellcheck ist in `scripts/check` aufgenommen. Das Skript läuft nur auf Entwicklerrechnern, nicht im Release oder auf dem Server.
- SVGs: Die sechs `icon.svg` und `docs/marke/symbol.svg` sind byte-gleich (sha256 9e1bff20…). Sie enthalten kein `<script>`, `<foreignObject>`, `<image>`, `<use>`, `href`/`xlink`, `url()`, `<style>`, keine Event-Attribute und kein `<text>`, nur den `xmlns`. `vorschau.svg` (Ausgabe von Inkscape) ebenso, nur Pfade. `vorschau-quelle.svg` hat `<text>`, wie gewollt, und wird nicht ausgeliefert.
- PNGs: Es gibt nur die Chunks IHDR/IDAT/IEND, also keine Metadaten (tEXt, eXIf, Zeitstempel) und keine Daten über Rechner oder Personen.
- `sw.js`: Nur die Konstante `ICON` ändert sich auf `/icon-192.png` (gleicher Ursprung). `safeUrl` und die Behandlung der Push-Daten bleiben unverändert.
- Kern: Keine Codeänderung. `/icon-192.png` wird mit `image/png` und `no-cache` ausgeliefert (neue Tabellenzeile in `webui_test.go`, Test grün). Es gelten weiter `X-Content-Type-Options: nosniff` und die CSP `default-src 'self'` (server.go:143/146).
- CSP der Anmeldeseite: `<img src="/icon.svg">` vom eigenen Ursprung ist durch `default-src 'self'` gedeckt. Kein Inline-Inhalt, keine CSP-Änderung nötig. Als `<img>` eingebundenes SVG führt kein Skript aus. `alt=""` passt, weil das Logo hier nur Schmuck ist.
- Manifeste und `index.html`: Die Symbole kommen nur aus `/` des eigenen Ursprungs. Jede Oberfläche bzw. jedes Modul liefert sie aus dem eigenen `public/`, die Modulgrenzen bleiben gewahrt.
- README: `<picture>` verweist nur auf Dateien im Repo, keine externen URLs.
- Lieferkette: Keine Änderung an `go.mod`/`go.sum`, an Lockfiles oder an `package.json`-Abhängigkeiten. In `web/e2e/package.json` ist nur das `unit`-Skript erweitert.
- DSGVO: Es werden keine personenbezogenen Daten verarbeitet, es gibt keine neuen Endpunkte und keine Rechte.
- Tests: `go test ./core/internal/webui/` ist grün, `icons.test.ts` grün (13/13).
Urteil: OK
