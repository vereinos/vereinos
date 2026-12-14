# UI-Review Runde 1

Geprüft: Code von `reserves.tsx`, den drei Dialogen, `index.css` (Druck) und den Texten in de.json. Fotos aus `.cache/browsercheck/20261130T104600Z/screenshots/finanzen/ruecklagen/` angesehen:
- mobile-hell: 03-rucklagen-liste, 02-dialog-zufuhrung
- mobile-dunkel: 04-dialog-gegeneintrag, 05-rucklage-mit-gegeneintrag
- desktop-hell: 03-rucklagen-liste
- desktop-dunkel: 06-rucklagen-druckansicht

Nicht angesehen: 01, 07 sowie die übrigen Kombinationen. Nicht geprüft: Finnisch/Chinesisch am Bildschirm, 840–1279 px als Foto (nur aus dem Code).

## Befunde
1. [niedrig] web/finanzen/src/locales/de.json:1649 – Knopf „Löschen“ hat den Namen „Rücklage {name} löschen“. Die sichtbare Beschriftung steht darin nur als Teilwort in anderer Reihenfolge (WCAG 2.5.3 grenzwertig); die anderen Knöpfe beginnen mit der sichtbaren Beschriftung → „Löschen: {name}“, ebenso in en.
2. [niedrig] web/finanzen/src/pages/reserves.tsx:33 – `useXl()` fragt im Druck die Seitenbreite ab. Auf A4 hochkant (unter 1280 px) druckt die Seite die Bewegungskarten, nicht die Tabelle. Die `print:`-Regeln der Tabelle (Zeilen 508–516) greifen dort nie, das Foto 06 zeigt nur die Tabelle bei breitem Fenster. Beide Fassungen sind lesbar und nutzen Tokens → nur Hinweis; kein Umbau nötig, ggf. Kartenfassung im Druck einmal ansehen.
3. [niedrig] web/finanzen/src/pages/reserves.tsx:436 – Am Handy steht der Wert „nicht eingetragen“ in einer eigenen Zeile rechtsbündig unter „Geplantes Jahr der Verwendung“ (Foto mobile-hell 03). Die Zeile ist lesbar, wirkt aber lose → Wert linksbündig oder in derselben Zeile; rein kosmetisch.

## Geprüft und in Ordnung
- Tokens: keine festen Farben, keine Inline-Styles in Seite und Dialogen; `Alert`, `Badge`, `Button`, `Select`, `Field`, `Choice`, `Check`, `FormDialog`, `ConfirmDialog` wiederverwendet. Druck-CSS nutzt nur Systemfarben (`Canvas`/`CanvasText`) und erzwingt `color-scheme: light`; Foto 06 (desktop-dunkel) ist hell auf Weiß, Knöpfe und Jahresauswahl sind ausgeblendet, Karten und Zeilen brechen nicht innen (`break-inside: avoid`).
- 360 px: einspaltige Karten, Knöpfe volle Breite und rund 48 px hoch (Foto mobile-hell 03), keine horizontale Rolle, Beträge mit `whitespace-nowrap`, lange Texte mit `break-words`. Dialog mobil: Knopfleiste „Abbrechen“/„Eintragen“ im sichtbaren Bereich (mobile-hell 02, mobile-dunkel 04), Häkchen und Optionen mit großen Tippflächen.
- 840–1279 px (aus dem Code): Karten mit zweispaltigen Kennzahlen (`medium:grid-cols-2`), Tabelle erst ab 1280 px; sinnvoll. Desktop 1280 px (Foto desktop-hell 03): feste Spalten, Betrag rechtsbündig, Aktionsspalte, Kopf mit `scope="col"` und `caption`.
- Hell/Dunkel: Kontrast in den gesehenen Fotos unauffällig; „berichtigt“ ist als Text mit Umrandung gekennzeichnet, Gegeneinträge zusätzlich durch Vorzeichen „−“ und Wort „Gegeneintrag zur …“, nicht nur über Farbe.
- Barrierefreiheit: Hinweise als `Alert role="note"` mit `aria-label`, Info-Symbol `aria-hidden`, kleine Hinweise mit `sr-only`-Präfix, nicht als Fehler. Knöpfe „Zuführung eintragen: {name}“ und „Gegeneintrag zur …“ beginnen mit der sichtbaren Beschriftung. Fokus kehrt nach Schließen zur Überschrift oder zum Auslöser zurück (`useReturnFocus`). Fehler stehen am Feld (`Field error`), 409 auf der Seite. Der Zähler „n / 200“ hat `aria-live="polite"`. Leseansicht: Knöpfe nur mit `may.close`.
- PWA/i18n: keine externen Schriften oder CDNs, alle Texte über i18n (de + en); Beschriftungen sind kurz, Umbrüche in Karten und Zeilen sind möglich.

Urteil: OK
