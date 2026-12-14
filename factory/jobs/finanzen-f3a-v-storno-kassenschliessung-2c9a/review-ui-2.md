# UI-Review Runde 2

Geprüft: Diff 5b4e3f36 (`entry-list.tsx` ClosedBoxNote, Texte, Tests) und alle acht Fotos 05 (zugeklappt) und 06 (aufgeklappt) in mobile-hell, mobile-dunkel, desktop-hell, desktop-dunkel.

Fotos:
- mobile-hell 05: zwei Karten (K1-2026-0010/-0011), je eine Zeile „Storno nicht möglich: Kasse „Sommerfest 0“ ist geschlossen.“ plus Knopf „Warum? Wie weiter?“ mit Pfeil nach unten. Karten kurz, kein Seitenrollen, Kontrast gut.
- mobile-hell 06: Pfeil zeigt nach oben, Grund und nächster Schritt stehen darunter, Text bricht sauber um, Knopf „Zu den Konten“ beginnt darunter (am Bildrand von der Navigationsleiste verdeckt, nur Scrollposition des Fotos). Kein Seitenrollen.
- mobile-dunkel 05 und 06: gleiches Bild, hellgrüner Aufklapper und Text auf dunklem Grund gut lesbar.
- desktop-hell 05: Tabelle, Zeilen K1-2026-0010/-0011/-0025/-0026/-0046/-0047 sind wieder niedrig; Hinweis zwei Zeilen plus Aufklapper in der Aktionsspalte, andere Spalten unverändert.
- desktop-hell 06: nur die aufgeklappte Zeile (K1-2026-0047) wird höher; Text bricht in der schmalen Spalte sauber um, „Zu den Konten“ und Hilfe „Stornieren nach dem Schließen“ (Symbol mit Text) stehen darunter, nichts sprengt die Tabelle.
- desktop-dunkel 05 und 06: dasselbe, Kontrast ok.

## Befunde
Keine „hoch“ oder „mittel“.

Ohne Befund geprüft: nur Token-Klassen (text-on-surface-variant, wiederverwendete Button/HelpLink), keine festen Farben, keine Inline-Styles. Aufklapper ist echter Button mit aria-expanded, aria-controls, Label mit Belegnummer, min-h-12 (≥ 48 px, vom Test geprüft); Fokus über den Button-Standard sichtbar. Zustand erkennbar nicht nur über Farbe: Pfeil dreht sich, zugeklappter Teil ist `hidden`. Hilfe immer mit Text. break-words und whitespace-normal fangen Deutsch/Finnisch ab. Keine externen Quellen, offline unverändert.

Urteil: OK
