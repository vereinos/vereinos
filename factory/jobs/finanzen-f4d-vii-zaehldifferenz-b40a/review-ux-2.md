# UX-Review Runde 2

Gesehen: Diff von b7aa19b1 (Oberfläche, de/en-Texte, Hilfe de/en als Diff, Benachrichtigung), Fotos 01, 02, 05, 06 (mobile-hell, 360 px). Die Hilfedateien habe ich nur als Diff gelesen, nicht komplett.

Fotos: 01 Zählseite: Satz „Die Zählung wird erst gespeichert, wenn eine zweite Person bestätigt.“, darunter Hinweis mit „lässt sich nicht schließen“, darunter der Knopf „Zählung beantragen“, alles ohne Scrollen sichtbar. 02 Wartemeldung: fünf kurze Absätze, Knopf „Zu den Freigaben“ im Bild. 05 Dialog Anfang: Stückelung liegt schon sichtbar, der rote Knopf ist unten abgeschnitten. 06 Dialog Ende: Knopf „Differenz buchen“ sichtbar, Hilfelink „Hilfe zur Zählung“ beschriftet.

## Behoben aus Runde 1
1. Widerspruch auf der Zählseite: behoben. Bei Vier-Augen mit Differenz steht der Antrags-Satz („… wird erst gebucht/gespeichert, wenn eine zweite Person bestätigt“), ohne Vier-Augen bleibt der alte Text.
2. Wartemeldung: behoben. Frist mit Datum und Uhrzeit, nächster Schritt, „Buche bis dahin nichts … und zähle sie nicht neu“, Grund für den fehlenden Druckknopf.
3. Folge im Hinweis: behoben („lässt sich nicht schließen“, auch auf der Seite davor und in der Meldung).
Niedrige Punkte 4 bis 14: umgesetzt (doppelter Satz weg, Stückelung nach der Differenz, Nachbuchung im Dialog und in der Hilfe erklärt, Hilfe-Satz zu „seit dem Antrag gebucht oder neu gezählt“, Verweis in `finanzen-zaehlen#bericht`, kürzere Benachrichtigung, „Umbuchung auf eine Theke“ frei).

## Zu deinen Fragen
- Benachrichtigungssatz: verständlich und ehrlich. Er sagt, wer eine Nachricht bekommt, und sagt der Kassiererin, was sie sonst tut. „Rolle für Benachrichtigungen“ ist ein Einstellungsbegriff, den ein Vorstand aber so in den Einstellungen findet; vertretbar. Die Fassung „Es geht keine Nachricht hinaus“ ist klar.
- Länge am Handy: Die Meldung hat etwa 20 Zeilen und passt samt Knopf auf einen 360-px-Bildschirm (Foto 02). Die Absätze sind kurz und getrennt, das lässt sich auch am Festabend lesen. Kein Befund.

## Befunde
Keine neuen Befunde ab „mittel“. Niedrig, fürs Backlog:
1. [niedrig] Wartemeldung (Foto 02) – „Buche bis dahin nichts …“ steht nach dem Benachrichtigungsabsatz, „bis dahin“ bezieht sich dort unklar. → „Buche bis zur Bestätigung nichts …“. Der wichtigste Handlungssatz könnte direkt nach der Frist stehen, die Benachrichtigung danach.
2. [niedrig] Wartemeldung – Der letzte Absatz wiederholt „nicht gezählt, nicht schließen“ aus dem Hinweis davor. Er darf bleiben, weil er den fehlenden Druck erklärt; er könnte auf „Darum gibt es hier nichts zu drucken: Beleg und Zählprotokoll entstehen erst mit der Bestätigung.“ gekürzt werden.
3. [niedrig] Wartemeldung – „Sie hat 7 Tage Zeit, bis …“: „Sie“ steht nach „zweite Person“, wird aber leicht auf die Kassiererin bezogen. → „Die zweite Person hat 7 Tage Zeit, bis …“.
4. [niedrig] Dialog (Fotos 05/06) – Der Einleitungstext ist mit der Nachbuchung-Erklärung etwa zehn Zeilen lang; die Stückelung liegt aber noch im ersten Bild. Wer erst nach Tagen bestätigt, braucht den Nachbuchungs-Satz, alle anderen nicht. → Satz nur zeigen, wenn die Zählung länger als einen Tag zurückliegt.
5. [niedrig] Dialog – „Läuft ab“ bricht so um, dass „Tage“ allein in der Zeile steht (Foto 06). → „noch 7 Tage“ zusammenhalten (nowrap) oder in die nächste Zeile.
6. [niedrig] Dialog – Der Knopf „Differenz buchen“ liegt am Rand und ist im ersten Bild abgeschnitten (nur Scrollstand, kein Fehler). Rot bleibt laut Orchestrator einheitlich, kein Befund.
7. [niedrig] Englisch – `differenceHintIn/Out` nutzen gerade Anführungszeichen "cash difference", die übrigen Texte typografische („ “).
8. [niedrig] Hilfe – Hilfe de/en nur als Diff gelesen; die geänderten Absätze sind gleich aufgebaut und gleich lang in beiden Sprachen. Die Zeilenzahlen (35/57/60) habe ich nicht neu geprüft.

Urteil: OK
