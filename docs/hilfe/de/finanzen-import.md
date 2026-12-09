# Altbestand aus Excel übernehmen

Hast du das Kassenbuch bisher in Excel geführt, übernimmst du ein Jahr daraus in die Kasse, ohne jede Zeile abzutippen. Den Assistenten findest du im **Kassenbuch** unter **Altbestand aus Excel übernehmen**. Er führt dich in sieben Schritten von der Datei bis zur Übernahme. Gebucht wird erst ganz am Ende, alles oder nichts.

## Wer darf importieren {#rechte}

Du brauchst die Rechte **Kassenbuch, Konten und Auswertungen ansehen** und **Buchen**. Eine Teilkasse reicht nicht, auch nicht zusammen mit dem Leserecht: Der Import bucht auf alle Konten der Kasse. Die Rechte vergibt, wer im Verein Funktionen verwalten darf.

Das Jahr muss offen sein, und jedes Konto der Datei braucht einen Anfangsbestand für dieses Jahr. Den trägst du unter **Einrichten** → **Konten** ein.

## In Excel vorbereiten {#vorbereiten}

1. Öffne dein Kassenbuch in Excel und wähle das Blatt mit dem Jahr.
2. **Datei** → **Speichern unter** → **CSV (Trennzeichen-getrennt)**. Excel speichert dabei nur das aktive Blatt.
3. Speichere Werte, keine Formeln. Eine Zelle, die mit `=` beginnt, nimmt die Kasse nicht an.

Die Datei darf höchstens 1 MB groß sein. Sie bleibt nur auf der Seite des Assistenten und wird nirgends gespeichert. Summen- und Notizzeilen darfst du stehen lassen: Du überspringst sie in der Vorschau.

## Ablauf {#ablauf}

1. **Datei:** Jahr wählen und die CSV-Datei. Darunter stehen frühere Importe des Jahres.
2. **Spalten:** Welche Spalte enthält Datum, Text und Betrag? Gängige Köpfe sind vorgeschlagen.
3. **Konten:** Auf welches Konto der Kasse gehören die Zeilen?
4. **Kategorien und Textmuster:** Wohin gehört jede Zeile?
5. **Vorschau:** Was gebucht würde und welche Zeilen Fehler haben.
6. **Endbestände:** Der Endbestand laut Excel muss genau passen.
7. **Übernehmen:** Zusammenfassung, Hinweis und der Knopf zum Buchen.

Wie du Spalten, Konten und Kategorien zuordnest, steht unter [Zuordnen](/hilfe/finanzen-import-zuordnen).

**Später** merkt sich deine Zuordnung, solange der Browser-Tab offen ist. Die Datei behält der Browser nicht: Wählst du sie wieder, geht es beim gemerkten Schritt weiter. Wählst du eine andere Datei, entfallen nur die Ziele einzeln markierter Zeilen. **Jetzt nicht** verwirft die Zuordnung.

Läuft gerade ein anderer Import, wartet die Vorschau ein paar Sekunden und versucht es neu; nach dem dritten Versuch tippst du selbst auf **Erneut versuchen**. Beim Übernehmen versucht es der Assistent nie von selbst: Nichts ist gebucht, nach der Wartezeit tippst du auf **Erneut versuchen**.

## Endbestand {#endbestand}

Für jedes Konto der Datei trägst du den Endbestand aus deinem Excel ein. Die Kasse rechnet: Anfangsbestand, schon gebuchte Buchungen des Jahres, Einnahmen und Ausgaben des Imports, ergibt den Bestand danach. Stimmt er nicht auf den Cent, wird nichts gebucht, und die Differenz steht beim Konto.

Gemeint ist der Bestand in deinem Excel nach der letzten Zeile der Datei. Die Kasse zählt aber alle Buchungen des Jahres mit, die schon in ihr stehen (unter „Schon gebucht“). Fehlen davon welche in deinem Excel, etwa weil sie nach dem Umstieg direkt gebucht wurden oder über den Eingangskorb kamen, rechne sie dazu: Einnahmen plus, Ausgaben minus. Stehen sie auch im Excel, überspringe diese Zeilen in der Vorschau, sonst zählen sie doppelt.

Beispiel: Dein Excel endet bei 1.000,00 €. In der Kasse sind schon eine Einnahme über 50,00 € und eine Ausgabe über 20,00 € gebucht, die nicht im Excel stehen. Dann trägst du 1.030,00 € ein.

Überspringst du eine Zeile, die in deinem Excel-Endbestand steckt und noch nicht gebucht ist, nimm ihren Betrag heraus: Einnahme abziehen, Ausgabe dazurechnen.

Die Differenz sagt, ob die Kasse auf mehr oder weniger käme. Prüf dann: Stimmt der Anfangsbestand mit dem Excel überein? Hast du schon Gebuchtes, das nicht im Excel steht, dazugerechnet? Wurden Zeilen übersprungen, die zählen? Sind Einnahme und Ausgabe vertauscht?

Kommt ein Konto nur als Gegenkonto einer Umbuchung vor, ist der Endbestand freiwillig. Trägst du ihn ein, prüft die Kasse auch dieses Konto.

## Abschrift und Aufbewahrung {#aufbewahren}

Der Import ist eine Abschrift. Dein Excel-Kassenbuch bleibt für dieses Jahr die Grundaufzeichnung, also das maßgebliche Original. Bewahre die Datei unverändert mit den Papierbelegen 10 Jahre auf; die Kassenprüfung des Jahres prüft am Original.

Der Hinweis im letzten Schritt ist vorläufig und keine Rechtsberatung. Kläre im Zweifel mit deiner Steuerberatung, was für deinen Verein gilt.

Dieselbe Datei lässt sich in ein Jahr nur einmal übernehmen. Die Vorschau sagt vorher, wann sie schon übernommen wurde.

## Korrigieren {#korrigieren}

Übernommene Buchungen sind Buchungen wie alle anderen: mit Belegnummer, im Kassenbuch und nicht änderbar. Ist eine falsch, stornierst du sie im Kassenbuch und buchst sie neu ([Storno](/hilfe/finanzen#storno)). Den ganzen Import auf einmal zurücknehmen geht nicht.
