# UI-Review Runde 2
Geprüft: Diff 12e98b59 (web/) und die Fotos in WT/.cache/browsercheck/20261130T115315Z/screenshots/beitraege/abrechnung/ (mobile hell/dunkel Tennis-Karte; desktop hell/dunkel bei 900 px; desktop hell Tabelle mit Summenzeile; mobile und desktop hell "Wenige Mitglieder").

## Befunde
1. [niedrig] web/beitraege/src/pages/report.tsx:113 (HelpLink mit `-ms-3` im Fließtext) – Auf 360 px springt die letzte Textzeile ("wurde.") deutlich nach unten: Die 48-px-Zielfläche des Links vergrößert die Zeilenbox, zwischen Zeile 2 und 3 entsteht eine Lücke von etwa einer Zeilenhöhe. Dasselbe im Hinweis "Vor der Weitergabe". Lesbar, Link bleibt sichtbar und tippbar, aber etwas unruhig. Die Zielfläche ist erfüllt, also kein Mangel → Link in eigene Zeile unter den Text setzen (wie "Hilfe" oben) oder als Flex-Zeile (Text, Link umbrechend), dann kein Lückensprung.
2. [niedrig] report.tsx (SmallMark) – "Wenige Mitglieder" je Zeile ist ein Text (label-medium, on-surface-variant) unter dem Zeilennamen, nicht nur Farbe: barrierefrei in Ordnung, Kontrast ausreichend in beiden Themen. Klein, aber lesbar → so lassen.
3. [niedrig] Desktop 1280 px, Foto 02: Die Kurzerklärung und der Link stehen auf einer Zeile, der Link sitzt wegen der Zielfläche ein paar Pixel tiefer als der Text (Grundlinien nicht ganz gleich). Optisch vertretbar → ggf. `items-center` in einer Flex-Zeile.
4. [niedrig] Mobile Foto 03: Die Gesamt-Karte ("Gesamt") zeigt alle neun Beträge mit Nullen, die Abteilungskarte nicht. Bewusst (Test erwartet es) und für die Buchhaltung sinnvoll → so lassen.

## Bewertet
- Tabelle erst ab 1200 px: Bei 900 px (hell/dunkel) sind Karten sichtbar, Offen und Ist ohne Seitenrolle erreichbar. Bei 1280 px passen alle zehn Spalten ohne Scrollen. Gut.
- Fixierte erste Spalte: Hintergrund `bg-surface-container-low` deckt Scrollinhalt ab; auf den Fotos nicht gescrollt, Logik stimmig (Tokens, kein fester Wert).
- Summenzeile (Tabelle): `bg-surface-container`, `border-t-2`, fett – klar abgesetzt, nicht nur über Farbe (Linie plus Fettdruck). Karten-Summe mit Fläche und Oberkante ebenso. Gut.
- Karten: keine Nullbeträge, bei einer Beitragsart keine doppelte Summe ("Beitragsart: Tennis"); Offen in Rot plus Beschriftung "Offen" (Information nicht nur über Farbe). Rot auf Hell/Dunkel (hell: kräftiges Rot, dunkel: helles Rosa) mit ausreichendem Kontrast.
- Hell/Dunkel: beide Themen unauffällig, Linkfarbe lesbar.
- Tokens: nur Klassen aus dem Design-System, keine festen Farben oder Inline-Styles. Texte über i18n (de, en).
- Sprachen: `break-words`, `whitespace-nowrap` nur bei Beträgen, `grid-cols-[1fr_auto]` fängt lange Bezeichnungen (Finnisch) ab.

Keine Befunde hoch oder mittel.
Urteil: OK
