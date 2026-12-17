# UI-Review Runde 1

Geprüft: Commit 3553530a3 (Listenpunkt im Schritt `explain`, Texte de/en, Hilfeseiten). Screenshots aus `.cache/browsercheck/1ecf/` (`core/modul-anbieter`, `03-assistent-erklarung`): 360 px hell und dunkel, Desktop hell. Browsercheck nicht selbst erneut ausgeführt.

- Material 3: vorhandene Liste wiederverwendet, keine neuen Klassen, Farben oder Inline-Styles.
- Responsiv: bei 360 px sauberer Umbruch, keine horizontale Seitenrolle; Bedienelemente unverändert. Der Dialog hat `max-h` und `overflow-y-auto` (`web/app/src/components/dialog.tsx`), bleibt also auch auf niedrigeren Bildschirmen bedienbar. Desktop unauffällig.
- Hell/Dunkel: gleiche Tokens wie die übrigen Punkte, in beiden Themen gut lesbar (axe prüft color-contrast laut Build-Bericht nicht; keine neue Farbkombination).
- Barrierefreiheit: echter Listenpunkt, reiner Text, keine neue Interaktion.
- PWA: keine externen Ressourcen, Text liegt im Sprachpaket.
- Sprachen: nur de und en haben `modules.publishers`; die anderen Sprachen fallen wie bisher auf Englisch zurück. Der Text bricht frei um.

## Befunde
1. [niedrig] docs/hilfe/de/module-anbieter.md:25 und docs/hilfe/en/module-anbieter.md:25 – Um die 60-Zeilen-Grenze zu halten, wurde der Absatz zu „Später“/„Jetzt nicht“ an den Absatz über Fingerabdruck und Passkey angehängt. Das ergibt am Handy einen sehr langen Textblock mit zwei Themen. → Bei Gelegenheit anderswo kürzen und den Absatz wieder trennen.
2. [niedrig] web/app/src/locales/de.json:2822 – Der neue Punkt ist der längste der Liste (bei 360 px sieben Zeilen), der Dialog füllt dort fast die ganze Höhe. Der Wortlaut entspricht der Spec und ist verständlich. → Keine Änderung nötig; bei weiteren Punkten den Schritt nicht weiter verlängern.

Urteil: OK
