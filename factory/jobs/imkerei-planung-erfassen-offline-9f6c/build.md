## Runde 1
Status: FERTIG
Commits: eb65b04 imkerei: record planned inspections and plan with notes offline
Geändert:
- `modules/imkerei/internal/api/inspections.go` – `inspectionPatch.change`: bei `ifOpen` auf nicht mehr geplanter Durchsicht gilt nur `store.SameInspection(was, dst)` als Wiederholung (200 ohne Schreiben), sonst 409.
- `modules/imkerei/internal/api/inspections_ifopen_record_test.go` (neu) – Tabellentest: geplant (mit/ohne `ifUpdatedAt`) → 200; anderswo am selben Tag mit anderem Inhalt erledigt → 409, nichts gespeichert; eigene Wiederholung (mit/ohne Basis) → 200 ohne neues `updated_at`; anderswo abgesagt → 409; Absagen wiederholt → 200; `ifOpen`+`ifUpdatedAt` bei geänderter Planung → 409; fremdes Volk → 404 vor 409.
- `modules/imkerei/internal/api/vos.go`, `vos_test.go` – Eintrag `offline-queue`: Zweck (Planen mit Notiz, Erfassen geplanter Durchsichten), Kategorien (Notiz der Planung in wartenden Befehlen und `plan:`, Änderungszeit, `extra`), kein zweiter Eintrag.
- `web/imkerei/src/lib/save.ts` – `planRecordCommand(id, input, ifUpdatedAt?)`, Art `plan.record`.
- `web/imkerei/src/lib/queue.ts` – `plan.record` in `QUEUE_KINDS`; `replaceOrAdd` ersetzt auch den `body` eines wartenden `plan.record` derselben Durchsicht, Vorbedingungen (`ifOpen`, `ifUpdatedAt`) des wartenden Eintrags bleiben; Konflikt → `'conflict'`.
- `web/imkerei/src/lib/offline.ts` – `StoredPlan` mit `notes`, `updatedAt`, `extra`; `savePlans` speichert nur diese Felder (weiter max. 100, nur unter `ownStore`).
- `web/imkerei/src/lib/plan-local.ts` – Notiz aus `plan.create`, `plan.record` (geplant → Datum/Notiz, sonst entfernt, bei Konflikt bleibt sie mit Marke), `created`, `recordable()`, `followPlan()` (zieht `plan:` nach einem gelungenen `plan.*`/`plan.record` sofort nach, `updatedAt` aus der Antwort).
- `web/imkerei/src/lib/insp-local.ts` – `localInspection` findet Planungen aus `plan:` bzw. eigenem wartendem `plan.create` mit darübergelegtem `plan.record` (`planned`, `recordable`; `updatedAt` entfällt bei wartendem eigenem `plan.create`/`plan.reschedule`); `localInspections` listet erfasste (`COMPLETED`) wartende `plan.record`.
- `web/imkerei/src/lib/sync.ts`, `app.tsx` – nach Erfolg `followPlan`, nach dem Lauf `keepPlans(apiaryId)` je betroffenem Stand, nur wenn `plansKeepable` (Netz, Store des gebundenen Kontos, Schreibrecht und Rolle OWNER/EDITOR aus `apiaries`-Schnappschuss).
- `web/imkerei/src/api/hooks.ts` – `useSubmit`: `plan.record` über `replaceOrAdd`, `followPlan` vor `keepPlans`; `editState` berücksichtigt `plan.*`; `invalidateSynced` lädt lokale Planungen neu; `useQueuedCreate` nimmt auch `plan.record` (ohne Vorbedingungen) für „Neu erfassen“.
- `web/imkerei/src/components/planning.tsx` – `PlanDialog` mit Notiz auch ohne Netz über die Warteschlange; `Row` zeigt „Durchsicht erfassen“ offline bei `recordable`; Notizen der lokalen Planungen werden angezeigt.
- `web/imkerei/src/pages/inspection-form.tsx` – nur `InspectionEditPage`: bei `planned` `save.send(..., planRecordCommand, …)` mit Ziel `{hiveId, hiveName, apiaryName, apiaryId}`, Gruppe Volk; gesperrt bei Konflikt eines Planungs-Eintrags; Hinweis „kann ohne Netz nicht erfasst werden“ bei nicht `recordable`. `InspectionForm` unverändert.
- `web/imkerei/src/pages/queue.tsx` – Bezeichnung, 409 „Die Planung wurde inzwischen erledigt, abgesagt oder geändert“, 404 wie `plan.*`, „Neu erfassen“ öffnet das vorbelegte Erfassen-Formular (`{from}`), neue Kennung, alter Eintrag wird verworfen.
- `web/imkerei/src/locales/{de,en}.json` – neue Texte (`queue.kind.plan.record`, `queue.reason.planChanged`, `inspection.offline.lockedPlan`, `inspection.offline.notRecordable`).
- Tests: `record-offline.test.tsx` (neu, 14 Tests: Akzeptanzkriterien 3–7 und `replaceOrAdd`), `lib/plan-local.test.ts` (Kriterium 2), angepasst `plan-offline.test.tsx`, `planning.test.tsx` (Notizfeld jetzt offline vorhanden), `test/fake-server.ts` (`ifOpen` vergleicht Inhalt wie der Server).
- `web/e2e/flows/imkerei/planung-offline.spec.ts` – Ablauf 3 „Geplante Durchsicht ohne Netz erfassen“ und Ablauf 4 „… Konflikt“; Ablauf 1 erwartet jetzt „Durchsicht erfassen“ ohne Netz.
- `modules/imkerei/README.md` („Ohne Netz“, Planen, Datenarten), `docs/browserpruefung.md` – dokumentiert inkl. Restrisiko (ohne `ifUpdatedAt` nach eigenem `plan.reschedule`).

