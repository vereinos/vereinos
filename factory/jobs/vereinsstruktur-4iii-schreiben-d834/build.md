## Runde 1
Status: FERTIG
Commits: cb7ef666 Let department leaders write members within their scope (vorher `git merge main`, Fast-Forward auf e5ef3017)
Geändert:
- `core/internal/departments/memberships.go` – neu `MemberScope(ctx, q, memberID, deptIDs, day) (in, outside, err)` (eine Abfrage, zwei `EXISTS`, auch in `*sql.Tx`) und `Service.MemberScope`; `Add`, `UpdateMembership`, `RemoveMembership`, `ChangeFee` mit Parameter `sc access.Scope` (nach `by`), Prüfung in `changeMemberships`: Pflicht (a) `inScope` → `ErrMemberNotFound`, Zielabteilung außerhalb → `department_id=unknown`, Pflicht (b) `scopedMembership` (weiter `id = ? AND member_id = ?`, Abteilung außerhalb → `ErrNotFound`); neu `AddNewTx` für „neues Mitglied mit Abteilung“.
- `core/internal/departments/http.go` – Schreibpfade unter `/members/{id}/departments` mit `AuthorizeScope(MembersWrite)`, Bereich an die Dienstfunktionen; `memberships` (GET) nutzt `MemberScope` statt `MembersInScope`/`slices.Contains`.
- `core/internal/departments/departments.go` – `DeleteFeeType` ohne die tote `scopedRoles`-Abfrage.
- `core/internal/members/scope.go`, `members.go`, `http.go` – `scopedWrite` (nur `POST /members`, `PATCH /members/{id}` mit Bereich), `CreateIn`/`UpdateIn` mit Bereich (`Create`/`Update` = vereinsweit), `NewMember.DepartmentID/FeeTypeID`, Callbacks `SetMemberScope` und `SetAddMembership`; `mayChange` in der Update-Transaktion (nicht im Bereich → 404, Zugehörigkeit außerhalb oder Konto → bare 403); `InScope` nutzt `MemberScope`.
- `core/cmd/vos-core/departments_wiring.go` – verdrahtet `departments.MemberScope` und `AddNewTx` (übersetzt `departments.ValidationError` in `members.ValidationError`).
- `core/cmd/vos/departments.go`, `main.go` – `vos departments list [--json]` (ID, Pfad, Mitglieder).
- Tests: `core/cmd/vos-core/scoped_write_wiring_test.go` (AC 1–6, 8 am echten Kern), `core/internal/members/scope_test.go` (AC 3, 7, 9), `core/internal/departments/scope_test.go` (MemberScope-Tabelle, AC 7, 9, AddNewTx, Quelltext-Test), `core/cmd/vos/departments_test.go` (AC 10 gegen echten departments-Handler, club-weit und mit Bereich); Aufrufer der geänderten Signaturen in Tests angepasst; `scoped_wiring_test.go` (4-i) angepasst, siehe Hinweise.
- Doku: `docs/rollen.md` (neuer Abschnitt „Schreiben mit Geltungsbereich“), `docs/mitglieder.md`, `docs/abteilungen.md`, `docs/cli.md`, `docs/konzept-vereinsstruktur.md` (Stand 4-iii), `docs/datenschutz/rollen-geltungsbereich.md`.
Prüfungen: ./scripts/check – grün (Go, vitest, node-Tests `# skipped 0`; `pnpm install` im Worktree nachgeholt, damit web nicht übersprungen wird). `./scripts/browsercheck --core --flow core/abteilungsleitung` und `--flow core/mitglieder` je 4/4 grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichung `AddTx` → `AddNewTx`:** Die Spec nennt `AddTx` als Callback. Pflicht (a) verlangt bei Zugehörigkeiten, dass das Mitglied schon im Bereich ist – ein neues ist das nie. Statt einer Lockerung in `AddTx` (z. B. „ohne Zugehörigkeit erlaubt“, das wäre ein IDOR-Weg für zugehörigkeitslose Bestandsmitglieder) gibt es `AddNewTx`: dieselbe Schreibfunktion (`changeMembershipsTx` + `add`, MembershipGuard), prüft nur die Abteilung gegen den Bereich und lehnt ein Mitglied ab, das schon eine Zugehörigkeit hat. `AddTx` (Import) bleibt unverändert vereinsweit.
- **4-i-Test angepasst:** `TestScopedGivesNoClubWideRightThroughHandler` erwartete 403 auf `POST/PATCH /members` und die drei Zugehörigkeitsschreibpfade; die sind jetzt gewollt erlaubt und stehen mit ihren Bereichsregeln in `scoped_write_wiring_test.go`. Alle übrigen Zeilen (und der Quelltext-Test zu `scoped_role_assignments`) sind unverändert grün. In `TestScopedJoinedOnNoBirthDateOracleThroughHandler` nennt die 403 für L jetzt `core.members.birthdate` statt `core.members.write` (AC 4).
- **AC 8, Anlegen und `joined_on`:** Ein neues Mitglied hat kein Konto, der MembershipGuard lässt es also durch; der Guard läuft trotzdem in derselben Transaktion (`AddNewTx`). Die Ablehnung mit Rollback ist in `TestCreateInScope` mit einem verweigernden Callback belegt. `joined_on` kann keine Regelgruppe erreichen (Regeln hängen an Zugehörigkeiten und `left_on`, Trigger verhindert Zugehörigkeit vor Eintritt); dazu kein eigener Wächter, begründet in `docs/rollen.md` und Konzept. Die vier Zugehörigkeitswege (POST, PATCH `started_on`/`ended_on`, PATCH `fee_type_id`, `fee-change`) sind am echten Kern mit Konto und gebundener Rolle getestet.
- **Bereich selbst:** `access.Scope` wird wie in 4-i vor der Transaktion berechnet (Zuweisungen/Baum); alle Mitglieds- und Zugehörigkeitsdaten werden in der Schreibtransaktion gegen `sc.Departments` geprüft. Ein Verschieben von Abteilungen prüft weiter der StructureGuard.
- **Konto-Prüfung:** `members.mayChange` liest `accounts.member_id` direkt (jedes Konto, auch gesperrt/ausstehend) – bewusst ohne weiteren Callback, fail-closed ohne Verdrahtung.
- **`PATCH` ohne Änderung:** Mit Bereich entfällt der frühe `Get`-Rückweg, sonst hätte ein leerer Body ein Mitglied außerhalb gelesen (getestet).
- **Oberfläche (4-iv):** Der Vergabe-Dialog sagt bei Rollen mit `core.members.write` noch, Ändern für Abteilungen gehe nicht; das ist jetzt über API/CLI überholt und gehört zu 4-iv (nicht im Umfang).
- `core/internal/erasure` und `dataexport` nicht berührt.

