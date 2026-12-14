## Runde 1
Status: FERTIG
Commits:
- 4ba4e1f Transport own role definitions with the plan
- 197cd08 Show transported role steps in the wizard, dialog and docs
- 36e7d0a Check role steps of a transport in the browser flow

Geändert:
- `core/internal/stand/plan.go` (+Test): Schritte `role_create`/`role_update`, `Step` mit `Role`, `Name`, `Add`, `Remove` (sortiert); Hinweise `role_only_current`/`role_builtin` ersetzen `roles`; kein `backup` bei Plan nur mit Rollen; `IsRight`, neue Rollen-ID wie im Rollendienst (sonst `invalid_id`).
- `core/internal/stand/diff.go`: `Quote` (JSON-Zeichenkette mit Maskierung wie `diff`) für Rollennamen in der CLI.
- `core/internal/roles/roles.go` (+`definitions_test.go`): `ApplyDefinitions` (eine Transaktion, Prüfungen wie Create/Rename/SetRights, `mayManage` mit Akteur, `ErrChanged` für angelegt/gelöscht/eingebaut/abweichend, dieselben `role.*`-Einträge) und `HolderCounts` (nur Zahlen).
- `core/internal/transport/*` (+`roles_test.go`): `Compute(…, known)` mit `unknown_right`, `too_many_roles` (>64); `planID` deckt Rolle, Name (quotiert), Add, Remove ab; `holders` in `POST /plan`; `release`: bei Modul-Schritten erst Supervisor/Jobs prüfen (503/409 busy ohne Änderung), dann `transport.apply`, Rollen, dann `StartJob`; Plan nur mit Rollen → `200 {"roles_applied":true,"verified":…}` ohne Supervisor; Start scheitert → `roles_applied:true` (Terminal: Code `roles_applied_only`); `transport.finished` mit `roles_applied`, auch sofort ohne Auftrag; Ablehnung der Rollen → `403 roles_forbidden`/`409 plan_changed`/`409 unknown_right`/`400 invalid_stand`.
- `core/internal/terminal/confirm.go` (+Test): `Action.Roles []RoleStep` (mit `holders`), Nachricht immer mit `steps` und `roles`; Zustand `done` für eine Bestätigung ohne Auftrag.
- `core/cmd/vos/stand.go`, `stand_apply.go`, `supervisor_actions.go` (+Tests, Goldens): Rollenzeilen `role_update: kasse: name "Kasse" -> "Kassenwart"; rights -… +…`, Namen nur via `stand.Quote`, statt Befehl der Verweis auf `vos stand apply`; `apply` zeigt `holders`, kennt die neuen Codes und Pläne ohne Auftrag.
- `core/cmd/vos-core/transport_wiring.go` (+Test): `Roles: c.roles`; Test erwartet jetzt `409 blocked` statt `503` (siehe Hinweise).
- `web/app/src/lib/transport.ts`, `lib/terminal.ts`, `lib/api.ts`/`lib/auth.ts` (`ApiError.body`), `components/transport-roles.tsx` (neu), `components/terminal-confirm-dialog.tsx`, `pages/admin-transport.tsx` (+Tests): Abschnitt „Rollen“, wegfallende Rechte in `bg-error-container` mit Kontenzahl, Namen mit `\uXXXX` maskiert, „Rollen angepasst“ als eigener Fortschrittsschritt, Plan nur mit Rollen, `roles_applied` bei gescheitertem Start → neuer Plan + Meldung; Texte de/en unter `transport.*` und `admin.terminal.confirm.*`.
- `web/e2e/flows/core/transport.spec.ts`: Plan mit Rollen-Schritten und weggefallenen Rechten, Fortschritt mit „Rollen angepasst“.
- Doku: `docs/stand.md`, `docs/rollen.md` (Abschnitt Transport), `docs/hilfe/{de,en}/transport.md` (nur Inhalt, keine Struktur), dazu `docs/datenschutz/pruefprotokoll.md`, `docs/supervisor.md`, `docs/cli.md`, `docs/architektur.md` (Ist-Stand). Keine Migration.

