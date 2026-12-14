## Runde 1
Status: FERTIG
Commits: 3e4495e core: roles through groups with origin and escalation guards
Geändert:
- `core/internal/store/migrations/0044_role_groups.sql` – `role_group_assignments` (PK, Index `group_id`, Kaskaden), Trigger gegen `admin` bei INSERT/UPDATE und gegen jedes UPDATE, `invitations.invited_by` (`ON DELETE SET NULL`); `effective_admins` unverändert.
- `core/internal/roles/groups.go` (neu) – `GroupResolver`/`SetGroupRoles`, `effectiveRoles` mit Herkunft, Abkürzung ohne Bindungen, Bulk `groupHolders`/`GroupHolders`, `BindGroup`/`UnbindGroup`/`GroupsOfRole` mit Reichweite, `ConfirmationError`, `Sensitive`, `MayAssignTx`, `MaxGroupRoles = 10`.
- `core/internal/roles/roles.go`, `me.go`, `http.go` – `hasRight`, `grantsOf`, `RolesOf`, `CoreGrants`, `HoldersOfAny`, `HolderCounts`, `mayRemove`, `MayAssign` über `effectiveRoles`; `DirectRolesOf` für die gemerkten Rollen beim Sperren; `SetRightsConfirmed`; `ApplyDefinitions` lehnt sensible Rechte an regelgebundenen Rollen mit `rights=confirmation_required` ab; neue Routen `GET/PUT/DELETE /roles/{id}/groups…`, `origins` bei `?principal=`, `roles` in `/me/rights`.
- `core/internal/rolereach/` (neu) – die eine Prüffunktion „neu erreichte Rollen“ (Stichtage heute, künftige Starts, Tag nach Ende, nichts ab `left_on`), daraus `MembershipGuard`, `StructureGuard` (konservativ über alte/neue Ahnenkette), `GroupGuard`, `CheckMember` (Weg 6), `CheckLeave` (Weg 3).
- `core/internal/groups/*` – `MembersReached`, `MembersReachedByRule`, `Rules`, `RuleMatches`, `RoleIDsOf`; `group.delete` nennt `role_ids` (bei vielen `role_ids_2` …) und gibt sie dem Wächter; `GET /groups/{id}` mit `role_ids` (neue Route, gab es vorher nicht).
- `core/internal/departments/memberships.go` – `MembersFrom` (wirksam an irgendeinem Tag ab heute), `MembershipsIn`; Paketkommentar.
- `core/internal/members/{members,import}.go` – Leave-Guard bekommt das neue Datum (`leftOn`, `""` = zurücknehmen) statt `leaving bool`; Tests angepasst.
- `core/internal/auth/{invite,lock,external,http,http_accounts,auth}.go` – `SetGroupRoleCheck`, Prüfung beim Einladen (`invited_by` gespeichert), Einlösen per Passkey **und** über externen Anbieter (`ErrInviteRightsChanged` → `409 invite_rights_changed` bzw. `?fehler=invite_rights_changed`), Entsperren (in der Transaktion), `LinkMemberTx`.
- `core/cmd/vos-core/{main,groups_wiring,leave,roledir_wiring,dataexport_wiring}.go` – Verdrahtung (Resolver, Guards, Leave-Guard, `CheckMember`), `accountRoles.RolesOf` nur direkt, Rollenverzeichnis mit Gruppen-Inhabern, Auskunft mit `origins`.
- `core/internal/roledir`, `core/internal/dataexport` – Inhaber über Gruppen im Verzeichnis (ohne Gruppe/Herkunft), `Role.Origins` in der Auskunft.
- `core/internal/transport`, `core/internal/modules` – `confirmation_required` als Ablehnung (Transport `409`, Vorschläge `400 fields.rights`).
- `core/internal/records/records.go` – `invited_by` und Rollen über Gruppen in „accounts“, Gruppen-Eintrag angepasst.
- `web/app/src/lib/{auth,external}.ts`, `locales/{de,en}.json` – Fehlertext `inviteRightsChanged` (Einladungsseite und Rückkehr vom Anbieter), Tests.
- Doku: `docs/rollen.md` (Satz zur Einladung neu, Abschnitt „Rollen über Gruppen“ mit Wegetabelle, API, Fehlercodes, Prüfprotokoll), `docs/datenschutz/{gruppen,anmeldung}.md`, `docs/tests-unter-last.md` (Messung), `docs/konzept-vereinsstruktur.md` (E11 = Entscheidung 2026-11-19).
- Tests: `roles/groups_test.go`, `roles/http_groups_test.go`, `roles/me_test.go`, `roles/groups_bench_test.go`, `rolereach/rolereach_test.go`, `auth/grouproles_test.go`, `groups/reach_test.go`, `store/rolegroups_test.go`, `roledir_test.go`, `transport/refusal_test.go`, `vos-core/rolegroups_wiring_test.go`, `invite.test.tsx`, `external.test.ts`.

