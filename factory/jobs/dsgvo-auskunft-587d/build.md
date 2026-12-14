## Runde 1
Status: FERTIG
Commits:
- d55a858 core: access report (Art. 15) as ZIP from core and modules
- 2ab527a core: test that backups leave out access reports

Geändert:
- `core/internal/dataexport/` (neu): `export.go` (Aufträge im Speicher, je Person einer, höchstens 2 parallel per Semaphore, 24 h TTL, `Prepare`/`Sweep`/`Run`, Audit), `collect.go` (Kerndaten, Audit-Filter, Modulaufrufe über `Caller`=modcall, Prüfung mit `vosconform`, Dateien mit Größe/SHA-256, ZIP mit festen Namen, `manifest.json`), `records.go` (Verarbeitungen des Kerns als `vos-records.v1`), `report.go` (bericht.html/report.html mit `html/template`, Übersetzungstabelle de/en), `http.go` (API selbst + `/members/{id}`), Tests (`export_test.go`, `http_test.go`, `helpers_test.go`: Fake-Module über httptest mit echtem `modcall.Client` und `modcall.Verify`, echtes `audit.Log`).
- `core/internal/modcall/modcall.go`: nur ergänzt – `ExportPath`, `RecordsPath`, `MaxExportBody`, `MaxRecordsBody`, `ExportTarget`, `ExportFileTarget` (+ Tabellentest); `Do` unverändert.
- `core/internal/access/access.go`: Recht `core.privacy.manage` in `CoreRights` und `AdminRights` (+ Tests in access/roles).
- `core/internal/auth/auth.go`: `Account.MemberErased()` (exportiert den schon vorhandenen Zustand für `person.json`).
- `core/cmd/vos-core/dataexport_wiring.go` (neu): Directory über auth/members/roles, Module = OIDC-Clients + Ingress-Upstream (gestoppte/ohne Upstream → `unreachable`), Club-Name + Absenderadresse des Vereinspostfachs als Kontakt, CallSigner. `main.go`: Manager in `newCore`, Handler unter `/api/v1/data-export`, `Prepare()` vor dem Start der Server, `Run` in der WaitGroup. Wiring-Test durch den echten Kern; Backup-Test, dass `exports/` nicht ins Backup kommt.
- `web/app`: `lib/data-export.ts`, `components/data-export-panel.tsx` (Start, Fortschritt mit `<progress>`, Abfrage alle 2 s per setInterval solange queued/running, Download „bis <Zeit>“, „Jetzt löschen“, Problemteile, Fehlerzustand, 409-Hinweis), Seite `pages/my-data.tsx` unter `/konto/meine-daten`, Link im Kontomenü direkt nach „Sicherheit“, Abschnitt „Datenauskunft“ in `member-edit` nur mit `core.privacy.manage`; Rechte-Listen (admin.ts, roles.ts, render.tsx), Texte de+en (`dataExport.*`, Katalogtext `core_privacy_manage`); Vitest `pages/my-data.test.tsx`.
- Doku: `docs/datenschutz/auskunft.md` (neu), Verweis in `docs/mitglieder.md`, Recht in `docs/rollen.md`, Aktionen in `docs/datenschutz/pruefprotokoll.md`.

