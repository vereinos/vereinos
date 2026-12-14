# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (release-sign fail-open) ist behoben. `scripts/release-sign:46-52` bricht jetzt mit Exit 1 ab, wenn `BUILDINFO` fehlt oder keine Zeile enthält, die genau `Module-Images: published` lautet (`grep -qx`). Das geschieht vor der Prüfung von `signers`/`ssh-keygen` und vor jedem Signaturschritt. `published-ish` und eine fehlende Zeile werden abgelehnt. Testfälle „without BUILDINFO“, „without Module-Images line“ und „Module-Images line not exact“ sind in `packaging/signing_test.go` vorhanden. Standardmäßig schreiben die Tests `published`, deshalb prüfen die übrigen Fälle weiter das, wofür sie gedacht sind.
- Befund 2 aus Runde 1 (`not found` zu grob) ist behoben. `tag_missing` in `scripts/release:99-105` vergleicht ganze Zeilen exakt (`ERROR: <ref>: not found` bzw. `<ref>: not found`). `manifest unknown` und `name unknown` zählen nur, wenn die Zeile `<ref>: ` enthält. Die Referenz geht als awk-Variable und als Literal in die Prüfung (`==`/`index`), wird also nicht als Regex ausgewertet. Backslash-Escapes von `awk -v` spielen keine Rolle, weil Image und Version aus `module.json` per Schema eingeschränkt sind. Ein „not found“ vom Credential-Helper, Netzfehler, unauthorized und fremde Referenzen führen weiter zum Abbruch. `TestReleaseTagMissing` testet die Funktion direkt aus dem Skript.
- `BUILDINFO` steht in `SHA256SUMS` (`scripts/release:285`) und ist damit mitsigniert.
- `./scripts/go-run go test ./packaging/` ist grün. Neue Abhängigkeiten, Zugangsdaten oder personenbezogene Daten kommen nicht hinzu.

Urteil: OK
