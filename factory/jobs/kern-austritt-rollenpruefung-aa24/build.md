## Runde 1
Status: FERTIG
Commits: 4820000 core: leaving needs the right to withdraw the account's roles
Geändert:
- `core/internal/members/members.go`: neuer Hook `SetLeaveGuard`; `Leave` ruft ihn nach Datums- und ID-Prüfung vor der Transaktion (auch beim Ersetzen), Fehler mit `%w`, dann weder Speichern noch `member.leave` noch `afterLeave`.
- `core/internal/members/http.go`: `fail` bildet `access.ErrForbidden` auf `403 {"error":"forbidden"}` ab.
- `core/internal/auth/auth.go`: `(*Service).AccountOfMember` (Index `accounts_member`, füllt `LockedRoles`, `ErrNotFound` ohne Konto).
- `core/cmd/vos-core/leave.go` (neu): `leaveGuard(a, r)` nach Spec-Ablauf 1–4 (`MayRemove`, `ErrLastAdmin` erlaubt, bei `DisabledAdmin` zusätzlich `MayAssign(LockedRoles)`); `main.go` verdrahtet ihn neben `SetAfterLeave`. Paket roles unverändert.
- `core/cmd/vos/members.go`: `vos members leave` gibt bei `403 forbidden` den Text aus der Spec aus, Exit 1.
- `web/app/src/pages/member-edit.tsx`, `locales/de.json`, `locales/en.json`: `leave()` zeigt bei `403 forbidden` `members.leave.forbidden`, die Eingabe bleibt.
- `docs/mitglieder.md` (Endpunkt-Tabelle, Fehlertabelle, Abschnitt „Konto und Einladung“ samt Hinweis aufs Prüfprotokoll für Altfälle), `docs/rollen.md` (Absatz `core.accounts.manage` und `RemovePrincipal`).
- Tests: `members_test.go` (`TestLeaveGuard` tabellengetrieben, `TestLeaveGuardAfterChecks`), `http_test.go` (`TestAPILeaveGuard`: 403/500), `auth/lock_test.go` (`TestAccountOfMember`), `vos-core/leave_wiring_test.go` (AK 3, 4, 5, 7 mit echten Diensten), `vos/main_test.go` (AK 8), `member-edit.test.tsx` (AK 9).
Prüfungen: ./scripts/check – rot, aber nur wegen eines Fehlers, den es auf `main` schon gibt:
```
--- FAIL: TestDedupReplacesDamagedFile (0.04s)
    testing.go:1619: TempDir RemoveAll cleanup: openfdat /tmp/.../inbox/damaged/<sha>-....pdf: permission denied
FAIL	codeberg.org/oerm/vereinos/core/internal/inbox
```
  Gegengeprüft: Derselbe Test schlägt auch auf einem frischen `git archive main` mit `golang:1-alpine` (go1.27.3) fehl. Das Paket inbox hängt von keinem geänderten Paket ab (`go list -test -deps`). Alle anderen Schritte sind grün: gofmt, vet, alle anderen Go-Pakete, Modul-Manifeste, `pnpm typecheck` und `pnpm test` (38 Dateien, 787 Tests in app). Den Test habe ich nicht angefasst, weil er nicht zum Job gehört. Vorschlag: eigener kleiner Job. Wahrscheinlich reicht dafür ein `t.Cleanup`, das die Rechte der Datei unter `damaged/` vor dem Aufräumen wieder auf Schreiben setzt.
  Gegenprobe: Ohne die Verdrahtung des Guards schlagen `TestLeaveOfAdminNeedsAdmin` und `TestLeaveOfLockedAccount` fehl.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Zweig `ErrLastAdmin` (Variante A): Ein anderer Akteur als das Konto selbst kommt heute nicht dorthin, weil Akteur und Ziel beide `admin` haben und beide Konten sind; seit Migration 0007 gibt es nur Zuweisungen an Konten. Über die API tritt der Fall nur auf, wenn jemand den eigenen Austritt einträgt. Dann greift schon Schritt 2. `TestLeaveOfLastAdmin` prüft beides: den eigenen Austritt über die API und den Zweig selbst mit einer Altbestand-Zuweisung an eine Kennung ohne Konto. Für diese Zuweisung entfernt der Test in seiner Test-Datenbank den Trigger `role_assignments_need_account`.
