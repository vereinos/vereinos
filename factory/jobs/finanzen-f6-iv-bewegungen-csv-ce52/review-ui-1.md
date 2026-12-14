# UI-Review Runde 1
Geprüft: Diff `web/finanzen`, Fotos mobile-hell/-dunkel und desktop-hell (08, 09, 11).

## Befunde
1. [niedrig] web/finanzen/src/components/reserve-moves.tsx:75 – Chip „nach Prüfung eingetragen“ bricht bei 360 px zweizeilig um und ist in Zeile 2 ca. 320 px breit, das Hilfe-Symbol steht mit Abstand rechts daneben (Foto 09 mobil). Kein Überlauf, aber der Abstand Chip–Symbol wirkt etwas groß → optional enger setzen.
2. [niedrig] reserve.tsx (Actions) – Die Meldung „Heruntergeladen als …“ steht unter „Drucken in der Hilfe“ (Foto 08). Sie ist per `Message` erreichbar, ein Live-Region-Verhalten (role=status) ist aus dem Diff nicht ersichtlich → prüfen, ob `Message` es setzt.

## Prüfpunkte
- 360 px: „Drucken“ und „Bewegungen als CSV“ untereinander über volle Breite, keine horizontale Rolle, Höhe auf dem Foto ca. 47 px bei 2-fach Skalierung, also ca. 95 px Bildschirm-Pixel = ca. 48 px CSS (Standard-Button, unverändert wiederverwendet) → ≥ 48 px erfüllt.
- Desktop: nebeneinander (`medium:flex-row`), Hilfelink dahinter, sinnvoll.
- Druck: äußerer Container `print:hidden` (reserve.tsx, Actions) umfasst beide Knöpfe, Hilfelink und Meldungen; gleiche Ausblendung wie vorher bei „Drucken“. Der Test prüft `closest('.print\\:hidden')`. OK.
- Chip: höchstens zwei Zeilen in allen drei Fotos, Hilfe-Symbol daneben (`iconOnly`, mit Label `afterAuditHelp`), Text statt nur Farbe. Hell und dunkel gut lesbar.
- Tokens: keine festen Farben, keine Inline-Styles im Diff (Suche leer); Komponenten `Button`, `Badge`, `HelpLink`, `Message`, `ChangeError` wiederverwendet; Icon `Download` mit `aria-hidden`.
- Hell/Dunkel: Outline-Knöpfe und Rand erkennbar, Kontrast optisch ausreichend (nicht gemessen; axe läuft über browsercheck).
- i18n: de/en vorhanden; „Bewegungen als CSV“ (Finnisch/Chinesisch etc. nicht Teil der Quellen) bricht mit `flex-col`-Stapelung auf dem Handy nicht aus. Kürzerer Chip-Text entschärft lange Übersetzungen.
- PWA: Download über vorhandenes `saveFile`, nichts extern; offline fällt der Abruf in `ChangeError`.
- Knopf `disabled={busy}` verhindert Doppelklick, Fokus bleibt auf dem Knopf.

Urteil: OK
