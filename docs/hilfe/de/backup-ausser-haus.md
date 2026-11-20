# Kopie außer Haus

Gegen Plattenschaden, Diebstahl oder Brand kopiert der Server die Backups jede Nacht zwischen 5 und 6 Uhr auf einen Speicher an einem anderen Ort: eine Nextcloud, eine Hetzner Storage Box oder ein NAS mit WebDAV. Die Dateien bleiben verschlüsselt, der Anbieter kann sie nicht lesen. Mit einem Anbieter brauchst du trotzdem einen Vertrag zur Auftragsverarbeitung.

## Einrichten {#einrichten}

Einrichten geht einmal im Terminal des Servers. Lege vorher auf dem Speicher einen leeren Ordner an, am besten mit einem eigenen Benutzer oder App-Passwort nur dafür. Dann:

```
read -rs PW && printf '%s\n' "$PW" | sudo vos-core backup offsite setup --url https://cloud.example.org/remote.php/dav/files/verein/vereinos-backups/ --user verein --password-stdin; unset PW
```

`read` wartet auf das Passwort; es erscheint nicht auf dem Bildschirm. Der Befehl prüft die Verbindung und speichert erst dann. Kopien, die älter als 30 Tage sind, löscht der Server auf dem Speicher; die 3 neuesten bleiben immer. Eine andere Frist gibst du mit `--keep-days 60` an, eine geänderte Einrichtung mit `--replace`.

## Stand prüfen {#stand}

Unter **Verwaltung → Backup** zeigt der Abschnitt „Kopie außer Haus“, wann die letzte Übertragung gelang, oder warum die letzte fehlschlug. Sofort übertragen und nachsehen:

```
sudo systemctl start vos-backup-offsite
sudo journalctl -u vos-backup-offsite
```

## Schutz vor dem Löschen {#schutz}

Wer root auf dem Server hat, kann auch die Kopien außer Haus löschen. Schalte deshalb auf dem Speicher den Papierkorb, die Versionierung oder Schnappschüsse ein.
