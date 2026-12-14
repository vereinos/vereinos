## Runde 1
Status: FERTIG
Commits: c7170ad transport: apply module updates of a plan (19b-i)
Geändert:
- `core/internal/supervisor/transport.go` (neu), `jobs.go`, `codes.go`: Auftragsart `transport` in `POST /v1/jobs` (1–32 Updates, Modul-ID, Release-Kalenderversion, keine Dublette, keine weiteren Felder, Body bis 8 KiB nur für `transport`); Vorprüfung ohne Änderung unter Sperrdatei, `createBackups(all)`, dann `updateModule` je Eintrag unter Sperre mit erneuter Prüfung, Abbruch beim ersten Fehler, Rest `skipped`; `Job.Steps`, Fortschritt über `jobRunner.setSteps`, Zeitlimit `backupAllTimeout + n·jobTimeout`; neue Codes `catalog_differs`, `not_newer`, `consent_required`.
- `core/internal/supervisor/transport_test.go` (neu): Akzeptanzkriterien 1–5 (Fake-Docker, Ereignisreihenfolge Backup → A → B, Fehler bei A mit/ohne DB, je Vorprüfung ein Fall ohne Docker-Aufruf und ohne Backup, Backup scheitert, 400er-Tabelle, 409 busy).
- `core/internal/modules/jobs.go`, `manage.go`, `handler.go`: Client und `wireJob` kennen `transport`, `Updates` und geprüfte `Steps`; `ToJobJSON` exportiert; `GET /api/v1/modules/jobs` auch mit `core.transport.apply` (damit `vos stand apply` den Auftrag verfolgen kann).
- `core/internal/access/access.go`: Recht `core.transport.apply` in `CoreRights`/`AdminRights`, nicht explizit.
- `core/internal/terminal/confirm.go`: `Action` um `PlanID`, `Steps`, `Target` (nie zum Browser) erweitert, Vergleich über `matches`, Recht je Aktion (`core.transport.apply` für Transport), Browser-Nachricht mit `plan_id`/`steps`, POST-Body mit `plan_id`.
- `core/internal/transport/` (neu): `POST /api/v1/transport/plan` und `/apply`, `Compute` (Refusal, `plan_id`), Bestätigung aus dem Web-Terminal, `RunConfirmed` (rechnet neu), Prüfprotokoll `transport.apply`/`transport.finished`, Beobachter mit `verified`.
- `core/cmd/vos-core/transport_wiring.go` (neu), `main.go`: Verdrahtung mit `buildStand` als eigenem Stand, gemeinsamer Runner für Bestätigungen, `stopTransport` vor dem Schließen der Datenbank.
- `core/cmd/vos/stand_apply.go` (neu), `stand.go`, `main.go`, `supervisor_actions.go`: `vos stand apply`, Exit 0/1/2/3/130 (130 jetzt allgemein in `exitCode`), kurze `core_update`-Zeilen und `verify` mit festen Platzhaltern, Golden aktualisiert.
- `web/app/src/lib/terminal.ts`, `components/terminal-confirm-dialog.tsx`, Locales de/en, `lib/roles.ts`, `lib/admin.ts`, `test/render.tsx`: Dialog zeigt „Modul X: von → nach“ und Backup-Hinweis, strenge Prüfung der Nachricht, Recht in den Listen.
- Doku: `docs/stand.md` (Transport anwenden), `docs/supervisor.md` (Auftrag `transport`, Bestätigung), `docs/cli.md`, `docs/architektur.md` Abschnitt 8, `docs/rollen.md`, `docs/datenschutz/pruefprotokoll.md`.
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“, Web-Tests liefen). Zusätzlich `go test -race` im Image golang:1 (CGO_ENABLED=1) für supervisor, modules, transport, terminal, cmd/vos – grün.
Review-Punkte: – (Runde 1)
Abweichungen von der Spec:
- Prüfprotokoll: Die Details eines Eintrags sind auf 16 Schlüssel, 128 Zeichen je Wert und 1 KiB JSON begrenzt. Die Schritte stehen deshalb in `steps`, `steps_2` …; passen bei sehr vielen langen Modul-IDs nicht alle hinein, zählt `steps_omitted` den Rest (die `plan_id` bindet sie trotzdem). Zusätzliche Details: `updates` (Zahl), bei Terminal `terminal` (Sitzungs-ID wie bei `module.*_requested`), bei `transport.finished` `job` und `reported_by=system`.
- Mehr als 32 Modul-Updates im Plan: Der Kern lehnt mit `409 too_many_updates` ab (CLI Exit 3), statt den Supervisor mit `400` scheitern zu lassen.
- `GET /api/v1/modules/jobs` erlaubt jetzt `core.modules.manage` oder `core.transport.apply` (403 nennt beide mit `any`), sonst könnte jemand nur mit dem Transport-Recht den eigenen Auftrag nicht verfolgen.
- Reihenfolge im Bestätigungs-Endpunkt: Zugehörigkeit zum eigenen Terminal (404) wird jetzt vor dem Aktionsrecht (403) geprüft, weil das Recht von der gespeicherten Aktion abhängt; `core.terminal.use` und die Sitzung kommen weiter zuerst. Doku angepasst.
- `vos stand apply` prüft nach Erfolg den Plan selbst noch einmal und endet mit Exit 1, wenn er nicht leer ist („not verified“); der Kern schreibt `verified` unabhängig davon ins Protokoll.
- Der Bestätigungsdialog hat eine zusätzliche Meldung `planChanged` für `409 plan_changed`.
- Supervisor importiert keine Kern-Pakete (bestehender Test): Das Release-Muster der Version steht dort als eigene Regex, gleich `stand.IsRelease`.
Nicht erledigt: Akzeptanzkriterium 11, zweiter Teil (von Hand auf der Test-VM ein Modul-Update per `vos stand apply` im Web-Terminal bis `verified true`) – braucht die Test-VM und einen Menschen.
Hinweise für Reviewer:
- `core/internal/supervisor/transport.go`: Vorprüfung und Update nehmen die Sperrdatei je Modul getrennt; zwischen Vorprüfung und Update prüft `update` erneut gegen den aktuellen Katalog. Module mit DB bekommen zusätzlich ihr eigenes Backup vor dem Update (über `updateModule`), also zwei Backups.
- `terminal.Action.Target` hält die Ziel-Stand-Datei (bis 1 MiB) nur im Arbeitsspeicher der offenen Bestätigung; sie geht nie an den Browser (Test `TestConfirmTransport`).
- Beobachter: `Options.Base` endet beim Herunterfahren; endet der Kern vor dem Auftrag, fehlt `transport.finished` (dokumentiert).
- Golden `stand-plan.golden`: neue kurze `core_update`-/`verify`-Zeilen; Test prüft, dass kein Pfad des Aufrufs außerhalb der Kopfzeile steht und keine Zeile länger als 100 Zeichen ist.

