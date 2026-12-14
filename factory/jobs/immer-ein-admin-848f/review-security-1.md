# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- **Begriff `effective_admins`** (`core/internal/store/migrations/0036_effective_admin.sql`): Die View verlangt `disabled_at IS NULL`, `member_erased_at IS NULL` und `admin`, außerdem entweder kein Mitglied oder ein Mitglied mit `left_on IS NULL`. Damit zählt auch ein künftiges Austrittsdatum. Ein Konto ohne Mitglied zählt mit. Der Begriff steht nur an dieser Stelle in SQL. `roles.lastEffectiveAdmin`, der Leave-Guard, `auth.Notices` und die Start-Warnung lesen alle die View.
- **Trigger:** `role_assignments_keep_effective_admin` (BEFORE DELETE) und `members_leave_keeps_admin` (BEFORE UPDATE OF left_on, nur bei NULL → NOT NULL) haben die feste Meldung. In `NOT EXISTS` steht `IS NOT`, das ist NULL-sicher. REPLACE auf `role_assignments` setzt dieselbe Zeile wieder ein, das deckt der Kommentar ab. Die Trigger 0004, 0007 und 0026 sind unverändert.
- **Alle Schreiber, die die View verkleinern können, sind abgedeckt:**
  - `DELETE FROM role_assignments` gibt es nur in `roles.go:554/582`, beide laufen über `keepAnAdmin`, das zuerst die View prüft.
  - `UPDATE members SET left_on` (`members.go:489`) läuft über den Leave-Guard, den Trigger und den Rückfall `IsLastEffectiveAdmin` → `ErrLastAdmin`.
  - `UPDATE accounts SET disabled_at` gibt es nur in `auth/lock.go:188`, und zwar erst nach `RemovePrincipal`.
  - `UPDATE accounts SET member_erased_at` (`lock.go:742`) betrifft nur Mitglieder, deren Aufbewahrungsfrist abgelaufen ist. Sie sind ausgetreten und stehen deshalb nicht in der View.
  - `DELETE FROM accounts` (`lock.go:650`, `passkey.go:187` revertSetup) ist durch `accounts_no_delete_with_roles` gesperrt.
  - `DELETE FROM members`: `PurgeExpired` trifft nur Ausgetretene. `EraseNow` entzieht vorher die Rollen (`WithdrawMemberAccount`), die Ablehnung ergibt `409 last_admin`.
  - Import (`import.go:179`) legt nur neue Mitglieder per INSERT an. Es gibt keinen Code, der `accounts.member_id` bei einem bestehenden Konto ändert. Einladungen erzeugen nur neue Konten. Unlock, Assign und recover fügen nur hinzu.
- **LockLeftMembers / PurgeExpired:** Sie sperren oder löschen nur Konten mit erreichtem Austritt oder gelöschtem Mitglied, und diese stehen nie in der View. Der Rollen-Trigger feuert deshalb nicht. `lock_skipped` bleibt für Altbestände wie in der Spec vorgesehen.
- **Wettläufe:** `store.Tx` nutzt `BEGIN IMMEDIATE` (`_txlock=immediate`). Damit laufen `keepAnAdmin` und DELETE in derselben serialisierten Schreibtransaktion. Bei Leave fängt der Trigger ab, was sich zwischen Guard und Transaktion geändert hat. Die Tests `TestTwoAdminsLeaveAtOnce`, `TestTwoAdminsUnassignAtOnce` und die SQL-Wettlauftests in `store/admin_test.go` sind grün.
- **Leave-Guard** (`core/cmd/vos-core/leave.go`): Die Rechteprüfung (`MayRemove`/`MayAssign` → 403) läuft weiterhin vor der Admin-Regel. Erst danach prüft der Guard für alle Handelnden, also auch für System und das eigene Konto, und gibt 409 zurück. Damit erfährt nur, wer berechtigt ist, dass das Konto Admin ist. `CancelLeave` (`leaving=false`) wird nicht blockiert. Ein Mitglied ohne Konto kommt unverändert durch.
- **Keine Aussperrung:** Bei der DSGVO-Löschung des einzigen Admins wird die Löschung nur aufgeschoben. Der Ausweg „zuerst einem anderen Konto Admin geben“ steht in `docs/rollen.md` (Abschnitt „Immer ein Admin“) und in `docs/mitglieder.md`. Für Altbestände führt `vos-core recover` weiter. `recover.go` hängt nicht an den neuen Triggern, und `TestWarnNoEffectiveAdmin` deckt recover + CancelLeave ab. Der Kern startet trotz fehlender wirksamer Administration.
- **Logs/Fehler:** Die Start-Warnung in `main.go` nennt keine Konto-ID und keinen Namen. Der Test prüft, dass sie genau einmal kommt. 409 `last_admin` verrät keine Interna. Rohe Datenbankfehler gehen nicht an den Client, denn der Rückfall bildet die Meldung auf `ErrLastAdmin` ab, sonst kommt `internal`. Die Notices-API ist unverändert hinter `core.accounts.read`.
- **Sonstiges:** keine neuen Rechte, Abhängigkeiten, Daten oder Löschfristen. Module sind nicht betroffen. `storetest.ExecWithoutTrigger` gibt es nur in Testcode. Die betroffenen Go-Pakete (store, roles, members, auth, vos-core) sind bei `go test` grün.

Urteil: OK
