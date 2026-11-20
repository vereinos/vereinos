# Kopie außer Haus

Gegen Plattenschaden, Diebstahl oder Brand kopiert der Server die Backups jeden Morgen zwischen 5 und 6 Uhr auf einen Speicher an einem anderen Ort: eine Nextcloud, eine Hetzner Storage Box oder ein NAS mit WebDAV. Die Dateien bleiben verschlüsselt, der Anbieter kann sie nicht lesen. Mit einem Anbieter brauchst du trotzdem einen Vertrag zur Auftragsverarbeitung.

## Einrichten {#einrichten}

Einrichten geht vorerst nur im Terminal des Servers. Hast du dort keinen Zugang, gib diese Seite der Person, die euren Server betreut. Ein Assistent hier in der Oberfläche ist geplant.

Lege auf dem Speicher zuerst den Ordner an, am besten mit einem eigenen Benutzer oder App-Passwort nur dafür. Ersetze im Befehl ADRESSE und BENUTZER:

```
read -rs PW && printf '%s\n' "$PW" | sudo vos-core backup offsite setup --url ADRESSE --user BENUTZER --password-stdin; unset PW
```

Die ADRESSE ist der Ordner, zum Beispiel:

- Nextcloud: `https://cloud.example.org/remote.php/dav/files/BENUTZER/vereinos-backups/`
- Hetzner Storage Box (WebDAV eingeschaltet): `https://u12345.your-storagebox.de/vereinos-backups/`
- NAS, etwa Synology mit WebDAV über HTTPS: `https://nas.example.org:5006/vereinos-backups/`

`sudo` fragt zuerst nach deinem Passwort für den Server, dann wartet `read` auf das Passwort des Speichers; beides erscheint nicht auf dem Bildschirm. Der Befehl prüft die Verbindung und speichert erst dann; die Ausgabe ist englisch, „the connection works“ heißt: geklappt. Kopien, die älter als 30 Tage sind, löscht der Server auf dem Speicher; die 3 neuesten bleiben immer. Eine andere Frist gibst du mit `--keep-days 60` an, eine geänderte Einrichtung mit `--replace`.

## Stand prüfen {#stand}

Unter **Verwaltung → Backup** zeigt der Abschnitt „Kopie außer Haus“, wann die letzte Übertragung gelang, oder warum die letzte fehlschlug. Sofort übertragen und nachsehen:

```
sudo systemctl start vos-backup-offsite
sudo journalctl -u vos-backup-offsite
```

## Wenn es nicht klappt {#probleme}

Im Protokoll steht ein Code:

- `auth`: Benutzer oder Passwort falsch, oder der Benutzer darf nicht schreiben. Richte die Kopie mit `--replace` neu ein.
- `not_found`, `redirect`: Die Adresse stimmt nicht. Lege den Ordner an oder richte die Kopie mit der richtigen Adresse neu ein.
- `unreachable`, `tls`: Der Speicher ist nicht erreichbar oder sein Zertifikat ungültig. Prüfe Adresse und Zertifikat beim Anbieter.
- `quota`: Der Speicher ist voll. Schaffe Platz oder senke die Frist mit `--replace --keep-days`.
- `timeout`, `server`, `size_mismatch`: meist vorübergehend; der nächste Lauf versucht es erneut. Bleibt es, frag beim Anbieter nach.
- `remote_conflict`: Auf dem Speicher liegt ein Backup gleichen Namens mit anderer Größe. Der Server ersetzt nie etwas. Lass prüfen, ob jemand die Backups am Server verändert hat; erst danach die Datei auf dem Speicher von Hand verschieben.
- `config_invalid`: Die Einstellungsdatei ist kaputt. Richte die Kopie mit `--replace` neu ein.
- `local_read`, `failed`: Der Server konnte seine Backups nicht lesen, oder etwas anderes ging schief. Einzelheiten zeigt `journalctl` (oben).

## Abschalten {#abschalten}

`sudo rm /etc/vereinos/backup-offsite.json` schaltet die Kopie ab. Was schon auf dem Speicher liegt, bleibt dort; lösche es dort von Hand, wenn du es nicht mehr brauchst.

## Schutz vor dem Löschen {#schutz}

Wer root auf dem Server hat, kann auch die Kopien außer Haus löschen. Wer den Server übernimmt, kann sie mit unbrauchbaren Backups aus der Frist drängen. Schalte deshalb auf dem Speicher den Papierkorb, die Versionierung oder Schnappschüsse ein.
