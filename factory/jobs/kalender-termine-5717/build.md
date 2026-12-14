## Runde 1
Status: FERTIG
Commits: 7566921 calendar: club events with core.calendar.manage and month view
Geändert:
- `core/internal/access/access.go` (+Test): neues Recht `core.calendar.manage`, additiv ans Ende von `CoreRights()` angehängt; nicht in `AdminRights()` (öffnet keine Verwaltung), keine Voraussetzung.
- `core/internal/calendar/calendar.go`: Quelle `CoreSource = "core"`; `check` lässt `core` als Quelle zu und verbietet dort `url`; `Put` in `write(tx)` aufgeteilt (gemeinsam für Module und Verein); `visibleSources` liefert `core` („Verein“/„Club“) zuerst für jedes Nicht-Gast-Konto; `Purge` löscht `core` nie wegen fehlenden OIDC-Clients, die 90-Tage-Frist gilt; `Options.Audit`.
- `core/internal/calendar/manage.go` (neu): Service `CreateCoreEvent`/`ReplaceCoreEvent`/`DeleteCoreEvent`/`CoreEventByID` (eine Transaktion je Änderung mit Prüfprotokoll-Eintrag, zufälliger Schlüssel, Prüfung Rolle existiert / Konto aktiv und kein Gast → `fields.to = unknown`, Kontingent `MaxPerSource`) und Handler `POST /api/v1/calendar/events`, `GET|PUT|DELETE /api/v1/calendar/events/{id}` (401 → 403 `core.calendar.manage` → Inhalt; `to.account` braucht zusätzlich `core.accounts.read`).
- `core/internal/calendar/http.go`, `module.go`: Routen; `editable` in der Liste; `eventFields` gemeinsam für Modul- und Verwaltungs-Body (`DisallowUnknownFields` bleibt je Endpunkt wirksam, Module können kein `account` schicken).
- `core/internal/calendar/manage_test.go` (neu), `helpers_test.go`, `calendar_test.go`: Tests zu AK 1–8 (siehe unten), Quellenliste mit `core`.
- `core/cmd/vos-core/calendar_wiring.go`, `main.go`, `handler_test.go`, `calendar_wiring_test.go`: Prüfprotokoll an den Kalender; Verdrahtungstest mit echter Sitzung: fremder Ursprung `401`, ohne Recht `403`, admin legt an, Eintrag im Prüfprotokoll.
- `core/internal/records/records.go`: Verzeichnis `calendar_events` um Vereinstermine (Herkunft „Verwaltung des Vereins“) und Empfänger „Termine pflegen“ ergänzt.
- `core/internal/roles/*_test.go`: Katalog um das neue Recht.
- `web/app/src/lib/calendar.ts`: `editable`, `monthDays`, `VIEW_PARAM`/`MONTH_VIEW`, API der Vereinstermine.
- `web/app/src/pages/calendar.tsx`: Umschalter Woche/Monat (`?ansicht=monat`), Monatsraster (ein Aufruf, ≤ 42 Tage, Punkte auf 360 px, Titel ab 600 px, Tagesliste darunter), „Termin anlegen“, „Ändern“/„Löschen“ mit Rückfrage, Hilfe-Link, Statusmeldungen, Fokus-Rückgabe.
- `web/app/src/components/club-event-dialog.tsx` (neu): Dialog mit Titel de/en, Beschreibung, Ort, ganztägig oder von/bis, Zielgruppe; Feldfehler am Feld.
- `web/app/src/lib/roles.ts`, `locales/{de,en}.json`: Recht im Rollen-Editor, alle Texte de+en.
- `web/app/src/pages/calendar.test.tsx`, `role-edit.test.tsx`: Vitest für Raster, Umschalter, Blättern, `?datum=`, Dialog (anlegen, Feldfehler, ändern, löschen nach Rückfrage, ohne Recht keine Knöpfe), Hilfe-Link; Zahl der Kernrechte 20 → 21.
- `web/e2e/flows/core/kalender.spec.ts` (neu): Browserprüfung Woche, Dialog, Monat, Löschen.
- `docs/kalender.md`, `docs/rollen.md`, `docs/datenschutz/kalender.md`, `docs/datenschutz/pruefprotokoll.md`, `docs/hilfe/{de,en}/kalender.md`, `docs/hilfe/hilfe_test.go`, `web/app/src/lib/help.ts`: Doku und Hilfe-Seite „kalender“.

Prüfungen: ./scripts/check – grün im Lauf ohne Last (gofmt, vet, alle Go-Tests, i18n, Manifeste, Typen, Vitest; `# skipped 0`). Spätere Läufe unter Load 110–180 (parallele Fabrik-Jobs) scheiterten nur in Vitest-Suiten an der 5-s-Grenze des ersten Tests einer Datei mit Folgefehlern, jedes Mal in einer anderen Datei (admin-import, i18n, chat, member-access, accounts, einmal calendar); alle Go-Pakete waren grün. Dieselben Suiten laufen einzeln grün, und `npx vitest run --testTimeout=30000` in web/app ist unter derselben Last grün (87 Dateien, 2171 Tests). Bitte vor dem Merge bei normaler Last noch einmal `./scripts/check` laufen lassen.
`./scripts/browsercheck --core --flow core/kalender` – grün (4/4 Projekte, Exit 0, `.cache/browsercheck/20261119T140016Z`).

