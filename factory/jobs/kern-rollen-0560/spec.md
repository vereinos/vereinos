# Kern: Rollen und Rechte (#4)

## Ziel
Bisher hat der Kern nur `access.DenyAll`, also kann niemand die Mitglieder-API nutzen. Nach diesem Job kann ein Verein Rollen (z. B. „Kassenwart“) mit Rechten aus Kern und Modul-Manifesten anlegen und Personen zuweisen. Jeder API-Aufruf wird über `roles.NewAuthorizer` gegen diese Rollen geprüft (Grundsatz: alles verboten, was nicht erlaubt ist), und jede Änderung landet im Prüfprotokoll. Die Verdrahtung in `main.go` übernimmt Job #5.

## Umfang
- **`core/internal/access/access.go`** ergänzen (die gemeinsame Schnittstelle mit #5 wird wortgleich übernommen): `type Identifier interface { Identify(r *http.Request) (Principal, error) }` (liefert `ErrUnauthenticated` ohne gültige Anmeldung), `RolesRead Right = "core.roles.read"`, `RolesWrite Right = "core.roles.write"`, `func CoreRights() []Right` (die vier Kern-Rechte). `manifest.CorePermissions` bleibt unverändert, weil das Fähigkeiten der Modul-API sind und keine Personenrechte.
- **Migration `core/internal/store/migrations/0004_roles.sql`** (STRICT, Kommentar zum Zweck je Spalte):
  - `roles(id TEXT PK, name TEXT 1–64, builtin INTEGER 0/1, created_at, updated_at)`
  - `role_rights(role_id → roles ON DELETE CASCADE, right TEXT, PK(role_id,right))`
  - `role_assignments(principal_id TEXT, role_id → roles ON DELETE CASCADE, created_at, PK(principal_id,role_id))` mit Index auf `role_id`
  - Seed: Rolle `admin` mit Name „Administration“ und `builtin=1`, ohne Zeilen in `role_rights`.
- **Paket `core/internal/roles`**:
  - `Catalog` mit `NewCatalog(ms ...*manifest.Manifest) (Catalog, error)`: enthält `access.CoreRights()` plus `provides.rights` der übergebenen Manifeste. Doppelte Rechte führen zu einem Fehler. Entscheidung: Die Modul-Rechte werden registriert, nicht zur Laufzeit aus `modules/` gelesen. Wer die Manifeste lädt, entscheidet der Aufrufer (#5 oder später der Supervisor).
  - `New(st *store.Store, log *audit.Log, cat Catalog) (*Service, error)`
  - `Assign(ctx, principalID, role string) error`: Systemaufruf ohne Rechteprüfung, für die Ersteinrichtung durch #5. Im Protokoll steht der Akteur `system/roles`.
  - Aufrufe mit Akteur (`by audit.Actor`): `CreateRole(id, name, rights)`, `RenameRole`, `SetRights`, `DeleteRole`, `AssignAs`, `UnassignAs`.
  - Lesen: `ListRoles`, `GetRole`, `RolesOf(principalID)`, `HasRight(ctx, principalID, right) (bool, error)`.
  - `RemovePrincipal(ctx, by, principalID)` entfernt alle Zuweisungen einer Person, gedacht für die Konto-Löschung in #5 bzw. Art. 17.
  - Wer die Rolle `admin` hat, besitzt implizit **jedes** Recht im Katalog, auch künftige Rechte, ohne dass eine Migration nötig ist.
  - Rollen-ID: `^[a-z][a-z0-9-]{1,31}$`, kann nicht geändert werden, `rights` ist reserviert. Der Name ist frei wählbar (1–64 Zeichen ohne Steuerzeichen).
  - Principal-ID: `^[A-Za-z0-9._-]{1,64}$`. Ob die Person existiert, wird nicht geprüft, weil es noch keine Konten gibt.
  - Rechte müssen im Katalog stehen. Gespeicherte Rechte von später entfernten Modulen bleiben in der Datenbank und sind wirkungslos.
- **`NewAuthorizer(id access.Identifier, s *Service) access.Authorizer`**: zuerst `Identify` (Fehler werden unverändert weitergegeben), dann `HasRight`. Ist das Ergebnis `false`, gibt es `ErrForbidden`. Ein Datenbankfehler wird eingepackt zurückgegeben und führt nie zu einer Freigabe.
- **HTTP** `roles.Prefix = "/api/v1/roles"`, `NewHandler(svc, auth)`. Aufbau wie bei `members/http.go`: erst prüfen, dann den Pfad auswerten, `Cache-Control: no-store`, Body höchstens 16 KiB, gleiches Fehlerformat. GET braucht `RolesRead`, alles andere `RolesWrite`.
  - `GET /api/v1/roles` (optional `?principal=<id>` → Rollen dieser Person), `POST /api/v1/roles` `{id,name,rights}` → 201
  - `GET /api/v1/roles/rights` → Rechtekatalog
  - `GET|PATCH {name}|DELETE /api/v1/roles/{id}`, `PUT /api/v1/roles/{id}/rights` `{rights:[…]}`
  - `GET /api/v1/roles/{id}/principals`, `PUT|DELETE /api/v1/roles/{id}/principals/{principal}` (idempotent)
  - Statuscodes: 400 `invalid` (mit `fields`), 403 `forbidden`, 404 `not_found`, 409 `exists` / `builtin` / `last_admin`.
- **Prüfprotokoll** per `audit.AppendTx` in derselben Transaktion wie die Änderung:
  - `role.create`, `role.rename`, `role.delete` (Detail `assignments`=Anzahl), jeweils mit Ziel `role/<id>`
  - `role.right_grant` / `role.right_revoke`: ein Eintrag je geändertem Recht, Detail `right`
  - `role.assign` / `role.unassign`: Ziel `principal/<id>`, Detail `role`, damit Auskunft nach Art. 15 sie über `ListBySubject` findet
- **Doku**: `docs/rollen.md` (Rechtemodell, Schutz vor Rechteausweitung, Verarbeitungsverzeichnis der Zuweisungen).

## Nicht im Umfang
- `main.go` und die Verdrahtung (macht #5); `DenyAll` bleibt bis dahin.
- Anmeldung und Konten.
- Oberfläche und CLI.
- Gruppen und Rollen je Gruppe.
- Rechte für Modul-Tokens.
- Mitglieder-Handler an Rollen anpassen (sie nutzen schon `Authorizer`).

## Akzeptanzkriterien
1. Nach den Migrationen gibt es die Rolle `admin` (`builtin`). `DeleteRole`, `RenameRole` und `SetRights` liefern dafür einen Fehler, über HTTP 409 `builtin`.
2. Tabellentest `HasRight`: ohne Rolle → false. Eigene Rolle mit dem Recht → true, ohne das Recht → false. Mit `admin` → true für jedes Katalogrecht, auch für `imkerei.staende.lesen` mit dem echten `modules/imkerei/module.json`. Ein unbekanntes Recht ergibt immer false.
3. `NewCatalog` mit Imkerei-Manifest enthält 4 Kern- und 3 Imkerei-Rechte. Zweimal dasselbe Manifest ergibt einen Fehler. `SetRights` mit einem Recht außerhalb des Katalogs gibt 400 mit `fields.rights`.
4. Der Authorizer, getestet mit einem Fake-Identifier: Identify-Fehler → `ErrUnauthenticated`. Fehlendes Recht → `ErrForbidden`. Geschlossene DB → Fehler, der weder nil noch `ErrForbidden` ist. Mit Recht → Principal zurück.
5. HTTP-Tests: ohne Anmeldung 401, mit nur `RolesRead` ergibt GET 200 und POST, PUT, PATCH, DELETE 403. Ungültige ID oder ungültiger Name → 400. Doppelte ID → 409 `exists`. Unbekannte Rolle → 404.
6. **Schutz vor Rechteausweitung**: Ein Akteur ohne `admin` kann (a) die Rolle `admin` weder vergeben noch entziehen, (b) per `CreateRole`/`SetRights` nur Rechte vergeben, die er selbst hat, und (c) nur Rollen zuweisen oder entziehen, deren Rechte er alle selbst hat. Jeder Verstoß → 403, die Daten bleiben unverändert.
7. Wer die Rolle `admin` als Letzter hält, kann sie weder über `UnassignAs` noch über `RemovePrincipal` verlieren (409 `last_admin`), auch nicht, wenn er es selbst versucht. Bei zwei Admins klappt das Entziehen.
8. Jede erfolgreiche Änderung erzeugt genau die oben genannten Protokolleinträge mit dem richtigen Akteur. Eine abgelehnte oder gescheiterte Änderung erzeugt keinen Eintrag (Test mit `audit.List`).
9. `DeleteRole` entfernt auch die Zuweisungen und Rechte der Rolle (Fremdschlüssel mit CASCADE). Danach ist `HasRight` für die betroffenen Personen false.
10. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Grundsatz: alles verboten, was nicht erlaubt ist. Ohne Zuweisung gibt es kein Recht, ein Fehler führt nie zu einer Freigabe. Die Regeln gegen Rechteausweitung (Kriterium 6) folgen dem RBAC-Vorbild von Kubernetes: Niemand vergibt mehr, als er selbst hat. Die Regeln gelten im Service, nicht nur im Handler.
- `Assign` ohne Prüfung ist nur aus dem Kern aufrufbar (internes Paket) und erscheint im Protokoll als `system`.
- Personenbezogene Daten: nur pseudonyme Principal-IDs und Rollenzugehörigkeit. Zweck ist die Zugriffssteuerung. Gespeichert wird bis zum Entzug der Rolle oder bis zur Löschung des Kontos (`RemovePrincipal`, Aufruf durch #5). Protokolleinträge werden nach der Frist des Prüfprotokolls gelöscht.
- Keine Principal-IDs oder Namen in Logs.
- Modulgrenze: Module sehen nur die Rechte-Strings aus ihrem Manifest, keine Tabellen.

## Vorbild
hitobito: Rollen bündeln Rechte, Personen erhalten Rollen. Rollen je Gruppe übernehmen wir erst, wenn es Gruppen gibt. Home Assistant/YunoHost: Module bringen ihre Rechte im Manifest mit, vergeben werden sie zentral.

## Später
- Rollen je Gruppe (hitobito)
- Rechte beim Entfernen eines Moduls bereinigen
- Katalog aus installierten Modulen über den Supervisor
- Oberfläche (Assistent „Rollen einrichten“) und `vos role …`-CLI
- Rollen als Teil eines „Stands“ (Transport)
- Rechte für Modul-Tokens
- zweiter Faktor als Pflicht für `admin`
