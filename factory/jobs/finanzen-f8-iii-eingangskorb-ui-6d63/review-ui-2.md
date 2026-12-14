# UI-Review Runde 2
Geprüft: Diff c6dda559 und efab4e26 (`web/finanzen`), Fotos `.cache/browsercheck/20261201T095129Z/screenshots/finanzen/eingangskorb/`: mobile-hell 01–15, mobile-dunkel 06, 10, 12, 14, desktop-hell 08, 09, 11. Der Lauf ist der einzige neuere Finanzen-Lauf, steht aber auf c6dda559 (vor efab4e26).

Behoben aus Runde 1:
- Befund 1 (Fotos): Liste, Filter (Quelle, Zustand, Jahr, Konfliktfilter), Listenzeilen mit Chevron, ignorierte Einträge mit Grundangabe und die unteren Knöpfe „Buchen/Ignorieren“ sind bei 360 px belegt. Lange Texte brechen um, kein Seitenrollen.
- Befund 2 (Hilfe allein in Zeile): Hilfe steht als Symbol neben „Eingangskorb“, „Quellen“, „Vorschläge“, „Vorschlag“, hinter dem Stichtag-Satz, hinter dem Handlungssatz der Störungskarte und in beiden Dialogen in der Knopfzeile links von „Abbrechen“. Nirgends allein in einer Zeile.
- Befund 3 (Einzug): Symbole sitzen direkt hinter der Überschrift, einheitlich.
- Befund 4 (Kategorie): „Kategorie Spenden“ statt Code. Befund 5: Buchenformular ab `md` zweispaltig, „Buchen“ und „Ignorieren“ nebeneinander (Desktop 09).
- Ignorieren-Dialog 12: keine Vorauswahl, Knopf „Ignorieren“ blasser als aktive Knöpfe (hell und dunkel), als gesperrt erkennbar; Satz zur Endgültigkeit sichtbar.
- Hinweiszeile (14, 15): Karte mit Tokens (Container-Farbe, Primärfarbe für den Knopf), Symbol plus Text, Knopf „Zum Eingangskorb“ ≥ 48 px, kein Seitenrollen, in Hell und Dunkel lesbar, nicht aufdringlich. Auf dem Kassenbuch sitzt sie unter der Knopfzeile, davor Hilfe, „Kasse zählen“, „Buchen“ in einer Zeile.
- Störungskarte 06 (hell und dunkel): Satz bricht sauber um, Symbol und Text, Kontrast ausreichend.
- Keine festen Farben und keine Inline-Styles im Diff.

## Befunde
1. [niedrig] Foto mobile-hell 11 und desktop-hell 11 – Die Rückfrage zeigt unter der Überschrift nur das Wort „Text“, nicht den Erklärsatz. Das ist der Zustand vor efab4e26 (Schlüssel `inbox.duplicate.text` ist dort korrigiert, vitest deckt es ab). → Beim nächsten Browsercheck bestätigen, dass der Satz erscheint und die Karte darunter nicht verdrängt.
2. [niedrig] Fotos desktop-hell 08 und 11 – Die feste Kopfleiste und Seitenleiste stehen mitten im Foto, weil der Lauf noch scrollte. efab4e26 scrollt nur noch bei Touch; Desktop 09 (nicht gescrollt) ist sauber. → Mit dem nächsten Lauf bestätigen.
3. [niedrig] Foto 06/12 – Der gesperrte Knopf „Ignorieren“ hat geringen Kontrast (hell etwa 2:1, Text weiß auf hellem Grün). Für gesperrte Bedienelemente von WCAG ausgenommen und eindeutig als gesperrt lesbar; der Grund steht im Dialog. → Kein Eingriff nötig.
4. [niedrig] Foto mobile-hell 01 – Der Kopf „Quelle anschließen“ ist hier nicht sichtbar, die Karte läuft unter der Leiste weiter, die Knöpfe „Später/Jetzt nicht“ sitzen im Foto 02 vollständig. Nur Hinweis, kein Fehler.

Urteil: OK
