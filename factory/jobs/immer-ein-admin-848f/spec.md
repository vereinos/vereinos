# Immer mindestens ein wirksamer Admin

## Ziel
Heute kann der letzte Admin seinen Austritt eintragen (oder ihn eingetragen bekommen). Der Leave-Guard lässt das bewusst zu, der tägliche Lauf überspringt die Sperre (`account.lock_skipped`) und zeigt nur den Hinweis `last_admin_left`. Außerdem zählen die Rollen-Trigger jedes Konto, das `admin` hält, also auch eines, dessen Mitglied austritt. Damit kann ein Verein ohne handlungsfähige Verwaltung dastehen. Danach lehnt der Server jeden Weg in diesen Zustand ab, und zwar zentral in der Datenbank, sodass auch zwei gleichzeitige Austritte nicht beide durchgehen. Bestehende Installationen, die schon in diesem Zustand sind, bekommen beim Start eine deutliche Warnung mit Ausweg.

## Umfang
**Begriff (Annahme, verbindlich für alle Prüfungen):** Ein wirksamer Admin ist eine Zeile in `accounts` mit `disabled_at IS NULL` und `member_erased_at IS NULL`, mit einer Zuweisung `role_assignments(role_id='admin')`, und entweder ohne `member_id` oder mit einem Mitglied, bei dem `left_on IS NULL` ist (jedes Datum zählt, auch ein künftiges). Ein Konto ohne Mitglied, etwa das Einrichtungskonto, zählt also mit.

1. **Migration `core/internal/store/migrations/0036_effective_admin.sql`**
   - View `effective_admins(account_id)` nach obiger Definition. Das ist die einzige Stelle, an der der Begriff in SQL steht.
   - Trigger `role_assignments_keep_effective_admin` (BEFORE DELETE ON role_assignments). Er bricht ab, wenn `OLD.role_id='admin'`, `OLD.principal_id` in der View steht und kein anderer Eintrag in der View existiert. Die Meldung ist fest: `'the last effective administrator cannot be removed'`.
   - Trigger `members_leave_keeps_admin` (BEFORE UPDATE OF left_on ON members). Er feuert, wenn `OLD.left_on IS NULL AND NEW.left_on IS NOT NULL`, das Konto des Mitglieds in der View steht und kein anderes Konto dort steht. Gleiche Meldung.
   - Sperren, Konto löschen, DSGVO-Löschung (`EraseNow`/`WithdrawMemberAccount`) und `DeleteAccountAs` entziehen schon heute zuerst alle Rollen (`RemovePrincipal`, Trigger `accounts_no_delete_with_roles`). Dafür reicht der neue Rollen-Trigger, ein Trigger auf `accounts` ist nicht nötig.
   - Die bestehenden Trigger 0004, 0007 und 0026 bleiben unverändert, denn Migrationen kommen nur dazu.
   - Die Trigger laufen in der schreibenden Transaktion. SQLite serialisiert Schreibvorgänge, damit ist der Wettlauf ausgeschlossen.
2. **`core/internal/roles`**: `keepAnAdmin` prüft zusätzlich gegen die View. So antworten `UnassignAs`, `RemovePrincipal` und `MayRemove` mit `ErrLastAdmin`, bevor ein Trigger mit einem rohen Datenbankfehler abbricht. Das deckt auch den Fall „B entzieht sich `admin`, während A (austretend) die Rolle noch hält“ ab.
3. **`core/internal/members`**: `Leave` gibt `ErrLastAdmin` zurück (HTTP 409 `last_admin`, die Zuordnung in `http.go` gibt es schon).
   - Vorprüfung im Leave-Guard: In `core/cmd/vos-core/leave.go` fällt die Ausnahme `!errors.Is(err, roles.ErrLastAdmin)` weg. Stattdessen prüft der Guard für alle Handelnden, auch für das Konto selbst und für das System, ob das Konto in der View steht und das einzige ist. Dann gibt er `members.ErrLastAdmin` zurück.
   - Rückfall in der Transaktion: Wirft die Datenbank die feste Trigger-Meldung, wird daraus `ErrLastAdmin`. Dafür gibt es einen kleinen Helfer in `store`, der die Meldung prüft.
   - `CancelLeave` bleibt erlaubt, denn es kann nur Admins hinzufügen.
