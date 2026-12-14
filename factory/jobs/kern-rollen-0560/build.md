## Runde 1
Status: FERTIG
Commits: 9fa1f32 core: add roles and rights with escalation guard and audit log
Geändert:
- `core/internal/access/access.go` (+ Test): gemeinsame Schnittstelle mit #5 wortgleich – `Identifier{Identify(r) (Principal, error)}`, `RolesRead`, `RolesWrite`, `CoreRights()` (neue Slice je Aufruf); Paketkommentar aktualisiert. `manifest.CorePermissions` unverändert.
- `core/internal/store/migrations/0004_roles.sql`: `roles`, `role_rights`, `role_assignments` (STRICT, Kommentar je Spalte, FK mit `ON DELETE CASCADE`, Index `role_assignments_role`), Seed `admin`/„Administration“/`builtin=1` ohne Rechte; CHECKs für ID-Form, Namenslänge, `rights` reserviert; Trigger verhindern Löschen/Ändern eingebauter Rollen und gespeicherte Rechte an `admin` (Absicherung gegen Fehler, wie beim Prüfprotokoll).
- `core/internal/roles/catalog.go`: `Catalog`, `NewCatalog(ms ...*manifest.Manifest)` – Kernrechte + `provides.rights`, Fehler bei doppeltem Recht, nil- oder ungültigem Manifest (`Validate`) und Rechten > 128 Zeichen (Grenze eines Audit-Details).
- `core/internal/roles/roles.go`: `Service` mit `New`, `Assign` (Akteur `system/roles`), `CreateRole`, `RenameRole`, `SetRights`, `DeleteRole`, `AssignAs`, `UnassignAs`, `RemovePrincipal`, `ListRoles`, `GetRole`, `RolesOf`, `Principals`, `HasRight`, `Catalog`; Regeln gegen Rechteausweitung, Schutz der letzten Administration, Audit per `AppendTx` in derselben Transaktion.
- `core/internal/roles/authorizer.go`: `NewAuthorizer(id access.Identifier, s *Service) access.Authorizer` – Identify-Fehler unverändert, `HasRight` false → `ErrForbidden`, DB-Fehler eingepackt.
- `core/internal/roles/http.go`: `Prefix`, `NewHandler(svc, auth)` nach Vorbild `members/http.go` (erst prüfen, dann Pfad; `no-store`; 16 KiB; gleiches Fehlerformat; Logs nennen das Routenmuster statt des Pfads, damit keine Principal-IDs ins Log gelangen).
- Tests: `catalog_test.go`, `roles_test.go`, `authorizer_test.go`, `http_test.go` (Abdeckung 91 %).
- `docs/rollen.md`: Rechtemodell, Schutz vor Rechteausweitung, API, Protokolleinträge, Verarbeitungsverzeichnis der Zuweisungen.
Prüfungen: ./scripts/check – grün (gofmt, vet, alle Go-Tests, Manifest; Web übersprungen, kein pnpm/node_modules)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Signaturen für #5:** `roles.NewCatalog(ms ...*manifest.Manifest) (Catalog, error)`, `roles.New(st *store.Store, log *audit.Log, cat Catalog) (*Service, error)`, `(*Service).Assign(ctx, principalID, role string) error`, `(*Service).RemovePrincipal(ctx, by audit.Actor, principalID string) error`, `(*Service).HasRight(ctx, principalID string, right access.Right) (bool, error)`, `roles.NewAuthorizer(id access.Identifier, s *Service) access.Authorizer`, `roles.NewHandler(svc *Service, auth access.Authorizer) (http.Handler, error)`, `roles.Prefix`. Akteur-Methoden: `CreateRole(ctx, by, id, name string, rights []access.Right) (Role, error)`, `RenameRole(ctx, by, id, name) (Role, error)`, `SetRights(ctx, by, id, rights) (Role, error)`, `DeleteRole(ctx, by, id) error`, `AssignAs/UnassignAs(ctx, by, principalID, role) error`. `NewAuthorizer` panikt bei nil-Argumenten (Programmierfehler beim Start). `main.go` ist unverändert.
- **Eine einheitliche Regel gegen Ausweitung** (`grants.mayManage`): Nicht-Admins brauchen `core.roles.write` (zusätzlich zur Handler-Prüfung, Verteidigung in der Tiefe) und dürfen nur Rollen anfassen, deren gespeicherte Rechte sie alle selbst haben – nie `admin`/eingebaute. Das gilt für Anlegen, Umbenennen, Löschen, Zuweisen, Entziehen; `SetRights` prüft alte **und** neue Rechtemenge, also auch das Entziehen fremder Rechte (strenger als Spec-Kriterium 6b, das nur das Vergeben nennt). Die Prüfung läuft in der Schreibtransaktion (BEGIN IMMEDIATE), dadurch auch kein Wettlauf beim Zählen der Admins.
- **Akteure:** Nur `user`-Akteure haben Rollen. `module`- und `system`-Akteure haben in den `…As`-Methoden keine Rechte. Ausnahmen: `Assign` (ohne Prüfung, Akteur `system/roles`) und `RemovePrincipal`, das ohne Rechte auskommt, wenn der Akteur `system` ist oder die Person selbst (Konto-Löschung); löscht jemand anderes, gilt `mayManage` für jede Rolle. Die letzte Administration ist in allen Fällen geschützt.
- **Rechte entfernter Module:** wirken nicht (`HasRight` nur für Katalogrechte). `SetRights` lässt bereits gespeicherte Nicht-Katalogrechte stehen, neue müssen im Katalog sein (sonst 400 `fields.rights=unknown_right`). Rollen mit solchen Rechten können Nicht-Admins nicht verwalten (sie halten das Recht nicht), damit ein später wieder installiertes Modul keine Ausweitung öffnet.
- **Protokoll:** `CreateRole` schreibt `role.create` plus je Recht ein `role.right_grant` (ein Eintrag je geändertem Recht). Aufrufe ohne Wirkung (schon zugewiesen, gleicher Name, gleiche Rechte, nicht zugewiesene Rolle entziehen) schreiben nichts. `DeleteRole` schreibt wie spezifiziert nur `role.delete` mit `assignments`, **keine** `role.unassign` je betroffener Person – damit taucht das Ende einer Zuweisung durch Rollenlöschung in `ListBySubject` der Person nicht auf. Möglicher Folgepunkt, falls die Auskunft das zeigen soll.
- **Reihenfolge der Fehler:** Validierung (400) → nicht gefunden (404) → eingebaut (409) → Ausweitung (403); bei `SetRights` kommt die Rechteprüfung gegen den Katalog nach der Rollensuche, weil gespeicherte Rechte bleiben dürfen. Ungültige Rollen-IDs im Pfad ergeben 404 (wie bei Mitgliedern), ungültige Principal-IDs 400 `fields.principal`.
- `GET /api/v1/roles/{id}/principals` hat keine Seitenaufteilung (Vereinsgröße); `admin` liefert `rights: []` mit `builtin: true`.
- `.cache/` nach dem Lauf entfernt.

