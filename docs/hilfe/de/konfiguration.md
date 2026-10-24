# Konfiguration ändern

VereinOS liest seine Einstellungen beim Start. Du änderst sie auf dem Server mit einem Befehl im Terminal. Eine Datei im Texteditor brauchst du dafür nicht.

Betreut jemand anderes den Server, gib diese Seite an die Person weiter.

## Eine Einstellung ändern {#config-set}

Ein **Terminal** ist ein Fenster, in das du Befehle tippst. Du öffnest es im Kundenmenü deines Server-Anbieters unter „Konsole“ oder „Web-Konsole“, oder du verbindest dich per SSH (eine verschlüsselte Verbindung zum Server). Tippe den Befehl ein und drücke Eingabe.

Drei Befehle reichen:

```
sudo vos-core config get public_url
sudo vos-core config set public_url https://verein.example
sudo vos-core config unset addr
```

- `get` zeigt den aktuellen Wert, oder den Standard, wenn nichts eingetragen ist.
- `set` trägt einen neuen Wert ein. VereinOS prüft ihn vorher. Ist er ungültig, ändert sich nichts und du siehst, warum.
- `unset` entfernt deine Angabe, dann gilt wieder der Standard.

`sudo` am Anfang heißt: als Administrator des Servers ausführen, denn nur er darf die Einstellungen ändern. Der Server fragt dann nach deinem Passwort. **Beim Tippen erscheint nichts, auch keine Sternchen.** Das ist normal: Tippe es trotzdem und drücke Eingabe.

## Die öffentliche Adresse {#public-url}

`public_url` ist die Adresse, unter der du VereinOS im Browser öffnest, z. B. `https://verein.example`.

- Sie muss mit `https://` beginnen und einen Namen enthalten, keine IP-Adresse (Zahlen wie `192.168.1.5`). Die Anmeldung mit Passkey (per Fingerabdruck, Gesicht oder PIN statt Passwort) geht nur mit einem Namen.
- Passkeys gelten genau für diesen Namen. Wer die Adresse später ändert, braucht neue Passkeys.
- Die Domain muss im DNS auf den Server zeigen, siehe [DNS-Einträge](/hilfe/domain#dns).

## Wenn eine Änderung nicht wirkt {#umgebung}

Das betrifft meist nur Server, die jemand anderes eingerichtet hat. Manche Server setzen Einstellungen zusätzlich über Umgebungsvariablen (Werte, die der Server dem Programm beim Start mitgibt), etwa `VOS_PUBLIC_URL`. Eine solche Variable **überdeckt** den Wert aus der Konfiguration.

`vos-core config` warnt dich, wenn das der Fall ist. Entferne die Variable dort, wo sie gesetzt wird, oder ändere sie dort. Meist ist das die Dienst-Einstellung von systemd (dem Teil des Servers, der Programme wie VereinOS startet).

## Neu starten {#neustart}

Eine geänderte Einstellung gilt erst nach einem Neustart:

```
sudo systemctl restart vereinos
```

Heißt der Dienst auf deinem Server anders, nimm diesen Namen. Startet VereinOS danach nicht, nennt das Protokoll (die Meldungen, die VereinOS beim Start schreibt, zu sehen mit `sudo journalctl -u vereinos`) jede ungültige Einstellung mit Namen. Mit `config set` oder `config unset` lässt sie sich gleich korrigieren.
