# Security-Review Runde 1
## Befunde
1. [niedrig] modules/finanzen/internal/coredir/coredir.go:238-241 – Bei einer Panik im Rollenabruf steht im Log nur „coredir: the role fetch panicked“, ohne Typ und ohne Stack. Fail-closed ist gewahrt, und es fließen keine Daten ab. Die Ursache lässt sich im Betrieb aber nicht finden, und die Zeile kann sich bei einem dauerhaften Fehler alle `RetryAfter` wiederholen, ohne dass jemand weiß, wo es klemmt. → Nur den Typ (`"type", fmt.Sprintf("%T", p)`) und `debug.Stack()` mitloggen. Ein Go-Stack enthält Funktionsnamen und Maschinenwörter, aber keine Inhalte von Strings oder Maps, also keine Rolleninhaber. Den Wert `p` selbst wie bisher weglassen. Das ist optional und kein Hindernis für den Merge.

## Ohne Befund geprüft
- **Fail-closed in `RolesOf` (coredir.go:176-259):** Jeder Weg ohne gültigen Abruf, der in der Frist begonnen hat, endet mit `ErrUnavailable`, nie mit leeren oder alten Rollen.
  - Ein Fehler, eine Zeitüberschreitung oder eine Panik setzen `holders=nil` und verwerfen damit den alten Stand. `err` ist vorab mit dem Panikfehler belegt (Z. 236). Ein Abbruch der Goroutine vor der Zuweisung zählt deshalb als Fehler.
  - Eine 304 ohne Stand kann nicht vorkommen: Ohne `holders` geht kein ETag mit, und `fetch` gibt `notModified` nur bei gesendetem ETag zurück. Z. 245 fängt den Fall trotzdem ab.
  - `checked` ist der Beginn des Abrufs. Wartende lesen nach `done` mit `Now()` erneut über `rolesOfLocked` (Z. 206), dabei gilt `>= MaxAge` und Uhr rückwärts als ungültig. Ein Wettlauf zwischen dem Ende des Abrufs und dem Lesen kann den alten Stand also nicht wieder gültig machen.
  - Ein gescheiterter Abruf wird nie ersetzt: Ein neuer startet erst nach `RetryAfter`, und solange einer läuft, startet kein zweiter. Grund: `fetching` wird nur im `defer` unter `mu` zusammen mit `close(done)` zurückgesetzt.
  - Ein abgebrochener Aufrufer bekommt `ErrUnavailable`.
  - Entzug wirkt nach höchstens `MaxAge` + `Timeout`.
- **Aufrufer in `internal/api`:**
  - `subCashScope` (scope.go:51-54) macht aus jedem Fehler `errCoreUnavailable`, das ergibt 503. Ein leerer Rollensatz führt zu `scope{}`, also zu keinem Konto. `everyAccount` gibt es nur bei `whole`, die Kern-Antwort spielt dafür keine Rolle (server.go:436-446).
  - `GET /api/me` (ui.go:51-62) lässt bei Kernausfall `sub_cash` weg und zeigt damit weniger, nicht mehr.
  - `checkRole` und `checkDepartment` lehnen bei jedem Fehler mit `errCoreUnavailable` ab, ebenso `listRoles` und `listDepartments`.
  - `coreCheckLimit` kommt in finanzen nicht mehr vor.
- **DoS:**
  - Es läuft höchstens ein Rollenabruf gleichzeitig. Seine Goroutine lebt höchstens `Timeout` (Z. 256), weil `context.WithoutCancel` plus `WithTimeout` sie begrenzt.
  - Abgebrochene Aufrufer kehren sofort zurück und lassen keine Goroutinen zurück. Das belegt `TestRolesOfManyGiveUp`.
  - Ein hängender Kern hält eine Teilkassen-Anfrage höchstens 3 s fest, danach `RetryAfter` lang gar nicht.
  - `Roles`, `RoleKnown` und `Departments` werden je Anfrage mit 3 s begrenzt und brauchen das Einrichtungsrecht.
  - `ClubName` setzt `fetching` per `defer` in jedem Pfad zurück. Die Reihenfolge der defers (erst Unlock, dann Lock/Unlock) führt zu keinem Deadlock.
- **Logs:** Es gibt keine neuen Logzeilen mit Rolleninhabern, Namen oder `sub`. Der Panikwert wird nicht geloggt. Fehler von `fetch` enthalten nur die Kern-URL und den Status.
- **Modul-Isolation:** Das Modul fragt weiterhin nur `/api/v1/module/roles`, `/departments` und `/club` über den Rückkanal mit Client-Basic ab. Es gibt keine neue Abhängigkeit, und go.mod bleibt unverändert.
- **Eingaben:** `maxBody` (4 MiB) und Vertragsprüfung bleiben wie bisher.
- Tests `coredir` und `api` laufen lokal grün (`go test -count=1`).

Urteil: OK
