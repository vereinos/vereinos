# Kern aktualisieren

Braucht ein Transport einen neueren Kern, kommt der Kern zuerst. Diese Seite erklärt, wie das Kern-Update abläuft und was passiert, wenn es nicht klappt. Den Transport selbst beschreibt [Transport](/hilfe/transport).

## Ablauf {#ablauf}

Erst das neue Paket von VereinOS bringt die neuen Modul-Versionen mit. Darum kommt der Kern zuerst, und die Module transportierst du danach in einem zweiten Lauf. Der Abschnitt **Kern-Update** im Plan nennt „von → nach“ und die Quelle, von der der Server die signierten Pakete lädt. **Kern aktualisieren** fragt nach deinem Passkey (oder dem Code deiner Authenticator-App), wie beim Freigeben.

Danach arbeitet der Server allein: Er lädt die Pakete der neuen und der installierten Version, prüft ihre Signatur, legt ein Backup an, kopiert die Datenbank des Kerns, spielt das neue Paket ein und startet den Kern neu. Der Kern ist dabei einige Minuten nicht erreichbar. Die Seite zeigt **Kern startet neu …** und fragt weiter nach; erst nach 10 Minuten ohne Antwort meldet sie einen Fehler, fragt dann nur noch alle 30 Sekunden und bietet **Erneut prüfen** an. Du kannst die Seite schließen, das Update läuft weiter. Steht im Plan eine Warnung zum Backup, fehlt der Schlüssel für Backups ([Schlüssel anlegen](/hilfe/backup#schluessel)): Dann läuft das Update ohne Backup vorher, den Rückweg gibt es trotzdem.

Ist der neue Kern gesund, steht dort **Kern aktualisiert**. **Weiter zum Transport der Module** lädt die Seite neu, damit dein Browser die Oberfläche des neuen Kerns verwendet, und rechnet danach den Plan mit derselben Datei neu. Angemeldet bleibst du dabei. Kann diese Installation ihren Kern nicht selbst aktualisieren, etwa weil sie nicht aus dem Debian-Paket stammt, sagt das der Abschnitt. Dann spielt die Person, die den Server betreut, das Paket von Hand ein, siehe [Installationsanleitung](https://codeberg.org/oerm/vereinos/src/branch/main/docs/installation.md#update), und du wählst die Datei danach noch einmal.

## Wenn das Kern-Update nicht klappt {#rueckweg}

Startet der neue Kern nicht, meldet er sich nicht innerhalb von zwei Minuten oder startet er danach von selbst neu, kehrt der Server von selbst zur alten Version zurück, mit der Datenbank von vor dem Update. Die Seite zeigt dann eine Karte in Fehlerfarbe mit dem Grund. Bis jemand **Verstanden** wählt, steht sie auch auf der Startseite der Verwaltung. Lehnt der Server das Update schon vorher ab, etwa weil eine Signatur nicht passt oder Platz fehlt, hat sich nichts geändert; die Karte dazu ist nicht rot.
- **Protokoll:** **Protokoll anzeigen** klappt aus, was der Server dabei getan hat, **Protokoll herunterladen** speichert es als Datei für die Person, die den Server betreut. Es enthält nur Versionen, Schritte und die Ausgabe der Paketverwaltung, keine Namen.
- **Löschungen:** Was nach der Kopie der Datenbank geschah, ist mit dem Rückweg weg. Mitglieder und Zugänge, die seitdem gelöscht wurden, löscht VereinOS erneut; die Karte nennt die Zahl und führt zu **Verwaltung → Löschungen**. Dokumente, die seitdem gelöscht wurden, lösche bitte noch einmal von Hand.
- **Rückweg gescheitert:** Dann bleibt der Kern angehalten, und die Oberfläche ist nicht erreichbar. Auf dem Server zeigt `sudo vos-upgrade status` das Protokoll mit den Befehlen für die Handarbeit.
