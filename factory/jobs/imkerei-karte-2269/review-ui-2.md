# UI-Review Runde 2

## Befunde

Geprüft wurde Befund review-ui-1 Nr. 1 (hoch, Kontrast der Leaflet-Attribution im Dunkelmodus).

`web/imkerei/src/index.css` setzt jetzt alle übernommenen Leaflet-Regeln (Attribution, Zoom-Leiste/-Knöpfe inkl. `:hover`/`:focus-visible`/`.leaflet-disabled`, Marker) über den Selektor-Kopf `.apiary-map.leaflet-container …`. Damit hat jede dieser Regeln mindestens drei Klassen-Selektoren, mehr als jede konkurrierende Leaflet-Default-Regel (höchstens zwei Klassen bzw. Klasse+Element) – das Token gewinnt unabhängig davon, ob `leaflet.css` vor oder nach `index.css` ins CSSOM eingefügt wird. Der Build-Bericht nennt zusätzlich zwei bisher nicht gemeldete Gleichstände (`.leaflet-touch .leaflet-bar`-Rand, `.leaflet-bar a:focus`-Hintergrund), die mit derselben Änderung mitbehoben wurden – plausibel und im Diff nachvollziehbar.

Stichprobe an den Screenshots aus `.cache/browsercheck/20261103T104421Z/screenshots/imkerei/karte/`:
- `desktop-dunkel/05-karte-am-stand.png`, `mobile-dunkel/05-karte-am-stand.png`: Attribution jetzt dunkler Grund mit hellem Teal-Linktext, gut lesbar; per Pixelprobe Hintergrund ≈ rgb(27,33,30), Linktext deutlich heller (ca. rgb(127,197,167) am Glyphenrand) – stimmt mit dem im `build.md` berichteten Kontrast 9,65:1 überein, weit über den geforderten 3:1/4,5:1.
- `desktop-dunkel/03-ort-auf-der-karte-gewahlt.png`: gleiches Bild im Formular, ebenfalls gut lesbar; Zoom-Knöpfe und Marker unauffällig, Fokusrahmen (Token `--color-ring`) vorhanden.
- `desktop-hell/05-karte-am-stand.png`, `mobile-hell/05-karte-am-stand.png`: Hellmodus weiterhin unauffällig, dunkler Attributionstext auf hellem Grund.

Keine horizontale Seitenrolle, Zoom-Knöpfe weiterhin 48×48 px, Marker über Token, Attribution-Link per Fokusring erreichbar. Kein neuer UI-Befund in diesem Diff; die übrige Änderung (`mapConfig`-Regex in `main.go`) betrifft keine Oberfläche.

Urteil: OK
