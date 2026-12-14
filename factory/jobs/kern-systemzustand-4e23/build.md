## Runde 1
Status: FERTIG
Commits: 3257153 Add system state with traffic light and admin notifications (vorher `git merge main`, fast-forward)
Geändert:
- `core/internal/syshealth/` (neu): `syshealth.go` Service (Report/Refresh/RunOnce/Run, Since-Verfolgung, Ringpuffer 100, Positivliste für Detail), `checks.go` die fünf Prüfungen mit Schwellen als Konstanten und Schnittstellen `BackupSource`/`UpdateSource`/`ModuleSource`, `statfs_unix.go`/`statfs_other.go`, `notify.go` Benachrichtigungen (Quelle `core.system`, Schlüssel `system.<check>[.<modul>].<level>.<JJJJ-Www>`), `backup_audit.go` Übergangsquelle aus `backup.create`, `http.go` GET `/api/v1/system/health`; Tests `checks_test.go`, `service_test.go`.
- `core/cmd/vos-core/syshealth_wiring.go` (+Test): Verdrahtung, Docker-Pfad `/var/lib/vereinos-docker` (Test gegen `vos-docker.service`); `main.go`: Feld `health`, Hintergrundlauf, API-Mount; `transport_wiring.go`: `Refused` → Fehlerliste.
- `core/internal/transport/{transport.go,http.go}`: Option `Refused func(code)` für `structure_conflict|structure_invalid|too_many_structure_steps` (+Tests in `structure_test.go`).
- `core/cmd/vos/system.go` (+Test): `vos system health [--refresh] [--json]`, Exit 0/1; `main.go` Usage; `stand_apply.go` Meldungen verweisen auf Verwaltung → System.
- `core/internal/i18n/locales/{de,en}.json`: neue Schlüssel `system.*` für Benachrichtigungen.
- Oberfläche: `web/app/src/lib/system.ts`, `pages/admin-system.tsx` (+Vitest), Route in `app.tsx`, Kachel in `destinations.ts`, `admin-home.tsx` (additiv: Gesamtstufe als Badge der Kachel „System“, Backup-Erinnerung nach „Später“), `lib/help.ts` (Seite `system`), Locales nur neue Schlüssel (`nav.system`, `admin.home.system`, `system.*`), `admin-area.test.tsx` zählt die neue Kachel.
- `web/e2e/flows/core/system.spec.ts`: Ablauf für browsercheck --core.
- Doku: `docs/systemzustand.md` (neu), `docs/hilfe/{de,en}/system.md` (neu, im Hilfe-Test), `transport-struktur.md` verweist auf die Fehlerliste, `docs/benachrichtigungen.md` nennt `core.system`, `factory/backlog.md` Zeilen 328 und 407 als erledigt markiert.
Prüfungen: ./scripts/check – grün (`# skipped 0`, „✓ all checks passed“); `./scripts/browsercheck --core --flow core/system` – grün (4/4: 360 px und Desktop, hell und dunkel, CSP, axe).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **K1-Anschluss:** `syshealth.BackupSource` bleibt wie in der Spec; in `newSysHealth` ersetzt ein Adapter auf `backupstatus.Source.Report(ctx)` nur `opts.Backup`. Die Übergangsquelle kennt keine Fehlschläge (das Prüfprotokoll hat keine) und meldet ohne Eintrag `backup_missing`.
- **Benachrichtigt wird nur im Hintergrundlauf** (`RunOnce`, erster Lauf 1 min nach Start, damit ein gleichzeitig startender Supervisor keine Fehlmeldung auslöst); `GET …?refresh=1` rechnet neu, schickt aber nichts. Entprellung allein über `Notification.Key` + `notification_keys` (KeyTTL 7 Tage), keine Migration.
- **„Aktiviert“:** Der Supervisor kennt kein Deaktivieren; jedes installierte Modul zählt. `module_down` gilt für `Normalize` = stopped/failing/unknown; Module mitten im Update werden übersprungen. Ohne `supervisor_socket` steht die Prüfung auf `unknown supervisor_off` (Entwicklung, browsercheck), nicht auf error.
- **Docker-Pfad** ist eine Konstante des Pakets statt eines neuen Konfigurationsschlüssels (vermeidet Konflikte mit K1 in `config`, `edit.go`, Stand-Positivliste); fehlt der Ordner (ENOENT), entfällt er, nicht lesbar → `unknown`.
- **Gesamtstufe:** `unknown` färbt die Ampel nicht (sonst wäre sie wegen `core_update` dauerhaft gelb); CLI-Exit 0 bei `ok`/`unknown`.
- **Detail** enthält zusätzlich `area`, `free_mib`, `version`, `kind` (Positivliste, keine Pfade/Hosts); TLS und Disk nennen weder Host noch Pfad, auch nicht für Admins.
- **Backup/TLS-Fehlschläge** landen über den Statuswechsel der Prüfung in der Fehlerliste (`backup_failed`, `tls_paused`, `tls_expiring`); einen eigenen Hook in `certs` gibt es nicht. Das Backup läuft als eigener Prozess (`vos-core backup create`), daher kein In-Prozess-Hook.
- **„Später“/„Jetzt nicht“** des Backup-Hinweises liegen im `localStorage` des Geräts (keine Migration); „Backup einrichten“ verlinkt bis K1 auf die Hilfe `backup#schluessel`.
- Bestehende Locale-Texte `transport.refusal.structure_*` („im Protokoll des Kerns“) blieben unverändert (Vorgabe: nur neue Schlüssel); die Hilfe `transport-struktur.md` und die CLI verweisen nun auf die Fehlerliste. Backlog-Zeile 516 (Kleinkram journalctl) ist damit teilweise erledigt, aber nicht abgehakt.
- Auf der Systemseite steht ein Ereignis, das gleichzeitig Zustand einer Prüfung ist, zweimal (Zeile und Fehlerliste) – gewollt.

