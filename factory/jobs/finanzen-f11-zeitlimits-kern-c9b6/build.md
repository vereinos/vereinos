## Runde 1
Status: FERTIG
Commits: 39c091e6 finanzen: bound core requests for roles and departments to 3 s
Geändert:
- `modules/finanzen/internal/coredir/coredir.go` – `CoreTimeout` (3 s), `Config.Timeout` (0 → `CoreTimeout`); `RolesOf` mit einem gemeinsamen, vom Aufrufer gelösten Abruf (`refreshHolders`); `get` begrenzt `Roles`/`RoleKnown`/`Departments`(/`DepartmentIDs`) mit dem Limit; Paket- und Funktionskommentare nennen Limit und Frische-Grenze.
- `modules/finanzen/internal/coredir/club.go` – `fetching = false` per `defer`, Pause und Warnzeitpunkt ab Ende des Abrufs; `checked` bleibt der Beginn.
- `modules/finanzen/internal/api/{server,scope,handlers,categories}.go` – `coreCheckLimit` entfällt, `r.Context()`/ctx wird direkt weitergegeben; Kommentar am `Directory`-Interface nennt, wo das Limit liegt.
- `modules/finanzen/internal/fakecore/fakecore.go` – `HoldRoles()`, `HoldDepartments()` (gemeinsamer Helfer `hold` mit `HoldClub`); der Rollen-Handler hält `mu` nicht mehr während des Wartens.
- Tests: `coredir/coredir_test.go`, `coredir/club_test.go`, `api/subcash_test.go`.
- `modules/finanzen/module.json`, `README.md`, `docs/finanzen-verfahren.md` – Version 2026.11.35, Obergrenzen (3 s, `/api/me` 2 s + 3 s, „Später“: Name und Rollen gleichzeitig), Frische-Grenze ab Beginn des Abrufs, Änderungsverzeichnis.

Prüfungen:
- `./scripts/check` – grün (`# skipped 0`, nach `pnpm install --frozen-lockfile --offline`).
- `./scripts/browsercheck --module finanzen` – grün, 72/72, Exit 0 (u. a. `finanzen/teilkasse`, `finanzen/teilkasse-lesen`).
- `-race`: Im Standard-Image `golang:1-alpine` (über `./scripts/go-run`) geht es nicht („-race requires cgo“). Mit dem lokal vorhandenen Image `golang:1` (Debian, gcc) und `CGO_ENABLED=1` geht es: `go test -race -count=3 ./modules/finanzen/internal/coredir/` und `go test -race ./modules/finanzen/internal/api/` – beide grün, keine Datenrennen gemeldet.

Review-Punkte: – (Runde 1)

### Zustandsmaschine von RolesOf (für die Reviewer)
Zustand unter `c.mu`: `holders`/`etag`/`checked` (Beginn des Abrufs, der den Stand geholt oder per 304 bestätigt hat), `failed` (Ende des letzten gescheiterten Abrufs), `fetching` (Kanal `done` des laufenden Abrufs oder nil).
1. Unter `mu`: Ist der Stand frisch (`now − checked < MaxAge`, Uhr nicht rückwärts), Antwort daraus, ohne Abruf.
2. Sonst, liegt `failed` weniger als `RetryAfter` zurück: sofort `ErrUnavailable`.
3. Sonst: Läuft kein Abruf, legt der Aufrufer `done` an, setzt `fetching` und startet `refreshHolders` in einer Goroutine mit `context.WithoutCancel(ctx)` und Startzeit `now`. Danach wartet jeder Aufrufer (auch der Starter) per `select` auf `done` oder sein eigenes ctx. Gibt er auf, kommt `ErrUnavailable` (mit `ctx.Err()`), und der Abruf läuft weiter.
4. Nach `done` liest der Aufrufer den Zustand einmal unter `mu`: Ist er frisch, kommen die Rollen, sonst `ErrUnavailable`. Es gibt keine Schleife und keinen eigenen Abruf.
5. `refreshHolders` fragt höchstens `Config.Timeout` (`context.WithTimeout`). In einem `defer`, der in jedem Pfad läuft (auch bei Panik), setzt es unter `mu` bei Erfolg `holders`/`etag`, `checked = start` und `failed = 0`. Bei Fehler, Zeitüberschreitung, Panik oder 304 ohne Stand setzt es `holders = nil`, `etag = ""` und `failed = Now()`, also ab dem Ende. Danach setzt es `fetching = nil` und schließt `done`. Die Goroutine lebt also höchstens etwa `Timeout`.

