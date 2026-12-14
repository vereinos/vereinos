# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
1. [niedrig] `web/app/src/pages/admin-modules.tsx:669-690` (`ModuleActions.run`) – Während der kurzen Zeit zwischen Klick und Antwort (`pending === true`, aber `reason === null`, weil kein Auftrag läuft und kein Update gesperrt ist) wird der Knopf per `aria-disabled` gesperrt, aber weder optisch gedimmt (`lockedClass` prüft `locked && reason`) noch mit einem Lade-Indikator wie `Checking` versehen, anders als in den Dialogen (`AddModuleDialog`, `RemoveModuleDialog`, `ModuleActionDialog`). Kein Verstoß gegen ein Akzeptanzkriterium, aber kleine Unstimmigkeit zum sonst durchgehaltenen Muster → optional `lockedClass`/`describedBy` auch für `pending` ohne `reason` greifen lassen oder einen `Checking`-Zustand ergänzen.

## Prüfung im Detail
- Spec/Build abgeglichen: `web/app/src/lib/modules.ts` (startModule/stopModule/backupModule/backupAllModules, `ModuleInfo.update`, `JOB_CODES.no_recipients`), `web/app/src/components/module-dialogs.tsx` (`ModuleActionDialog`), `web/app/src/pages/admin-modules.tsx` (`ModuleActions`, `BackupAllButton`, Sperren mit `aria-disabled`/`aria-describedby`, Fokus auf `JobProgress`), Backend (`core/internal/backup`, `core/internal/supervisor/{codes,status,backup,supervisor}.go`, `core/internal/modules/{client,handler,jobs}.go`) stimmen inhaltlich und in den Grenzen (Module nur über Kern-API) mit der Spec überein.
- Tests: Go tabellengetrieben (`status_test.go`, `jobs_test.go` `TestBackupNoRecipients`, `codes_test.go`, `backup_test.go` `TestRecipients`, `client_test.go` `TestClientReadsUpdate`, `handler_test.go`) decken AC9 ab; `lib/modules.test.ts` und `admin-modules-manage.test.tsx` decken AC1-AC8 ab (Knopf-Sichtbarkeit je Rechten/Zustand, Rückfrage-Fluss, Reauth-Wiederholung, Sperren mit Grund, `busy`-Fehlertext, `no_recipients`-Hilfe-Link); e2e `module-aktionen.spec.ts` deckt AC10 mit `page.route`-Mocks, 360 px/Desktop, hell/dunkel ab; `click({ force: true })` korrekt genutzt, um einen gesperrten, aber fokussierbaren Knopf zu testen (Build-Hinweis bestätigt).
- Hilfeseiten `docs/hilfe/{de,en}/module.md` bleiben bei 59 Zeilen (Limit 60), neuer Abschnitt als Fließtext, `oidc-client`-Befehl jetzt inline statt Codeblock – wie im Build-Hinweis beschrieben, keine Regression erkennbar.
- Sicherheit/Rechte: Rechteprüfung bleibt beim Kern (`core.modules.manage`, Reauth bei POST), Oberfläche blendet nur aus; Auftrags-Codes und Update-Markierung enthalten keine Pfade/Versionen (laut Code und Tests).
- Einfachheit/Ressourcen: kein zusätzliches Polling über das vorhandene `JOB_POLL_MS`-Intervall hinaus; `updatePhase`/`toUpdate` behandeln unbekannte/fehlerhafte Werte sicher (fail-safe als „updating“); keine neuen Abhängigkeiten.

Urteil: OK
