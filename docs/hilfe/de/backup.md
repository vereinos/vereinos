# Backups

VereinOS sichert jede Nacht den Kern (Mitglieder, Zugänge, Postfach) und die Datenbanken der Module, verschlüsselt. Damit das losgeht, braucht es einmal einen Schlüssel. Ohne ihn sichert VereinOS nichts.

## In der Verwaltung einrichten {#einrichten}

Am einfachsten geht es am Computer unter **Verwaltung → Backup** mit **Backup einrichten**. Denselben Assistenten startet auch der Einrichtungsassistent des Vereins im letzten Schritt **Verein absichern**, ohne die Seite zu wechseln. Der Assistent erzeugt den Schlüssel und zeigt dir die **Identität** einmal. Kopiere sie mit **Kopieren** in den Passwortmanager des Vereins, speichere sie als Datei und drucke sie aus. Die Seite kann die Zwischenablage danach nicht leeren. Kopiere deshalb gleich etwas anderes hinein, damit die Identität dort nicht liegen bleibt. Dann tippst du ihre letzten 4 Zeichen ab, damit sicher ist, dass du sie hast. Mit **Eintragen** und deinem Passkey übernimmt der Server den öffentlichen Schlüssel. Ab der nächsten Nacht sichert er. Übernimmt der Server den Schlüssel nicht innerhalb von 30 Sekunden, warte kurz und lade die Seite neu. Steht dort immer noch „Backups sind aus“, lege den Schlüssel im Terminal an, wie unten beschrieben. Dann gilt nur die neue Identität, die der Befehl zeigt. Wirf die eben gespeicherte Datei und den Ausdruck weg, sie passen nicht mehr.

**Später** schließt den Assistenten in jedem Schritt. Hast du die letzten 4 Zeichen der Identität noch nicht bestätigt, fragt er vorher nach, auch wenn du sie schon gespeichert oder gedruckt hast. Schließt du vor **Eintragen**, ist die Identität weg, und nichts ist eingetragen. Fang dann einfach neu an. Der Assistent merkt sich nichts; du startest ihn jederzeit wieder unter **Verwaltung → Backup**. Auf der Startseite der Verwaltung erinnert eine Karte ans Einrichten, bis ein Schlüssel eingetragen ist. **Jetzt nicht** blendet sie aus, aber nur in diesem Browser; die Warnung auf der Seite **Backup** bleibt. Im Einrichtungsassistenten schließt **Jetzt nicht** nur den Assistenten, die Karte erinnert weiter. Auf dem Handy siehst du die Karte auch, einrichten geht aber nur am Computer.

## Schlüssel im Terminal anlegen {#schluessel}

Ohne Verwaltung geht es so. Tippe im Terminal des Servers (wie das geht: [Eine Einstellung ändern](/hilfe/konfiguration#config-set)):

```
sudo vos-core backup keygen
```

Der Befehl legt den öffentlichen Schlüssel in `/etc/vereinos/backup-recipients.txt` ab. Mit ihm verschlüsselt der Server. Den geheimen Schlüssel, die **Identität**, zeigt er nur einmal auf dem Bildschirm. Sie beginnt mit `AGE-SECRET-KEY-PQ-1`.

Die Datei muss für alle lesbar sein (Rechte `644`), denn Kern und Modulverwaltung lesen sie mit eigenen Benutzern. Meldet VereinOS, dass die Schlüsseldatei nicht lesbar ist, hilft:

```
sudo chmod 644 /etc/vereinos/backup-recipients.txt
```

## Identität aufbewahren {#aufbewahren}

Nur mit der Identität lassen sich die Backups öffnen. Bewahre sie **sofort** an zwei Orten auf: im Passwortmanager des Vereins und auf Papier beim Vorstand.

**Nie auf dem Server**, nie in einer E-Mail. So kann auch jemand, der den Server übernimmt, die Backups nicht lesen. Ohne die Identität sind alle Backups wertlos.

## Nächtlicher Zeitplan {#zeitplan}

Der Kern wird jede Nacht zwischen 3 und 4 Uhr gesichert, die Module zwischen 3:30 und 4:30 Uhr (Uhrzeit des Servers). War der Server zu dieser Zeit aus, holt er das Backup beim nächsten Start nach. Backups, die älter als 14 Tage sind, löscht er; die 3 neuesten bleiben immer. Ein angehaltenes Modul wird übersprungen und behält seine letzten Backups. Wie die Kopie der Backups außer Haus eingerichtet wird, steht unter [Kopie außer Haus](/hilfe/backup-ausser-haus).

## Jetzt sichern {#jetzt-sichern}

Ein einzelnes Modul sicherst du unter **Verwaltung → Module** im Menü seiner Karte (⋮) mit **Sichern**, siehe [Starten, anhalten und sichern](/hilfe/module#starten-anhalten). **Alle Module sichern** steht hier auf der Seite **Backup**: Nach einer Rückfrage bestätigst du mit deinem Passkey; am Handy und während eines anderen Vorgangs der Modulverwaltung ist der Knopf gesperrt. Angehaltene Module mit eigener Datenbank-Software werden übersprungen; ihre letzten Backups bleiben. Der Kern selbst und alles zusammen geht im Terminal des Servers, etwa vor einer größeren Änderung:

```
sudo systemctl start vos-core-backup vos-supervisor-backup
```

Der Befehl kehrt zurück, wenn beide Backups fertig sind. Das kann einige Minuten dauern.

## Stand prüfen {#stand}

Unter **Verwaltung → Backup** siehst du für den Kern und jedes Modul mit eigener Datenbank, ob der letzte Lauf geklappt hat und wie alt das neueste Backup ist. Ist eines älter als 48 Stunden oder ist der letzte Lauf fehlgeschlagen, warnt die Seite. In den ersten 48 Stunden nach dem Einrichten warnt sie noch nicht. Mehr zeigt das Terminal:

```
systemctl list-timers 'vos-*'
sudo journalctl -u vos-core-backup -u vos-supervisor-backup
```

Die erste Zeile zeigt, wann das nächste Backup läuft und wann das letzte lief. Im Protokoll steht jede Datei, die entstanden ist, und jeder Fehler. „backups are off“ (englisch) heißt: Es gibt noch keinen Schlüssel.

## Wiederherstellen {#wiederherstellen}

Ein Backup des Kerns stellst du am Computer unter **Verwaltung → Backup** mit **Backup wiederherstellen** wieder her, siehe [Backup wiederherstellen](/hilfe/backup-wiederherstellen). Der Assistent prüft das Backup mit der Identität, bevor sich etwas ändert. Prüfe so am besten einmal im Monat ein Backup und brich vor dem Bestätigen ab: Nur ein geprüftes Backup ist ein Backup.
