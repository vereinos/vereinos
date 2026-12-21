<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/marke/logo-dunkel.svg">
    <img src="docs/marke/logo.svg" width="120" alt="Logo von VereinOS: weißes V als Mensch mit erhobenen Armen, goldener Stern als Kopf, auf blauem Grund">
  </picture>
</p>

# VereinOS

Open-Source-Plattform für Vereine in Europa: ein schlanker, stabiler Kern und viele kleine Module, die man je nach Verein zuschaltet – vom Sportverein bis zum Imkerverein. Läuft auf dem eigenen Debian-Server, im Browser und als App auf dem Handy (PWA), in allen EU-Sprachen, DSGVO-konform von Anfang an.

## Für Vereine

### Was VereinOS eurem Verein abnimmt

VereinOS bündelt die Vereinsverwaltung an einem Ort: Mitglieder, Rollen und Anmeldung mit Passkey (Anmeldung per Fingerabdruck, Gesichtserkennung oder Geräte-PIN statt Passwort), einen gemeinsamen Kalender, Import und Export eurer Daten und DSGVO-Werkzeuge für Auskunft, Löschung und Verarbeitungsverzeichnis. Dazu schaltet ihr Module (Zusatzbausteine für einzelne Aufgaben) zu, wie ihr sie braucht: Imkerei, Chat, Beiträge mit SEPA-Lastschrift, Spenden und Finanzen. Sobald ihr einmal im Browser am Computer den Backup-Schlüssel eingerichtet habt (ein Assistent führt durch), entsteht jede Nacht ein verschlüsseltes Backup.

- **Einfach:** Ihr bedient alles im Browser, vieles auch als App auf dem Handy (PWA). Assistenten führen Schritt für Schritt durch Einrichtung, Import und Backup, auch ohne IT-Kenntnisse.
- **Sehr sicher:** Passkeys statt Passwörter. Backups sind verschlüsselt; den Schlüssel zum Öffnen bewahrt der Vorstand sicher auf (Passwortmanager und Papier), er liegt nie auf dem Server. Ohne ihn lässt sich kein Backup öffnen. Module laufen voneinander getrennt, ein Modul kann den Kern nicht stören. Releases sind signiert (ihr könnt prüfen, dass sie wirklich vom Projekt stammen), und Updates haben einen Rückweg zur vorigen Version.
- **Kostengünstig:** VereinOS ist Open Source (der Quellcode ist offen und frei nutzbar) unter der EUPL, es fallen keine Lizenzkosten an. Ihr braucht nur einen eigenen kleinen Server oder einen günstigen Mietserver.

### Was ihr braucht

- Einen Server oder Mietserver (VPS, ein gemieteter virtueller Server im Rechenzentrum) mit Debian 13 (ein verbreitetes Linux für Server). Mindestens 2 GB Arbeitsspeicher; angenehm sind 2 Prozessorkerne und 4 GB. So einen kleinen Mietserver bieten viele Anbieter günstig an.
- Eine eigene Domain (eine Internetadresse wie `verein.example`).
- Für die einmalige Einrichtung eine Person mit etwas Technikerfahrung: Sie mietet den Server, legt bei eurer Domain zwei Einträge an und startet in der Konsole des Servers die Installation mit einem Befehl – Schritt für Schritt in der [Anleitung](docs/installation.md). Den Alltag erledigt ihr danach im Browser.

### Eure Daten bleiben beim Verein

Die Daten liegen auf eurem eigenen Server, nicht in einer fremden Cloud, und ohne Tracker. Ihr könnt sie jederzeit exportieren. Die Backups sind verschlüsselt und lassen sich zusätzlich außer Haus kopieren, etwa auf einen Online-Speicher (WebDAV), siehe [Backup](docs/backup.md). Weil die Software bei euch läuft und ihr Code offen unter der EUPL liegt, läuft VereinOS auch dann weiter, wenn das Projekt einmal ruht; neue Updates kämen dann allerdings nur, wenn jemand den offenen Code weiterpflegt.

### Was schon geht und was als Nächstes kommt

