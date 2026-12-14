# Imkerei 2h-ii: Übersichtskarte aller Stände

## Ziel
Wer mehrere Stände betreut (eigene und geteilte), sieht heute nur eine Liste und muss jeden Stand einzeln öffnen, um seinen Ort auf der Karte zu sehen (2h-i). Nach diesem Job lässt sich die Stand-Liste auf eine Karte umschalten, die alle Stände mit Koordinaten als Marker zeigt; ein Marker führt zum Stand. Gleiche Regeln wie 2h-i: Laden erst nach Klick, OSM-Kacheln über `IMKEREI_MAP_TILES`, ohne Netz keine Karte.

## Umfang
- **Gemeinsame Kartenbasis** (`src/components/apiary-map.tsx`): Laden von Leaflet, `cspTileLayer`, Attribution, Zoom-Knöpfe, `isolate`/Tokens und Fehleranzeige werden in einen Baustein `MapSurface` (gleiche Datei oder `components/map-surface.tsx`) gezogen, den `ApiaryMap` (2h-i, Verhalten unverändert) und die neue `ApiariesMap` nutzen. `MapSurface` bekommt einen Ansichts-Eingang `focus?: MapView` (ändert er sich, schwenkt die Karte dorthin) – daran dockt 2h-iii (Ortssuche) später an, ohne die Komponente umzubauen. Keine Suche in diesem Job.
- **Neue Komponente `ApiariesMap`** (`src/components/apiaries-map.tsx`): nimmt die Stände mit Koordinaten (`{id, name, latLng}[]`). Ein Marker je Stand (gleicher `divIcon`/MapPin wie 2h-i, Klasse `apiary-map-marker`), `title` = Stand-Name (Leaflet setzt das als Attribut, kein `innerHTML`), `keyboard: true`, nicht ziehbar. Klick oder Enter auf einem Marker navigiert per React Router zu `/apiaries/<id>`. Keine Popups (vermeidet HTML-Strings mit Namen). Ausschnitt: alle Marker (`fitBounds`, Rand 32 px, höchstens Zoom 15); ein einziger Stand → Zoom 15. Höhe größer als auf der Stand-Seite (z. B. `h-[60vh]`, mind. `h-72`).
- **Reine Funktionen** in `lib/map.ts`: `placedApiaries(apiaries)` (nur Stände mit beiden Koordinaten, sortiert wie die Liste) und `overviewView(points)` (Startausschnitt bzw. Grenzen). Leaflet bleibt außerhalb von `lib/map.ts`.
- **Stand-Liste** (`pages/apiary-list.tsx`): Umschalter „Liste“/„Karte“ (segmentierte Knöpfe mit `aria-pressed`) unter der Kopfzeile. Sichtbar nur, wenn online (keine Offline-Liste), `me.map` gesetzt und mindestens ein Stand Koordinaten hat. Standard ist immer „Liste“. Die Wahl steht im URL-Parameter `?ansicht=karte` (per `replace`), damit „Zurück“ vom Stand wieder auf der Karte landet; kein `localStorage`, nichts im Offline-Schnappschuss. Neben dem Umschalter der Hinweis aus 2h-i („Lädt Kartenbilder von {{host}} …“), solange die Liste gezeigt wird. Unter der Karte: „{{count}} Stände ohne Ort sind nicht auf der Karte.“ mit Plural (nur wenn > 0).
- **Verarbeitungsverzeichnis** (`modules/imkerei/internal/api/vos.go`, Eintrag `map-tiles`): Zweck und Kategorien de/en um die Übersichtskarte ergänzen („… oder auf „Karte“ in der Stand-Liste: … Kartenausschnitt mit den ungefähren Orten aller sichtbaren Stände“). README Abschnitt „Karte“ entsprechend. Sonst keine Go-Änderung, keine Migration, keine neue Abhängigkeit.
- **i18n** de + en für alle neuen Texte (`apiary.view.list`, `apiary.view.map`, `apiary.map.overviewLabel`, `apiary.map.unplaced` mit Plural, Marker-Beschriftung).
- **Browserprüfung:** neuer Ablauf `web/e2e/flows/imkerei/karte-uebersicht.spec.ts` (eigene Datei, `karte.spec.ts` bleibt), nutzt den Testkern-Kachel-Host aus 2h-i.
- Nicht angefasst: `lib/queue.ts`, `lib/sync.ts`, Planung, Durchsicht-Formular, Service Worker (parallele Jobs).

