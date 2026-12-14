# Build: DSGVO-Löschung Teil b (dsgvo-loeschung-b-5e2d)

## Runde 1
Status: FERTIG
Commits: 8e93218 erasure: erase on request, protocol, retry and replay after restore
Geändert:
- `core/internal/store/migrations/0029_erasure_replays.sql` – neue Tabelle `erasure_replays` (STRICT, PK Art+ID, `deleted_at`).
- `core/internal/store/existing.go` – `OpenReadOnly` (SQLite-URI `mode=ro`, `query_only`, keine Migration, legt nichts an) für die alte `core.db`.
- `core/internal/audit/audit.go` – `Filter.ActionPrefix` (für den Verlauf `erasure.*`, auch `erasure.retry` mit Akteur `user/…`).
- `core/internal/erasure/erasure.go` – `EnqueueTx` gibt die Löschungs-ID zurück und löscht in derselben Transaktion eine passende Zeile aus `erasure_replays`; `ModulesWithData` (exportiert über `modulesWithDataTx`).
- `core/internal/erasure/protocol.go` – `OpenErasures` (Zustand `due|failing|waiting`, höchstens die ältesten 200 + Gesamtzahl), `History`, `Retry` (60-s-Sperre, `min(next_attempt_at, now)` nur für `core` und Module mit Route, Versuche bleiben, `Kick`, Audit `erasure.retry`), `Replays`/`DropReplay`/`Enqueue`/`QueueReplaysTx` (Audit `erasure.replay_queued`).
- `core/internal/erasure/http.go` – `GET /api/v1/erasures`, `POST /api/v1/erasures/retry`, Recht `core.accounts.manage`, `429 too_soon` mit `Retry-After: 60`, kein Subject in der Antwort.
- `core/internal/members/members.go` – `EraseNow`, Hooks `SetPrepareEraseNow` (vor der Transaktion), `SetBeforeEraseNow` (in der Transaktion), `SetErasePreview`, `ErasePreview`, Gründe `request`/`restore`, Fehler `ErrSelf`/`ErrLastAdmin`.
- `core/internal/members/http.go` – `GET …/{id}/erase-preview`, `POST …/{id}/erase` mit Recht `core.privacy.manage` (Recht wird vor dem Routing aus dem Pfad bestimmt), `403 reauth_required`, `409 self`, `409 last_admin`.
- `core/internal/auth/lock.go` – `WithdrawMemberAccount` (ErrSelf, MayRemove, RemovePrincipal), `DeleteMemberAccountTx` (Hook + `account.delete` in der Transaktion des Mitglieds), `DeleteAccountAs` (nur System, für den Replay); `DeleteAccount` nutzt das gemeinsame `deleteAccount`.
- `core/cmd/vos-core/erase_now.go` – Verdrahtung der Hooks (Fehlerabbildung auf `members.ErrSelf/ErrLastAdmin`), `erasePreview`, `replayErasures` (Konten zuerst, Akteur `system/erasure`, Grund `restore`, letztes Admin-Konto bleibt mit Log ohne ID).
- `core/cmd/vos-core/main.go` – Hooks setzen, Protokoll-API einhängen, `replayErasures` vor dem ersten Lauf des Workers.
- `core/cmd/vos-core/erasure_wiring.go` – Schreibtisch-Hinweis `core.erasure` verlinkt `ErasuresPath` (`/verwaltung/loeschungen`).
- `core/cmd/vos-core/backup.go` – `queueReplays` nach dem Restore-Eintrag: alte `before-restore-…/core.db` nur lesend, `member.erase` und `account.delete` (Ziel `principal`!) mit `at > created_at`, Ausgabe der Zahl, Text „Next steps“ angepasst; fehlt die alte DB, wie bisher.
- `core/cmd/vos/{members,main,client}.go` – `vos members erase <id> --yes` (ohne `--yes` Exit 2 ohne Aufruf, TOTP-Abfrage über `withReauth`), Hilfe, Meldung für `409 self`.
- `web/app/src/lib/erasures.ts`, `components/member-erase-section.tsx`, `pages/admin-erasures.tsx`, `pages/member-edit.tsx`, `pages/members.tsx` (Meldung `erased`), `components/destinations.ts` (Kachel), `app.tsx` (Route), `locales/de.json`/`en.json` (nur ergänzt: `nav.erasures`, `admin.home.erasures`, `members.notice.erased`, `members.erase.*`, `erasures.*`).
- Tests: `erasure/protocol_test.go`, `members/erase_now_test.go`, `members/http_test.go` (Rechte je Route), `auth/erase_member_test.go`, `store/existing_test.go`, `audit/audit_test.go`, `vos-core/erase_now_wiring_test.go`, `vos-core/backup_test.go` (AK 8), `vos/main_test.go` (AK 5), `member-erase-section.test.tsx`, `admin-erasures.test.tsx`, `admin-area.test.tsx` (eine Kachel mehr).
- Doku: `docs/datenschutz/loeschung.md` (Auslöser `request`/`restore`, Abschnitte Löschprotokoll und Nach einer Wiederherstellung, `erasure.retry`/`erasure.replay_queued`, `erasure_replays` im Verzeichnis, Grenzen), `docs/mitglieder.md` (Abschnitt Löschen auf Antrag, API, Fehler, Prüfprotokoll, Noch nicht enthalten), `docs/backup.md` und `docs/datenschutz/backup.md` (Restore holt nach), `docs/cli.md`.