Prüfungen: `./scripts/check` – grün (`# fail 0`, `# skipped 0`). `./scripts/browsercheck --core` – exit 0, 108/108 grün (u. a. core/rollen, core/mitglieder, core/gruppen, core/modul-rollen; Bericht `.worktrees/…/.cache/browsercheck/rollen-gruppen/`). Messung: `HasRight` mit 5 000 Mitgliedern, 200 Abteilungen, 50 Regelgruppen 163–207 µs, ohne Bindungen 8–9 µs → kein Cache.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Akzeptanzkriterien → Tests:** AC1 `store/TestMigration0044RoleGroups`, `roles/TestGroupRoleNeverAdmin`, `TestBindGroup`; AC2 `roles/TestEffectiveRoles` (14 Fälle) + `TestGroupRoleEndsOnLeavingDay`; AC3 `TestOIDCRightsThroughGroup`, `roledir/TestDirectoryGroupHolders`, `roles/TestHoldersThroughGroups` (helperdir-Regel `HoldersOfAny`), Auskunft/`me/rights`/`?principal=` in `TestRoleGroupsThroughHandler`, `TestMeRightsWithGroupRoles`, `TestAPIRolesOfPrincipalWithOrigins`; AC4 `roles/TestAPIGroupBindings`; AC5 `rolereach/TestMembershipGuard` (je kw/root, Snapshot-Vergleich inkl. Prüfprotokoll); AC6 `TestStructureGuard`; AC7 `TestCheckLeave`, `TestLeaveAndGroupRoles`, `TestGroupGuard` („leaving later“); AC8 `TestGroupGuard`, `TestGroupDeleteRecordsRoles`; AC9 `auth/TestInvite*GroupRoles*`, `TestUnlockChecksGroupRoles`, `TestLinkMemberChecksGroupRoles`, `TestExternalInviteChecksGroupRoles`, Ende-zu-Ende in `TestRoleGroupsThroughHandler`/`TestInviteWithoutInviterAndGroupRole`; AC10 `TestSensitiveRightOnRuleBoundRole`, `TestAPISetRightsConfirmation`, `transport/TestRolesRefusal`; AC11 `refused()` in `rolereach_test.go` (bare `ErrForbidden`, Snapshot) und `noSecretsLogged()` im Wiring-Test; Fail-closed `TestResolverErrorFailsClosed`, `TestGuardErrorRollsBack`.
- **Zusätzlicher Weg gefunden:** Einlösen einer Einladung über einen externen Anbieter (`auth.externalInvite`) legt ebenfalls ein Konto an; prüft jetzt genauso (nicht in der Spec genannt).
- **Leave-Guard-Signatur geändert** (`leaving bool` → `leftOn string`), weil die Prüfung das neue Datum braucht. Er läuft weiter vor der Transaktion von `Leave` (wie bisher); `CheckLeave` liest in einer eigenen Transaktion. Eigene Person und System sind wie bei direkten Rollen vom „entziehen dürfen“ ausgenommen, **nicht** aber von „neu erreicht“ (Zurücknehmen/Verschieben durch die Person selbst braucht Vergaberecht) – bewusst fail-closed.
- **Locking/Löschen:** `mayRemove` verlangt jetzt auch das Verwalten der Gruppenrollen (Sperre/Löschung beendet sie). `RemovePrincipal` löscht weiter nur direkte Zuweisungen; gemerkt werden nur direkte Rollen (`DirectRolesOf`), Gruppenrollen kommen mit dem Entsperren zurück, das dafür geprüft wird.
- **Guards bekommen `by` als String** (Vertrag aus T1); `rolereach` behandelt ihn als Benutzer. System-/Modul-Kennungen haben kein Konto, also keine Rechte → neu erreichte Rollen werden abgelehnt (fail closed).
- **Weg 2 konservativ wie in der Spec:** auch Löschen einer leeren Abteilung bzw. einer unbenutzten Beitragsart verlangt das Vergaberecht für Rollen an Regelgruppen auf der Ahnenkette, obwohl das faktisch nie Rechte bringt.
- **Reichweite einer Rolle** (`SetRightsConfirmed`): Konten über **alle** Gruppen der Rolle; Bestätigung nur nötig, wenn mindestens eine davon Regelgruppe ist. Reichweite zählt berechtigte Konten heute (ein heute gesperrtes Konto zählt nicht; Entsperren prüft).
- **Rollenvorschläge:** enthalten nur Modul-Rechte, können also nie ein sensibles Kern-Recht bringen; die Abbildung auf `fields.rights=confirmation_required` ist Verteidigung in der Tiefe und nicht per Modul-Test erreichbar.
- **Gast-Links:** Wer `core.guests.invite` über Datenpflege verliert, behält offene Links bis zum Einlösen; `guests.mayHost` prüft das Recht beim Einlösen erneut, nur die vorzeitige Bereinigung (`RightsChangedTx`) läuft nicht bei Datenänderungen. Kandidat für den Sammeljob.
- **Oberfläche:** Der Transport kennt den neuen Code `confirmation_required` noch nicht in seiner Fehlerliste (`admin-transport.tsx`), zeigt also den allgemeinen Fehler → 3-ii.

