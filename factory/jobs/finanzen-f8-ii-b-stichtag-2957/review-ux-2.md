# UX-Review Runde 2
## Befunde
Die drei mittleren Befunde aus Runde 1 sind behoben. Neue Befunde ab „mittel“ gibt es nicht.

Zu den Punkten aus Runde 1:
1. Behoben. Foto 16: Der Hinweis steht im Buchen-Formular direkt über „Buchen“ und ist ein ruhiger Info-Kasten. Text: „Nach der ersten Buchung aus dieser Quelle lässt sich ihr Stichtag nicht mehr ändern – auch nicht nach einem Storno.“ Darunter der Link „Stichtag prüfen oder ändern“. Er erscheint nur bei `cutoff_fixed: false`, hat keine Rückfrage und sperrt „Buchen“ nicht. Der Test deckt das ab. Dass „Verknüpfen“ keinen Knopf hat, ist hier akzeptabel: Wo es keine Oberfläche gibt, braucht es keinen Hinweis. Der Hinweis gehört dazu, sobald der Knopf kommt (siehe Liste).
2. Behoben. Der Storno-Satz steht auf der Quellenkarte (Foto 22), im Hinweis „vor dem Stichtag“ (Foto 26), im Assistenten (`wizard.cutoff.fixed`, `check.intro`) und in der Hilfe. Die Texte sind verständlich. Foto 26: Die Hilfe steht jetzt als eigene Zeile unter dem Text und engt ihn nicht mehr ein.
3. Behoben. Die Rückfragen (Fotos 08 und 13) sagen: „einmal am Tag von selbst, mit „Jetzt abholen“ sofort.“ Die Ergebnismeldung (Fotos 09 und 14) wiederholt das und hat den Knopf „Jetzt abholen“, der nur diese Quelle abholt. Die Listen danach stimmen: Foto 10 zeigt beide Einträge unter „Ignoriert · vor dem Stichtag“, Foto 15 beide unter „Offen“.

Niedrige Punkte (Stand: erledigt):
- Satz zu „früher/später“ im Dialog (Foto 08/13 und `cutoff.effect`): ist da. Auf Foto 08 und 13 steht im Dialog allerdings nur die Zahlenzeile, der Satz zu früher/später fehlt in diesem Ausschnitt. Er steht in `cutoff.effect` und ist laut Build und Test im Dialog. Bitte im Browsercheck prüfen (siehe Liste).
- `not_reopenable` nennt jetzt die möglichen Gründe: ok.
- „Dieser Vorschlag ist ignoriert.“ statt „schon entschieden“: ok laut Code und Test.
- Hilfe `#stichtag`, de und en gelesen: Beide sind gut lesbar, kurz, in Absätzen und ohne Fachjargon. Reihenfolge: Zweck, Vorschlagswert, wann änderbar, wie ändern, Folgen, wann neu gelesen wird. Die Aufzählung „Später/Früher“ ist klar. Die englische Fassung ist natürlich genug. Nur „booked by hand already“ klingt etwas hölzern.

Fotos angesehen (mobile-hell): 08 Rückfrage später (Zahlen, Satz zum Abholen, Abbrechen und Primärknopf sauber). 09 Ergebnis später mit Knopf. 10 Liste Ignoriert. 13 Rückfrage früher. 14 Ergebnis früher mit Knopf. 15 Liste Offen. 16 Hinweis vor der ersten Buchung. 22 Karte mit festem Stichtag samt Storno-Satz. 26 Hinweis „vor dem Stichtag“ mit Hilfe-Zeile.

## Liste fürs Backlog (niedrig)
1. [niedrig] Foto 26 – Der Hilfe-Link heißt „Hilfe zum Stichtag ändern“, die Hilfe-Überschrift heißt jetzt „Stichtag“ → Label `inbox.cutoff.help` auf „Hilfe zum Stichtag“ ändern.
2. [niedrig] Fotos 08 und 13 – Im Dialog ist der Satz zu „später/früher“ (`cutoff.effect`) im Ausschnitt nicht zu sehen → im Browsercheck prüfen, dass er im Dialog erscheint, sonst nachziehen.
3. [niedrig] Rückfrage und Ergebnismeldung – Die Dauer des Abholens („bis zu etwa 30 Sekunden“) fehlt, nur in der Hilfe → bei Gelegenheit als Halbsatz ergänzen oder den Knopf beim Lauf einen Ladezustand zeigen lassen (prüfen, ob schon vorhanden).
4. [niedrig] Sobald „Verknüpfen“ einen Knopf in der Oberfläche bekommt → denselben Hinweis vor der ersten Verknüpfung zeigen (`book.firstBooking`-Logik).
5. [niedrig] Hilfe en – „booked by hand already“ → „already booked by hand“ ist im Dialog/Filter einheitlich zu halten (Begriffsprüfung gegen `inbox.ignore.*`).

Urteil: OK