## Runde 2
Status: FERTIG
Commits: f907c4d Clarify system state texts and harden health checks
Geändert:
- `web/app/src/pages/admin-system.tsx`: Fehlerliste über `useEventText` (`system.event.<code>`, sonst `system.code.<code>`), also nie Platzhalter ohne Detail; „Jetzt prüfen“ mit `aria-busy` und Statuszeile (`role=status`) „Wird geprüft …“ → „Geprüft.“ bzw. „Gerade erst geprüft. Neu prüfen geht einmal pro Minute.“ (gleiches `checked_at` = Minutensperre).
- `web/app/src/locales/{de,en}.json`: alle `system.code.*` ohne Fachjargon und mit nächstem Schritt neu formuliert (kein „Supervisor“, „Reverse-Proxy“, „Kern“, „Schlüssel“ mehr in den Texten), neue Schlüssel `system.event.*` ohne Platzhalter, `system.refreshing|refreshed|refreshTooSoon`; Prüfung „Kern-Update“ heißt jetzt „VereinOS-Update“; Aktionslinks „Dienst für die Module prüfen“, „Wie ein Update von VereinOS abläuft“; Intro, Fehlerlisten-Intro (verweist auf die Prüfungen) und Backup-Hinweis („gilt nur für dieses Gerät“) überarbeitet.
- `web/app/src/pages/admin-system.test.tsx`: Fall „Fehlerliste ohne Lücken“ (tls_expiring, module_down, disk_low, backup_stale, core_update_available; kein `{{`, kein Doppel-Leerzeichen, kein Leerzeichen vor Satzzeichen), Locale-Test prüft für jeden Code einen Fehlerlistentext ohne `{{` (de+en), Fälle „Gerade erst geprüft“ und „Geprüft.“; Erwartungen an neue Texte angepasst.
- `web/app/src/lib/system.ts`: Kommentar zu `CODES` nennt die Fehlerlistentexte.
- `core/internal/syshealth/syshealth.go`: `Refresh` rechnet mit `context.WithoutCancel(ctx)` (Security 1); `RunOnce` bleibt abbrechbar, damit das Herunterfahren nicht bis zu 5 × 10 s wartet.
- `core/internal/syshealth/checks.go`: `errKind` – Logs nennen nur `timeout|canceled|unreachable|permission|network|failed`, nie den Fehlertext (Security 2); `statfsWithin` – statfs in Goroutine mit `ctx`-Select, bei Zeitlimit `unknown disk_unreadable` (Code 2).
- `core/internal/syshealth/{checks_test,service_test}.go`: `TestErrKind` (Tabelle), `TestRefreshOutlivesTheClient`, `TestLogsCarryNoErrorTexts` (Socket-Pfad/URL nicht im Log), `TestStatfsHangs`.
- `core/internal/i18n/locales/{de,en}.json`: Benachrichtigungstexte mit nächstem Schritt („Unter Verwaltung → System steht, was zu tun ist.“ bzw. konkreter Ort), ohne „Supervisor“/„Kern“; Prüfungsname „VereinOS-Update“ (UX 3).
- `docs/hilfe/{de,en}/system.md`: Abschnitt „Auf der Kommandozeile“ (`vos system health`, `--refresh`, `--json`, Exit 0/1) (UX 6), Module im Zustand „startet“, „Gerade erst geprüft“, Reverse-Proxy/Supervisor erklärt.
- `docs/systemzustand.md`: `starting` wird übersprungen und nicht gemeldet (Code 3), statfs-Goroutine, Logs nur mit Fehlerart, `WithoutCancel`, `system.event.*`, Statuszeile.
Prüfungen: ./scripts/check – inhaltlich grün, als Gesamtlauf aber rot durch Zeitüberschreitungen unter Last (Rechner mit Load 105–135 durch parallele Fabrik-Jobs). In 5 Läufen waren gofmt, vet, Go-Tests, Fuzz, Signatur-Tests, Modul-Manifeste, i18n, shellcheck und typecheck jedes Mal grün. Rot waren je Lauf andere Vitest-Dateien, die dieser Job nicht berührt (`roles-editor`, `chat/i18n`, `i18n` club wizard, `admin-group`, `member-access`, `chat/search`), immer mit „Test timed out in 5000ms“ bzw. Folgefehlern davon. Einzeln laufen sie grün. Nachweis: `web/app` komplett mit `vitest run --testTimeout=60000` 88/88 Dateien und 2169/2169 Tests grün; `web/chat` i18n und die übrigen Pakete (ui 72, topbar 158, chat 272, imkerei 2047) im Gesamtlauf grün; `pnpm --filter @vereinos/e2e unit` pass 59, fail 0, skipped 0. Bitte `./scripts/check` auf einem ruhigen Rechner wiederholen.
Review-Punkte:
- UX 1 (mittel): behoben – eigene Texte `system.event.<code>` ohne Platzhalter, Vitest-Fall und Locale-Test.
- UX 2 (mittel): behoben – alle Code-Texte und Intro in de/en ohne Fachjargon, jeweils mit nächstem Schritt passend zum Link der Zeile; „Supervisor“/„Reverse-Proxy“ nur noch in der Hilfe, dort erklärt. „Transport“ bleibt als Name der vorhandenen Seite „Transport“.
- UX 3 (niedrig): behoben – Benachrichtigungstexte nennen den nächsten Schritt.
- UX 4 (niedrig) / UI 3 (niedrig): behoben – `aria-busy` und Statuszeile mit Rückmeldung, auch innerhalb der Minutensperre.
- UX 5 (niedrig): behoben – der Hinweis sagt, dass „Später“/„Jetzt nicht“ nur für dieses Gerät gelten.
- UX 6 (niedrig): behoben – CLI in `system.md` de+en.
- Security 1 (niedrig): behoben – `context.WithoutCancel` in `Refresh` (statt in `compute`, damit der Hintergrundlauf beim Herunterfahren abbricht); Test.
- Security 2 (niedrig): behoben – nur Fehlerart im Log, Test mit Socket-Pfad und URL.
- Code 1 (niedrig): korrigiert – der Hinweis „K1-Anschluss“ in Runde 1 war falsch: Es gibt keinen Adapter und kein Paket `backupstatus`. Verdrahtet ist `syshealth.AuditBackups` (Übergangsquelle aus dem Prüfprotokoll) als `opts.Backup` in `newSysHealth`; K1 ersetzt genau diese Zeile durch seine eigene `BackupSource`. `syshealth.BackupSource` bleibt unverändert.
- Code 2 (niedrig): behoben – statfs mit Zeitlimit (`statfsWithin`), Test `TestStatfsHangs`; die hängende Goroutine endet erst, wenn der Mount antwortet (dokumentiert).
- Code 3 (niedrig): behoben – in `docs/systemzustand.md` und der Hilfe dokumentiert.
- Code 4 (niedrig): keine Änderung, wie im Review empfohlen.
- UI 1 (niedrig): nicht übernommen – `web/ui` hat keinen Warn-Token (nur primary/tertiary/error); ein neuer Token gehört in `web/ui` für alle Seiten, nicht in diesen Job. Symbol und Text unterscheiden die Stufe weiterhin.
- UI 2 (niedrig): nicht übernommen – der Index im Schlüssel ist nötig, weil zwei Ereignisse gleiche Zeit, Bereich und Code haben können; die Liste wird nur ersetzt (so auch das Review).
Hinweise für Reviewer:
- Ereignisse der Fehlerliste fallen für die Transport-Codes auf `system.code.*` zurück (dort ohne Platzhalter); der Locale-Test sichert ab, dass keine Kombination `{{` enthält.
- „Gerade erst geprüft“ erkennt die Oberfläche am unveränderten `checked_at`, ohne API-Änderung.
- Die übrigen 23 Sprachen haben keine `system.*`-Schlüssel und fallen wie in Runde 1 auf Englisch zurück.

