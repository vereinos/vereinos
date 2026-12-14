# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); build.md nennt grünen Lauf inkl. `-race` mit Protokollen in `WT/.cache/`.

## Befunde
Keine.

Stichproben (Kern `core/internal/roledir`, `core/cmd/vos-core/roledir_wiring.go`/`backchannel.go`/`main.go`, `core/internal/manifest`; Chat `internal/roles`, `internal/reconcile`, `internal/store/roles.go` + Migration `0005_role_groups.sql`, `internal/api/roles.go` + `api.go`, `internal/vos`, `module.json`) zeigen eine saubere, spec-nahe Umsetzung:

- `roledir`: 404 ohne Rückweg, Basic-Auth, `core.roles.read`-Prüfung, Query → 400 (richtige Reihenfolge: Rückweg → Methode → Auth → Recht → Query), starkes ETag mit `sha256`, `304` ohne Body bei `HEAD`/`GET`, `Cache-Control: private, no-cache`, nur `builtin = 0`, `LEFT JOIN … accounts a ON … disabled_at IS NULL`, Rollen nach `id`, Mitglieder nach `sub` sortiert, leere Rollen `[]`. Logs nur Modul/Grund/Zahl/Status, nie Subject/Name/Rolle. Wiring folgt exakt dem Muster von `newMemberDir`/`memberdir_wiring.go`; Allowlist-Eintrag in `backchannel.go` korrekt, `ingress` unberührt.
- `modules/chat/internal/roles`: In-Memory-Richtlinie wie `internal/directory` – 5-Min-Intervall, 30-s-Zwangsabruf bei unbekannter Rolle/Inhaberschaft, 15-Min-Verfallsgrenze, `MaxBody` 4 MiB, `FetchTimeout` 5 s, Generationszähler gegen Race mit `Invalidate`, `lastErr`-Deduplizierung der Logs bei dauerhaftem 403. Sortierung/Kompaktierung der Mitglieder vor dem Binärsuche-Zugriff (`Has`) korrekt.
- `internal/reconcile`: Zwei-Abruf-Regel (`due`/`MinGap`) für Austritt/Sperre und für Rollenentzug/-löschung sauber über Map-Rotation je Lauf umgesetzt; sofortiges Hinzufügen nur wenn Mitgliederverzeichnis verfügbar UND Subject gelistet (verhindert Rückholen gelöschter Personen über eine veraltete Rollenliste, wie in build.md ausgelegt); leeres Verzeichnis/leere Rollenliste/Fehler → kein Entfernen (AC 8); Direktgespräche unberührt; SSE + Zähler wie bei Handänderungen; gelöschte Gruppen → `files.Collect`.
- `store/roles.go` + `0005_role_groups.sql`: `role_id` nur bei `kind = 'group'`, eindeutiger Teilindex je Rolle, `notRoleBound` vor `AddMember`/`RemoveMember`, `RoleTakenError` mit `Member`-Flag (ID nur für Mitglieder sichtbar), `UnbindRole`/`JoinRoleGroup` ordnungsgemäß gegen zwischenzeitliche Änderungen abgesichert (`WHERE role_id = ?`, `RowsAffected`).
- `api/roles.go`/`api.go`: Fehlercodes wie in build.md ausgelegt (`members_with_role`, `invalid_role`, `not_in_role`, `409 role_taken`, `503 roles_unavailable`), `MaxMembers` für Rollengruppen ausgesetzt, `role_bound` über `storeError`.
- `module.json`: `core.roles.read` + Version `2026.11.2`, Recht ist laut `sdk/module.schema.json` bereits erlaubt.
- Tests decken alle Akzeptanzkriterien ab (Tabellen in `roledir_test.go`, `roledir_wiring_test.go`, `reconcile_test.go` mit `TestRoleFollows`/`TestLockedLeaves`/`TestUnavailableRemovesNobody`/`TestRoleDeleted`, `store/roles_test.go` `TestMigrationRoleGroups`, `api/roles_test.go`, `main_test.go` `TestRoleGroups`), wie im Hinweis-Abschnitt von build.md nachvollziehbar aufgeschlüsselt.
- Dokumentierte, bewusste Abweichung (Code-Duplikat `noneMatch`/`clientForLog`/`writeError` zwischen `memberdir` und `roledir`) ist für diesen Job vertretbar, da `memberdir` explizit nicht angefasst werden sollte; keine funktionale Auswirkung.

Keine Hinweise auf fehlende Zeitlimits, Ressourcenlecks, Polling-Anti-Pattern oder personenbezogene Daten in Logs gefunden.

Urteil: OK
