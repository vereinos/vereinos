# UI-Review Runde 1
Geprüft: Diff web/ (count.tsx u. a.), Screenshots 360 px hell/dunkel (Tageslosung, Gezählt, Fehlbetrag), browsercheck finanzen 28/28.

Positiv: nur Token-Klassen (bg-surface-container, text-error, rounded-large …), keine festen Farben, keine Inline-Styles; Input/Button/Select/Field/Alert aus web/ui wiederverwendet. Zeilen min-h-12 mit 8 px Abstand (Screenshot ca. 56 px Raster), inputMode numeric + pattern + enterKeyHint, sichtbares Label je Feld (Nennwert, "Stück" nur für Screenreader). Summenleiste sticky im Fluss (nicht fixed), sitzt über <vos-nav> (bottom = Inset + 0,5 rem), verdeckt am Ende nichts; scroll-mb hält das fokussierte Feld über der Leiste. Differenz nicht nur über Farbe (Text "Überschuss"/"Fehlbetrag", Vorzeichen). Fehlerfokus auf erstes aria-invalid, Fehlertext per aria-describedby. Gezählt-Ansicht: Druckknopf volle Breite, Kontrast hell/dunkel gut. Offline: Speichern/Drucken deaktiviert mit Begründung (aria-describedby). Keine externen Ressourcen.

## Befunde
1. [niedrig] web/finanzen/src/pages/count.tsx:326 – aria-live="polite" auf der Differenz meldet bei jeder Ziffer eine Ansage; beim Zählen von 15 Zeilen geschwätzig → Ansage entprellen (z. B. Live-Text erst ~1 s nach letzter Eingabe oder bei blur/Enter aktualisieren) oder Summe nur beim Verlassen des Feldes melden.
2. [niedrig] count.tsx:~305 – Die Leiste ist auf 360 px rund 105 px hoch; mit Bildschirmtastatur bleibt wenig Platz für die Eingabezeile (nur scroll-mb schützt). Im Browsercheck nicht prüfbar → manuell am Gerät testen; ggf. Leiste bei fokussiertem Feld auf eine Zeile (Gezählt/Differenz) verdichten.
3. [niedrig] count.tsx:~262 – Spalte der Nennwerte feste 4,5 rem; bei großer Systemschrift oder Währungen mit längerem Betrag kann "0,01 €" umbrechen/überlaufen → minmax(4.5rem,auto) oder Wert mit whitespace-nowrap prüfen.
4. [niedrig] Dunkel: Leiste (surface-container) hebt sich vom Hintergrund kaum ab (Schatten unsichtbar) → border border-outline-variant ergänzen.
5. [niedrig] Fehlerfokus für Kategorie/Bereich/Grund hängt davon ab, dass Field aria-invalid setzt; nicht im Diff verifiziert → kurz prüfen.

Urteil: OK
