## Runde 1
Status: FERTIG
Commits: a8c8bf2 imkerei: place search on the map with an embedded place index
Geändert:
- `modules/imkerei/cmd/imkerei-places/main.go` (+ `main_test.go`, `testdata/DE.txt`, `testdata/AT.txt`) – Generator (nur Standardbibliothek): liest `<CC>.zip` (oder `<CC>.txt`), filtert Klasse P ohne PPLH/PPLQ/PPLW/PPLCH, löst Bundesland und Kreis aus den ADM-Zeilen auf, rundet auf 4 Stellen, schreibt sortiert und gzip ohne Zeitstempel `places.tsv.gz` und `SOURCE` (Abrufdatum, URLs, SHA-256 der ZIPs, Anzahl).
- `modules/imkerei/internal/places/` (`places.go`, Tests, `data/places.tsv.gz`, `data/SOURCE`) – eingebetteter Index, Laden per `sync.Once` bei der ersten Suche, Spalten-Arrays + ein Namens-Block + sortierter Schlüssel-Block (kein Struct/String je Ort), Normalisierung (Kleinbuchstaben, ß→ss, Diakritika weg, ä/ö/ü zusätzlich ae/oe/ue), Präfix-Binärsuche, Rang exakt > Einwohner > Name, max. 10, gleiche Orte (Name/Land/Region/Kreis) nur einmal.
- `modules/imkerei/internal/api/places.go`, `server.go` – `GET /api/places` hinter `s.api`, `q` getrimmt 2–64 Zeichen (Runen) sonst 400, Zoom 11/13, `attribution`, `no-store` (vom bestehenden Middleware-Header), Query nie geloggt (auch nicht bei 500); `Config.Places` für Tests.
- `modules/imkerei/internal/api/places_test.go`, `log_test.go` – Endpunkt-Tests (401, 400 für 1/65 Zeichen und leeres/ungültiges `q`, 64 Zeichen ok, Treffer mit Zoom/Attribution, Index wird bei abgelehnten Anfragen nicht geladen, 500 ohne Suchbegriff im Log, eingebetteter Index); Log-Test ruft die Suche mit auf.
- `web/imkerei/src/components/place-search.tsx` – Suchfeld „Ort suchen“, Knopf „Suchen“, Enter, Trefferknöpfe, `aria-live`-Zeile, Namensnennung mit Link.
- `web/imkerei/src/components/apiary-map.tsx` – Suche über der geöffneten Karte (nur Auswahlmodus, sobald die Karte steht), Treffer → `focus` an `MapSurface`, Fokus auf den Leaflet-Container; Marker/Felder unverändert.
- `web/imkerei/src/api/hooks.ts`, `lib/api.ts`, `types/index.ts` – `usePlaceSearch` (Query nur nach Absenden, `staleTime: Infinity`, `gcTime: 0`, kein Retry), `api.places`, Typen `Place`/`PlaceList`.
- `web/imkerei/src/pages/apiary-list.tsx` – Härtung: Klick auf „Karte“ setzt `state: { map: true }`, Karte nur bei Parameter **und** State.
- `web/imkerei/src/locales/de.json`, `en.json` – Texte `apiary.map.search.*`.
- `web/imkerei/src/map-pick.test.tsx`, `map-overview.test.tsx`, `test/fake-server.ts`, `test/helpers.tsx` – Vitest für Suche und Härtung; Fake-Leaflet kann `setView`/`getContainer`; `renderApp` nimmt History-State, `app.state()`.
- `web/e2e/flows/imkerei/karte.spec.ts`, `karte-uebersicht.spec.ts` – Suche „Chemnitz“ → Treffer → Kacheln Zoom 11 → Fokus auf Karte → Felder leer → Klick setzt Koordinaten bei Chemnitz; direkter Aufruf `/apiaries?ansicht=karte` ohne Kachel-Anfrage; Neuladen behält die Karte.
- `modules/imkerei/NOTICE`, `README.md` – GeoNames CC BY 4.0 („verändert: gefiltert und umformatiert“), Abschnitt „Ortssuche“, API-Zeile, Stand-Absatz, Härtung der Übersichtskarte.