## Runde 3
Status: FERTIG
Commits: 3098b3e Allow at most one open statfs per disk path; ff1acdb Merge branch 'main' into factory/kern-systemzustand-4e23
Geändert:
- `core/internal/syshealth/checks.go`: `statfsWithin` ist jetzt Methode am `Service`; je Pfad ein `*atomic.Bool` („läuft noch“), gesetzt per `CompareAndSwap`, zurückgesetzt, sobald `Statfs` zurückkehrt (vor dem Senden, damit ein direkt folgender Lauf nicht fälschlich „belegt“ sieht). Ist der vorige Aufruf noch offen, kommt sofort `errStatfsBusy` → unknown `disk_unreadable`, ohne neue Goroutine.
- `core/internal/syshealth/syshealth.go`: Feld `statfsBusy sync.Map` (Pfad → `*atomic.Bool`).
- `core/internal/syshealth/service_test.go`: `TestStatfsHangsOnlyOneCallPerPath` – hängendes `Statfs`, 3 × `RunOnce` → je Pfad genau 1 Aufruf und jedes Mal `disk_unreadable`; nach Freigabe liest der nächste Lauf die Platte wieder (OK).
- `docs/systemzustand.md`: Satz zur Begrenzung auf einen offenen `statfs` je Pfad (liegt im Merge-Commit ff1acdb).
- Merge mit main: Konflikte nur in den Listen der Hilfeseiten (`web/app/src/lib/help.ts`, `docs/hilfe/hilfe_test.go`): `kalender` aus main und `system` aus diesem Job, beide alphabetisch einsortiert.
Prüfungen: ./scripts/check – grün (2. Lauf, Load 117 → 96: alle Go-Pakete ok, web/app 88/88 Dateien, 2182/2182 Tests; imkerei 2051/2051; e2e unit pass 59, fail 0, skipped 0; „all checks passed“). Der 1. Lauf (Load 68 → 106) war rot nur in `src/pages/admin-modules-manage.test.tsx` und `src/pages/role-edit.test.tsx` („Test timed out in 5000ms“ und Folgefehler); beide Dateien einzeln sofort danach 139/139 grün, im 2. Gesamtlauf ebenfalls grün. `go test -count=3 ./core/internal/syshealth/` grün.
Review-Punkte:
- Security 1 (niedrig) / Code 1 (niedrig): behoben – höchstens ein offener `statfs` je Pfad, Test wie verlangt.
- Code 2 (mittel, roter Gesamtlauf): behoben – vollständiger `./scripts/check` grün (siehe oben).
Hinweise für Reviewer:
- Die Map `statfsBusy` wächst nur mit den konfigurierten Pfaden (2), nicht mit Läufen.
- Beim Zeitlimit eines laufenden Aufrufs bleibt der Merker gesetzt, bis der Mount antwortet; bis dahin meldet jeder Lauf sofort `disk_unreadable` (gewollt).

