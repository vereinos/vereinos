# Sicherheit

## Lücken melden

Bitte **nicht** als öffentliches Issue. Stattdessen eine E-Mail an **vereinos@proton.me**.

Hilfreich: betroffene Version, Schritte zum Nachstellen, mögliche Auswirkung.

VereinOS wird ehrenamtlich von einem Maintainer betreut. Den Eingang bestätigen wir in der Regel innerhalb einer Woche und melden uns dann mit einer Einschätzung und einem Zeitplan. Behoben wird nach Schwere, ernste Lücken zuerst; feste Fristen können wir nicht garantieren. Das trägt trotzdem, weil Lücken koordiniert offengelegt werden, Sicherheitsupdates getrennt von Funktionsupdates erscheinen und Updates einen Rückweg zur vorigen Version haben.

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

### Schlüsselwechsel und Widerruf

- **Planmäßiger Wechsel:** Pull Request auf `packaging/allowed_signers` (neue Zeile rein, alte raus), gemergt vor dem nächsten Tag; der neue Fingerabdruck steht dann hier und in den Release-Notizen. Ältere Releases bleiben prüfbar, weil die Anleitung `allowed_signers` vom jeweiligen Tag lädt.
- **Ablaufdatum (optional):** Eine Zeile kann `valid-before="JJJJMMTT"` tragen (`namespaces="vereinos-release,vereinos-catalog",valid-before="…"`). Signaturen enthalten keine Zeit; `ssh-keygen -Y verify` nimmt den Schlüssel nach diesem Datum nicht mehr an, auch nicht für ältere Releases, deren Tag diese Zeile enthält. Das begrenzt, wie lange ein unbemerkt gestohlener Schlüssel nützt, verlangt aber einen Wechsel und neue Signaturen vor dem Datum. Derzeit ist keins gesetzt. `vos-supervisor` nimmt eine Zeile mit `valid-before` für den [signierten Modul-Katalog](docs/supervisor-schnittstelle.md#signierter-katalog) nicht an (sie fällt mit Log weg): Mit Ablaufdatum gibt es keinen signierten Katalog, bis der Supervisor Ablaufdaten selbst prüft.
- **Kompromittierter Schlüssel:** Er kommt sofort aus `allowed_signers` heraus und hier unter „Widerrufene Schlüssel“ mit Fingerabdruck, Datum und betroffenen Versionen. Wichtig: Ältere Tags enthalten die alte `allowed_signers` und erlauben den Schlüssel weiter; wer ihn gestohlen hat, könnte damit gefälschte `SHA256SUMS` für alte Versionen signieren. Deshalb werden alle noch unterstützten Releases mit dem neuen Schlüssel neu signiert (`scripts/release-sign`, neue `SHA256SUMS.sig`); deren Signatur prüft man dann mit `allowed_signers` von `main` statt vom alten Tag (die Release-Notizen nennen das). Wer eine Signatur prüft, gleicht den Fingerabdruck in der Meldung von `ssh-keygen -Y verify` mit dieser Liste ab: Steht er hier als widerrufen, nichts installieren.

Widerrufene Schlüssel: keine.