## Runde 2
Status: FERTIG
Commits: 14bb206 transport: refuse a changed catalog, clearer verify step
Geändert:
- `core/cmd/vos/stand.go`, `core/cmd/vos/testdata/stand-plan.golden`, `docs/stand.md`: Die Verify-Zeile besteht jetzt aus zwei vollständigen Teilsätzen: `verify: the new plan says "nothing to transport"; vos-supervisor list shows all modules running`.
- `docs/supervisor.md`: Vor dem Transport-Absatz steht eine Leerzeile, der Absatz ist eingerückt. Damit gehört er zu Punkt 3, und die Liste 1–4 läuft durch.
- `core/internal/supervisor/update.go`: `updateOptions.version` ist neu. Ist die Option gesetzt und bietet der Katalog beim Lesen in `updateModule` eine andere Version an, bricht `updateModule` vor jeder Änderung mit `catalog_differs` ab. Die CLI `vos-supervisor update` setzt die Option nicht, ihr Verhalten bleibt gleich.
- `core/internal/supervisor/transport.go`: `transport.update` übergibt `version: u.Version`, also die geprüfte und freigegebene Version.
- `core/internal/supervisor/transport_test.go`: Neuer Test `TestUpdateModuleCatalogChanged`. Bietet der Katalog eine andere Version an, kommt `catalog_differs`, Docker wird nicht aufgerufen, nichts wird gezogen, die Version bleibt gleich und es gibt kein `previous/`.
- `core/internal/transport/http.go`: Die 202-Bestätigungsantwort enthält nur noch `id`, `action`, `plan_id` und `expires_at`. Die leeren Felder `module` und `all` sind weg. `vos stand apply` liest nur `id` und `expires_at`.
- `web/app/src/components/terminal-confirm-dialog.tsx`: Die Schrittliste ist per `aria-labelledby` (über `useId`) mit dem Aktionssatz verknüpft. Die überlange Kommentarzeile ist umbrochen.
- `web/app/src/pages/admin-terminal.test.tsx`: Der Test prüft, dass `aria-labelledby` der Liste auf den Aktionssatz zeigt.
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“, Web-Tests liefen). Protokoll in `.cache/check-r2.log` im Worktree.
Review-Punkte:
- ux [mittel] Verify-Text: behoben. Der Vorschlag aus dem Review („…, and vos-supervisor list must show every module running“) ergibt 114 Zeichen. Der bestehende Golden-Test erlaubt höchstens 100 Zeichen je Zeile. Deshalb die kürzere Form mit Semikolon, ebenfalls zwei grammatisch vollständige Teilsätze.
- ux [niedrig] Leerzeile in `docs/supervisor.md`: behoben.
- security [niedrig] Katalog doppelt gelesen (TOCTOU): behoben. Ein Test ist dabei, die CLI `update` verhält sich wie bisher.
- code [niedrig] Leerfelder in der Bestätigungsantwort: behoben.
- code [niedrig] Lange Kommentarzeile: behoben.
- ui [niedrig] Liste ohne Beschriftung: behoben (`aria-labelledby`).
- ui [niedrig] Scrollen bei 32 Schritten in `dialog.tsx`: nicht übernommen. Das betrifft die bestehende Dialog-Komponente außerhalb dieses Jobs, und das Review verlangt hier ausdrücklich keine Änderung.
Hinweise für Reviewer:
- `updateModule` liest den Katalog weiterhin selbst, vergleicht aber jetzt die Version mit der freigegebenen. Ersetzt jemand zwischen den Lesevorgängen nur den Digest bei gleicher Version, fällt das nicht auf. Der Plan bindet aber nur Versionen, nicht Digests, und Pin und Zustimmung prüft `updateModule` weiterhin selbst.
