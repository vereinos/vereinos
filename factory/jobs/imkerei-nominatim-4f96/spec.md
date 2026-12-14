# Imkerei 2h-iii-b: Adresssuche online über Nominatim (nur auf Knopf)

## Ziel
Der eigene Ortsindex (2h-iii-a) findet Gemeinden und Ortsteile, aber keine Straßen, Flurnamen oder Adressen; wer einen Stand „am Waldweg hinter der Kläranlage“ sucht, muss danach wieder per Hand zoomen. Nach diesem Job gibt es im Stand-Formular zusätzlich den Knopf „Adresse online suchen“, der den Suchbegriff einmal an Nominatim schickt – mit Hinweis vorher, abschaltbar über `IMKEREI_GEOCODER`, innerhalb der Nutzungsregeln von Nominatim. Die Suche im eigenen Index bleibt Standard und unverändert.

## Umfang
- **Weg der Anfrage: direkt aus dem Browser** (wie die Kacheln), nicht über das Modul. Begründung: Das Modul bleibt `"egress": false` (kein Internet aus dem Container, kein Ausgangs-Proxy, kein SSRF-Risiko); der Empfänger ist im Standard derselbe wie bei den Kacheln (OpenStreetMap Foundation), der die IP-Adresse beim Öffnen der Karte ohnehin schon sieht; Nominatim erlaubt Browser-Anfragen mit gültigem `Referer`. Ein Proxy würde die IP verbergen, aber den Suchbegriff trotzdem weitergeben und ein neues Netzrecht für ein ganzes Modul öffnen – für den Gewinn zu teuer.
- **Umgebung** `IMKEREI_GEOCODER=off|<Basis-URL>`, Standard `https://nominatim.openstreetmap.org`. Begründung: Maintainer-Entscheidung 2026-11-03 („zusätzlich erlaubt, über die Umgebung abschaltbar“) und analog zu `IMKEREI_MAP_TILES`: gleicher Betreiber wie die Standard-Kacheln, Anfrage nur auf ausdrücklichen Knopf mit Hinweis, Vereins-Last weit unter der Grenze. Wer keinen Dritten will, setzt `off` oder eine eigene Instanz. Prüfung in `cmd/imkerei/main.go` (`geocoderConfig`, Muster `mapConfig` mit `validHost`/`validPort`/`loopback`): `https`, `http` nur für Loopback; keine Platzhalter, kein Query, kein Fragment, keine Zugangsdaten; Pfad erlaubt (eigene Instanz unter `/nominatim`), abschließender `/` wird entfernt. Fehler → Start bricht ab wie bei den Kacheln. Ist die Karte `off`, gilt auch der Geocoder als aus (die Suche steht nur über der Karte). Startlog nennt nur den Host (`geocoder`).
- **API:** `Config.Geocoder *GeocoderConfig{URL, Origin}`; `GET /api/me` liefert zusätzlich `geocoder: {url} | null`.
- **CSP:** `webui.CSP(core, tiles, geocoder)` nimmt den Origin des Geocoders in `connect-src` auf, nur wenn gesetzt.
- **Browser** (`web/imkerei`): neues `src/lib/geocoder.ts` – baut `<url>/search?q=…&format=jsonv2&limit=5&accept-language=<de|en>`, `fetch` mit `credentials: 'omit'`, `referrerPolicy: 'strict-origin'` (Ingress sendet sonst `no-referrer`; die Policy verlangt einen identifizierenden Referer), Zeitlimit 10 s; Drossel als Modul-Singleton: höchstens 1 Anfrage/s je Seite, Knopf bis dahin und während der Anfrage gesperrt; gleicher Suchbegriff wird nicht erneut geschickt (Cache der Seite, keine Speicherung im Browser-Speicher); kein `retry`. Antwort wird streng geprüft (Array, `display_name` String ≤ 300 Zeichen, `lat`/`lon` als gültige Zahl im Bereich, `place_rank` Zahl); Zoom aus `place_rank`: ≥ 26 → 17, ≥ 16 → 14, sonst 11. Hook `useGeocoderSearch` in `api/hooks.ts`.
- **Oberfläche:** in `components/place-search.tsx` unter der eigenen Suche (nur wenn `me.geocoder` gesetzt und Karte offen) Knopf „Adresse online suchen“ mit dem Text aus demselben Feld, darüber dauerhaft der Hinweis „Sucht bei <Host>. Der Dienst sieht deine IP-Adresse und den Suchbegriff.“ Keine Suche beim Tippen, nie automatisch (auch nicht, wenn der Index nichts findet). Treffer als Knöpfe mit `display_name` (nur als React-Text), Auswahl schwenkt wie bei 2h-iii-a über `focus`, Marker und Felder bleiben. Darunter Namensnennung „Suchdaten © OpenStreetMap-Mitwirkende (ODbL), Nominatim“ mit Link auf `https://www.openstreetmap.org/copyright` (`rel="noopener noreferrer"`). Eingabe 3–200 Zeichen, sonst Hinweistext ohne Anfrage.
- **`/vos/records`:** neuer Eintrag `geocoder`, `storage: "browser"`, Zweck „Stand-Ort über eine Adresse auf der Karte finden, nur auf Klick“, Daten (IP, Browser, Origin der Modul-Subdomain, Suchbegriff, also oft Gegend/Adresse des Stands), Empfänger Betreiber des Geocoders (Standard OpenStreetMap Foundation, UK), Löschfrist: beim Modul keine Speicherung; beim Dienst nach dessen Datenschutzerklärung.
- **Testkern:** `core/cmd/vos-testcore` bedient einen gefälschten Geocoder auf `geocoder-test2345.localhost:8399` (`GET /search` → feste jsonv2-Antwort mit `Access-Control-Allow-Origin`, sonst 404), Muster `tiles.go`; `scripts/browsercheck` setzt `IMKEREI_GEOCODER=http://geocoder-test2345.localhost:8399`.
- **Doku:** README Abschnitt „Ortssuche“ um „Adresssuche online“ (Weg, Standard und Begründung, Regeln von Nominatim, Abschalten) und Tabelle „Umgebung“; `docs/datenschutz/imkerei.md` Tabelle und Empfänger; `docs/browserpruefung.md` den Geocoder-Host. i18n de + en. Keine Migration, keine neue Abhängigkeit, `egress` bleibt `false`.
- Nicht angefasst: `lib/queue.ts`, `lib/sync.ts`, Service Worker, Freigaben (`sharing-tab`), Startseite.

