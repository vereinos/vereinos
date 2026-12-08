# VereinOS

Open-Source-Plattform für Vereine in Europa: ein schlanker, stabiler Kern und viele kleine Module, die man je nach Verein zuschaltet – vom Sportverein bis zum Imkerverein. Läuft auf dem eigenen Debian-Server, im Browser und als App (PWA), in allen EU-Sprachen, DSGVO-konform von Anfang an.

## Für Vereine

### Was VereinOS eurem Verein abnimmt

VereinOS bündelt die Vereinsverwaltung an einem Ort: Mitglieder, Rollen und Anmeldung mit Passkey (Anmeldung per Fingerabdruck, Gesichtserkennung oder Geräte-PIN statt Passwort), einen gemeinsamen Kalender, Import und Export eurer Daten und DSGVO-Werkzeuge für Auskunft, Löschung und Verarbeitungsverzeichnis. Dazu schaltet ihr Module (Zusatzbausteine für einzelne Aufgaben) zu, wie ihr sie braucht: Imkerei, Chat, Beiträge mit SEPA-Lastschrift, Spenden und Finanzen. Jede Nacht entsteht ein verschlüsseltes Backup.

- **Einfach:** Ihr bedient alles im Browser oder als App auf dem Handy. Assistenten führen Schritt für Schritt durch Einrichtung, Import und Backup, auch ohne IT-Kenntnisse.
- **Sehr sicher:** Passkeys statt Passwörter. Backups sind verschlüsselt, und der Schlüssel zum Entschlüsseln liegt nie auf dem Server. Module laufen voneinander getrennt, ein Modul kann den Kern nicht stören. Releases sind signiert, und Updates haben einen Rückweg zur vorigen Version.
- **Kostengünstig:** VereinOS ist Open Source (der Quellcode ist offen und frei nutzbar) unter der EUPL, es fallen keine Lizenzkosten an. Ihr braucht nur einen eigenen kleinen Server oder einen günstigen Mietserver.

### Was ihr braucht

- einen Server oder Mietserver (VPS, ein gemieteter virtueller Server im Rechenzentrum) mit Debian 13 und mindestens 2 GB Arbeitsspeicher; für den Kern mit fünf Modulen sind 2 Prozessorkerne (vCPU) und 4 GB angenehm. Einen solchen kleinen Mietserver bieten viele Anbieter günstig an;
- eine eigene Domain (eine Internetadresse wie `verein.example`);
- eine Person, die einmal die Installation anstößt: ein Befehlsblock, Schritt für Schritt in der [Anleitung](docs/installation.md). Danach geht alles im Browser.

### Eure Daten bleiben beim Verein

Die Daten liegen auf eurem eigenen Server, nicht in einer fremden Cloud, und ohne Tracker. Ihr könnt sie jederzeit exportieren. Die nächtlichen Backups sind verschlüsselt und lassen sich zusätzlich außer Haus kopieren (WebDAV), siehe [Backup](docs/backup.md). Weil die Software bei euch läuft und ihr Code offen unter der EUPL liegt, läuft VereinOS auch dann weiter, wenn das Projekt einmal ruht.

### Was schon geht und was als Nächstes kommt

**Schon da:** Der Kern und die fünf Module Imkerei, Chat, Beiträge, Spenden und Finanzen laufen auf einem Testsystem. Installierbar ist VereinOS ab Release **2026.12.3**. Module installiert, aktualisiert und entfernt ihr im Browser; ein Update lässt sich dort auch wieder zurücknehmen.

**Als Nächstes:** erste Erfahrungen in echten Vereinen, denn in einem echten Verein ist VereinOS noch nicht erprobt. Außerdem das Wiederherstellen eines Backups im Browser (heute geht das per Befehl, siehe [Backup](docs/backup.md)) und weitere Teile des Transports von Test nach Produktion. Bis zur ersten stabilen Version können sich Schnittstellen und Datenformate noch ändern. Fahrplan: [`docs/architektur.md`](docs/architektur.md#13-fahrplan), Aufgaben: [`factory/backlog.md`](factory/backlog.md).

### Wie VereinOS entsteht

VereinOS wird mit KI gebaut, und zwar nachvollziehbar: Jede Änderung beginnt mit einer schriftlichen Spezifikation. Claude Code setzt sie um, danach begutachten mehrere getrennte Prüfungen das Ergebnis (Sicherheit, Bedienung, Oberfläche, Code), automatische Tests laufen, und der Maintainer prüft nach und probiert die Änderung auf einer Test-VM aus. Nachlesen könnt ihr das im Repository: den Ablauf in [`factory/README.md`](factory/README.md), jede übernommene Änderung mit Commit und Prüfhinweisen in [`factory/backlog.md`](factory/backlog.md), die Nachprüfung in [`factory/nachpruefung.md`](factory/nachpruefung.md) und die Anweisungen der Prüfer in [`.claude/agents/`](.claude/agents/).

> **Keine Rechts- oder Steuerberatung.** Module wie Beiträge, Spenden und Finanzen bilden rechtliche Vorgaben nach bestem Wissen ab (SEPA-Lastschrift, Zuwendungsbestätigungen, Kassenführung, Aufbewahrungsfristen). Annahmen sind in der Dokumentation als „[Annahme]“ gekennzeichnet und zum Teil noch nicht fachlich geprüft. Wer VereinOS einsetzt, prüft die Ergebnisse selbst oder mit Steuerberatung.

## Idee

- **Kern** – nur was jeder Verein braucht: Verwaltung (Browser + CLI), Mitglieder, Anmeldung, Rollen und Rechte, Module, Updates, Test → Produktion mit Rollback, DSGVO-Werkzeuge, Import/Export, KI und MCP.
- **Module** – alles andere, je ein eigener Container mit eigener Datenbank und eigener Oberfläche. Ein Modul kann den Kern nicht stören und lässt sich samt Daten wieder entfernen. Standard- und Community-Module gehören zum Projekt selbst.
- **KI** – hilft beim Importieren, Exportieren und in Assistenten; lokal oder bei einem EU-Anbieter, immer mit Bestätigung durch den Menschen.

Details: [`docs/architektur.md`](docs/architektur.md).

## Installation

Auf einem eigenen Server mit Debian 13: Paket `vereinos` und `install.sh` laden, Prüfsumme prüfen, Skript starten, zwei DNS-Einträge anlegen, im Browser einrichten. Schritt für Schritt: [`docs/installation.md`](docs/installation.md). Installierbar ist VereinOS ab Release **2026.12.3**, dem ersten veröffentlichten.

## Mitmachen

```sh
git clone https://codeberg.org/oerm/vereinos.git && cd vereinos
./scripts/check          # braucht Go 1.27 oder Docker
```

Oder im Devcontainer (VS Code, JetBrains, DevPod). Wie ein Beitrag vom Issue bis zum Pull Request läuft: [`CONTRIBUTING.md`](CONTRIBUTING.md#beitragen); wie wir mit Claude Code und der Softwarefabrik arbeiten, steht dort ebenfalls. Sicherheitslücken bitte nicht als Issue, sondern wie in [`SECURITY.md`](SECURITY.md) beschrieben melden.

## Lizenz

[EUPL-1.2](LICENSE). Teile aus Stockkarte/Hive Pal stehen zusätzlich unter MIT; die Herkunft ist im jeweiligen Modul vermerkt.
