## Runde 1
Status: FERTIG
Commits: 6c3886e imkerei: show and choose the place of an apiary on a map
Geändert:
- `modules/imkerei/cmd/imkerei/main.go` (+ `main_test.go`): `IMKEREI_MAP_TILES` (Standard OSM, `off`) und `IMKEREI_MAP_ATTRIBUTION`; Prüfung `mapConfig` (nur `{z}{x}{y}`, `https`, `http` nur Loopback-IP/`localhost`/`*.localhost`, keine Zugangsdaten), Abbruch vor dem Öffnen der Datenbank; `listening` nennt `map_tiles=<origin>|off`. Tabellentest (AK 1) und Test, dass `run` abbricht.
- `internal/api/server.go`, `apiaries.go`: `Config.Map *MapConfig`; `GET /api/me` mit `map: {tiles, attribution}` bzw. `map: null` (`attribution` `null` ohne eigene Angabe); CSP der Hülle aus Issuer-Origin + Kachel-Origin (`uiCSP`).
- `internal/webui/webui.go` (+ Test): `CSP(core, tiles)`; nur `index.html` und App-Routen bekommen die eigene CSP, `assets/`, `sw.js`, Icon, 404 nicht (AK 2).
- `internal/api/vos.go` (+ `vos_test.go`): Eintrag `map-tiles` (`storage: browser`) mit den Texten der Spec (AK 3); `map_test.go`, `csp_internal_test.go`, `env_test.go` (Optionen für `newEnv`), `signin_test.go` (CSP nur bei gebauter UI).
- `web/imkerei/src/components/apiary-map.tsx`: Platzhalter mit Knopf und Hinweis „Lädt Kartenbilder von {{host}} …“, danach Leaflet (dyn. `import()` von `leaflet` + `leaflet.css`), `isolate`, divIcon mit Lucide-`MapPin`-SVG ohne `style`, Zoom-Knöpfe übersetzt, `referrerPolicy: 'strict-origin'`, `maxZoom` 19, Attribution escaped bzw. OSM-Standard mit Link; eigene TileLayer-Unterklasse, die entfernten Kacheln das `src` nimmt statt Leaflets `data:`-GIF (sonst CSP-Verstoß bei jedem Zoomen/Verschieben).
- `web/imkerei/src/lib/map.ts` (+ `map.test.ts`): Runden auf 6 Stellen, Feld-Parsing, Startausschnitt (Marker Z15 / eigener Stand Z12 / Deutschland Z5), Host, Escaping. `lib/locate.ts`: Geolocation nur auf Klick.
- `pages/apiary-detail.tsx`: „Karte anzeigen“ unter den Koordinaten bei Koordinaten + `map` + Netz. `pages/apiary-form.tsx`: „Meinen Standort übernehmen“, „Ort entfernen“, „Ort auf der Karte wählen“; Klick/Ziehen per `setValue(…, {shouldDirty, shouldValidate})`, Felder verschieben den Marker.
- `index.css`: Leaflet-Bedienelemente, Attribution und Marker über M3-Tokens. `types/index.ts`: `Me.map`. Locales de/en: `apiary.map.*`.
- Tests: `map.test.tsx` (echtes Leaflet in jsdom: kein Import/kein `<img>` vor dem Klick, Kacheln mit `strict-origin`, Attribution/Escaping, keine `data:`-Kacheln nach dem Entfernen, kein Knopf bei `map: null`, ohne Koordinaten, ohne Netz, Offline-`me`), `map-pick.test.tsx` (Leaflet-Double: Klick, Ziehen, Felder→Marker, „Ort entfernen“, Startausschnitte, Senden, Geolocation nur auf Klick, Ablehnung/Fehlertext), `sw.test.ts` (Kachel-URL → `null`).
- `core/cmd/vos-testcore/tiles.go` (+ Test): Host `tiles-test2345.localhost:8399` mit grauer 256×256-PNG (`image/png`), sonst 404. `scripts/browsercheck`: setzt `IMKEREI_MAP_TILES`. `web/e2e/flows/imkerei/karte.spec.ts`: neuer Ablauf (AK 10, zusätzlich prüft er die CSP der Hülle auf den Kachel-Host). `docs/browserpruefung.md`: Kachel-Host und Ablauf.
- `web/imkerei/package.json`, `web/pnpm-lock.yaml`: `leaflet` 1.9.4 (exakt), `@types/leaflet` 1.9.22 (dev). `modules/imkerei/NOTICE`: BSD-2-Text von Leaflet, Lucide-Hinweis. `modules/imkerei/README.md`: Umgebung, `/api/me`, Auslieferung/CSP, Abschnitt „Karte“ (OSM-Regeln, Datenschutz), Datenarten.

Prüfungen:
- `./scripts/check` – grün (Exit 0).
- `./scripts/browsercheck --flow imkerei/karte` – grün, alle 4 Projekte (`.cache/browsercheck/20261103T102909Z/report.md` im Worktree).
- `./scripts/browsercheck` komplett – grün, 40/40 Läufe, 0 Befunde: `/home/[geschwärzt]/vereinos/.worktrees/imkerei-karte-2269/.cache/browsercheck/20261103T103458Z/report.md`. Ein vorheriger Vollauf (`…/20261103T103225Z`) hatte einmal einen axe-Kontrastbefund in `imkerei/planung` desktop-hell am Knopf „Volk anlegen“ (Seite ohne Koordinaten, also ohne Karte); zwei Einzelläufe von `imkerei/planung` und der folgende Vollauf waren grün – Flake, nicht von diesem Job.

Review-Punkte: – (Runde 1)

