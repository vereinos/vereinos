# UI-Review Runde 1

Geprüft: Diff `web/beitraege` (app-nav.tsx, Locales, group.test.tsx, package.json) und je Motiv (mobile-hell, mobile-dunkel, desktop-hell, desktop-dunkel) die Fotos `menugruppe/02-menu-mit-gruppe`, `03-mehr-mit-gruppe`, `04-raster-mit-gruppe`. Der Diff enthält keine neuen Farben, Inline-Styles oder Komponenten; nur ein Attribut `group` am gemeinsamen `<vos-nav>` und ein Locale-Schlüssel (de/en).

## Beobachtungen an den Fotos
- **02 Menü, mobil (hell und dunkel):** Bar mit Kassenbuch, „Kassenbe…“, Beiträge (aktiv, Pille hinterlegt), Gruppentest, Mehr. „Beiträge“ ist vollständig lesbar. Aktiv-Markierung ist in beiden Themen klar (Pille plus fetter Text, nicht nur Farbe).
- **02 Menü, Desktop (hell und dunkel):** Rail mit Titel „Finanzen“, darunter Kassenbuch, Kassenbericht, Beiträge (aktiv), Gruppentest, Mehr. Genau ein aktiver Eintrag.
- **03 Mehr (alle vier):** Einzug, Mandate, Zahler, Sätze, Ermäßigungen, Einrichtung sind alle da und erreichbar; mobil als Bottom-Sheet mit Zeilen ≥ 48 px, Desktop als Popover neben der Rail, „Schließen“ sichtbar. Texte in beiden Themen gut lesbar.
- **04 Raster (alle vier):** Kacheln „Verein“, „Finanzen“ (markiert), „Mein Bereich“; keine Kachel „Beiträge“. Wie in AK 5 gefordert.
- Hell/dunkel: keine Auffälligkeiten sichtbar; axe war laut Baubericht grün (56/56).

## Befunde
1. [niedrig] web/beitraege/src/components/app-nav.tsx – Die Beschriftung „Kassenbe…“ in der Bar bei 360 px ist nicht von diesem Job verursacht: „Kassenbericht“ ist eine Gruppenseite der Testvorlage `finanzen` (im echten Betrieb nur „Kassenbuch“, „Beiträge“). „Beiträge“ (de) und „Fees“ (en) sind kurz genug. → Nichts zu tun. Hinweis für den Kern unten.
2. [niedrig] modules/beitraege/module.json (Symbol `people`) – Doppeltes Symbol: In der Bar tragen im Testkern „Beiträge“ und „Gruppentest“ dasselbe Symbol, unter „Mehr“ zusätzlich „Zahler“. Die Spec nimmt die Wiederholung bei „Zahler“ bewusst hin; die Doppelung in der Bar stammt aus der Testvorlage, nicht aus echten Modulen. Die Beschriftung bleibt unterscheidbar, keine Information nur über das Symbol. → Beibehalten.
3. [niedrig] Foto mobil 03 – „Einrichtung“ ist als Zeile hinterlegt (Fokus/Hover-Zustand vom Test, nicht aktiv). Kein Fehler, nur erwähnt, damit niemand es als „aktiv“ liest. → Nichts.
4. [niedrig] Seitenüberschrift „Sollliste“ steht unter der Navigationsbeschriftung „Beiträge“ (und der Kopfzeile „Beiträge“). Das ist so festgelegt (Sollliste fällt als Kind weg). Ein Screenreader-Nutzer hört „Beiträge“ (aktiv) und die Überschrift „Sollliste“, beides stimmig. → Beibehalten.

Erreichbarkeit der eigenen Seiten: Einzug, Mandate, Zahler, Sätze, Ermäßigungen, Einrichtung sind im Testkern alle unter „Mehr“ erreichbar. In einer echten Installation (Kasse + Beiträge) stehen Einzug und Mandate laut Baubericht in der Bar. Eigene Seiten wie `/report` bleiben über „Beiträge“ aktiv (Test deckt `/report`, `/item`, `/charge-run` ab).

## Hinweise für eine Backlog-Zeile (Sache des Kerns `<vos-nav>`, nicht dieses Jobs)
- Die Bar kürzt Beschriftungen mit „…“ (hier „Kassenbe…“) ohne Tooltip/`title`; bei fünf Zielen und 360 px sind lange Namen aus Gruppenseiten anderer Module abgeschnitten. Vorschlag: kürzere Pflicht-Kurznamen in `sdk/nav.md` (z. B. ≤ 10 Zeichen) oder zweizeilige Umbrüche, und ein `title`/Zugriffsname mit dem vollen Text.
- Desktop-Rail (80 px) ist für „Kassenbericht“ knapp: Text reicht fast bis an die Ränder (Finnisch/Griechisch wären länger). Vorschlag: Rail-Beschriftung umbrechen oder kürzen mit Tooltip.
- Die Rail endet im Foto bei ca. 800 px Höhe, der Inhalt ist länger (Vollseitenfoto; ob die Rail beim Scrollen sticky ist, bitte im Kern prüfen).
- Die Symbole für Gruppenseiten verschiedener Module können sich wiederholen (`people`, `list`); der Kern könnte Doppelungen innerhalb einer Gruppe erkennen und warnen (analog zur Konsolenwarnung `menu group`).

Urteil: OK