## Runde 2
Status: FERTIG
Commits: 2ab2a49 core: guard roles against REPLACE, log unassign on role delete
Geändert:
- `core/internal/store/migrations/0004_roles.sql`: neue Trigger (0004 ist noch nicht auf `main`, deshalb in derselben Migration):
  - `roles_builtin_no_insert` (BEFORE INSERT, nach dem Seed) lehnt `builtin<>0` und jede Einfügung mit der ID einer eingebauten Rolle ab. Das deckt REPLACE, INSERT OR REPLACE, UPSERT und INSERT OR IGNORE auf `admin` ab.
  - `roles_id_fixed`: Die ID bleibt fest. Ohne diesen Trigger löschte `UPDATE OR REPLACE roles SET id='admin'` die Rolle `admin` am Lösch-Trigger vorbei; die Lücke steht nicht im Review, ich habe sie selbst gefunden.
  - `role_rights_builtin_none_update`: Gegenstück zu `role_rights_builtin_none` für UPDATE.
  - `role_assignments_no_update`: Zuweisungen werden im Code nie geändert, nur angelegt und gelöscht.
  - `role_assignments_keep_admin` (BEFORE DELETE): Die letzte `admin`-Zuweisung bleibt bestehen. Das sichert Kriterium 7 auch in der Datenbank ab.
- `core/internal/store/doc.go`: neue Konvention: Schutz-Trigger müssen auch REPLACE, INSERT OR REPLACE und UPDATE OR REPLACE abdecken. REPLACE löst ohne `recursive_triggers` keinen DELETE-Trigger aus, Fremdschlüssel-Kaskaden laufen trotzdem.
- `core/internal/roles/roles.go`: `DeleteRole` schreibt je Inhaber ein `role.unassign` mit Details `role` und `reason=role_deleted` (Konstante `ReasonRoleDeleted`), danach `role.delete`, alles in derselben Transaktion. Die Abfrage `principalsOf` ist ausgelagert (wird auch von `Principals` genutzt). Der Kommentar an `CreateRole` begründet die Reihenfolge 403 vor 409.
- `core/internal/roles/roles_test.go`:
  - `TestDatabaseGuardsBuiltinRole` prüft jetzt alle Umgehungen: REPLACE und INSERT OR REPLACE (unverändert, `builtin=1`) auf `admin`, INSERT mit `builtin=1`, UPSERT, INSERT OR IGNORE, UPDATE OR REPLACE bzw. UPDATE der ID, `UPDATE role_rights SET role_id='admin'`, REPLACE auf `role_rights`, UPDATE und UPDATE OR REPLACE auf `role_assignments`. Danach prüft der Test, dass `admin` unverändert ist und beide Admins noch da sind.
  - Für `role_assignments` prüft der Test außerdem: REPLACE und INSERT OR REPLACE einer Admin-Zuweisung laufen durch und erhalten den Admin. Den vorletzten Admin zu löschen geht, den letzten nicht.
  - Gegenprobe: Mit der Migration aus Runde 1 schlägt der Test fehl. Danach ist `admin` „LEER“ mit `builtin=false`.
  - `TestAuditEntries` und `TestDeleteRoleCascades` erwarten die neuen `role.unassign`-Einträge. `ListBySubject` zeigt für eine Person, deren Rolle gelöscht wurde, Zuweisung und Ende.