4. **Weitere Wege, die ohne Änderung abgedeckt sind:** Mitgliederimport und Wiederherstellung (laufen über das UPDATE oder den Trigger) und Einladungen (erzeugen nur neue Konten). Selbst-Sperren und Selbst-Löschen sind schon mit `ErrSelf` verboten. Das prüft der Builder kurz und bestätigt es mit je einem Test.
5. **Start-Warnung (`core/cmd/vos-core/main.go`)**: Nach den Migrationen wird `SELECT COUNT(*) FROM effective_admins` gezählt, falls mindestens ein Konto existiert. Bei 0 schreibt `slog.Warn` eine Meldung ohne Konto-ID und ohne Namen, mit dem Text: „no effective administrator; run `vos-core recover`, then cancel the leaving date or give admin to another account“. Der Kern startet trotzdem, denn Stabilität geht vor.
6. **Hinweis in der Oberfläche:** `auth.Notices` meldet `last_admin_left` künftig genau dann, wenn die View leer ist, aber ein aktives Konto `admin` hält. Damit ist auch ein künftiges Austrittsdatum erfasst. Die bestehenden Gründe `member_left`/`member_erased` bleiben.
7. **Oberfläche `web/app/src/pages/member-edit.tsx`**: Der Austritts-Dialog zeigt bei 409 `last_admin` den neuen Text `members.leave.lastAdmin` (Quelle de und en, die übrigen Sprachen auf en). Vorschlag für de: „Austritt nicht möglich: Das Konto dieser Person ist das letzte mit Administration. Gib die Administration zuerst einem anderen Konto.“
8. **Doku**: In `docs/rollen.md` kommt ein Abschnitt „Immer ein Admin“ dazu: Begriff, abgelehnte Wege, Ausweg für Altbestände (`vos-core recover`, danach Austritt zurücknehmen oder `admin` vergeben). `docs/cli.md` verweist darauf.

## Nicht im Umfang
- Kein automatisches Reparieren von Altbeständen und keine Sperre beim Start.
- Keine Änderung an `LockLeftMembers` und am Überspringen mit `lock_skipped`. Es bleibt der Weg für Altbestände.
- Keine Ausnahme bei der DSGVO-Löschung. Sie wird wie heute mit `last_admin` abgelehnt, mit dem bestehenden Hinweis „erst einem anderen Konto die Administration geben“. Das ist rechtlich vertretbar, weil die Löschung nur aufgeschoben wird (Art. 12 Abs. 3: Frist von einem Monat).

## Akzeptanzkriterien
1. Ein einziger wirksamer Admin trägt den eigenen Austritt ein (heute, in der Vergangenheit, in der Zukunft): Die Antwort ist 409 `last_admin`, `left_on` bleibt NULL und es entsteht kein Audit-Eintrag. Dasselbe gilt, wenn ein anderes Konto mit `members.leave` den Austritt einträgt, und wenn der Austritt als System eingetragen wird.
2. Es gibt zwei wirksame Admins, A und B. Der Austritt von A klappt. Danach scheitern bei B jeweils mit `ErrLastAdmin`/409: Austritt, Sperren, Konto löschen, `admin` entziehen und DSGVO-Löschung (`EraseNow`).
3. Wettlauf, getestet auf SQL-Ebene: Zwei Transaktionen setzen `left_on` für A und für B. Genau eine gelingt, die andere bricht mit der Trigger-Meldung ab. Ein direktes `DELETE FROM role_assignments` für den letzten wirksamen Admin bricht ebenfalls ab.
4. Austritt zurücknehmen (`CancelLeave`) und Rollen an Konten ohne Austritt vergeben gehen weiter. Alle bestehenden Tests in `roles`, `auth`, `members` und `vos-core` bleiben grün, wo nötig mit angepasster Erwartung (z. B. `leave_wiring_test.go`).
5. Altbestand: Eine Datenbank, in der der einzige Admin ein Austrittsdatum hat, startet. Im Log steht genau eine Warnung „no effective administrator“ ohne personenbezogene Daten, und `GET …/accounts/notices` liefert `last_admin_left`. Nach `vos-core recover` und `CancelLeave` sind Warnung und Hinweis weg.
6. Der Austritts-Dialog zeigt bei 409 `last_admin` den Text aus i18n. Ein vitest-Test prüft das, de und en sind vorhanden.
7. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Es gibt keine neuen Rechte. Die Prüfung greift unabhängig von der handelnden Person, auch für das System und für das eigene Konto.
- Die Antwort 409 `last_admin` verrät nur dem, der den Austritt eintragen darf, dass das Konto Admin ist. Wer nicht darf, bekommt vorher schon 403 vom Leave-Guard. Die Reihenfolge bleibt: zuerst das Recht prüfen, dann die Admin-Regel.
- Log-Meldungen enthalten keine Konto-IDs, Namen oder Daten.
- Es kommen keine neuen Daten oder Löschfristen hinzu. Die View liest nur `id`, `disabled_at`, `member_erased_at` und `member_id` aus `accounts`, `left_on` aus `members` und `role_assignments`, also dieselben Spalten wie heute `roles.accountState`. Module sind nicht betroffen.

## Bedienung
Es gibt keinen Assistenten, nur eine Fehlermeldung im bestehenden Austritts-Dialog und den bestehenden Hinweis. Alle Texte laufen über i18n.

## Später
- Ablauf oder Widerruf externer Anmeldungen (`external-login remove`), wenn das letzte Admin-Konto danach nicht mehr anmelden kann. Das ist eine Frage der Erreichbarkeit, nicht des Kontozustands.
- Passkey-Verlust des letzten Admins: dafür gibt es heute schon `recover`.
- Assistent im Hinweis `last_admin_left` („Austritt zurücknehmen“ / „Admin ernennen“).
- `lock_skipped` und den Grund `member_erased` entfernen, sobald es keine Altbestände mehr gibt.
