## Runde 1
Status: FERTIG
Commits: 358105b Add departments, fee types and memberships to the core · b1900b0 Add the departments API and the member list filter · 581ca20 Wire departments into vos-core, access report and records
Geändert:
- `core/internal/store/migrations/0040_departments.sql` – Tabellen `departments`, `fee_types`, `department_memberships` (STRICT, Zweck je Spalte), Indizes, Trigger (fremde Beitragsart, Überlappung, Beginn vor Eintritt, `joined_on` hinter Beginn, Beitragsart wechselt Abteilung nicht), `club.structure_wizard` mit Abgrenzung zu `wizard`/`wizard_step`.
- `core/internal/store/departments.go` (+ Test) – Erkennung der Trigger-Meldungen; Tabellentest der Migration auf leerer und auf 0039-Datenbank mit Mitgliedern.
- `core/internal/departments/` – neues Paket (nur Standardbibliothek): Dienst mit genau einer Schreibfunktion je Art (`changeStructure`, `changeMemberships`), Guards `SetMembershipGuard`/`SetStructureGuard` (Vertrag aus Konzept Abschnitt 6), Grenzen, Zyklus-/Tiefenprüfung in der Transaktion, Kurzschlüssel-Vorschlag, Status `current|future|past`, `fee-change`, `PurgeExpired`, `Subtree`/`MembersIn`/`DepartmentsOf`, Assistentenstand, `ExportOf`; HTTP-Handler für alle Pfade aus Spec Punkt 4.
- `core/internal/access` – Recht `core.departments.write` in `CoreRights` und `AdminRights`; Tests in `access`, `roles` nachgezogen.
- `core/internal/members` – `MemberFilter`, `SetDepartmentFilter`, `ErrUnknownDepartment`, `ListOptions.Department/Subtree`, `CountMatching`; `List`/`Count` mit `id IN (SELECT value FROM json_each(?))`; `?department=&subtree=` im Handler (`invalid`/`unknown`, nie 500); `joined_on = after_department_start`.
- `core/cmd/vos-core` – `departments_wiring.go` (Dienst, Filter, drei Mounts, eigener `purgeJob`, Auskunftsabschnitt), `main.go`, `dataexport_wiring.go`.
- `core/internal/dataexport` – Abschnitt `department_memberships` (Regex für Abschnittsnamen erlaubt `_`), Go-i18n de/en, Golden-Bericht mit dem Abschnitt neu erzeugt.
- `core/internal/records` – Eintrag `department_memberships` am Ende von `records.Core` (+ Test de/en).
- `web/app` – nur Rechteliste und Text `roles.right.core_departments_write` (de/en), damit Rollenverwaltung und `TestAdminRightsMatchWebUI` stimmen; keine Oberfläche (1b).
- Doku: `docs/abteilungen.md` (Regeln + API), `docs/datenschutz/abteilungen.md`, `docs/datenschutz/pruefprotokoll.md`, `docs/datenschutz/auskunft.md`, `docs/mitglieder.md`, `docs/rollen.md`.
Prüfungen: ./scripts/check – grün (`# skipped 0`, nach `cd web && pnpm install`)
Review-Punkte: – (Runde 1)

