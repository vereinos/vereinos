# Backups

VereinOS sichert jede Nacht den Kern (Mitglieder, Konten, Postfach) und die Datenbanken der Module, verschlüsselt. Damit das losgeht, braucht es einmal einen Schlüssel. Ohne ihn sichert VereinOS nichts.

## Schlüssel anlegen {#schluessel}

Tippe im Terminal des Servers (wie das geht: [Eine Einstellung ändern](/hilfe/konfiguration#config-set)):

```
sudo vos-core backup keygen
```

Der Befehl legt den öffentlichen Schlüssel in `/etc/vereinos/backup-recipients.txt` ab. Mit ihm verschlüsselt der Server. Den geheimen Schlüssel, die **Identität**, zeigt er nur einmal auf dem Bildschirm. Sie beginnt mit `AGE-SECRET-KEY-PQ-1`.

Die Datei muss für alle lesbar sein (Rechte `644`), denn Kern und Supervisor lesen sie mit eigenen Benutzern. Meldet VereinOS, dass die Schlüsseldatei nicht lesbar ist, hilft:

```
sudo chmod 644 /etc/vereinos/backup-recipients.txt
```

## Identität aufbewahren {#aufbewahren}

Nur mit der Identität lassen sich die Backups öffnen. Bewahre sie **sofort** an zwei Orten auf: im Passwortmanager des Vereins und auf Papier beim Vorstand.

**Nie auf dem Server**, nie in einer E-Mail. So kann auch jemand, der den Server übernimmt, die Backups nicht lesen. Ohne die Identität sind alle Backups wertlos.

## Nächtlicher Zeitplan {#zeitplan}

Der Kern wird jede Nacht zwischen 3 und 4 Uhr gesichert, die Module zwischen 3:30 und 4:30 Uhr (Uhrzeit des Servers). War der Server zu dieser Zeit aus, holt er das Backup beim nächsten Start nach. Backups, die älter als 14 Tage sind, löscht er; die 3 neuesten bleiben immer. Ein angehaltenes Modul wird übersprungen und behält seine letzten Backups.

## Jetzt sichern {#jetzt-sichern}

Ein einzelnes Modul oder alle Module sicherst du unter **Verwaltung → Module** mit **Sichern** bzw. **Alle Module sichern**, siehe [Starten, anhalten und sichern](/hilfe/module#starten-anhalten). Der Kern selbst und alles zusammen geht im Terminal des Servers, etwa vor einer größeren Änderung:

```
sudo systemctl start vos-core-backup vos-supervisor-backup
```

Der Befehl kehrt zurück, wenn beide Backups fertig sind. Das kann einige Minuten dauern.

## Stand prüfen {#stand}

```
systemctl list-timers 'vos-*'
sudo journalctl -u vos-core-backup -u vos-supervisor-backup
```

Die erste Zeile zeigt, wann das nächste Backup läuft und wann das letzte lief. Im Journal steht jede Datei, die entstanden ist, und jeder Fehler. „backups are off“ heißt: Es gibt noch keinen Schlüssel.

## Wiederherstellen {#wiederherstellen}

Wie du ein Backup prüfst, außer Haus kopierst und wiederherstellst, steht in der Anleitung [Backup und Wiederherstellung](https://codeberg.org/oerm/vereinos/src/branch/main/docs/backup.md). Prüfe am besten einmal im Monat ein Backup mit der Identität: Nur ein geprüftes Backup ist ein Backup.
