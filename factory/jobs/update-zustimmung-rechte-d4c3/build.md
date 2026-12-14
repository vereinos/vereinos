## Runde 1
Status: FERTIG
Commits: c07e81f Apply module updates with consent, rights only after success
Geändert:
- `core/internal/store/migrations/0038_module_update_consents.sql` – neue Tabelle (PK `module_id`, `version`, `manifest_sha256`, `manifest` BLOB, `changes`, `account_id`, `job_id` ('' bis zur Annahme), `created_at`, STRICT, CHECKs).
- `core/internal/store/migrate_test.go` – Test 0038 auf leerer DB und ab Stand 0037, CHECKs.
- `core/internal/modules/updates.go` (neu) – Zeilen lesen/schreiben, `reserveUpdate` (Abgleich, `409 busy`, Zeile, `module.update_consented`), `settleUpdates`/`SettleUpdates`/`settleLocked` (succeeded bzw. installierte Version ohne offenes Update → `UpdateManifest`, failed → löschen, > 7 Tage → löschen), `applyUpdate`.
- `core/internal/modules/manage.go` – Body von update mit `consent` (`checkConsent`: `database` → `409 update_unsupported`, unbekannt/doppelt → 400), Detail `consent` in `module.update_requested`, Reihenfolge in `startJob` (Bindung → `reserveUpdate` → `StartJob` → bei Fehler Zeile löschen, sonst `job_id`), Abgleich in `GET …/jobs` nach `recordEnd`.
- `core/internal/modules/handler.go` – `Provisioner.UpdateManifest`, `Options.Store` (Pflicht) und `Options.Now`, Mutex `updates`; `CatalogManifest` liefert jetzt die Bytes statt des Hashes.
- `core/internal/modules/jobs.go` – `JobRequest.Consent` (nur bei update gesendet, nur wenn nicht leer), `ConsentKinds`, Code `update_unsupported`, `CatalogManifest` gibt die rohen Bytes zurück.
- `core/internal/oidc/clients.go` – `SetManifestTx`: nur `manifest`/`updated_at`, gleiche Prüfungen und `oidc.client_set`-Details wie `SetClientTx`, `ErrUnknownClient` ohne Client.
- `core/cmd/vos-core/modules_wiring.go`, `main.go` – `provisioner.UpdateManifest` (ohne Client kein Fehler, danach `reload`), `Store` an den Handler, `SettleUpdates` beim Start.
- `core/internal/supervisor/update.go` – `updateOptions.consent`, `checkChanges` (`unsupportedChanges` → `update_unsupported`, Menge ≠ consent → `consent_required`) vor dem Pull **und vor „up to date“**, `updatedCompose` setzt `internal` am Modulnetz und `--to <id>:<port>` im Relay.
- `core/internal/supervisor/jobs.go`, `codes.go` – `jobRequest.Consent` (nur update, feste Liste, keine Duplikate, sonst 400), `CodeUpdateUnsupported`.
- Tests: `supervisor/update_consent_test.go` (neu, Akzeptanz 1–3), `modules/updates_test.go` (neu, Akzeptanz 4, 5, 7), `oidc/clients_test.go` (Akzeptanz 6), `vos-core/modules_provision_test.go` (Ende-zu-Ende mit echtem Handler und echter DB), angepasste Erwartungen in `update_test.go`, `signedcatalog_test.go`, `manage_test.go`, `provision_test.go`, `handler_test.go`, `jobs_test.go`, Fake-Supervisor in `modules_wiring_test.go` (Manifest je Anfrage, `succeed()`).
- `core/internal/records/records.go` – Verarbeitung `module_update_consents` (Frist 7 Tage, ohne Empfänger) im Verzeichnis.
- `web/app/src/lib/modules.ts`, `locales/de.json`, `locales/en.json` – Code `update_unsupported` mit Text.
- `docs/supervisor.md` – Schritt 3/8 von Update, Socket-Auftrag `update` mit `consent`, neuer Abschnitt „Update mit Zustimmung“ (Reihenfolge, Abgleich, abgelehnte Fälle, Restfenster beim Entzug von Rechten); `docs/datenschutz/pruefprotokoll.md` (`consent`, `module.update_consented`, `oidc.client_set` nach dem Update); `docs/datenschutz/verzeichnis.md` (achte Verarbeitung nur im Verzeichnis).
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“). Ein erster Lauf war rot durch einen zeitabhängigen Test in `web/app/src/pages/admin-terminal.test.tsx` bei Last 22 (imkerei-Tests per SIGKILL beendet); unverändert wiederholt grün. In `WT/web` vorher `pnpm install --frozen-lockfile` (node_modules fehlte, sonst wäre web übersprungen).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichung Spalte `account_id`:** ohne Fremdschlüssel auf `accounts` (nur Längen-CHECK). Grund: Wie der Akteur im Prüfprotokoll nennt sie, wer gehandelt hat; die Zeile lebt höchstens 7 Tage; ein `ON DELETE CASCADE` hätte bei Kontolöschung das Übernehmen still verhindert. Im Verzeichnis dokumentiert, nicht Teil der Auskunft (das Prüfprotokoll nennt dasselbe Konto).
- **Supervisor prüft die Änderungen jetzt vor „up to date“** (auch auf der CLI). Sonst könnte ein Kern-Update auf die gleiche Version mit anderem Manifest im Katalog `succeeded` melden, ohne dass jemand die Änderungen geprüft hat, und der Kern würde das Manifest übernehmen. Folge für die CLI: gleiche Version mit anderen Rechten im Katalog ergibt `consent_required` statt „up to date“.
- `database` und hinzukommende/wegfallende Oberfläche ergeben `update_unsupported` für **alle** Aufrufer (auch CLI), vorher `consent_required`. `transport` prüft vorab weiter selbst (`consent_required`), unverändert.
- `consent:["database"]` ergibt `409 update_unsupported` schon bei der Prüfung des Bodys, also vor `module.update_requested` (wie `400 invalid_request`); Akzeptanz 4 verlangt nur „ohne StartJob“.
- Abgleich in `recordEnd`: umgesetzt als ein Aufruf von `settleUpdates` am Ende von `GET …/jobs` (nach allen `recordEnd`) mit derselben Jobliste, nicht je Job. Ein bekannter, laufender Auftrag wird nie über die Versionsregel übernommen; die Versionsregel gilt nur, wenn der Auftrag dem Supervisor unbekannt ist, und verlangt `Update == ""`. Ein Mutex hält Abgleich und Anlegen bis zum Eintragen der `job_id` auseinander.
- Scheitert `UpdateManifest` dauerhaft (z. B. Zählerkonflikt), loggt jeder Abgleich (also jedes Polling von `GET /jobs`) einen Fehler, bis die 7 Tage um sind. Vorprüfung vor `StartJob` steht in der Spec unter „Später“.
- `CatalogManifest` (Interface `Supervisor`) gibt jetzt `(m, raw []byte, err)` statt `(m, sha, err)`; der Kern rechnet `ManifestSHA256(raw)` selbst.

