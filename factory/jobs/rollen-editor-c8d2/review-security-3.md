# Security-Review Runde 3
## Befunde
Keine.

## Ohne Befund geprüft
- Umfang von `ParseInstalled` (`core/internal/manifest/manifest.go`): Vor dem unveränderten `Validate` entfernt `dropInvalidLabels` nur Namen. Gemeint sind `name` (gegen `validLabel`) und Einträge in `provides.right_names` (gegen `checkRightName`). Alle anderen Regeln gelten weiter hart: `DisallowUnknownFields`, ID, Version, Image, Rechte, Rechte-Präfix, Permissions, Ingress, Datenbank, Zähler, Benachrichtigungen. Ein fehlendes oder leeres `en` blieb hart, so war es schon auf `main`. Weich ist damit genau die Regel, die dieser Job neu eingeführt hat (`main` prüfte nur `en != ""`). Fällt ein Rechtename weg, ändert sich nur die Anzeige: `provides.rights` bleibt unberührt, es entsteht also kein zusätzliches Recht. Der Fallback `{"en": <ID>}` besteht `validLabel`, weil die ID-Regel greift.
- Eingangswege bleiben streng mit `manifest.Parse`/`Load`: Katalog (`supervisor/catalog.go:199`), signierter Katalog (`signedcatalog.go:186`), `installFromManifest` (`supervisor.go:481`), Modul-Jobs (`modules/jobs.go:527`), Update anwenden (`modules/updates.go:240`), `vos module validate` (`cmd/vos/main.go:243`), `vos-core oidc-client set` (`oidc_client.go:96`) und `vos-testcore`. Beim Speichern prüfen `SetClientTx`/`SetManifestTx` weiter mit `Validate`.
- Update/Transport/Katalog-Angebot: `ParseInstalled` liest nur das *alte* gespeicherte Manifest. Das neue kommt aus dem streng geprüften Katalogeintrag. `sameProvides` vergleicht `Provides` einschließlich `RightNames`. Ein weggefallener alter Rechtename kann daher höchstens zusätzlich eine Zustimmung verlangen, aber keine umgehen. Der Byte-Vergleich bei gleicher Version (`update.go:273`) arbeitet auf den Rohdaten und ist nicht betroffen.
- Entfernte Namen werden nicht angezeigt: Alle Leser des gespeicherten Manifests (oidc `ClientManifests`/`scanClient`, ingress `Load`/`setTx`, Supervisor `status`/`refresh`/`backup`/`update`/`transport`/`catalog`) erhalten das bereinigte Objekt. `checkCountersFree` liest nur `provides.counters`. `CatalogPrevious` enthält keine Namen. Kein Endpunkt gibt das rohe gespeicherte Manifest aus. Die Rollen-Gruppe hat beim Fallback-Namen keinen Namen (`roles/catalog.go`).
- Logs: Die Warnung in `ClientManifests` nennt nur die Client-ID und die Feldnamen (`name`, `provides.right_names`), nicht die Inhalte. Die Supervisor-Pfade fallen still zurück.
- Tests: `go test` für manifest, roles, oidc, ingress, supervisor und cmd/vos-core ist grün. Abgedeckt sind die harten Fehler sowie die Ablehnung durch `Parse` und `SetClient`.
- Keine neuen Abhängigkeiten, keine Änderungen an Zugriffsprüfung, Härtung oder Geheimnissen.

Urteil: OK
