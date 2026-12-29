# Mitglieder importieren

Mit dem Import übernimmst du eure Mitgliederliste aus Excel, LibreOffice oder einem anderen Programm. Du findest ihn unter **Verwaltung → Import**. Er legt alle Mitglieder auf einmal an oder, solange noch ein Fehler in der Datei ist, niemanden. Bis zum letzten Knopf ändert sich nichts.

## Datei vorbereiten {#datei}

Die erste Zeile muss die Überschriften enthalten, etwa Vorname, Nachname, Eintritt, E-Mail, Telefon, Straße, PLZ und Ort. Eigene Spalten für Straße, Postleitzahl und Ort sind wichtig: Steht alles in einer Zelle, teilt der Import es nicht auf. Hast du jemanden auf Antrag gelöscht, nimm die Person vorher aus der Datei.

Im Schritt **Spalten zuordnen** schlägt VereinOS für jedes Feld eine Spalte vor. Prüfe die Vorschläge; was du nicht zuordnest, bleibt draußen.

## Rückfragen {#rueckfragen}

Lässt deine Datei etwas offen, fragt der Assistent einmal für alle Zeilen:

- **Angaben einschalten:** E-Mail, Telefon oder Anschrift speichert VereinOS nur, wenn euer Verein sie eingeschaltet hat. Bei jeder steht, wofür sie da ist und wann sie gelöscht wird. Eingeschaltet wird erst, wenn du auf **Importieren** klickst. Das darf, wer das Recht **Verein einrichten** hat. Ohne sie geht der Import trotzdem.
- **Eintrittsdatum:** Fehlt es, wählst du ein Datum für alle ohne Datum.
- **Doppelte Zeilen:** Haben zwei Zeilen denselben Namen und dasselbe Datum, zeigt der Assistent, worin sie sich unterscheiden. Ist es dieselbe Person, lässt du eine Zeile weg. Sind es wirklich zwei Personen, wähle **Sind verschiedene Personen, beide übernehmen**: Beide werden angelegt und behalten ihr Datum. Stehen manche von ihnen schon in der Mitgliederliste und andere noch nicht, sieh in einem zweiten Browserfenster unter **Verwaltung → Personen** nach, wer fehlt. Lass die Zeilen aller weg, die noch fehlen. Bleiben mehrere Zeilen, wähle für sie wieder **Sind verschiedene Personen**. Leg die fehlenden Personen nach dem Import unter **Verwaltung → Personen** an, oder gleich, wenn sonst nichts zu importieren ist.
- **Fehlende Null:** Tabellenprogramme machen aus 01067 gern 1067. VereinOS ergänzt die Null bei deutschen Postleitzahlen und bei Telefonnummern, wenn du Ja sagst.

**Später** merkt sich die Zuordnung, aber weder die Datei noch deine Antworten.

## Vorschau {#vorschau}

Die Vorschau zeigt, wie viele Mitglieder neu sind und was du noch prüfen solltest. Achte besonders auf **Vielleicht schon im Verein**: Diese Namen stehen schon mit einem anderen Eintrittsdatum in der Mitgliederliste und wären nach dem Import doppelt da. Sind es viele, importiert VereinOS erst, wenn du mit einem Häkchen bestätigst, dass du sie wirklich neu anlegen willst. Wolltest du eigentlich vorhandene Mitglieder ändern, brich ab und nimm den Weg unter [Kontaktdaten nachtragen](#nachtragen). Fehler zeigt die Vorschau mit der Zeile deiner Datei. Behebe sie dort und wähle die Datei noch einmal.

## Kontaktdaten nachtragen {#nachtragen}

Wer schon in der Mitgliederliste steht, bekommt durch eine fremde Liste keine Kontaktdaten, damit nichts bei der falschen Person landet. So trägst du sie nach:

1. Exportiere die Mitgliederliste unter **Verwaltung → Export** mit der Auswahl **Zum Bearbeiten und erneuten Einlesen**, als XLSX oder CSV. Der Knopf **Zum Export** auf der Seite nach dem Import wählt das für dich aus.
2. Ergänze die Angaben in der Datei. Die Spalte „VereinOS-Kennung“ (in älteren Dateien „id“) lässt du, wie sie ist: An ihr erkennt VereinOS die Person.
3. Lies die Datei unter **Verwaltung → Import** wieder ein.

Leere Zellen ändern nichts; der Import löscht nie etwas. Die Export-Datei enthält Kontaktdaten: Bewahre sie sicher auf und lösche sie, wenn du fertig bist.

## Listen in ein Modul einlesen {#listen}

Manche Module nehmen eigene Listen an, etwa eure Hunde. Dann fragt **Verwaltung → Import** zuerst, was du einlesen willst. Dafür brauchst du das Recht für diese Liste. In der Tabelle stehen oben die Überschriften und darunter je Zeile ein Eintrag. **Vorlage herunterladen** gibt dir eine leere Tabelle mit den passenden Überschriften.

- **Mitglieder in der Tabelle** erkennt VereinOS an der Mitgliedsnummer oder am Namen. Vorname und Nachname dürfen in zwei Spalten stehen. Schreib den Namen genau wie in eurer Mitgliederliste.
- **Nummer nicht gefunden?** Excel lässt Nullen am Anfang weg und macht aus 0012 eine 12. Trage die Nummer als Text ein oder nimm den Namen. In der Vorlage bleiben die Nullen stehen.
- **Das geht hinaus** zeigt dir jede Spalte, die das Modul bekommt. Bis du dort auf den Knopf klickst, bekommt es nichts. Freie Texte gehen so hinaus, wie sie in der Tabelle stehen: Darin dürfen keine Angaben zu Einsätzen oder gesuchten Personen stehen.
- **Unklar, ob gespeichert?** Dann ist die Verbindung abgerissen. Warte eine Minute und klick auf **Neu prüfen**. Doppelt angelegt wird nichts.

Eingelesen wird alles oder nichts. Was schon da ist, ändert der Import nicht.

## Erlaubnis für Mitglieder {#erlaubnis}

Kommen in einer Liste Mitglieder vor, bekommt das Modul für jedes eine Kennung, aber weder Name noch Mitgliedsnummer aus dem Mitgliedsfeld. Das muss vorher jemand erlauben, der bei euch Module verwalten darf, einmal je Liste. Darfst du das selbst, klickst du im Assistenten auf **Lesen und erlauben**. Sonst bitte die Person darum; mit **Später** machst du danach weiter. Ändert ein Update die Liste, fragt VereinOS noch einmal. Zurücknehmen geht auf der [Seite des Moduls](/hilfe/module-faehigkeiten#einlesen).
