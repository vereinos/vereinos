# Build: Kern: Mitgliederverzeichnis für Module

## Runde 1
Status: FERTIG
Commits: 6941e28 Core: member directory for modules over the back channel
Geändert:
- `core/internal/memberdir/memberdir.go` (neu): Handler für `GET /api/v1/module/members`. Er prüft in der Reihenfolge der Spec: Pfad, `oidc.ModuleFrom`, Methode, Basic-Auth/`VerifyClient`, Berechtigung, Query. Er liest `SELECT id, display_name FROM accounts WHERE disabled_at IS NULL` in einer Abfrage, berechnet `sub` mit `Clients.Subject` und sortiert nach `sub`. ETag ist SHA-256 des Bodys, base64url, 16 Byte, in Anführungszeichen. `If-None-Match` wird schwach verglichen (auch `W/` und `*`) und ergibt dann 304. Cache-Control ist `private, no-cache` bei 200/304 und `no-store` bei Fehlern.
- `core/internal/memberdir/memberdir_test.go` (neu): Tests mit echtem `oidc.Provider` und echtem Store/Audit-Log, damit `Subject` und die Socket-Bindung von `VerifyClient` echt sind. Abgedeckt sind die Kriterien 1–7 und 9 sowie HEAD, leere Liste, 500 bei Fehler der Client-Prüfung, `New` ohne Pflichtangaben und eine Tabelle für `noneMatch`.
- `core/internal/manifest/manifest.go`: Konstante `MembersRead` statt des Literals in `CorePermissions`.
- `core/cmd/vos-core/memberdir_wiring.go` (neu): `newMemberDir(c)` mit `c.st` und `c.oidc`.
- `core/cmd/vos-core/backchannel.go`: Feld `backRoutes.members` und Eintrag `memberdir.Path` in der Allowlist von `newBackHandler`.
- `core/cmd/vos-core/main.go`: eine Zeile, `members: newMemberDir(c)` in `backRoutes`. Das ist nötig, weil `newHandler` den Rückweg baut. Im Haupt-Handler ist nichts eingehängt.
- `core/cmd/vos-core/memberdir_wiring_test.go` (neu): Kriterien 8 und 9 mit echtem Kern über Socket und TCP (`overBoth`). Geprüft werden 200 und 304 über den Rückweg, 403 für kasse, 401 bei fremdem Client am Socket und 404 am Haupt-Handler, sowohl mit Modul-Daten als auch mit Admin-Sitzung. Dazu zählt der Test die Prüfprotokoll-Einträge vorher und nachher und prüft das Log.
- `sdk/kern-erreichen.md`: Tabellenzeile und Abschnitt „Mitgliederverzeichnis“ (Antwort, ETag, höchstens alle 5 Minuten, Abgleich fehlender `sub`, Fehler).
- `docs/datenschutz/mitgliederverzeichnis.md` (neu): Verarbeitungsverzeichnis (Art. 6 Abs. 1 lit. f, Betroffene, Datenarten, Prüfprotokoll, Pflichten des Moduls).
- `docs/datenschutz/anmeldung.md`: ein Satz unter „Empfänger“.
Prüfungen: `./scripts/check` grün (web übersprungen, weil `node_modules` fehlt; die Oberfläche ist nicht geändert). Windows-Build per `docker run -e GOOS=windows golang:1-alpine go build ./...` und `go vet` der betroffenen Pakete grün.
Review-Punkte: keine (Runde 1)
Hinweise für Reviewer:
- Kriterium 8 gilt wie formuliert, eine Anpassung war nicht nötig. Für nicht eingehängte `/api/…`-Pfade fällt der Haupt-Handler auf `webui.Handler` zurück. Der behandelt `/api` und `/vos` als reserviert (`webui.reserved`) und antwortet `404` mit Klartext. Der Test prüft `404` und dass weder `members` noch ein Name im Body steht.
- Prüfreihenfolge: Ohne Rückweg kommt immer 404, auch bei POST. POST ohne Anmeldedaten ergibt 405. Ein Modul ohne Berechtigung bekommt mit `?since` 403. Ein falsches Secret mit `?since` ergibt 401. Auch ein leeres `?` (`ForceQuery`) ergibt 400.
- Logs: Ablehnungen stehen als `Warn` mit `module` (aus dem Socket, vertrauenswürdig), bei 401 zusätzlich `client=clientForLog(id)`, und `reason`. Erfolg steht als `Debug` mit `module`, `count` und `status`. Ohne Rückweg wird nur `reason=not_backchannel` geloggt.
- Kein `pace`-Floor wie bei den Kacheln: Die Antwortzeit hängt nur von der Zahl der aktiven Konten ab, nicht von einer Eingabe des Moduls.
- `clientForLog` ist eine kleine Kopie aus `tiles`, damit `memberdir` nicht von `tiles` abhängt.

