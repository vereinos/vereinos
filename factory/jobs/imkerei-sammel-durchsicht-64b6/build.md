## Runde 1
Status: FERTIG (ERFOLGREICH)
Commits: f0036cc imkerei: batch inspection in the UI, idempotent inspect

Geändert:
- `modules/imkerei/internal/store/batches.go` – `InspectBatchHive`: nach `getBatch` (`RoleEditor`, über `changeBatch`) und **vor** Status/`current` prüft `batchReplay` eine gegebene `id`. Eintrag dieser Sammel-Durchsicht mit `inspectionId == id`, `hiveId` gleich, `created_by_sub` = Aufrufer → gespeicherter Stand mit `ErrReplay`, `next` = heutiges `current` (nur bei `IN_PROGRESS`); die Transaktion rollt zurück, nichts ändert sich. Sonst vorhandene `id` → `ErrIDTaken` (409). `BatchCurrent` trägt `ApiaryID` der Sammel-Durchsicht.
- `modules/imkerei/internal/api/batches.go` – `ErrReplay` → `200`; `hive` ist `*batchHiveInfo`, `null`, wenn das Volk heute an einem anderen Stand steht (Liste, Einzelabruf, `current`, `skip`, `inspect`). Export (`batchExportOut`) gibt `hive` ohnehin nicht aus – unverändert.
- `internal/api/batches_test.go` – `TestBatchInspectReplay` (tabellengetrieben: Wiederholung, Großschreibung, anderer Body → 200 mit gleicher `inspection`; andere Person, anderes Volk, andere Sammel-Durchsicht, `id` aus `POST /api/inspections` → 409; Viewer 403, Fremder 404, auch nach Abschluss; genau eine Durchsicht, Aktionen einmal, Rähmchen 10→12 einmal, `completedAt` unverändert; nach dem letzten Volk `200` mit `next:null`). `TestMoveHiveLeavesBatches` erweitert (AK 4: `hive` null, `hiveId` bleibt, Liste nennt den Namen nicht, das gebliebene Volk behält `hive`).
- `web/imkerei/src/lib/save.ts` – Art `batch.inspect`, `batchInspectCommand(batchId, input)` (setzt `body.id = newId()`, behält eine gegebene); `save.test.ts` (JSON-stabil, UUID v4, behält `id`); `save-only.test.ts` erfasst `POST …/batch-inspections/{id}/inspect` (mit Positiv-/Negativbeispielen für `skip` und Anlegen).
- `src/api/hooks.ts` – `useSubmit` generisch und macht auch `['batch-inspections']` ungültig; `useBatches`, `useBatch`, `useBatchCurrent` (Schlüssel `['batch-current', id]`, bewusst nicht unter `['batch-inspections']`), `useCreateBatch` (anlegen + `start`, ein gescheitertes `start` liefert `startError`), `useStartBatch`, `useDeleteBatch`, `useSkipBatchHive`, `useCancelBatchHive`. `lib/api.ts` die Aufrufe dazu.
- `src/pages/batch/batch-new.tsx` – Anlegen (`/apiaries/:id/batch/new`): Name vorbelegt, aktive Völker in Runden-Reihenfolge, ↑/↓, „Starten“.
- `src/pages/batch/batch-inspect.tsx` – Durchsehen (`/batch-inspections/:id/inspect`): Kopf, `aria-live`-Fortschritt, `<progress>`, Hinweise aus `useRound`, Kästchen für die geplante Durchsicht, Formular, „Jetzt nicht“/„Volk auslassen“/„Später“ mit Rückfrage, Umzug, Fehler 0/409/400, Abschluss-Seite. Auch ein `DRAFT` (direkt aufgerufen) lässt sich dort starten.
- `src/pages/batch/batch-section.tsx`, `src/pages/apiary-detail.tsx` – Knopf „Sammel-Durchsicht“, Abgrenzungstext, Abschnitt der offenen Sammel-Durchsichten (Fortsetzen/Starten/Löschen).
- `src/pages/inspection-form.tsx` – `InspectionForm` exportiert, `onDirtyChange`, `onCancel` optional, `more` (weitere Knöpfe, bekommen den Offline-Grund des Formulars).
- `src/components/confirm-dialog.tsx` – `offlineOk` für Rückfragen, die kein Netz brauchen („Später“).
- `src/types/index.ts`, `locales/de.json`, `en.json` – Typen und Texte (`batch.*`).
- `src/test/fake-server.ts` – `/api/batch-inspections*` wie das Modul, inkl. Wiederholung von `inspect` und `hive: null`; `src/batch.test.tsx` (AK 6, 7, Texte de/en ohne fehlende Schlüssel).
- `web/e2e/flows/imkerei/am-stand.spec.ts` – AK 8.
- `modules/imkerei/README.md` – Stand 2c-ii, Oberfläche (zwei neue Wege, Stand-Seite), Speichern, Endpunkt-Tabelle (`200`), Sammel-Durchsicht (Wiederholung, `hive: null` als Abweichung von Stockkarte). `factory/backlog.md` – Folgeeintrag aus imkerei-sammel-2b4d angepasst.

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, Go-Tests, Typecheck, vitest: imkerei 477 Tests, e2e-unit).
- `./scripts/browsercheck --flow am-stand` – grün (Exit 0, 4 Projekte); neue Seiten mit `vos.check` „Sammel-Durchsicht anlegen“, „Sammel-Durchsicht: Volk 2“, „Sammel-Durchsicht fertig“.
- `./scripts/browsercheck` komplett (nach dem letzten Code-Stand, Commit f0036cc) – grün, Exit 0: am-stand, grundablauf, planung je 4 Projekte, 0 Befunde. Hinweise, kein Fehler: axe ungeprüft 9, Ziele < 48 px (mobil) 11 (bekannte: Sprunglink, Brotkrume „Stände“, `color-contrast (ungeprüft)` hinter Modal; neu: Kontrollkästchen 20×20 auf der Anlegen-Seite). report.md: `[geschwärzt]`