Messwerte:
- Download 2026-11-03 (nur DE.zip 7 538 766 B, AT.zip 1 570 501 B, CH.zip 2 702 144 B, im Scratchpad, nicht committet).
- `places.tsv.gz`: **1 846 478 B (1,76 MiB, Budget 3 MB)**, entpackt 7 940 186 B, **116 438 Orte** (DE+AT+CH, mit PPLX – keine Kürzung nötig).
- Heap nach dem Laden (`TestBudget`, `HeapAlloc` nach GC): **+5,78 MB** (Budget 8 MB); Laden ≈ 0,19 s.
- `docker stats` des Moduls (64 MiB Limit, `GOMEMLIMIT=32MiB`) im kompletten Browserlauf inkl. Suche „Chemnitz“: **Spitze 28,8 MiB** (476 Messungen); im Lauf nur `karte`: 21,4 MiB, nur `karte-uebersicht`: 12,5 MiB.

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, Go-Tests, Manifeste, shellcheck, Web-Typecheck + Vitest + e2e-Unit).
- `./scripts/browsercheck --flow karte` – grün (4 Projekte, 0 Befunde).
- `./scripts/browsercheck --flow karte-uebersicht` – grün (4 Projekte, 0 Befunde).
- `./scripts/browsercheck` komplett – grün, 57 Tests, 0 Befunde (Exit 0). Hinweise (keine Fehler) wie zuvor: Leaflet-Link-Kontrast und Zoom-Knöpfe „ungeprüft“, Ziele < 48 px bei Skip-Link/Kartenlinks; nichts an der Ortssuche.

Abweichungen von der Spec (begründet):
1. **Keine `admin1CodesASCII.txt`/`admin2Codes.txt`**: Download war nur für DE/AT/CH.zip freigegeben. Die Länderdateien enthalten die ADM1/ADM2/ADM3-Zeilen selbst; der Generator löst die Namen daraus auf. Ergebnis gleichwertig.
2. **Kreis-Ebene je Land**: In GeoNames ist in Deutschland admin2 der Regierungsbezirk (oft „00“, z. B. Sachsen), der Kreis ist admin3; in AT/CH ist der Bezirk admin2. `district` ist daher DE = ADM3, AT/CH = ADM2 (Tabelle `districtLevel` im Generator, weitere Länder Standard 2).
3. **Deutsche Namen**: GeoNames führt einige Länder und Großstädte englisch („Saxony“, „Bavaria“, „Munich“, „Nuremberg“, „Vienna“, „Geneva“). Ohne Korrektur fände „münchen“ München nicht (Akzeptanzkriterium 2) und die Oberfläche zeigte „Chemnitz – Saxony, DE“. Der Generator ersetzt 8 deutsche Ländernamen und 4 Städte (München, Nürnberg, Wien, Genève) über kleine Tabellen; der GeoNames-Name bleibt als 8. Spalte (Alias) suchbar („Munich“ findet München). In NOTICE/SOURCE als Veränderung genannt. Kantonsnamen der Schweiz bleiben wie in der Quelle („Kanton Zürich“, „Canton de Vaud“).
4. **Kein eigenes `<form>`**: Die Suche liegt im Stand-Formular; verschachtelte Formulare sind ungültiges HTML. Umgesetzt als `role="search"`-Bereich mit Knopf `type="button"`; Enter im Feld sucht per `onKeyDown` und schickt das Stand-Formular nicht ab (Vitest prüft: kein POST).
5. **Suchfeld erscheint, sobald Leaflet steht** (nicht schon während des Ladens): ohne geladene Karte gäbe es nichts zu schwenken; scheitert Leaflet, gibt es keine Suche.
6. Zusätzlich, nicht verlangt: Hinweis „Gib mindestens 2 Zeichen ein.“ statt einer 400-Anfrage; Kreis als zweite Zeile im Trefferknopf (viele gleichnamige Dörfer); gleicher Treffer erneut gewählt schwenkt die Karte auch nach Verschieben (direkt `setView`, da `MapSurface` nur bei geändertem `focus` schwenkt); Neuladen im E2E-Ablauf der Übersicht geprüft.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Speicherlayout in `internal/places/places.go` (`load`): zwei Durchläufe über die gzip-Daten, damit jede Spalte genau einmal mit exakter Kapazität alloziert wird; die Schlüssel werden in einem temporären Block gebaut, per Permutation sortiert und dann in den endgültigen Block kopiert.
- `Index.Loaded()` (atomic) dient nur den Tests „vor der ersten Suche nichts geladen“; zu kurze Anfragen laden den Index nicht (Test vorhanden).
- Log: der bestehende `logged`-Wrapper schreibt nur Route/Status; im Fehlerfall loggt `searchPlaces` nur den Ladefehler (Zeilennummer), nie `q`.
- Härtung der Übersicht: `location.state?.map === true`; Vitest prüft ohne State und mit `{ map: 'true' }`, E2E den direkten Aufruf ohne Kachel-Anfrage. Bestehende Tests, die `?ansicht=karte` direkt aufrufen, laufen jetzt mit State (Rückkehr-Fall) bzw. über den Klick.
- Das Image-Tag `vereinos-browsercheck/imkerei` teilen sich parallele Jobs; der Karten-Ablauf mit Ortssuche lief grün, also lief das Image dieses Jobs.

