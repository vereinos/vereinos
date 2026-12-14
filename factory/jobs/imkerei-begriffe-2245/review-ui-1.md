# UI-Review Runde 1
Geprüft: Diff main...HEAD, Oberfläche betroffen über locales/de.json, en.json, stock-history-dialog.tsx, stock-movement-dialog.tsx (Code- und Textprüfung, kein Browserlauf).

## Befunde
1. [niedrig] web/imkerei/src/locales/de.json (Mittel-Charge) – „Andere Charge des Mittels eingeben …“, „Charge des Mittels (optional)“ und „Keine offene Charge des Mittels im Lager.“ sind länger; bei 360 px und Finnisch/Griechisch kann ein Select-Eintrag oder Label umbrechen → Labels und Hinweise brechen bereits um (break-words, flex-wrap im Verlauf); nur beim nächsten browsercheck-Lauf (360 px) bestätigen, keine Änderung nötig.
2. [niedrig] stock-history-dialog.tsx:30-32 – Lot-Zeilen: flex-wrap, min-w-0, break-words an „Ch.-B. {{lot}}“/„L {{lot}}“; lange Losnummern (bis 40 Zeichen) brechen nicht über den Rand. Kein Befund.
3. [niedrig] stock-history-dialog.tsx:75 – Detailzeile mit break-words, kürzere Labels („Ch.-B.“, „L“) verkürzen sogar. Kein Befund.

Weitere Punkte: keine festen Farben, keine Inline-Styles, Tokenklassen unverändert, keine neuen Komponenten. Bedienelemente unverändert (min-h-12 am Link). Hell/Dunkel, Fokus, Rollen unverändert; Label „Losnummer“ im Movement-Dialog bleibt über Field mit Label verknüpft. Keine externen Ressourcen; Offline-Verhalten unverändert. Abkürzung „Ch.-B.“ steht mit Kontext (Verlauf des Mittels), kein Barrierefreiheitsproblem im Sinne von Information nur über Farbe. Übersetzungsschlüssel in de und en gleich (laut build.md).

Urteil: OK
