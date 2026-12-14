## Runde 1
Status: FERTIG
Commits: b7c4d8b Suggest roles from module manifests on install and update
Geändert:
- `sdk/module.schema.json` – `provides.role_hints` (≤ 10, `role` mit Muster, `not enum [admin, rights]`, Namen wie `right_names`, `rights` 1–32 eindeutig).
- `core/internal/manifest/manifest.go` – Typ `RoleHint`, `validateRoleHints` (nur Rechte aus `provides.rights`, `admin`/`rights` reserviert, doppelte Rolle, Namen per `validLabel` plus ohne Zeilen-/Absatztrenner, die der Rollendienst ablehnt), `ParseInstalled` lässt ungültige Vorschläge weg und meldet `provides.role_hints`, `RoleHint()`, `ValidRoleHints()` für die Prüfung der Supervisor-Antwort; Tests in `rolehints_test.go` (tabellengetrieben, Schema-Abgleich, Imkerei-Manifest).
- `core/internal/roles/roles.go` – `Origin`/`ApplyDefinitionsFrom` (Herkunft `source=module_hint`, `module=<id>` in allen Einträgen; `ApplyDefinitions` unverändert ohne Herkunft, Transport bleibt gleich), `Grants`/`Grants.MayManage` für die Vorschau der Eskalationsregeln; Tests in `definitions_test.go`.
- `core/internal/supervisor/catalog.go` – `role_hints` je Katalogeintrag mit den Rechtenamen der Katalogversion.
- `core/internal/modules/jobs.go` – Katalog-Client prüft `role_hints` (verwirft sie als Ganzes bei Fehler, Log `problem=role_hints`).
- `core/internal/modules/rolehints.go` (neu), `manage.go`, `handler.go` – Anreicherung im Katalog (`state`, `missing`, `role_name`, `role_rights`, `holders`, `allowed`, `reason`), nur für Module mit Oberfläche; neuer Endpunkt `POST /api/v1/modules/{id}/role-hints` mit `manage(true, …)`, 4 KiB, `DisallowUnknownFields`, Name/Rechte aus dem installierten Manifest; Optionen `Roles` und `InstalledManifest`.
- `core/cmd/vos-core/modules_wiring.go` – verdrahtet `c.roles` und `installedManifest` (gespeichertes Manifest des OIDC-Clients).
- `web/app/src/lib/modules.ts`, `components/module-role-hints.tsx` (neu), `module-dialogs.tsx`, `module-update-dialog.tsx`, `pages/admin-modules.tsx` – Abschnitt „Vorgeschlagene Rollen“ in Hinzufügen und Update, Übernahme nach `succeeded`, Dialog mit frischer Vorschau bei `changed`, Ergebnis mit Link zu den Rollen bei Fehler; i18n `modules.roleHints.*` in de/en.
- `modules/imkerei/module.json` – nur `role_hints` (`imker`, `imkerei-lesen`) und Version 2026.11.7; `packaging/module-images.json` ohne `imkerei`; `modules/imkerei/internal/api/mcptool_test.go` erwartet 2026.11.7.
- Doku: `sdk/pflicht-endpunkte.md` (neuer Abschnitt), `docs/supervisor-schnittstelle.md` (Katalogfeld, Endpunkt), `docs/rollen.md` (Abschnitt, Prüfprotokoll), `docs/hilfe/de|en/module.md` und `rollen.md`, `docs/konzept-vereinsstruktur.md` (Lücke „Bezeichnungen für Modul-Rechte“ als erledigt), `docs/browserpruefung.md` (neuer Ablauf).
- Tests: `core/internal/modules/rolehints_test.go` (Katalogzustände, Eskalation, alle Endpunkt-Fälle inkl. Transaktion und Prüfprotokoll mit echtem `roles.Service`), `jobs_test.go`, Supervisor-Katalogtest, Wiring-Test, vitest `admin-modules-role-hints.test.tsx`, Browserablauf `web/e2e/flows/core/modul-rollen.spec.ts`.
- `core/internal/guests/lifecycle_test.go` – außerhalb des Umfangs, aber nötig für grünes `./scripts/check`: der Fall „host leaves today“ nutzte `time.Now()` gegen eine feste Testuhr (2026-11-16) und scheitert seit heute (2026-11-17) auch ohne diese Änderung; jetzt `e.clock.now()`.
Prüfungen: ./scripts/check – grün (`# skipped 0`, web mit `pnpm install`); `./scripts/browsercheck --core` – grün, 84/84 (21 Abläufe × 4 Projekte, inkl. neuem `core/modul-rollen` mit geöffnetem Hinzufügen-Dialog der Imkerei, 360 px/Desktop, hell/dunkel, axe ohne Fehler).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Keine Kern-Migration.
- „Installiert“ heißt für den Endpunkt: der Kern hat einen OIDC-Client mit gültigem Manifest. Nur solche Module haben Rechte im Rollenkatalog; deshalb zeigt der Katalog Vorschläge nur bei `ingress: true`, sonst `[]`.
- Eskalation in der Vorschau: `allowed` = `Grants.MayManage` auf die Rolle nach dem Übernehmen (bestehende ∪ vorgeschlagene Rechte) – deckt Regel 3 und 4 ab; die eigentliche Prüfung macht `ApplyDefinitionsFrom` in der Transaktion erneut. Für ein noch nicht installiertes Modul hat ein Nicht-Admin dessen Rechte nie, also `escalation`.
- Erweitern sendet `from_name`/`from_rights` der gesehenen Rolle; der Kern setzt Name = `from_name` und Rechte = Vereinigung. Veraltete Werte → `ErrChanged` → 409, nichts geschrieben. `create` für eine inzwischen vorhandene Rolle ebenfalls 409.
- Namen neuer Rollen werden getrimmt (der Rollendienst lehnt Leerraum am Rand ab); Zeilen-/Absatztrenner lehnt schon die Manifest-Prüfung ab.
- Konflikt mit imkerei-lager-3b erwartet in `modules/imkerei/module.json` (Version 2026.11.7, beide identisch), `packaging/module-images.json` und `modules/imkerei/internal/api/mcptool_test.go` (beide setzen 2026.11.7).
- `lang` der Übernahme: `de` bei deutscher Oberfläche, sonst `en` (`roleHintLanguage`).

