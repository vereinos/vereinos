# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- security-1 [niedrig] Bindung an die gesehene Fassung: behoben in feefb5b. Jeder `apply`-Eintrag muss `rights` tragen (`*[]string`, fehlt das Feld oder ist es `null`, folgt 400 `invalid_request`, core/internal/modules/rolehints.go:191). Weichen die Rechte als Menge von `hint.Rights` des installierten Manifests ab, folgt 409 `changed` (rolehints.go:219, `sameRights` mit Sortieren und Compact auf Kopien). Ein Client kann die Bindung also nicht durch Weglassen umgehen. Bei `[]` ist die Menge nie gleich, weil ein Vorschlag mindestens 1 Recht hat, also ebenfalls 409.
- Die Prüfung läuft in der Schleife vor `ApplyDefinitionsFrom`, ein Abbruch schreibt deshalb nichts. Das deckt `TestRoleHintsUpdatedBetweenPreviewAndApply` ab: Nach dem Manifest-Wechsel mit einem zusätzlichen Recht bleiben Rollen, Zuweisungszahlen und Prüfprotokoll unverändert. Mit den neuen Rechten in anderer Reihenfolge folgt 204.
- Die Rechte aus der Anfrage dienen nur dem Vergleich. Geschrieben werden weiter `toRights(hint.Rights)` aus dem installierten Manifest. Die Anfrage kann also keine Rechte einbringen.
- Dass ein geänderter Name kein Konflikt ist, ist sicherheitlich unkritisch. Der Name kommt aus dem Manifest, wird nur beim Anlegen genutzt und gibt keine Rechte.
- Oberfläche: `roleHintChoices` schickt `h.rights` des Katalogeintrags mit. Nach 409 lädt die Seite den Katalog neu und zeigt den neuen Stand, bevor die Person erneut bestätigt.
- Umfang der Nacharbeit: Der Merge 1668335 berührt außerhalb von `factory/` keinen Code. Alle übrigen Punkte aus Runde 1 (Zugriff über `manage(true, …)`, Eskalationsregeln in der Transaktion, Eingabelimits, DSGVO, Lieferkette) sind unverändert. Es gibt keine neue Abhängigkeit.
- 4-KiB-Grenze des Bodys: Sie gilt weiter. Durch die zusätzlichen `rights` steigt die Größe je Eintrag leicht, für die realen Manifeste (Imkerei) bleibt der Body weit darunter. Ein Überlauf führt nur zu einer Ablehnung, also nicht zu einem Sicherheitsproblem.
- Tests: `go test` für `core/internal/modules`, `roles` und `manifest` ist grün.

Urteil: OK
