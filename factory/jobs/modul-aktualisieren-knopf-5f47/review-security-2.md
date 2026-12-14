# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Behebung security 1 aus Runde 1: `manifest.Validate` (core/internal/manifest/manifest.go:311-316) lehnt doppelte `permissions` jetzt ab, mit derselben Meldung wie bei `provides.rights`. `sdk/module.schema.json` hat dazu `uniqueItems`. Tests gibt es für `Parse`, das Schema und `oidc.SetClient`. Alle Wege, die Manifeste annehmen, laufen über `manifest.Parse`: Installation (`installFromManifest`), Katalog (`supervisor/catalog.go:178`, `signedcatalog.go:161`), `oidc-client set` und Update. Damit sind die Listen eindeutig, und `consentChanges` meldet „permissions“ nur noch, wenn sich die Menge wirklich ändert. Der Fall „Zustimmung ohne sichtbare Änderung“ kann nicht mehr eintreten.
- Bereits installiertes Modul mit doppeltem Recht: Jede Stelle, die ein gespeichertes Manifest neu liest, endet sicher geschlossen. Nichts erweitert Rechte, nichts läuft in einen Absturz:
  - Kern-Start und `reloadModules`: `oidc.ClientManifests` warnt und überspringt das Manifest (clients.go:377-380). Der Start bricht nicht ab. Der Rollenkatalog enthält die Rechte des Moduls dann nicht. `roles.SetCatalog` und `roles.New` löschen dabei keine gespeicherten Rollenrechte (roles.go:164-173), es gehen also keine Daten verloren.
  - OIDC: `scanClient` lässt `Manifest` auf nil, `getClient` gibt `ErrUnknownClient` zurück. Über das Modul kann sich niemand anmelden, und es bekommt kein Token mit Rechten.
  - Ingress: `ingress.Load` liefert die Oberfläche nicht aus und warnt (routes.go:272-276). `ingress set` lehnt mit `ErrNoIngress` ab.
  - Supervisor: Der Status zeigt keinen Namen (status.go:198). Der Katalog bietet kein Update an (catalog.go:334-340). `update` und `transport` brechen mit „stored module.json does not validate“ ab, bevor Docker oder Backups angefasst werden. `backup --all` überspringt ein SQLite-Modul mit Warnung, `backup <id>` endet mit Fehler.
  - Die Logzeilen nennen nur Modul- bzw. Client-ID, keine Werte.
  - Folge für die Verfügbarkeit: Ein solches Modul wäre gesperrt, bis jemand Hand anlegt. Es gibt keinen Weg über ein Update, weil das alte Manifest nicht mehr gültig ist. Einen konkreten Fall gibt es aber nicht. Die Manifeste im Repo (`modules/chat`, `modules/imkerei`) haben keine doppelten Rechte, Katalog-Manifeste kommen signiert von VereinOS, und es gibt noch kein Release (keine Tags). Darum kein Befund. Das ist dieselbe Lage wie bei der früheren Prüfung auf doppelte `provides.rights`.
- Entfernter `database`-Filter in `updateModule` (web/app/src/lib/modules.ts:429): unbedenklich.
  - `database` steht in `consentChanges` nur, wenn sich die Datenbank ändert. Genau dann steht es auch in `unsupportedChanges`.
  - Der Kern lehnt `database` in `consent` mit `409 update_unsupported` ab (`checkConsent`, manage.go:386-404). Doppelte oder unbekannte Einträge lehnt er mit 400 ab.
  - Der Supervisor prüft in `checkChanges` (update.go:352-355) zuerst `unsupportedChanges`, unabhängig davon, was in `consent` steht. Danach verlangt er, dass `consent` genau der eigenen Liste entspricht.
  - Eine Zustimmung kann also weder eine Datenbankänderung freischalten noch einer Änderung gelten, die die Seite nicht zeigt. Bei `unsupported` zeigt der Dialog keinen Bestätigungsknopf.
- Zugriff: An den Routen ändert sich in dieser Runde nichts. Katalog und Update bleiben hinter `core.modules.manage`, das Update zusätzlich mit frischer Bestätigung.
- Die neuen Knöpfe im Dialog („Jetzt nicht“ beim unmöglichen Update) speichern nur pro Gerät in `localStorage` und senden keinen Request.
- Keine neuen Abhängigkeiten, keine Geheimnisse, keine personenbezogenen Daten im Diff.

Urteil: OK
