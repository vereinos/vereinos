## Runde 1
Status: FERTIG
Commits: 5afb4ac core: roles with a scope, read side (club structure part 4-i)
Geändert:
- `core/internal/store/migrations/0045_reserved.sql` – **Platzhalter** `SELECT 1;` für die von K4 (Stammdaten) reservierte 0045, die beim Bau nicht auf main war. Wer als Zweiter nach main merged, ersetzt die Datei durch die echte 0045 (gleiche Nummer, sonst Duplikat-Fehler in `loadMigrations`); sie war nie in einem Release.
- `core/internal/store/migrations/0046_scoped_roles.sql` – Tabelle `scoped_role_assignments` (STRICT, PK, Indizes auf department_id und role_id), Trigger: kein `admin` (INSERT/UPDATE), nur Rollen mit scopable Rechten, kein nicht scopable Recht nachträglich an solche Rollen (`role_rights` INSERT/UPDATE), Konto vorhanden/nicht gesperrt/kein Gast/kein austretendes Mitglied (wie 0007/0009/0026/0042), Zuweisung fest, Konto mit Zuweisung nicht löschen und nicht sperren.
- `core/internal/store/scopedroles_test.go` – AC 1: Migration auf leerer und befüllter DB, Tabellentest aller Trigger, Meldetexte wie 0044, und dass die Rechteliste der Trigger genau `access.ScopableRights()` ist.
- `core/internal/access/scope.go` – `Scopable`, `ScopableRights`, `Scope{All, Departments}`, `ScopeAuthorizer`, Helfer `AuthorizeScope(a, r, right)` (fällt bei einem Authorizer ohne Scope auf vereinsweit zurück).
- `core/internal/roles/scoped.go` – einziger Leser/Schreiber der Tabelle: `Scope`, `authorizer.AuthorizeScope`, `AssignScoped`/`UnassignScoped`/`ScopedOf`/`ScopedOfPrincipal`, Helfer für RemovePrincipal, DeleteRole, Rechteänderung (`not_scopable`), `DepartmentHasScopedRoles`, `ScopedRolesOn`.
- `core/internal/roles/roles.go` – `RemovePrincipal`/`MayRemove` beziehen Zuweisungen mit Geltungsbereich ein (Regeln + je `role.scope_unassign`), `DeleteRole` protokolliert sie mit `reason: role_deleted`, `changeRightsFrom` meldet `fields.rights=not_scopable` vor dem Trigger.
- `core/internal/roles/groups.go` – Text von `ErrAdminNotAllowed` allgemeiner (gilt jetzt für Gruppen und Geltungsbereich).
- `core/internal/roles/http.go` – `GET /{id}/scoped`, `PUT|DELETE /{id}/scoped/{principal}/{department}`, Fehler `not_scopable`.
- `core/internal/roles/scoped_test.go` – AC 4 (Scope-Tabelle inkl. Austritt, Sperre, gelöschtes Mitglied, Gast, ohne Mitglied, MCPUse, vereinsweit/admin → All), AC 2 (Fail-closed je Pfad: HasRight/HasRightTx für alle Kern-Rechte, Authorize, HoldersOfAny, ModuleVisible, CoreGrants/AdminRights, Principals, HolderCounts, GroupHolders, effective_admins, Grants/MayAssign/AssignAs/AssignScoped/CreateRole), AC 5 auf Dienstebene, Lebenszyklus (SetRights, RemovePrincipal, DeleteRole), AC 3 Quelltext-Test.
- `core/internal/members/scope.go`, `http.go`, `members.go` (additiv: neues Feld in `ListOptions`, Feld im Service, je ein Aufruf in `filter`, `ServeHTTP`, `list`, `get`) – Lesen mit Geltungsbereich; Schreiben bleibt `Authorize` vereinsweit. `members/scope_test.go` für Filter und fail-closed ohne Filter.
- `core/internal/departments/` – `MembersInScope` (wirksam oder künftig, nicht ausgetreten), `SetScopedRolesCheck` + `InUseScopedRoles` (409 `in_use`, `reason: scoped_roles`), Handler: Liste und Zugehörigkeiten eines Mitglieds mit Scope.
- `core/internal/rolereach/rolereach.go` – StructureGuard: beim Verschieben müssen alle Rollen, die oberhalb des neuen Platzes mit Geltungsbereich zugewiesen sind, vergeben werden dürfen.
- `core/cmd/vos-core/` – Verdrahtung (`SetScopeFilter`, `wireScopedRoles`), Auskunft-Abschnitt `core/scoped_roles.json` (Rolle, Abteilungsname, Zeitpunkt), `scoped_wiring_test.go` (AC 2, 5, 6–11 durch den echten Handler).
- `core/cmd/vos/roles.go`, `main.go`, `main_test.go` – `--department` für assign/unassign, `roles list` zeigt Zuweisungen mit Geltungsbereich getrennt (fragt nur Rollen ab, die nur Mitglieder-Rechte haben).
- `core/internal/records/records.go`, `i18n/locales/{de,en}.json` – Datenart im Verzeichnis, Abschnitts- und Zähltexte des Auskunftsberichts.
- `core/internal/transport/structure_test.go` – Transport verschiebt nie Abteilungen: Plan nur mit Hinweis `department_moved`, nichts geändert.
- Doku: `docs/rollen.md` (Abschnitt „Rollen mit Geltungsbereich“, API-Tabelle, Fehlercodes, Prüfprotokoll), `docs/konzept-vereinsstruktur.md` (Stand 4-i), `docs/datenschutz/rollen-geltungsbereich.md` (neu), `docs/datenschutz/auskunft.md`, `docs/mitglieder.md`, `docs/abteilungen.md`, `docs/cli.md`.
Prüfungen: ./scripts/check – grün (`# skipped 0`, alle Go-Pakete ok, Web-Tests grün)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Fail-closed-Aufbau:** Keine bestehende Rechteprüfung wurde geändert; `HasRight` & Co. lesen die neue Tabelle nicht. `TestScopedTableHasOneReader` durchsucht `core/`, `sdk/`, `modules/`, `packaging/`, `scripts/` (.go/.sql/.sh) nach dem Tabellennamen; erlaubt nur `core/internal/roles/scoped*.go`, Migrationen, `core/internal/store/*_test.go`. Deshalb nennt auch `access/scope.go` den Namen nicht.
- **OIDC-ID-Token / Mitgliederverzeichnis:** Die Rechte im Token sind nur Modul-Rechte und laufen über `HasRight` (getestet); Modul-Rechte sind nie scopable (Trigger + `not_scopable`), eine Zuweisung mit Geltungsbereich kann also nie ein Modul-Recht tragen. `memberdir` ist Rückkanal für Module (Recht des Moduls, nicht des Kontos) und wertet keine Konto-Rechte aus – kein eigener Test.
- **Transport `department_move`:** Der Transport verschiebt laut `stand/plan.go` nie Abteilungen (nur Hinweis). Der Guard greift daher über `departments.UpdateTx` (API und jeder künftige Transportschritt); der Transport-Test belegt, dass nichts verschoben wird.
- **Löschen „Fußball“ → 409:** Fußball hat im Test Zugehörigkeiten und würde schon mit `reason: memberships` scheitern; getestet ist deshalb eine leere Abteilung mit Zuweisung (`reason: scoped_roles`). Die FK `ON DELETE RESTRICT` bleibt Rückfallnetz.
- **Sperren:** Sperren entzieht Zuweisungen mit Geltungsbereich endgültig (nicht in `account_locked_roles`), Entsperren gibt sie nicht zurück – dokumentiert. Ein Konto ohne Mitglied kann eine Zuweisung bekommen, sie wirkt aber nie (wie Gruppenrollen).
- **`GET /api/v1/departments` mit `core.departments.write` vereinsweit und Mitglieder-Lesen nur im Bereich:** ganzer Baum, `current_members` nur bei Abteilungen im Bereich (Spec sagt dazu nichts).
- **`?status=`:** Spec nennt `status=former`; die API kennt `left` und `all` – beide → 403 mit nur Bereich.
- `Scope` berechnet den Teilbaum per rekursivem CTE in `scoped.go` statt `departments.Subtree` (keine Abhängigkeit `roles → departments`, ein Query).
- K4 ändert parallel `members/http.go` und `members.go`: meine Änderungen dort sind wenige additive Zeilen, der Rest liegt in `members/scope.go`.

