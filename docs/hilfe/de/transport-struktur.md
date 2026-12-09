# Vereinsstruktur transportieren

Ein [Transport](/hilfe/transport) kann neben Modulen und Funktionen auch die **Vereinsstruktur** der Test-Installation mitnehmen: [Gruppen](/hilfe/gruppen), ihre Regeln und welche Funktion mit welcher Gruppe verbunden ist, auf Wunsch auch [Abteilungen](/hilfe/abteilungen) und Beitragsarten. Dafür brauchst du zusätzlich „Gruppen ansehen“ und je nach Schritt „Gruppen verwalten“ oder „Abteilungen verwalten“.

## Abteilungen mitnehmen {#abteilungen}

Im Schritt **Plan ansehen** steht der Schalter **Abteilungen und Beitragsarten mitnehmen**. Er ist aus, denn viele Vereine pflegen Abteilungen direkt in der Produktion. Schaltest du ihn um, plant VereinOS sofort neu. Ohne ihn nennt eine Regel nur Abteilungen, die es hier schon gibt; fehlt eine, steht das unter „Hinweise“.

## Die Schritte {#schritte}

Der Abschnitt **Vereinsstruktur** zeigt die Schritte in der Reihenfolge, in der VereinOS sie anwendet:
- neue Abteilungen und Beitragsarten, neue Namen für bestehende,
- neue Gruppen (von Hand oder nach Regel) und geänderte Namen oder Regeln,
- Funktionen, die mit einer Gruppe verbunden werden.

Namen kommen aus der Datei; unsichtbare Steuerzeichen zeigt die Seite als `\uXXXX`. Alle Schritte gelten zusammen mit den Funktionen auf einmal oder gar nicht.

## Hinweise {#hinweise}

Was ein Transport nicht ändert, steht unter **Hinweise**, je mit einem Vorschlag:
- Eine Abteilung liegt in der Datei an anderer Stelle: Verschieben geht nur von Hand.
- Eine Gruppe ist hier von Hand, in der Datei nach Regel (oder umgekehrt): Die Art wechselt nie.
- Einer Regel fehlt eine Abteilung oder Beitragsart: Schalter einschalten oder hier anlegen.
- Eine Funktion ist nur hier mit einer Gruppe verbunden: Ein Transport löst nie eine Verbindung.
- Die Administration und eingebaute Funktionen kommen nie über eine Gruppe.
- Eine Funktion der Verbindung gibt es weder hier noch in der Datei.

Lehnt diese Installation einen Schritt ab (Name schon vergeben, Schritt nicht erlaubt, zu viele Schritte im Web-Terminal), steht das mit Zeit in der [Fehlerliste](/hilfe/system#fehlerliste) unter **Verwaltung → System**. Einen Zugang zum Server brauchst du dafür nicht.

## Reichweite bestätigen {#reichweite}

Jeder Schritt, der Funktionen über eine Gruppe vergibt, hat ein Kästchen **Wirkt für N Personen – bestätigt**. Die Zahl rechnet VereinOS selbst aus: Personen mit aktivem Zugang, die die Funktion dadurch bekommen. Bekommt die Funktion ein sensibles Recht wie „Funktionen verwalten“, steht eine Warnung dabei. **Transport starten** geht erst, wenn alle Kästchen gesetzt sind.

Ändert sich die Zahl, bevor du startest, etwa weil jemand eintritt, zeigt die Seite den neuen Plan mit leeren Kästchen: Es hat sich nichts geändert, du bestätigst noch einmal.

Im Web-Terminal (**Verwaltung → Terminal**) startet `vos stand apply` denselben Transport (`--with-departments` für Abteilungen). Bestätigt wird im Browser daneben, mit denselben Kästchen.

## Was nie transportiert wird {#nie}

Mitglieder, Zugänge, wer in einer Gruppe von Hand steht und wer welche Funktion direkt hat, bleiben immer in der Produktion. Ein Transport löscht nichts: keine Abteilung, keine Gruppe, keine Verbindung.
