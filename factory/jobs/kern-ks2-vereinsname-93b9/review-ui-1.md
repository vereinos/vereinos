# UI-Review Runde 1

Geprüft: Diff (report.css, printout/*.go, closing.tsx) und die drei Screenshot-Gruppen.

## Befunde
1. [niedrig] modules/finanzen/internal/printout/report.css:14 – Gewichtung ist im CSS richtig (`.club { font-weight: 600 }`, 1rem, h1 1.4rem/fett). Dass der Name im Screenshot nicht fett wirkt, liegt an der Schrift im Test-Container: Auch h1 („Kassenbericht 2025“), „ENTWURF“ (`bold`) und Tabellenköpfe (600) erscheinen dort ungefettet; die Schrift hat offenbar nur ein Gewicht. Kein Fehler der Änderung → nichts zu tun. Hierarchie bleibt auch so lesbar (Name kleiner als Titel, ENTWURF durch Rahmen und Versalien abgesetzt).
2. [niedrig] Hierarchie Name/ENTWURF/Titel – Reihenfolge Name → Rahmen „ENTWURF“ → Titel ist stimmig; Abstand (p-Rand 0,4 rem) im Kassenbericht Desktop und Prüfbericht mobil gleichmäßig, nichts gequetscht. Kein Handlungsbedarf.
3. [niedrig] Langer Name – `.club` hat `overflow-wrap: anywhere`, im Nachweis `break-words`; ein langer Name bricht um und erzeugt keine Seitenrolle, auch ohne Leerzeichen (zh/el/bg brechen ohnehin). Kein Handlungsbedarf.
4. [niedrig] web/finanzen/src/pages/closing.tsx:584/636 – Doppeltes `hidden print:block` (Wrapper und `<p>`) ist redundant, aber harmlos; am Bildschirm ist der Name unsichtbar (Wrapper `hidden`), im Druck sichtbar (Screenshot 02: Name über „Gedruckt am“, 1 Zeile Abstand zum Satz davor durch das Flex-Gap, kein Doppelabstand). → Optional das innere `hidden print:block` entfernen.
5. [niedrig] Tokens – in web/ nur `text-title-medium`, `text-body-medium`, `break-words`; keine festen Farben, keine Inline-Styles. In report.css nur Systemfarben (`CanvasText`, `GrayText`), keine neuen Farbwerte. Alles gut.
6. A4-Druckregeln: Diff an report.css ist genau die eine Zeile `.club`; Go-Seiten unverändert bis auf die Zeile im Kopf (Test belegt Byte-Gleichheit ohne Namen). Der Name wird im Template escaped.
7. Bekannt, nicht angelastet: Kassenbericht bei 360 px zu breit (F4a-iv). Der Prüfbericht mobil (Screenshot 03) bricht sauber um.

Hell/Dunkel: Druck ist schwarz auf Weiß über Systemfarben, im Dunkel-Screenshot gleich; Kontrast unkritisch. Keine neue Interaktion, daher Tastatur/Fokus nicht betroffen. Keine externen Schriften.

Urteil: OK
