# Beiträge

Mit dem Modul Beiträge führt die Kasse die Mitgliedsbeiträge des Vereins: welche Beiträge gelten, wer eine Ermäßigung hat, wer für wen zahlt und was jedes Mitglied je Zeitraum schuldet. Ansehen darf, wer das Recht **Beiträge und Auswertungen ansehen** hat; ändern und die Sollstellung anlegen nur mit **Beitragssätze, Ermäßigungen und Zahler pflegen**. Die Beiträge brauchen Netz.

## Sollstellung {#sollstellung}

Die **Sollliste** zeigt je Mitglied, Beitragsart und Zeitraum, was es schuldet (**Soll**), was gezahlt ist (**Ist**) und den **Saldo**. Wähle oben den Zeitraum (Jahr, Halbjahr, Quartal oder Monat) und, wenn du willst, Abteilung, Beitragsart und Stand. Ein Jahr zeigt auch die Quartale und Monate darin. Mit **Mehr laden** kommen weitere Zeilen. Wen der Verein gelöscht hat, steht als „gelöschtes Mitglied“ da.

Mit **Sollstellung** legst du die Beiträge eines Zeitraums an, in zwei Schritten:

1. Zeitraum wählen und **Vorschau anzeigen**. Die Vorschau nennt die Zahl der Posten, die Summe, die Summen je Abteilung und Hinweise mit Namen: Beitragsart ohne Satz, Mitglied ohne Zahler, Nachweis zur Ermäßigung fehlt oder ist älter als 12 Monate, gelöschtes Mitglied übersprungen.
2. **Anlegen …** fragt noch einmal nach („Sollstellung für 2027 anlegen: 412 Posten, 24.680,00 €“). Erst **Anlegen** im Dialog legt die Posten an.

Hat sich seit der Vorschau etwas geändert, etwa ein Satz oder eine Zugehörigkeit, legt das Modul nichts an und zeigt die neue Vorschau. Prüfe sie und bestätige noch einmal. Ein zweiter Lauf für denselben Zeitraum legt nur an, was noch fehlt; ein neuer Satz ändert schon angelegte Posten nicht. Angelegte Posten lassen sich nicht löschen, nur stornieren.

## Beitragssätze {#saetze}

Unter **Sätze** stehen die Beitragsarten des Vereins nach Abteilungen, je Art der Satz von heute und der Verlauf. Die Beitragsarten selbst legt der Verein bei den Abteilungen an. Mit **Satz anlegen** gibst du an:

- **Betrag in Euro** für den ganzen Zeitraum, mit Komma, höchstens auf den Cent (12,50),
- **Rhythmus**: jährlich, halbjährlich, vierteljährlich oder monatlich,
- **Gilt ab**: der Monat, ab dessen Erstem der Satz gilt,
- **Fällig nach Tagen**: wie viele Tage nach Beginn des Zeitraums der Beitrag fällig ist.

Je Beitragsart gibt es ab einem Monat nur einen Satz. Eine Erhöhung legst du als neuen Satz ab dem Monat an, ab dem sie gilt; der alte bleibt im Verlauf.

## Ermäßigungen {#ermaessigungen}

Unter **Ermäßigungen** legst du die Arten an, etwa „Schüler 50 %“ oder „Familienrabatt 10,00 €“, mit oder ohne **Nachweis nötig**. Eine Art, die ein Mitglied hat, lässt sich erst löschen, wenn du die Zuordnungen entfernt hast. „Nachweis nötig“ lässt sich nicht abschalten, solange bei einem Mitglied ein Prüfdatum dazu steht.

Mit **Ermäßigung zuordnen** suchst du das Mitglied nach Namen oder Nummer und gibst an, ab wann und bis wann die Ermäßigung gilt (leer: ohne Ende) und wann du den Nachweis geprüft hast. Den Nachweis selbst speichert das Modul nie. Ein Mitglied hat zur gleichen Zeit höchstens eine Ermäßigung; überschneiden sich zwei, sagt das der Dialog.

## Zahler {#zahler}

Unter **Zahler** steht für jedes Mitglied, wer seinen Beitrag zahlt und wie: per **Überweisung** oder **Lastschrift**. Mit **Ändern** wählst du „zahlt selbst“ oder ein anderes Mitglied, zum Beispiel ein Elternteil für die Kinder. Ketten gibt es nicht: Wer für andere zahlt, hat selbst keinen Zahler. **Eintrag entfernen** löscht die Zeile; die Vorschau der Sollstellung weist dann auf das Mitglied ohne Zahler hin.