- `docs/rollen.md`:
  - Die Fehlertabelle ist vollständig: 401, 400 `invalid_body`, 413, 415 und 500 sind neu, dazu eine Tabelle der Feldcodes wie in `docs/mitglieder.md`.
  - Ein neuer Abschnitt „Reihenfolge der Prüfungen“ beschreibt die Ausnahmen bei `CreateRole` (403 vor 409, gewollt) und `SetRights`.
  - Neu dokumentiert sind das Format der Principal-ID, die fehlenden Bezeichnungen der Rechte als bekannte Lücke, `reason: role_deleted` im Prüfprotokoll und der Datenbankschutz im Verarbeitungsverzeichnis.
Prüfungen: ./scripts/check – grün (gofmt, vet, alle Go-Tests, Manifest; Web übersprungen, weil pnpm/node_modules fehlen). `.cache/` danach entfernt, `git status --short --ignored` ist leer.
Review-Punkte:
- Security 1 [mittel] REPLACE/INSERT OR REPLACE, INSERT `builtin=1`, `UPDATE role_rights`: behoben wie vorgeschlagen, mit Tests für alle fünf Umgehungen. UPSERT bleibt abgewiesen, jetzt schon durch den Insert-Trigger. Zusätzlich geschlossen: UPDATE OR REPLACE der Rollen-ID.
- Prüfauftrag `role_assignments`:
  - REPLACE kann dort keinen Admin entfernen. Es ersetzt nur eine Zeile mit gleichem (principal, role) und fügt dasselbe Paar wieder ein; der Test belegt das.
  - Den letzten Admin entfernen konnten aber UPDATE bzw. UPDATE OR REPLACE und DELETE per SQL. Das verhindern jetzt `role_assignments_no_update` und `role_assignments_keep_admin`.
- Konvention in `store/doc.go`: ergänzt.
- Security 2 [niedrig] `role.unassign` bei `DeleteRole`: behoben, mit Test. Damit weicht die Umsetzung bewusst von der Spec-Zeile ab, die für `DeleteRole` nur `role.delete` nennt. Die Spec liegt im Job-Ordner und ist nicht geändert, `docs/rollen.md` beschreibt das neue Verhalten.
- UX 1 [mittel] Fehlertabelle: behoben.
- UX 2 [niedrig] Bezeichnungen der Rechte: als bekannte Lücke in `docs/rollen.md` vermerkt.
- UX 3 [niedrig] Format der Principal-ID: dokumentiert.
- Code 1 [niedrig] Fehlerreihenfolge bei `CreateRole`: in `docs/rollen.md` und im Code-Kommentar präzisiert. Korrektur zu Runde 1: Allgemein gilt 400 → 404 → 409 builtin → 403 → 409 last_admin. Bei `CreateRole` kommt 403 gewollt vor 409 exists, damit niemand ohne Recht erfährt, welche Kennungen vergeben sind.
Hinweise für Reviewer:
- Die gemeinsame Schnittstelle mit #5 und `main.go` sind unverändert. Neu ist nur die exportierte Konstante `roles.ReasonRoleDeleted`.
- `role_assignments_keep_admin` wirkt auch bei Kaskaden. Die einzige Kaskade auf `admin`-Zuweisungen wäre das Löschen der Rolle `admin`, und das verhindern die Trigger auf `roles` ohnehin. Greift der Service-Schutz nicht, liefert der Trigger einen Fehler (500) statt 409. Das ist nur Verteidigung in der Tiefe.
- `INSERT OR IGNORE` auf `admin` bricht jetzt mit Fehler ab, statt still nichts zu tun. Der Code benutzt das nicht.
- `role_assignments_no_update` verbietet auch harmlose Updates (etwa `created_at`). Der Code benutzt keine.
