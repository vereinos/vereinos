# Imkerei 2h-iii-a: Ortssuche auf der Karte mit eigenem Ortsindex (und Härtung der Übersichtskarte)

## Ziel
Wer im Stand-Formular den Ort auf der Karte wählt, muss heute von Deutschland (Zoom 5) aus per Hand zum Dorf zoomen. Nach diesem Job gibt es über der Karte ein Suchfeld „Ort suchen“: Die Suche läuft im Modul gegen einen mitgelieferten Ortsindex (Gemeinden und Orte, keine Adressen), ohne Drittanbieter und ohne Internet des Servers; ein Treffer schwenkt die Karte dorthin, den genauen Stand setzt man dann wie bisher per Klick. Außerdem lädt die Übersichtskarte über `?ansicht=karte` nur noch nach einem Klick in dieser Sitzung (Security-Befund aus 2h-ii).

## Umfang
- **Quelle (Annahme):** GeoNames-Länderdateien `DE.zip`, `AT.zip`, `CH.zip` plus `admin1CodesASCII.txt` und `admin2Codes.txt` (download.geonames.org/export/dump, Lizenz CC BY 4.0). Nur Merkmalsklasse `P` ohne `PPLH`, `PPLQ`, `PPLW`, `PPLCH` (also auch Ortsteile `PPLX`, wichtig für Dörfer). Begründung: CC BY 4.0 verlangt nur Namensnennung (OSM-Extrakt wäre ODbL mit Share-Alike für abgeleitete Datenbanken), feste Spaltenformate, kleine Datei. DACH zuerst, weil die Oberfläche de/en ist und die Nutzer heute dort sind; weitere Länder sind nur ein Parameter des Generators (Später).
- **Generator** `modules/imkerei/cmd/imkerei-places` (Go, nur Standardbibliothek, `go run`): liest die heruntergeladenen Dateien aus einem Ordner, schreibt deterministisch (sortiert, gzip ohne Zeitstempel) `modules/imkerei/internal/places/data/places.tsv.gz` mit den Spalten Name, Land, Bundesland/Kanton (admin1), Kreis (admin2), Breite/Länge auf 4 Stellen (≈ 10 m), Einwohner, und `data/SOURCE` (Abrufdatum, URLs, SHA-256 der Eingaben, Anzahl Orte). Die erzeugte Datei wird committet; das Image braucht beim Bauen kein Netz. Budget: `places.tsv.gz` ≤ 3 MB. Die Build-Station lädt die Dateien einmal herunter und nennt Größe und Anzahl in `build.md`.
- **Paket** `modules/imkerei/internal/places`: `go:embed` der Datei; Laden erst bei der ersten Suche (`sync.Once`), danach ein zusammenhängender Byte-Block plus sortierte Schlüssel-Offsets (kein Struct/String je Ort), Ziel ≤ 8 MB Heap (Modul hat 64 MB, `GOMEMLIMIT=32MiB`). Normalisierung für Schlüssel und Anfrage: Kleinbuchstaben, ß→ss, Diakritika weg; für ä/ö/ü zusätzlich ein Schlüssel mit ae/oe/ue, sodass „münchen“, „muenchen“ und „munchen“ treffen. Suche per Binärsuche nach Präfix; Rangfolge: exakter Name vor Präfix, dann Einwohner absteigend, dann Name; höchstens 10 Treffer.
- **Endpunkt** `GET /api/places?q=<text>` (hinter `s.api`, also nur angemeldet): `q` getrimmt 2–64 Zeichen, sonst 400; Antwort `{places: [{name, country, region, district, lat, lng, zoom}], attribution}` mit `zoom` 11 ab 100 000 Einwohnern, sonst 13. `Cache-Control: no-store`; die Anfrage wird nicht geloggt (auch nicht im Fehlerfall).
- **Oberfläche:** neue Komponente `src/components/place-search.tsx` (Formular mit Suchfeld, Knopf „Suchen“, Absenden auch mit Enter; keine Suche beim Tippen) und Hook in `api/hooks.ts`. Sie steht im Stand-Formular über der geöffneten Karte (`ApiaryMap`, nur im Auswahlmodus) und gibt den gewählten Treffer als `focus` (`MapView`) an `MapSurface`; der Marker und die Koordinatenfelder bleiben unverändert. Trefferliste als Liste von Knöpfen („Chemnitz – Sachsen, DE“), Auswahl schließt die Liste und setzt den Fokus zurück auf die Karte. „Keine Orte gefunden.“ bzw. Fehlertext. Unter der Liste die Namensnennung „Ortsdaten: GeoNames (CC BY 4.0)“ mit Link auf `https://www.geonames.org/`. Ohne Netz oder `map: null` gibt es keine Karte und damit keine Suche (wie 2h-i).
- **Härtung Übersichtskarte** (`pages/apiary-list.tsx`): Klick auf „Karte“ setzt zusätzlich History-State `{ map: true }` (`setParams(…, { replace: true, state: { map: true } })`); `showMap` gilt nur bei `?ansicht=karte` **und** `location.state?.map === true`. Ohne State (fremder Link, Lesezeichen, neuer Tab) zeigt die Seite die Liste mit Umschalter auf „Liste“; erst der Klick lädt die Karte. „Zurück“ vom Stand und Neuladen behalten die Karte.
- **Lizenz/Doku:** `modules/imkerei/NOTICE` (GeoNames, CC BY 4.0, Link auf Lizenz, Hinweis „verändert: gefiltert und umformatiert“), README Abschnitt „Karte“ um „Ortssuche“ (Quelle, Umfang DACH, Aktualisieren per Generator, keine Weitergabe an Dritte).
- i18n de + en für alle Texte. Keine Kern-Migration, keine Modul-Migration (Index ist keine Nutzerdaten-Tabelle), keine neue Abhängigkeit, kein neuer CSP-Eintrag (Anfrage geht an `'self'`).
- Nicht angefasst: `lib/queue.ts`, `lib/sync.ts`, Service Worker, Durchsicht-Formular, Planung, Behandlungen (parallele Jobs).