## Runde 2
Status: FERTIG
Commits: 3ca77499 Add --department to vos members add and hide outside fee types (vorher `git merge main`: bereits aktuell)
Geändert:
- `core/cmd/vos/members.go` – `vos members add` mit `--department <id>` und `--fee-type <id>` (→ `department_id`/`fee_type_id`); `--fee-type` ohne `--department` = Exit 2; `400 fields.department_id = required` wird zu „a department is needed … add --department <id> (see vos departments list)“ (`errDepartmentRequired`, Helfer `fieldCode`).
- `core/cmd/vos/client.go` – Text für bares 403 (`bareForbidden`) nennt neben fehlenden Rechten die Bereichsfälle (Mitglied auch in Abteilung außerhalb oder mit Konto) und verweist auf jemanden mit dem Recht für den ganzen Verein.
- `core/cmd/vos/main.go` – Hilfe: neue Flags bei `members add`; bei `departments list` Bedeutung von `-`.
- `core/internal/departments/memberships.go` – `checkFeeType` bekommt den Bereich: Beitragsart einer Abteilung außerhalb → `unknown` statt `other_department` (alle vier Wege: Add/AddNewTx, UpdateMembership, ChangeFee).
- Tests: `core/cmd/vos/main_test.go` (Body mit Abteilung/Beitragsart, Exit 2, neuer `TestMembersAddDepartmentRequired`, 403-Text), `core/internal/departments/scope_test.go` (Tennis-Beitragsart bei Add/Update/ChangeFee → `unknown`, nicht vorhandene → `unknown`, Bereich-intern weiter `other_department`, vereinsweit weiter `other_department`), `core/cmd/vos-core/scoped_write_wiring_test.go` (POST mit Beitragsart außerhalb → `unknown`, PATCH Tennis-Beitragsart jetzt `unknown`).
- Doku: `docs/rollen.md` (Schritt 3 ohne Teilnummer, mit CLI-Weg; Absatz „Kurz gesagt“ in Alltagssprache vorn, Pflichten (a)–(c) nur im technischen Absatz erklärt, aus den Tabellenzeilen entfernt; neue Tabelle „Meldung – Ursache – was tun“; `unknown` für Beitragsart außerhalb), `docs/cli.md` (Flags, `-`), `docs/mitglieder.md` (Satz in Alltagssprache vor den Codes, `other_department`/`unknown`), `docs/abteilungen.md`, `docs/datenschutz/rollen-geltungsbereich.md` (ohne Teilnummern).
Prüfungen: ./scripts/check – grün (`# skipped 0`, `# fail 0`).
Review-Punkte:
- UX 1 (hoch) `--department`/`--fee-type`: behoben, mit Test; Doku cli.md/rollen.md passt.
- UX 2 (mittel) 403-Meldung: behoben in der CLI (allgemeiner Text) plus Tabelle in rollen.md. **Kern bewusst nicht geändert:** Ein unterscheidbarer Grund („Zugehörigkeit außerhalb“ vs. „Konto“) verriete bei einem sichtbaren Mitglied, dass es in einer Abteilung außerhalb ist bzw. war (ggf. Art. 9, z. B. Rehasport) – genau das soll Pflicht (b) verbergen. Daher bleibt das 403 ohne Grund; die CLI nennt beide Möglichkeiten.
- UX 3 (niedrig) `-` in `departments list`: behoben (Hilfe und cli.md).
- UX 4 (niedrig) Alltagssprache: behoben (rollen.md „Kurz gesagt“, mitglieder.md Einleitungssatz, Pflicht-Verweise aus den Tabellen entfernt).
- UX 5 (niedrig) Teilnummern: entfernt aus rollen.md, abteilungen.md, datenschutz/rollen-geltungsbereich.md (die älteren „Teil 4-i/4-ii“ in rollen.md und das Konzept-Dokument mit seinen Stand-Abschnitten blieben unverändert).
- Security 1 (niedrig) `checkFeeType`: behoben, mit Tests.
- Code 1–3: keine Änderung nötig (akzeptiert).
Hinweise für Reviewer:
- Vereinsweit (`Scope{All:true}`, auch Import über `AddTx`) bleibt `other_department` unverändert; nur mit Bereich wird eine Beitragsart außerhalb zu `unknown`.
- Der neue 403-Text behält den Anfang „not allowed: your roles do not permit this“, er gilt für alle baren 403 (auch Rechteausweitung).