Migration: **keine**. Die reservierte Nummer **0047 wird zurückgegeben** – `UNIQUE (source, key)` dient schon als Index für das Kontingent je Quelle, alle Lesewege nutzen die vorhandenen Indizes.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Akzeptanzkriterien → Tests: AK1 `TestManageEvents` (+ fremder Ursprung in `TestCalendarWiring`), AK2 `TestManageNotModuleEvents`, AK3/4 `TestManageInvalid`, `TestManageLimit`, AK5/7 `TestManageVisibility` (Liste, `Events` = my_events, Abo, Schreibtisch, Auskunft, Export, Chip „Verein“, Gast, gesperrt, Rollenverlust), `TestManageEditable`, AK6 `TestManagePurge`, AK8 `TestManageAudit` (auch slog ohne Titel/Ort/Konto), AK9/10/12 Vitest in `calendar.test.tsx`, AK11 Browserprüfung.
- Rollen-Auswahl im Dialog: Die Rollenliste kommt aus `GET /api/v1/roles` und braucht `core.roles.read`; ohne dieses Recht bietet der Dialog nur „Alle“ (und „Eine Person“ mit `core.accounts.read`). Die Spec nennt das nicht; ich wollte keinen neuen Endpunkt außerhalb der Spec öffnen. Der Server prüft unabhängig davon nur, dass die Rolle existiert. In Doku und Hilfe vermerkt.
- Zielgruppe `account` akzeptiert nur aktive, reguläre Konten (Gäste und gesperrte würden den Termin nie sehen) → sonst `fields.to = unknown`.
- Text (Beschreibung) speichert der Dialog unter `de`; nur der Titel hat ein eigenes englisches Feld, wie in der Spec.
- 360 px: Das Monatsraster ragt 12 px in den Seitenrand (`-mx-3`), damit jeder Tag ein 48-px-Ziel bleibt (ohne das 46 px → Befund der Browserprüfung). Die Tagesknöpfe tragen ihren Namen als `sr-only`-Text statt `aria-label` (axe `label-content-name-mismatch`).
- Der lange Vitest-Fall für das Blättern im Monat ist in zwei Fälle geteilt (Blättern; Umschalter), damit er unter Last nicht an die 5-s-Grenze stößt.

## Runde 2
Status: FERTIG
Commits: 59af44b Merge branch 'main' into factory/kalender-termine-5717 · b121b1b calendar: hide personal club events without accounts.read
Geändert:
- `core/internal/calendar/manage.go`: `GET`/`PUT`/`DELETE` eines Termins für eine Person ohne `core.accounts.read` → `404 not_found` (wie „gibt es nicht“); `ReplaceCoreEvent`/`DeleteCoreEvent` bekommen `personal bool`, die Prüfung steckt in derselben SQL-Abfrage der Transaktion (`audience <> 'account'`), kein Zeitfenster zwischen Prüfen und Ändern; Hilfsfunktion `Handler.personal` auch in `readEvent`.
- `core/internal/calendar/manage_test.go`: `TestManageInvalid` prüft GET/PUT/DELETE ohne `core.accounts.read` → 404 ohne Konto-ID in der Antwort, Termin unverändert; mit dem Recht lesen (Konto-ID sichtbar) und löschen.
- `core/internal/calendar/http.go`: Kommentar von `Handler` neu umbrochen.
- `web/app/src/components/club-event-dialog.tsx`, `locales/{de,en}.json`: „Wer eine Rolle hat“ und „Eine Person“ stehen immer da, ohne `core.roles.read` bzw. `core.accounts.read` gesperrt mit Hinweis (neu `calendar.event.rolesNeeded`).
- `web/app/src/pages/calendar.test.tsx`: Vitest prüft die drei Optionen, Sperre und beide Hinweise.
- `docs/hilfe/{de,en}/kalender.md`: Satz zum Verschwinden in der Kalender-App statt „Abgleich aus den Kalender-Abos“; Satz, dass die Beschreibung nur auf Deutsch gespeichert und nicht übersetzt wird.
- `docs/kalender.md`: gesperrte Zielgruppen im Dialog, 404 für persönliche Termine ohne `core.accounts.read`.
Prüfungen: `git merge main` ohne Konflikte; ./scripts/check – grün (`# skipped 0`, „all checks passed“).
Review-Punkte:
- Security 1 (persönliche Termine ohne `core.accounts.read`): behoben, mit Go-Test.
- UX 1 (Rolle ohne `core.roles.read`): behoben, sichtbar und gesperrt mit Hinweis, de+en, Vitest.
- UX 2 („Rückgängig“ statt Rückfrage beim Löschen): nicht übernommen – die Spec verlangt die Rückfrage; Reviewer nannte es selbst „akzeptabel, später erwägen“.
- UX 3, UX 4: behoben (Hilfe de+en).
- Code 1 (Kommentar `Handler`): behoben.
Hinweise für Reviewer: Beim Ändern eines bestehenden Rollen-Termins ohne `core.roles.read` bleibt „Wer eine Rolle hat“ ausgewählt (gesperrt heißt nur: nicht neu wählbar), die Rolle bleibt wie bisher erhalten. „Eine Person“ ist jetzt auch ohne `core.accounts.read` sichtbar (gesperrt), statt ganz zu fehlen – damit beide gleich behandelt werden.
