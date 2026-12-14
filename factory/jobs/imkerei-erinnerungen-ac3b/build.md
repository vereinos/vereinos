## Runde 1
Status: FERTIG
Commits: 75eb8b0 imkerei: tasks from inspections, treatments and harvests (W3); 358cc0a e2e: answer the harvest follow-up wizard in the honey flow
Geändert:
- `modules/imkerei/internal/store/migrations/0021_tasks.sql`: Tabellen `tasks` (eindeutiger Index je Volk und Art für offene Aufgaben, Trigger: offene Wartezeit-Aufgabe geht mit ihrer Behandlung, `apiary_id` folgt einem umziehenden Volk) und `task_settings`.
- `…/migrations/0019_placeholder.sql`, `0020_placeholder.sql`: **Platzhalter** (`SELECT 1;`), weil 0019/0020 von parallelen Jobs kommen; beim Merge zählt deren echte Datei.
- `modules/imkerei/internal/store/tasks.go` (+ Test): `EnsureTask`, Aufgaben aus Haken abgeschlossener Durchsichten, `syncWithdrawalTask`, Abfrage mit Zugriffsregeln, `UpdateTask`, `CreateHarvestTask`, Einstellung, `DueTaskNotices`/`MarkTasksNotified`, `PurgeTasks` (90 Tage), Export.
- `store/inspections.go`, `store/actions.go`: Haken → Aufgaben beim Anlegen und beim Abschließen/neuen Haken im Bearbeiten; Wartezeit-Aufgabe bei Anlegen/Ändern/Verschieben einer Behandlung.
- `store/members.go`: Export `Tasks`/`TaskSettings`, Erase löscht `task_settings` (Aufgaben gehen mit den Ständen).
- `modules/imkerei/internal/api/tasks.go` (+ Test), `server.go`: `GET/POST /api/tasks`, `PATCH /api/tasks/{id}`, `GET/PUT /api/tasks/settings`; Gäste mit `imkerei.helfen` nur auf den drei Aufgaben-Routen (Allowlist), nicht auf den Einstellungen.
- `api/vos.go`: Export `tasks`/`taskSettings`, `/vos/records` für `tasks` (Kern als Empfänger von `task.due`) und `task_settings`; Golden-Dateien aktualisiert (neue Felder; in `vos-export-inspections.json` verschieben sich IDs, weil die Durchsicht des Tests Haken hat und Aufgaben IDs verbrauchen).
- `modules/imkerei/internal/tasknotify` (+ Test mit Fake-Kern): täglicher Lauf (alle 15 min ab 7 Uhr Vereinszeit), eine Benachrichtigung je Stand und Tag, synchron mit festem `key`, `notified_on` erst nach `2xx`.
- `cmd/imkerei/main.go`: Lauf am Ticker, `PurgeTasks` im Lösch-Ticker.
- `module.json` (2026.11.18, `core.notifications.send`, `task.due`), `packaging/module-images.json` (imkerei-Eintrag entfernt), `README.md` (Abschnitt Aufgaben, Hinweis `oidc-client set`, Datenarten).
- `web/imkerei`: `types/tasks.ts`, `api/task-hooks.ts`, `components/task-list.tsx` (Liste, Erledigt + Rückgängig, Menü-Dialog Verschieben/Nicht nötig, „Heute“-Block, Übersichts-Abschnitt), `components/task-settings.tsx` (Schalter), `components/harvest-follow-up.tsx` + `lib/follow-up.ts` (Ernte-Assistent, `sessionStorage`), kleine Einbauten in `helper-home.tsx`, `overview.tsx`, `harvest-detail.tsx`; Locales de/en nur neue Schlüssel `tasks.*`; Fake-Server mit `/api/tasks` (`test/tasks-server.ts`), Test `tasks.test.tsx`.
- `web/e2e/flows/imkerei/ernte.spec.ts`, `docs/browserpruefung.md`: Ernte-Assistent („Übernehmen“) und Aufgaben der Übersicht (Erledigt, Rückgängig, Verschieben, Nicht nötig) im Browserablauf; `honig.spec.ts` beantwortet den neuen Assistenten mit „Jetzt nicht“.
- `docs/datenschutz/imkerei.md`, `docs/hilfe/de|en/imkerei.md` (neue Hilfeseite mit Abschnitt Aufgaben), `docs/hilfe/hilfe_test.go`, `web/app/src/lib/help.ts`.
- Angepasste bestehende Tests: Migrationszahl, Manifest-Version/Berechtigungen, leerer Export, Übersicht (eine Abfrage mehr), Ernte (Assistent nach dem Abschluss), `no-fixed-colors` (Allowlist `lib/follow-up.ts`).
Prüfungen: ./scripts/check – grün (`# skipped 0`, Exit 0; Log `.cache/check-w3.log` im Worktree).
`./scripts/browsercheck` (imkerei, alle Abläufe): kein einziger Ablauf rot (zweiter Lauf 69/69 grün, 89 Tests bestanden), aber **Exit 2 wegen des globalen Zeitlimits von 600 s** – der Rechner lief mit Load ~120 durch die parallelen Jobs, nicht alle Abläufe kamen dran. Die betroffenen Abläufe einzeln: `imkerei/ernte` (Ernte-Assistent, Übersicht mit Aufgaben), `imkerei/uebersicht`, `imkerei/gast-handy` („Heute“ des Gasts) und `imkerei/honig` je Exit 0 (360 px/Desktop, hell/dunkel, CSP, Konsole, axe). Ein Gesamtlauf mit Exit 0 sollte bei normaler Last wiederholt werden.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Die Einstellung „Fällige Aufgaben als Benachrichtigung“ steht im Abschnitt „Aufgaben“ der Übersicht (nur mit Schreibrecht): Das Modul hat keine eigene Einstellungsseite; eine neue Seite samt Menüeintrag schien für einen Schalter zu groß.
- Der Lauf sendet erst ab 7 Uhr (Vereinszeit) und nur für Aufgaben, die genau heute fällig sind; nach einem Ausfall über den ganzen Tag wird nichts nachgeholt. `notified_on` wird beim Verschieben zurückgesetzt.
- Statt der Warteschlange von `chat/internal/notify` sendet `tasknotify` synchron (gleicher Aufrufweg, Basic-Auth, keine Personendaten im Log): Erst nach `202` wird `notified_on` gesetzt, Fehler versucht der nächste Lauf mit demselben `key`.
- Ein Bearbeiten einer abgeschlossenen Durchsicht legt nur für neu gesetzte Haken Aufgaben an; ein Wechsel einer geplanten auf „abgeschlossen“ legt alle an.
- Eine zweite Behandlung mit Wartezeit am selben Volk legt keine zweite `WITHDRAWAL_END` an, solange die erste offen ist (eine offene je Art, wie in der Spec).
- Neue Hilfeseite `imkerei` im Kern (`docs/hilfe`): Konfliktgefahr mit W1/W2/W4–W6, falls diese ebenfalls eine anlegen.
- Nach dem Update muss `vos-core oidc-client set` erneut laufen (README).