Abweichungen von der Spec:
- Hinweistext in Du-Form („deine IP-Adresse“) statt „Ihre“: die gesamte Imkerei-Oberfläche duzt („Lege deinen ersten Stand an“).
- „Eigener Stand mit Koordinaten“ für den Startausschnitt kommt nur aus der bereits geladenen Stand-Liste (Query-Cache); das Formular lädt dafür nichts nach. Ein zusätzlicher Abruf hätte einen Offline-Schnappschuss der Liste geschrieben (bestehender Test `errors.test.tsx` brach dadurch).
- `@types/leaflet` (dev, nur Typen) als zweite neue Abhängigkeit für den Typecheck; im Commit begründet.
- Leaflet-Attributions-Präfix ohne die Flagge (feste Farben), nur Link „Leaflet“.
- Zoom-Knöpfe und Marker 48 px (Ziele ≥ 48 px).

Hinweise für Reviewer:
- `cspTileLayer` überschreibt private Methoden (`_removeTile`, `_abortLoading`) von Leaflet 1.9.4; Version ist exakt gepinnt, `map.test.tsx` fällt mit Leaflets Original nachweislich rot.
- Der Service Worker cacht weiter alle Build-Dateien als App-Hülle, also auch den Leaflet-Chunk (gleiche Herkunft); Kacheln (fremde Origin) nie.
- „CSP des Moduls“ im Browserbericht ist die der ersten Antwort (Redirect von `/login`, Ingress-Standard); die Hüllen-CSP mit Kachel-Host prüft `karte.spec.ts` selbst.
- Testkern-Änderung (`core/cmd/vos-testcore`) ist Testwerkzeug, keine Kern-Migration; `factory/backlog.md` unverändert.

## Runde 2
Status: FERTIG
Commits: 01f2166 imkerei: map tokens win over leaflet.css, stricter tile host
Geändert:
- `web/imkerei/src/index.css`: alle Leaflet-Übernahmen beginnen jetzt mit `.apiary-map.leaflet-container` (mind. 3 Klassen). Damit liegen sie über jeder Leaflet-Regel, die sie ersetzen (höchstens 2 Klassen + Element), egal in welcher Reihenfolge `leaflet.css` geladen wird. Ohne `!important`. Die Sonderregel `.apiary-map.leaflet-touch …` ist dadurch überflüssig. Der Kommentar mit der falschen Aussage („Präfix gewinnt“) ist korrigiert.
- `web/e2e/flows/imkerei/karte.spec.ts`: `expectTokens()` prüft in beiden Karten (Auswahl, Stand) die berechneten Werte von Hintergrund und Text der Attribution, Hintergrund des Zoom-Knopfs und Rand der Zoom-Leiste. Sie müssen gleich dem Token sein, wie der Browser es auflöst. Das läuft in allen 4 Projekten, also auch im Dunkelmodus, und hält die Abhängigkeit von der Ladereihenfolge fest.
- `modules/imkerei/cmd/imkerei/main.go`: `mapConfig` lässt jetzt nur zwei Arten von Host zu: einen DNS-Namen nach der Regex aus dem Review (geprüft in Kleinschreibung) oder eine IP über `netip.ParseAddr` ohne Zone. Der Port ist leer oder eine Zahl von 1 bis 65535, ohne führende Null.
- `main_test.go`: `TestMapConfig` hat neue Ablehnungsfälle für `;` (mit und ohne Leerzeichen), `'`, `,`, `*.example`, Leerzeichen, `%20`, `_`, IPv6-Zone, Port 0, 65536 und `08443`. Dazu kommt ein angenommener Fall mit einer https-IP.

Prüfungen:
- `./scripts/check`: grün (Exit 0).
- `./scripts/browsercheck --flow imkerei/karte`: grün in allen 4 Projekten, 0 Befunde (`.cache/browsercheck/20261103T104421Z/report.md` im Worktree).
- Kontrast der Attribution, aus den Screenshots `05-karte-am-stand.png` gemessen: dunkel Hintergrund rgb(27,33,30) gegen Link rgb(138,214,182) = 9,65:1. Hell rgb(233,239,234) gegen rgb(26,107,81) = 5,51:1. In Runde 1 lag der Wert dunkel bei etwa 1,2:1.

Review-Punkte:
- review-ui-1 Nr. 1 (hoch, Attribution im Dunkelmodus): behoben. Die anderen Regeln mit gleicher Spezifität habe ich ebenfalls behoben, siehe Hinweise.
- review-security-1 Nr. 1 (niedrig, Host/Port in `mapConfig`): behoben, mit Tests.

Hinweise für Reviewer:
- Ich habe alle Regeln in `leaflet.css` 1.9.4 durchgesehen, die Farbe, Rand oder Maße setzen. Neben der Attribution gab es zwei weitere Gleichstände, die das Token verloren hat:
  - `.leaflet-touch .leaflet-bar` mit dem Rand `rgba(0,0,0,.2)` statt `--color-outline`. Das betrifft fast jeden Browser, weil `leaflet-touch` bei Pointer Events gesetzt wird.
  - `.leaflet-bar a:focus` mit `#f4f4f4`. Ein Zoom-Knopf, der nach einem Mausklick den Fokus behält, wurde im Dunkelmodus hellgrau mit heller Schrift.

  Beides ist durch die neue Spezifität mit behoben.
- `.leaflet-div-icon` (weißer Kasten) greift nicht, weil `className: 'apiary-map-marker'` diese Klasse ersetzt.
- Die Probe in `expectTokens` setzt die Farbe per CSSOM (`style.setProperty`). Das ist unter der CSP ohne `unsafe-inline` erlaubt, und der CSP-Wächter der Browserprüfung meldet nichts.
