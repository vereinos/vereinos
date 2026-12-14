## Runde 1
Status: FERTIG
Commits: 81020b5 imkerei: offline follow-ups for plans, batches and the queue
Geändert:
- `web/imkerei/src/pages/round/round-page.tsx`: Abschluss der geplanten Durchsicht schickt `ifOpen: true`, solange die Runde das Volk noch nicht gespeichert hat (Punkt 1).
- `web/imkerei/src/lib/save.ts`: `updateInspectionCommand` nimmt optional `{ ifOpen }` (4. Parameter), sonst unverändert.
- `web/imkerei/src/pages/batch/batch-inspect.tsx`: `planCancelCommand` statt `updateInspectionCommand`, weiter in Gruppe `batch:<id>`; ein `409` darauf zeigt mit Netz keinen Fehler (Punkt 2).
- `web/imkerei/src/lib/sync.ts`: `closedAlready` – `409` auf `plan.cancel` der Gruppe `batch:…` entfernt den Eintrag und hält nichts auf; `followReschedule` – nach durchgegangenem `plan.reschedule` mit `updatedAt` bekommen spätere wartende `plan.record` derselben Planung ohne `ifUpdatedAt` diesen Wert (in IndexedDB und in der laufenden Liste, unter dem Lock des Laufs) (Punkte 2, 3); `MAX_WAIT_MS` kommt jetzt aus `queue.ts`.
- `web/imkerei/src/lib/queue.ts`: `MAX_WAIT_MS` exportiert; `initQueue` normalisiert `attempts`/`nextTryAt` (Punkt 4).
- `web/imkerei/src/lib/offline.ts`: `saveApiaries` löscht `batch:<id>` nicht mehr gelisteter Stände bei leerer Gruppe (Punkt 5).
- `web/imkerei/src/pages/queue.tsx`: `inspection.update` mit `ifOpen` nutzt die Plan-Gründe (`409` → `planClosed`) (Punkt 6).
- `web/imkerei/src/locales/de.json`, `en.json`: `inspection.offline.notRecordable` gekürzt; `queue.reason.planClosed`/`planChanged` mit Handlungshinweis (Punkt 6).
- `modules/imkerei/internal/store/batches.go`: Prüfung auf doppelte Völker vor `createReplay` (`BatchError`), `batchReplay` prüft das Volk nur noch über `ours` (Punkt 7).
- Tests: `round.test.tsx` (ifOpen, zweites Speichern ohne, Konflikt mit `planClosed` in `/queue`), `batch.test.tsx`/`batch-offline.test.tsx` (Body `{status:'CANCELLED', ifOpen:true}`, Art `plan.cancel`; `409` im Abgleich erledigt, Folgeschritt im selben Lauf; `409` außerhalb Sammel-Durchsicht bleibt Konflikt; mit Netz kein Fehler), `record-offline.test.tsx` (`ifUpdatedAt` aus der Antwort der Verschiebung), `offline.test.tsx` (`initQueue`-Normalisierung, verwaiste Sammel-Schnappschüsse), `store/batches_test.go` („a hive twice“ → `BatchError`, „more hives“ jetzt mit drittem Volk), `api/batches_replay_test.go` (Wiederholung mit doppelten `hiveIds` → 400), `api/inspections_ifopen_test.go` („notes on cancelled“ → 409, nichts geschrieben); Texte in `plan-offline.test.tsx`/`record-offline.test.tsx` angepasst.
- `web/imkerei/src/unsent-offline.test.tsx`: `LATER.nextTryAt` von +1 h auf +10 min (= `MAX_WAIT_MS`), sonst setzt die neue Normalisierung in `initQueue` die Wartezeit zurück.
- `web/e2e/flows/imkerei/sammel-offline.spec.ts`, `docs/browserpruefung.md`: nach „Netz an“ ist `offline.banner` ohne Neuladen verschwunden (Punkt 8).
Prüfungen: ./scripts/check – grün (im ersten Lauf rot nur durch `unsent-offline.test.tsx`, dessen Testwert +1 h die neue Normalisierung auslöste; Test angepasst, zweiter Lauf grün). `./scripts/browsercheck --flow imkerei/sammel-offline` – grün (Exit 0, 4 Projekte, 0 Befunde; Hinweise: axe ungeprüft 2, Ziele < 48 px mobil 9 – bekannt, kein Fehler).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `closedAlready` gilt nur für `plan.cancel` mit Gruppe `batch:…` und Status 409; der Eintrag wird ohne `applyStep` entfernt (Pfad `/api/inspections/…`, `batchOf` ist dort ohnehin `null`). `saved = true`, damit die Seiten neu laden.
- `followReschedule` ändert nur Einträge nach dem Index der Verschiebung (Liste nach `createdAt` sortiert) mit gleichem `path`, Zustand `waiting` und ohne `ifUpdatedAt`; die laufende Liste wird mitgeändert, da `entries.entries()` lazy liest.
- `batchReplay`: das gelesene `hive_id` der Durchsicht entfällt; `ours` verlangt einen Eintrag der Sammel-Durchsicht mit `HiveID == in.HiveID` und `InspectionID == in.ID`. Die zurückgegebene `HiveID` ist `in.HiveID`.
- `ifOpen` der Runde: `{ ifOpen }` als 4. Parameter von `updateInspectionCommand`, Typ `true | undefined`, `plain()` lässt `undefined` weg.
- README nicht angefasst (Spec nennt keine Stelle; paralleler Job).

