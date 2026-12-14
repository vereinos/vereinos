# Imkerei 2f-iii: Lageplan der Völker am Stand

## Ziel
Wer an einem Stand mit vielen Beuten steht, findet ein Volk in der Liste nach Namen, aber nicht danach, wo es steht. Die API speichert `positionRow`/`positionCol` schon (0–1000), die Oberfläche zeigt und setzt sie aber nicht. Danach zeigt die Stand-Seite einen Lageplan als Raster, auch ohne Netz, und die Position lässt sich im Volk-Formular per Tastatur setzen.

## Umfang
Nur Oberfläche, Doku und Browserprüfung. Kein Go-Code, keine Migration. Die Runde behält ihre Reihenfolge (`round.go`, Reihe, Platz, Name), das prüft `round_test.go` weiter.
- **Typen** (`web/imkerei/src/types/index.ts`): `Hive` bekommt `positionRow?`/`positionCol?: number` (der Server lässt sie bei `null` weg), `HiveInput` bekommt `positionRow`/`positionCol: number | null`.
- **Raster-Logik** `src/lib/layout.ts` (rein, ohne React): `hiveLayout(hives)` gibt `{rows, cols, cells, unplaced}` zurück. Archivierte Völker kommen nicht mit, wie in der Liste. Ein Volk mit nur einem der beiden Felder gilt als ohne Platz. Das Raster reicht je Achse vom kleinsten bis zum größten belegten Wert, leere Plätze dazwischen bleiben sichtbar. Spannt eine Achse mehr als 20 Werte, zeigt sie nur die belegten (damit z. B. Reihe 0 und 800 kein riesiges Raster ergeben). Völker ohne Platz sind nach Name sortiert, Völker auf demselben Platz ebenso.
- **Doppelte Plätze: erlaubt und sichtbar.** Ein Platz kann mehrere Kacheln untereinander haben, dazu den Text „2 Völker auf diesem Platz“. Die Farbe allein trägt die Information also nie. Gründe: Die API erzwingt keine Eindeutigkeit. Eine Sperre bräuchte eine Migration und ein `409`. Und Tauschen per Formular geht nur über einen kurzen Zwischenstand mit zwei Völkern auf einem Platz. Stockkarte überschreibt Dubletten dagegen stillschweigend (`grid[key] = hive`), das übernehmen wir nicht.
- **Komponente** `src/components/hive-layout.tsx`: CSS-Grid in einem eigenen Container mit `overflow-x-auto` (`role="region"`, `aria-label`, `tabIndex=0`, damit man per Tastatur scrollen kann). Die Spalten haben mindestens 7rem. Bei 360 px scrollt nur das Raster waagerecht, nie die Seite. Kacheln stehen im DOM in der Reihenfolge der Runde (Reihe, Platz, Name), platziert über `gridRow`/`gridColumn` mit React-`style` (CSSOM, verträglich mit der CSP, browsercheck prüft das). Jede Kachel ist ein `Link` auf `/hives/{id}`, mindestens 48×48 px, mit sichtbarem Fokusrahmen (`outline-ring`). Sie zeigt den Namen, „Reihe 2 · Platz 3“ und das `HiveStatusBadge` nur bei Status ≠ ACTIVE. Leere Plätze sind `aria-hidden`, gestrichelt in `outline-variant`. Darunter folgt „Ohne Platz“ als Liste von Links (≥48 px). Nur Material-3-Tokens.
- **Zählung für Menschen ab 1:** Angezeigt und eingegeben werden Reihe und Platz als Wert+1 (1–1001), gespeichert wird 0–1000.
- **Stand-Seite** (`src/pages/apiary-detail.tsx`): Im Abschnitt „Völker“ ein Umschalter „Liste | Lageplan“ (zwei Knöpfe mit `aria-pressed`, ≥48 px). Die Wahl steht in der URL (`?view=plan`), es kommt nichts in `localStorage`. Standard ist „Liste“. Ohne ein Volk mit Platz zeigt der Lageplan den Hinweis „Noch kein Volk hat einen Platz. Den Platz legst du unter ‚Bearbeiten‘ am Volk fest.“ und darunter alle Völker als „Ohne Platz“.
- **Volk-Formular** (`src/pages/hive-form.tsx`): zwei Zahlenfelder „Reihe“ und „Platz in der Reihe“ (`inputMode="numeric"`, 1–1001, optional) mit dem Hilfetext „Beide leer lassen, wenn das Volk keinen festen Platz hat.“. zod verlangt beide oder keins. `toInput` rechnet −1, leer wird `null`. Damit schickt `POST`/`PATCH` beide Felder immer mit, und `null` entfernt den Platz. Speichern geht wie bisher nur mit Netz und nur mit Schreibrecht (`editHives`, sonst `ForbiddenPage`).
- **Volk-Seite**: Hat das Volk einen Platz, steht „Platz: Reihe 2 · Platz 3“ bei den Stammdaten.
- **Ohne Netz** (`src/lib/offline.ts`): `StoredHive` und `saveHives` übernehmen `positionRow`/`positionCol`, auch wenn der Wert `null` ist (das macht neue Schnappschüsse von alten unterscheidbar). Auf der Offline-Stand-Seite gibt es denselben Umschalter. Der Lageplan kommt aus `hives:<apiaryId>`. Fehlt der Schlüssel in einem alten Schnappschuss, steht dort „Lageplan ohne Netz erst, nachdem du den Stand einmal mit Netz geöffnet hast.“. Ohne Netz gibt es keine Bearbeitung.
- **i18n** de + en für alle neuen Texte, mit Pluralformen für „N Völker auf diesem Platz“.
- **Tests (vitest):** `layout.test.ts` (tabellengetrieben), `lageplan.test.tsx` (Umschalter, Kacheln, Formular, offline).
- **Browserprüfung:** neuer Ablauf `web/e2e/flows/imkerei/lageplan.spec.ts`, Zeile in der Tabelle von `docs/browserpruefung.md`.
- **README** `modules/imkerei/README.md`: Zeilen zu `/apiaries/:id`, `/hives/create|edit` und „Ohne Netz“ (Felder von `hives:`).

