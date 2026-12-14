# Modulübersicht: Starten, Anhalten und Sichern im Browser

## Ziel
Wer `core.modules.manage` hat, kann ein Modul heute nur über das Web-Terminal starten, anhalten oder sichern, obwohl die Kern-Endpunkte (21e) dafür schon da sind. Danach geht das mit Knöpfen direkt in der Karte unter `/verwaltung/module`, mit Rückfrage, wo Mitglieder etwas merken, und mit Fortschritt und Ergebnis in der vorhandenen Auftragsanzeige.

## Umfang
- **`web/app/src/lib/modules.ts`:** `startModule(id)`, `stopModule(id)` (POST `/api/v1/modules/{id}/start|stop`, ohne Body), `backupModule(id)` (POST `/api/v1/modules/backups` mit `{"module":id}`), `backupAllModules()` (`{"all":true}`). Antwort wie bei install `202 {"job":…}` über `jobOf`. `ModuleInfo` bekommt `update: '' | 'updating' | 'restore_pending'` (fehlt das Feld: `''`; unbekannter Wert: `'updating'`). `JOB_CODES` um `no_recipients`.
- **`admin-modules.tsx`:** Je Karte eines `managed`-Moduls eine Knopfzeile (umbrechend, `wrapButtonClass`): „Starten“ bei `stopped`/`failing`/`unknown`, „Anhalten“ bei `running`/`starting`, dazu „Sichern“. Über der Liste neben „Modul hinzufügen“ „Alle Module sichern“ (nur, wenn mindestens ein Modul `managed` ist). Alle Aufrufe über `withReauth` (die Endpunkte verlangen für den Browser eine frische Sitzung, `403 reauth_required`), danach `setOutcome(null)`/`setRunning({job,name})` wie bei install – Fortschritt `JobProgress`, Ergebnis `JobOutcome`, Texte `modules.job.*` existieren schon.
- **Rückfragen** (neuer Dialog in `components/module-dialogs.tsx`, gleicher Aufbau wie `RemoveModuleDialog`, ohne Eingabe): „Anhalten“ immer („{{name}} ist danach für Mitglieder nicht erreichbar, bis du es wieder startest.“); „Sichern“ nur, wenn der Katalog `database: 'sqlite'` meldet („… ist während der Sicherung kurz nicht erreichbar, je nach Datenmenge bis etwa eine Minute.“); „Alle Module sichern“ immer (Hinweis auf kurz angehaltene SQLite-Module, angehaltene PostgreSQL-Module werden übersprungen). Starten und Sichern eines `postgres`-Moduls ohne Rückfrage.
- **Sperren** (Knopf bleibt sichtbar, `aria-disabled` + sichtbarer Grund per `aria-describedby`): solange ein Auftrag läuft (`running`), alle Knöpfe („Der Supervisor arbeitet gerade an einem Auftrag.“); bei `update !== ''` Starten und Sichern („Ein Update ist nicht abgeschlossen …“ bzw. „… wartet auf die Wiederherstellung seines Backups“, mit Hilfe-Link); Anhalten bleibt möglich. „Sichern“ entfällt für Module, deren Katalogeintrag `database: ''` hat (keine eigenen Daten); ohne Katalog bleibt es sichtbar. Fehler beim Absenden (busy, supervisor_*, forbidden, generic) unter der Knopfzeile über `useManageErrorText`, `aria-live="assertive"` wie bei „Einrichten“.
- **Backup ohne Empfänger:** neuer Auftrags-Code `no_recipients`. `core/internal/backup`: Sentinel `ErrNoRecipients` (fehlende Datei oder keine Schlüsselzeile), von `readRecipients` eingepackt; `core/internal/supervisor/codes.go`: `CodeNoRecipients`, in `JobCodes`, `newBackupTarget` gibt ihn per `withCode` zurück (CLI-Meldung und Exit-Code 2 bleiben). `core/internal/modules/jobs.go`: Code in `jobCodes`. Oberfläche: `JobOutcome` zeigt bei diesem Code zusätzlich `HelpLink` auf `helpHref('backup','schluessel')`; Text sinngemäß „Für Backups fehlt der Schlüssel. Die Person, die den Server betreut, legt ihn einmalig mit `sudo vos-core backup keygen` an.“
- **Update-Zustand in der Übersicht:** `core/internal/supervisor/status.go` `ModuleStatus.Update` (`json:"update"`, `""`/`"updating"`/`"restore_pending"`) aus `readUpdateMarker`; ein Lesefehler der Markierung gilt als `"updating"` (sicherer Fall). `core/internal/modules/client.go` `Status.Update` (unbekannte Werte → `"updating"`), `handler.go` `moduleJSON.Update` (`json:"update"`, für nicht verwaltete Module `""`). Rein additiv, keine Kern-Migration.
- **i18n:** neue Schlüssel unter `modules.actions.*`, `modules.stopDialog.*`, `modules.backupDialog.*`, `modules.backupAllDialog.*`, `modules.locked.*`, `modules.jobCodes.no_recipients` in `de.json` und `en.json`.
- **Doku:** `docs/hilfe/de|en/module.md` neuer Abschnitt `{#starten-anhalten}` (Starten, Anhalten, Sichern, Sperren); `docs/supervisor.md` Code `no_recipients` und Feld `update` in `GET /v1/modules`; `docs/hilfe/de|en/backup.md` „Jetzt sichern“ verweist auf den Knopf.

