# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Zugriff: Die neuen Routen `ROLES_PATH/neu` und `ROLES_PATH/:id` stehen in der Oberfläche unter `RequireRight core.roles.write`. Maßgeblich bleibt der Server: `CreateRole`, `SetRights` und `ApplyDefinitionsFrom` prüfen weiter `mayManage` gegen die vollständige Rechtemenge, mitgewählte Voraussetzungen eingeschlossen (roles.go:345/431/562/592). Voraussetzungen verleihen nichts, `HasRight`, admin und `Explicit` sind unverändert (access.go).
- Regel „keine neue Lücke“: `old` ist bei `SetRights` die in der Transaktion gelesene Rolle. Bei `ApplyDefinitionsFrom` sind es die vom Client gesendeten `FromRights`, aber `updateIn` verlangt `slices.Equal(role.Rights, c.FromRights)` (sonst `ErrChanged`). Ein gefälschtes `from_rights` öffnet also keine Lücke. `checkRights` behält die bisherige `unknown_right`-Logik.
- Vorgeschlagene Rollen (rolehints.go): `withRequirements` ergänzt nur Rechte aus dem Katalog. Die Voraussetzungen eines Modul-Rechts sind per `Validate` bzw. `ParseInstalled` auf eigene Rechte beschränkt. Die Übernahme läuft weiter durch `ApplyDefinitionsFrom` mit `mayManage`. `sameRights` vergleicht wie bisher mit dem Manifest.
- Modulgrenze: `validateRightRequires` lehnt fremde Rechte, Kern-Rechte, Selbstbezug, Doppelte, mehr als 8 und Zyklen ab. `ParseInstalled` lässt ein fehlerhaftes Feld komplett weg, sodass Katalog und Kernstart weiterlaufen. Ein Modul kann keine Kern-Rechte verknüpfen und den Kern-Namensraum nicht beeinflussen.
- Begrenzte Rechenzeit: `missingRequirement` ist nicht rekursiv. `WithRequirements` endet auch bei einem Zyklus, weil `!slices.Contains(out, q)` gilt. Die Tiefensuche in `Validate` markiert besuchte Knoten. Die Gesamtgröße begrenzen die bestehenden Grenzen der Rechte und `MaxRightRequires`.
- Eingaben und Ausgaben: `requires` in `GET /api/v1/roles/rights` ist eine reine Katalogangabe ohne Vereins- oder Personendaten. Die Pfade in der Oberfläche nutzen `encodeURIComponent` (lib/roles.ts). Es gibt kein `dangerouslySetInnerHTML`. Die Fehlercodes werden als Text angezeigt, ohne Interna.
- Transport: `missing_requirement` wird zu `409` mit festem Code. Es gibt keine automatische Ergänzung, also keine Rechteausweitung über eine Stand-Datei.
- Lieferkette: keine neuen Go- oder npm-Abhängigkeiten. Ohne den entfernten Pin für `imkerei` scheitert die Installation (`not_pinned`) und wird nicht ohne Pin ausgeführt.
- DSGVO, Geheimnisse, Logs: Es kommen keine neuen personenbezogenen Daten hinzu. Das Audit bleibt bei den bestehenden Pfaden, und es gibt keine neuen Log-Ausgaben mit Personendaten. Schlüssel und Zufallsquellen sind nicht betroffen.
- Härtung: keine Änderungen an Headern, CSP oder Containern. Laut build.md meldet browsercheck keine CSP-Fehler.
- Tests: `go test` für roles, manifest, modules, access und transport sind grün.
Urteil: OK
