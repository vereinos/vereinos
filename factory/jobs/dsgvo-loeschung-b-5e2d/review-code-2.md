# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht erneut ausgeführt (Anweisung); gezielte Tests grün:
`go test ./core/internal/auth/... ./core/internal/members/... ./core/cmd/vos-core/...` mit
`-run 'Withdraw|QueueReplaysSameSecond|EraseMemberRefused|AsksForTheRightRight|EraseRoutesCheckTheRight'`
– alle PASS.

## Befunde

Keine. Im Einzelnen geprüft:

- **`at > ?` → `at >= ?`** (`core/cmd/vos-core/backup.go`): korrekt für den dokumentierten Fall (Backup-Zeitstempel und Prüfprotokoll-Zeiten nur mit Sekundenauflösung). `TestQueueReplaysSameSecond` deckt beide Fälle ab (gleiche Sekunde → 1, eine Sekunde später → 0) und prüft sowohl den Rückgabewert als auch den tatsächlichen Tabelleninhalt. Harmlos doppeltes Einreihen ist dokumentiert (`EnqueueTx`/Replay ist idempotent laut vorherigem Review).

- **`WithdrawMemberAccount` – gemerkte Rollen bei gesperrtem Konto** (`core/internal/auth/lock.go`): Zusatzprüfung mit `MayAssign` sitzt korrekt nach `MayRemove` und vor `RemovePrincipal`, wird für den System-Akteur (Replay) übersprungen, greift nur bei `len(locked) > 0`. Nutzt die vorhandene `lockedRoles`-Hilfsfunktion, keine neue Abstraktion. `TestWithdrawMemberAccountLocked` deckt alle vier Fälle ab (gesperrt+erlaubt, gesperrt+verboten, nicht gesperrt, System) und prüft zusätzlich, dass `RemovePrincipal` nur beim Erfolg aufgerufen wird. Der Wiring-Test `TestEraseMemberRefused` (gesperrtes Admin-Konto, Akteur nur mit `core.privacy.manage`) bestätigt den echten Fall: `403 forbidden`, Mitglied/Konto/gemerkte Rolle/Prüfprotokoll unverändert – und ist laut Beschreibung gegen den ungefixten Code gegengeprüft (liefert dort `200`).

- **Doppeltes Recht in den Erase-Routen, `denied`-Auslagerung** (`core/internal/members/http.go`): `ServeHTTP` prüft weiterhin zuerst per `rightFor` (inkl. `PrivacyManage` für die beiden Pfade), setzt den Principal in den Context und delegiert an den Mux; der neue `require`-Wrapper prüft das Recht ein zweites Mal, verwirft aber den zweiten `Principal`-Rückgabewert (`_`) und ruft `next(w, r)` mit dem unveränderten Request auf – die Handler (`erase`, `erasePreview`) lesen den Principal weiterhin über den beim ersten `Authorize` gesetzten Context-Wert, nicht über den zweiten Aufruf. Die Antwortzuordnung in `denied` (Forbidden/Unauthenticated/Internal) ist wortgleich zur vorherigen Inline-Logik in `ServeHTTP`, nur extrahiert – verhaltensgleich. Der zweite `Authorize`-Aufruf ruft erneut `Identify` → `findSession` auf; das liest die Session per `SELECT` und aktualisiert `last_seen_at` nur, wenn `now - LastSeenAt >= lastSeenInterval`, was nach dem ersten Aufruf innerhalb desselben Requests nicht mehr zutrifft (da `LastSeenAt` dort schon aktualisiert wurde) – also keine doppelte Schreibaktion, nur eine zusätzliche (günstige) Leseabfrage. Das deckt sich mit dem im Build-Hinweis angegebenen „ohne Seiteneffekt“.
  - `TestAPIAsksForTheRightRight` erwartet nun zwei `PrivacyManage`-Anfragen bei Erfolg (eine bei Ablehnung, da der Mux dann nicht erreicht wird) – korrekt und durch den Test belegt.
  - `TestAPIEraseRoutesCheckTheRight` simuliert einen Request, der mit nur `members.read/write` (ohne `PrivacyManage`) direkt am Mux vorbei an `rightFor` eingespielt wird, und prüft, dass die Route selbst mit `403 forbidden` ablehnt und das Mitglied unverändert bleibt – das ist genau der Verteidigungsfall, den die zweite Prüfung abdecken soll (Pfad-Parsing und Routing könnten sonst auseinanderlaufen).

Tests sind aussagekräftig (prüfen Verhalten: Rückgabewerte, Datenbankzustand, Audit-Anzahl, HTTP-Status/-Body), nicht nur Implementierungsdetails. Keine toten Codepfade, keine neue Abhängigkeit, Dokumentation (`loeschung.md`, `mitglieder.md`) konsistent angepasst.

Urteil: OK