Akzeptanzkriterien 1a, je Test:
1. `store.TestMigration0040Departments` (leer und ab 0039 befüllt, alle Trigger per SQL).
2. `departments.TestCreateDepartment`, `TestUpdateDepartment`, `TestDepthAndLimits`, `TestDeleteDepartmentAndFeeType`, `TestDepartmentsAPI` (400 `cycle`/`too_deep`, 409 `exists`/`in_use`).
3. `TestChangeFee` (zwei Abteilungen, 2026-12-31/2027-01-01, genau ein `member.department_fee_change`).
4. `TestLeavingMakesMembershipsPast` (keine Zeile geändert, Rücknahme → `current`).
5. `TestDepartmentsAPIRights` (401, 403 mit `rights`, Liste mit `any:true`, `members.write` ohne `departments.write`, kein Protokoll).
6. `members.TestDepartmentFilter`, `TestAPIDepartmentFilter`, `TestMembersDoesNotImportDepartments` (Importgraph über `go/parser`, transitiv), `main.TestDepartmentsWiring` (echter Handler, Unterabteilungen, keine beendeten, `invalid`/`unknown`).
7. `TestMemberErasureCascades`, `TestDepartmentsWiring` (`EraseNow`), Migrationstest (Kaskade per SQL).
8. `TestPurgeExpired` (feste Uhr, Grenze 31.12./1.1., `reason=retention`, Auslöser `system/departments`).
9. `TestMembershipBoundToMember`, `TestMembershipsAPI` (404, B unverändert, kein Eintrag); UUIDv4 in mehreren Tests geprüft.
10. `TestMembershipGuard` (vorher/nachher bei add/update/remove/fee-change, künftiger Beginn, Rollback), `TestStructureGuard`.
11. `main.TestDataExportWiring` (ZIP enthält `core/department_memberships.json` mit Pfad), `records.TestDepartmentMemberships`, Golden-Bericht.
12. `TestNoNamesInLogsAndAudit` (Protokolleinträge und slog-Ausgabe), dazu Prüfung im Auskunfts-Wiring-Test.

Abweichungen / Entscheidungen:
- **Code `after_end`** (nicht in der Liste der Spec): `fee-change` mit Stichtag nach dem Ende der Zugehörigkeit. Kein vorhandener Code passt; dokumentiert in `docs/abteilungen.md`.
- **`too_many`-Felder** `departments`, `fee_types`, `memberships`; `invalid` für falsch getypte `parent_id`/`fee_type_id`/`ended_on` im PATCH und für den Assistentenstand.
- **Unbekannte/falsch geformte `parent_id`** beim Anlegen/Verschieben → `400 parent_id = unknown` (die Spec unterscheidet `invalid`/`unknown` nur beim Mitgliederfilter).
- **`fee-change` verlangt `fee_type_id`** (`required`); Wechsel zu „keine Beitragsart“ geht über `PATCH`.
- **`PurgeExpired` ruft den Membership-Guard nicht auf**: Er löscht nur beendete Zeiträume, die nichts gewähren; der Guard bräuchte ein `by`. Im Paketkommentar und in `docs/abteilungen.md` festgehalten. Löschungen per Kaskade (Mitglied gelöscht) laufen ebenfalls ohne Guard.
- **`current_members`** zählt direkte Zugehörigkeiten je Abteilung (nicht Unterabteilungen); die Oberfläche kann summieren.
- **Abschnittsname** `department_memberships` braucht `_` im Namensmuster von `dataexport` (`^[a-z]+(_[a-z]+)*$`), Datei `core/department_memberships.json`.
- **Ropa-Golden** hängt nicht an `records.Core` (eigener `goldenCore`), daher dort keine Änderung; der neue Eintrag ist über `markdown_test` (alle Einträge erscheinen) und `records.TestDepartmentMemberships` abgedeckt.
- `docs/abteilungen.md` schon in 1a angelegt (Regeln und API), weil Migration, Recht und Datenschutz-Doku darauf verweisen; 1b ergänzt Oberfläche, Assistent, Export/Import und Hilfe.

Hinweise für Reviewer:
- Für 1b offen: `members.Import` kann beim Aktualisieren von `joined_on` jetzt auf den Trigger `members_joined_before_departments` laufen und bricht dann den ganzen Import mit einem internen Fehler ab (die Vorschau weiß nichts von Zugehörigkeiten). Import mit Abteilung und „Neues Mitglied“ mit Abteilung sollen `departments.Service.Add` nutzen; für einen Import in einer Transaktion braucht es eine Tx-Variante, die über `changeMemberships` läuft.
- Membership-Guard bekommt `by` als Akteurs-ID (String) wie im Konzept; Strukturänderungen ohne Guard-Relevanz (Anlegen, Umbenennen, Schlüssel) rufen den Structure-Guard nicht auf.
- Wirksamkeit nutzt die Serverzeitzone wie `members.Status` (`now().Format(DateOnly)`).
- Routen unter `/api/v1/members/{id}/departments` hängen als eigener Mount im Server-Mux (spezifischer als `/api/v1/members/`); der Mitglieder-Handler kennt sie nicht.
