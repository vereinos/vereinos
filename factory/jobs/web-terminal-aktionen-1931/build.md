## Runde 1
Status: FERTIG
Commits: dc0320d terminal: start, stop and backup with confirmation in browser (21e)
Geändert:
- `core/internal/supervisor/jobs.go`, `codes.go`, `supervisor.go`, `backup.go`, `update.go`, `serve.go`: Aktionen `start`/`stop`/`backup` (Modul oder `all`), strenge Prüfung (`purge`, `confirm`, Anmeldedaten, `relay_port`, `all` falsch kombiniert → 400), `Job.All`, Zeitlimit je Auftrag (`timeoutOf`: 15 min, `backup`+`all` 60 min), `CodeUpdating` (über `refuseWhileUpdating`), `not_installed` als Code; herausgelöst `stopInstalled`, `startInstalled`, `createBackups` (Pfade nur an `backupOptions.paths`, im Auftrag nil → nichts auf stdout); `jobsHandler.recipients` (Standard-Empfängerdatei, im Test überschreibbar).
- `core/internal/modules/actions.go` (neu), `manage.go`, `handler.go`, `jobs.go`: Endpunkte `POST {id}/start`, `{id}/stop`, `/backups`; Browser frisch → sofort Auftrag, über `core.sock` → `Confirmations.Request` (202/409 `confirmation_pending`/404 `not_installed`/503 `supervisor_off`); `h.start` zu `startJob` (ohne ResponseWriter) umgebaut, `RunConfirmed` als Rückruf; Protokoll `*_requested` mit `via`, `terminal`, `all`, Ziel `modules/all`; Client und Prüfung der Aufträge kennen neue Aktionen, `all`, `updating`. `NewHandler` liefert jetzt `*Handler`.
- `core/internal/terminal/confirm.go` (neu), `terminal.go`, `session.go`, `coresock.go`: Bestätigungsspeicher je Sitzung, Prüfreihenfolge der Spec, atomarer Wechsel auf `confirmed`, `SetRunner`, `Options.Now` (Fake-Uhr), Nachrichten `confirm`/`confirm_closed` über eine geordnete Warteschlange mit eigener Pump-Goroutine; `finish` setzt `cancelled`; `terminalPath` lässt nur GET/DELETE auf `/api/v1/terminal/confirmations/<32 hex>` durch.
- `core/internal/auth`: `TerminalOf` exportiert.
- `core/cmd/vos-core`: Verdrahtung (Terminal vor Modul-API, `SetRunner(modulesAPI.RunConfirmed)`).
- `core/cmd/vos/supervisor_actions.go` (neu), `supervisor.go`, `main.go`: `start`, `stop`, `backup create <id>|--all` mit Warten, Meldung je Code, Ctrl-C → DELETE + Exit 130 bzw. „job continues“; `supervisorNotYet` entfernt, Hilfe angepasst.
- `web/app`: `lib/terminal.ts` (`parseConfirm`, `parseConfirmClosed` streng, `confirmRequest`, `rejectRequest`), `components/terminal-confirm-dialog.tsx` (neu), `components/dialog.tsx` (optional `role`, `initialFocus`, `returnFocus`), `pages/admin-terminal.tsx`; `lib/modules.ts` + `pages/admin-modules.tsx` kennen die neuen Auftragsarten (sonst hätte ein Terminal-Auftrag die Modulseite mit „invalid“ gebrochen), Texte de+en.
- Doku: `docs/supervisor.md` (Aufträge, Verwaltung im Kern, Prüfprotokoll, Oberfläche, Abschnitt „Supervisor-Befehle in der Shell“ mit Ablauf, Zuständen, Restrisiken), `docs/cli.md`.

Prüfungen: ./scripts/check – grün. Zusätzlich: `go test -race` für `core/internal/terminal` und `core/internal/modules` (Image `golang:1`, da `golang:1-alpine` kein cgo hat) – grün. `./scripts/browsercheck --core --flow core/terminal` – grün (4/4, Bericht in `WT/.cache/browsercheck/terminal`).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- coder/websocket erlaubt nebenläufige Writes („All methods may be called concurrently except for Reader and Read“, conn.go). Damit `confirm_closed` nie vor `confirm` ankommt, gehen beide trotzdem über eine Warteschlange (8) und eine einzige Schreib-Goroutine je Sitzung; die Pump hat deshalb 4 statt 3 Goroutinen (Test angepasst). Volle Warteschlange: Nachricht verworfen + Log (Restrisiko dokumentiert).
- „Cookie-Sitzung“ prüft der Kern wie beim WebSocket über `CurrentSession` + Origin/`Sec-Fetch-Site` und Bindung an `s.parent`; eine eigene Cookie-Pflicht gibt es nicht zusätzlich, weil nur die Sitzung bestätigen kann, die das Terminal (nur per Browser möglich) geöffnet hat.
- `DELETE` aus dem Browser antwortet `204`, `GET`/`DELETE` der Shell `200` mit dem Zustand. `GET` aus dem Browser ergibt `404`.
- Während der Supervisor-Aufruf läuft, steht die Bestätigung auf `confirmed` ohne `job`; die CLI wartet, bis `job` gesetzt oder `failed` ist.
- `*_requested` von install/remove hat jetzt auch `via: web` (ein Test von vorher angepasst); `job_started`/`job_finished` tragen `purge` nur noch bei install/remove.
- Die CLI schreibt Fortschritt („Please confirm …“) auf stderr, das Ergebnis auf stdout. Nach Ctrl-C nach der Bestätigung ist der Exit-Code ebenfalls 130 (Spec ließ das offen).
- Module-ID `x` aus AK 6 ist keine gültige ID; die Tests nutzen `imkerei`.
- Docker-Integrationstest für die neuen Aufträge nicht ergänzt: Die Arbeit machen unveränderte CLI-Funktionen, die schon Integrationstests haben; die Fake-Docker-Tests decken Codes, Zeitlimits und stdout ab.
- Dialog: Knopf „Bestätigen“ während der Anfrage mit `aria-disabled` (wie im Reauth-Dialog, damit der Fokus bleibt). Der Parallel-Job (Export c-iii) wurde nicht berührt.