Panik: `recover` im `defer` von `refreshHolders`. Begründung: Bisher lief der Abruf in der Handler-Goroutine, deren Panik `net/http` auffängt. In der eigenen Goroutine würde sie das ganze Modul beenden. Die Panik zählt als Fehler des Kerns (fail-closed, Pause `RetryAfter`). Das Log nennt nur „coredir: the role fetch panicked“, ohne den Wert, weil er Daten der Antwort enthalten könnte. `ClubName` hat kein `recover`: Dort läuft der Abruf weiter in der Handler-Goroutine, und `defer` setzt `fetching` zurück.

Frische (Spec-Frage b): Innerhalb der Frist wird nicht gefragt, also kann dort auch kein Abruf hängen. Ein Stand innerhalb der Frist wird ohne Abruf verwendet. Ab `checked + MaxAge` gilt er nie mehr, auch nicht während ein Abruf hängt.

### Testliste a–h
- (a) Hängender Kern beim ersten Abruf → `ErrUnavailable` nach ≤ Limit, keine Rechte: `coredir.TestRolesOfCoreHangs/first_fetch`, `coredir.TestRolesOfPauseFromEnd` (Dauer ≈ Limit, Pause ab Ende bei vorrückender Testuhr, kein Abruf innerhalb `RetryAfter`), `coredir.TestCoreTimeout` (`CoreTimeout == 3s`, 0 → Vorgabe).
- (b) Gültiger Stand innerhalb der Frist bei hängendem Kern → alter Stand ohne Abruf: `TestRolesOfCoreHangs/fresh_holders`, `…/just_before_MaxAge` (je 20 gleichzeitige Aufrufe, 0 Abrufe).
- (c) Frist abgelaufen während der Kern hängt → fail-closed, nie der alte Stand: `TestRolesOfCoreHangs/at_MaxAge`, `…/past_MaxAge`, `…/long_past_MaxAge` (20 gleichzeitige Aufrufe, alle `ErrUnavailable` mit `nil`-Rollen, genau 1 Abruf, danach keiner innerhalb `RetryAfter`).
- (d) Rolle im Kern entzogen → wirkt spätestens nach MaxAge + Limit: `coredir.TestRolesOfRevoked/core_answers`, `…/core_hangs` (eingespeiste Uhr; der Abruf dauert fast `CoreTimeout`, bei `t0 + MaxAge − 1 ms` noch der Stand, bei `t0 + MaxAge` entzogen bzw. `ErrUnavailable`; geprüft wird Wirkung ≤ Entzug + MaxAge + CoreTimeout).
- (e) N gleichzeitige Anfragen → genau ein Abruf, alle dasselbe Ergebnis: `coredir.TestRolesOfShared/core_answers` (20 Aufrufe, `release`, RoleCalls 1), `…/core_hangs_past_the_limit` (alle `ErrUnavailable` in ≤ Limit + 1 s, RoleCalls 1).
- (f) Abgebrochenes ctx bricht den Abruf nicht ab, kein serielles Nachholen: `coredir.TestRolesOfCallerGivesUp` (Starter bricht ab und kehrt sofort zurück, Abruf läuft weiter, der zweite Aufrufer bekommt dessen Ergebnis, RoleCalls 1 auch danach); `coredir.TestRolesOfManyGiveUp` (200 abgebrochene Aufrufer: 1 Abruf, höchstens 10 zusätzliche Goroutinen, Abruf endet mit dem Limit, danach Goroutinen wieder auf dem Ausgangsstand ± 2); `coredir.TestRolesOfPanic` (Panik des Transports → `ErrUnavailable`, Abruf freigegeben, Log ohne Wert).
- (g) Volles Recht löst keinen Rollenabruf aus: `api.TestSubCashCoreHangs/club,_filtered_route`, `…/read_and_sub_cash_box,_filtered_route` (Lesen vereinsweit plus Teilkasse), `…/club,_me` – je 200 in < 500 ms, RoleCalls unverändert.
- (h) API: `api.TestSubCashCoreHangs/sub_cash_box,_filtered_route` (`GET /api/accounts` 503 `core_unavailable` in ≤ Limit + 1 s), `…/sub_cash_box,_within_RetryAfter` (sofort 503, kein Abruf), `…/sub_cash_box,_me` und `…/sub_cash_box,_me_within_RetryAfter` (`GET /api/me` 200 ohne `sub_cash`), `…/roles` und `…/departments` (503 `core_unavailable` in ≤ Limit + 1 s, AK 5).
- Weiter: `coredir.TestDirectoryTimeout` (Roles, RoleKnown, Departments, DepartmentIDs bei hängendem Kern `ErrUnavailable` mit `DeadlineExceeded` nach ≈ Limit, AK 5); `coredir.TestClubNamePauseFromEnd` (AK 7, echte 2 s wegen `ClubTimeout`); `coredir.TestClubNameFetchingReset` (gut, Fehler, Abbruch, Panik → `fetching` zurückgesetzt).

