## Runde 1
Status: FERTIG
Commits: c26d8c9 roles: role editor in the UI with named module rights
Geändert:
- `core/internal/manifest/manifest.go`: neues Feld `provides.right_names` mit `validateRightNames` (Schlüssel in `provides.rights`, `de`+`en` Pflicht, nur diese Sprachen, 1–64 Zeichen, keine Steuer- und Formatzeichen (Cf)).
- `core/internal/manifest/rightnames_test.go`: Tabellentest Kern + Abgleich mit dem Schema (Fälle, die ein Schema nicht sehen kann – unbekanntes Recht, Formatzeichen –, nur gegen den Kern).
- `sdk/module.schema.json`: `right_names` (propertyNames wie Rechte, `de`/`en` 1–64, Steuerzeichen per Pattern).
- `modules/imkerei/module.json`: Namen für die drei Rechte; **Version nicht erhöht** – `./scripts/check` verlangt es nicht, und `packaging/pins_test.go` erwartet die gepinnte Version 2026.11.5 (eine Erhöhung würde den Test brechen).
- `core/internal/roles/catalog.go`: `Group`/`GroupRight`, `Catalog.Groups()` (tiefe Kopie, Module ohne Rechte bekommen keine Gruppe).
- `core/internal/roles/http.go`: `GET …/rights` liefert zusätzlich `groups`, `rights` unverändert; `name` fehlt ohne Namen (omitempty).
- `core/internal/roles/{catalog,http}_test.go`: Gruppen, Kopie, Reihenfolge, Recht ohne Namen, 403 ohne Recht; bestehender Fehlerfall um `RightNames = nil` ergänzt.
- `web/app/src/lib/roles.ts`: `listRightGroups`, `createRole`, `renameRole`, `setRoleRights`, `deleteRole`, `suggestRoleId`, `rightsGrantable`, `localText`.
- `web/app/src/components/role-editor.tsx` (neu): Dialog Anlegen/Rechte bearbeiten, `roleProblem` (Fehler → i18n), `useRoleWrite` (useReauth + Fehler), `RightLabel`.
- `web/app/src/components/role-dialogs.tsx` (neu): Umbenennen, Löschen (Zahl der Konten, Fokus Abbrechen, Warnung bei eigener Rolle).
- `web/app/src/pages/roles.tsx`: Knöpfe mit `core.roles.write`, Modul-Rechte mit Namen, eigene Rechte aus `rolesOf(self)` geschnitten mit dem Katalog, Neuladen eigener Rechte nach Änderung/Löschen einer eigenen Rolle, Hilfe-Link.
- `web/app/src/test/roles.ts`: Test-API kennt Katalog mit `groups` und POST/PATCH/PUT rights/DELETE samt Hook `change`.
- Tests: `pages/roles-editor.test.tsx` (neu, AK 4–10 + Übersetzungen de/en), `pages/roles.test.tsx`, `lib/roles.test.ts`.
- `locales/de.json`, `locales/en.json`: alle neuen Texte; `roles.list.builtin` heißt jetzt „Eingebaut – alle Rechte“.
- `docs/hilfe/{de,en}/rollen.md` (neu, IDs `anlegen`, `rechte`, `ausweitung`, `loeschen`), `docs/hilfe/hilfe_test.go`, `lib/help.ts` (`HELP_PAGES`).
- `docs/rollen.md` (Lücke geschlossen, API mit `groups`, Abschnitt „In der Oberfläche“), `sdk/pflicht-endpunkte.md` (Abschnitt „Namen der Rechte“), `docs/architektur.md` (Verweis), `docs/browserpruefung.md` + `web/e2e/flows/core/rollen.spec.ts` (Test „Rollen-Editor“).
Prüfungen: ./scripts/check – grün (`# skipped 0`). `./scripts/browsercheck --core --flow core/rollen` – grün, Exit 0, 4/4 (360 px/Desktop, hell/dunkel; einziger Hinweis: axe „color-contrast ungeprüft“ im Lösch-Dialog, kein Befund).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichung `rightsGrantable`:** Für `admin` ist jedes Recht wählbar, auch `core.mcp.use`. Die Spec nennt als eigene Rechte für admin „alle außer den expliziten“, aber der Kern (`grants.mayManage`) erlaubt admin jedes Recht – und `core.mcp.use` bekommt admin nur über eine Rolle, die admin selbst anlegen können muss. `hasRight` bleibt für Anzeige der eigenen Rechte unverändert.
- **Abweichung „Rechte bearbeiten“:** ist wie Umbenennen/Löschen deaktiviert (mit Grund), wenn `mayManage` falsch ist – der Kern lehnt `PUT …/rights` dann immer mit 403 ab.
- Eigene Rechte werden mit dem Katalog geschnitten (wie `grantsOf` im Kern), damit gespeicherte Rechte entfernter Module nicht als „gehalten“ gelten.
- `suggestRoleId`: zusätzlich zur Spec fallen andere Akzente weg (é→e statt `-`), führende Ziffern wandern ans Ende („2. Vorsitz“ → `vorsitz-2`), „Rights“ → `rights-role`.
- Checkboxen fremder Rechte nutzen natives `disabled` (wie in der Spec), Knöpfe auf den Karten `aria-disabled` + `aria-describedby` (Muster der Kontenseite).
- Die Speichern-Leiste ist `sticky` im scrollenden Dialog (Screenshots in `.cache/browsercheck/20261116T154717Z`).
- Für den späteren Merge mit imkerei-ernte-3a-ii: an `modules/imkerei/module.json` nur der Block `right_names` nach `rights`.

