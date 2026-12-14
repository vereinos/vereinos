# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (590 Vitest-Tests, Go-Tests, gofmt/vet, Module-Manifeste, report.test.ts); Browserprüfung laut build.md grün, nicht erneut ausgeführt.

## Befunde

Keine Befunde mit Einstufung „hoch“ oder „mittel“. `projectBatch` (`web/imkerei/src/lib/batch-local.ts`) wurde Zeile für Zeile gegen `modules/imkerei/internal/store/batches.go` geprüft:

- `current`/`currentIndex`: erster `PENDING`-Eintrag nach `order`, dann `id` – entspricht `current()` im Store.
- `start`: `DRAFT` → `IN_PROGRESS`, `startedAt = step.createdAt` – entspricht `StartBatch`.
- `skip`: nur beim aktuellen Volk, nur `IN_PROGRESS`; `order = max(alle Order)+1`, `skippedCount+1` – entspricht `SkipBatchHive`; ein Skip eines nicht aktuellen Volks bleibt wie im Store ohne Wirkung (lokal ohne Fehlermeldung, der Server meldet dann den Konflikt, wie die Spec verlangt).
- `inspect`: nur aktuelles Volk, setzt `COMPLETED` mit `inspectionId`/`completedAt`, danach `completeIfDone` – entspricht `InspectBatchHive`.
- `leaveOut`: `PENDING` → `CANCELLED`; ein `COMPLETED`-Eintrag bleibt `COMPLETED`; nichts ändert sich, wenn die Sammel-Durchsicht schon `COMPLETED` ist – entspricht `CancelBatchHive` (keine zusätzliche Bindung an `IN_PROGRESS`, wie im Store).
- `completeIfDone`: ohne `PENDING`-Eintrag wird die Sammel-Durchsicht `COMPLETED` – entspricht der gleichnamigen Store-Funktion.
- `inspection.update` (Abschluss der geplanten Durchsicht) hat laut `applyStep`-`default`-Zweig korrekt keine Wirkung auf die Projektion, wie von der Spec verlangt.
- Reihenfolge der Anwendung: `byTime` sortiert nach `createdAt`, dann `id` – passend zu `command()` in `lib/save.ts`, das `createdAt` streng steigend vergibt (`lastAt = Math.max(Date.now(), lastAt + 1)`), sodass Erstellen und Starten eines Klicks nicht vertauschen können.
- `batch-local.test.ts` deckt alle in der Spec genannten Randfälle ab (Skip/Inspect eines nicht aktuellen Volks, Auslassen eines erledigten Volks, letztes Volk, DRAFT-Fälle) tabellengetrieben und orientiert sich ausdrücklich an `store/batches_test.go`.

Gruppen-Konflikte (`lib/queue.ts`, `lib/sync.ts`): `groupOf = group ?? hiveId` hält in `run()` spätere Einträge derselben Gruppe zurück (`held.add(groupOf(e))`), andere Gruppen/Völker laufen weiter; alte Einträge ohne `group` verhalten sich wie vor diesem Job. Getestet in `batch-offline.test.tsx` für 400/404/409, inkl. Nachweis, dass andere Batches und alte 2g-i-Einträge weitergehen.

Basis-Speicherung: `enqueue` schreibt die Basis nur, wenn noch keine da ist (`there.result === undefined`), ein Erfolg beim Sync trägt den Schritt per `removeCommandInto`/`applyStep` sofort in die Basis ein, ein direkter Online-Erfolg ebenso (`updateSnapshot` in `useSubmit`). Das verhindert, dass eine veraltete Seitenansicht die Basis überschreibt, und vermeidet das in der Spec befürchtete Zurückspringen der Anzeige; mit Test abgesichert („ein Schritt, der durchgeht, landet in der Basis“).

`syncNow({added})`: Läuft ein Sync schon, merkt sich `again = true` und hängt nach Abschluss einen weiteren Lauf an – verhindert, dass ein frisch eingereihter Schritt (mit Netz, wartende Gruppe) beim gerade laufenden Durchlauf übersehen wird. Web Locks (`withSyncLock`, `ifAvailable: true`) verhindern parallele Läufe mehrerer Tabs; ohne Web-Locks-API läuft `fn` einfach durch, was laut Kommentar harmlos ist, da dieselbe ID nur einmal gezählt wird.

Kleine, nicht blockierende Beobachtung (niedrig): In `useSubmit` (`hooks.ts`, `groupWaits`-Prüfung vor `submit`) besteht ein theoretisches TOCTOU-Fenster zwischen `groupWaits` und `enqueue`/`submit`, falls zwei Schritte derselben Gruppe praktisch gleichzeitig ausgelöst werden – die UI lässt das aber laut Ablauf nicht zu (ein Formular/ein Knopf je Schritt), daher keine Änderung nötig.

Tests sind durchgehend verhaltensbezogen (UI-Flüsse mit `renderApp`, Fake-Server, `fake-indexeddb`), nicht auf Implementierungsdetails fixiert; sie decken AK1–AK11 jeweils mit eigenen, benannten Fällen ab. `save-only.test.ts` sichert zusätzlich ab, dass kein Schreibzugriff der Sammel-Durchsicht außer `DELETE` der ganzen Sammel-Durchsicht `lib/save.ts` umgeht, und dass `api.ts` die alten Mutationsfunktionen nicht mehr hat.

Urteil: OK
