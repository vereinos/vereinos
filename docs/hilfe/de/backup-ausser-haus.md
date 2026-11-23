# Kopie außer Haus

Gegen Plattenschaden, Diebstahl oder Brand kopiert der Server die Backups jeden Morgen zwischen 5 und 6 Uhr auf einen Speicher an einem anderen Ort: eine Nextcloud, eine Hetzner Storage Box oder ein NAS mit WebDAV. Die Dateien bleiben verschlüsselt, der Anbieter kann sie nicht lesen. Mit einem Anbieter brauchst du trotzdem einen Vertrag zur Auftragsverarbeitung.

## Einrichten {#einrichten}

Lege auf dem Speicher zuerst den Ordner an, am besten mit einem eigenen Benutzer oder App-Passwort nur dafür: bei der Storage Box ein Unterkonto, das nur diesen Ordner sieht, bei der Nextcloud ein App-Passwort.

Dann unter **Verwaltung → Backup**, Abschnitt „Kopie außer Haus“, auf **Kopie außer Haus einrichten** (dafür brauchst du das Recht, Module zu verwalten):

1. **Ziel:** die Adresse des Ordners, etwa `https://cloud.example.org/remote.php/dav/files/BENUTZER/vereinos-backups/` (Nextcloud), `https://u12345.your-storagebox.de/vereinos-backups/` (Hetzner Storage Box mit WebDAV) oder `https://nas.example.org:5006/vereinos-backups/` (NAS mit WebDAV über HTTPS).
2. **Zugang:** Benutzer und Passwort des Speichers. Dein Passwort-Manager kann sie eintragen.
3. **Verbindung testen:** Der Server meldet sich beim Speicher an und schaut nach dem Ordner; er schreibt dabei nichts. Darunter kannst du die Aufbewahrung ändern (Standard 30 Tage; die 3 neuesten Kopien bleiben immer).
4. **Speichern:** geht erst nach einem gelungenen Test. Du bestätigst kurz, dass du es bist (etwa mit deinem Passkey), dann übernimmt der Server die Einstellung. „Gespeichert“ heißt: geklappt. Das Passwort zeigt der Server danach nie wieder an, auch dir nicht. **Ziel ändern** fragt deshalb alle Angaben neu ab. „Später“ merkt sich Adresse und Benutzer in diesem Browser-Tab, nie das Passwort; „Jetzt nicht“ blendet den Hinweis aus, einrichten kannst du jederzeit hier.

### Im Terminal {#terminal}

Ohne Browser, oder wenn du dem Server das Passwort nicht über die Oberfläche geben willst, richtet die Person, die euren Server betreut, die Kopie im Terminal ein. Ersetze ADRESSE und BENUTZER:

```
read -rs PW && printf '%s\n' "$PW" | sudo vos-core backup offsite setup --url ADRESSE --user BENUTZER --password-stdin; unset PW
```

`sudo` fragt zuerst nach dem Passwort für den Server, dann wartet `read` auf das Passwort des Speichers; beides erscheint nicht auf dem Bildschirm. Der Befehl prüft die Verbindung und speichert erst dann. Der Befehl meldet am Ende auf Englisch, dass die Verbindung klappt. Eine andere Frist gibst du mit `--keep-days 60` an. Ein neues Ziel richtest du mit `--replace` ein:

```
read -rs PW && printf '%s\n' "$PW" | sudo vos-core backup offsite setup --url ADRESSE --user BENUTZER --password-stdin --replace; unset PW
```

### Sperre {#sperre}

Wer nicht will, dass jemand das Ziel über die Oberfläche ändert oder abschaltet, legt im Terminal eine Sperrdatei an: `sudo touch /etc/vereinos/backup-offsite.lock`.

Dann zeigt Verwaltung → Backup keinen Assistenten mehr, der Server lehnt jede Änderung aus dem Browser ab, und es geht nur noch im Terminal. `sudo rm /etc/vereinos/backup-offsite.lock` hebt die Sperre auf.

## Stand prüfen {#stand}

Unter **Verwaltung → Backup** zeigt der Abschnitt „Kopie außer Haus“, wann die letzte Übertragung gelang, oder warum die letzte fehlschlug. Sofort übertragen: `sudo systemctl start vos-backup-offsite`, nachsehen: `sudo journalctl -u vos-backup-offsite`.

## Wenn es nicht klappt {#probleme}

Im Protokoll steht ein Code:

- `auth`, `not_found`, `redirect`: Benutzer, Passwort oder Adresse stimmen nicht, der Ordner fehlt, oder der Benutzer darf nicht schreiben. Lege den Ordner an und richte die Kopie mit **Ziel ändern** (oder `--replace`) neu ein.
- `address_refused`: Die Adresse zeigt auf den Server selbst oder eine interne Adresse, die die Kopie nicht erreichen darf. Ein Tunnel auf diesen Server (127.0.0.1) wird nicht angenommen. Nimm die Adresse des Speichers im Vereinsnetz (NAS) oder per VPN.
- `unreachable`, `tls`: Der Speicher ist nicht erreichbar oder sein Zertifikat ungültig. Prüfe Adresse und Zertifikat beim Anbieter.
- `quota`: Der Speicher ist voll. Schaffe Platz oder senke die Frist mit **Ziel ändern**. `config_invalid`: Die Einstellungsdatei ist kaputt; richte die Kopie mit **Ziel ändern** neu ein.
- `timeout`, `server`, `size_mismatch`: meist vorübergehend; der nächste Lauf versucht es erneut. Bleibt es, frag beim Anbieter nach.
- `remote_conflict`: Auf dem Speicher liegt ein Backup gleichen Namens mit anderer Größe oder anderer Prüfsumme. Der Server ersetzt nie etwas. Lass prüfen, ob jemand die Backups am Server verändert hat; erst danach die Datei auf dem Speicher von Hand verschieben.
- `local_read`, `failed`: Der Server konnte seine Backups nicht lesen, oder etwas anderes ging schief. Einzelheiten zeigt `journalctl` (oben).

## Abschalten {#abschalten}

Unter Verwaltung → Backup auf **Abschalten** und bestätigen. Der Server löscht dann die Zugangsdaten. Im Terminal geht es mit `sudo rm /etc/vereinos/backup-offsite.json /etc/vereinos/backup-offsite.target.json`. Was schon auf dem Speicher liegt, bleibt dort; lösche es dort von Hand, wenn du es nicht mehr brauchst.

## Schutz vor dem Löschen {#schutz}

Wer root auf dem Server hat, kann auch die Kopien außer Haus löschen. Wer den Server übernimmt, kann sie mit unbrauchbaren Backups aus der Frist drängen, das Ziel abschalten oder auf ein eigenes umstellen; während du im Browser einrichtest, sähe er auch das Passwort. Nimm deshalb ein Konto nur für den Backup-Ordner und schalte auf dem Speicher den Papierkorb, die Versionierung oder Schnappschüsse ein. Wer ganz sichergehen will, richtet im Terminal ein und legt die Sperrdatei an (oben).
