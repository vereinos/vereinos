Für VereinOS brauchst du zwei Dinge:

- **Einen Server mit Debian 13** und mindestens 2 GB Arbeitsspeicher. Am besten einen frisch bestellten Mietserver (VPS) ohne andere Programme.
- **Eine eigene Domain**, also eine Internetadresse wie `verein.example`. Dort legst du später zwei DNS-Einträge an. Das sind kurze Angaben beim Anbieter deiner Domain, die die Adresse mit deinem Server verbinden.

Melde dich an der Konsole des Servers als root an. root ist der Hauptbenutzer des Servers, der alles darf. Die Zugangsdaten stehen meist in der Bestellung bei deinem Anbieter. Die Konsole findest du oft direkt im Kundenbereich des Anbieters, als Fenster im Browser. Gib diesen einen Befehl ein und drück Enter:

```sh
curl -fsSL https://github.com/vereinos/vereinos/releases/download/v2026.12.5/get.sh | sh
```

Bist du als normaler Benutzer angemeldet, endet der Befehl auf `| sudo sh`.

Der Befehl lädt VereinOS, prüft die Signatur und startet die Installation. Sie fragt nach deiner Domain. Am Ende siehst du drei Dinge: die zwei DNS-Einträge, die Adresse `https://verein.example/einrichten` mit deiner Domain und einen Einmal-Code. Lass das Fenster offen: Den Einmal-Code siehst du nur dort.

Danach geht es im Browser weiter. Trag die DNS-Einträge beim Anbieter deiner Domain ein. Öffne dann die Adresse und gib den Einmal-Code ein. Ein Assistent führt dich durch die Einrichtung deines Vereins.

## Mehr dazu

- [Die ausführliche Anleitung zur Installation](https://github.com/vereinos/vereinos/blob/main/docs/installation.md)