## Nicht im Umfang
Proxy über das Modul, Autovervollständigung, Rückwärtssuche (Klick → Adresse), Marker automatisch setzen, Suche auf Übersichtskarte/Stand-Seite, serverseitige Drosselung über alle Nutzerinnen, Speichern von Treffern, Photon/andere Geocoder-APIs.

## Akzeptanzkriterien
1. Go-Tabellentest `geocoderConfig`: `off` → nil; Standard gültig; `https://x/nominatim/` → URL ohne `/`; `http://localhost:…` ok, `http://example.org` Fehler; Query, Fragment, Userinfo, `{`, `;`/Leerzeichen im Host, `ftp:` → Fehler; Karte `off` → Geocoder nil.
2. Go-Test CSP: mit Geocoder steht genau dessen Origin in `connect-src`, ohne nicht; `img-src` unverändert. Bestehende CSP-Tests bleiben grün.
3. Go-Test `/api/me`: `geocoder` mit URL bzw. `null` bei `off`; `/vos/records` enthält `geocoder` mit Zweck, Empfänger, Löschfrist (de + en); Manifest-Validierung grün.
4. Vitest `lib/geocoder`: URL-Aufbau (kodiertes `q`, `format=jsonv2`, `limit=5`, Sprache), `fetch`-Optionen (`credentials`, `referrerPolicy`); zweiter Aufruf < 1 s wartet bzw. ist gesperrt; ungültige Antworten (kein Array, `lat` „abc“, `lat` 91, fehlender Name) ergeben Fehler bzw. werden verworfen; `place_rank` → Zoom.
5. Vitest `place-search`: ohne `me.geocoder` kein Online-Knopf; Hinweis mit Host sichtbar vor jedem Klick; Tippen und die Index-Suche senden nichts an den Geocoder; Klick genau eine Anfrage, sofortiger zweiter Klick keine; Treffer wählen setzt `focus`, Felder bleiben leer; Fehlertext; Namensnennung mit Link.
6. Browserprüfung `karte.spec.ts`: Formular → Karte → „Adresse online suchen“ mit gefälschtem Geocoder → Treffer → Karte schwenkt → Klick setzt Koordinaten; keine Anfrage an fremde Hosts außer `tiles-test2345`/`geocoder-test2345`; keine CSP-, Konsolen-, axe- oder Overflow-Befunde (Handy, Desktop, hell/dunkel). Kein Test greift auf `nominatim.openstreetmap.org` zu.
7. `./scripts/check` grün.

## Sicherheit & Datenschutz
- Rechte: wer das Stand-Formular öffnen darf, sieht den Knopf; keine neue Berechtigung.
- Suchbegriff und IP gehen nur nach Klick und nach sichtbarem Hinweis an den Dienst; das Modul sieht, speichert und loggt den Online-Suchbegriff nicht. Im Browser nur im Speicher der Seite.
- Antwort des fremden Dienstes ist unvertrauenswürdig: strenge Prüfung, nur Text-Rendering, keine HTML-Popups an Leaflet, Längenbegrenzung.
- CSP öffnet `connect-src` nur für genau den konfigurierten Origin; Host-Prüfung verhindert CSP-Injektion.
- Nominatim-Policy: kein Autocomplete, ≤ 1 Anfrage/s, identifizierender Referer, Namensnennung, Ergebnisse in der Seite gecacht, keine Massen-/Hintergrundabfragen. Grenze: Drossel gilt je Seite, nicht vereinsweit – bei Vereinsgröße unkritisch; große Installationen setzen eine eigene Instanz (README).

## Bedienung
Kein Assistent. Knopf „Adresse online suchen“ als zweitrangiger Knopf (outlined) neben/unter „Suchen“, Hinweis als Hilfetext darunter, Ergebnisse in eigener Liste mit `aria-live="polite"` für Trefferzahl/Fehler, per Tab und Enter bedienbar. Texte über i18n (de + en), Farben nur aus Material-Tokens.

## Vorbild
Übernommen aus der eigenen Karte (2h-i): Browser lädt vom fremden Host nur auf Klick, Referer `strict-origin`, Host in CSP, abschaltbar per Umgebung, Fake-Host im Testkern.

## Später
Serverseitiger Proxy mit vereinsweiter Drossel (falls Betreiber IP-Schutz wünschen), Rückwärtssuche, Begrenzung auf Länder (`countrycodes`) als Einstellung.