Prüfungen:
- `./scripts/check` – grün (Exit 0; gofmt, vet, Go-Tests, Manifeste, shellcheck, Web-Typecheck und vitest: imkerei 742 Tests).
- `./scripts/browsercheck --flow planung-offline` – grün, 4 Abläufe × 4 Projekte: `.worktrees/imkerei-planung-erfassen-offline-9f6c/.cache/browsercheck/planung-offline-2/report.md`
- `./scripts/browsercheck` komplett – Exit 1: alle Abläufe grün (am-stand, bearbeiten-offline, grundablauf, karte, offline, planung-offline, sammel-offline, volk-offline, sdk/nav) außer einem axe-Befund `color-contrast` in `imkerei/planung` · desktop-hell auf einem Header-Link der Stand-Seite (von diesem Job nicht geändert, nur 1 von 4 Projekten): `.worktrees/imkerei-planung-erfassen-offline-9f6c/.cache/browsercheck/full-9f6c-1/report.md`
- Wiederholung `./scripts/browsercheck --flow planung` – grün in allen 4 Projekten: `.worktrees/imkerei-planung-erfassen-offline-9f6c/.cache/browsercheck/planung-9f6c-2/report.md` (Befund oben vermutlich flüchtig, Übergang/Fokus beim Screenshot).
- (Erster Lauf `planung-offline-1` scheiterte mit Exit 2 am Docker-Build-Cache – „parent snapshot does not exist“, vermutlich durch parallele Jobs; Wiederholung lief.)

Review-Punkte: – (Runde 1)

Abweichungen / Hinweise für Reviewer:
- `plan.record` landet ohne eigenes `group` (Gruppe = Volk), damit es hinter `plan.create`/`plan.reschedule` derselben Planung bleibt.
- „Erfassen“ ohne Netz ist auch für eine Planung aus einem **abgelehnten** eigenen `plan.create` gesperrt (Konflikt sperrt immer), entspricht der Spec.
- Nach Speichern offline führt die Seite zum Volk (Ansage „Durchsicht für … ohne Netz gespeichert“), nicht zur Durchsichtsseite: eine geplante Durchsicht hat ohne Netz keine Detailseite in der Planungsliste; die erfasste erscheint unter den letzten Durchsichten des Volks mit „wartet“.
- `followPlan` legt bei `plan.create` ohne Eintrag in `plan:` die Planung in jedem Stand an, dessen `hives:`/`plan:` das Volk kennt; `keepPlans` danach ersetzt das ohnehin durch den Server-Stand.
- `plansKeepable` liest die Rolle aus dem Schnappschuss `apiaries` (wie `useKeepable` die Rolle des Stands prüft, nur ohne React).
- Fake-Server `ifOpen` vergleicht jetzt Notizen/Beobachtungen, analog zur Go-Änderung.
- `factory/backlog.md` nicht geändert; keine Migration; keine neue Abhängigkeit.

## Merge mit main
Status: FERTIG
Commits: 662756d Merge branch 'main' into factory/imkerei-planung-erfassen-offline-9f6c; 8a54d83 Test treatment lock when recording a plan offline
Konflikt: nur der Import-Block in `web/imkerei/src/pages/inspection-form.tsx` – HEAD brauchte `isPlanStep, planOf` aus `@/lib/plan-local` (gesperrte Planung), main `useOnline` aus `@/lib/online` (Behandlungs-Sperre). Beide Importe behalten; der Rest der Datei (Sperre `treatmentOffline` in `InspectionForm`, `foreign`-Prop, plan.record-Zweig in `InspectionEditPage`) wurde von Git ohne Konflikt zusammengeführt.
Behandlungen bei plan.record: Die Sperre sitzt in `InspectionForm` und gilt damit für alle drei Speicherwege der Bearbeiten-Seite (unsent, plan.record, PATCH). Ohne Netz nimmt schon der Dialog keine Behandlung an; wurde eine mit Netz hinzugefügt oder geändert und das Netz fällt weg, ist „Speichern“ gesperrt („Behandlungen nur mit Netz.“). `InspectionEditPage` gibt `foreign={a.role !== 'OWNER'}` weiter.
Geändert:
- `web/imkerei/src/pages/inspection-form.tsx` – Konflikt gelöst (beide Importe).
- `web/imkerei/src/record-offline.test.tsx` – neuer Test: beim Erfassen einer geplanten Durchsicht ohne Netz sperrt der Dialog eine Behandlung; eine mit Netz hinzugefügte sperrt „Speichern“ ohne Netz, es entsteht kein Eintrag; ohne sie geht plan.record in die Warteschlange. Gegenprobe: mit abgeschalteter Sperre schlägt der Test fehl.
Prüfungen:
- `./scripts/check` – grün (Exit 0), nach Merge und nach dem Test.
- `./scripts/browsercheck --flow imkerei/planung-offline` – grün, 4 Projekte, 0 Befunde.
- `./scripts/browsercheck --flow imkerei/behandlungen` – grün, 4 Projekte, 0 Befunde.
Hinweise für Reviewer: `factory/backlog.md` kommt nur aus main im Merge mit, nicht von diesem Job geändert. Kein Push.
