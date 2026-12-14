## Runde 1
Status: FERTIG
Commits: 3d29c94 core: lock and delete accounts on leaving, erasure and by admin (#42)
Geändert:
- `core/internal/store/migrations/0009_account_disable.sql`: `disabled_at`/`disabled_reason` (CHECK: beide oder keins, Grund aus admin/member_left/member_erased), Trigger `role_assignments_need_enabled_account`, `members_erase_disables_account`, `members_no_replace`, `accounts_no_replace`; zusätzlich `members_id_fixed` und `accounts_member_no_replace` (UPDATE OR REPLACE auf fremde Mitglieds-/Konto-Kennung hätte dieselbe Lücke wie REPLACE, siehe store/doc.go).
- `core/internal/auth/disable.go` (neu): `DisableAccount`, `EnableAccount`, `DeleteAccount`, `SweepAccounts`, `ErrAccountDisabled`, `ErrLastAdmin`, `ErrSelf`, Gründe als Konstanten; Checkpoint nach Löschen nach bestem Bemühen.
- `core/internal/auth/auth.go`: `Options.RemoveRoles`, `Account.DisabledAt/DisabledReason/Disabled`, `session()` filtert per JOIN auf accounts+members (fail closed), `selectAccount` mit LEFT JOIN members.
- `core/internal/auth/passkey.go`: Login prüft Sperre nach erfolgreicher Passkey-Prüfung → `403 account_disabled`, Protokoll `auth.login_failed reason=account_disabled` (Ziel = Konto).
- `core/internal/auth/recover.go`: `ListAccounts(ctx, st, now)` mit Sperrstatus; Ausstellen verweigert gesperrte Konten, Einlösen (begin und finish) ergibt `401 invalid_token`.
- `core/internal/auth/http_accounts.go`, `http.go`: neue Routen disable/enable/delete, Rechtswahl vor dem Parsen (`/invites` → invite, sonst schreibend → manage), `status`/`disabled_at`/`disabled_reason`/`may_manage` in GET.
- `core/internal/auth/invite.go`: Anpassung an die neue Abfrage; `hasLeft` nutzt `today()`.
- `core/internal/access`: `AccountsManage` in `CoreRights`.
- `core/internal/members`: `ErrLastAdmin`, `LeaveGuard` + `SetLeaveGuard`, HTTP `409 last_admin`.
- `core/cmd/vos-core/main.go`: `RemoveRoles` (übersetzt `roles.ErrLastAdmin`, `access.ErrForbidden`), Leave-Guard `keepAdminOnLeave`, `adminMissing` zählt nur nutzbare Konten, Job „accounts“ nach „members“.
- `core/cmd/vos-core/recover.go`: verweigert gesperrte Konten (Exit 1, Hinweis), Spalte STATUS in der Liste.
- Tests: `auth/disable_test.go`, `cmd/vos-core/accounts_test.go` (Verdrahtung, Kriterien 2, 4, 6–10), `recover_test.go` (11), `store/migrate_test.go` (1), `members` (Guard, 409).
- Oberfläche: `components/account-actions.tsx` (+ Test), `lib/accounts.ts` (`loadAccounts`, `disableAccount`, `enableAccount`, `deleteAccount`, neue Felder; `listAccounts` bleibt), `pages/accounts.tsx` (nur eingehängt, Fokus nach Löschen auf die Überschrift), `sign-in.tsx`, `member-edit.tsx`, `components/dialog.tsx` (optionales `initialFocus`, für Standardfokus auf „Abbrechen“), i18n nur unter `accounts.manage.*` (de + en).
- Doku: `docs/mitglieder.md`, `docs/datenschutz/anmeldung.md` (inkl. entschiedener Offener Frage), `docs/datenschutz/pruefprotokoll.md`, `docs/rollen.md`, `docs/konfiguration.md` (recover).
Prüfungen: ./scripts/check – grün (Go: alle Pakete ok; web: typecheck, 226 + 17 Tests). Zusätzlich Browserprüfung mit eigenem Kern auf 127.0.0.1:8391 und Datenverzeichnis im Scratchpad: Liste mit Chips/Gründen, Rückfrage mit Fokus auf „Abbrechen“, Sperren (Rollen entzogen, Protokoll `role.unassign` + `auth.account_disable reason=admin`), Löschen; Startlauf sperrte ein ausgetretenes Konto (`member_left`). Kern danach beendet, Testdaten gelöscht.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Offene Frage entschieden (Maintainer):** Austritt sperrt, gelöscht wird mit dem Mitglied nach der Löschfrist; Admins können gesperrte Konten vorher löschen. Vermerkt in `docs/mitglieder.md` und `docs/datenschutz/anmeldung.md`.
- **Abweichung von Kriterium 14:** `git diff main -- core/internal/roles` ist nicht leer, aber nur Tests: `catalog_test.go` und `http_test.go` zählen die Kern-Rechte wörtlich auf und brauchen `core.accounts.manage` (die Spec verlangt das neue Recht in `access.CoreRights`). Der Produktivcode von roles ist unverändert.
- Der Trigger `role_assignments_need_enabled_account` prüft nur `disabled_at`, nicht den Austritt (hängt vom Serverdatum ab). Ein ausgetretenes, noch nicht gefegtes Konto könnte also eine Rolle bekommen; sie wirkt nicht (Sitzung/Anmeldung abgelehnt) und der nächste Lauf entzieht sie.
- Reihenfolge der Prüfungen in auth: `409 self` vor `403 reauth_required` vor `404`; Rechte prüft der Handler vorher (403 forbidden).
- Zweites Sperren eines gesperrten Kontos ist 200 ohne neuen Protokolleintrag; Entsperren eines aktiven Kontos ebenso.
- `members_erase_disables_account` überschreibt den Grund (z. B. `admin`) mit `member_erased`, behält aber den Zeitpunkt; der Lauf löscht diese Konten.
- Entsperren ergibt `409 member_left` auch bei `member_erased` und wenn ein Admin-gesperrtes Konto inzwischen ausgetreten ist.
- `toAccount` in `lib/accounts.ts` akzeptiert fehlende neue Felder (älterer Kern, bestehende Test-Stubs) und setzt dann `active`.
- Schnittstelle zu web-rollen-verwalten-094c: `account-roles.tsx` sollte bei `status=disabled` kein „Vergeben“ anbieten (roles antwortet dort heute 500).
- Nicht angepasst: Abschnitt „Zugang zur Verwaltung“ auf der Mitgliedsseite zeigt ein gesperrtes Konto noch ohne Status.

## Runde 2
Status: FERTIG
Commits: b1c25b2 core: guard leaving by role escalation rules, lock before delete (#42) (auf dem Merge f78aad3 mit main/#43, Konfliktlösung in accounts.tsx beibehalten)
Geändert:
- `core/cmd/vos-core/leave.go` (neu): `guardLeave` (Leave-Guard mit Akteur), `mayWithdrawRoles` (Eskalationsregeln von `RemovePrincipal` mit `RolesOf`/`HasRight` nachgebildet: System und eigenes Konto frei, Admin darf alles, sonst `core.roles.write` + alle Rechte jeder Rolle, nie `admin`/eingebaute), `keepAdminOnLeave` (hierher verschoben, zählt nur Admin-Konten, die nutzbar sind **und** deren Mitglied kein Austrittsdatum hat; Konten ohne Mitglied zählen).
- `core/cmd/vos-core/main.go`: Guard-Verdrahtung mit Akteur, alte `keepAdminOnLeave` entfernt.
- `core/internal/members`: `LeaveGuard func(ctx, by audit.Actor, memberID)`; HTTP bildet `access.ErrForbidden` aus dem Guard auf `403 forbidden` ab.
- `core/internal/auth/disable.go`: `DeleteAccount` sperrt nach dem Rollenentzug in eigener Transaktion (`auth.account_disable reason=admin`), dann `DELETE`; `EnableAccount` entzieht vor dem Entsperren verbliebene Rollen über den Hook (Eskalationsregeln, `403`/`409 last_admin`), Hilfsfunktion `liftable`.
- `core/cmd/vos-core/recover.go`: Meldung „…can unlock it on the Accounts page of the web UI.“
- Oberfläche: `AccountStatus` (Chip) aus `account-actions.tsx` exportiert und in `accounts.tsx` direkt neben den Anzeigenamen gesetzt; `roles.account.disabled` kürzer („Gesperrte Konten bekommen keine Rollen.“), damit es den Chip nicht wiederholt; `member-edit.tsx` zeigt bei `403` beim Austritt `accounts.manage.leaveForbidden`; `leaveLastAdmin` nennt, dass Konten mit Austrittsdatum nicht zählen (de + en).
- Tests: `accounts_test.go` – `TestLeaveNeedsRightToWithdrawRoles` (Verdrahtung: nur `members.write`+`roles.write` → Austritt eines Admins und eines Kontos mit fremdem Recht `403`, `left_on` leer, kein `member.leave`; Konto mit Teilmengen-Rolle und Mitglied ohne Konto `200`; Admin `200`), `TestFutureLeavesKeepAnAdmin` (zwei Admins, Austritte nacheinander in der Zukunft → zweiter `409`), Tabelle `TestKeepAdminOnLeave` umgedreht/ergänzt; `disable_test.go` – `TestDeleteLocksFirst`, `TestEnableWithdrawsRolesFirst`, Refusal-Tabelle deckt Hook-Fehler jetzt auch für enable ab; members – Guard bekommt den Akteur, `403` über HTTP; vitest – Chip neben dem Namen, Austrittsmeldung für `forbidden`.
- Doku: `docs/rollen.md` (Rechtetabelle `core.members.write`, Abschnitt „Austritt“ unter Schutz vor Rechteausweitung, Entsperren/Löschen), `docs/mitglieder.md` (Löschfrist: Letzte Administration, Rollen des Kontos; API-Fehler 403/409), `docs/datenschutz/anmeldung.md` (Austritt durch andere, Letzte Administration, Löschen sperrt zuerst, Entsperren entzieht Restrollen, Fehler beim Entsperren).
Prüfungen: ./scripts/check – grün (Go alle Pakete ok; web: typecheck, 283 + 17 Tests). Keine Browserprüfung in dieser Runde (nur Chip verschoben, per vitest abgedeckt).
Review-Punkte:
- Security 1 [hoch]: behoben (technisch). Guard mit Akteur, `403 forbidden` ohne Speichern und ohne Protokolleintrag; Paket roles unverändert (`git diff main -- core/internal/roles` weiterhin nur die zwei Testdateien aus Runde 1).
- Security 2 [mittel]: behoben. Verbleibende Admins nur ungesperrt **und** ohne Austrittsdatum; Testfall „second admin leaves tomorrow“ erwartet jetzt `ErrLastAdmin`, dazu der HTTP-Test mit zwei Austritten in der Zukunft.
- Security 3 [niedrig]: behoben. `DeleteAccount` sperrt vor dem Löschen; scheitert das Löschen, bleibt das Konto gesperrt (Test mit liegengebliebener Rolle → Trigger → 500, Konto gesperrt, Sitzung ungültig; zweiter Versuch löscht).
- Security 4 [niedrig]: behoben mit Variante „EnableAccount entzieht vorher“. Begründung: deckt jede Sperre ab (Admin, Lauf), nutzt den vorhandenen Hook samt Eskalationsregeln, braucht keine Rollenabfrage in auth; ein zweites `withdrawRoles` nach `lock` hätte bei Eskalationsfehler eine bereits geschriebene Sperre mit `403` beantwortet. Im Normalfall (keine Rolle) ist der Aufruf ein No-op ohne Protokolleintrag.
- UX 1 [mittel]: behoben (englischer Seitenname „Accounts page of the web UI“).
- UX 2 [niedrig]: behoben (Chip direkt neben dem Anzeigenamen, umbricht auf schmalen Bildschirmen darunter).
- UX 3 [niedrig]: behoben durch kürzeren Rollenhinweis ohne „Das Konto ist gesperrt“.
Hinweise für Reviewer:
- `mayWithdrawRoles` dupliziert die Regel von `grants.mayManage` außerhalb von roles (so verlangt: roles unverändert). Ändert sich die Regel in roles, muss der Guard mit; der Verdrahtungstest fällt dann nicht zwingend auf. Später sinnvoll: eine exportierte Prüfung `roles.MayRemovePrincipal(ctx, by, id)`.
- Den eigenen Austritt darf man ohne Rollenprüfung eintragen (wie `RemovePrincipal` für sich selbst); der Letzter-Admin-Schutz gilt weiter.
- Die Prüfung läuft vor der Transaktion von `Leave` (wie der Letzter-Admin-Schutz); ein gleichzeitiger Rechtewechsel des Akteurs ist ein vernachlässigbares Fenster.
- `403` beim Austritt bedeutet in der Oberfläche beides (Recht fehlt / Rollen nicht entziehbar); der Text deckt beide Fälle ab.
- Löschen protokolliert jetzt bei vorher aktivem Konto `auth.account_disable` und danach `auth.account_delete` (Spec: „wie Sperren, dann DELETE“).
