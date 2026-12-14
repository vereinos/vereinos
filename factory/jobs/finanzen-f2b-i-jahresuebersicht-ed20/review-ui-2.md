# UI-Review Runde 2
Geprüft: Diff b407dec6 (nur neue Oberflächenteile) und Browsercheck-Lauf 20261126T104636Z (24/24 grün, Screenshots `uebersicht/*`). Die Kartenzeilen mit Hilfe-Symbol im Kassenbuch sind auf den Screenshots nicht im Bild (Seite oben abgeschnitten); dort Beurteilung nach Code.

## Befunde
1. [niedrig] web/finanzen/src/components/entry-list.tsx:153 – Das Hilfe-Symbol an jeder Karte (am Handy 4 und mehr identische Links „Wie wird der Bestand gerechnet?“) wiederholt sich: Screenreader-Nutzer hören den gleichen Link bei jeder Karte, und die 48-px-Zielfläche macht die Zeile höher als nötig. Mechanisch korrekt (Ziel 48×48, Name per sr-only, Symbol aria-hidden, Fokusring vorhanden). → Nicht blockierend. Wenn es unruhig wirkt: Symbol nur an der ersten Karte oder einmal über der Liste (der Hinweis `balance-note` steht ohnehin per aria-describedby an der Liste).
2. [niedrig] web/finanzen/src/components/page.tsx:28 – Der Icon-Link öffnet in neuem Tab, sagt das aber weder sichtbar noch für Screenreader (wie bei den übrigen HelpLinks, daher kein neuer Fehler). → Bei Gelegenheit im gemeinsamen HelpLink ergänzen.
3. [niedrig] web/finanzen/src/pages/overview.tsx:152 – Erklärzeilen sind kurz, stehen direkt unter dem Knopf, sind per aria-describedby verbunden und haben Token-Farben (`text-on-surface-variant`). Im Screenshot (360 px, dunkel) kein Überlauf, Knöpfe ≥ 48 px, gut lesbar. Die Warnung `reportBroken` ist Text in `text-error` (nicht nur Farbe), Knopf bleibt bedienbar, Warnung hängt in der Beschreibung des Knopfes. → Keine Änderung nötig. Ein vorangestelltes Wort wie „Achtung:“ im Text würde die Warnung auch ohne Farbe noch klarer machen.

## Übrige Punkte
- whitespace-nowrap an Beträgen: bei 360 px kein horizontaler Überlauf im Browsercheck (Prüfung „overflow“ grün); in der Karte (`flex-wrap`, `justify-between`) bricht die Zeile bei langen Bezeichnern (Finnisch) um statt zu laufen. In Ordnung.
- Hell/Dunkel: nur Token-Klassen, keine festen Farben, keine Inline-Styles; axe ohne Verstöße (9 ungeprüft, Hinweis).
- Erklärzeilen und Kopfzeile des Spaltenkopfs (`inline-flex nowrap`) in der Tabelle: Spaltenkopf wird durch das Symbol etwas breiter, Tabelle scrollt auf dem Handy nicht (dort Karten).

Urteil: OK