## Runde 2
Status: FERTIG
Commits: e2abd96 terminal: keep a confirmation visible while its job starts
Geändert:
- `core/internal/terminal/confirm.go` – Haltefrist für `GET` nur noch bei `!c.closed.IsZero()`, damit die Shell eine bestätigte Aktion, die gerade startet, als `confirmed` ohne `job` sieht statt `404`; `DELETE` in diesem Fenster ergibt `409 confirmation_closed`. `Request` lehnt eine neue Anfrage ab, solange die alte offen ist oder ihr Auftrag startet (`ErrConfirmationPending`), und höchstens eine Anfrage je 2 s je Terminal (`ErrTooSoon`, `confirmGap`).
- `core/internal/terminal/confirm_test.go` – neuer `TestConfirmWhileStarting` mit `runs.block`: `GET` (auch nach Ablauf von `confirmKeep` auf der Fake-Uhr) liefert `confirmed` ohne `job`, `DELETE` `409` ohne Änderung, neue Anfrage `ErrConfirmationPending`; danach genau ein Lauf und `GET` mit `job`. `TestConfirmRuns` prüft `ErrTooSoon`; Shell-Client als Helfer `shellClient`.
- `core/internal/modules/actions.go`, `actions_test.go` – `ErrTooSoon` → `429 too_many_requests`.
- `core/cmd/vos/supervisor_actions.go`, `_test.go` – Meldung für `429 too_many_requests`.
- `web/app/src/components/terminal-confirm-dialog.tsx` – „Bestätigen“ nach jedem Öffnen und jedem Inhaltswechsel (`id`, `action`, `module`, `all`) `CONFIRM_HOLD_MS` = 1 s gesperrt: `aria-disabled`, `opacity-38`, Klick wirkungslos.
- `web/app/src/pages/admin-terminal.test.tsx` – neuer Test für die Sperre (Öffnen, Inhaltswechsel ohne Schließen, Schließen und neues Öffnen); bestehende Bestätigen-Tests warten die Sperre ab.
- `web/e2e/flows/core/terminal.spec.ts` – wartet, bis „Bestätigen“ frei ist.
- `docs/supervisor.md` – `429`, Zustand `confirmed` ohne `job`, `DELETE` nach Bestätigung, Sperre im Dialog.
Prüfungen: ./scripts/check – grün. `go test -race` für `core/internal/terminal` und `core/internal/modules` (Image `golang:1`) – grün. `./scripts/browsercheck --core --flow core/terminal` – grün (4/4, Bericht `WT/.cache/browsercheck/20261110T155725Z`).
Review-Punkte:
- Security 1 (mittel, Haltefrist während des Starts) – behoben, mit Test.
- Security 2 (niedrig, Inhaltswechsel vor dem Klick) – behoben (1 s Sperre); zusätzlich die optionale Begrenzung umgesetzt, aber mit 2 s statt 5 s und für jede neue Anfrage, nicht nur nach `cancelled`: einfacher und begrenzt die Schleife aus `Request`/`DELETE` ebenso.
- UI 1/2 (niedrig, vorbestehende Hinweise ohne Handlungsbedarf) – nichts zu tun.
- UX 1 (niedrig, aria-live beim Schließen) – nicht übernommen: Der Hinweis sagt selbst „kein Pflichtfix“; das Ergebnis wird in der `polite`-Region der Seite vorgelesen, und der Fokus geht ins Terminal zurück. Eine zweite Ansage im Dialog, der sich im selben Moment schließt, würde doppelt vorgelesen.
- UX 2 (niedrig, CLI-Texte nur englisch) – nicht übernommen: Konvention für `vos`/`vos-supervisor`, kein neuer Mangel.
Hinweise für Reviewer: Die Sperre im Dialog hängt am Inhalt, nicht an `open`; ein Wechsel ohne `confirm_closed` (volle Warteschlange) sperrt also auch. Die Gap-Prüfung in `Request` greift erst nach der Pending-Prüfung, eine offene Anfrage meldet weiter `confirmation_pending`.