## Nicht im Umfang
Nominatim/Adresssuche (2h-iii-b), Postleitzahlen, Suche auf der Übersichtskarte und der Stand-Seite, Autovervollständigung, Länder außerhalb DACH, Ortsindex im Browser/offline, Index als Volume oder zur Laufzeit aktualisierbar, Marker automatisch auf den Treffer setzen.

## Akzeptanzkriterien
1. Go-Tabellentest Generator mit kleinen Testdateien in `testdata`: Klassen-Filter (PPLX drin, PPLH/PPLQ draußen), admin1/admin2-Namen aufgelöst, Rundung 4 Stellen, zwei Läufe ergeben byteweise gleiche Ausgabe.
2. Go-Tabellentest `places`: „chemnitz“, „Chemn“, „münchen“/„muenchen“/„munchen“, „zürich“ finden den Ort; exakter Treffer vor Präfix, größerer Ort vor kleinerem; höchstens 10 Treffer; leere/zu kurze Anfrage ergibt nichts.
3. Go-Test: eingebettete Datei ≤ 3 MB; nach dem Laden wächst `HeapAlloc` um höchstens 8 MB; vor der ersten Suche ist nichts geladen.
4. Go-Test `/api/places`: ohne Sitzung 401; `q` mit 1 bzw. 65 Zeichen → 400; gültig → Treffer mit `zoom` und `attribution`, Header `no-store`; Logausgabe (Test-Handler) enthält den Suchbegriff nicht.
5. Vitest: Suchfeld erscheint erst mit geöffneter Karte im Formular; Tippen sendet keine Anfrage, „Suchen“/Enter genau eine; Treffer wählen ändert `focus` (Karte schwenkt), Koordinatenfelder bleiben leer; „Keine Orte gefunden.“ und Fehlertext; Namensnennung sichtbar.
6. Vitest Stand-Liste: Aufruf mit `?ansicht=karte` ohne State lädt Leaflet nicht und zeigt die Liste; Klick auf „Karte“ setzt State und lädt die Karte; Aufruf mit Parameter und State (Rückkehr) zeigt die Karte. Bestehende Tests `map*.test.tsx` bleiben grün (angepasst nur, wo sie den bisherigen Link-Ablauf prüfen).
7. Browserprüfung: `karte.spec.ts` erweitert um Suche „Chemnitz“ → Treffer → Karte schwenkt → Klick setzt Koordinaten; `karte-uebersicht.spec.ts` um direkten Aufruf `/apiaries?ansicht=karte` → keine Anfrage an `tiles-test2345`. Keine CSP-, Konsolen-, axe- oder Overflow-Befunde (Handy und Desktop).
8. `./scripts/check` grün; Image baut, `docker stats` des Moduls bleibt nach einer Suche unter 64 MB (in `build.md` notiert).

## Sicherheit & Datenschutz
- Rechte: jede angemeldete Person mit Zugang zum Modul darf suchen (öffentliche Ortsdaten); keine neue Modul-Berechtigung.
- Suchbegriffe verlassen den Server nicht, werden nicht gespeichert und nicht geloggt; sie können auf die Gegend eines Stands hindeuten. Keine neue Datenart → kein neuer Eintrag in `/vos/records`; README nennt das ausdrücklich. Modul bleibt `"egress": false`.
- Trefferdaten (Namen) rendert nur React als Text, nie als HTML an Leaflet.
- Härtung: Kachel-Host sieht Übersichtsorte nur nach einem Klick in dieser Sitzung, nicht über fremde Links.
- Speicher: Index lädt erst bei Bedarf; Längenbegrenzung von `q` gegen teure Anfragen.

## Bedienung
Kein Assistent. Suchfeld mit sichtbarem Label „Ort suchen“, Platzhalter „Gemeinde oder Ort“, Knopf „Suchen“; Ergebnisliste mit `aria-live="polite"` für die Trefferzahl, per Tab und Enter bedienbar. Texte über i18n (de + en), Farben nur über Material-Tokens.

## Vorbild
Stockkarte hat keine Ortssuche; übernommen wird nur das Muster „Suche verschiebt die Karte, Marker setzt man selbst“ (wie bei üblichen Karten-Pickern). Kein Leaflet-Geocoder-Plugin (zusätzliche Abhängigkeit, auf Nominatim zugeschnitten).

## Später
- **2h-iii-b Nominatim** zusätzlich auf Knopf „Adresse online suchen“: aus dem Browser, `IMKEREI_GEOCODER=off|<https-URL>` (strenge Prüfung wie `IMKEREI_MAP_TILES`), Host in `connect-src`, höchstens 1 Anfrage/s, keine Autovervollständigung, Referer `strict-origin`, Hinweis „Der Dienst sieht Ihre IP-Adresse und den Suchbegriff“, `/vos/records` `geocoder`, Namensnennung ODbL.
- Postleitzahlen (GeoNames postal codes), weitere EU-Länder per Generator-Parameter, Suche auch auf Übersichtskarte und Stand-Seite.
