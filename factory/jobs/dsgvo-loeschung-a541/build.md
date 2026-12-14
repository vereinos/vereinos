## Runde 1
Status: FERTIG
Commits: 9699f8f core: erase account data in modules via a durable queue
Geändert:
- `core/internal/store/migrations/0028_erasure.sql` – Tabellen `erasures`, `erasure_parts` (STRICT, RFC 3339, CHECKs auf Teil, Subject nur bei Modulen, Fehlerklassen).
- `core/internal/store/checkpoint.go` (+Test) – `Store.Checkpoint`, `ErrCheckpointBusy` bei busy≠0; Tabellentest hält einen Leser offen.
- `core/internal/erasure/` (neu, +Tests) – `EnqueueTx` (Teil core plus je Modul mit Route, Routen über `ingress.ListTx` in der Transaktion, nur paarweises Subject), Worker `Run`/`RunOnce` (sofort nach Enqueue, sonst jede Minute, max. 50 je Lauf, Backoff 1 min ×2 bis 6 h, Circuit-Breaker je Modul, `removed` ohne Route, Panik abgefangen, nur Typ geloggt), Abschluss mit Audit `erasure.start/part/done`, Checkpoint, wenn nichts mehr offen; `Stuck` für den Schreibtisch.
- `core/internal/modcall/erase.go` (+Test, eigene Dateien) – `Erase`, `ErasePath`, `MaxEraseBody`; `Do` unverändert.
- `core/internal/ingress/routes.go` – `ListTx` neben `List`.
- `core/internal/auth/lock.go`, `auth.go` – `SetBeforeAccountDelete`; `DeleteAccount` (eine Zeile, kommentiert) und `deleteErased` rufen den Hook in der Löschtransaktion; `auth.checkpoint` entfällt.
- `core/internal/members/members.go` – Checkpoint in `PurgeExpired` entfällt; Konstante `EraseReasonRetention`.
- `core/internal/audit/audit.go`, `inbox/purge.go`, `auth/external.go` – nutzen `Store.Checkpoint`, Verhalten wie bisher.
- `core/cmd/vos-core/erasure_wiring.go` (+Test), `main.go`, `inbox_wiring.go`, `desk_wiring.go` – CallSigner + modcall-Client, Hook bei auth, `eraseHooks` reiht Mitglieder (nur core) ein, Worker im `run`, Schreibtisch-Quelle `core.erasure` (Abschnitt new, nur `core.accounts.manage`, Text{de,en}, Link `/verwaltung/module`).
- `web/app/src/components/account-actions.tsx`, `locales/de.json`, `en.json`, `pages/accounts.test.tsx` – Satz in der Rückfrage „Konto löschen“ (`accounts.delete.modules`), vitest prüft ihn.
- Doku: neu `docs/datenschutz/loeschung.md` (Ablauf, Wiederholung, Verarbeitungsverzeichnis, Prüfprotokoll, Grenzen); angepasst `docs/mitglieder.md`, `docs/datenschutz/anmeldung.md`, `docs/datenschutz/pruefprotokoll.md`, `docs/schreibtisch.md` (Quelle `core.erasure`), `docs/architektur.md` (ein Satz).
Prüfungen: ./scripts/check – grün. `go test -race ./core/internal/erasure/...` – grün (im Image `golang:1` mit CGO, da `golang:1-alpine` kein cgo hat). `./scripts/browsercheck` (alle Abläufe, 4 Projekte) – Exit 0, alles grün (`.cache/browsercheck/20261104T083003Z`); prüft nur die Modul-Oberfläche, die Kernänderung an der Rückfrage deckt vitest ab.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Maintainer hat bestätigt: Löschen des Kontos eines aktiven Mitglieds löscht dessen Moduldaten mit. Der Auslöser steht in `auth.DeleteAccount` als einzelner `beforeDeleteTx`-Aufruf.
- „Nach jedem Commit angestoßen“: `EnqueueTx` weckt den Worker schon in der Transaktion; der Worker liest die fälligen Teile in einer Schreibtransaktion (BEGIN IMMEDIATE) und wartet so auf den Commit der löschenden Transaktion (busy_timeout 5 s, sonst nächster Lauf).
- `retained` passt nicht immer in einen Audit-Wert (128 Zeichen, 1024 Byte gesamt): Fortsetzung in `retained_2` … `retained_5` wie bei `permissions_2`, darüber hinaus nur `retained_more=<n>`. Ohne zurückbehaltene Daten steht `retained=` (leer).
- Audit-Ziel ist laut Spec `account/<id>`, nicht `principal/<id>` wie bei `account.delete`.
- Der Kern importiert jetzt `sdk/vosconform` (Spec verlangt `vosconform.Validate`); das Paket zieht über `run.go` `testing` mit in die Binärdatei. Keine neue externe Abhängigkeit.
- Teil core mit busy≠0: Der Checkpoint wartet vorher bis zu busy_timeout (5 s); die Tests mit offenem Leser dauern deshalb je etwa 5 s.
- Fehlerklassen: 4xx inkl. 401 → `status_4xx`; 1xx/2xx≠200/3xx, ungültiges JSON, falsches `module`, >64 KiB → `invalid_response`; Deadline/net-Timeout → `timeout`; sonst `unreachable`.
- In modcall nur neue Dateien `erase.go`/`erase_test.go`, um Konflikte mit dsgvo-auskunft-587d zu vermeiden.