- AK 7: Den Tag des Austritts simuliert der Test, indem er `left_on` per SQL auf heute setzt. Die Uhr von auth lässt sich in `newCore` nicht einstellen.
- Die Konten in `leave_wiring_test.go` werden über einen eigenen Helfer eingeladen. Jeder Browser bekommt dort eigene Adressen, sonst greift ab dem 5. Konto das Rate-Limit pro Adresse (`invited` startet jeden Browser auf 192.0.2.1).
- Die Oberfläche zeigt bei jedem `403 forbidden` auf den Austritt den neuen Text, wie in der Spec verlangt. Wer gar kein `core.members.write` hat, sieht also auch diesen Text. Der Kern unterscheidet die beiden Fälle absichtlich nicht.

## Runde 2
Status: FERTIG
Commits: 4534743 core: no new role for an account whose member is leaving
Geändert:
- `core/internal/store/migrations/0026_role_member_leaving.sql` (neu): Trigger `role_assignments_no_leaving_member` (BEFORE INSERT auf `role_assignments`, deckt REPLACE/Upsert; UPDATE schließt `role_assignments_no_update` aus), damit jeder Schreibweg abgesichert ist.
- `core/internal/roles/roles.go`: neuer Feldcode `CodeMemberLeaving = "member_leaving"`; `accountState` liest in der Zuweisungs-Transaktion zusätzlich per SQL `members.left_on` über `accounts.member_id` (kein Import von members/auth). Reihenfolge: Rechte → `unknown_account` → `account_disabled` → `member_leaving`. Gilt für `AssignAs` und `Assign` (System). Paketdoku angepasst.
- `core/internal/auth/lock.go`: `Unlock` lehnt eine nicht leere `restore_roles`-Auswahl ab, wenn das Mitglied ein (künftiges) Austrittsdatum hat: `400 fields.restore_roles = member_leaving`. Die Prüfung kommt nach `MayAssign`, das Konto bleibt gesperrt, die gemerkten Rollen bleiben. Ohne Auswahl wird weiter entsperrt. `memberLeftOn` ist neu, `memberLeft` nutzt es.
- `core/cmd/vos/members.go`: `errLeaveForbidden` ohne Rechte-Code, im Wortlaut der Oberfläche (UX 1).
- `core/cmd/vos/roles.go`: `vos roles assign` gibt bei `member_leaving` einen verständlichen Satz aus statt „invalid input (principal: member_leaving)“.
- `web/app/src/components/account-roles.tsx`: `400 principal=member_leaving` ergibt `roles.error.memberLeaving` (ohne „Erneut versuchen“).
- `web/app/src/components/account-actions.tsx`: `400 restore_roles=member_leaving` beim Entsperren ergibt `accounts.error.unlockLeaving` mit dem Hinweis, ohne Rollen zu entsperren.
- `web/app/src/locales/de.json`, `en.json`: die beiden neuen Schlüssel.
- Doku: `docs/rollen.md` (neuer Absatz „Keine neue Rolle nach eingetragenem Austritt“, gemerkte Rollen, Meldungen, Feldcode-Tabelle samt dem bisher fehlenden `account_disabled`, Prüfreihenfolge beim Zuweisen), `docs/mitglieder.md` (Abschnitt Konto und Einladung), `docs/datenschutz/anmeldung.md` (Fehler beim Entsperren).
- Tests: `roles_test.go` `TestAssignToLeavingMember` (tabellengetrieben: kein Datum, vergangen, heute, künftig; Assign/AssignAs, Rechteprüfung zuerst, kein Protokolleintrag, Trigger greift auch an der Software vorbei, Entziehen geht weiter), `http_test.go` `TestAPIAssignLeavingMember`, `auth/lock_test.go` `TestUnlockMemberLeaving`, `vos-core/leave_wiring_test.go` `TestNoRoleForLeavingMember` (Ablauf aus dem Befund: M trägt einen künftigen Austritt für ein Konto ohne Rollen ein → 200, Admin vergibt `admin` → 400 `member_leaving`, am Stichtag sperrt `LockLeftMembers` das Konto, kein `role.unassign` dafür; dazu Entsperren mit Rollen → 400, ohne Rollen → 200), `vos/main_test.go` (neuer CLI-Text, `roles assign` mit `member_leaving`), vitest in `account-roles.test.tsx` und `accounts.test.tsx`.
Prüfungen: ./scripts/check – grün (gofmt, vet, alle Go-Pakete inkl. inbox, Modul-Manifeste, typecheck, vitest: app mit 38 Dateien und 789 Tests).
Review-Punkte:
- Security 1 [mittel]: behoben mit Abhilfe (a). Die Sperre gilt bei **jedem** gesetzten `left_on`, auch einem vergangenen, nicht nur bei heute oder künftig. Das ist einfacher und kommt ohne Zeitzone im Trigger aus (`hasLeft` rechnet in der Server-Zeitzone, `date('now')` in SQLite in UTC). Ein Konto mit vergangenem Austritt ist ohnehin gesperrt (`account_disabled` greift zuerst). Die Ausnahme ist das letzte Admin-Konto, das aktiv bleibt, und neue Rollen braucht es nicht. Beim Entsperren habe ich die gezielte Variante gewählt: Abgelehnt wird nur die Rückgabe von Rollen, nicht das Entsperren selbst. Das ganze Entsperren abzulehnen hätte `409 member_left` wiederverwendet. Dann ließe sich aber ein von der Administration gesperrtes Konto mit Austritt zum Jahresende bis dahin gar nicht mehr entsperren, auch ohne Rollen. Außerdem würde die vorhandene Meldung „Mitglied ist ausgetreten“ nicht stimmen. Die Prüfung ist eine einzige Bedingung vor der Transaktion. Zwischen dieser Prüfung und `AssignAs` sichern `assign` und der Trigger selbst ab.
- UX 1 [mittel]: behoben. Der Text ist wörtlich der Vorschlag aus dem Review, und der CLI-Test ist angepasst.
- UX 2 [niedrig]: nicht übernommen, weil die Spec das so will: Wer kein Recht hat, soll nicht erfahren, ob ein Konto Rollen hat. Die Verfeinerung steht unter „Später“ (`may_leave`).
- UX 3 [niedrig]: nicht gestrafft. Der neue Absatz in `rollen.md` steht für sich und ist in kurze Sätze gegliedert. Die vorhandenen Absätze habe ich nicht umgebaut, damit der Diff beim Thema bleibt.
Hinweise für Reviewer:
- Wer einem Konto mit Austrittsdatum eine Rolle zuweist, die es schon hat, bekommt jetzt `400 member_leaving` statt eines stillen No-ops. Die Prüfung kommt vor dem `INSERT … ON CONFLICT DO NOTHING`, und der BEFORE-INSERT-Trigger würde ohnehin abbrechen. Die Oberfläche bietet diese Zuweisung nicht an.
- Eine Rolle für eine austretende Person geht erst, wenn der Austritt weg ist. Austritt zurücknehmen gibt es noch nicht (steht in den Docs). Ein Folgejob dafür wäre sinnvoll, ebenso ein Feld `member_left_on` in der Konten-API, damit die Oberfläche „Rolle vergeben“ vorab deaktivieren kann (Abhilfe (b) als Ergänzung).
- Wird ein Konto mit Rollen per `UPDATE accounts SET member_id` an ein austretendes Mitglied gehängt, fängt der Trigger das nicht ab. Diesen Schreibweg gibt es im Code nicht: `member_id` wird nur beim Anlegen gesetzt und durch `ON DELETE SET NULL` geleert. Deshalb gibt es dafür keinen eigenen Trigger.