## Runde 2
Status: FERTIG
Commits: 588e942 Merge branch 'main' into factory/imkerei-erinnerungen-ac3b; 97f03df imkerei: plan harvest follow-ups again, undo for dismissed tasks
Geändert:
- Merge mit main: Konflikte nur in `docs/hilfe/hilfe_test.go` und `web/app/src/lib/help.ts`. Die neue Hilfeseite `kalender` aus main steht jetzt neben `imkerei`, beide bleiben. Platzhalter 0019/0020 bleiben.
- `web/imkerei/src/pages/harvest/harvest-detail.tsx`: Knopf „Folgeschritte planen“ bei einer abgeschlossenen Ernte mit mindestens einem noch bestehenden Volk. Er erscheint nur mit Schreibrecht (im Aktionsbereich) und ist offline mit Begründung gesperrt. Er setzt die Markierung auf `pending` und baut den Assistenten neu auf (`key`). Nach „Übernehmen“ erscheint die Meldung „Aufgaben angelegt. Du findest sie auf „Heute“ und in der Übersicht.“
- `components/harvest-follow-up.tsx`:
  - `plannableFollowUp` (Ernte abgeschlossen, mit Volk); ohne Volk wird der Assistent gar nicht angeboten.
  - „Übernehmen“ ohne gewählten Schritt ist gesperrt, mit dem Hinweis „Wähle mindestens einen Schritt, oder schließe mit „Jetzt nicht“.“ (`aria-describedby`).
  - `onAccepted` für die Bestätigung.
- `components/task-list.tsx`:
  - „Rückgängig“ auch nach „Nicht nötig“.
  - Meldung und „Rückgängig“ verschwinden nach `MESSAGE_MS` = 10 s; eine neue Meldung startet die Zeit neu.
  - Der Knopf „Mehr“ heißt jetzt „Ändern“ (Stift-Symbol, Schlüssel `tasks.change`/`changeNamed`).
