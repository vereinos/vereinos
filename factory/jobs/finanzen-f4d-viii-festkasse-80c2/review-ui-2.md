# UI-Review Runde 2
Gesehen (Ordner `.cache/browsercheck/20261201T085048Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/<projekt>/festkasse-mit-freigabe/`): mobile-hell 01, 05, 06; mobile-dunkel 01, 06, 08. Diff a54d76b2 und 8a7895fa (web/): nur Texte, `tone`-Wechsel und Testfoto; keine festen Farben, keine Inline-Styles.

## Befunde
1. [erledigt] Runde 1 Befund 1 (Hinweis im Dialog „Festkasse öffnen“) – 01-…-anfang-mit-vier-augen.png zeigt in hell und dunkel den Dialoganfang. Der Hinweis „Das Vier-Augen-Prinzip ist eingeschaltet …“ steht vollständig im Bild (9 Zeilen, nichts abgeschnitten), gut lesbar, Kontrast in beiden Themen ausreichend, Fokusring am Feld „Name“ deutlich. Kein Seitenrollen. Die Knöpfe liegen unter dem Bildrand (Dialog scrollt, wie in Runde 1 geprüft: ganz sichtbar, ≥ 48 px).
2. [erledigt] Runde 1 Befund 2/3 (Schließen-Dialog) – 06: Text kürzer (Hinweis 8 Zeilen), „Schließen beantragen“ ist nicht mehr rot, sondern Primärfarbe (hell dunkelgrün mit weißer Schrift, dunkel hellgrün mit dunkler Schrift; Kontrast gut). Dialog passt ganz in 360 px, beide Knöpfe vollständig sichtbar, kein Überlauf.
3. [niedrig] 01/06 – Der Alert im Dialog hat weiterhin links viel Einzug und keine sichtbare Fläche, wirkt wie freier Text. Wie die bestehenden Dialoge, nicht blockierend → ggf. später im gemeinsamen Alert prüfen.
4. [ok] 05-freigaben-festkasse-offnen.png (hell) – Karte „Festkasse F1 öffnen“: „Name der Kasse   Freigabefest 0“ steht jetzt wie die übrigen Zeilen links Label, rechts Wert; „Bestätigen“/„Ablehnen“ ganz sichtbar, Status „Wartet“ mit Symbol und Text, kein Seitenrollen.
5. [ok] 08 (dunkel) – Fehlermeldung (weiß auf dunkelrot) vollständig lesbar, neuer Text „Lehne den Antrag ab oder bitte die beantragende Person …“ steht ganz im Bild; Information im Text, nicht nur in der Farbe.

Positiv: Alle neuen Texte brechen bei 360 px sauber um; Tokens statt fester Farben; Komponenten wiederverwendet. Lange Wörter (Finnisch usw.) nicht eigens geprüft; Hinweise sind Fließtext in umbrechenden Blöcken.
Urteil: OK
