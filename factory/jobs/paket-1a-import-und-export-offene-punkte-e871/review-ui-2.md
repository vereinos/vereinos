# UI-Review Runde 2

Geprüft: Commit 943e0060b (Oberfläche und Texte de/en) und 14 der erneuerten Bilder in `bilder/` (360 px und Computer, darunter beide Bilder im dunklen Design). browsercheck --core laut `build.md` grün (228/228), nicht selbst ausgeführt. Geändert sind nur Design-Tokens und vorhandene Bausteine (`buttonVariants`, `wrapButtonClass`, `summaryClass`), keine festen Farben, Inline-Styles oder externen Quellen.

Befunde aus Runde 1:
1. Trennlinie vor „beide übernehmen“ und `text-title-medium`: behoben, hell und dunkel gut abgesetzt.
2. `summaryClass` in `FoldedList`: behoben. `cn` kennt die M3-Schriftstufen, die Textfarbe der Fehlerfläche ersetzt also nur `text-primary`, nicht die Schriftgröße.
3. Fokus erst nach dem Rendern, bei jedem Versuch: behoben, mit Test.
4. „VereinOS-Kennung“: in den Texten des Imports und der Export-Auswahl vereinheitlicht.

Neu: Der Knopf „Zum Export“ ist 48 px hoch und bei 360 px sowie am Computer sauber umbrochen. Die längeren Fehler- und Hinweistexte laufen nicht über. Der Kopfbalken mitten in `bestaetigung-computer.png` und `bestaetigung-fehler-computer.png` kommt von der Aufnahme des fest stehenden Balkens, kein Layoutfehler.

## Befunde
1. [niedrig] web/app/src/components/club-import/preview-step.tsx:419 – Der rote Fehlertext und der graue Hinweis darunter stehen nur 4 px auseinander und lesen sich wie ein Absatz (`bestaetigung-fehler-360.png`). → Dem Fehlertext `mb-2` geben.
2. [niedrig] web/app/src/locales/de.json:3683 – `namesake_in_register` ist bei 360 px neun Zeilen lang und steht in jeder betroffenen Tabellenzeile erneut (`gleiche-namen-einer-schon-da-360.png`). → Bei Gelegenheit den Weg einmal über der Tabelle erklären und je Zeile nur kurz benennen; für diesen Job nicht nötig.

Urteil: OK