## Runde 2
Status: FERTIG
Commits: 1126e9f roles: bump imkerei, check module names, show module right ids
Geändert:
- `modules/imkerei/module.json`: Version 2026.11.6 (Orchestrator-Festlegung, gleiche Zielversion wie imkerei-ernte-3a-ii), weil `module.json` Bau-Eingabe ist und `scripts/release` bei geändertem Digest einer veröffentlichten Version abbricht.
- `packaging/module-images.json`: imkerei-Pin entfernt, bis 2026.11.6 veröffentlicht ist (CONTRIBUTING, „Wann die Modulversion steigt“; wie e7fc302); `pins_test.go` bleibt so grün.
- `modules/imkerei/internal/api/mcptool_test.go`: erwartete Version 2026.11.6 (README/Dockerfile nennen 2026.11.5 nicht).
- `core/internal/manifest/manifest.go`: neues `validLabel` (nicht nur Leerzeichen per `strings.TrimSpace`, `validName`, kein Cf) für `right_names` und jetzt auch für `name` in jeder Sprache (1–64); „en“ bleibt Pflicht.
- `core/internal/manifest/rightnames_test.go`: Tabelle heißt `nameCases`, neu: nur Leerzeichen, nur NBSP/U+3000 (nur Kern, siehe unten), Leerzeichen am Rand gültig, Modulname 64/65 Zeichen, andere Sprache, ohne en, leer, nur Leerzeichen, Steuer- und Formatzeichen („Verein‮ (Kern)“).
- `sdk/module.schema.json`: `name` mit `minLength`/`maxLength`/Pattern wie `right_names`; beide Pattern verlangen ein Zeichen, das kein Leerraum ist.
- `core/internal/roles/http.go`: `len(catGroups)` aus `cat.Groups()` statt privatem Feld.
- `web/app/src/components/role-editor.tsx`: benannte Modul-Rechte zeigen die Kennung als zweite Zeile (`<code>`, klein) – im Editor und in den Rollenkarten (`RightLabel`); Kern-Rechte unverändert; Gruppenüberschrift „<Name> (Modul <id>)“.
- `web/app/src/locales/{de,en}.json`: `roles.editor.moduleGroup`.
- `web/app/src/pages/roles{,-editor}.test.tsx`: Kennung unter dem Namen, keine Kennung bei Kern-Rechten, neue Überschriften.
- `docs/rollen.md`, `sdk/pflicht-endpunkte.md`: Regel für Modulnamen und „nicht nur Leerzeichen“, Anzeige der Kennungen.
Prüfungen: ./scripts/check – grün (`# skipped 0`). `./scripts/browsercheck --core --flow core/rollen` – grün, Exit 0, 4/4 (Hinweis axe ungeprüft 1 wie in Runde 1).
Review-Punkte:
- Code 1 [hoch] Version/Pin: behoben (2026.11.6, Pin entfernt). Der Hinweis aus Runde 1 („keine Erhöhung nötig“) war falsch, Mechanismus ist der Digest-Check in `scripts/release`.
- Code 2 [niedrig] `len(cat.groups)`: behoben.
- Security 1 [niedrig] Modulname: behoben (Regel wie `right_names`, Modul-Kennung in der Gruppenüberschrift). Bestehende Manifeste chat und imkerei bleiben gültig (`./scripts/check` validiert `modules/*/module.json`).
- Security 2 [niedrig] Namen nur aus Leerzeichen, Kennung bei Modul-Rechten: behoben (Ablehnung, Kennung als Zweitzeile).
- UI 1/2, UX 1–3 [niedrig]: nur zur Kenntnis bzw. keine Text-/Doku-Punkte (Icon, Zuklappen-Schnellzugriff, Fehlerhinweis-Konvention) – nicht geändert.
Hinweise für Reviewer:
- Schema vs. Kern bei Leerraum: Das Schema-Pattern nutzt `\s`; im Editor (ECMAScript) umfasst das Unicode-Leerraum, im Go-Abgleichstest nur ASCII. Der Fall „nur NBSP/U+3000“ ist deshalb nur gegen den Kern getestet (`schema: false`).
- Merge mit imkerei-ernte-3a-ii: beide Seiten setzen `version` auf 2026.11.6 und entfernen den imkerei-Pin; an `module.json` kommt von hier zusätzlich nur der Block `right_names`.