## Runde 2
Status: FERTIG
Commits: 1668335 Merge branch 'main' into factory/rollen-vorschlaege-9d69 (ohne Konflikt, nur `factory/backlog.md`); feefb5b Bind role hint takeover to the rights the page showed
Geändert:
- `core/internal/modules/rolehints.go` – jeder `apply`-Eintrag muss `rights` (die gezeigten vorgeschlagenen Rechte) enthalten, sonst 400 `invalid_request`; weichen sie als Menge von `hint.Rights` des installierten Manifests ab, 409 `changed`, nichts geschrieben (`sameRights`, Reihenfolge und Doppelte egal). Geprüft wird vor `ApplyDefinitionsFrom`, alles oder nichts.
- `core/internal/modules/rolehints_test.go` – alle Bodies mit `rights`; neue Fälle „without the seen rights“ (400) und „other rights than seen“ (409); neuer Test `TestRoleHintsUpdatedBetweenPreviewAndApply`: Vorschau lesen, installiertes Manifest durch eine Fassung mit einem Recht mehr ersetzen, Übernahme mit den gesehenen Rechten → 409 ohne Änderung an Rollen, Zuweisungen und Prüfprotokoll; mit den neuen Rechten (andere Reihenfolge) → 204.
- `web/app/src/lib/modules.ts` – `RoleHintChoice.rights`, `roleHintChoices` schickt `h.rights` des Katalogeintrags mit; der bestehende „neuer Stand“-Dialog lädt bei 409 den Katalog neu und sendet dann die neuen Rechte.
- `web/app/src/pages/admin-modules-role-hints.test.tsx`, `web/e2e/flows/core/modul-rollen.spec.ts` – erwartete Bodies mit `rights`; der vitest-Fall zu 409 zeigt jetzt einen Vorschlag mit einem zusätzlichen Recht und prüft, dass die zweite Übernahme die neuen Rechte sendet.
- `docs/supervisor-schnittstelle.md`, `docs/rollen.md` – `rights` im Body und der neue Grund für `409 changed`.
Prüfungen: ./scripts/check – grün (`# skipped 0`); `./scripts/browsercheck --core` – grün (exit 0, 120 Tests).
Review-Punkte:
- security-1 [niedrig] Bindung an die gesehene Fassung – behoben (gesehene `rights` je Vorschlag statt `manifest_sha256`: der Katalog liefert die Rechte schon, und eine Änderung nur an Namen oder anderen Manifestteilen blockiert die Übernahme so nicht unnötig).
- ux-1 [niedrig] 1 (Deckkraft des Grund-Texts) und 2 (Reihenfolge der Zeilen) – nicht übernommen: Darstellung bzw. Verhalten, nicht nur Text/Doku; Review sagt „keine Blockade“/„kein Muss“.
- code-1 [niedrig] 1 und 2 – reine Vermerke ohne Änderungsbedarf.
Hinweise für Reviewer:
- `rights` ist Pflicht (kein optionales Feld), damit ein Client die Bindung nicht durch Weglassen umgehen kann.
- Verglichen wird nur die Rechtemenge des Vorschlags; ein geänderter Name in einem Update ist kein Konflikt (er wird ohnehin nur beim Anlegen genutzt und kommt aus dem Manifest).
