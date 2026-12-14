## Runde 1
Status: FERTIG
Commits: d8591f9 Let a future leaving be cancelled and show it on accounts
Geändert:
- core/internal/members/members.go: `CancelLeave`, `ErrAlreadyLeft`, `ActionLeaveCancel`; Kommentare an `leaveGuard`/`SetLeaveGuard` nennen das Zurücknehmen. Reihenfolge Akteur → ID-Format → Guard → Tx (lesen, ohne Datum nichts tun, `Status == left` → `ErrAlreadyLeft`, sonst `left_on = NULL` + `member.leave_cancel` ohne Details). `afterLeave` läuft nicht.
- core/internal/members/http.go: `DELETE …/{id}/leave` → 200 mit Mitglied; `ErrAlreadyLeft` → `409 member_left`.
- core/internal/members/{members_test,http_test}.go: tabellengetriebener `TestCancelLeave` (künftig/morgen/ohne/heute/vergangen/ungültige/unbekannte ID/Guard verweigert/Guard-Fehler, Guard-Argumente, afterLeave nie), Audit-Rollback auch für cancel, `TestAPICancelLeave` (200 `left_on:null`, nur read 403, Guard 403/500, 409, 404), DELETE …/leave in `allRequests`, `TestAPIEndpoints` und `TestAPIAudit`.
- core/cmd/vos-core/leave.go: nur Kommentar (Guard gilt auch fürs Zurücknehmen); main.go unverändert.
- core/cmd/vos-core/leave_wiring_test.go: `TestCancelLeave` mit echten Diensten (403 für members.read/write bei admin-Konto ohne Änderung/Eintrag, 200 durch Admin, danach `PUT …/principals` 204 statt 400; Konto ohne Rollen mit members.write; Austritt heute → 409, Konto bleibt gesperrt).
- core/internal/auth/auth.go: `Account.MemberLeftOn`; `selectAccount` liest es per korrelierter Unterabfrage `(SELECT m.left_on FROM members m WHERE m.id = accounts.member_id)` (statt LEFT JOIN, damit die angehängten `WHERE id = …`/`ORDER BY created_at` eindeutig bleiben) – damit tragen Liste, `lock`, `unlock` das Feld.
- core/internal/auth/recover.go: `ListAccounts` füllt `MemberLeftOn` über dieselbe Unterabfrage.
- core/internal/auth/http_accounts.go: `member_left_on` (Datum oder `null`, nur bei Konten mit Mitglied).
- core/internal/auth/{lock_test,invite_test}.go: `TestAccountsMemberLeftOn` (null ohne Mitglied/Datum, künftiges und vergangenes Datum, ListAccounts, lock/unlock-Antworten, no-store); erwartete Kontoliste um `member_left_on: nil` ergänzt.
- core/cmd/vos-core/recover.go: bei `noAdmin` und Austrittsdatum Exit 1 vor `IssueRecovery` (kein Token, kein `auth.recover_issued`), stderr nur mit Konto-Kennung; STATUS `leaving` in `printAccounts`.
- core/cmd/vos-core/recover_test.go: `TestRecoverRefusesLeavingAccountWithoutAdmin` (künftiges und vergangenes Datum; stdout leer, keine Namen/Datum auf stderr, kein Token, kein Eintrag; Liste zeigt `leaving`; mit Admin wird der Link ausgestellt).
- web/app/src/lib/accounts.ts (+Test): `memberLeftOn`; fehlt das Feld (älterer Kern), wird es `null`, ein Nicht-Datum ist `invalid_response`.
- web/app/src/lib/members.ts (+Test): `cancelLeave(id)` per `DELETE`.
- web/app/src/components/account-roles.tsx (+Test): „Rolle vergeben“ bei aktivem Konto mit `memberLeftOn` `aria-disabled`, Klick ohne Wirkung, Hinweis `roles.account.leaving` mit formatiertem Datum darunter per `aria-describedby`; gesperrte Konten nur bisheriger Hinweis.
- web/app/src/components/member-form.tsx: `LeaveSection` bekommt `status` und `onCancelLeave`; Knopf „Austritt zurücknehmen“ nur bei `leftOn && status === 'active'`, Rückfrage-Dialog mit Fokus auf „Abbrechen“; verschwindet der Knopf, geht der Fokus auf die Abschnittsüberschrift.
- web/app/src/pages/member-edit.tsx (+Test): `cancel()`; Erfolg → Meldung, Datum leer; 403 → `members.leave.cancelForbidden`; 409 member_left → `members.leave.cancelLeft`, Mitglied wird neu geladen (ohne Ladezustand, damit die Meldung stehen bleibt).
- web/app/src/test/members.tsx: Stub beantwortet `DELETE …/leave` (409 bei `status: left`).
- web/app/src/locales/{de,en}.json: neue Schlüssel `members.leave.cancel*`, `roles.account.leaving` angehängt, nichts umsortiert. Geändert (nicht nur ergänzt) wurde `members.leave.hint`, weil der Satz „den Austritt aber nicht zurücknehmen“ jetzt falsch wäre.
- docs/mitglieder.md, docs/rollen.md, docs/konfiguration.md (nur Sätze zu recover), docs/datenschutz/anmeldung.md (Verarbeitungsverzeichnis + API-Satz), docs/datenschutz/pruefprotokoll.md (eine Tabellenzeile `member.leave_cancel`, nicht in der Spec-Liste, aber dort sind alle Mitglieder-Aktionen aufgezählt).
Prüfungen: ./scripts/check – grün (Go, vet, gofmt, Manifeste, web typecheck + vitest 852/852). Im Worktree war `pnpm install --frozen-lockfile` nötig (nur aus dem Lockfile, keine Änderung an Dateien in Git).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Rückfrage-Text folgt wörtlich der Spec („Das Konto bleibt aktiv …“), auch für Mitglieder ohne Konto; ggf. UX prüfen.
- `recover`-Hinweis gilt auch für ein vergangenes Datum (aktives Konto, Sweep noch nicht gelaufen); dort hilft „undo the leaving“ nicht, „Choose another account“ schon.
- `member_left_on` wird bei jeder Konto-Ladung (auch `Account`, `AccountOfMember`) per PK-Unterabfrage gelesen; nur `adminAccountJSON` gibt es aus.
- `toAccount` im Web ist bei fehlendem `member_left_on` tolerant (null), damit Fixtures paralleler Jobs und ältere Kerne nicht brechen; die anderen Felder bleiben streng.

