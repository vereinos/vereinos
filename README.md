# VereinOS

Open-Source-Plattform für Vereine in Europa: ein schlanker, stabiler Kern und viele kleine Module, die man je nach Verein zuschaltet – vom Sportverein bis zum Imkerverein. Läuft auf dem eigenen Debian-Server, im Browser und als App (PWA), in allen EU-Sprachen, DSGVO-konform von Anfang an.

> **Stand:** in Entwicklung. Der Kern und die Module Imkerei, Chat, Beiträge, Spenden und Finanzen laufen auf einem Testsystem; ein Einsatz in einem echten Verein ist noch nicht erprobt. Schnittstellen und Datenformate können sich bis zur ersten stabilen Version ändern. Fahrplan: [`docs/architektur.md`](docs/architektur.md#13-fahrplan), Aufgaben: [`factory/backlog.md`](factory/backlog.md).

> **Keine Rechts- oder Steuerberatung.** Module wie Beiträge, Spenden und Finanzen bilden rechtliche Vorgaben nach bestem Wissen ab (SEPA-Lastschrift, Zuwendungsbestätigungen, Kassenführung, Aufbewahrungsfristen). Annahmen sind in der Dokumentation als „[Annahme]“ gekennzeichnet und zum Teil noch nicht fachlich geprüft. Wer VereinOS einsetzt, prüft die Ergebnisse selbst oder mit Steuerberatung.

## Idee

- **Kern** – nur was jeder Verein braucht: Verwaltung (Browser + CLI), Mitglieder, Anmeldung, Rollen und Rechte, Module, Updates, Test → Produktion mit Rollback, DSGVO-Werkzeuge, Import/Export, KI und MCP.
- **Module** – alles andere, je ein eigener Container mit eigener Datenbank und eigener Oberfläche. Ein Modul kann den Kern nicht stören und lässt sich samt Daten wieder entfernen. Standard- und Community-Module gehören zum Projekt selbst.
- **KI** – hilft beim Importieren, Exportieren und in Assistenten; lokal oder bei einem EU-Anbieter, immer mit Bestätigung durch den Menschen.

Details: [`docs/architektur.md`](docs/architektur.md).

## Installation

Auf einem eigenen Server mit Debian 13: Paket `vereinos` und `install.sh` laden, Prüfsumme prüfen, Skript starten, zwei DNS-Einträge anlegen, im Browser einrichten. Schritt für Schritt: [`docs/installation.md`](docs/installation.md). Installierbar ist VereinOS ab Release **2026.12.3**, dem ersten veröffentlichten; ältere Versionsnummern gab es nur intern (eine 2026.12.0 erscheint nicht).

## Mitmachen

```sh
git clone https://codeberg.org/oerm/vereinos.git && cd vereinos
./scripts/check          # braucht Go 1.27 oder Docker
```

Oder im Devcontainer (VS Code, JetBrains, DevPod). Wie ein Beitrag vom Issue bis zum Pull Request läuft: [`CONTRIBUTING.md`](CONTRIBUTING.md#beitragen); wie wir mit Claude Code und der Softwarefabrik arbeiten, steht dort ebenfalls. Sicherheitslücken bitte nicht als Issue, sondern wie in [`SECURITY.md`](SECURITY.md) beschrieben melden.

## Lizenz

[EUPL-1.2](LICENSE). Teile aus Stockkarte/Hive Pal stehen zusätzlich unter MIT; die Herkunft ist im jeweiligen Modul vermerkt.