## Nicht im Umfang
Ziehen und Ablegen, Tauschen per Knopf, Bearbeiten direkt im Raster, eigene Rastergröße je Stand, Minikarte am Volk, Änderungen an API, Runde oder Sammel-Durchsicht, Bearbeiten ohne Netz.

## Akzeptanzkriterien
1. `hiveLayout`: Völker auf (0,0), (0,2), (1,1) ergeben ein Raster 2×3 mit drei leeren Plätzen. Zwei Völker auf (0,0) teilen sich eine Zelle, nach Name sortiert. Ein Volk mit nur `positionRow` landet in `unplaced`. Archivierte fehlen. Spalten 0 und 800 ergeben zwei Spalten mit beibehaltenen Werten.
2. Im Formular ergeben Reihe 1 und Platz 3 den Request `PATCH {positionRow: 0, positionCol: 2, …}`. Beide Felder leer ergeben `positionRow: null, positionCol: null`. Nur ein Feld führt zu einer Fehlermeldung am leeren Feld und zu keinem Request. 0 oder 1002 führen zu einer Fehlermeldung. Beim Bearbeiten sind die Felder mit Wert+1 vorbelegt.
3. Stand-Seite: Ohne `?view` erscheint die Liste wie bisher. „Lageplan“ setzt `?view=plan`, zeigt Kacheln als Links auf `/hives/{id}` mit Namen und „Reihe · Platz“, darunter „Ohne Platz“. Eine Dublette zeigt den Text „2 Völker auf diesem Platz“.
4. Ohne Schreibrecht (VIEWER) ist der Lageplan sichtbar, aber es gibt keinen Weg zum Bearbeiten (wie bisher kein „Bearbeiten“).
5. Offline mit neuem Schnappschuss: Der Lageplan erscheint aus `hives:`. Bei altem Schnappschuss ohne die Felder: Hinweistext, kein Fehler. Ein Test prüft, dass `saveHives` genau die Felder `id, name, status, apiaryId, inspectionType, positionRow, positionCol` speichert.
6. Die Runde-Tests (`round_test.go`, `round.test.tsx`) bleiben unverändert grün.
7. Browserablauf `imkerei/lageplan`: Stand mit drei Völkern anlegen. Volk 1 per Formular auf Reihe 1 / Platz 2 setzen (nur Tastatur: Tab, Eingabe, Enter), Volk 2 per API auf (0,1), Volk 3 ohne Platz. Dann „Lageplan“: Volk 2 links von Volk 1, Volk 3 unter „Ohne Platz“, jede Kachel ≥48 px hoch und breit. Volk 3 per API auf (0,1) setzen: „2 Völker auf diesem Platz“. Bei 360 px keine waagerechte Scrollleiste der Seite, hell und dunkel, axe ohne Befund. Netz aus (ohne Neuladen): Lageplan aus dem Schnappschuss. `docs/browserpruefung.md` beschreibt den Ablauf.
8. `no-fixed-colors.test.ts` und `i18n.test.tsx` sind grün (keine festen Farben, alle Schlüssel in de und en).

## Sicherheit & Datenschutz
Rechte prüft weiter der Server (`PATCH /api/hives/{id}` ab EDITOR). Die Oberfläche blendet nur aus. Reihe und Platz sind keine personenbezogenen Daten. Neu im Browser sind nur diese zwei Ganzzahlen je Volk im vorhandenen Schnappschuss `hives:`, mit derselben Frist und Löschung wie dieser (Frist 7 Tage, Löschen bei Kontowechsel). Begründung: Ohne sie gibt es ohne Netz keinen Lageplan. Die Ansicht steht nur in der URL. Keine Logs, keine Modulgrenze berührt.

## Bedienung
Kein Assistent, deshalb kein „Später“/„Jetzt nicht“. Die Bedienung ohne Ziehen erfüllt WCAG 2.5.7: Der Platz wird nur über zwei Formularfelder gesetzt. Kacheln und Umschalter haben mindestens 48 px (2.5.8). Platz und Dubletten stehen als Text da, nicht nur als Farbe (1.4.1). Fokus ist sichtbar, alle Texte laufen über i18n.

## Vorbild
Stockkarte `pages/apiaries/components/hives-layout/hives-layout.tsx` (Raster aus `positionRow`/`positionCol`, darunter „Ohne Platz“, archivierte ausgeblendet) und `components/hive-minimap` (Raster nur über den belegten Bereich). Nicht übernommen: Ziehen und Ablegen als einzige Bedienung, feste 5×5 als Start und das stille Überschreiben bei Dubletten.

## Später
Ziehen und Ablegen bzw. Verschieben mit Pfeiltasten im Raster als Zusatz zum Formular. „Plätze tauschen“ in einem Schritt (Sammel-`PATCH`). Minikarte der Nachbarn auf der Volk-Seite. Benannte Reihen je Stand (z. B. „Bank Süd“).
