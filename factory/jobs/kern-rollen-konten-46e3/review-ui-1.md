# UI-Review Runde 1

Nicht betroffen: Der Diff (`git -C WT diff main...HEAD`) ändert nur Go-Code (`core/internal/roles/roles.go`), eine SQL-Migration (`0007_role_accounts.sql`), zugehörige Tests sowie `docs/rollen.md` und `docs/konfiguration.md`. Es gibt keine Änderung unter `web/` (keine HTML-, CSS- oder Komponenten-Dateien im Diff). Laut Spec („Nicht im Umfang“) existiert zudem noch keine Rollen-Oberfläche in `web/`, die den geänderten Endpunkt `PUT /api/v1/roles/{id}/principals/{x}` konsumiert. Die neue Fehlerantwort (`400 invalid`, `fields.principal = "unknown_account"`) nutzt weiterhin das bestehende generische `ValidationError`-Schema (`error = invalid`, `fields`), sodass keine bestehende UI-Fehleranzeige unerwartet brechen würde, falls sie je angebunden würde.

## Befunde
Keine.

Urteil: OK
