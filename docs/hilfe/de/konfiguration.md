# Konfiguration ändern

VereinOS liest seine Einstellungen beim Start. Ihr ändert sie auf dem Server im Terminal mit einem Befehl. Eine Datei im Texteditor braucht ihr dafür nicht.

## Eine Einstellung ändern {#config-set}

Drei Befehle reichen:

```
sudo vos-core config get public_url
sudo vos-core config set public_url https://verein.example
sudo vos-core config unset addr
```

- `get` zeigt den aktuellen Wert, oder den Standard, wenn nichts eingetragen ist.
- `set` trägt einen neuen Wert ein. VereinOS prüft ihn vorher. Ist er ungültig, ändert sich nichts und ihr seht, warum.
- `unset` entfernt eure Angabe, dann gilt wieder der Standard.

`sudo` braucht es, weil die Einstellungen dem Administrator des Servers gehören. Der Befehl fragt dabei nach eurem Passwort für den Server.

## Die öffentliche Adresse {#public-url}

`public_url` ist die Adresse, unter der ihr VereinOS im Browser öffnet, z. B. `https://verein.example`.

- Sie muss mit `https://` beginnen und einen Namen enthalten, keine IP-Adresse wie `192.168.1.5`. Anmelden mit Passkey geht nur mit einem Namen.
- Passkeys gelten genau für diesen Namen. Wer die Adresse später ändert, braucht neue Passkeys.
- Die Domain muss im DNS auf den Server zeigen, siehe [DNS-Einträge](/hilfe/domain#dns).

## Wenn eine Änderung nicht wirkt {#umgebung}

Manche Server setzen Einstellungen zusätzlich über Umgebungsvariablen, etwa `VOS_PUBLIC_URL`. Eine solche Variable **überdeckt** den Wert aus der Konfiguration.

`vos-core config` warnt euch, wenn das der Fall ist. Entfernt die Variable dort, wo sie gesetzt wird (meist in der Dienst-Einstellung von systemd), oder ändert sie dort.

## Neu starten {#neustart}

Eine geänderte Einstellung gilt erst nach einem Neustart:

```
sudo systemctl restart vereinos
```

Heißt der Dienst auf eurem Server anders, nehmt diesen Namen. Startet VereinOS danach nicht, nennt das Protokoll jede ungültige Einstellung mit Namen. Mit `config set` oder `config unset` lässt sie sich gleich korrigieren.