## Runde 2
Status: FERTIG
Commits: 5327361 sdk: move vosconform.Run into package conformtest · 898b6b3 erasure: wait for removed modules, keep the batch free
Geändert:
- `core/internal/store/migrations/0028_erasure.sql` – neue Tabelle `erasure_kept_modules (module_id, since)`, Trigger `AFTER DELETE ON module_ingress` (jeder Weg, auf dem eine Route verschwindet: Entfernen über den Kern, Kaskade vom OIDC-Client, `vos-core ingress remove`, Aufräumen nach gescheiterter Installation), Startwerte aus dem letzten `module.remove_requested` mit `purge=false` je Modul ohne Client im Prüfprotokoll.
- `core/internal/erasure/erasure.go` – `EnqueueTx` reiht für Module mit Route **und** für `erasure_kept_modules` ein; `due` wählt nur Teile von `core` und Modulen mit Route (`json_each`) und schließt Module aus, deren gescheiterter Teil noch in der Pause ist (`NOT EXISTS`); Pause in `fail` nach den meisten Versuchen des Moduls (`Backoff(max(attempts)+1)`), damit sie je Modul verdoppelt, egal welcher Teil testet; kein `removed` mehr im Worker; neu `ModulePurged(ctx, module, finished)` schließt Teile mit `created_at <= finished` als `removed` und streicht das Modul (nur wenn `since <= finished`); Checkpoint nach jedem erledigten Modulteil, nach dem ersten `busy` im Lauf nicht noch einmal (jeder Versuch wartet bis zu 5 s busy_timeout); `Stuck` liefert zusätzlich `Waiting`/`WaitingModules` und zählt Teile, die hinter einem gescheiterten Teil ihres Moduls warten; Kommentar, warum `created_at` statt `first_failed_at`.
- `core/internal/modules/handler.go`, `manage.go` (+Test) – `Options.Purged`, aufgerufen in `recordEnd`, wenn ein vom Kern gestarteter `remove` mit `purge` `succeeded` ist (auch wenn überholt).
- `core/cmd/vos-core/modules_wiring.go` – `Purged: c.erasure.ModulePurged`.
- `core/cmd/vos-core/erasure_wiring.go` (+Test) – Schreibtisch: Eintrag `stuck` mit Titel „Eine Löschung ist nicht abgeschlossen“ / „N Löschungen sind nicht abgeschlossen“ und Handlungsvorschlag (läuft das Modul und die Meldung bleibt → Fehler im Modul, dem Anbieter melden), neuer Eintrag `waiting` „Löschung wartet auf ein entferntes Modul“ (wieder installieren, danach ggf. mit Daten entfernen); Texte gekürzt und Modulnamen auf 72 Zeichen begrenzt, weil `desk.MaxTextLen` 300 ist (Test `TestErasureItemsFit` mit 120 langen IDs).
- `web/app/src/components/account-actions.tsx`, `locales/de.json`, `en.json`, `pages/accounts.test.tsx` – Satz als letzter Listenpunkt unter „Gelöscht werden:“ („die Daten des Kontos in den Modulen, außer was gesetzlich aufbewahrt werden muss“); vitest prüft den letzten `li`.
- `sdk/vosconform/conformtest/` (verschoben aus `run.go`/`run_test.go`), `sdk/vosconform/validate.go`/`validate_test.go` – `Run`, `Call`, `Options` im Unterpaket; Test, dass `vosconform` ohne `_test.go` kein `testing` importiert; Aufrufer `modules/imkerei/internal/api/vos_test.go`, `modules/chat/internal/vos/vos_test.go`, Fall in `modules/chat/cmd/vos-chat/imports_test.go` (erlaubt weiterhin nur `sdk/`-Präfix), READMEs, `sdk/pflicht-endpunkte.md`.
- Doku: `docs/datenschutz/loeschung.md` (Einreihen inkl. entfernter Module, Modul ohne Route wartet, `removed` nur nach Purge, Circuit-Breaker, Checkpoint, zwei Hinweise, Verarbeitungsverzeichnis mit `erasure_kept_modules`, Grenzen: vor der Version entfernte Module, Neustart vor Auftragsende, `vos-supervisor remove --purge` auf der Kommandozeile), `docs/schreibtisch.md`, `docs/datenschutz/anmeldung.md`, `docs/supervisor.md` (ein Absatz zu `remove` mit `purge`).
Prüfungen: ./scripts/check – grün (`.cache/check-r2.log`). `go test -race -count=1 ./core/internal/erasure/... ./core/internal/modules/...` im Image `golang:1` mit CGO – grün (`.cache/race-r2.log`).
Review-Punkte:
- Security hoch 1 – behoben. **Akzeptanzkriterium 5 ändert sich:** Wird die Route nach dem Einreihen entfernt, endet der Teil nicht mehr mit `removed`, sondern wartet ohne Aufruf und ohne Versuch (`TestRouteGoneWaits`); `removed` gibt es nur nach einem erfolgreichen Entfernen mit Daten (`TestKeptModule`, `TestManagePurged`). Woher der Kern es weiß: Der Supervisor meldet nur installierte Module, nicht behaltene Daten; Clients und Routen verschwinden beim Entfernen über den Kern unabhängig von `purge`. Deshalb merkt sich der Kern selbst jedes Modul, dessen Route verschwindet (Trigger), bis er ein erfolgreiches Purge erfährt. Bewusst nicht eingereiht: OIDC-Clients, die nie eine Route hatten (z. B. fremde Anwendungen, die nur die Anmeldung nutzen) – dort kann der Kern nie `/vos/erase` aufrufen, ein Teil würde für immer warten; in loeschung.md als Grenze genannt.
- Security mittel 2 – behoben (`NOT EXISTS` in `due`, Pause je Modul); `TestCircuitBreakerKeepsBatchFree` mit 60 Teilen eines gestörten Moduls plus gesundem Modul, `TestCircuitBreaker` prüft zusätzlich, dass innerhalb der Pause kein Teil fällig ist und die Pause 1, 2, 4 min wächst.
- Security niedrig 3 – behoben, Checkpoint nach jedem erledigten Modulteil (`TestCheckpointAfterModulePart`: WAL leer, obwohl ein anderes Modul offen ist); nach dem ersten `busy` nicht erneut im selben Lauf, sonst wartete jeder Versuch 5 s.
- UX mittel 2 – behoben (Handlungsvorschlag bei laufendem Modul, de+en).
- UX niedrig 1 – behoben (letzter Listenpunkt). UX niedrig 3 – behoben (Titel „… ist nicht abgeschlossen“).
- Code niedrig 1 – behoben (`conformtest`). Der gemergte `dataexport` liegt nicht in diesem Worktree; er nutzt nur `Validate` und ist nicht betroffen.
- Code niedrig 2 – behoben (Kommentar in `Stuck`).
Hinweise für Reviewer:
- `ModulePurged` nimmt nicht die Sperre des Workers (sonst hinge `GET /api/v1/modules/jobs` bis zu einem ganzen Lauf); doppeltes Abschließen verhindert `RowsAffected` in `finishTx`/`fail`.
- Das Ende eines Purge-Auftrags kennt der Kern nur über die Liste offener Aufträge im Speicher; nach einem Neustart dazwischen warten die Teile weiter (sicherer Fall).
- Die Zeit im Trigger ist die Uhr von SQLite (`'now'`), nicht die Test-Uhr des Dienstes; `TestKeptModule` nutzt deshalb `time.Now()` für `finished`.
- Der Migrationstest führt die Startwerte-Anweisung aus `0028_erasure.sql` direkt aus (`TestMigrationKeepsRemovedModules`).

