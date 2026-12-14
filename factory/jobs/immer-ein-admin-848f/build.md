## Runde 1
Status: FERTIG
Commits: 9c8dfd2 Always keep at least one effective administrator
Geändert:
- `core/internal/store/migrations/0036_effective_admin.sql`: View `effective_admins` (einzige SQL-Stelle des Begriffs), Trigger `role_assignments_keep_effective_admin` und `members_leave_keeps_admin` mit fester Meldung.
- `core/internal/store/admin.go` (+ `admin_test.go`): `IsLastEffectiveAdmin(err)` erkennt die Trigger-Meldung; Tests für View, Trigger, Altbestand-Migration und Wettlauf auf SQL-Ebene (zwei Transaktionen, genau eine gelingt; einmal deterministisch mit gehaltener Schreibsperre, einmal gleichzeitig gestartet).
- `core/internal/store/storetest/storetest.go`: `ExecWithoutTrigger` baut in Tests Altbestände (Trigger kurz weg, danach mit Originaltext neu angelegt).
- `core/internal/store/migrate_test.go`: Erwartete Meldungen der 0007/0009-Tests angepasst, weil der neuere Trigger von 0036 zuerst feuert.
- `core/internal/roles/roles.go`: `keepAnAdmin` prüft zuerst die View; neue `Service.LastEffectiveAdmin`; Doku von Paket und `ErrLastAdmin`.
- `core/internal/members/members.go`: Leave-Guard bekommt `leaving bool` (Leave true, CancelLeave false); Rückfall in der Transaktion: Trigger-Meldung → `ErrLastAdmin`.
- `core/cmd/vos-core/leave.go`: Ausnahme für `ErrLastAdmin` bei der Rechteprüfung bleibt (Recht zuerst), danach für alle Handelnden (auch selbst und System) Prüfung gegen die View → `members.ErrLastAdmin`; nicht beim Zurücknehmen.
- `core/internal/auth/notices.go`: `last_admin_left` genau dann, wenn die View leer ist und ein aktives Konto `admin` hält (auch künftiger Austritt); `memberLeft` in `lock.go` war danach toter Code und ist weg.
- `core/cmd/vos-core/main.go`: Start-Warnung „no effective administrator; …“ ohne Konto-ID/Namen; Kern startet trotzdem.
- `web/app/src/pages/member-edit.tsx`, `locales/de.json`, `locales/en.json`, `member-edit.test.tsx`: Text `members.leave.lastAdmin` bei 409 `last_admin`, vitest. Die übrigen Sprachdateien sind leer und fallen ohnehin auf en zurück, daher nicht angefasst.
- `web/app/src/lib/accounts.ts`: Kommentar zu `Notice` an neue Bedeutung angepasst.
- Tests vos-core: `TestLeaveOfLastAdmin` (selbst, austretender Admin, Altbestand-Kennung ohne Konto, System; 403 vor 409), `TestLeaveLastAdminInTransaction` (Rückfall ohne Guard), `TestLastEffectiveAdminWays` (Austritt durch Admin/selbst/System, admin entziehen, eigenes admin entziehen, sperren, löschen, `DeleteAccountAs`, DSGVO-Löschung – je mit zwei, dann mit einem wirksamen Admin), `TestLastAdminSelfLockAndDelete` (`409 self`), `TestTwoAdminsLeaveAtOnce`, `TestTwoAdminsUnassignAtOnce`, `TestWarnNoEffectiveAdmin` (Altbestand: genau eine Warnung ohne personenbezogene Daten, Hinweis; nach `vos-core recover` und CancelLeave beides weg). `lock_wiring_test`, `member_erased_wiring_test` erzeugen den Altbestand jetzt mit `ExecWithoutTrigger` und prüfen zuerst die Ablehnung. `roles`: `TestLastEffectiveAdmin`. `auth`: Notices-Tests (künftiger Austritt meldet jetzt auch).
- Doku: `docs/rollen.md` neuer Abschnitt „Immer ein Admin“ (Begriff, abgelehnte Wege, Datenbank, Altbestand mit Ausweg); `docs/cli.md`, `docs/mitglieder.md`, `docs/konfiguration.md`, `docs/datenschutz/anmeldung.md` verweisen darauf bzw. sind angepasst.
Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --core – grün (40/40, exit 0)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung von der Spec beim Guard: Die Signatur von `SetLeaveGuard` hat jetzt `leaving bool`. Sonst hätte ein `CancelLeave` ohne Austrittsdatum (No-op) beim einzigen wirksamen Admin 409 bekommen.
- Start-Warnung: Hält gar kein Konto `admin`, kommt wie bisher nur die alte Warnung, nicht zusätzlich die neue (beide verweisen auf `recover`). So bleibt es bei genau einer Warnung.
- Notices: Bei mehreren nicht wirksamen Admin-Konten kommt ein Hinweis (erstes aktives Konto), weil der Text „das einzige Konto“ sagt. Der bestehende Hinweistext („…gehört zu einem ausgetretenen Mitglied… Danach wird dieses Konto gesperrt“) passt bei künftigem Austritt nur ungefähr; laut Spec bleibt er unverändert. Ein Assistent dafür steht unter „Später“.
- Die View steht in einem Trigger von `members`; `role_assignments_keep_effective_admin` feuert vor den älteren Triggern (deshalb die angepassten Meldungen in `migrate_test.go`).
- `UPDATE accounts SET member_erased_at` ist bewusst nicht abgesichert (Spec: kein Trigger auf `accounts`); der einzige Schreiber `MemberErasedTx` trifft nur Mitglieder, die längst ausgetreten sind.

## Runde 2
Status: FERTIG
Commits: e7390fc Word the last-admin home notice for a future leaving date
Geändert:
- `web/app/src/locales/de.json`, `en.json`: `home.notice.memberLeft` zeitformneutral („…gehört zu einem Mitglied, das ausgetreten ist oder austreten wird … gib einem anderen Konto die Rolle admin. Ab dem Austritt wird dieses Konto dann gesperrt.“ / „…who has left or is leaving … give another account the role admin. This account will then be locked from the leaving date.“); `home.notice.memberErased` ebenfalls „einem anderen Konto“ statt „einem zweiten Konto“ und jetzt zutreffend „gesperrt und gelöscht“ (so verhält sich der tägliche Lauf laut `docs/datenschutz/anmeldung.md`).
- `web/app/src/pages/home.test.tsx`, `web/app/src/i18n.test.tsx`: erwartete Texte angepasst (de/en, beide Gründe).
Prüfungen: ./scripts/check – grün (Protokoll `.cache/check-r2.log` im Worktree). Im ersten Lauf war ein Test des Moduls imkerei mit SIGKILL abgebrochen (Speicher/Parallelität, nicht von dieser Änderung berührt); im zweiten Lauf grün.
Review-Punkte:
- UX 1 [mittel] Startseiten-Hinweis bei künftigem Austritt: behoben (nur i18n-Texte und Tests).
- UX 2, UX 3 [niedrig]: positive Feststellungen, nichts zu tun.
- Code, Sicherheit, UI: Urteil OK ohne Befunde „niedrig“ zu Texten/Doku.
Hinweise für Reviewer: Logik von `home.tsx` und Kern unverändert; nur die beiden Texte und ihre Testerwartungen.
