# UX-Review Runde 2
Gesehen: alle 15 Fotos in `.cache/browsercheck/20261201T095129Z/screenshots/finanzen/eingangskorb/mobile-hell/eingangskorb/` (01 leere Seite, 02 Knöpfe des Assistenten, 03/04 Stichtag, 05 Hinweis nach „Später“, 06 Quellenkarte mit Störung, 07/08 Liste, 09/10 Vorschlag oben/unten, 11 Doppelbuchung, 12 Ignorieren, 13 Ignorierte, 14 Übersicht, 15 Kassenbuch), `inbox.*` in de.json, alle vier Hilfeseiten (de und en, 51/48 Zeilen) gelesen. Foto 11 zeigt den Stand vor efab4e26: statt des Satzes steht nur „Text“. Im Code ist `inbox.duplicate.text` wieder der Satz („Es gibt Buchungen mit gleichem Betrag … Prüfe sie, bevor du buchst.“), also behoben; das Foto selbst wurde nicht neu gemacht.

## Prüfung der Runde-1-Befunde
1. Auffindbarkeit – behoben. Foto 14/15: Zeile mit Symbol, „Im Eingangskorb wartet etwas auf dich: 10 Vorschläge.“ und Knopf „Zum Eingangskorb“, oben auf Übersicht und Kassenbuch, gut sichtbar. Wortlaut verständlich; bei beidem „… 3 Vorschläge und 1 offener Konflikt“ (Text `notice.*`, Singular/Plural vorhanden). Hilfe nennt die Zeile.
2. Später / Jetzt nicht – behoben. Foto 02/04: Erklärsatz unter den Knöpfen; Foto 05: Karte „Du hast angefangen, Spenden anzuschließen.“ mit „Weitermachen“. Unterscheidbar und erklärt (Hilfe de/en ebenso). Der Erklärsatz steht unter dem Knopf, am Handy erst nach Scrollen (Foto 01 zeigt ihn nicht), aber vorhanden.
3. Quellenkarte – behoben. Foto 06: „Die Quelle ist nicht erreichbar. Gestört seit 01.12.2026, 10:52, bisher 2 Abholungen ohne Erfolg.“ plus „Hole später erneut ab. Hält die Störung an, sag der Administration Bescheid: Sie prüft, ob das Modul läuft.“ Wer/was ist klar; kein „Kern“, keine „Versuche“.
4. Ignorieren – behoben. Foto 12: nichts vorgewählt, Knopf blass bis zur Wahl, je Grund ein Erklärsatz, „Ignorieren lässt sich derzeit nicht zurücknehmen. Der Vorschlag bleibt unter „Ignoriert“ sichtbar.“
5. Zweck und Jargon – behoben. Foto 01/05: Untertitel „Hier landen Zahlungen … nichts wird ohne dein Zutun gebucht.“ Leertext erklärt das tägliche Abholen. „Kern“ → „System“, „Fassung“ → „Stand“, „Konflikt“ wird auf der Seite erklärt, „Vorschlag der Quelle“ erklärt (Foto 09: „Konto Bank, ideeller Bereich, Kategorie Spenden“). „System“ ist für Ehrenamtliche besser als „Kern“; verständlich genug (siehe niedrig a).
6. Stichtag – behoben. Foto 03/04: „Den Stichtag kannst du nach dem Anschließen derzeit nicht mehr ändern. Bist du unsicher, wähle ihn lieber früher: Einen Vorschlag zu viel ignorierst du, ein fehlender kommt nicht mehr.“ Folge und Rat stehen da; Prüfen-Schritt wiederholt es; Ort der älteren Einträge („Ignoriert · vor dem Stichtag“, Foto 13) ist erklärt.

Niedrige Punkte aus Runde 1: Doppelbuchung zeigt Beleg, Konto, Tag, Betrag, Text und Link (Foto 11) – behoben. Konfliktknöpfe mit Folgesatz (`keepHint`/`ignoreHint`) – behoben, am Foto nicht zu sehen. Storno-Satz konkret – behoben (siehe niedrig b). Hilfe ohne „Kern“/„Vertrag“ – behoben.

## Neue Befunde
Keine ab „mittel“.

Niedrig (fürs Backlog):
a. [niedrig] „Das System“ steht ohne Erklärung in `source.unreachable`, `coreDown`, `error.core_unavailable`; kleine Vereine haben vielleicht kein klares Bild davon → einmal in der Hilfe „System = die Vereinsplattform, auf der die Kasse läuft“ ergänzen.
b. [niedrig] Storno-Rat „im Kassenbuch stornieren, dann mit ‚ändert nichts‘ ignorieren“ ist fachlich richtig (Kassenbestand ändert sich durch den Vorschlag nicht mehr, die Buchung ist ja storniert), aber „ändert nichts“ wirkt auf den ersten Blick knapp, und „schon von Hand gebucht“ passt ähnlich gut → im Ignorieren-Dialog beim Storno-Vorschlag den Grund hervorheben oder dessen Hinweis um „(z. B. bei Storno)“ erweitern. Kein Fehlrat.
c. [niedrig] Foto 11 ist veraltet (Satz fehlt am Bild); beim nächsten Browsercheck-Lauf neu ablegen.
d. [niedrig] Foto 05: Überschrift „Noch keine Quelle angeschlossen“ über „Du hast angefangen …“ ist etwas widersprüchlich → Titel „Anschließen angefangen“, wenn ein Entwurf da ist.
e. [niedrig] Foto 01: Erklärsatz zu „Später/Jetzt nicht“ erst nach Scrollen sichtbar; bei Bedarf unter die Knöpfe-Zeile rücken, was er schon tut, oder kürzen.
f. [niedrig] Foto 14: „Hilfe“ in der Übersicht und Quellenkarten-Symbole uneinheitlich (Text vs. nur Symbol) – nur Optik.
g. [niedrig] Zähler am Menüeintrag „Eingangskorb“ (vom Build schon als offen genannt).
h. [niedrig] Englische Hilfe gleichwertig und gut lesbar; „Fees“ und „Donations“ für Beiträge/Spenden prüfen gegen die Modulnamen in der en-Oberfläche.

Urteil: OK