## Runde 2
Status: FERTIG
Commits: 4312ea7 Require a new version for updates, recreate network on egress change
Geändert:
- `core/internal/store/migrations/0038_module_update_consents.sql` – Spalte `from_version` (`''` oder 5–32 Zeichen) direkt in 0038 (noch nicht gemergt).
- `core/internal/store/migrate_test.go` – Test 0038 mit `from_version`, auch `''` und ungültigem Wert.
- `core/internal/modules/manage.go` – `installedVersion`: vor der Zeile `GET /v1/modules`; gleiche Version → `409 not_newer` (bestehender Code), Supervisor ohne Antwort → `503 supervisor_unavailable`; Sperre `h.updates` jetzt ausdrücklich nach dem Eintragen der `job_id` bzw. dem Löschen der Zeile freigegeben (kein `defer` mehr); nach angenommenem `install`/`remove` Zeile des Moduls unter `h.updates` löschen.
- `core/internal/modules/updates.go` – `pendingUpdate.fromVersion` lesen/schreiben; Versionsregel bei unbekanntem Auftrag verlangt zusätzlich `from_version != version`; `applyUpdate` loggt einen bleibenden Fehler je Zeile (Modul + Hash) nur einmal als ERROR, Wiederholungen auf DEBUG; `dropUpdate` vergisst den Merker.
- `core/internal/modules/handler.go` – Merker `applyFailed` (unter `h.updates`).
- `core/internal/modules/updates_test.go` – neue Tests `TestUpdateSameVersion`, `TestSettleUnknownJob` (aktualisiert / gescheitert und zurückgerollt / ohne `job_id` / gleiche Version vorher), `TestSettleFailedSameVersion`, `TestInstallRemoveDropUpdate` (inkl. abgelehntem Auftrag: Zeile bleibt), `TestSettleLogsFailureOnce`; Update ohne Zustimmung im bestehenden Test jetzt auf 2026.11.0, Zeile prüft `fromVersion`.
- `core/internal/supervisor/update.go` – gleiche Version mit anderer `module.json` (Bytes) → `not_newer` vor `checkChanges` und vor „up to date“; `recreateNetworkIfChanged`: ändert sich `internal` des Modulnetzes, vor `compose up` ein `compose down` mit der alten `compose.json` (Volumes bleiben), im Rollback ebenso nach dem Zurückschreiben (auch wenn die neue `compose.json` unlesbar ist).
- `core/internal/supervisor/update_consent_test.go` – Fake-Docker prüft `down`/`up`-Folge (nur bei egress-Änderung `down`, Rollback `down, up, down`, Compose-Dateien der `down`s), `TestUpdateConsentNetworkDownFails`, `TestUpdateConsentSameVersion` (gleiche Version/gleicher Digest: gleiches Manifest → Erfolg ohne Docker; andere Rechte mit Zustimmung bzw. nur Ressourcen → `not_newer`, nichts geändert, kein Pull).
- `core/internal/supervisor/update_test.go` – CLI-Fall „same version and digest, other manifest“ (Exit 2).
- `web/app/src/locales/de.json`, `en.json` – `consent_required` ohne „eine andere Datenbank“/„another database“.
- `docs/supervisor.md` – Update Schritt 3, 8, 10 (not_newer, Netz neu anlegen, Rollback); „Update mit Zustimmung“: `409 not_newer`, `from_version`, Sperrfenster, Löschen bei install/remove, Versionsregel mit `from_version`, einmaliges Log.
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“, Protokoll `WT/.cache/check-r2.log`).
Review-Punkte:
- security [mittel] Update auf gleiche Version: behoben, beide Wege (Kern `409 not_newer` + `from_version` in der Versionsregel) und Supervisor `not_newer` bei gleicher Version mit anderer `module.json`; Tests (a) `TestSettleUnknownJob`, `TestSettleFailedSameVersion`, (b) `TestUpdateConsentSameVersion`, `TestUpdateSameVersion`.
- ux/code [mittel/niedrig] Text `consent_required`: behoben (de/en).
- security [niedrig] Zeile bei remove/install löschen: behoben, `TestInstallRemoveDropUpdate`.
- security [niedrig] Netz bei egress-Änderung: behoben über ausdrückliches `compose down` vor `up` (Update und Rollback); Tests mit Fake-Docker.
- security/code [niedrig] Log-Flut bei dauerhaft scheiterndem `UpdateManifest`: behoben (einmal je Zeile, Merker im Speicher), `TestSettleLogsFailureOnce`.
- code [niedrig] Sperre in `startJob`: behoben, explizites `Unlock` direkt nach `job_id`/Löschen der Zeile, Kommentar angepasst.
- ux [niedrig] CLI-Feldnamen und Doku-Stil: laut Auftrag nicht übernommen.
Hinweise für Reviewer:
- Die gleiche-Version-Prüfung im Supervisor vergleicht die Bytes der gespeicherten `module.json` mit dem Katalog. Folge für die CLI: bietet der Katalog dieselbe Version mit anders formatierter oder um `name`/`resources` geänderter `module.json`, endet `update` jetzt mit Exit 2 („an update needs a new version“) statt „up to date“. Bei Installation aus dem Katalog sind die Bytes identisch (install schreibt die Rohbytes).
- `compose down` bei egress-Wechsel entfernt Container und Netz (nicht die Volumes) kurz vor dem `up`; die Ausfallzeit entspricht etwa der bisherigen Neuerstellung. Ein Modul mit Datenbank bleibt nach Rollback wie bisher aus (`down, up, down`).
- Der Log-Merker lebt nur im Speicher: nach einem Neustart des Kerns erscheint der Fehler einmal erneut.
- Ein Update eines Moduls, das der Supervisor nicht führt, bekommt `from_version = ''` und scheitert beim Supervisor mit `not_installed`; der Kern lehnt es nicht selbst ab.