Status: OK

## Runde 2
Status: FERTIG
Commits: 4a71491 OIDC: record granted core permissions in oidc.client_set
Geändert:
- `core/internal/oidc/clients.go`: `SetClientTx` schreibt über `clientSetDetails` zusätzlich das Detail `permissions`. Es enthält die Manifest-Permissions, sortiert, ohne Wiederholung und mit Komma verbunden. Das sind nur Kennungen aus `manifest.CorePermissions`, keine Personendaten.
- `core/internal/audit/audit.go`: `maxDetailValue` heißt jetzt `MaxDetailValue` und ist exportiert (128). So kann `oidc` die Grenze nutzen, ohne die Zahl zu kopieren.
- `core/internal/oidc/clients_test.go`: neuer Tabellentest `TestClientSetPermissions` mit den Fällen keine, `core.members.read`, Sortierung mit Doppelten und alle Kern-Berechtigungen. Er prüft das Detail im Eintrag `oidc.client_set`.
- `core/internal/memberdir/memberdir.go`: Paketkommentar angepasst (die Erteilung steht mit ihren Berechtigungen in `oidc.client_set`).
- `docs/datenschutz/mitgliederverzeichnis.md`, `sdk/kern-erreichen.md`, `docs/datenschutz/pruefprotokoll.md`, `docs/module-anmeldung.md`, `docs/datenschutz/anmeldung.md`: „mit dem Manifest“ heißt jetzt „Detail `permissions`“. Nachweis und Entzug sind beschrieben: Fehlt die Berechtigung in einem späteren `oidc.client_set` oder kommt `oidc.client_remove`, endet sie dort. Die Detail-Aufzählungen sind ergänzt.
Prüfungen: `./scripts/check` grün (web übersprungen, weil `node_modules` fehlt; die Oberfläche ist nicht geändert).
Review-Punkte:
- Security 1 [mittel], `permissions` fehlt in `oidc.client_set`: behoben wie vorgeschlagen, mit einer Abweichung. Das Review nennt als Grenze `maxPermissions`, das gibt es aber nur in `core/internal/modules/jobs.go` und nicht für `SetClientTx`. Die eigentliche Grenze ist `audit.MaxDetailValue` (128 Zeichen je Wert). Alle 11 Kern-Berechtigungen zusammen ergeben 201 Zeichen, ein einziger Wert hätte die Registrierung für ein solches Modul also scheitern lassen. Deshalb geht die Liste in `permissions_2`, `permissions_3` … weiter. Die Schlüssel- und JSON-Grenzen des Prüfprotokolls (16 Schlüssel, 1024 Byte) reichen dafür bei Weitem. Der Testfall „all“ fällt auf, falls die Kern-Berechtigungen einmal über diese Grenzen wachsen. `permissions` steht immer im Eintrag, ohne Berechtigungen leer, damit auch ein Entzug sichtbar ist.
- Code-Review: keine Befunde.
Hinweise für Reviewer:
- Ältere `oidc.client_set`-Einträge haben kein `permissions`. Für Einträge vor diesem Stand gilt der Nachweis also nicht. Das steht nicht eigens in der Doku, weil es noch keine Installationen in Betrieb gibt.
- `audit.MaxDetailValue` ist nur umbenannt, das Verhalten ist gleich.

Status: OK