- `components/task-settings.tsx`: Kann die Einstellung nicht geladen werden, zeigt der Schalter eine Zeile mit „Noch einmal versuchen“, statt still zu verschwinden.
- Locales de/en: `tasks.offline` mit Handlungshinweis. Neue Schlüssel `notifyFailed`, `followUp.none|plan|added`; `change|changeNamed` ersetzen `more|moreNamed`.
- `modules/imkerei/internal/store/tasks.go`:
  - `DueTaskNotices` liefert die gezählten Aufgaben-IDs (`TaskNotice.TaskIDs` statt `Count`).
  - `MarkTasksNotified(ctx, ids, day)` markiert nur diese IDs. Eine danach entstandene Aufgabe bleibt für den nächsten Lauf (Test).
  - Die UNIQUE-Erkennung prüft jetzt `*sqlite.Error` mit dem erweiterten Code `SQLITE_CONSTRAINT_UNIQUE` (2067) statt den Fehlertext. `modernc.org/sqlite` war schon Abhängigkeit (TestImports erlaubt es), es kommt keine neue hinzu.
- `tasknotify/tasknotify.go`: Die Anzahl ist `len(TaskIDs)`, markiert wird mit den IDs.
- Tests in `tasks.test.tsx`:
  - „Rückgängig“ nach „Nicht nötig“.
  - Die Meldung verschwindet nach der Zeit.
  - Ladefehler der Einstellung mit Wiederholen.
  - „Folgeschritte planen“ nach „Jetzt nicht“ legt Aufgaben an.
  - Gesperrtes „Übernehmen“ mit Erklärung, Bestätigung nach „Übernehmen“.
  - Eine Ernte ohne Volk bietet nichts an.
- Test in `store/tasks_test.go`: eine Aufgabe, die nach dem Zählen entsteht.
- e2e: `ernte.spec.ts` prüft die Bestätigung und nutzt „Ändern“. `honig.spec.ts` öffnet den Assistenten nach „Jetzt nicht“ über „Folgeschritte planen“ wieder und schließt ihn mit „Später“. `docs/browserpruefung.md` angepasst.
- `docs/hilfe/de|en/imkerei.md`:
  - Ein Satz zu „Später“/„Jetzt nicht“ und „Folgeschritte planen“.
  - „Wartezeit endet“ verständlicher: fällig an dem Tag, ab dem Honig entnommen werden darf. Dazu ein Hinweis auf eine zweite Behandlung (Code-Befund 2).
  - „Ändern“ und wie lange „Rückgängig“ bleibt.
  - Der Link unter dem Schalter verlässt die Imkerei (UI-Befund 3).
Prüfungen: ./scripts/check – grün (`✓ all checks passed`, `# skipped 0`, Exit 0; Log `.cache/check-r2.log`). Zwei frühere Läufe waren rot, nur durch vitest-Zeitlimits bei Load ~120 in Dateien, die dieser Job nicht ändert (batch, i18n, offline, accounts, admin-modules-manage). Diese Dateien laufen einzeln grün, der dritte Gesamtlauf war grün.
`./scripts/browsercheck --flow imkerei/<x>`: ernte, honig, uebersicht und gast-handy je Exit 0 (Berichte `.cache/browsercheck/r2-*`). Einen Gesamtlauf aller Abläufe habe ich wegen der Last nicht gemacht.
Review-Punkte:
- UX 1 (mittel, Assistent nach „Jetzt nicht“ wieder startbar): behoben („Folgeschritte planen“ und Satz in der Hilfe).
- UX 2 („Rückgängig“ nach „Nicht nötig“): behoben. Nach „Verschieben“ gibt es bewusst kein „Rückgängig“: Der Dialog zeigt das alte Datum, und Verschieben lässt sich ohne Verlust wiederholen.
- UX 3 („Mehr“): behoben, jetzt „Ändern“.
- UX 4 (gesperrtes „Übernehmen“, Bestätigung): behoben. Ohne Volk wird der Assistent nicht angeboten, ohne gewählten Schritt erklärt ein Hinweis die Sperre, nach „Übernehmen“ kommt eine Bestätigung.
- UX 5 (Offline-Text): behoben.
- UX 6 (Fehler beim Schalter): behoben.
- UX 7 (doppeltes „Wartezeit endet“): geprüft, nicht geändert. Der Hinweis „Wartezeit bis … – keine Honigentnahme“ warnt während der laufenden Wartezeit und verschwindet, sobald sie endet (`withdrawals()` filtert `until <= now`). Die Aufgabe erinnert ab dem Ende. Beide stehen nur am Endtag bis zur Uhrzeit des Endes gleichzeitig da.
- UX 8 (Hilfe): behoben.
- UI 1 („Rückgängig“ ausblenden): behoben (10 s).
- UI 2 (Umbruch auf Finnisch): laut Review kein Handlungsbedarf.
- UI 3 (Link verlässt das Modul): in der Hilfe erwähnt.
- UI 4 / Code 4 (Gesamtlauf Browsercheck): Die vier betroffenen Abläufe liefen erneut einzeln mit Exit 0. Der Gesamtlauf bei normaler Last steht weiter aus.
- Code 1 (MarkTasksNotified): behoben (IDs).
- Code 2 (zweite Wartezeit): in der Hilfe erwähnt. Das Verhalten folgt weiter der Spec; das Datum der offenen Aufgabe auf das spätere Ende anzuheben gehört in den Backlog unter „Später“.
- Code 3 (UNIQUE-Erkennung): behoben (SQLite-Ergebniscode); der bestehende Test für `ErrTaskOpen` deckt es ab.
Hinweise für Reviewer:
- „Folgeschritte planen“ steht bei jeder abgeschlossenen Ernte mit Volk, auch wenn die Aufgaben schon angelegt sind. Ein erneutes „Übernehmen“ legt dank „eine offene je Volk und Art“ keine doppelten Aufgaben an, die Meldung sagt dann aber trotzdem „Aufgaben angelegt“.
- `TaskNotice.Count` ist entfallen. Die IDs kommen per `GROUP_CONCAT` (UUIDs enthalten kein Komma).

