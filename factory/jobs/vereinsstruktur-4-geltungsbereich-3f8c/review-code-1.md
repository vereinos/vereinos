# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Web-Tests übersprungen: pnpm/node_modules fehlt im Worktree; 4-i ändert keine Oberfläche)
## Befunde
1. [niedrig] core/internal/members/scope.go (InScope) – `GET /members/{id}` lädt für eine Einzelprüfung die ganze Mitgliederliste des Bereichs und sucht darin → bei großen Vereinen unnötig; später (4-ii) eine Einzelabfrage `MemberInScope(id)` anbieten. Kein Blocker.
2. [niedrig] core/internal/departments/http.go (memberships) – gleiches Muster (`MembersInScope` + `slices.Contains`). Zusammen mit 1. in 4-ii lösen.
3. [niedrig] build.md – `Scope` nutzt einen eigenen rekursiven CTE statt `departments.Subtree` (begründet: keine Abhängigkeit roles → departments, eine Abfrage). Abweichung von der Spec ist akzeptabel; der Test (AC 4) belegt Teilbaum inkl. „Fußball / Jugend“.

Geprüft ohne Befund: Migration 0046 (Trigger 1–6 inkl. zusätzlichem Sperr-Trigger, Rechteliste deckungsgleich mit `access.ScopableRights()` per Test), Fail-closed (HasRight & Co. lesen die Tabelle nicht, Quelltext-Test AC 3), `Scope` (Fehler → leerer Scope, Gäste/gesperrt/ausgetreten/Explicit ausgeschlossen), 404/`unknown` außerhalb des Bereichs, `?group=`/`status` → 403, Schreibpfade bleiben vereinsweit (AC 9), StructureGuard beim Verschieben (Ancestors liefert id zuerst, `up[1:]` korrekt) und `in_use` beim Löschen, Auskunft/records/CLI/Doku. Abweichungen in build.md sind begründet. 0045 als Platzhalter ist laut Auftrag kein Befund.
Urteil: OK
