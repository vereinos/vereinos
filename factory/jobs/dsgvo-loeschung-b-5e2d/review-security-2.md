# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Runde 1, Befund 1 [mittel] ist behoben. `queueReplays` (core/cmd/vos-core/backup.go:815) nutzt jetzt `at >= ?`. Damit wird eine Löschung aus der Sekunde des Backup-Stempels nachgeholt. Wird eine schon im Snapshot enthaltene Löschung doppelt eingereiht, ist das harmlos: Ein Mitglied, das es nicht mehr gibt, ergibt `ErrNotFound` und wird verworfen, und `/vos/erase` ist idempotent. `TestQueueReplaysSameSecond` prüft beide Grenzen (dieselbe Sekunde → 1, eine Sekunde später → 0).
- Runde 1, Befund 2 [niedrig] ist behoben. `WithdrawMemberAccount` (core/internal/auth/lock.go:591-603) prüft jetzt jede gemerkte Rolle mit `roles.MayAssign` und damit je Rolle mit `mayManage`, und zwar vor `RemovePrincipal` und vor der Transaktion. Bei einer Ablehnung ändert sich also nichts. `ErrForbidden` bleibt über `%w` erhalten und ergibt `403 forbidden`, die Antwort verrät keine Rollen. Der Wiring-Test (gesperrtes Admin-Konto, Akteur nur mit `core.privacy.manage` → 403, nichts verändert) ist echt. Ohne den Fix liefert er laut build.md 200. Nur der System-Akteur beim Replay überspringt die Prüfung. Das stimmt mit `mayRemove` überein, und der Replay geht nur auf Löschungen zurück, die schon protokolliert sind.
- Runde 1, Befund 3 [niedrig] ist behoben. Der Wrapper `require(access.PrivacyManage, …)` hängt jetzt direkt an den Routen `erase` und `erase-preview` (core/internal/members/http.go:53-54). Routing und Pfad-Parsing in `rightFor` können damit nicht mehr auseinanderlaufen. Die Fehlerabbildung liegt jetzt in `denied` und liefert dieselben Antworten wie vorher. Das zweite `Authorize` hat keine Seiteneffekte. `TestAPIEraseRoutesCheckTheRight` ruft den Mux direkt auf, also an `rightFor` vorbei: Mit nur `members.read/write` kommt 403, und das Mitglied bleibt erhalten.
- Neue Probleme: keine. Es gibt keine neue Abhängigkeit. Die Logs enthalten keine personenbezogenen Daten. Die Doku (docs/mitglieder.md, docs/datenschutz/loeschung.md) entspricht dem Verhalten.
- Tests: `go test` für core/internal/auth, members, erasure und core/cmd/vos-core sind grün.

Urteil: OK
