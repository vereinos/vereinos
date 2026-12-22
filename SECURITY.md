# Sicherheit

## Lücken melden

Bitte **nicht** als öffentliches Issue. Stattdessen eine E-Mail an **kontakt@vereinos.org**.

Hilfreich: betroffene Version, Schritte zum Nachstellen, mögliche Auswirkung.

VereinOS wird ehrenamtlich von einem Maintainer betreut. Den Eingang bestätigen wir in der Regel innerhalb einer Woche und melden uns dann mit einer Einschätzung und einem Zeitplan. Behoben wird nach Schwere, ernste Lücken zuerst, mit Zielfristen je Stufe (unten); garantieren kann ein einzelner Maintainer sie nicht. Dazu kommt: Lücken werden koordiniert offengelegt, Sicherheitsupdates des Kerns erscheinen getrennt von Funktionsupdates (zu Modulen siehe unten), und Updates haben einen Rückweg zur vorigen Version.

## Unterstützte Versionen

Der Kern erscheint etwa zweimal im Jahr als Release (`YYYY.M.0`, `M` ist der Monat des Erscheinens, zum Beispiel `2027.5.0`), Sicherheitsupdates zählen die letzte Stelle hoch (`2027.5.1`). Sie erscheinen getrennt von Funktionsupdates, damit sie ohne weitere Änderungen eingespielt werden können. Module erscheinen unabhängig davon über den signierten Katalog.

- **Neueste Linie:** alle Sicherheitsupdates.
- **Vorige Linie:** nach Erscheinen der neuen noch 3 Monate Sicherheitsupdates der Stufen kritisch und hoch für das Kern-Paket.
- **Ältere Linien:** keine.
- **Übergang:** Bis zum Erscheinen von „Umsteigen“ ist 2026.12 die neueste Linie; sie bekommt Sicherheitsupdates bis 3 Monate nach dem Schnittstellen-Release, weil Vereine „Umsteigen“ überspringen dürfen. `2026.12.6` ist die einmalige Ausnahme vom Zyklus: ein Umbau vor der Verbreitung, kein reines Sicherheitsupdate ([Versionen](docs/versionen.md#wunschliste-und-zyklus)). Sicherheitsupdates danach (`2026.12.7` usw.) beheben wieder nur die Lücke.

Ein Katalog nennt je Modul nur eine Version: Eine Sicherheitskorrektur für ein Modul kommt mit seiner nächsten Version, zusammen mit den Funktionen seit der letzten. Auf der vorigen Linie kommt sie nur an, solange diese Modulversion ohne neueren Kern läuft, sonst erst mit dem Kern-Update.

| Stufe | Wann | Ziel ab bestätigter Einstufung |
| --- | --- | --- |
| Kritisch | CVSS 4.0 ≥ 9,0 oder aktiv ausgenutzt | Sicherheitsupdate in höchstens 72 Stunden |
| Hoch | CVSS 7,0–8,9, oder Unbefugte können Mitgliederdaten lesen oder ändern, Rechte ausweiten oder Code auf dem Server ausführen | Sicherheitsupdate in höchstens 7 Tagen |
| Mittel, niedrig | alles andere | nächstes Halbjahres-Release |

Die Fristen sind Ziele, keine Garantie. Lücken in Abhängigkeiten werden nach ihrer Wirkung in VereinOS eingestuft. Einzelheiten und Begründungen: [Versionen, Zyklus und Sicherheitsupdates](docs/versionen.md).

## Cyber Resilience Act

VereinOS richtet sich nach der Verordnung (EU) 2024/2847:

- koordinierte Offenlegung über diese Datei;
- SBOM (CycloneDX) je Programm in jedem Release und unter `/sbom.cdx.json` in jedem Modul-Image; signierte `SHA256SUMS` je Release (siehe unten); signierte Images sind im Aufbau (siehe `factory/backlog.md`);
- aktiv ausgenutzte Lücken werden über die ENISA-Meldeplattform gemeldet, sobald die Pflichten für Open-Source-Stewards gelten (11.12.2027).

## Release-Signatur

`SHA256SUMS` jedes Release ist mit dem Release-Schlüssel des Maintainers signiert (`SHA256SUMS.sig`, OpenSSH, Namensraum `vereinos-release`). Erlaubte Schlüssel stehen in [`packaging/allowed_signers`](packaging/allowed_signers); prüfen wie in [docs/installation.md](docs/installation.md#selbst-prüfen-ausführlicher-weg). Fingerabdruck des aktuellen Schlüssels (Ed25519):

```
SHA256:Y5a25cbBI8cWEgqUt4rG6qW1/uMIYf9FIVVLKOgzcxE
```

### Ersatzschlüssel

Ab 2026.12.6 steht in `allowed_signers` ein zweiter Schlüssel, der getrennt und offline aufbewahrt wird. Er signiert nur, wenn der Release-Schlüssel verloren ist oder gestohlen wurde; die Release-Notizen und dieser Abschnitt nennen das dann. Installationen ab 2026.12.6 vertrauen ihm schon und brauchen dafür keinen Handgriff. Ohne einen solchen Hinweis gehört eine Signatur mit ihm gemeldet und nichts installiert. Fingerabdruck:

```
SHA256:sRanc6xLvoeJYvF/+29wMPofVtsR0ldigJeYNy0+Yx4
```

### Schlüsselwechsel und Widerruf

- **Planmäßiger Wechsel:** Pull Request auf `packaging/allowed_signers` (neue Zeile rein, alte raus), gemergt vor dem nächsten Tag; der neue Fingerabdruck steht dann hier und in den Release-Notizen. Ältere Releases bleiben prüfbar, weil die Anleitung `allowed_signers` vom jeweiligen Tag lädt.
- **Ablaufdatum (optional):** Eine Zeile kann `valid-before="JJJJMMTT"` tragen (`namespaces="vereinos-release,vereinos-catalog",valid-before="…"`). Signaturen enthalten keine Zeit; `ssh-keygen -Y verify` nimmt den Schlüssel nach diesem Datum nicht mehr an, auch nicht für ältere Releases, deren Tag diese Zeile enthält. Das begrenzt, wie lange ein unbemerkt gestohlener Schlüssel nützt, verlangt aber einen Wechsel und neue Signaturen vor dem Datum. Derzeit ist keins gesetzt. `vos-supervisor` nimmt eine Zeile mit `valid-before` für den [signierten Modul-Katalog](docs/supervisor-schnittstelle.md#signierter-katalog) nicht an (sie fällt mit Log weg): Mit Ablaufdatum gibt es keinen signierten Katalog, bis der Supervisor Ablaufdaten selbst prüft.
- **Kompromittierter Schlüssel:** Er kommt sofort aus `allowed_signers` heraus und hier unter „Widerrufene Schlüssel“ mit Fingerabdruck, Datum und betroffenen Versionen. Wichtig: Ältere Tags enthalten die alte `allowed_signers` und erlauben den Schlüssel weiter; wer ihn gestohlen hat, könnte damit gefälschte `SHA256SUMS` für alte Versionen signieren. Deshalb werden alle noch unterstützten Releases mit dem neuen Schlüssel neu signiert (`scripts/release-sign`, neue `SHA256SUMS.sig`); deren Signatur prüft man dann mit `allowed_signers` von `main` statt vom alten Tag (die Release-Notizen nennen das). Wer eine Signatur prüft, gleicht den Fingerabdruck in der Meldung von `ssh-keygen -Y verify` mit dieser Liste ab: Steht er hier als widerrufen, nichts installieren.

Widerrufene Schlüssel: keine.
