## Runde 1
Status: FERTIG
Commits: ff797172 finanzen: categories with templates and cost centres (F1a-ii)
Geändert:
- `modules/finanzen/internal/store/migrations/0002_categories.sql`: `settings.template`, Tabellen `categories` und `cost_centers` exakt nach „Schnittstelle für F1b“, CHECKs, Trigger (`key`/`direction`/`id` fest, kein `DELETE`), Indizes auf `created_by_sub`, eindeutige Indizes `lower(name)` und `department_id`.
- `internal/store/templates.go`: Katalog (26 Kategorien, Namen de/en) und Schlüssel je Vorlage nach R5.
- `internal/store/categories.go`: `Category`, `Categories`, `CreateCategory`, `PatchCategory`, `ApplyTemplate`, `checkCategory`, Fehler `ErrUnknownCategory`, `ErrCategoryInactive`, `ErrCategoryDirection`, `ErrKeyExists`, `ErrTooManyCategories`.
- `internal/store/costcenters.go`: `CostCenter`, `CostCenters`, `CostCenter(id)`, `CreateCostCenter`, `PatchCostCenter`, `checkCostCenter`, Fehler `ErrUnknownCostCenter`, `ErrCostCenterInactive`, `ErrNameExists`, `ErrDepartmentTaken`, `ErrTooManyCostCenters`.
- `internal/store/audit.go`, `settings.go`, `subjects.go`, `store.go`: neue Aktionen, `template` in den Einstellungen, Export (`categories_created` mit id/key, `cost_centers_created` nur id) und Löschung von `created_by_sub`.
- `internal/coredir/coredir.go`: gemeinsamer `get`, neu `DepartmentIDs` (behält nur IDs).
- `internal/fakecore/fakecore.go`: Abteilungen (`dep-chor`, `dep-fussball`) mit Beitragsarten, `SetDepartmentsStatus`, `DepartmentCalls`.
- `internal/api/categories.go`, `server.go`: sieben Routen, Fehlercodes, `Directory.DepartmentIDs`, `?active=all`.
- `internal/api/records.go`: `categories_created_by`, `cost_centers_created_by`, `department_directory` (memory); TOM und Zweck von `audit_log` ergänzt.
- `module.json`: 2026.11.2, `core.departments.read`, `right_names` von `finanzen.einrichten`.
- `README.md`, `docs/datenschutz/finanzen.md`: API Stand F1a-ii, neue Einträge, Abschnitt „Prüfpunkt R5“ mit Tabelle und R5-a…d.
- Tests: `store/categories_test.go` (Migration F1a→0002, Trigger, Katalog gegen R5-Tabelle der Doku Zeile für Zeile, `checkCategory`/`checkCostCenter`), `api/categories_test.go`, `api/costcenters_test.go` (Vorlagen, POST/PATCH-Regeln, Grenzen, Kern-Fälle, Audit, Export/Erase, Logs), `coredir_test.go`, angepasst `store_test.go`/`vos_test.go`.
Prüfungen: ./scripts/check – grün (`# skipped 0`)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Rechtename gekürzt:** `vos module validate` erlaubt höchstens 64 Zeichen; „Kasse einrichten: Einstellungen, Geschäftsjahre, Konten, Kategorien, Kostenstellen“ ist zu lang. Jetzt: „Kasse einrichten: Konten, Jahre, Kategorien, Kostenstellen“ / „Set up the treasury: accounts, years, categories, cost centres“.
- **Audit bei PATCH:** wie bei `ACCOUNT_CHANGED` je Art der Änderung eine Zeile (`UPDATED` und zusätzlich `DEACTIVATED`/`REACTIVATED`, wenn ein PATCH beides ändert); jede einzelne Änderung schreibt genau eine Zeile, eine wirkungslose keine. `ApplyTemplate` schreibt nur eine Zeile `TEMPLATE_APPLIED` (nicht je Kategorie), und nur wenn es etwas anlegt oder `settings.template` wechselt. `settings.updated_by_sub` setzt die Vorlage nicht (wer sie wählte, steht im `audit_log`).
- **Grenze 200 gilt auch für Vorlagen:** würde eine Vorlage über 200 Kategorien führen, legt sie nichts an (`409 too_many_categories`).
- **Kostenstellen:** `active` ist auch beim POST erlaubt (Vorgabe `true`), weil die Spec es für POST und PATCH nennt. Namensvergleich mit `strings.EqualFold` (ß ≠ SS); der DB-Index `lower(name)` sichert nur ASCII ab. `department_id`: 1–64 druckbare ASCII-Zeichen (vos-departments.v1 erlaubt 1–64 Zeichen). Der Handler fragt den Kern vor der Schreib-Transaktion (kein Netzaufruf in der Transaktion), bei PATCH nur, wenn sich die Abteilung ändert; `null` fragt nie. Reihenfolge: `400` → `404` → Kern (`422`/`503`) → `409`.
- `name_en` ist frei, aber wenn gesetzt 1–60 Zeichen ohne Steuer-/Formatzeichen (`""` ist `400`).
- Sortierung `name_de` binär (SQLite), Umlaute stehen hinten.
- **R5:** Die Tabelle in `docs/datenschutz/finanzen.md` ist wörtlich die der Spec; `TestCatalog` vergleicht sie mit dem Katalog. Englische Namen legt `templates.go` fest – bitte mitprüfen.
- `checkCategory`/`checkCostCenter` sind in F1a-ii nur in Tests benutzt (für F1b-i).
