## Runde 1
Status: FERTIG
Commits: 54b548f modules: start, stop and back up from the overview
Geändert:
- `core/internal/backup/backup.go`, `keys.go`: Sentinel `ErrNoRecipients`; `usageError` packt optional eine zweite Art ein (`Unwrap() []error`), fehlende Datei und Datei ohne Schlüsselzeile wrappen `ErrUsage` und `ErrNoRecipients`.
- `core/internal/supervisor/codes.go`, `backup.go`: `CodeNoRecipients` in `JobCodes`; `newBackupTarget` gibt ihn per `withCode` zurück (Meldung und Exit 2 bleiben, gilt damit auch für `update` mit Backup).
- `core/internal/supervisor/status.go`, `supervisor.go`: `ModuleStatus.Update` aus `readUpdateMarker` (`updatePhase`, Lesefehler → `updating` mit Warnung im Log); `list` nutzt jetzt dasselbe Feld statt eigener Markierungslogik (Ausgabe unverändert).
- `core/internal/modules/client.go`, `handler.go`, `jobs.go`: `Status.Update` (unbekannt → `updating`), `moduleJSON.Update` (nicht verwaltet: `""`), `no_recipients` in `jobCodes`.
- Go-Tests: `status_test.go` (neu, keine/abgebrochene/restore_pending/beschädigte Markierung, JSON ohne Versionen/Pfad, `list`-Ausgabe), `jobs_test.go` `TestBackupNoRecipients` (Job-Code + CLI Exit 2 mit keygen, Modul und `--all`), `codes_test.go`, `backup_test.go` `TestRecipients` (ErrNoRecipients nur bei fehlend/leer/nur Kommentare), `client_test.go` `TestClientReadsUpdate`, `handler_test.go` (update durchgereicht), `jobs_test.go` im Kern (`no_recipients` akzeptiert).
- `web/app/src/lib/modules.ts`: `startModule`, `stopModule`, `backupModule`, `backupAllModules`; `ModuleInfo.update`; `toModule` exportiert; `JOB_CODES` + `no_recipients`.
- `web/app/src/components/module-dialogs.tsx`: `ModuleActionDialog` (Rückfrage für Anhalten, Sichern bei SQLite, Alle sichern; Fehler im Dialog, Hilfe-Link).
- `web/app/src/pages/admin-modules.tsx`: Knopfzeile `ModuleActions` je verwaltetem Modul, `BackupAllButton` neben „Modul hinzufügen“, Sperren mit `aria-disabled` + `aria-describedby`, Fokus auf `JobProgress` (jetzt `section` mit `tabIndex=-1` und `aria-label`) nach Auftragsstart, `HelpLink` auf `backup#schluessel` bei `no_recipients`.
- Locales de/en: nur neue Schlüssel `modules.actions.*`, `stopDialog`, `backupDialog`, `backupAllDialog`, `locked`, `jobCodes.no_recipients` (Block vor `modules.permissions` eingefügt).
- Tests: `lib/modules.test.ts` (neu), `admin-modules-manage.test.tsx` (9 Tests „starting, stopping and backing up“, 2 Übersetzungstests je Sprache), e2e `web/e2e/flows/core/module-aktionen.spec.ts` (neu).
- Doku: `docs/hilfe/de|en/module.md` Abschnitt `{#starten-anhalten}`, `docs/hilfe/de|en/backup.md` „Jetzt sichern“ verweist auf die Knöpfe, `docs/supervisor.md` Feld `update` (Supervisor und Kern), Code `no_recipients`, Satz „Knöpfe kommen später“ ersetzt.
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core`: voller Lauf 52/56 (nur module-aktionen rot: Playwright wartet bei `click()` auf aria-disabled-Knöpfen, Test mit `click({ force: true })` korrigiert); danach `--flow core/module-aktionen` 4/4 grün (alle Ansichten, keine Befunde; Hinweise: Inline-Hilfelinks < 48 px wie bestehende Links, ein axe „ungeprüft“). Berichte: `WT/.cache/browsercheck/20261111T073159Z` und `20261111T073347Z`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Fehler beim Absenden aus einer Rückfrage (Anhalten, Sichern SQLite, Alle sichern) stehen im Dialog (wie bei „Entfernen“), weil die Karte hinter dem modalen Dialog inert ist; Fehler ohne Rückfrage (Starten, Sichern PostgreSQL/ohne Katalog) unter der Knopfzeile mit `aria-live="assertive"` (Akzeptanzkriterium 7 ist mit Starten getestet).
- Sperrgrund: Läuft ein Auftrag, nennt die Karte nur diesen Grund (alle Knöpfe), sonst den Update-Grund (nur Starten/Sichern). Die Knöpfe beschreiben nur den Grund, nicht zusätzlich den Kartentitel; die Gruppe hat `aria-label` „Aktionen für {{name}}“.
- „Alle Module sichern“ bleibt während eines Auftrags sichtbar (gesperrt mit Grund); „Modul hinzufügen“ verschwindet wie bisher.
- Hilfeseiten haben ein Limit von 60 Zeilen (`docs/hilfe` Test): Der neue Abschnitt ist darum Fließtext, und der `oidc-client`-Befehl unter „Anmeldung einrichten“ steht jetzt inline statt als Codeblock.
- Merge-Risiko: paralleler Job MCP 29c ändert dieselben Locale-Dateien; hier nur zusammenhängende neue Blöcke in `modules`.