## Runde 2
Status: FERTIG
Commits: d0f2055 imkerei: clearer place search texts and feedback after a hit
Geändert:
- `web/imkerei/src/locales/de.json`, `en.json` – Suche heißt „Karte zu einem Ort verschieben“ / „Move the map to a place“, Platzhalter „Gemeinde oder Ortsteil suchen“ / „Search for a town or district“; neuer Text `apiary.map.search.moved`; Hinweis am freien Feld „Ort“ präzisiert („Eine Beschreibung in eigenen Worten, zum Beispiel …“). Die Beschriftung „Ort“ selbst bleibt (kurz, in Tests/E2E verwendet, durch den Hinweis jetzt klar als Freitext erkennbar).
- `web/imkerei/src/components/place-search.tsx` – nach Wahl eines Treffers meldet die `aria-live`-Zeile „Karte zu <Name> verschoben. Tippe jetzt auf den genauen Standort.“; eine neue Suche löscht die Meldung. Sonst keine Logik geändert.
- `web/imkerei/src/map-pick.test.tsx` – neue Texte, Prüfung der Rückmeldung (de und en).
- `web/e2e/flows/imkerei/karte.spec.ts` – prüft die Rückmeldung nach dem Treffer (Text aus der Locale).
- `modules/imkerei/README.md` – Tippfehler „Die Karte und zeigt“ behoben, neue Texte und Rückmeldung beschrieben.
- `modules/imkerei/cmd/imkerei-places/main.go` – nur Kommentar an `coord` präzisiert (siehe unten).
Prüfungen: ./scripts/check – grün (Exit 0); ./scripts/browsercheck --flow imkerei/karte – grün, 4 Projekte, 0 Befunde (Hinweise wie bisher: axe ungeprüft 4, Ziele < 48 px mobil 2).
Review-Punkte:
- UX 1 (drei „Ort“-Elemente): behoben über Texte wie vorgeschlagen.
- UX 2 (Rückmeldung nach Treffer): behoben, `aria-live`-Zeile der Suche.
- README-Tippfehler: behoben.
- Code 2 (`if r == 0 { r = 0 }` sei No-op): begründet nicht übernommen. Der Code ist nicht wirkungslos: `math.Round(-0.4)/1e4` ergibt −0, `-0 == 0` ist wahr, und die Zuweisung macht daraus +0. Ohne sie schriebe `strconv.FormatFloat` „-0“; `TestCoord` (`-0.00004 → 0`) deckt genau das ab. Kommentar präzisiert, damit es nicht wieder als toter Code gelesen wird.
- Code 1 und 3: laut Koordination nicht nötig, nicht geändert.
Hinweise für Reviewer: Rückmeldung wird nur gezeigt, solange keine Trefferliste, kein Fehler und kein „zu kurz“ ansteht (Reihenfolge der Status-Fälle in `place-search.tsx`).

## Merge mit main
Status: FERTIG
Commits: eb17b52 Merge branch 'main' into factory/imkerei-ortssuche-0ed8
Konflikte (Absicht beider Seiten erhalten):
- `modules/imkerei/README.md` – Stand-Absatz aus main (2d-i Behandlungen, „Alles Weitere (Lager und Bestandsbuch in der Oberfläche, …)“) übernommen und den Satz zu 2h-iii-a (Ortssuche, Übersichtskarte nur nach Klick) direkt nach 2h-i eingefügt.
- `web/imkerei/src/api/hooks.ts` – Query-Keys `places` (Ortssuche) und `treatmentProducts`/`treatmentProductsAt`/`ownTreatmentProducts` (main) nebeneinander.
- `web/imkerei/src/test/fake-server.ts` – Felder `places` (Fake-Endpunkt `/api/places`) und `treatmentProducts`/`keeperProducts` (main) nebeneinander; die Routen beider Seiten waren automatisch zusammengeführt.
Prüfungen: ./scripts/check – grün (Exit 0, im ersten Lauf). ./scripts/browsercheck --flow imkerei/karte – grün, 4 Projekte, 0 Befunde; --flow imkerei/behandlungen – grün, 4 Projekte, 0 Befunde (nur Hinweise: axe ungeprüft, Ziele < 48 px mobil).
Hinweise für Reviewer: keine inhaltlichen Widersprüche; `factory/backlog.md` kommt unverändert aus main.