## Merge mit W1/W2
Status: FERTIG
Commits: e6bf4b3 Merge branch 'main' into factory/imkerei-erinnerungen-ac3b
Geändert:
- Migrationen: `0019_varroa.sql` und `0020_offline_create.sql` von main übernommen, `0019_placeholder.sql`/`0020_placeholder.sql` entfernt; `0021_tasks.sql` bleibt. `TestMigrations` erwartet 21, die übrigen Migrationstests nutzen `latest(t)`.
- `store/members.go`: Export liefert Aufgaben/Aufgaben-Einstellung und Varroa-Zählungen/-Schwellen; Erase löscht `task_settings` und die Varroa-Schwellen (Kommentar zu Verkäufen wieder an den Verkäufen).
- `api/vos.go`, `api/vos_test.go`: Export-Struktur mit `tasks` und `authoredVarroaCounts`; erwarteter leerer Export enthält beide.
- `api/server.go`: Routen-Tabelle mit `/api/tasks` und `/api/varroa/*`; Store-Interface lief automatisch zusammen.
- `docs/hilfe/hilfe_test.go`, `web/app/src/lib/help.ts`: Hilfeseite `imkerei` neben `imkerei-varroa`, `mitglieder-angaben`, `system` (help.ts wie auf main ohne `imkerei-varroa`, mit `imkerei`).
- `web/imkerei`: `overview.tsx` (Aufgaben-Abschnitt und Varroa-Import), `test/fake-server.ts` (Aufgaben und Client-IDs), `no-fixed-colors.test.ts` (`follow-up.ts` und `varroa.ts`). Locales, Golden-Dateien und `docs/datenschutz/imkerei.md` liefen ohne Konflikt zusammen; die Golden-Tests sind ohne Neuerzeugung grün.
- `store/tasks_test.go`: neuer Test `TestWithdrawalTaskOffline`.
Zusammenspiel der Haken: `CreateActionOnce` (W2) kehrt bei einer Wiederholung mit derselben Client-ID vor `syncWithdrawalTask` zurück; die Wartezeit-Aufgabe entsteht nur beim ersten Schreiben. Der neue Test belegt: eine offline erstellte Behandlung erzeugt eine Aufgabe, nach „erledigt“ legt die Wiederholung keine neue an (genau eine Aufgabe mit dieser Quelle). Die Haken in `createInspectionTx`/`UpdateInspection` sind von W1/W2 nicht berührt; die Folgeschritte einer Ernte werden erst beim Abschluss auf der Detailseite (mit echter Ernte-ID) angeboten, eine wartende `harvest.create` kollidiert damit nicht.
Modulversion: bleibt 2026.11.18.
Prüfungen: ./scripts/check – grün (# skipped 0, vitest ohne Timeouts: app 2218, imkerei 2150 Tests). ./scripts/browsercheck --flow imkerei/{ernte,honig,uebersicht,gast-handy,aktionen-offline} – je Exit 0.
Review-Punkte: keine neuen (alle Reviews OK).
Hinweise für Reviewer: `help.ts` führt wie main `imkerei-varroa` nicht in `HELP_PAGES`; nur `imkerei` (für Links aus dem Aufgaben-Bereich) ist ergänzt.