## Runde 3
Status: FERTIG
Commits: efade74 Merge branch 'main' into factory/dsgvo-loeschung-a541 · f0725b5 erasure: drop kept module after any purge, seed only unpurged

### Merge mit main
Konflikt nur in `core/cmd/vos-core/main.go` (drei Stellen), beide Seiten erhalten:
- `Run()`: beide Goroutinen, `c.erasure.Run(ctx)` und `c.exports.Run(ctx)`.
- `core{}`: beide Felder, `erasure *erasure.Service` und `exports *dataexport.Manager`.
- `newCore`: zuerst `newErasure` mit `SetBeforeErase(eraseHooks(authSvc, inboxSvc, erasureSvc))` und `SetBeforeAccountDelete(accountDeleteHook(erasureSvc))`, danach `newDataExport`; die Rückgabe setzt `erasure:` und `exports:`.
Geprüft: `core/internal/dataexport` nutzt aus `sdk/vosconform` nur `Validate` und die Vertragskonstanten. `go list -deps ./core/cmd/vos-core` enthält `conformtest` nicht. Keine Kollision bei den Migrationsnummern (main bringt keine neue Migration mit).

Geändert:
- core/internal/modules/manage.go – `pendingJob.added` (Kernzeit nach `Unregister`). `recordEnd` meldet `Purged` mit max(FinishedAt, added). Ein Purge, der vor dem Entfernen der Route endet, oder eine nachgehende Supervisor-Uhr lässt das Modul damit nicht mehr dauerhaft in `erasure_kept_modules`.
- core/internal/modules/handler.go – Doku zu `Options.Purged` angepasst.
- core/internal/modules/manage_test.go – `TestManagePurged`: neuer Fall „purge succeeded before the job was taken“ (gemeldete Zeit ≥ Annahme des Auftrags), außerdem ein Fall mit späterem FinishedAt (dann zählt FinishedAt).
- core/internal/store/migrations/0028_erasure.sql – Startwerte: Jedes Modul ohne Client mit Entfernungsantrag wird übernommen, außer nach dem letzten Antrag steht ein `module.job_finished` mit action=remove, result=succeeded, purge=true.
- core/internal/erasure/erasure_test.go – `TestMigrationKeepsRemovedModules` deckt jetzt ab: gescheiterter Purge, nicht gemeldeter Purge, Purge vor einem späteren Antrag ohne Purge (alle übernommen), erfolgreicher Purge (ausgelassen), Modul mit Client (ausgelassen).
- docs/datenschutz/loeschung.md – Startwerte und Zeitgrenze von `ModulePurged` beschrieben.

