# Security-Review Runde 1

Geprüft: Worktree `/home/[geschwärzt]/vereinos/.worktrees/spenden-corechecklimit-0ae3`, Commit cb3298a7, `git diff main...HEAD` (14 Dateien, spenden).

Befehle (im Worktree):
- `git diff main...HEAD --stat` / `git diff main...HEAD -- modules/spenden/...`
- `docker run --rm -v "$PWD":/src -w /src -e CGO_ENABLED=1 -e GOFLAGS=-buildvcs=false -v vos-gomod:/go/pkg/mod golang:1 go test -race -count=3 ./modules/spenden/internal/coredir/ ./modules/spenden/internal/api/ ./modules/spenden/internal/receiptmail/` → alle `ok` (coredir 25,7 s, api 184,1 s, receiptmail 44,1 s), keine Race-Meldung
- `grep -rn coreCheckLimit modules/spenden` → leer; `module.json` Version 2026.11.16

## Befunde
1. [niedrig] modules/spenden/internal/coredir/addresses.go:59 – Seit `coreCheckLimit` entfällt, ist `Addresses` nur noch je Block (100 Mitglieder) auf 3 s begrenzt, nicht mehr insgesamt (vorher 10 s). Ein Kern, der jeden Block knapp unter 3 s beantwortet, hält einen Lauf mit vielen Mitgliedern N × 3 s fest (über die `WriteTimeout` von 30 s hinaus, die den Handler-ctx nicht sofort beendet). Das ist kein Durchlassen: Ohne Anschrift gilt weiter Anschrift von Hand bzw. `409 address_missing`. Es entspricht dem Spec-Wortlaut („Limit je Batch“). → Optional, später: Gesamtgrenze für alle Blöcke (z. B. `RegisterTimeout`) um die Schleife legen.

## Ohne Befund geprüft
- **Fail-closed MemberOfSub/AccountOf** (`freshenLocked`): Ohne frisches Register (`fetched` ab Beginn des Abrufs, < `FreshFor`) kommt nach Zeitüberlauf, ctx-Abbruch, Fehler, Panik und während der Pause (`awaitLocked` → false) immer `ErrUnavailable`. Kein Weg nutzt `bridgeLocked`. Folgen: `GET /api/my` und Kopie → 503, `GET /api/me` → 503 ohne Recht bzw. `self: false` mit Recht (server.go:280–290). Der Mail-Worker versendet bei Fehler nichts und plant neu (worker.go:136–146). Die Uhr-Rückwärts-Prüfung `!now.Before(c.fetched)` schließt einen Zukunftsstand aus.
- **MemberKnown (Abweichung vom Spec-Wortlaut)**: Antwortet nur aus frischem Cache, sonst `ErrUnavailable`, nie aus dem `StaleFor`-Cache. Das ist strenger als der Spec-Wortlaut, entspricht dem bisherigen Verhalten und ist sicherheitlich richtig, denn die Mitgliedsprüfung bei Spendern und Importen soll keinen Ausfall überbrücken. Den Paketkommentar hat der Builder passend korrigiert. `erasedMeanwhile` bleibt bewusst „nur ein klares Nein“, Nachlöschen statt Rechte-Entscheid, unverändert.
- **Members**: Überbrückt nur bei Ausfall (Transport/5xx) und < `StaleFor` ab Beginn des letzten guten Abrufs. 401/403/Vertragsbruch verwerfen den Cache (`failed`). `plan` (Importe) nutzt `Members` wie bisher.
- **Rollenprüfung PUT /api/settings**: `RoleKnown` ist je Aufruf durch `get` (3 s) begrenzt. Bei Fehler gibt `checkRole` `errCoreUnavailable` zurück, es wird nichts gespeichert (Test `TestCoreHangs`).
- **Gemeinsamer Abruf**: Das Ergebnis ist das modulweite Register (Modul-Basic-Auth, keine Nutzeridentität). Jeder Aufrufer liest danach unter `mu` nur seinen eigenen `sub`/sein Pseudonym, also bekommt niemand ein Ergebnis für eine andere Identität. `context.WithoutCancel` bewirkt, dass Aufgebende den Abruf nicht abbrechen. Die Goroutine ist durch `RegisterTimeout` (10 s) und je Anfrage durch `get` begrenzt, `done` wird in jedem Pfad im `defer` geschlossen und `fetching` zurückgesetzt. Kein Netzaufruf unter `mu`. Gleichzeitig läuft höchstens ein Abruf, auch nach `ForgetMember`, weil neue Aufrufer sich dem laufenden (verworfenen) Abruf anschließen und `ErrUnavailable` bekommen.
- **ForgetMember / Generationszähler**: `epoch++` und `clear()` laufen unter `mu`. Der Abruf prüft `epoch != c.epoch` (coredir.go:387) unter demselben Mutex, bevor `store` läuft. Damit gibt es kein Fenster zwischen Prüfung und Schreiben. Die ETag-Seiten (`old`) werden beim Start unter `mu` übernommen, nach dem Löschen also leer. Ein verworfener Abruf setzt keine Pause. `drop`-Timer: `clear` stoppt ihn, `expire` prüft `gen`. Ich habe keinen Wettlauf gefunden, der das gelöschte Mitglied zurückschreibt.
- **Panik**: Das `recover` im `defer` loggt nur `%T` und `debug.Stack()`. `err` behält den vorbelegten Panik-Fehler und zählt als Fehlschlag mit Pause. Der Test prüft, dass der Panikwert fehlt.
- **Logs/DSGVO**: Keine neuen Logzeilen außer dem Panik-Log. `transportError` entfernt die URL (Cursor). Register und `sub` bleiben nur im Speicher. Datenarten und Löschfristen sind unverändert, `docs/datenschutz/spenden.md` bleibt zu Recht unverändert.
- **Modulgrenze/Lieferkette**: nur Kern-API-Pfade, kein Import aus `modules/finanzen`, keine neue Abhängigkeit (go.mod/go.sum unverändert).
- **Fakecore**: Nur Testhilfe, `HoldRegister`/`HoldRoles` enden mit dem Request-ctx, im Test bleibt keine Goroutine hängen.

Urteil: OK
