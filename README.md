# VereinOS

Open-Source-Plattform für Vereine in Europa: ein schlanker, stabiler Kern und viele kleine Module, die man je nach Verein zuschaltet – vom Sportverein bis zum Imkerverein. Läuft auf dem eigenen Debian-Server, im Browser und als App (PWA), in allen EU-Sprachen, DSGVO-konform von Anfang an.

> **Stand:** Fundament. Kern und erstes Modul (Imkerei, aus [Stockkarte](https://codeberg.org/oerm/stockkarte)) entstehen gerade. Fahrplan: [`docs/architektur.md`](docs/architektur.md#13-fahrplan), Aufgaben: [`factory/backlog.md`](factory/backlog.md).

## Idee

- **Kern** – nur was jeder Verein braucht: Verwaltung (Browser + CLI), Mitglieder, Anmeldung, Rollen und Rechte, Module, Updates, Test → Produktion mit Rollback, DSGVO-Werkzeuge, Import/Export, KI und MCP.
- **Module** – alles andere, je ein eigener Container mit eigener Datenbank und eigener Oberfläche. Ein Modul kann den Kern nicht stören und lässt sich samt Daten wieder entfernen. Standard- und Community-Module gehören zum Projekt selbst.
- **KI** – hilft beim Importieren, Exportieren und in Assistenten; lokal oder bei einem EU-Anbieter, immer mit Bestätigung durch den Menschen.

Details: [`docs/architektur.md`](docs/architektur.md).

## Installation

Auf einem eigenen Server mit Debian 13: Paket `vereinos` und `install.sh` laden, Prüfsumme prüfen, Skript starten, zwei DNS-Einträge anlegen, im Browser einrichten. Schritt für Schritt: [`docs/installation.md`](docs/installation.md).

## Mitmachen

```sh
git clone ssh://git@codeberg.org/oerm/vereinos.git && cd vereinos
./scripts/check          # braucht Go 1.27 oder Docker
```

Oder im Devcontainer (VS Code, JetBrains, DevPod). Wie wir mit Claude Code und der Softwarefabrik arbeiten: [`CONTRIBUTING.md`](CONTRIBUTING.md). Sicherheitslücken bitte nicht als Issue, sondern wie in [`SECURITY.md`](SECURITY.md) beschrieben melden.

## Lizenz

[EUPL-1.2](LICENSE). Teile aus Stockkarte/Hive Pal stehen zusätzlich unter MIT; die Herkunft ist im jeweiligen Modul vermerkt.