Prüfungen: `./scripts/check` – grün (Exit 0, „# skipped 0“, „✓ all checks passed“). `./scripts/browsercheck --core --flow core/transport` – Exit 0, 4/4 grün (360 px/Desktop, hell/dunkel), Bericht `.cache/browsercheck/20261112T100827Z`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- „Plan nur mit Rollen braucht keinen Supervisor“: `supervisor_off` prüft der Kern jetzt erst nach dem Plan und nur bei Modul-Updates. Ohne `supervisor_socket` hat der eigene Stand aber `modules: null`, also bleibt jeder Plan `blocked` (`modules_unknown`) – das ist unverändert und nicht im Umfang. Darum erwartet `TestTransportWiring` jetzt `409 blocked` statt `503 supervisor_off`.
- `transport.apply` wird vor den Rollen geschrieben (wie bisher vor dem Supervisor). Lehnt der Rollendienst ab, ändert sich keine Rolle, es folgt aber `transport.finished` mit `result=failed`, `code`, `roles_applied=false` – vollständige Spur statt stiller Lücke.
- Eskalation: Rechte des Akteurs werden einmal zu Beginn der Transaktion gelesen und für alle Schritte genutzt (Stand vor dem Transport).
- `ApplyDefinitions` lehnt Namen mit Leerraum am Rand ab (`invalid_chars`), damit nach dem Transport der Plan wirklich leer ist; `roles_forbidden` ist ein eigener Code (spec sagt nur `403`), damit Oberfläche und CLI es erklären können.
- Terminal: Start scheitert nach angewandten Rollen → Bestätigung `failed` mit `roles_applied_only` (die Rückgabe von `RunFunc` hat nur einen Code); Web antwortet `409 {"error":"busy","roles_applied":true}` wie in der Spec. Dafür trägt `ApiError` jetzt optional den ganzen Fehler-Body.
- Lange Rollenzeilen in `vos stand plan` sind von der 100-Zeichen-Regel des Golden-Tests ausgenommen (Format aus der Spec ist einzeilig).
- Tests mit Zeit: die neuen Go-Tests warten nicht auf Uhren (Rollen-Pfad ohne Beobachter); `TestApplyMixed/started` nutzt den bestehenden Poll-Beobachter mit 5 ms wie die vorhandenen Tests. Web-Tests nutzen Fake-Timer wie die vorhandenen.
- Screenshot mobil: die untere Navigationsleiste liegt im Ganzseiten-Screenshot über der Warnbox (fixierte Leiste, kein Layoutfehler; axe/overflow ohne Befund).

## Runde 2
Status: FERTIG
Commits:
- d508c18 Merge branch 'main' into factory/transport-rollen-konfig-45b5 (ohne Konflikte; `docs/hilfe/{de,en}/transport.md` liegen weiter dort)
- 8e808e7 Polish transport role texts after review

Geändert:
- `core/cmd/vos/stand_apply.go` (+`stand_apply_test.go`): `corePlan.roles()` und `releasedLine`; „Released; the role steps are applied, …“ nur bei Plänen mit Rollen-Schritten, sonst „Released; the supervisor backs up every module, …“. Testfälle „started at once …“ (nur Module, ohne „role steps“) und neu „modules and roles“.
- `core/cmd/vos/stand.go`, `stand_test.go`, `testdata/stand-plan.golden`, `docs/stand.md`: Rollen-Zeile jetzt „no command by hand: vos stand apply TARGET.json, confirmed in the browser“ (ohne „web terminal“; kurz genug für die 100-Zeichen-Regel des Golden-Tests).
- `core/cmd/vos/supervisor_actions.go`: `invalid_stand` nennt den nächsten Schritt („check the role names and rights in the stand file and try again“).
- `web/app/src/locales/{de,en}.json`, `pages/admin-transport.tsx` (+Test): neue Texte `transport.progress.introRoles` (gemischter Plan: erst Rollen, dann Backup und Updates) und `introRolesOnly` (nur Rollen, keine Module); Auswahl über `introKey` nach `rolesApplied` und Auftrag. Tests prüfen alle drei Einleitungen, neuer Test für den gemischten Plan.
- `web/app/src/lib/transport.ts` (+Test): `roleName` maskiert auch U+2028/U+2029 (`\p{Zl}\p{Zp}`) wie die CLI.
- `docs/datenschutz/pruefprotokoll.md`: `transport.apply` „geschrieben, bevor Rollen angewandt werden und bevor der Supervisor einen Auftrag bekommt“.

Prüfungen: `./scripts/check` – grün (Exit 0, „# skipped 0“, „✓ all checks passed“; Protokoll `.cache/check-r2.log`).

Review-Punkte:
- code 1 (Meldung nur bei Rollen-Schritten): behoben.
- ux 1 (`progress.intro` ohne Rollen-Schritt): behoben, zusätzlich eigener Text für Pläne nur mit Rollen (der bisherige sprach dort fälschlich vom Backup).
- ux 2 (`cmdRoles` „web terminal“): behoben, kürzer als vorgeschlagen wegen der Zeilenlänge im Golden-Test.
- ux 3 (`invalid_stand` ohne nächsten Schritt): behoben.
- security 1 (Reihenfolge `transport.apply` in der Doku): behoben.
- security 2 (U+2028/U+2029 in `roleName`): behoben, mit Test.
- ui 1–3: reine Vermerke ohne Änderungsbedarf, nichts zu tun.

Hinweise für Reviewer:
- Der Einleitungstext von Schritt 4 hängt an `rolesApplied` aus der Antwort von `apply`, nicht am Plan: öffnet man die Seite bei laufendem Transport neu, ist das unbekannt, und es bleibt der bisherige Text.
- Keine Browserprüfung in dieser Runde (nur Texte und Maskierung, Struktur unverändert).