## Runde 2
Status: FERTIG
Commits: 4100f5c core: check group roles of a leaving in its writing transaction
Geändert:
- core/internal/members/members.go, import.go: neuer Hook `SetLeaveCheckTx` (`LeaveCheckFunc`), läuft in `Leave`, `CancelLeave` und im Import direkt nach dem `UPDATE members SET left_on` in derselben Transaktion, mit dem alten Datum; Fehler rollt alles zurück.
- core/internal/rolereach/rolereach.go: `CheckLeave(ctx, tx, by, memberID, oldLeftOn)` liest im schreibenden Tx; nachher = Datenbank, vorher = altes `left_on`. Beide Teile („verwalten dürfen“ für vorher ∪ nachher, „vergeben dürfen“ für neu Erreichtes) laufen dort. `Checker` braucht keinen Store mehr (`New(r)`).
- core/cmd/vos-core/leave.go, main.go, groups_wiring.go: `leaveGuard` ruft `CheckLeave` nicht mehr vor der Transaktion; `membersSvc.SetLeaveCheckTx(reach.CheckLeave)`.
- core/internal/departments/memberships.go: Fehler von `MembershipsIn` (und die zwei gleichlautenden in `membershipsOf`) ohne Mitglieds-Kennung.
- core/internal/roles/groups.go, roles.go: Alias `querier` entfernt, überall `Querier`.
- web/app/src/locales/de.json, en.json, pages/invite.test.tsx: „frag den Vorstand“ → „frag in deinem Verein“ (Review UI/UX niedrig).
- docs/rollen.md: Weg 3 prüft im schreibenden Tx; Hinweis bei `invite_rights_changed` „Gruppen prüfen und neu einladen“.
- Tests: `TestLeaveRaceWithMembership` (vos-core, echter Handler): beide Reihenfolgen und der parallele Fall (Zugehörigkeit committet zwischen Leave-Guard und Transaktion) für Zurücknehmen, späteres und früheres Datum → 403 ohne Änderung; schlägt ohne den neuen Hook fehl (geprüft). `TestLeaveCheckTxHook` (members): Hook läuft für Leave, Ersetzen, CancelLeave, Import mit altem → neuem Datum, Fehler rollt zurück ohne Protokolleintrag. `TestCheckLeave` läuft jetzt im Tx nach dem Schreiben.
Prüfungen: ./scripts/check – grün (# skipped 0)
Review-Punkte:
- Security 1 [mittel] Weg 3 außerhalb des schreibenden Tx: behoben wie oben. Hinweis: Das konkrete Szenario des Reviews (Zugehörigkeit ab einem Tag nach `left_on`) lässt die bestehende Validierung gar nicht zu (`started_on >= left_on` → `400 after_left`, der Test hält das fest). Die echte Lücke war der Teil „entziehen dürfen“: Eine Zugehörigkeit, die zwischen Guard und Schreiben committet, brachte eine Gruppenrolle, die der Austritt dann ohne Prüfung beendete bzw. das Zurücknehmen behielt. Genau das stellt der Test nach.
- Security 2 [niedrig] Mitglieds-Kennung im Fehler: behoben.
- Code 1 [niedrig] TOCTOU CheckLeave: mit Security 1 behoben.
- Code 2 [niedrig] Querier/querier doppelt: behoben.
- Code 3 [niedrig] `rolesWithOrigins` quadratisch: nicht übernommen (kein Text/Doku-Punkt, laut Review rein kosmetisch, Rollenzahl klein; kein neuer Umfang).
- Code 4, 5 [niedrig]: laut Review kein Handlungsbedarf.
- UI 1 / UX 1 [niedrig] „Vorstand“ im Einladungstext: neutral formuliert. UX 3 [niedrig] Satz in docs/rollen.md: ergänzt. UX 2: kein Handlungsbedarf.
Hinweise für Reviewer: Die Gruppenrollen-Prüfung beim Austritt läuft jetzt nach der Prüfung „letzte Administration“ des Guards. Wer `MayRemove` für das Konto besteht, aber eine Gruppenrolle nicht verwalten darf, erfährt also ggf. `member_last_admin` statt 403. `admin` kommt nie über Gruppen, und wer `MayRemove` besteht, darf die direkten Rollen inkl. `admin` ohnehin entziehen; ich halte das für unkritisch. Der Import ruft den Hook vor `after` (Zugehörigkeiten des Imports); diese prüft danach der `MembershipGuard` gegen das neue Datum. Writes laufen mit `BEGIN IMMEDIATE`, daher sieht die Prüfung alles vorher Committete.
