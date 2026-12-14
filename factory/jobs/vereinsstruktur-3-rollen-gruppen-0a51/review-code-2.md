# Code-Review Runde 2
Prüfungen: ./scripts/check – grün

Geprüft: Commit 4100f5c und Diff main...HEAD gegen review-code-1, review-security-1 und build.md „Runde 2“.

## Befunde
1. [niedrig] core/internal/members/members.go:700, :763, import.go:559 – Der Hook läuft bei Leave und CancelLeave nach dem `UPDATE` und vor `record`, im Import ebenfalls direkt nach dem `UPDATE`. Das stimmt: nachher = Datenbank im Tx, vorher = `oldLeftOn`, jeder Fehler gibt den Tx zurück und rollt `left_on` und Protokoll zurück. In allen drei Wegen wird `oldLeftOn` vor dem Überschreiben von `m.LeftOn` gesichert (Import: `c.old.LeftOn`). Kein Handlungsbedarf. Hinweis: Der Import ruft den Hook nur bei geändertem Datum (`c.m.LeftOn != c.old.LeftOn`), das ist richtig.
2. [niedrig] core/internal/rolereach/rolereach.go:221 (`CheckLeave`) – `wrapLeave` wickelt mit `%w` ein, `ErrForbidden` bleibt per `errors.Is` erkennbar. `MembershipsIn`-Fehler nennen keine Mitglieds-Kennung mehr. Ohne Befund.
3. [niedrig] core/cmd/vos-core/leave.go – Der Guard vor dem Tx bleibt für Rechte und „letzte Administration“, die Gruppenprüfung liegt nur noch im Tx. Die Reihenfolge `member_last_admin` vor 403 (build.md Hinweis) ist unkritisch, weil `admin` nie über Gruppen kommt. Kein Handlungsbedarf.
4. [niedrig] build.md – Code 3 (`rolesWithOrigins` quadratisch) wurde bewusst nicht übernommen; im Review 1 als kosmetisch eingestuft. Akzeptiert.

Tests: `TestLeaveRaceWithMembership` (echter Handler, beide Reihenfolgen und der parallele Fall, laut build.md ohne den Hook rot), `TestLeaveCheckTxHook` (Leave, Ersetzen, CancelLeave, Import, Rollback ohne Protokoll) und `TestCheckLeave` im Tx decken das Verhalten ab. Einfachheit: `Checker` braucht keinen Store mehr, der Alias `querier` ist weg, ein Hook-Typ, keine neue Abhängigkeit. Der Hinweis zur Sicherheitsbewertung (Szenario `started_on >= left_on` wird schon von der Validierung abgelehnt, echte Lücke war „entziehen dürfen“) ist nachvollziehbar.

Keine Befunde der Stufe hoch oder mittel.

Urteil: OK
