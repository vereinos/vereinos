# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 [mittel] (Weg 3 nicht im schreibenden Tx) ist behoben. `rolereach.CheckLeave(ctx, tx, by, memberID, oldLeftOn)` läuft jetzt ohne eigene Transaktion. `members.SetLeaveCheckTx` ruft die Prüfung an allen drei Schreibstellen von `left_on` direkt nach dem `UPDATE` auf: `Leave` (members.go:700), `CancelLeave` (members.go:764) und den Import (import.go:559). Andere Stellen, die `left_on` schreiben, gibt es nicht (grep). Der Zustand nachher kommt aus der Datenbank im Tx (neues `left_on`), der Zustand vorher aus dem übergebenen alten Datum. Beide Teile laufen im Tx: „verwalten“ für vorher ∪ nachher (außer System und Konto selbst) und „vergeben“ für `minus(after, before)`. Der alte Aufruf vor der Transaktion in `leaveGuard` ist entfernt, es gibt keinen weiteren Aufrufer. Wegen `BEGIN IMMEDIATE` sieht die Prüfung alles, was vorher committet wurde. Was danach committet, prüft der `MembershipGuard` gegen das neue Datum.
- Import, bei dem sich Datum und Zugehörigkeiten zugleich ändern: Der Hook deckt (alte Zugehörigkeiten, neues Datum) gegenüber (alt, alt) ab. Der `MembershipGuard` in `after` deckt (neu, neu) gegenüber (alt, neu) ab. Zusammen ist damit jede neu erreichte Rolle geprüft.
- Fail-closed: Ein Fehler des Hooks rollt alles zurück, auch den Protokolleintrag (`TestLeaveCheckTxHook`). 403 wird über `access.ErrForbidden` durchgereicht, `left_on` und die Zugehörigkeit bleiben unverändert (`TestLeaveRaceWithMembership`, auch für den parallelen Fall, in dem zwischen Guard und Tx etwas committet). Laut build.md schlägt der Test ohne den Hook fehl.
- Die Abweichung vom Szenario aus Runde 1 (eine Zugehörigkeit ab `left_on` wird mit `after_left` abgelehnt) ist nachvollzogen. Die tatsächlich verbleibende Lücke im Teil „entziehen/behalten“ deckt der Test ab.
- Reihenfolge `member_last_admin` vor 403: `ErrLastAdmin` kommt nur, wenn `MayRemove` für das Konto bestanden ist (bzw. für System oder Konto selbst). Wer das besteht, darf die direkten Rollen einschließlich `admin` ohnehin entziehen. `admin` kommt nie über Gruppen. Es fließt also keine neue Information ab, und es wird nichts geschrieben. Beim Zurücknehmen (`leftOn == ""`) gibt es keine Prüfung auf die letzte Administration, der Hook läuft trotzdem.
- Befund 2 aus Runde 1 [niedrig] (Kennung im Fehlertext) ist behoben. `MembershipsIn` und `Memberships` packen den Fehler ohne `memberID` ein. `rolereach` reicht über `MembershipsIn` keine weitere Kennung durch. `noSecretsLogged` im Race-Test ist grün.
- `rolereach.New` braucht keinen Store mehr, der Checker kann also keine eigene Transaktion mehr öffnen. Die Umbenennung `querier` → `Querier` ändert nichts an der Logik.
- Lieferkette: keine neuen Abhängigkeiten.
- Tests: `go test` für members, rolereach, departments, roles und vos-core grün (`-race` ist ohne cgo nicht verfügbar).
Urteil: OK