Prüfungen: ./scripts/check – grün (inkl. Web; nach dem Merge und nach dem Fix, Protokolle in .cache/check-merge.log und .cache/check-r3.log). `go test -race` im Image golang:1 für core/internal/erasure, core/internal/dataexport und core/internal/modules – grün (.cache/race-r3.log).

Review-Punkte:
- review-code-2 (Merge-Konflikt main.go): behoben, siehe oben.
- review-security-2 Nr. 1 (ModulePurged/`since`): behoben, aber anders als vorgeschlagen. Statt `since` bei fehlender Route ganz zu ignorieren, wird die Grenze auf den Zeitpunkt angehoben, an dem der Kern den Auftrag angenommen hat. Dieser liegt nach `Unregister`, auf derselben Uhr wie der Trigger. Begründung: Der Vorschlag `… OR module_id NOT IN module_ingress` würde auch einen Eintrag streichen, der nach dem Purge durch eine Neuinstallation mit anschließendem Entfernen ohne Daten entstanden ist (Daten wären wieder da). Die angehobene Grenze schließt höchstens Teile, die vor dem tatsächlichen Ende des Purge eingereiht wurden. Deren Daten sind mitgelöscht.
- review-security-2 Nr. 2 (Startwerte 0028): behoben wie vorgeschlagen, mit Test.

Hinweise für Reviewer:
- `recordEnd` übergibt die angehobene Zeit auch für das Schließen der Teile (`created_at <= finished`). Das ist Absicht: Jeder Teil, der vor der Annahme des Purge-Auftrags eingereiht wurde, betrifft Daten, die der Purge löscht.
- Die Startwerte verknüpfen Antrag und Auftragsende über die Reihenfolge (`f.seq > a.seq`), nicht über die Job-ID. Ältere `job_started`-Einträge haben kein Feld `request`. Im Zweifel wird das Modul übernommen (sicherer Fall).