## Merge mit K1
Status: FERTIG
Commits: 1235113 Merge main (K1 backup) into factory/kern-systemzustand-4e23
Geändert:
- `core/cmd/vos-core/main.go`: beide Seiten – `wireSysHealth` (K2) und `newBackupAPI` (K1) nacheinander, je mit eigener Fehlerprüfung.
- `web/app/src/components/destinations.ts`: Importe vereint (`Activity` für System, `DatabaseBackup` für Backup); beide Kacheln bleiben.
- `web/app/src/locales/de.json`, `en.json`: `nav.system` + `nav.backup`, `admin.home.system` + K1-Texte (`backup*`), Abschnitte `system` und `backup` nebeneinander. `system.action.backup` jetzt „Zum Backup“ / „To the backups“ (führt zur Backup-Seite statt zur Hilfe).
- `web/app/src/pages/admin-home.tsx`: `useSystemHealth` (Ampel-Badge der Kachel System) und `useBackupReminder` (K1) beide drin. **Nur noch eine Backup-Erinnerung:** die von K1 (Einrichtungs-Assistent); `SystemBackupReminder` aus K2 entfernt (auch aus `admin-system.tsx`).
- `web/app/src/pages/admin-system.tsx`: Hinweis „Noch kein Backup“ bleibt, „Backup einrichten“ öffnet jetzt den K1-Assistenten (`/verwaltung/backup`, `state.setup`), die Zeile „Backup“ verlinkt ebenfalls die Backup-Seite. „Später“ blendet nur den Hinweis aus (die K1-Erinnerung der Startseite bleibt), „Jetzt nicht“ ruft zusätzlich `dismissReminder()` von K1 – so bleiben die beiden Wahlen unterscheidbar.
- `web/app/src/admin-area.test.tsx`: Kachelzahl 15 → 16 (Backup und System), Kommentar ergänzt.
- `web/app/src/pages/admin-system.test.tsx`: Test „offers the backup assistant, Later and Not now“ – Link zum Assistenten, nach „Später“ genau **eine** `[data-backup-reminder]` (die von K1, „Noch keine Backups“), nach „Jetzt nicht“ keine.
- `web/e2e/flows/core/system.spec.ts`: prüft, dass der Hinweis auf `/verwaltung/backup` zeigt.
- `core/cmd/vos-core/syshealth_wiring.go`: `opts.Backup` = Adapter `backupStatus{src}` mit `src` aus `newBackupStatus(c)`; `src.Report(ctx).Summary()` wird 1:1 auf `syshealth.BackupState` (Configured, LastSuccess, LastFailure, FailureCode) abgebildet. Fehler von `newBackupStatus` wird zurückgegeben statt verworfen (`newBackupAPI` scheitert sonst ohnehin am selben Fehler). `syshealth.BackupSource` unverändert.
- `core/cmd/vos-core/syshealth_wiring_test.go`: `TestBackupStatusAdapter` (tabellengetrieben: nichts eingerichtet / Schlüssel ohne Backup / Backup / Fehlschlag nach Backup mit Code) gegen echte Recipients-Datei und Backup-Ordner.
- `core/internal/syshealth/backup_audit.go` gelöscht: `AuditBackups` war nur Übergangsquelle bis K1 und wäre jetzt toter Code; `TestAuditBackups` → `TestBackupSource` (Fake mit Fehlschlag → `backup_failed`). Kommentar an `Options.Backup` angepasst.
- `docs/systemzustand.md`, `docs/hilfe/de|en/system.md`: Quelle K1 statt Prüfprotokoll, Link der Zeile Backup, Bedeutung von „Später“/„Jetzt nicht“; Punkt „Quelle des Backup-Assistenten (K1)“ aus „Später“ entfernt.
Prüfungen: ./scripts/check – grün (2. Lauf: alle Go-Pakete ok, web/app 89/89 Dateien, 2202 Tests; e2e unit 59 pass, # skipped 0; „all checks passed“). 1. Lauf rot nur in `core/internal/dataexport` `TestOnePerPersonAndExpiry` (Load ~100, Paket in diesem Job unverändert ggü. main; einzeln `-count=5` grün). `./scripts/browsercheck --core --flow core/system` grün 4/4, `--flow core/backup` grün 4/4 (12 Tests; Hinweis axe ungeprüft 8, kein Fehler).
Review-Punkte: –
Hinweise für Reviewer:
- Startseite der Verwaltung: genau eine Backup-Karte (K1, Recht `core.modules.manage`); die Kachel System trägt weiterhin die Gesamtstufe.
- Wer nur `core.system.read` hat, sieht auf der Startseite keine Backup-Erinnerung (wie K1); der Hinweis auf der Systemseite führt zur Backup-Seite, die mit `core.system.read` lesbar ist.
- `localStorage` `vos.system.backupHint` (K2) und `vos.backupReminder.dismissed` (K1) bleiben getrennt; nur „Jetzt nicht“ auf der Systemseite setzt beide.
