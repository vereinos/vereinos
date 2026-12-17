# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Diff `main...HEAD` (eb5ff0e39) betrifft nur Doku, Changelogs, Backlog und einen Kommentar in `templates/module/go.mod`. Bau-Eingaben außer den Modul-Protokollen sind unverändert: `module.json`, `packaging/`, `go.mod`/`go.sum` und `sdk/go.mod` haben keinen Diff, und alle fünf Manifeste stehen auf 2026.12.0.
- Sicherheitsangaben im Kern-Changelog: Der Abschnitt „Sicherheit“ ist unverändert und nennt keine Einzelheiten zur Ausnutzung (CSP-Obergrenze, Service Worker, 1xx, react-router). Der neue Abschnitt „Bitte beachten“ verweist nur darauf und wiederholt den Wortlaut nicht.
- Imkerei-Hinweis: Er stimmt mit `modules/imkerei/module.json` überein (`browser_origins` mit Kachel-Server und Nominatim) und mit dem Imkerei-Protokoll. Er sagt ehrlich, dass die Zustimmung zu den Browser-Zielen Pflicht bleibt. Ein stilles Update wird nicht versprochen.
- Kein Zurück auf 2026.12.5: Der bestehende Eintrag unter „Geändert“ (kein manueller Rückweg auf den Kern 2026.12.5 nach Modul-Updates) ist unverändert und passt zu „2026.12.5 ist überholt, Update empfohlen“. Nichts im neuen Text lädt zu einem Downgrade ein.
- SDK-Tag `sdk/v1.202612.0` existiert lokal auf 6409bbe99. Unter `sdk/` unterscheidet sich der Tag von HEAD nur in `sdk/pflicht-endpunkte.md` (Doku). `replace` in der Vorlage bleibt, und `@main` wird nur noch für Unveröffentlichtes empfohlen. Das senkt das Risiko für die Lieferkette, weil Anbieter einen festen Tag ziehen statt eines beweglichen Branches. Hinweis ohne Sicherheitsbezug: `git ls-remote` zeigt den Tag auf `origin` noch nicht. Ihn zu pushen ist ein Schritt des Maintainers vor dem Release, sonst schlägt `go get …@v1.202612.0` fehl.
- Nichts Privates: `fab scan` ohne Treffer, aber ohne `factory/scan-private.txt` im Worktree, also nur mit den allgemeinen Mustern. Ich habe den Diff zusätzlich von Hand gelesen: keine Namen, Hosts, Schlüssel oder Pins.
- Keine neuen Abhängigkeiten, keine Änderung an Zugriff, Modulgrenzen, Eingaben, Härtung oder DSGVO-Endpunkten.
Urteil: OK
