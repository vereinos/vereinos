## Runde 1
Status: FERTIG
Commits: 7d5cf03 Imkerei: search addresses online via Nominatim on a click
Geändert:
- `modules/imkerei/cmd/imkerei/main.go`: `IMKEREI_GEOCODER` (Standard `https://nominatim.openstreetmap.org`), `geocoderConfig` nach Muster `mapConfig` (https, http nur Loopback, kein `{}`/`?`/`#`/Leerraum, keine Zugangsdaten, Pfad erlaubt, `/` am Ende fällt weg; Karte `off` → nil); Startlog `geocoder=<host>`.
- `main_test.go`: Tabellentest `TestGeocoderConfig` (30 Fälle, Karte off), `TestRunRefusesGeocoder`.
- `internal/api/server.go`, `apiaries.go`: `Config.Geocoder *GeocoderConfig{URL, Origin}`, `uiCSP(core, map, geocoder)`; `GET /api/me` liefert `geocoder: {url} | null`.
- `internal/webui/webui.go`: `CSP(core, tiles, geocoder)` – Origin des Geocoders nur in `connect-src`, nur wenn gesetzt.
- `internal/api/vos.go`: `/vos/records`-Eintrag `geocoder` (`storage: "browser"`, Zweck, Daten, Empfänger, Löschfrist de+en).
- Tests CSP (`webui_test.go`, `csp_internal_test.go`, `signin_test.go`, `map_test.go` inkl. `TestMeGeocoder`), `vos_test.go` (Eintrag `geocoder`).
- `core/cmd/vos-testcore/geocoder.go`, `testcore.go`, `testcore_test.go`: gefälschter Geocoder `geocoder-test2345.localhost:8399` (`GET /search` → feste jsonv2-Antwort Waldweg/Chemnitz, `Access-Control-Allow-Origin: *`, sonst 404), Test `TestGeocoder`.
- `scripts/browsercheck`: `IMKEREI_GEOCODER=http://geocoder-test2345.localhost:8399`.
- `web/imkerei/src/lib/geocoder.ts` (+ `geocoder.test.ts`): URL-Aufbau, `fetch` mit `credentials: 'omit'`, `referrerPolicy: 'strict-origin'`, Zeitlimit 10 s, Drossel als Modul-Singleton (während der Anfrage und 1 s nach der Antwort `busy`, nichts geht hinaus), Cache je Seite (max. 50, nur erfolgreiche Antworten), strenge Prüfung, `place_rank` → Zoom.
- `api/hooks.ts`: `useGeocoderSearch` (Mutation, `retry: false`, `networkMode: 'always'`, damit ohne Netz nichts später von selbst losgeht).
- `components/place-search.tsx`, `apiary-map.tsx`, `pages/apiary-form.tsx`, `types/index.ts`: Knopf „Adresse online suchen“ (outlined, `aria-disabled` während Sperre statt `disabled`, damit der Fokus bleibt), Hinweis mit Host als `aria-describedby`, eigene `aria-live`-Zeile, Trefferliste nur als React-Text, Namensnennung mit Link; Feld nimmt mit Geocoder 200 Zeichen.
- `locales/de.json`, `en.json`: Texte `apiary.map.online.*`, `search.tooLong`, `search.noneOnline`.
- `map-pick.test.tsx`: 5 Tests „address search online“ (ohne Geocoder kein Knopf; Hinweis vor Klick; Tippen/Index-Suche senden nichts; ein Klick genau eine Anfrage, sofortiger zweiter keine; Treffer setzt `focus`, Felder leer; Fehler, zu kurz/lang, Verwerfen; Namensnennung; Englisch).
- `web/e2e/flows/imkerei/karte.spec.ts`: Adresssuche online mit Fake-Geocoder, Referer, Query, Zoom 17, Klick setzt Koordinaten am Waldweg, CSP `connect-src`, keine Anfrage an fremde Hosts.
- Doku: README (Umgebung, `/api/me`, neuer Abschnitt „Adresssuche online“, Datenarten), `docs/datenschutz/imkerei.md` (Tabelle, Empfänger), `docs/browserpruefung.md` (Geocoder-Host).
Prüfungen: ./scripts/check – grün (beim ersten Lauf rot: fester JSX-Text „, Nominatim“ im i18n-Test, behoben über Konstante; danach grün, nicht sporadisch). ./scripts/browsercheck (alle Abläufe) – grün, Exit 0, 85 Tests bestanden, `imkerei/karte` in allen vier Projekten 0 Befunde; Bericht `.worktrees/imkerei-nominatim-4f96/.cache/browsercheck/20261103T154433Z`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Kein Test und kein Lauf greift auf `nominatim.openstreetmap.org` zu; Vitest stubbt `fetch`, die Browserprüfung nutzt den Testkern.
- Ungültiger `IMKEREI_GEOCODER` bricht den Start auch bei `IMKEREI_MAP_TILES=off` ab (erst Prüfung, dann nil) – bewusst, damit Tippfehler auffallen.
- Die Drossel zählt die Sekunde ab der Antwort (strenger als ab dem Start). Gleicher Suchbegriff (getrimmt, gleiche Sprache) kommt aus dem Cache ohne Anfrage.
- Der Index-Suche wird bei Geocoder ein eigener Hinweis bei > 64 Zeichen und bei „Keine Orte“ ein Verweis auf den Online-Knopf gezeigt (keine automatische Online-Suche).
- `MapTarget` ersetzt `Place` als Parameter von `onSelect`; `Place` erfüllt den Typ weiterhin.
- Nicht angefasst: `lib/queue.ts`, `lib/sync.ts`, Service Worker, Freigaben, Startseite, `test/setup.ts`, `test/fake-server.ts` (Geocoder-Fetch wird im Test selbst gestubbt). Keine Migration, keine neue Abhängigkeit, `egress` bleibt `false`.

