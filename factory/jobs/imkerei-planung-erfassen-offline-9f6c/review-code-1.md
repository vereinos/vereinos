# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (gofmt, vet, Go-Tests, Modul-Manifeste, shellcheck, Web-Typecheck, vitest)

## Befunde
(keine)

Geprüft im Einzelnen:
- Backend `inspections.go`/`inspections_ifopen_record_test.go`: `SameInspection(was, dst)` wird bei `ifOpen` auf einer nicht mehr geplanten Durchsicht korrekt als Bedingung für `200`/`409` genutzt (wiederverwendet, keine neue Funktion); der Tabellentest deckt genau die in der Spec verlangten Fälle ab (anderswo erledigt mit anderem Inhalt → 409 nichts geschrieben; eigene Wiederholung mit/ohne `ifUpdatedAt` → 200 ohne neues `updated_at`; Absagen wiederholt → 200; `ifOpen`+`ifUpdatedAt` bei geänderter Planung → 409; fremdes Volk → 404 vor 409). Zugriffsprüfung bleibt vor `ifOpen`/`ifUpdatedAt`.
- `plan.record` als eigene Art: `save.ts`, `queue.ts` (`QUEUE_KINDS`, `replaceOrAdd` ersetzt nur den `body` eines wartenden `plan.record` derselben Durchsicht und behält dessen Vorbedingungen, Konflikt → `'conflict'`), `inspection-form.tsx` (nur `InspectionEditPage`, `InspectionForm` unverändert) – entspricht der Spec, `isEdit`/„Meine Änderung anwenden“ bleiben unberührt.
- `ifUpdatedAt` entfällt korrekt, wenn ein eigener wartender `plan.create`/`plan.reschedule` die Planung bewegt (`insp-local.ts` `plannedInspection`, Test „after a waiting move … without ifUpdatedAt“).
- `recordable`/`plan-local.ts`: Bedingungen (updatedAt ohne `extra`, oder `created` aus wartendem `plan.create`, kein Konflikt) stimmen mit Kriterium 3 überein; `projectPlans` behandelt `plan.record` korrekt (geplant bleibt → Datum/Notiz übernehmen, sonst entfernen, im Konflikt Marke ohne Body-Übernahme).
- `followPlan`/`keepPlans`/`plansKeepable`: Reihenfolge (sofort `plan:` nachziehen, danach `keepPlans` nur mit Netz, `ownStore`, Schreibrecht und Rolle OWNER/EDITOR) ist in `sync.ts` und `hooks.ts` wie in der Spec verdrahtet; Tests in `record-offline.test.tsx` decken Erfolg, fehlendes `editHives` und fremdes Konto ab.
- `/queue`: Bezeichnung, 409/404-Texte, „Neu erfassen“ (neue Kennung, alter Eintrag verworfen) stimmen mit Spec und i18n (de/en) überein.
- `/vos/records`: Eintrag `offline-queue` einmalig erweitert (Zweck, Kategorien inkl. Planungsnotiz/Änderungszeit/`extra`), `vos_test.go` prüft die neuen Texte.
- Tests sind verhaltensorientiert (vitest über `localInspection`/`localInspections`/`replaceOrAdd`/`sync`/UI-Flows, Go-Tabellentest über HTTP), keine Implementierungsdetails.
- Keine toten Codepfade, keine neue Abhängigkeit, keine Migration – wie in Build-Notizen vermerkt.
- Browserprüfung laut Build-Protokoll grün (bekannter flüchtiger Kontrastbefund in `imkerei/planung`, nicht von diesem Job verursacht, durch Wiederholung bestätigt flüchtig) – nicht erneut gestartet, wie vorgegeben.

Urteil: OK