## Runde 3
Status: FERTIG
Commits: 07fc343 manifest: tolerate refused names in installed manifests
Geändert:
- `core/internal/manifest/manifest.go`: neues `ParseInstalled` für gespeicherte Manifeste. Es entfernt nur Namen, die gegen die neuen Regeln verstoßen (`validLabel` für `name`, alle Regeln für `provides.right_names`). Ist der englische Name betroffen, wird `name` zu `{"en": <ID>}`; eine andere Sprache entfällt einzeln, ein Rechtename entfällt ganz. Danach läuft das unveränderte `Validate`, und es meldet die betroffenen Felder ohne Inhalt. `Parse` bleibt streng. `checkRightName` ist aus `validateRightNames` herausgezogen, damit beide dieselbe Regel nutzen.
- `core/internal/oidc/clients.go`: `ClientManifests` (Kernstart und Reload) und `scanClient` nutzen `ParseInstalled`; `ClientManifests` warnt mit `client=<id> fields=[…]`, ohne die Namen. `SetClientTx`/`SetManifestTx` (Installation/Update) prüfen weiter streng mit `Validate`.
- `core/internal/ingress/routes.go`: `Load` und `Set` lesen das gespeicherte Manifest mit `ParseInstalled`. Ohne diese Änderung würde die Oberfläche eines solchen Moduls nicht mehr ausgeliefert.
- `core/internal/supervisor/{status,refresh,backup,update,transport,catalog}.go`: Die gespeicherte `module.json` (Name, Härtung, Datenbank, Vergleich mit dem bisherigen Manifest) wird mit `ParseInstalled` gelesen. Streng bleiben das Lesen des Katalogs (`catalog.go:199`, `signedcatalog.go`), `installFromManifest`, `modules/jobs.go` und `modules/updates.go` (Update anwenden).
- `core/internal/roles/catalog.go`: Ist der Name nur der Fallback `{"en": <ID>}`, hat die Gruppe keinen Namen. Die Oberfläche zeigt dann nur die Modul-ID statt „imkerei (Modul imkerei)“.
- Tests: `manifest/rightnames_test.go` `TestParseInstalled` deckt ab: Bidi-/zu langer en-Name, zu langer de-Name, Bidi-Rechtename, Rechtename zu unbekanntem Recht. Harte Fehler bleiben hart: leeres/fehlendes en, Version, fremdes Recht, unbekanntes Feld. Außerdem gilt: `Parse` lehnt genau dann ab, wenn Namen entfernt wurden. `cmd/vos-core/manifest_names_test.go` `TestStoredManifestWithRefusedNames` speichert Manifeste mit Bidi-Namen, zu langen Namen und zu langem Rechtenamen direkt in `oidc_clients`. Geprüft wird: Der Kern startet, Gruppe ohne Namen und Rechte ohne Namen (bzw. Modulname bleibt, wenn nur der Rechtename verstößt), Warnung ohne Inhalt, `reloadModules` ok, `manifest.Parse` und `oidc.SetClient` lehnen ab. `supervisor/storedname_test.go`: Der Name fällt auf die ID zurück. `roles/catalog_test.go`: Fallback-Name ergibt eine Gruppe ohne Namen.
- `docs/rollen.md`, `sdk/pflicht-endpunkte.md`: Verhalten bei vorher installierten Modulen.
Prüfungen: ./scripts/check – grün (`# skipped 0`). Im ersten Lauf schlug ein Test der imkerei-Oberfläche fehl (`src/batch.test.tsx`, Label nicht gefunden, unter Last). In dieser Runde ist an `web/` nichts geändert. Einzeln lief der Test grün, der zweite Gesamtlauf war ganz grün. Vermutlich ein Zeitproblem, unabhängig von diesem Job.
Review-Punkte: Runde 2 hatte keine offenen Punkte (beide Urteile OK). Umgesetzt ist der Stabilitätshinweis aus `review-security-2.md` (Auftrag des Orchestrators).
Hinweise für Reviewer:
- Ausgangslage: Der Kern blockierte beim Start schon vorher nicht (`ClientManifests` und `fittingModules` lassen ungültige Module mit Warnung weg). Das Modul fiel dann aber ganz aus: keine Rechte im Katalog, keine Anmeldung, keine Oberfläche. Diesen Ausfall verhindert die Änderung.
- `right_names` konnte vor diesem Job nicht gespeichert sein (`DisallowUnknownFields`). Der weiche Pfad für Rechtenamen gibt es nur der Vollständigkeit halber.
- Weich sind nur die neuen Regeln. Ein leerer oder fehlender englischer Name war schon vorher ein Fehler und bleibt einer.
- Gewarnt wird nur im Kern (`ClientManifests`, Start und Reload). Die Supervisor-Pfade fallen still auf die ID zurück, weil z. B. `status` oft läuft.