## Runde 2
Status: FERTIG
Commits: 0531545 Imkerei: cap the geocoder answer at 256 KiB
Geändert:
- `web/imkerei/src/lib/geocoder.ts` – Antwort wird über `readCapped` mit Obergrenze `MAX_BYTES` (256 KiB) gelesen: `Content-Length` darüber oder mehr gestreamte Bytes ⇒ Stream abbrechen, `GeocodeError('invalid')`; erst danach `JSON.parse` (kaputtes JSON bleibt wie bisher `failed`).
- `web/imkerei/src/lib/geocoder.test.ts` – neuer Test: genau 256 KiB (in 16-KiB-Stücken, ohne `Content-Length`) wird gelesen, 256 KiB + 1 Byte gestreamt und eine zu große `Content-Length` werden als `invalid` abgewiesen.
- `modules/imkerei/cmd/imkerei/main.go` – `geocoderConfig` prüft wie `mapConfig` zusätzlich `u.Fragment != ""` (ohne Verhaltensänderung, `#` wird schon vorher abgewiesen).
Prüfungen: ./scripts/check – grün (erster Lauf). `./scripts/browsercheck --flow imkerei/karte` – grün (Exit 0, 4/4 Projekte, 0 Befunde).
Review-Punkte:
- Security 1 (Größenlimit) – behoben.
- Code 2 (Prüfreihenfolge geocoderConfig/mapConfig) – angeglichen (Fragment-Prüfung ergänzt).
- Code 1 (Cache-Key ohne Groß-/Kleinschreibung) – begründet nicht übernommen: ein auf Kleinschreibung normalisierter Schlüssel wäre eine Verhaltensänderung (eine Suche, die sich nur in der Schreibweise unterscheidet, ginge nicht mehr an den Dienst und bekäme ggf. andere Treffer als bei eigener Anfrage); laut Review keine Pflicht.
- UX-Anmerkungen (display_name roh; report.md-Tabelle) – laut Auftrag ohne Änderung.
Hinweise für Reviewer: Der Zeitlimit-Abbruch (AbortController) gilt auch während des gedrosselten Lesens; ein Abbruch dort wird wie bisher `failed`.
