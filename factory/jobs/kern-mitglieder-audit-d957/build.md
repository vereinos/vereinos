## Runde 1
Status: FERTIG
Commits: baafc65 members: record every change in the audit log
Geändert:
- `core/internal/members/members.go`: `New(st, log, retention)` verlangt den Log; `Create/Update/Leave` nehmen `by audit.Actor` (Prüfung wie `roles.checkActor`, kein `ValidationError`) und schreiben per `record` → `audit.AppendTx` in derselben Transaktion; `Update` merkt sich nur tatsächlich geänderte Felder und schreibt/protokolliert bei 0 Änderungen nichts; `Leave` setzt `replaced=true`, wenn schon ein Datum stand; `PurgeExpired` wählt erst die IDs, löscht dann je ID und schreibt je ID `member.erase` (`system/members`, `reason=retention`); Konstanten `TargetType`, `Action*`, `systemActor`.
- `core/internal/members/http.go`: Principal aus `Authorize` in den Request-Kontext (`principalKey`, `actor(r)`), an create/update/leave weitergereicht.
- `core/cmd/vos-core/main.go`: `audit.New` vor `members.New`, Log übergeben; `purgeJobs` unverändert.
- `core/cmd/vos-core/handler_test.go`: an neue Signaturen angepasst; `TestPurgeJobs` prüft den `member.erase`-Eintrag vollständig.
- `core/internal/members/members_test.go`: Testhilfen (`newServiceOn`, `records`, `snapshot`) und Tests `TestNew` (nil-Log), `TestAuditCreateAndLeave`, `TestAuditUpdateRecordsChangedFields` (tabellengetrieben, inkl. „gleich nach Trimmen“ und unverändertes `updated_at`), `TestAuditUpdateFailuresLeaveNoEntry`, `TestAuditFailureRollsBack` (Akteur-ID 65 Zeichen → erst `audit` lehnt ab, `errors.Is(err, audit.ErrInvalidEntry)`; leere ID / unbekannter Typ → `checkActor`; Tabelle `members` und Log unverändert), `TestAuditFailsClosedOnBrokenStore` (Tabelle `audit_log` umbenannt: Create/Update/Leave/Purge scheitern, nichts geändert, Lesen geht), `TestAuditPurge` (2 gelöscht → 2 Einträge, leerer Lauf → keiner), `TestAuditListBySubject` (create, update, leave, erase).
- `core/internal/members/http_test.go`: `fakeAuth` liefert einen einstellbaren Principal (`p1`); `TestAPIAudit` (Kriterien 1–4 über die API, inkl. zweitem Principal `p2`), `TestAPIAuditFailure` (Principal-ID 65 Zeichen bzw. leer → 500 `internal`, keine Zeile, kein Eintrag, GET geht); `TestAPIDenied` prüft zusätzlich, dass 401/403/500 keinen Eintrag schreiben.
- `core/internal/members/log_test.go`: an `New`/`fakeAuth` angepasst; `TestAuditHoldsNoPersonalData` liest alle Spalten von `audit_log` (`SELECT *`) und sucht „Erika“, „Mustermann“, „Musterfrau“, `2019-01-01`, `2020-01-01`, `2024-06-30`.
- `docs/mitglieder.md`: Abschnitt „Prüfprotokoll“, „Prüfprotokoll-Einträge“ aus „Noch nicht enthalten“ gestrichen.
- `docs/datenschutz/pruefprotokoll.md`: Tabelle „Aktionen des Mitgliederbereichs“.
Prüfungen: ./scripts/check – grün (Web-Teil übersprungen, kein `web/node_modules`; Oberfläche nicht berührt)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Keine Migration; `core/internal/roles`, `access`, `auth`, `webui` nicht angefasst. In `main.go` nur die Reihenfolge `audit.New`/`members.New` geändert (mögliche Berührung mit kern-rollen-konten-46e3 nur in benachbarten Zeilen von `newCore`).
- Fail closed gilt auch für `PurgeExpired`: Ist das Protokoll defekt, scheitert die Löschung nach Frist und wird beim nächsten Lauf wiederholt. Das folgt der Spec (keine Änderung ohne Eintrag), verzögert aber im Fehlerfall die Löschung; der Fehler erscheint täglich im Log (`purge failed`, job=members).
- `Leave` mit demselben Datum wie bisher schreibt weiterhin (wie vor dem Job) und protokolliert `member.leave` mit `replaced=true`. Die Spec verlangt den No-op nur für `Update`; ich habe das bestehende Verhalten von `Leave` nicht geändert.
- `PurgeExpired` löscht je ID statt mit einem `DELETE … WHERE left_on < ?`, damit Löschung und Eintrag sicher dieselben IDs betreffen. Bei Vereinsgrößen unkritisch.
- Der Akteur wird vor der Eingabeprüfung geprüft (wie in `roles`): Ein leerer Principal bekommt auch bei ungültiger Eingabe 500 statt 400.
