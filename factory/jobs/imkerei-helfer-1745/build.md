# Build: Imkerei 1b – Helfer und Freigaben

## Runde 1
Status: FERTIG
Commits: a71b34d imkerei: share apiaries with helpers from the member directory
(vorher `git merge main --no-edit`: Fast-Forward auf d2d1a3b, Chat Teil 1, ohne Konflikte)

Geändert:
- `modules/imkerei/internal/store/migrations/0002_apiary_members.sql` (neu): Tabelle `apiary_members` wie in der Spec (UUID, FK mit Kaskade, `CHECK` auf Rolle, `status` nur `ACTIVE`, `missing_since`, `UNIQUE(apiary_id, member_sub)`, Index auf `member_sub`).
- `internal/store/access.go` (neu): `Actor{Sub, Shares}`, Rollen, `accessCTE` (eigene Stände + Freigaben mit `missing_since IS NULL`, nur wenn `Shares`), `ForbiddenError`/`ErrForbidden`, `requireRole`, `Store.Role`.
- `internal/store/apiaries.go`, `hives.go`: alle Abfragen nehmen einen Akteur statt `owner` und ermitteln die Rolle in SQL. Rechte je Rolle laut Spec (Volk anlegen/ändern/archivieren ab EDITOR, Umzug: Rolle an Quelle und Ziel, Stand ändern/löschen und endgültiges Löschen nur OWNER).
- `internal/store/members.go` (neu): Freigaben anlegen/ändern/entfernen/verlassen, `Reconcile` (setzt/löscht `missing_since`, löscht nach `MissingRetention` = 30 Tage), `Export` mit `Members` und `Memberships`, `Erase` auch für `member_sub`.
- `internal/directory` (neu): Client für `GET <VOS_CORE_URL>/api/v1/module/members` mit Basic-Auth (form-kodiert wie beim Token-Endpunkt), `If-None-Match`/`ETag`, höchstens alle 5 min, erzwungen höchstens alle 30 s, zusammengefasste parallele Abrufe (eigener Kontext, damit ein abbrechender Aufrufer die Wartenden nicht mitreißt), 5 s Zeitlimit, 4 MiB, keine Query. Fail closed nach 15 min ohne Erfolg; ein Abruf zählt nur als Erfolg, wenn auch der Abgleich gelungen ist. `Run` gleicht stündlich ab. Ein nil-`*Client` ist „nie verfügbar“.
- `internal/api/server.go`: neues Store-Interface, `Config.Directory`, neue Routen, `apiRight` für Routen mit festem Recht, `actor()` (Freigaben zählen nur bei frischem Verzeichnis).
- `internal/api/members.go` (neu): `GET/POST …/members`, `PATCH/DELETE …/members/{memberId}`, `DELETE …/members/me`, `GET /api/directory`, `ReconcileShares` (loggt nur Anzahlen).
- `internal/api/apiaries.go`, `hives.go`: echter `role`/`isShared`, Akteur statt `sess.Sub`; `fail` kennt 403 (Rolle), 409, 503 `directory_unavailable`.
- `internal/api/vos.go`: Export mit `members` (ohne `sub` Dritter) und `memberships`, Erase-Text, Records `apiary_members` und `directory` (memory), Empfänger von `apiaries`/`hives` „Halter und freigegebene Helfer“.
- `cmd/imkerei/main.go`: Verzeichnis-Client nur bei eingerichteter Anmeldung, `go Directory.Run(ctx)`.
- `module.json`: `permissions: ["core.members.read"]`, Version unverändert.
- `README.md`: Abschnitte Freigaben, Rollen, Verzeichnis, Datenarten, API- und Pflicht-Endpunkt-Tabellen.
- Tests: `internal/directory/directory_test.go` (neu), `internal/store/members_test.go` (neu), `internal/api/sharing_test.go` (neu), `env_test.go` (Fake-Kern mit Verzeichnis), `log_test.go` (erweitert), `vos_test.go`, `store_test.go`, Golden-Dateien `member-add`, `member-list`, `apiary-list-shared`, `directory`, `vos-export-helper`, `vos-export` (neue leere Felder).