## Merge mit K4
Status: FERTIG
Commits: 322a387 Merge branch 'main' into factory/vereinsstruktur-4-geltungsbereich-3f8c
Geändert:
- `core/internal/store/migrations/0045_reserved.sql` entfernt – `0045_member_details.sql` von main gilt, `0046_scoped_roles.sql` bleibt.
- `core/internal/members/http.go` – einziger Konflikt: `ServeHTTP` nutzt `h.authorize(r)` (Geltungsbereich) samt Kontext `scopeKey`; `writeMember`/`detailsJSON`/fields-Routen von K4 automatisch übernommen, `limitList`/`visible` in list/get bleiben.
- `core/internal/members/scope.go` – `authorize` trägt jetzt den K4-Rückfall `fieldsListRead → ClubWrite` (mit `ForbiddenAny(MembersRead, ClubWrite)`); dabei leerer Bereich, also kein Mitglied sichtbar.
- `core/cmd/vos-core/scoped_wiring_test.go` – zwei Tests (Sicherheit): `TestScopedOpensNoBirthDateThroughHandler` (Leitung mit Bereich sieht E-Mail, nie `birth_date`, auch nicht in Liste; `birth_date_allowed=false`; Rolle mit `core.members.birthdate` nicht mit Bereich zuweisbar, `leitung` bekommt das Recht nicht dazu → `not_scopable`) und `TestScopedJoinedOnNoBirthDateOracleThroughHandler` (früherer `joined_on` gibt nur-Bereich `403 core.members.write`, vereinsweitem Schreiber mit zusätzlicher Bereichs-Zuweisung `403 core.members.birthdate`, nie `after_joined`; Admin bekommt `after_joined`; `joined_on` unverändert).
- `docs/rollen.md` – Satz: Geburtsdatum wirkt nur vereinsweit, auch mit Geltungsbereich kein `birth_date` und kein `joined_on`-Orakel.
Rechte-Listen: 4-i führt kein neues Recht ein; `access.All()`, `scopable` (nur members.read/write), Trigger in 0046 und TS-Listen von main unverändert korrekt, Go-Tests mit Zählern grün. `core.members.birthdate` und `core.calendar.manage` sind nicht scopable (Voraussetzung members.read reicht nicht, das Recht selbst fehlt in `scopable`).
Prüfungen: ./scripts/check – grün (Go, Web inkl. app 2207 Tests ohne Timeout, `# skipped 0`); ./scripts/browsercheck --core --flow core/mitglieder – grün 4/4 (Exit 0).
Review-Punkte: keine offen (alle Reviews OK).
Hinweise für Reviewer: Rückfall auf ClubWrite in `members/scope.go` gibt `access.Scope{}` zurück, nicht `All` – die fields-Route liest keinen Bereich, aber so kann ein späterer Gebrauch nicht versehentlich alle Mitglieder öffnen. `mayBirthDate` nutzt `Authorize` (nur vereinsweite Rollen), deshalb öffnet keine Bereichs-Zuweisung das Geburtsdatum.
