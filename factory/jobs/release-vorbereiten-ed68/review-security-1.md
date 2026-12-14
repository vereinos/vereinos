# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Leeres `packaging/module-images.json` (`{}`) im Release: `scripts/release` überschreibt die Datei im Arbeitsbaum mit den frisch gebauten Pins (`write-pins` → `cp` nach `$work/src/packaging/module-images.json`, Z. 216–219). `write-pins` bricht ab, wenn ein freigegebenes Modul mit `image` keinen Digest hat. Ein leerer Stand im Checkout kann also kein Paket ohne Pins für chat, imkerei oder finanzen erzeugen. Belegt durch `dist/2026.12.0-unpublished/module-images.json` in build.md (fünf Pins, darunter finanzen 2026.11.78).
- Leeres `module-images.json` bei `catalog-sign`: Die Schleife überspringt nur `{`, `}` und `{}`, danach endet das Skript mit `nothing "... pins no module"` (Exit 2). Es signiert keinen Katalog und keinen Katalog ohne Pins. Ins signierte Manifest kommen nur Module mit gültiger Pin-Zeile, deren Version zu `module.json` passt und die nicht in `unreleased-modules` stehen.
- Paket, das zwischen den Releases direkt aus `main` gebaut wird (`write-catalog`): Für chat, imkerei und finanzen fehlt dann `image.json`. Der Supervisor lehnt das ab: `not_pinned` in `supervisor.go:493`, `update.go:250` und `transport.go:187`. Ohne Pin wird nur mit `--no-pull` (Entwicklung) installiert. Die Pin-Prüfung lässt sich so nicht umgehen, es geht nur Verfügbarkeit verloren.
- Finanzen freigegeben: `write-pins`, `write-catalog` und `catalog-sign` lehnen weiter jeden Pin für Module ab, die noch in `unreleased-modules` stehen. finanzen bekommt seinen Pin nur über den Release-Bau, nicht von Hand. `packaging`-Tests sind grün (`go test ./packaging/`).
- Versionssprung chat 2026.11.10 und imkerei 2026.11.21: Veröffentlichte Tags werden nicht verschoben, denn `scripts/release` bricht bei abweichendem Digest vor dem Push ab. Bereits verteilte Pakete und signierte Kataloge mit chat 2026.11.9 und imkerei 2026.11.20 bleiben für sich gültig gepinnt.
- `catalogsign_test.go`: Die Änderung betrifft nur den Test. `git show` läuft mit festen Pfaden auf dem Commit des lokalen Floor-Tags, Shell und Benutzereingaben sind nicht beteiligt. Die Prüflogik von `catalog-sign` ändert sich nicht.
- Keine neuen Abhängigkeiten, keine Geheimnisse, keine personenbezogenen Daten, keine neuen Endpunkte oder Modulrechte im Diff.
Urteil: OK
