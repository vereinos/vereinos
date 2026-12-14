## Runde 1
Status: FERTIG
Commits: 8945770 Report a missing module image and fix module job follow-ups
Geändert:
- core/internal/supervisor/codes.go: `CodeImageNotFound` (in `JobCodes`) und `pullCode(err)` mit den fünf Textteilen, ohne Rücksicht auf Groß-/Kleinschreibung; bloßes „not found“ zählt nicht.
- core/internal/supervisor/supervisor.go: nur der Pull des Modul-Images nutzt `withCode(pullCode(err), err)`; `ImageInspect`, `--no-pull` und der PostgreSQL-Pull bleiben `pull_failed`.
- core/internal/supervisor/codes_test.go (neu): tabellengetriebener Test von `pullCode` (alle Fälle aus Kriterium 1, dazu `nil` und ein Dateifehler mit „not found“).
- core/internal/supervisor/jobs_test.go: neuer Fall „image not found“ in `TestServeJobCodesHideErrors` (Antwort ohne „manifest“), neuer `TestServeJobPostgresPullStaysPullFailed`.
- core/internal/supervisor/supervisor_test.go: `fakeDocker.pullErrs` (Pull-Fehler je Referenz), so eingefügt, dass gofmt die Ausrichtung nicht ändert.
- core/internal/modules/jobs.go: nur die eine Zeile von `jobCodes` um `image_not_found` ergänzt.
- core/internal/modules/manage.go: `systemActor` entfällt; `job_finished` und `Unregister` beim Aufräumen mit Akteur `user/<requestedBy>` und `reported_by=system` (ohne `requested_by`); ab `StartJob` `ctx := context.WithoutCancel(r.Context())` für StartJob, job_started, Register/Unregister; `pendingJob.superseded` und `pendingJobs.supersede(module)`, direkt nach der Annahme (vor job_started und Register) aufgerufen; `recordEnd` räumt bei abgelösten Einträgen nicht auf.
- core/internal/modules/{jobs,manage,provision}_test.go: Client nimmt `image_not_found` an, unbekannter Code (`manifest_unknown`) wird verworfen; Akteur/Details in `TestManageRecordsJobEndOnce`, `TestManageJobStartedFails`, `TestManageFailedInstallCleansUp` angepasst; neu `TestManageStartOutlivesRequest` (Kriterium 6) und `TestManageNewerJobSupersedesCleanUp` (Kriterium 7, gleiches und anderes Modul).
- core/cmd/vos-core/modules_{wiring,provision}_test.go: Akteur `user/<konto>`, `reported_by=system`, kein `requested_by`; `ListBySubject(<konto>)` liefert `install_requested`, `job_started`, `job_finished`; `client_remove` mit `job` = Auftrag von `job_finished`. (Nur Tests, `main.go` unverändert.)
- web/app/src/lib/modules.ts: `image_not_found` in `JOB_CODES`.
- web/app/src/pages/admin-modules.tsx: Mit `canManage` einmal `getCatalog`; `onSetUp` nur bei Katalogeintrag mit `ingress: true`; bei `ingress: false` Hilfe-Link `#anmeldung` (`modules.signInHelp`); sonst wie bisher `#nach-dem-installieren`, Fehler beim Abruf still.
- web/app/src/locales/{de,en}.json: nur ergänzt: `modules.jobCodes.image_not_found` (Text aus der Spec), `modules.signInHelp`.
- web/app/src/pages/admin-modules.test.tsx: Katalog-Mock im `setup`; neue Tests für ingress true/false, 503 und fehlenden Eintrag; ohne Recht kein Katalog-Abruf; Übersetzungstest rendert auch `signInHelp`.
- web/app/src/pages/admin-modules-manage.test.tsx: Codeliste aus `JOB_CODES` (enthält `image_not_found`), neuer Test zur Meldung bei `image_not_found` ohne „Prüfe die Internetverbindung“; Einrichten-Test mit Katalog-Mock.
- docs/supervisor.md: `image_not_found` in der Codeliste plus eigener Absatz; Punkt 3 (job_finished) und Teilzustände (client_remove-Akteur) angepasst; neuer Absatz zu `WithoutCancel`; Sätze zu abgelösten Aufträgen, Restrisiko und „Einrichten“ nur bei `ingress`.
- docs/datenschutz/pruefprotokoll.md: Akteur von `job_finished` und `oidc.client_remove`, Satz zur Auskunft.
- docs/hilfe/{de,en}/module.md: ein Satz zu beiden Meldungen unter „Modul installieren“ (weiter 59 Zeilen).
- docs/module-anmeldung.md, docs/datenschutz/anmeldung.md: veraltete Angabe `system/modules` beim Aufräumen nachgezogen (je ein Halbsatz), damit die Doku nicht widerspricht.
Prüfungen: ./scripts/check – grün (gofmt, vet, Go-Tests, Manifeste, shellcheck, Typen und vitest der Oberfläche)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `supersede` läuft sofort nach der Annahme durch den Supervisor, nicht erst beim Merken des neuen Auftrags: Sonst könnte ein `GET …/jobs` während `Register` noch für den alten Auftrag aufräumen. Das in der Spec genannte Restfenster (alter Eintrag schon per `take` entnommen) bleibt und steht in docs/supervisor.md.
- Schlägt der `job_finished`-Eintrag fehl, legt `recordEnd` den Eintrag mit seinem `superseded`-Stand wieder ab (`add`, nicht `supersede`); ein in genau diesem Moment angenommener neuer Auftrag markiert ihn nicht. Gleiches kurzes Fenster wie oben.
- Katalog-Abruf der Seite: Ein Ref verhindert einen zweiten Abruf; bricht der Effekt vor der Antwort ab (StrictMode-Doppel-Mount oder `canManage` kippt), wird das Ref zurückgesetzt und erneut gefragt. Der bestehende `getJobs`-Effekt mit `looked` hat dieses Muster nicht und fragt unter StrictMode (nur Entwicklung) nie nach laufenden Aufträgen – nicht in diesem Job geändert.
- `noSurface` hängt nur am Katalogeintrag; ohne Recht wird der Katalog nie geladen, also bleibt dort der Link `#nach-dem-installieren`.
- In `supervisor_test.go` wurde nur ein Feld ergänzt und ein Kommentar erweitert (keine Umformatierung), um Konflikte mit dem Docker-Desktop-Job klein zu halten.
Status: OK