Prüfungen:
- `./scripts/check` – grün.
- `go test -count=5 ./core/internal/dataexport/` grün (kein `-race`: das Docker-Go-Image hat kein cgo).
- `./scripts/browsercheck` – grün (Exit 0, alle Imkerei-Abläufe + sdk/nav in 4 Projekten, 245 s, Bericht `WT/.cache/browsercheck/dsgvo-auskunft/report.md`). **Die Browserprüfung deckt keine Kern-Seiten ab** (docs/browserpruefung.md, „Was nicht geprüft wird: Der echte Kern“; der Testkern liefert nur Modul-Oberflächen hinter dem Ingress). `/konto/meine-daten` ist daher dort nicht geprüft; Akzeptanzkriterium 10 (browsercheck-Teil) ist nur über Vitest und Typprüfung abgedeckt. Vorschlag für den Backlog: Folgejob „Browserprüfung für Kern-Seiten (Testkern mit Kern-SPA)“.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Akzeptanzkriterien → Tests: 1 `TestZipHoldsEveryPart`; 2 `TestModuleFailuresStayInTheReport` (unreachable, ohne Upstream, 503, Vertrag, falsches `module`, >32 MiB) + `TestMissingRecordsKeepTheData`; 3 `TestFileNamesNeverBecomePaths`, `TestTooLargeFilesOfAModule`; 4 `TestTargetsAreEscaped` (rohes `RequestURI` am Fake-Modul; Datei-IDs nach Vertragsmuster ändern sich durch `PathEscape` nicht, das Escapen selbst prüft `TestExportTargets` in modcall); 5 `TestReportEscapesModuleTexts`; 6 `TestMemberWithoutAccount`; 7 `TestHandler`; 8 `TestOnePerPersonAndExpiry`, `TestPrepareEmptiesTheDirectoryAndSweepRemovesStrays`, `TestAtMostTwoJobsRun`, `TestDeleteStopsARunningJob`; 9 `TestNothingPersonalInLogsAndAudit` (+ Aktionsfolge in `TestOnePerPersonAndExpiry`); 10 `my-data.test.tsx`.
- Ein Auftrag gehört zur Person (Schlüssel `principal/<konto>` bzw. `member/<mitglied>`): Startet der Admin für ein Mitglied mit Konto, bekommt das Mitglied selbst `409` bis Ablauf/Löschung und sieht den fremden Auftrag nicht (`404`), wie in der Spec („höchstens ein Auftrag je Person“, „nur wer gestartet hat, sieht ihn“). Die UI erklärt den 409.
- `failed`-Aufträge blockieren nicht; sie fallen nach 24 h oder per DELETE weg. Ein Kern-Fehler (DB) macht den Auftrag `failed`, Modulfehler nie.
- Status-Priorität je Modul: `files_incomplete` vor `too_large`, wenn beides vorkommt; die Dateiliste im Bericht nennt jede Datei einzeln.
- Records werden auch geholt, wenn der Export `error`/`invalid`/`too_large` ist; bei `unreachable` nicht (spart ein zweites Zeitlimit).
- Der Bericht siezt (formelles Auskunftsschreiben), die Oberfläche duzt wie der Rest der App. Der Bericht hat feste Farben im Inline-CSS (eigenständige Datei außerhalb der App, keine Tokens verfügbar) und eine Meta-CSP `default-src 'none'; style-src 'unsafe-inline'`.
- Das Status-Polling hält die Sitzung aktiv (gilt als Aktivität), nur solange queued/running.
- Möglicher Merge-Konflikt mit dsgvo-loeschung-a541 in `access.go`/Rechtelisten (falls dort ebenfalls ein Recht oder `core.privacy.manage` entsteht) und in `modcall.go` (Konstantenblock).
- Teil b (Postfach, Benachrichtigungen, Push, Kalender, Kacheln, Zähler, E-Mail-Protokoll) fehlt bewusst; #23 ist mit Teil a nicht erledigt.

## Runde 2
Status: FERTIG
Commits: bc1f68f dataexport: reauth for member reports, deadlines, storage cap

Geändert:
- `core/internal/dataexport/http.go`: Member-Routen `POST` und `GET …/download` (und neu `GET …/download/check`) verlangen `p.Fresh`, sonst `403 reauth_required`; eigene Auskunft bewusst ohne (Kommentar im Code); `ErrFull` → `503 storage_full`; `check` antwortet `204` ohne Audit, damit die UI vor dem Browser-Download bestätigen lassen kann.
- `core/internal/dataexport/export.go`: Schlüssel `jobKey(requester, person)` statt Person allein (Feld `requester` entfällt, Prüfung implizit über den Schlüssel); `Start` reserviert den Auftrag unter Lock vor dem Audit-Eintrag (bei Audit-Fehler wieder entfernt); Platzgrenze `MaxStorage` (8 GiB: fertige ZIPs mit echter Größe, wartende/laufende mit `MaxTotal`); Konstanten `ModuleTimeout` (10 min), `JobTimeout` (1 h), Felder für Tests.
- `core/internal/dataexport/collect.go`: Frist je Auftrag nur für Modulaufrufe (Löschen/Kernstopp beenden weiterhin den ganzen Bau), Frist je Modul inkl. Dateien; nach Ablauf der Auftragsfrist werden Module ohne Aufruf `unreachable`; `fetchFile` meldet „nicht angekommen“, danach werden übrige Dateien ohne Aufruf `files_incomplete`.
- Tests: `TestJobsAreSeparateByRequester`, `TestConcurrentStartsRecordOneJob` (8 parallele Starts → 1 Auftrag, 1 `requested`), `TestStorageLimit`, `TestModuleDeadline` (Fake-Modul hängt bei `/vos/export/files/`, genau 1 Dateiaufruf, Nachbarmodul ok), `TestJobDeadline` (Folgemodul nie aufgerufen, steht aber im Bericht), `TestFullStorageIs503`; `TestHandler` um `reauth_required` (POST, download, check; GET/DELETE ohne Fresh weiter erlaubt; eigene Auskunft ohne Fresh) erweitert; `TestOnePerPersonAndExpiry` ohne die alte Admin-409-Erwartung. Fake-Modul: `hangExport`/`hangFiles`.
- `web/app/src/components/data-export-panel.tsx`: optionales `withReauth`; Start darüber, Download im Mitgliedsmodus: `checkDownload` über `withReauth`, dann `goTo(downloadUrl)`; Abbruch des Dialogs ohne Fehlermeldung; `503 storage_full` mit eigenem Text; `<progress>` mit Token-Lauffläche (`bg-surface-container-highest`, `::-webkit-progress-bar`, `::-webkit-progress-value`/`::-moz-progress-bar` mit `bg-primary`).
- `web/app/src/lib/data-export.ts`: `checkDownload`.
- `web/app/src/pages/member-edit.tsx`: `DataExportSection` mit `useReauth(totp)` und Dialog.
- `web/app/src/locales/{de,en}.json`: 409-Text (eigener Auftrag, „wird unten angezeigt“), Download-Hinweis „innerhalb der 24 Stunden beliebig oft“, neuer Text `dataExport.error.full`.
- `web/app/src/pages/my-data.test.tsx`: neuer 409-Text; Bestätigung vor Start (POST zweimal nach Passkey) und vor Download (Abbrechen → kein Download, keine Meldung; bestätigt → `goTo` mit Download-URL).
- `docs/datenschutz/auskunft.md`: einheitlich „Konto“ statt „Sitzung/Person“, Trennung nach Auslöser, Fristen, Platzgrenze, frische Bestätigung (mit Begründung, warum nicht für die eigene Auskunft), `download/check`, Begründung der Anrede „Sie“ im Bericht.