**Schon da:** Der Kern und die fünf Module Imkerei, Chat, Beiträge, Spenden und Finanzen laufen auf einem Testsystem. Installierbar ist VereinOS ab Release **2026.12.6** (das erste, 2026.12.5, ist überholt). Module installiert, aktualisiert und entfernt ihr im Browser; ein Update lässt sich dort auch wieder zurücknehmen. Ein Backup des Kerns stellt ihr ebenfalls im Browser wieder her; Backups einzelner Module noch per Befehl (siehe [Backup](docs/backup.md#wiederherstellen)).

**Als Nächstes:** erste Erfahrungen in echten Vereinen, denn in einem echten Verein ist VereinOS noch nicht erprobt. Ihr möchtet zu den ersten gehören? Meldet euch per E-Mail an **kontakt@vereinos.org** oder über ein Issue auf GitHub (eine öffentliche Meldung im Projekt, mit kostenlosem GitHub-Konto, siehe unten). Bis zur ersten stabilen Version können sich Schnittstellen und Datenformate noch ändern. Fahrplan: [`docs/architektur.md`](docs/architektur.md#13-fahrplan), Aufgaben: [`factory/backlog.md`](factory/backlog.md).

### Wie VereinOS entsteht

VereinOS ist ein ehrenamtliches Projekt, betreut von einem Maintainer (der Person, die das Projekt verantwortet). Fragen und Fehler meldet ihr über die [Issues auf GitHub](https://github.com/vereinos/vereinos/issues). Ein Issue ist eine Meldung im Projekt: Fehler, Frage oder Wunsch. Es ist öffentlich, und ihr braucht dafür ein kostenloses GitHub-Konto. Ohne Konto schreibt ihr eine E-Mail an **kontakt@vereinos.org**. Sicherheitslücken meldet ihr nur dorthin und nie öffentlich, wie in [`SECURITY.md`](SECURITY.md) beschrieben.

Neue Funktionen für den Kern kommen in einem festen Halbjahres-Zyklus, im April und im Oktober; dazwischen gibt es nur Sicherheitsupdates, Module erscheinen unabhängig davon. Wie lange eine Version Sicherheitsupdates bekommt, steht in [Versionen, Zyklus und Sicherheitsupdates](docs/versionen.md).

Gebaut wird mit KI, und zwar nachvollziehbar: Jede neue Funktion beginnt mit einer schriftlichen Spezifikation. Claude Code (ein KI-Werkzeug zum Programmieren) setzt sie um, danach begutachten mehrere getrennte KI-Prüfungen das Ergebnis (Sicherheit, Bedienung, Oberfläche, Code), und automatische Tests laufen. Übernommen wird automatisch nur, wenn kein ernster Befund offen ist. Heikle Änderungen an Bezahlung, Rechten, Mitgliederdaten oder Installation prüft der Maintainer danach selbst, wichtige Abläufe probiert er auf einem Testrechner aus. Nachlesen könnt ihr das hier im Projekt: den Ablauf in [`factory/README.md`](factory/README.md), jede übernommene Änderung mit Prüfhinweisen in [`factory/backlog.md`](factory/backlog.md), die Nachprüfung durch den Maintainer unter [„Nachträglich prüfen“](factory/backlog.md#nachträglich-prüfen) und die Anweisungen der Prüfer in [`.claude/agents/`](.claude/agents/).

> **Keine Rechts- oder Steuerberatung.** Module wie Beiträge, Spenden und Finanzen bilden rechtliche Vorgaben nach bestem Wissen ab (SEPA-Lastschrift, Zuwendungsbestätigungen, Kassenführung, Aufbewahrungsfristen). Annahmen sind in der Dokumentation als „[Annahme]“ gekennzeichnet und zum Teil noch nicht fachlich geprüft. Wer VereinOS einsetzt, prüft die Ergebnisse selbst oder mit Steuerberatung.

## Idee

- **Kern** – nur was jeder Verein braucht: Verwaltung (Browser + CLI), Mitglieder, Anmeldung, Rollen und Rechte, Module, Updates, Test → Produktion mit Rollback, DSGVO-Werkzeuge, Import/Export, KI und MCP.
- **Module** – alles andere, je ein eigener Container mit eigener Datenbank und eigener Oberfläche. Ein Modul kann den Kern nicht stören und lässt sich samt Daten wieder entfernen. Die Module des offiziellen Katalogs gehören zum Projekt selbst.
- **KI** – hilft beim Importieren, Exportieren und in Assistenten; lokal oder bei einem EU-Anbieter, immer mit Bestätigung durch den Menschen.

Details: [`docs/architektur.md`](docs/architektur.md).

## Installation

Auf einem eigenen Server mit Debian 13 als root (dem Hauptbenutzer des Servers, der alles darf) diesen einen Befehl eingeben:

```sh
curl -fsSL https://github.com/vereinos/vereinos/releases/download/v2026.12.6/get.sh | sh
```

Er lädt VereinOS, prüft Signatur und Prüfsummen, fragt nach der Internetadresse (Domain) und installiert. Danach legt ihr die zwei DNS-Einträge an, die das Skript nennt (Einstellungen im Kundenbereich eures Domain-Anbieters, damit die Domain auf euren Server zeigt), und richtet VereinOS im Browser mit dem Einmal-Code ein. Gibt es unter [Releases](https://github.com/vereinos/vereinos/releases) eine neuere Version, nehmt deren Nummer. Schritt für Schritt, auch mit eigenen Prüfbefehlen: [`docs/installation.md`](docs/installation.md); was der kurze Befehl weniger schützt als die eigenen Prüfbefehle, steht unter [Was der kurze Weg weniger schützt](docs/installation.md#was-der-kurze-weg-weniger-schützt).

## Mitmachen

```sh
git clone https://github.com/vereinos/vereinos.git && cd vereinos
./scripts/check          # braucht Go 1.27 oder Docker
```

Oder im Devcontainer (VS Code, JetBrains, DevPod). Wie ein Beitrag vom Issue bis zum Pull Request läuft: [`CONTRIBUTING.md`](CONTRIBUTING.md#beitragen); wie wir mit Claude Code und der Softwarefabrik arbeiten, steht dort ebenfalls. Sicherheitslücken bitte nicht als Issue, sondern wie in [`SECURITY.md`](SECURITY.md) beschrieben melden.

## Lizenz

[EUPL-1.2](LICENSE). Teile aus Stockkarte/Hive Pal stehen zusätzlich unter MIT; die Herkunft ist im jeweiligen Modul vermerkt.