Prüfungen: `./scripts/check` – grün. Zusätzlich `go test -race` im Image `golang:1` mit `CGO_ENABLED=1` für `core/internal/erasure`, `members`, `auth` – grün; ebenso die neuen Wiring- und Backup-Tests in `core/cmd/vos-core` mit `-race`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichungen von der Spec (bewusst):**
  - `SetBeforeEraseNow`-Hook gibt `(string, error)` zurück und `EraseNow` liefert diesen String: so kommt die Löschungs-ID für `200 {"erasure": "<id>"}` heraus, ohne dass `members` von `erasure` weiß. Dafür gibt `erasure.EnqueueTx` jetzt `(id, error)` zurück (zwei bestehende Aufrufer angepasst).
  - Zwei zusätzliche Hooks: `SetPrepareEraseNow` (Prüfung + Rollen entziehen außerhalb der Transaktion, wie `SetLeaveGuard`) und `SetErasePreview` (Konto + Module, ohne dass `members` `auth`/`erasure` importiert).
  - Die Seite steht als **Kachel** auf der Startseite der Verwaltung (`ADMIN_TILES`), nicht in der Navigationsleiste: Die hält höchstens fünf Ziele (M3-Navigationsleiste < 600 px) und ist voll.
  - `POST /retry` zählt in `parts` alle offenen Teile von `core` und Modulen mit Route, auch die schon fälligen (deren Zeit bleibt dank `min()` unverändert); Teile von Modulen ohne Route bleiben unverändert (Test).
  - `history[]` enthält zusätzlich `seq`, damit `before=<seq>` blättern kann; `open_total` sagt, ob mehr als die 200 gezeigten offen sind.
  - Der Replay-Lauf arbeitet **Konten zuerst** ab: Ein auf Antrag gelöschtes Mitglied hat in der alten DB auch `account.delete`; so wird das Konto nicht doppelt eingereiht. Das Ergebnis entspricht der Spec.
  - `DeleteAccountAs` entzieht vor dem Löschen die Rollen (ein wiederhergestelltes Konto kann aktiv mit Rollen sein); `deleteErased` allein würde am Trigger scheitern.
- **`409 last_admin` über HTTP** ist mit dem echten Rollendienst nicht erreichbar: Wer ein Admin-Konto löschen darf, ist selbst Admin, also gibt es dann zwei. Abgedeckt ist die Abbildung im Members-HTTP-Test (Hook liefert `ErrLastAdmin`) und der echte Fall im Replay (`system/erasure`, `TestReplayErasures`). Der Wiring-Tabellentest prüft reauth, fehlendes Recht, eigenes Mitglied, nicht entziehbare Rollen, unbekannt – jeweils ohne Datenänderung und ohne Audit-Eintrag.
- **AK 3** nutzt einen SQL-Trigger, der `INSERT INTO erasures` für `member` bzw. `account` abbricht (wie `member_erased_wiring_test.go`), statt eines Test-Hooks im Produktivcode. Wie bei `DeleteAccount` sind die Rollen des Kontos dann schon entzogen (Sicherheit vor Verfügbarkeit; dokumentiert).
- `account.delete` hat im Prüfprotokoll das Ziel `principal/<id>`, nicht `account/<id>`; `queueReplays` filtert deshalb auf `target_type = 'principal'`.
- Die alte `core.db` wird über eine `file:`-URI mit `mode=ro` geöffnet (modernc reicht SQLite-URI-Parameter nur bei `file:` durch). Test mit Leerzeichen und `#` im Pfad und offenem WAL.
- Restore schlägt nach dem Einspielen mit Exit 1 fehl, wenn die alte DB nicht lesbar ist (wie beim Fehler des Audit-Eintrags), mit Hinweis auf Handarbeit.
- Keine neue Abhängigkeit. `core/internal/dataexport` und `data-export-panel.tsx` nicht angefasst; Locale-Dateien nur ergänzt (der Abschnitt „Noch nicht enthalten“ in `docs/mitglieder.md` nennt die Auskunft nicht mehr, weil es sie gibt – mögliche Merge-Stelle mit dsgvo-auskunft-b).
- Keine Hilfe-Seite in `docs/hilfe/`: Die Oberfläche verlinkt keine.