Prüfungen: ./scripts/check – grün (Protokoll `WT/.cache/check-r2.log`); zusätzlich `go test -count=5 ./core/internal/dataexport/` grün.

Review-Punkte:
- Security mittel 1 (Fresh für Admin-Auskunft): behoben, inkl. UI mit `useReauth` um Start und Download. Weil der Download ein Browser-Download per Link ist (ein `403` dort käme als Datei an), fragt die UI vorher `GET …/download/check` (gleiche Prüfungen, kein Audit) über `withReauth` und startet erst dann den Download. Eigene Auskunft bewusst ohne Fresh.
- Security mittel 2 (Fristen): behoben (10 min je Modul, 1 h je Auftrag, Abbruch der Dateischleife nach erster nicht angekommener Datei), Tests.
- Security niedrig 3 (Platz in `exports/`): behoben mit Obergrenze 8 GiB über reservierten Platz im Speicher, `503 storage_full`. Freier Plattenplatz wird nicht geprüft (bräuchte `syscall.Statfs`, nicht portabel für Windows); ein Mindestabstand nach `DELETE` ist nicht eingebaut (klein gehalten; die Platzgrenze deckt das Plattenrisiko, der Rest wäre die geplante Grenze je Person/Zeitraum).
- Security niedrig 4 (Konto vs. Sitzung): Entscheidung „Konto“ in `docs/datenschutz/auskunft.md` einheitlich formuliert. **JOB/spec.md bleibt unverändert** (Abschnitt „Sicherheit & Datenschutz“ sagt noch „auslösende Sitzung“); die Doku ist maßgeblich.
- Security niedrig 5 (Admin-Auftrag blockiert Selbstauskunft): behoben, Schlüssel Auslöser+Person; weicht damit von „höchstens ein Auftrag je Person“ der Spec ab (jetzt: je Auslöser und Person), in der Doku beschrieben.
- Code niedrig 1 (doppeltes `requested`-Audit): behoben, Reservierung vor dem Audit; Test mit echter Nebenläufigkeit.
- Code niedrig 2 (`ownedLocked` linear): laut Review keine Änderung nötig, nicht geändert.
- UI mittel (Lauffläche): behoben mit Tokens; `no-fixed-colors`-Test grün.
- UI niedrig 2 (doppelte Überschrift): nicht geändert – laut Review kein Handlungsbedarf; beide Überschriften stehen nie auf derselben Seite.
- UX niedrig 1 (Anrede): Begründung in `auskunft.md`. UX niedrig 2 (409): Text ergänzt. UX niedrig 3 (mehrfacher Download): Hinweis ergänzt. UX 4: nur positiv vermerkt.

Hinweise für Reviewer:
- `check` nutzt `Manager.Get` (kein Audit, kein Öffnen der Datei); zwischen `check` und Download liegt nur ein Klick, das Bestätigungsfenster des Kerns (10 min) reicht.
- Die Auftragsfrist gilt nur für Modulaufrufe (`mctx` in `build`); Kern-Daten und ZIP-Schreiben laufen unter dem Auftragskontext, damit eine abgelaufene Frist nicht den ganzen Auftrag `failed` macht.
- Platzreservierung: `queued`/`running` zählen mit `maxTotal` (1 GiB), d. h. bei 8 GiB höchstens 8 gleichzeitig nicht fertige Aufträge im Verein.
- Ein Admin, der für sich selbst über die Mitgliedsroute startet, landet beim gleichen Schlüssel wie seine Selbstauskunft (gleicher Auslöser, gleiche Person) – gewollt.
- Browserprüfung wie in Runde 1 nicht für Kern-Seiten verfügbar; UI-Änderungen über Vitest abgedeckt.
