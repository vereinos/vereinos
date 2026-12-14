## Runde 1
Status: FERTIG
Commits: 04151d5 imkerei: work through a batch inspection without network; d64581f imkerei: load the current batch hive anew only after a sync
Geändert:
- `web/imkerei/src/lib/save.ts` – `SaveKind` um `batch.create|start|skip|leaveOut`, `method` um `DELETE`; Bauer `batchCreateCommand`, `batchStartCommand`, `batchSkipCommand` (`{hiveId, actionId}`), `batchLeaveOutCommand`; `createdAt` streng steigend (mindestens letzter Wert + 1 ms); `batchOf`, `isQueued`, `Saved.batch`; `DELETE` ohne Body.
- `web/imkerei/src/lib/api.ts` – `createBatch`/`startBatch`/`skipBatchHive`/`cancelBatchHive` entfernt, `activeHives` (`GET /api/hives?apiaryId=`) neu.
- `web/imkerei/src/lib/batch-local.ts` (neu) – reine Funktionen `projectBatch`, `applyStep`, `currentOf`, `batchOnly`, `draftBatch` nach den Regeln von `store/batches.go`.
- `web/imkerei/src/lib/queue.ts` – `QUEUE_KINDS` mit allen Batch-Schritten, `QueueEntry.group?`, `QueueLabel.batchName?`, `groupOf` (`group ?? hiveId`); `enqueue` legt die Basis in derselben Transaktion ab (nur wenn noch keine da ist); `removeCommandInto`, `removeGroup`, `readGroup`, `updateSnapshot`, `groupWaits`; `prune` lässt `batch:<id>` mit wartender Gruppe stehen. Keine neue DB-Version.
- `web/imkerei/src/lib/sync.ts` – Zurückhalten über `groupOf`; Erfolg eines Batch-Schritts landet in derselben Transaktion in der Basis; „Verwerfen“ von `batch.create` entfernt Gruppe und Basis; `syncNow({added})` lässt einem laufenden Abgleich einen weiteren folgen.
- `web/imkerei/src/lib/offline.ts` – Schnappschüsse `batch:<id>` (≤ 50, nur offene, nur bei leerer Gruppe) und `hives:<apiaryId>` (in `refreshRounds`, gleicher Takt/gleiche Stände), `localBatch`/`localBatches`, `offlineHive`; Offline-Stand meldet `hives`.
- `web/imkerei/src/api/hooks.ts` – `useSubmit` queued Batch-Schritte offline/bei `0` und mit Netz, solange die Gruppe Einträge hat (danach `syncNow`), wendet direkte Erfolge auf die Basis an; `useBatches`/`useBatch`/`useBatchCurrent` liefern die Projektion, solange die Gruppe wartet, offline das Gerät; `useFormHive`, `useKeepHives`, `invalidateSynced` (nur nach Abgleich auch `['batch-current']`); alte Batch-Mutationen entfernt.
- Seiten `batch-new.tsx`, `batch-inspect.tsx`, `batch-section.tsx`, `apiary-detail.tsx`, `queue.tsx`, `inspection-form.tsx` (`queue`-Prop), `confirm-dialog.tsx` (`queue`-Prop), `offline-reason.tsx` (Hinweis „Ohne Netz – wird später übertragen.“ statt Sperrgrund), `states.tsx` (`QueueFullError` in `MutationError`).
- `locales/de.json`, `en.json` – neue Texte (offline.later, batch.savedOffline/completePlannedOffline/formOffline/conflict/toQueue/deleteOffline/deleteWaiting, queue.kind.batch.*, queue.batch, queue.discardGroupText_*), Banner-Text angepasst.
- Tests: `lib/batch-local.test.ts` (neu, AK1), `batch-offline.test.tsx` (neu, AK2–AK10), `save.test.ts`, `save-only.test.ts` (AK11), angepasst `batch.test.tsx`, `round.test.tsx`, `offline.test.tsx`; `test/fake-server.ts` mit `lose` (Antwort geht nach Annahme verloren).
- `web/e2e/flows/imkerei/sammel-offline.spec.ts` (neu), `docs/browserpruefung.md`, `modules/imkerei/README.md` (Stand, Oberflächen-Tabelle, Speichern, Ohne Netz, Sammel-Durchsicht, Datenarten), `modules/imkerei/internal/api/vos.go` (nur Texte von `offline-queue`).
Prüfungen:
- `./scripts/check` – grün (vitest 590 Tests).
- `./scripts/browsercheck` (komplett) – grün, Exit 0, 25 Läufe inkl. `imkerei/sammel-offline`, `imkerei/offline`, `imkerei/am-stand`: `/home/[geschwärzt]/vereinos/.worktrees/imkerei-sammel-offline-ui-706d/.cache/browsercheck/20261102T163450Z/report.md`. Docker-Shim mit `DOCKER_BUILDKIT=0` nur im Scratchpad vorn im `PATH` (wie sdk-modul-menue-65b6); Testcontainer nicht angefasst, kein Prune, kein Push.
- Ein früherer Volllauf (vor d64581f) war rot: `am-stand` lud nach dem letzten Volk `…/current` neu (400), weil `invalidateSaved` `['batch-current']` mit erfasste – behoben, mit Vitest abgesichert. Im selben Lauf einmal axe `color-contrast` in `planung` (desktop-hell, Planen-Abschnitt, nicht berührt); im Folgelauf grün, vermutlich Flake.
Review-Punkte: – (Runde 1)
Abweichungen / Hinweise für Reviewer:
- `vos.go` geändert, obwohl „kein Backend“: nur die Texte von `/vos/records` `offline-queue`, wie die Spec unter Doku verlangt; kein Verhalten.
- Die Basis wird beim Einreihen nur geschrieben, wenn noch keine da ist (statt die angezeigte Basis immer zu übernehmen): `saveBatch` läuft nach jedem Laden vor der Anzeige, und direkte Online-Erfolge werden zusätzlich in die Basis übernommen; so kann eine veraltete Seitenansicht die Basis nicht überschreiben.
- Projektion wendet auch Einträge im Zustand `conflict` an (laut Spec); die Seite zeigt also den abgelehnten Schritt mit Hinweis + Link `/queue`.
- Ansage bei Speichern in die Warteschlange mit Netz (wartende Gruppe) ist „<Volk> gespeichert.“, ohne Netz „<Volk> ohne Netz gespeichert.“.
- Browserprüfung: Runde/Völker werden gespeichert, indem „Sammel-Durchsicht“ online geöffnet wird (laut Spec Speicherpunkte: `refreshRounds` im 15-Minuten-Takt und Öffnen von „Sammel-Durchsicht anlegen“); die Stand-Seite selbst speichert nichts. Der Ablauf wartet per IndexedDB-Abfrage auf beide Schnappschüsse.
- `useOfflineReason({queue:true})` zeigt den Hinweis jetzt auch in der Runde (gleiches Verhalten wie gefordert, einheitlich).
- „Verwerfen“ eines anderen Schritts der Gruppe entfernt nur ihn; die Projektion zeigt danach den Stand ohne ihn.