## Nicht im Umfang
- Neue Kern-Endpunkte, Rechte oder DB-Migrationen; Updates und Restore aus der Oberfläche.
- Eine Backup-Liste je Modul (`GET /api/v1/modules/backups` gibt es, Anzeige später).
- Zusammenführen der `aria-live`-Bereiche von Bestätigungsdialog und Web-Terminal (betrifft `admin-terminal.tsx`, nicht diese Seite) – siehe Später.
- Optionen für Backups (Ordner, Aufbewahrung): Socket-Aufträge nehmen immer die Server-Standardwerte.

## Akzeptanzkriterien
1. Vitest `lib/modules.test.ts`: die vier Funktionen schicken Methode, Pfad und Body exakt wie oben; `toModule` liest `update` (fehlend → `''`, unbekannt → `'updating'`); `toJob` kennt `no_recipients`.
2. Vitest `admin-modules-manage.test.tsx`: laufendes Modul zeigt „Anhalten“ und „Sichern“, angehaltenes „Starten“; ohne `core.modules.manage`, bei `supervisor !== 'ok'` oder für nicht verwaltete Module keine Knopfzeile.
3. „Anhalten“ öffnet die Rückfrage; „Abbrechen“ schickt nichts, „Anhalten“ schickt POST `/stop`, Dialog schließt, `JobProgress` zeigt „… wird angehalten …“, nach dem Poll `JobOutcome` „… ist angehalten.“ und die Liste lädt neu.
4. Starten (ohne Rückfrage) und Sichern eines `postgres`-Moduls starten sofort einen Auftrag; Sichern eines `sqlite`-Moduls fragt erst; „Alle Module sichern“ fragt und zeigt danach „Alle Module werden gesichert …“.
5. `403 reauth_required` öffnet den Reauth-Dialog; nach Bestätigung wird der Aufruf einmal wiederholt und der Auftrag startet.
6. Bei `update: 'restore_pending'` sind Starten und Sichern `aria-disabled`, der Grund steht sichtbar daneben und ist per `aria-describedby` verknüpft; Klick schickt nichts; Anhalten geht. Während ein Auftrag läuft, sind alle Knöpfe gesperrt mit Grund.
7. `409 busy` beim Absenden zeigt den Text `modules.errors.busy` unter den Knöpfen, die Liste bleibt.
8. Ein fehlgeschlagener Backup-Auftrag mit `code: 'no_recipients'` zeigt den Schlüssel-Text samt Link auf die Hilfe `backup#schluessel`.
9. Go: tabellengetriebener Test, dass `createBackups` ohne Empfängerdatei bzw. mit leerer Datei als Auftrag `no_recipients` meldet und die CLI weiter Exit-Code 2 mit keygen-Hinweis liefert; `ModuleStatus.Update` für keine/abgebrochene/`restore_pending`-Markierung; `GET /api/v1/modules` reicht `update` durch; `jobCodes` enthält `no_recipients`.
10. e2e `web/e2e/flows/core/module-aktionen.spec.ts` (Kern ohne Supervisor, daher wie `terminal.spec.ts` mit `page.route`): GET `/api/v1/modules` (supervisor ok, ein laufendes sqlite- und ein gesperrtes Modul), `/catalog`, `/jobs` und die POSTs gemockt; Ablauf Anhalten mit Rückfrage bis Ergebnis; bei 360 px und Desktop, hell/dunkel ohne axe-Befund, CSP- und Konsolenfehler; `./scripts/browsercheck --core` grün.
11. `./scripts/check` grün; keine festen Farben, alle Texte in de und en.

## Sicherheit & Datenschutz
- Rechte prüft der Kern (`core.modules.manage`, frische Sitzung, Prüfprotokoll `module.*_requested`/`job_started` existieren); die Oberfläche blendet nur aus. Keine neuen personenbezogenen Daten; Auftrags-Codes enthalten keine Pfade.
- Die Update-Markierung verrät nur die Phase, keine Versionen, Digests oder Backup-Pfade.
- Modulgrenzen unverändert: die Oberfläche spricht nur mit der Kern-API, der Kern mit dem Supervisor-Socket.

## Bedienung
Kein Assistent (einzelne Aktionen). Knöpfe bei 360 px umbrechend, Ziel ≥ 48 px, Fokus nach dem Schließen eines Dialogs zurück auf den auslösenden Knopf, nach Start eines Auftrags auf die Fortschrittsanzeige. Ergebnis wird über den vorhandenen `aria-live`-Bereich angesagt. Gesperrte Knöpfe bleiben fokussierbar (`aria-disabled`, nicht `disabled`). Alle Texte über i18n.

## Vorbild
Home Assistant Supervisor (App-Seite: Start/Stop/Neustart als Knöpfe, Zustand daneben) und YunoHost (Backup je App aus der Verwaltung): eine Aktion je Knopf, Zustand bestimmt die angebotene Aktion.

## Später
- Backup-Liste je Modul mit Datum und Größe; Restore aus der Oberfläche (mit Identität).
- Neustart als eigene Aktion; Updates über die Oberfläche.
- `aria-live` von Terminal-Bestätigungsdialog und Terminalmeldungen in `admin-terminal.tsx` zusammenführen.