Status: OK

## Runde 2
Status: FERTIG
Commits: b6b6ecb Merge branch 'main' into factory/austritt-folgen-ab6a (ohne Konflikte) · 8e14aa4 Address round 1 reviews of leave cancellation
Geändert:
- web/app/src/components/member-form.tsx: `LeaveSection`/`CancelLeaveDialog` bekommen `hasAccount`; Rückfrage `members.leave.cancelText` (ohne Konto: „Die Person bleibt Mitglied.“) bzw. neu `members.leave.cancelTextAccount` (mit Konto, Rollen-Satz); `onCancelLeave` ist als „löst erst auf, wenn das Mitglied aktuell ist“ dokumentiert.
- web/app/src/pages/member-edit.tsx: `AccessSection` meldet per `onAccount` an die Seite, ob das Mitglied ein Konto hat (ohne `core.accounts.read` bleibt es `false`, dann der Text ohne Konto); 409 `member_left` wartet jetzt auf das Nachladen des Mitglieds, bevor `cancel()` zurückkehrt, so dass der Fokus-Effekt den tatsächlichen Status sieht.
- web/app/src/locales/{de,en}.json: `cancelText` neutral formuliert, `cancelTextAccount` ergänzt.
- web/app/src/components/account-roles.tsx: Hinweis `roles.account.leaving` nur bei `editable && assignable` (also nur neben dem Knopf).
- core/internal/auth/http_accounts.go: `lock`/`unlock` antworten über `changedAccountJSON`; `member_left_on` nur, wenn der Principal zusätzlich `core.accounts.read` hat, sonst `null` (ein Fehler der Prüfung zählt als „kein Recht“, geloggt ohne Personendaten).
- core/cmd/vos-core/recover.go: neuer Hinweis `leftHint` für Austrittsdatum ≤ heute (Serverzeitzone wie `members.Status`), nennt nur „anderes Konto wählen“.
- Tests: member-edit.test.tsx (Text ohne Konto, Text mit Konto, 409 mit verzögertem Nachladen → Fokus auf der Abschnittsüberschrift; ohne den Fix fällt der Fokus nachweislich auf `<body>`), account-roles.test.tsx (Konto hält alle Rollen → kein Hinweis), lock_test.go (nur `core.accounts.manage` → `member_left_on: null`, `member_id` bleibt), recover_test.go (künftig/heute/vergangen, Zurücknehmen nur bei künftig erwähnt), members.test.ts (Import sortiert).
- docs/datenschutz/anmeldung.md (Verarbeitungsverzeichnis + API-Satz: lock/unlock ohne Leserecht `null`), docs/konfiguration.md (recover-Hinweis ab dem Austrittstag), docs/mitglieder.md (Rückfrage nennt das Konto nur, wenn es eins gibt und die Person Konten sehen darf).
Prüfungen: ./scripts/check – grün (Go-Tests, vet, gofmt, Manifeste, shellcheck, web typecheck + vitest 857/857).
Review-Punkte:
- UX 1 [mittel] Rückfrage ohne Konto – behoben (zwei Texte de+en, Tests für beide).
- UX 2 [niedrig] recover bei erreichtem Datum – behoben (`leftHint`, Test mit künftig/heute/vergangen).
- UX 3 [niedrig] Fokus nach 409 – behoben (Nachladen wird abgewartet; Regressionstest mit verzögerter Antwort).
- Security 1 [niedrig] `member_left_on` bei lock/unlock – behoben (nur mit `core.accounts.read`, Doku angepasst, Test).
- UI 1 / Code 2 [niedrig] Hinweis ohne Knopf – behoben (Test).
- Code 1 [niedrig] Import-Reihenfolge – behoben. Code 3 = Security 1.
Hinweise für Reviewer:
- Wer `core.members.write`, aber nicht `core.accounts.read` hat, sieht immer den Text ohne Konto; er ist für beide Fälle wahr, nur ohne den Rollen-Satz.
- `changedAccountJSON` ruft den Authorizer ein zweites Mal (Muster wie in `modules/handler.go`); nur wenn überhaupt ein Datum vorliegt.
- recover vergleicht `MemberLeftOn` mit `env.now().Local()` – dieselbe Grenze wie `members.Service.Status`/`CancelLeave` (`ErrAlreadyLeft`).

Status: OK