## Runde 2
Status: FERTIG
Commits: aac2665 imkerei: fix small review findings of the offline batch round
Geändert:
- `modules/imkerei/internal/store/batches.go` – `batchReplay` liest `hive_id` wieder mit, eine verschobene Durchsicht (`hive_id != in.HiveID`) ist `ErrIDTaken`; Store-Meldung für doppelte Völker jetzt wortgleich mit der API („hiveIds must not repeat a hive“).
- `modules/imkerei/internal/store/batches_test.go` – Tabelle „repeat“/„moved to another hive“ am Ende von `TestInspectBatchRollsBack` (dort entsteht die Durchsicht; `TestBatchReplay` prüft nur das Anlegen der Sammel-Durchsicht, ohne erfasste Durchsicht).
- `web/imkerei/src/lib/sync.ts` – bei `closedAlready` läuft `followPlan(e, undefined)` wie im Erfolgsfall; für `plan.cancel` braucht es keine Antwort (der Plan fällt aus `plan:` heraus), Apiary landet in `plans` für `keepPlans`.
- `web/imkerei/src/batch-offline.test.tsx` – prüft, dass `p1` nach dem 409 aus `plan:a1` verschwindet (ohne den Fix rot).
- `web/imkerei/src/locales/{de,en}.json`, `web/imkerei/src/pages/queue.tsx` – Handlungshinweis als eigener Schlüssel `queue.reason.planNext`, in der Warteschlange an `planClosed`/`planChanged` angehängt; angezeigter Text unverändert.
Prüfungen: ./scripts/check – grün
Review-Punkte:
- Security niedrig (batchReplay nach Verschiebung): behoben.
- UX niedrig (Hinweissatz doppelt gepflegt): behoben.
- Code niedrig 1 (`closedAlready` ohne `followPlan`): behoben, ohne Umbau möglich.
- Code niedrig 2 (zwei Texte für doppelte hiveIds): behoben.
- UI niedrig (Screenshot `/queue` mit `planClosed` bei 360 px): nicht Teil dieser Runde (browsercheck laut Auftrag nicht nötig); `<dd>` mit Fließtext bricht normal um.
Hinweise für Reviewer: Der Testfall „moved to another hive“ steht in `TestInspectBatchRollsBack` statt `TestBatchReplay`, weil nur dort eine Durchsicht der Sammel-Durchsicht existiert.
