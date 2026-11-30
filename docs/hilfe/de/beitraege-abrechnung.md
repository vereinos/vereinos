# Beiträge: Abrechnung je Abteilung

Die Abrechnung zeigt für einen Beitragszeitraum je Abteilung und Beitragsart, was die Mitglieder zahlen sollen (Soll), was davon bezahlt ist (Ist) und was noch fehlt (Offen). Sie enthält nur Summen und Anzahlen, keine Namen. Ansehen darf sie, wer Beiträge ansehen darf. Sollliste und Zahlungen erklärt die Seite [Beiträge](/hilfe/beitraege).

## Abrechnung öffnen {#abrechnung}

Der Knopf **Abrechnung je Abteilung** steht auf der **Sollliste** und auf der Seite **Kassenprüfung** (im Menü **Einzug**, dort der Knopf **Kassenprüfung**). Auf einem breiten Bildschirm steht jede Abteilung als Tabelle mit einer Zeile je Beitragsart und einer Summenzeile, sonst und am Handy als Karte; die Karte lässt Beträge von 0,00 € weg, nur Soll, Ist und Offen stehen immer da. Darunter steht die **Gesamtsumme** aller Abteilungen.

**CSV herunterladen** gibt dieselben Zahlen als Datei für die Buchhaltung (auf Deutsch mit Semikolon und Komma, auf Englisch mit Komma und Punkt). **Drucken** öffnet eine Druckseite mit dem Namen des Vereins, dem Zeitraum und dem Tag des Stands; erlaube dafür Pop-ups für die Seite. Die Sprache von Datei und Ausdruck wählst du darüber.

## Zeitraum {#zeitraum}

Du wählst ein Jahr, ein Halbjahr, ein Quartal oder einen Monat, vorgegeben ist das laufende Jahr. Gezählt werden die Sollposten dieses Zeitraums und aller kürzeren Zeiträume darin: Das Jahr 2027 enthält also auch Quartals- und Monatsbeiträge von 2027.

Das Ist enthält **alle bis heute erfassten Zahlungen** auf diese Posten, auch spätere. So passt die Abrechnung immer zur Sollliste mit „Offene Posten“. Wann Geld auf dem Konto einging, zeigt das Kassenbuch der Finanzen.

**Rücklastschriftgebühren** gehören zum ganzen Jahr. Sie stehen deshalb nur in der Abrechnung eines Jahres, als eigene Zeile „Rücklastschriftgebühren“ in der Abteilung des Postens.

## Was die Spalten bedeuten {#spalten}

- **Mitglieder:** wie viele verschiedene Mitglieder Posten haben. Wer in zwei Abteilungen ist, zählt in beiden mit, in der Gesamtsumme aber nur einmal.
- **Soll:** die Beiträge nach Storno und Korrektur.
- **Eingänge:** Lastschriften, Überweisungen, Barzahlungen und andere Zahlungen.
- **Rücklastschriften:** zurückgebuchte Lastschriften, in Klammern ihre Anzahl.
- **Erstattungen:** zurückgezahltes Guthaben.
- **Verrechnungen:** Guthaben, das auf einen anderen Posten verschoben wurde. Zwischen zwei Abteilungen steht es in der einen als Minus, in der anderen als Plus.
- **Ist:** Eingänge minus Rücklastschriften minus Erstattungen plus Verrechnungen.
- **Offen** und **Guthaben:** je Posten, was noch fehlt oder zu viel gezahlt wurde. Es gilt immer: Soll − Ist = Offen − Guthaben.

Jeder Betrag zählt in genau einer Abteilung, der seines Postens. Gibt es eine Abteilung in der Vereinsverwaltung nicht mehr, heißt sie „Unbekannte Abteilung“ mit dem Anfang ihrer Kennung; ihre Beträge bleiben in der Summe.

## Vor der Weitergabe {#weitergabe}

Prüfe vor der Weitergabe die Spalte **Mitglieder**: Steht bei einer Abteilung oder in einer Zeile 1 oder 2, lassen die Summen auf einzelne Personen schließen, etwa wer noch nicht bezahlt hat. Seite und Ausdruck markieren solche Abteilungen und Zeilen mit „Wenige Mitglieder“. Gib Datei oder Ausdruck nur an Personen weiter, die die Zahlen brauchen, etwa die Abteilungsleitung oder die Kassenprüfung, und fasse kleine Abteilungen bei Bedarf zusammen. Die Abrechnung speichert nichts Neues und wird nicht protokolliert.

## Vereinskasse {#vereinskasse}

Ist die Vereinskasse (Finanzen) angeschlossen, findet die Kassenwartin dort im **Eingangskorb** Buchungsvorschläge aus den Beiträgen, so wie sie auf dem Kontoauszug stehen. Im Modul Beiträge ist dafür nichts einzustellen; die Quelle „Beiträge“ und den Stichtag wählt sie in der Kasse.

- **Beitragseinzug:** ein Vorschlag je gebuchtem Lauf mit dem Sammelbetrag und der Zahl der Lastschriften, etwa „Beitragseinzug vom 15.03.2027, 182 Lastschriften“. Er entsteht, wenn du den Lauf als gebucht markierst.
- **Rücklastschrift:** je zurückgebuchtem Posten ein Vorschlag als Ausgabe, und mit eingetragener Bankgebühr ein zweiter für die Gebühr. Gebühren, die du in Beiträgen nicht einträgst (etwa bei `MD01` oder wenn der Verein sie nicht weiterberechnet), buchst du in der Kasse vom Kontoauszug. Storno oder Korrektur des Gebührenpostens ändern nur, was das Mitglied schuldet, nicht den Vorschlag.
- **Zahlungen und Erstattungen:** Überweisungen, Barzahlungen und sonstige Zahlungen je Tag und Zahlweg als Summe, Ersatz von Rücklastschriftgebühren getrennt, Erstattungen je Tag. Kommt eine Zahlung dazu, ersetzt ein neuer Stand der Summe den alten. Verrechnungen bewegen kein Geld und erscheinen nicht.

Abteilungen, Beitragsarten und Zeiträume gehen nicht in die Kasse; die Aufteilung zeigt die [Abrechnung](#abrechnung). Namen, IBAN und Rückgabegründe bleiben ebenfalls hier. Die Vorschläge sind trotzdem personenbezogene Daten: Eine Rücklastschrift trägt die End-to-End-Kennung, mit der der Kontoauszug zur Person führt; aus aufeinanderfolgenden Ständen einer Tagessumme lässt sich jede einzeln erfasste Zahlung ablesen; ein Lauf mit wenigen Lastschriften, etwa ein Wiedereinzug, zeigt Einzelbeträge. Wer die Kasse sehen darf, sieht also auch das.