Prüfungen:
- `./scripts/check` – grün (web übersprungen, kein pnpm).
- `go test -race -count=1 ./modules/imkerei/...` in `golang:1` (CGO_ENABLED=1, Wegwerf-Container) – grün.
- `GOOS=windows go build ./...` in `golang:1-alpine` – grün.

Akzeptanzkriterien → Tests:
1. `./scripts/check`; `TestImports` unverändert grün (directory nutzt nur die Standardbibliothek).
2. `directory_test.go`: `TestFetchAndCache` (Basic-Auth, `If-None-Match`, 304 behält Liste, kein Abruf innerhalb 5 min), `TestParallelFetchIsOne` (10 → 1), `TestFailClosed` (Kern weg durch geschlossene Verbindung, 403, 500, 403 von Anfang an, nil-Client, Abgleich scheitert), `TestFindForcesFetch` (30 s), `TestBadAnswers` (> 4 MiB u. a.).
3. `TestRoleMatrix`: 13 Endpunkte × OWNER/EDITOR/VIEWER/Fremder, Fremder immer 404.
4. `TestIDOR`.
5. `TestShareNeedsCoreRight`.
6. `TestVanishing` (sofort 404, fehlt in Liste und Verzeichnis, Zeile mit `missingSince`, Rückkehr, Löschung nach 30 Tagen über den Hintergrund-Abgleich ohne Anfrage); dazu `TestReconcile` im Store.
7. `TestAddMember`.
8. `TestGoldenSharing` + aktualisierte `vos-export.json`.
9. `TestVosSharing`; `TestExportEraseShares` im Store.
10. `TestNoNamesInDatabase` (LIKE über alle TEXT-Spalten aller Tabellen), `TestMigration0002` (1a-DB mit Daten, Zeilen vorher/nachher identisch).
11. `TestLogsHoldNoPersonalData` erweitert (Freigaben, Verzeichnisabruf inkl. 403, Abgleich; prüft `sub`, Namen, Mitglieds-ID, Secret, Basic-Header); `directory.TestLogs`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung 1:** `DELETE …/members/me` verlangt nur `imkerei.staende.lesen` (nicht „schreiben“), weil Verlassen nur Zugriff wegnimmt; Origin-Prüfung (CSRF) gilt weiter. Ohne jedes Recht: 403.
- **Abweichung 2:** `memberships` im Export enthält zusätzlich `missingSince` (sonst wäre die gespeicherte Spalte über das Subject nicht vollständig beauskunftet, Art. 15). In `members` des Halters steht es nicht (Daten Dritter).
- **Abweichung 3:** 403-Texte: VIEWER „You have view-only access to this apiary“ (wie Spec/Stockkarte), EDITOR bei Halter-Aktionen „Only the owner of this apiary can do this“ (der View-only-Text wäre für Editoren falsch). 409: „You own this apiary“ bzw. „User is already a member of this apiary“.
- Reihenfolge `POST …/members`: Body-Validierung (400) → Rolle (404/403) → sich selbst (409) → Verzeichnis (503/400) → doppelt (409). So erfährt nur der Halter, ob ein `sub` im Verzeichnis steht.
- Bei veraltetem Verzeichnis darf der Halter Freigaben weiter ansehen, ändern und entfernen (nur `missing_since IS NULL`), `userName` ist dann ggf. `null`; Hinzufügen und `GET /api/directory` antworten 503. Freigaben mit `missing_since` sind für den Halter unsichtbar (404 bei PATCH/DELETE) und verschwinden nach 30 Tagen.
- Verlassen funktioniert unabhängig davon, ob Freigaben gerade zählen (nimmt nur Zugriff weg).
- Neue Abfragen nutzen benannte Parameter (`:sub`, `:shares`, …) von modernc; `accessCTE` schließt Freigaben am eigenen Stand aus.
- Kein Kern-Code, nichts an `modules/chat` oder am Supervisor geändert.

Status: OK

## Runde 2
Status: FERTIG
Commits: 2a68847 imkerei: keep hives with their owner, expire the directory
(vorher `git merge main --no-edit`: Merge-Commit ac45008 mit SQLite-Backup aus main, ohne Konflikte)

