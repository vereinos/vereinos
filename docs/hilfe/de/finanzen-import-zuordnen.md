# Import: zuordnen

Im Assistenten [Altbestand aus Excel übernehmen](/hilfe/finanzen-import) sagst du der Kasse, wie sie dein Excel-Kassenbuch lesen soll. Jede Änderung zeigt nach einem Moment eine neue Vorschau. Gebucht wird dabei nichts.

## Spalten {#spalten}

Gib die Nummer der Zeile mit den Spaltenköpfen an. Steht über der Tabelle ein Titel, ist es meist Zeile 2. Dann wählst du je Feld eine Spalte. Gängige Köpfe wie Datum, Text, Betrag, Einnahme, Ausgabe, Konto, Kategorie und Beleg sind vorgeschlagen.

- **Pflicht** sind Datum, Text und der Betrag.
- **Ein Betrag mit Vorzeichen:** Ausgaben stehen mit Minus, etwa -240,00.
- **Einnahme und Ausgabe getrennt:** zwei Spalten, beide ohne Minus.
- **Dezimalzeichen:** Komma (1.234,56) oder Punkt (1,234.56), wie in deiner Datei.
- **Beleg** ist freiwillig. Die alte Nummer kommt in den Buchungstext, etwa „Hallenmiete (Beleg alt 2025-002)“.

## Konten {#konten}

Ohne Spalte für das Konto gehen alle Zeilen auf ein Konto, das du wählst. Mit Spalte zeigt der Assistent jeden Wert dieser Spalte mit der Zahl seiner Zeilen, zum Beispiel „Bank“ und „Kasse“. Wähle für jeden Wert ein aktives Konto der Kasse.

## Kategorien {#kategorien}

Für jede alte Kategorie wählst du ein Ziel:

- **Eine Kategorie der Kasse.** Den Bereich übernimmt die Kasse aus der Kategorie, du kannst ihn ändern. Eine Kostenstelle ist freiwillig.
- **Umbuchung zwischen zwei Konten,** etwa für eine Bareinzahlung auf die Bank.
- **Überspringen:** Die Zeilen werden nicht gebucht.

Eine Kategorie passt nur zu Einnahmen oder nur zu Ausgaben, wenn sie so angelegt ist. Steht etwa eine Rücklastschrift als Minus unter „Mitgliedsbeiträge“, meldet die Vorschau einen Fehler. Löse ihn mit einem Textmuster oder einer markierten Zeile.

## Textmuster {#textmuster}

Ein Textmuster sagt: „Text enthält … → Ziel“. Groß- und Kleinschreibung zählt nicht. Es gilt vor der Kategorie. Es gibt höchstens 100 Muster mit je 60 Zeichen. Der erste Treffer gilt; mit **nach oben** und **nach unten** änderst du die Reihenfolge.

## Markierte Zeilen {#markieren}

In der Vorschau markierst du einzelne Zeilen und wählst **Ziel für markierte Zeilen**. Das gilt vor Textmustern und Kategorien. So überspringst du etwa die Summenzeile am Ende. Über **Zuordnung aufheben** nimmst du es zurück.

Wählst du später eine andere Datei, entfallen diese Ziele, denn die Zeilennummern passen dann nicht mehr.

## Umbuchungen {#umbuchungen}

Eine Umbuchung steht im Excel meist zweimal: als Ausgabe auf einem Konto und als Einnahme auf dem anderen, am selben Tag mit demselben Betrag. Die Kasse sucht diese Paare selbst und bucht eine Umbuchung daraus.

Steht nur eine Hälfte in der Datei, wähle beim Ziel ein Gegenkonto. Passen mehrere Konten, meldet die Vorschau „nicht eindeutig“. Auch dann hilft das Gegenkonto.

## Häufige Fehler {#fehler}

Die Vorschau nennt jeden Fehler mit Zeile und Feld, etwa „Zeile 27 · Ziel: …“. Mit **Nur Zeilen mit Fehlern zeigen** siehst du nur diese. Die Zeilennummer ist die Zeile in deinem Excel (die Zahl links am Rand): Schau dort nach, was drinsteht, bevor du eine Zeile überspringst. Hat eine Zelle darüber einen Zeilenumbruch, steht sie in Excel etwas weiter oben.

- **Datum fehlt:** meist eine Summen- oder Notizzeile. Markiere sie und wähle **Überspringen**.
- **Datum nicht im gewählten Jahr:** Die Datei enthält ein anderes Jahr. Teile sie in Excel auf.
- **Betrag nicht lesbar:** Prüfe das Dezimalzeichen.
- **Kein Ziel:** Ordne die Kategorie zu, lege ein Textmuster an oder markiere die Zeile.
- **Kategorie nur für Einnahmen oder Ausgaben:** etwa eine Rücklastschrift unter „Mitgliedsbeiträge“. Gib der Zeile per Textmuster oder Markieren ein anderes Ziel.
- **Formel:** Speichere in Excel die Werte statt der Formeln.
- **Barkasse unter 0:** Prüfe Anfangsbestand und Reihenfolge der Kassenbuchungen.

Erst wenn keine Zeile mehr einen Fehler hat, geht es weiter zu den Endbeständen.
