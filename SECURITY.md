# Sicherheit

## Lücken melden

Bitte **nicht** als öffentliches Issue. Stattdessen auf Codeberg ein **vertrauliches Issue** im Repository `oerm/vereinos` anlegen (Häkchen „Vertraulich“) oder eine E-Mail an die Betreuer (Adresse folgt mit dem ersten Release).

Hilfreich: betroffene Version, Schritte zum Nachstellen, mögliche Auswirkung. Wir bestätigen den Eingang innerhalb von 72 Stunden und melden uns mit einer Einschätzung und einem Zeitplan.

## Unterstützte Versionen

Sicherheitsupdates gibt es für die jeweils neueste Kalenderversion von Kern und Modulen. Sie erscheinen getrennt von Funktionsupdates, damit sie ohne weitere Änderungen eingespielt werden können.

## Cyber Resilience Act

VereinOS richtet sich nach der Verordnung (EU) 2024/2847:

- koordinierte Offenlegung über diese Datei;
- SBOM (CycloneDX) je Programm in jedem Release und unter `/sbom.cdx.json` in jedem Modul-Image; signierte `SHA256SUMS` je Release (siehe unten); signierte Images sind im Aufbau (siehe `factory/backlog.md`);
- aktiv ausgenutzte Lücken werden über die ENISA-Meldeplattform gemeldet, sobald die Pflichten für Open-Source-Stewards gelten (11.12.2027).

## Release-Signatur

`SHA256SUMS` jedes Release ist mit dem Release-Schlüssel des Maintainers signiert (`SHA256SUMS.sig`, OpenSSH, Namensraum `vereinos-release`). Erlaubte Schlüssel stehen in [`packaging/allowed_signers`](packaging/allowed_signers); prüfen wie in [docs/installation.md](docs/installation.md#schritt-für-schritt). Fingerabdruck des aktuellen Schlüssels (Ed25519):

```
SHA256:Y5a25cbBI8cWEgqUt4rG6qW1/uMIYf9FIVVLKOgzcxE
```