## Runde 2
Status: FERTIG
Commits: 3124935 erasure: replay same-second deletions, check remembered roles
Geändert:
- `core/cmd/vos-core/backup.go` – `queueReplays` mit `at >= ?` (Löschungen aus der Sekunde des Backup-Stempels werden nachgeholt), Kommentar angepasst.
- `core/cmd/vos-core/backup_test.go` – `TestQueueReplaysSameSecond`: alte DB mit `member.erase`; Backup-Stempel in derselben Sekunde → 1 eingereiht, eine Sekunde später → 0.
- `core/internal/auth/lock.go` – `WithdrawMemberAccount` prüft bei einem Konto mit gemerkten Rollen (gesperrt) jede gemerkte Rolle mit `MayAssign` (→ `mayManage`), sonst `access.ErrForbidden` ohne Änderung; nicht für den System-Akteur (Replay), Doku-Kommentar ergänzt.
- `core/internal/auth/erase_member_test.go`, `lock_test.go` – `TestWithdrawMemberAccountLocked` (gesperrt erlaubt/verboten, nicht gesperrt ohne Prüfung, System ohne Prüfung); die Fake-Rollen merken sich die `MayAssign`-Aufrufe.
- `core/cmd/vos-core/erase_now_wiring_test.go` – echter Fall in `TestEraseMemberRefused`: gesperrtes Admin-Konto (Admin nur gemerkt), Akteur nur mit `core.privacy.manage` → `403 forbidden`, Mitglied, Konto, gemerkte Rolle und Prüfprotokoll unverändert. Ohne den Fix liefert der Test `200` (gegengeprüft).
- `core/internal/members/http.go` – Wrapper `require(right, next)` an den Routen `erase` und `erase-preview` prüft `core.privacy.manage` noch einmal selbst; Fehlerabbildung von `ServeHTTP` in `denied` ausgelagert (gleiche Antworten).
- `core/internal/members/http_test.go` – `TestAPIAsksForTheRightRight` erwartet für die beiden Routen zwei Abfragen von `PrivacyManage` (bei Ablehnung eine); `TestAPIEraseRoutesCheckTheRight` ruft die Routen am Mux vorbei an `rightFor` mit nur `members.read/write` auf → `403 forbidden`, Mitglied bleibt.
- `docs/datenschutz/loeschung.md` – Replay zählt die Sekunde der Backup-Erstellung mit (Begründung, doppeltes Einreihen harmlos).
- `docs/mitglieder.md` – gemerkte Rollen eines gesperrten Kontos beim Löschen auf Antrag; Recht wird auch in der Route geprüft.
Prüfungen: `./scripts/check` – grün. `go test -race -count=1` im Image `golang:1` mit `CGO_ENABLED=1` für `core/internal/erasure`, `members`, `auth` – grün.
Review-Punkte:
- Security 1 [mittel] `at > ?` → `at >= ?` mit Test in derselben Sekunde – behoben.
- Security 2 [niedrig] gemerkte Rollen gesperrter Konten mit `mayManage` prüfen – behoben (sicherer Weg, über `RoleManager.MayAssign`, das je Rolle `mayManage` prüft; Unit- und Wiring-Test).
- Security 3 [niedrig] `core.privacy.manage` in den Handlern selbst – behoben (Wrapper je Route, Test).
- Code 1 [niedrig] Rollen schon entzogen bei Fehlschlag – laut Orchestrator unverändert; ist in `docs/mitglieder.md` (Schritt 4) und `loeschung.md` bereits als Einschränkung festgehalten.
- Code 2/3, UI 1/2, UX 1/2 [niedrig] – ohne Änderungsbedarf laut Review, nicht übernommen.
Hinweise für Reviewer:
- `MayAssign` liefert für eine unbekannte Rolle `ErrNotFound`; gemerkte Rollen verschwinden aber per `ON DELETE CASCADE` mit der Rolle, der Fall tritt also nicht auf.
- Der System-Akteur (Replay nach Restore) überspringt die Prüfung der gemerkten Rollen, wie `mayRemove` ihn bei gehaltenen Rollen überspringt.
- `Authorize` läuft für die beiden Routen jetzt zweimal (inkl. Origin-/CSRF-Prüfung); beides ist ohne Seiteneffekt.
