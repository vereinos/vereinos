# UI-Review Runde 2

Geprüft: `git show 7ea129e2 ecd07048 -- web/finanzen` und Fotos aus `.cache/browsercheck/20261201T140641Z/screenshots/finanzen/eingangskorb/`.
Gesehen: mobile-hell 09, 10, 14, 15, 16, 22, 26; mobile-dunkel 14, 16, 22; desktop-hell 16, 22.

## Befunde
1. [niedrig] Runde-1-Befund erledigt: Das Hilfe-Symbol steht nicht mehr neben dem Text, sondern in einer eigenen Zeile unter dem Hinweis. Auf 26 läuft der Text über die volle Breite, „Hilfe“ steht dort mit Beschriftung („Hilfe zum Stichtag ändern“), nie allein.
2. [niedrig] Foto 26 – Die Beschriftung „Hilfe zum Stichtag ändern“ passt nach dem Zusammenlegen der Hilfe-Abschnitte (Anker jetzt `#stichtag`) nicht mehr ganz → optional „Hilfe zum Stichtag“.
3. [niedrig] Foto 16, 22 – Der neue Hinweis und die Hilfe im Quellen-Kopf sind lesbar, brauchen aber Platz: Der Hinweis nimmt mobil etwa 270 px Höhe, ein Teil davon ist Leerraum zwischen Text und Link. Kein Mangel.

## Geprüft ohne Befund
- Hinweise heben sich ab, ohne zu schreien (16, 14, 09, 26): Alert-Fläche in Surface-Variante, Info- bzw. Haken-Symbol, Fließtext in `on-surface`; kein Rot, kein Warnorange. Hell und dunkel (16, 14) bleiben Text und Link deutlich lesbar; der Link ist primär eingefärbt und unterstrichen, also nicht nur über Farbe erkennbar. Nur Token-Klassen im Diff (`text-body-medium`, `text-on-surface-variant`, `text-primary`), keine festen Farben, keine Inline-Styles.
- Knopf: „Jetzt abholen“ in der Ergebnismeldung (14, 09) ist etwa 96 px hoch bei 2x, also etwa 48 px. Der Link „Stichtag prüfen oder ändern“ hat `min-h-12`. „Buchen“ und „Ignorieren“ (16) sind etwa 48 px hoch und stehen nebeneinander.
- „Hilfe“ nie als Symbol allein in einer Zeile: Auf 16 gibt es kein Hilfe-Symbol im Hinweis; auf 26 ist es beschriftet; „Vorschläge“, „Quellen“ und „Eingangskorb“ tragen es neben der Überschrift.
- 360 px: Auf allen gesehenen Fotos keine horizontale Seitenrolle; Meldungen, Karten und Listen brechen innerhalb der Spalte um.
- Quellenkarte mit dem längeren Storno-Satz (22, hell und dunkel): Der Satz bricht in der Wertespalte sauber um (7 Zeilen), nichts läuft heraus, Zeilen darunter bleiben ausgerichtet. Der Satz ist klein, aber im Kontrast ausreichend. Auf Desktop (22) steht er breit in der Karte, zweispaltige Karten ohne Bruch.
- Desktop (16): Hinweis liegt über die Formularbreite, Knöpfe darunter, keine Lücke im Layout.
- Listen 10 und 15: Zustand als Text im Chip („Ignoriert · vor dem Stichtag“, „Offen“), nicht nur über Farbe.
- Sprachen: Texte über i18n (de und en); Flex-Spalten mit `min-w-0`, daher kein Bruch durch längere Übersetzungen zu erwarten.

Urteil: OK
