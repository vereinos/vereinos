# Security-Review Runde 1
## Befunde
1. [niedrig] web/imkerei/src/lib/geocoder.ts:834 – `await res.json()` liest die Antwort des fremden Dienstes ohne Größenlimit; ein kaputter oder böswilliger Geocoder (eigene Instanz, Fehlkonfiguration) kann innerhalb der 10 s beliebig viel JSON in den Tab schieben (nur der eigene Tab betroffen, kein Serverrisiko). → Optional: `Content-Length` prüfen bzw. `await res.text()` mit Obergrenze (z. B. 256 KiB) und erst dann `JSON.parse`, sonst `GeocodeError('invalid')`.

## Ohne Befund geprüft
- CSP (`internal/webui/webui.go:325`): Geocoder-Origin nur in `connect-src`, nur wenn gesetzt; `img-src`/`script-src` unverändert; Origin entsteht aus geprüftem Host (`validHost`-Regex bzw. IP ohne Zone, `validPort`), Schema fest `https`/`http` – keine CSP-Injektion über `;`, `'`, `*`, Leerzeichen möglich. Pfad der Basis-URL geht nicht in die CSP.
- `geocoderConfig` (`cmd/imkerei/main.go:110`): `{}?#`/Leerraum vorab abgewiesen, Userinfo und Opaque abgewiesen, `http` nur Loopback/`localhost`/`*.localhost`, sonst nur `https`; ungültiger Wert bricht Start ab, auch bei Karte `off`; Karte `off` → nil. Startlog nennt nur Host. Tabellentest vorhanden und grün.
- Browser-Anfrage: `credentials: 'omit'`, `referrerPolicy: 'strict-origin'` (nur Origin, kein Pfad/Query der Modulseite), Zeitlimit 10 s per AbortController, kein Retry (`retry: false`, `networkMode: 'always'`), Drossel 1/s ab Antwort, Cache nur im Seitenspeicher (max. 50). Service Worker lässt fremde Origins unberührt (`sw.test.ts`), also keine Ablage in Cache Storage.
- Antwortprüfung (`parseHits`): Array-Pflicht, max. 5 Einträge, `display_name` String ≤ 300, `lat`/`lon` per Regex/Number und Bereich, `place_rank` endliche Zahl; Anzeige nur als React-Text (auch über i18n `moved` mit `escapeValue: false`, React escaped), nichts an Leaflet-Popups; `onSelect` nutzt nur lat/lng/zoom.
- Datenabfluss: nur nach Klick, Hinweis mit Host dauerhaft vor dem Knopf sichtbar; keine Suche beim Tippen oder bei leerem Index-Ergebnis; Modul sieht/speichert/loggt den Online-Suchbegriff nicht; `egress` bleibt `false`, kein SSRF-Pfad im Modul. Abschaltbar per `IMKEREI_GEOCODER=off`.
- `/vos/records` (`internal/api/vos.go`): Eintrag `geocoder`, `storage: "browser"`, Zweck, Datenarten, Empfänger (OSMF, UK – Angemessenheitsbeschluss), Löschfrist de+en; Verarbeitungsverzeichnis `docs/datenschutz/imkerei.md` und README ergänzt. Kein neuer serverseitiger Datenbestand, daher `/vos/export`/`/vos/erase` unberührt korrekt.
- Zugriff: `GET /api/me` bleibt authentifiziert, liefert nur die nicht geheime Basis-URL; keine neue Berechtigung, keine neuen Server-Endpunkte.
- Testkern (`core/cmd/vos-testcore/geocoder.go`): nur `GET /search` auf festem Host, feste Antwort, `nosniff`, sonst 404; ausschließlich Testkern. `scripts/browsercheck` setzt `IMKEREI_GEOCODER` auf den Testhost; Modul-Container weiter `--read-only --cap-drop ALL --user 65532`. Kein Test greift auf `nominatim.openstreetmap.org` zu (Vitest stubbt `fetch`, E2E prüft fremde Hosts).
- Namensnennungslink mit `rel="noopener noreferrer"`, `target="_blank"`.
- Lieferkette: keine neue Abhängigkeit.
- Tests gelaufen: Go (`cmd/imkerei`, `internal/api`, `internal/webui`, `vos-testcore`) grün; Vitest `lib/geocoder.test.ts`, `map-pick.test.tsx` 34/34 grün.

Urteil: OK