## Nicht im Umfang
Ortssuche/Geocoding (2h-iii), Cluster für viele Marker (Leaflet.markercluster wäre eine weitere Abhängigkeit), Popups mit Völkern/Status, Filtern der Karte, Völker-Lageplan, Offline-Karten, Kachel-Host in den Kern-Einstellungen, Karte im Offline-Modus.

## Akzeptanzkriterien
1. Vitest `lib/map`: `placedApiaries` lässt Stände mit einer oder keiner Koordinate weg; `overviewView` liefert für einen Punkt Zoom 15 und für mehrere die umschließenden Grenzen.
2. Vitest Stand-Liste: Umschalter fehlt bei Offline-Liste, bei `map: null` und wenn kein Stand Koordinaten hat; sonst ist „Liste“ gewählt und Leaflet ist nicht importiert, kein `<img>` des Kachel-Hosts existiert.
3. Vitest: Klick auf „Karte“ lädt Leaflet, setzt `?ansicht=karte`, zeigt je Stand mit Koordinaten genau einen Marker mit dem Namen als `title`; Stände ohne Koordinaten erscheinen im Hinweis „… ohne Ort …“ mit richtigem Plural.
4. Vitest: Klick und Enter auf einen Marker navigieren zu `/apiaries/<id>`; ein Stand-Name mit `<b>` erscheint als Text, nicht als HTML.
5. Vitest: Aufruf mit `?ansicht=karte` aus der Historie zeigt die Karte; „Liste“ entfernt den Parameter.
6. Vitest: Die bestehenden Tests von 2h-i (`map.test.tsx`, `map-pick.test.tsx`) bleiben unverändert grün; `MapSurface` schwenkt bei geändertem `focus`.
7. `no-fixed-colors.test.ts` grün; Go-Test zu `/vos/records` prüft die erweiterten Texte de/en.
8. Browserprüfung `imkerei/karte-uebersicht`: zwei Stände mit Koordinaten, einer ohne anlegen (per API oder Formularfelder) → Stand-Liste (keine Anfrage an `tiles-test2345`) → „Karte“ → zwei Marker, Attribution, Hinweis „1 Stand ohne Ort“ → Klick/Tap auf Marker öffnet den Stand → „Zurück“ zeigt wieder die Karte. Keine CSP-, Konsolen-, axe- oder Overflow-Befunde (Handy und Desktop); Kachel-Anfragen tragen den Modul-Origin als Referer.
9. `./scripts/check` grün.

## Sicherheit & Datenschutz
- Rechte unverändert: Die Karte zeigt genau die Stände, die `GET /api/apiaries` dem Konto ohnehin liefert (eigene und geteilte); keine neue API.
- Der Kachel-Host sieht beim Übersichtsausschnitt die ungefähre Lage mehrerer Stände auf einmal. Deshalb: nur nach Klick auf „Karte“ (oder Rückkehr per Historie/URL nach diesem Klick), nie Standard, nie im Hintergrund, kein Vorab-Laden; Hinweis mit Host am Umschalter; Eintrag im Verarbeitungsverzeichnis ergänzt. Modul bleibt `"egress": false`.
- Stand-Namen gehen nie als HTML an Leaflet (nur `title`-Attribut bzw. React).
- Nichts Neues im Browser-Speicher; die Ansichtswahl liegt nur in der URL.

## Bedienung
Kein Assistent. Umschalter „Liste“ / „Karte“ (en „List“ / „Map“) mit Icons, Tastatur und `aria-pressed`; Karte als `region` „Karte aller Stände“. Die Liste bleibt die barrierefreie Alternative; Marker sind per Tab erreichbar und tragen den Stand-Namen. Alle Texte über i18n (de + en), Farben nur über Material-Tokens.

## Vorbild
Stockkarte: Übersichtskarte der Stände auf der Stand-Liste (`apiary-list-page.tsx`, Umschalter Liste/Karte). Übernommen: Umschalter und Marker je Stand mit Sprung zum Stand. Nicht übernommen: `react-leaflet`, Popups mit HTML, automatisches Laden der Karte.

## Später
- 2h-iii Ortssuche über `MapSurface.focus` (eigener Ortsindex, Nominatim optional).
- Marker-Cluster bzw. Zusammenfassung bei sehr vielen Ständen.
- Kurzinfo am Marker (Völkerzahl, fällige Durchsichten) ohne HTML-Strings.