## Runde 3
Status: FERTIG
Commits: 446c303 Refuse updates of uninstalled modules, always down on rollback
Geändert:
- `core/internal/modules/manage.go` – `installedVersion`: Führt der Supervisor das Modul nicht, antwortet der Kern `409 not_installed` (bestehender Code mit Text in de/en) ohne Zeile und ohne `StartJob`, mit WARN-Log nur mit Modul-ID.
- `core/internal/modules/updates.go` – Versionsregel bei unbekanntem Auftrag verlangt zusätzlich `from_version != ""`; Kommentar zu `fromVersion` angepasst.
- `core/internal/modules/updates_test.go` – `TestUpdateSameVersion` um den Fall „Modul nicht gelistet“ (409 `not_installed`, keine Zeile, kein Auftrag) ergänzt; `TestSettleUnknownJob` um „no version before“ mit und ohne `job_id` (nie übernommen).
- `core/internal/modules/manage_test.go`, `core/cmd/vos-core/modules_provision_test.go` – Fake-Supervisor listet das Modul jetzt, damit das Update angenommen wird.
- `core/internal/supervisor/update.go` – Rollback ruft nach dem Zurückschreiben der Dateien immer `ComposeDown` (alte `compose.json`, Volumes bleiben) statt `recreateNetworkIfChanged(updated, previous)`; das Lesen der neuen `compose.json` vor dem Zurückschreiben entfällt. Der Update-Weg selbst ist unverändert.
- `core/internal/supervisor/update_test.go` – Erwartungen der Rollback-Folge: nach `stop` jetzt `down, up` (ohne DB), `down` (sqlite), `down, up db` (postgres); unterbrochenes Update `stop, down, up`.
- `core/internal/supervisor/update_consent_test.go` – neu `TestUpdateConsentRollbackDownFails`: Update bringt egress, Start scheitert, `down` im ersten Rollback scheitert (Dateien zurück, Markierung bleibt); `update --rollback` ruft trotz gleicher `compose.json` `down` (mit `internal: true`) vor `up`.
- `docs/supervisor.md` – Update Schritt 10 (Rollback immer mit `compose down`), „Update mit Zustimmung“ Schritt 2/4 und Abgleich (`409 not_installed`, leeres `from_version` gilt nie als Erfolg).
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“, Protokoll `WT/.cache/check-r3.log`).
Review-Punkte:
- security [niedrig] 1 `from_version = ''`: behoben, beide Wege (Kern `409 not_installed` vor der Zeile, Versionsregel nur mit nicht leerem `from_version`); Tests in `TestUpdateSameVersion`, `TestSettleUnknownJob`.
- security [niedrig] 2 Rollback nach gescheitertem `down`: behoben, Rollback ruft immer `ComposeDown`; Test `TestUpdateConsentRollbackDownFails`.
Hinweise für Reviewer:
- Folge für alle Rollbacks (auch CLI, auch ohne egress-Wechsel): Container und Netz werden vor dem Neustart der alten Version entfernt; Volumes bleiben. Die Ausfallzeit ist ohnehin schon gegeben, weil das Modul vorher gestoppt ist.
- Ein Webtext für `not_installed` beim Anlegen ist nicht nötig: Der Code hat Texte unter `modules.jobCodes`; eine Oberfläche für Updates über den Kern gibt es noch nicht.
- Hinweis aus Runde 2 („der Kern lehnt es nicht selbst ab“) ist damit überholt.