Hinweise für Reviewer:
- Absichtlich geänderter Test: Das alte `TestRolesOfHanging` erwartete, dass ein aufgebender Starter den Abruf abbricht und ein Wartender danach selbst neu abruft (serielles Nachholen). Das ist genau das Verhalten, das die Spec abschafft. Ersetzt wurde es durch `TestRolesOfCallerGivesUp`, `TestRolesOfCoreHangs` und `TestRolesOfManyGiveUp`. Alle übrigen bestehenden Tests (`TestRolesOf`, `TestPartialTable`, `TestSubCash*`, `TestMe`, Club-Tests) sind unverändert und grün.
- Im Normalfall ändert sich nichts: Je Anfrage gibt es höchstens einen Abruf wie bisher. Innerhalb der Frist wird nicht gefragt. Es gibt kein neues Logging außer der Panik-Zeile. Die Warnung „core unavailable“ der API bleibt je Anfrage wie bisher.
- Ein Wartender, dessen Abruf erfolgreich war, aber laut Testuhr erst nach `checked + MaxAge` endete, bekommt `ErrUnavailable` (konservativ, im Betrieb wegen Limit 3 s ≪ 60 s nicht erreichbar).
- `ClubName` behält `ClubTimeout` (2 s) und ist nicht über `Config.Timeout` einstellbar, wie in der Spec. Deshalb dauert der AK-7-Test echte 2 s.
- `coreCheckLimit` steht noch in `modules/spenden` (nicht im Umfang, „Später“ der Spec).
- Version 2026.11.35 (F4c-v nimmt 2026.11.34). Der Orchestrator gleicht beim Merge ab.

## Merge mit main
Status: FERTIG
Commits: da9c2c1c Merge branch 'main' into factory/finanzen-f11-zeitlimits-kern-c9b6
Konflikte: `modules/finanzen/module.json` – Version 2026.11.35 behalten; `modules/finanzen/README.md` – Stand-Zeile mit Version 2026.11.35, F11 zuerst, danach F4c-v (2026.11.34 von main), dann die übrigen Einträge. `docs/finanzen-verfahren.md` automatisch gemergt: 2026.11.34 (F4c-v) steht vor 2026.11.35 (F11).
Miterledigt: `coredir_test.go` `TestRolesOfManyGiveUp` wartet mit `waitRoleCalls(t, core, 1)` auf den gemeinsamen Abruf, bevor es genau einen Kernaufruf erwartet (im Merge-Commit). Der doppelte Satz „Eine im Kern gelöschte Rolle wirkt nicht.“ im Abschnitt Teilkassen steht im aktuellen Stand nur noch einmal – nichts zu entfernen.
Prüfungen: ./scripts/check – grün (`# skipped 0`, „✓ all checks passed“)
