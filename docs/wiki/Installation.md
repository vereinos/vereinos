Für VereinOS brauchst du zwei Dinge:

- **Einen Server mit Debian 13** und mindestens 2 GB Arbeitsspeicher. Am besten einen frisch bestellten Mietserver (VPS) ohne andere Programme.
- **Eine eigene Domain**, also eine Internetadresse wie `verein.example`. Dort legst du später zwei DNS-Einträge an.

Melde dich an der Konsole des Servers als root an, zum Beispiel in der Webkonsole deines Anbieters. Gib diesen einen Befehl ein und drück Enter:

```sh
curl -fsSL https://github.com/vereinos/vereinos/releases/download/v2026.12.5/get.sh | sh
```

Bist du als normaler Benutzer angemeldet, endet der Befehl auf `| sudo sh`.

Der Befehl lädt VereinOS, prüft die Signatur und startet die Installation. Sie fragt nach deiner Domain. Am Ende siehst du drei Dinge: die zwei DNS-Einträge, die Adresse `https://verein.example/einrichten` mit deiner Domain und einen Einmal-Code. Lass das Fenster offen.

Danach geht es im Browser weiter. Trag die DNS-Einträge beim Anbieter deiner Domain ein. Öffne dann die Adresse und gib den Einmal-Code ein. Ein Assistent führt dich durch die Einrichtung deines Vereins.

## Mehr dazu

- [Die ausführliche Anleitung zur Installation](https://github.com/vereinos/vereinos/blob/main/docs/installation.md)
