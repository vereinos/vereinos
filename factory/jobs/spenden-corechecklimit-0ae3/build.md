# Build: spenden-corechecklimit-0ae3

## Runde 1
Status: FERTIG
Commits: cb3298a7 spenden: short core limits, one shared register fetch
Geändert:
- `modules/spenden/internal/coredir/coredir.go`: `CoreTimeout` (3 s), `RegisterTimeout` (10 s), `FailRetryAfter` (3 s), `Config.Timeout` (0 → `CoreTimeout`). `get` begrenzt jede Anfrage. Der gemeinsame Abruf `refreshRegister` läuft als Goroutine mit `context.WithoutCancel` + `RegisterTimeout`, schließt einen `done`-Kanal und arbeitet nicht unter `mu`. Die vier Lesemethoden warten über `awaitLocked` (select auf `done`/ctx) und lesen den Zustand danach einmal. Dazu kommen die Pause ab Ende, die Frische ab Beginn (`fetched`/`ok` = Start), der Zähler `epoch` für `ForgetMember` und `recover` mit `%T` + `debug.Stack()`. Paket- und Konstantenkommentare nennen die Limits.
- `modules/spenden/internal/coredir/addresses.go`: Zeitlimit `Config.Timeout` je Batch. Nach dem ersten Fehler wird wie bisher abgebrochen.
- `modules/spenden/internal/api/{server,donors,mine,imports,handlers,receipts}.go`: `coreCheckLimit` entfällt, ctx geht direkt weiter.
- `modules/spenden/internal/fakecore/fakecore.go`: `HoldRegister()`, `HoldRoles()` (gemeinsamer Helfer `hold` wie `HoldClub`) und der Zähler `RoleCalls()`.
- `modules/spenden/internal/coredir/coredir_test.go`: Die Uhr ist jetzt eine gesperrte `clubClock`, weil die Abruf-Goroutine sie liest. Bestehende Tests rücken nach einem Fehlschlag um `FailRetryAfter` vor. Neue Tests: `TestLimits`, `TestRegisterCoreHangs` (AK 1), `TestRegisterShared` und `TestRegisterManyGiveUp` (AK 2), `TestRegisterFailClosed` (AK 3, auch 401), `TestRegisterFreshFromStart`, `TestRegisterPanic` (AK 4), `TestForgetDuringFetch` (AK 5), `TestRoleKnownAddressesHang` (AK 6).
- `modules/spenden/internal/api/coretimeout_test.go`: neu, `TestCoreHangs` (AK 7, tabellengetrieben).
- `modules/spenden/internal/api/mine_test.go`: `TestMineStale` an die Pause angepasst (innerhalb `FailRetryAfter` 503, danach 200).
- `modules/spenden/README.md`: Absatz unter „Meine Spenden“ zu Limit 3 s/10 s, Pause 3 s, gemeinsamem Abruf, Frische ab Beginn und Erase während eines Abrufs.
- `modules/spenden/module.json`: 2026.11.15 → 2026.11.16.
- `docs/datenschutz/spenden.md`: unverändert, die Aussagen dort (30 s/15 min) gelten weiter.

Prüfungen (Verzeichnis `/home/[geschwärzt]/vereinos/.worktrees/spenden-corechecklimit-0ae3`, Stand Commit cb3298a7):
- `./scripts/check` – grün: „✓ all checks passed“, Node-Tests „# tests 78 / # pass 78 / # fail 0 / # skipped 0“. Vorher im Worktree `cd web && pnpm install --frozen-lockfile` ausgeführt, damit auch die Oberfläche geprüft wird.
- `./scripts/browsercheck --module spenden` – grün (Exit 0), 44/44, Bericht `.cache/browsercheck/20261129T075151Z`.
- Zusätzlich: `./scripts/go-run go test -count=5 ./modules/spenden/internal/coredir/ ./modules/spenden/internal/api/ ./modules/spenden/internal/receiptmail/` grün. `docker run … golang:1 go test -race -count=2 ./modules/spenden/internal/coredir/ ./modules/spenden/internal/api/` grün.
- `grep -rn coreCheckLimit modules/spenden`: leer.

Review-Punkte: keine (Runde 1).

Hinweise für Reviewer:
- **MemberKnown überbrückt keinen Ausfall.** Die Spec sagt „Members/MemberKnown antworten wie bisher aus dem Cache, sofern failed() es erlaubt“. Tatsächlich hat `MemberKnown` bisher bei einem Fehlschlag immer einen Fehler geliefert und nie aus einem alten Cache geantwortet. Das widerspricht dem alten Paketkommentar, entspricht aber dem bisherigen Verhalten. Ich habe dieses Verhalten behalten, weil es fail-closed ist (Mitgliedsprüfung bei `POST /api/donors` usw.), und den Paketkommentar richtiggestellt. Während der Pause liefert `MemberKnown` sofort `ErrUnavailable`. Mit frischem Cache bleibt die Nachfrage nach einem fehlenden Pseudonym bei `RetryAfter`.
- `Members` antwortet auch dann aus dem alten Cache (< `StaleFor`), wenn der eigene ctx des Aufrufers vor dem Ende des Abrufs abläuft. Das war bisher genauso: Ein ctx-Timeout galt als Transportfehler, also als Ausfall.
- Ein Abruf, der durch `ForgetMember` verworfen wird, setzt keine Pause. Der nächste Aufruf fragt sofort neu (AK 5).
- Der Lösch-Timer (`drop`) läuft weiter `StaleFor` ab Ende des Abrufs. Die Prüfung `bridgeLocked` rechnet dagegen ab Beginn (`ok`).
- In `TestRoleKnownAddressesHang` liest der hängende Adress-Server zuerst den Body. Sonst merkt der httptest-Server den Abbruch des Clients nicht, und `Close` blockiert.