Umgebung: `buildx` fehlt; wie in sdk-modul-menue-65b6 lag ein `docker`-Shim (`DOCKER_BUILDKIT=0`, ruft `/usr/bin/docker`) nur im Scratchpad vorn im `PATH`. System und Repo unverändert, `vos-test-core`/`vos-test-imkerei` nicht angefasst, kein Prune.

Review-Punkte: – (Runde 1)

Abweichungen / Entscheidungen:
- `hive: null` gilt immer, wenn das Volk an einem anderen Stand steht – auch wenn der Leser den neuen Stand erreicht (Spec; der Backlog-Eintrag hatte das noch offen gelassen).
- 409-Text: der bestehende aus 2c-i („Diese Kennung ist schon vergeben – bitte neu erfassen.“).
- „3 von 5“ im Abschnitt am Stand zählt `completed` (wie der Fortschrittsbalken), als „3 von 5 Völkern durchgesehen“.
- Abschluss-Minuten aus `completedAt − startedAt` (mindestens 1), weil `elapsedMinutes` nach dem Abschluss weiterläuft.
- Scheitert `start` beim Anlegen, bleibt die Anlegen-Seite stehen, meldet den Entwurf und bietet „Zurück zum Stand“ (dort „Starten“); ein zweites „Starten“ würde sonst eine zweite Sammel-Durchsicht anlegen.
- Das `PATCH {status:'CANCELLED'}` an die geplante Durchsicht läuft nach erfolgreichem `inspect` ohne zu warten; scheitert es, steht die Meldung über dem nächsten Volk, die geplante Durchsicht bleibt offen (keine Wiederholung angeboten).
- `inspect`, `skip` und Auslassen hängen am Elternteil der Seite (nicht am Volk-Schritt), damit ihre Rückrufe auch laufen, wenn der Schritt beim Wechsel ausgehängt wird.

Hinweise für Reviewer:
- Reihenfolge im Store: Rechte (`getBatch` mit `RoleEditor`) → `batchReplay` → Status/`current`. Eine fremde `id` liefert nur `409`, nie Inhalt.
- Hinweis der Browserprüfung (kein Fehler): Kontrollkästchen 20×20 px auf der Anlegen-Seite; das Label drumherum ist 48 px hoch, wie im Durchsicht-Formular.

## Runde 2
Status: FERTIG
Commits: 7fc6d54 imkerei: show load error and loading state for batch section
Geändert:
- `web/imkerei/src/pages/batch/batch-section.tsx` – bei `isPending` eine schlichte Statuszeile („Sammel-Durchsichten werden geladen …“, `role="status"`), bei `isError` ein Hinweis (`Alert`, `role="alert"`) mit „Noch einmal versuchen“ (`refetch`); ohne Netz (Status 0) ein eigener Text. Bewusst nicht `ErrorView`: das ersetzt bei 403/404 die ganze Seite, hier ist es nur ein Abschnitt der Stand-Seite. Der Text sagt, dass vielleicht eine offen ist – damit der Fehler nicht wie „keine offen“ aussieht.
- `web/imkerei/src/locales/de.json`, `en.json` – `batch.loading`, `batch.loadError`, `batch.loadOffline`.
- `web/imkerei/src/batch.test.tsx` – Fehlerfall (500: Text ohne Servertext, kein „Fortsetzen“, Wiederholen zeigt danach die Liste; 0 auf Englisch mit „Try again“) und Ladefall (GET zurückgehalten → Ladezeile, danach Liste).
- `factory/backlog.md` – auf den Stand von `main` zurückgesetzt. Geändert werden sollte die Zeile „Imkerei: Folgen aus imkerei-sammel-2b4d (niedrig)“: Punkt „nach Umzug eines Volks zeigt eine alte Sammel-Durchsicht … weiter Name, Status und Stand-ID des Volks“ als erledigt in 2c-ii (job imkerei-sammel-durchsicht-64b6) markieren – `hive` ist dann immer `null`, auch wenn der Leser den neuen Stand erreicht; der Satz zu `warn`/offene Durchsicht als „in 2c-i (Runde) und 2c-ii (Sammel-Durchsicht) in der Oberfläche beachtet“.
Prüfungen: ./scripts/check – grün (vitest batch.test.tsx 21 Tests). `./scripts/browsercheck --flow imkerei/am-stand` (docker-Shim `DOCKER_BUILDKIT=0` im Scratchpad) – grün, Exit 0, 4 Projekte, 0 Befunde; Hinweise: axe ungeprüft 1, Ziele < 48 px (mobil) 3. Report: [geschwärzt] Testcontainer nicht angefasst, kein Prune.
Review-Punkte:
- UX 1 [mittel] Fehler beim Laden der Sammel-Durchsichten – behoben.
- UX 2 [niedrig] Ladezustand – behoben.
- UX 3 / UI 1 [niedrig] Kontrollkästchen 20×20 px – nicht geändert (Label 48 px hoch, gleiches Muster wie Durchsicht-Formular; Reviews verlangen keine Änderung). Kandidat für einen Folgeeintrag.
- Code 1 [niedrig] doppelte Prüfung in `batchReplay` – nicht geändert (Review: „keine Änderung nötig“).
- Code 2 Backlog – auf Wunsch des Orchestrators zurückgenommen (s. o.).
Hinweise für Reviewer: Ladezeile ist absichtlich nur Text (kein Skeleton), damit die Stand-Seite nicht springt, wenn keine Sammel-Durchsicht offen ist.