Geändert:
- `internal/store/hives.go`: `UpdateHive` verlangt beim Umzug nach der Rolle am Ziel zusätzlich dasselbe `owner_sub` an Quelle und Ziel (`sameOwner`, in derselben Transaktion), sonst `ErrOtherOwner` (wraps `ErrForbidden`).
- `internal/api/apiaries.go`: `fail` antwortet auf `ErrOtherOwner` mit `403` „A hive can only move between apiaries of the same owner“ (vor dem allgemeinen Rollen-403).
- `internal/directory/directory.go`: `current()` verwirft Snapshot, ETag und `lastSuccess`, sobald der letzte Erfolg älter als `MaxAge` ist, und gibt dann `nil` zurück; `401`/`403` vom Kern verwerfen sofort (Freigaben zählen ab da nicht). `Run` prüft jede Minute (`ExpireEvery`) ohne Abruf, damit die Namen auch ohne Anfragen gehen.
- `internal/api/vos.go`, `README.md`: Frist der Datenart `directory` (spätestens 16 min nach dem letzten Erfolg, bei 401/403 sofort), Fail-closed-Text, Rollen-Tabelle und Begründung zum Umzug.
- Tests: `TestMoveHive` (neu), `TestCoreRefusesDirectory` (neu), `TestFailClosedAPI` (jetzt mit 500 für den 15-Minuten-Pfad, prüft `userName = null`), `directory.TestFailClosed` (Snapshot/ETag weg nach MaxAge, kein `If-None-Match` danach, Unterfälle 401/403 sofort, „expires without requests“).

Prüfungen:
- `./scripts/check` – grün (web übersprungen, kein pnpm).
- `go test -race -count=1 ./modules/imkerei/...` in `golang:1` (CGO_ENABLED=1, `--rm`) – grün.

Review-Punkte:
- Security 1 [hoch] Umzug zu anderem Halter – behoben. `TestMoveHive`: EDITOR zieht Annas Volk in seinen eigenen Stand → 403, Volk bleibt in A; EDITOR bei zwei Haltern zieht zwischen ihnen → 403; EDITOR zieht sein eigenes Volk in Annas Stand → 403; Anna (OWNER der Quelle) zieht in Dieters Stand, wo sie EDITOR ist → 403; Anna zwischen eigenen Ständen → 200; EDITOR zwischen zwei Ständen Annas → 200. Danach `DELETE …/permanent` durch Bernd → 403, Dieters Stand ohne Völker. Fehlender Zugriff aufs Ziel bleibt 404, VIEWER am Ziel 403 (`TestIDOR` unverändert grün). Andere Pfade geprüft: Nur `UpdateHive` ändert `apiary_id` (PATCH und Archivieren laufen darüber, Archivieren ändert nur den Status); `CreateHive` legt neu im Ziel an (EDITOR darf das, nichts wechselt den Halter); `apiary_members` ändert `apiary_id` nie; Stände wechseln `owner_sub` nicht.
- Security 2 [niedrig] Snapshot nach MaxAge / bei 401/403 – behoben, siehe oben; `userName` ist dann `null` (`TestFailClosedAPI`, `TestCoreRefusesDirectory`).
- Code 1 [niedrig] `userName` bei abgelaufenem Snapshot – durch Security 2 erledigt; README beschreibt jetzt das tatsächliche Verhalten (`null`).

Hinweise für Reviewer:
- Verhaltensänderung: `403` vom Kern beendet Freigaben jetzt sofort statt nach 15 Minuten (Spec: „Bei 403 vom Kern ebenso“). 500 und Verbindungsabbruch behalten den Stand bis `MaxAge`.
- Reihenfolge beim Umzug: Rolle an Quelle (404/403) → Rolle am Ziel (404/403) → gleicher Halter (403). Ein Fremder erfährt so nichts über fremde Stände.
- Auch der OWNER der Quelle darf nicht zu einem anderen Halter umziehen (strenger als „nur OWNER darf“-Variante; der Auftrag verlangte „nur zwischen Ständen mit demselben owner_sub“).

Status: OK
