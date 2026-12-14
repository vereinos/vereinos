# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (Orakel für Beitragsart-UUIDs) ist behoben: `checkFeeType` (core/internal/departments/memberships.go:254) bekommt den Bereich `sc` und meldet `unknown`, wenn `f.DepartmentID` außerhalb liegt. Das geschieht vor dem Vergleich auf `other_department`. Damit antworten nicht vorhanden, ungültiges Format und außerhalb gleich. Aufgerufen wird es mit `sc` in `add` (also auch `Add` und `AddNewTx` über `addMembership`), in `UpdateMembership` und in `ChangeFee`. Andere Aufrufer gibt es nicht. Die Formatprüfung in `ChangeFee` vor der Transaktion meldet ebenfalls `unknown`, und sie hängt nicht vom Datenbestand ab.
- Vereinsweit (`Scope{All: true}`, `Has` immer wahr) bleibt `other_department` erhalten. Test dafür in scope_test.go, kein Verhaltensbruch für Admins.
- Tests: `Add`, `UpdateMembership` und `ChangeFee` mit einer Beitragsart außerhalb sowie eine nicht vorhandene Beitragsart ergeben jeweils `fee_type_id:unknown`, der Zustand bleibt unverändert (`before`/`state`). Der Handlertest `fee type outside the scope` prüft `POST /api/v1/members` (AddNewTx). `go test` für departments, members, cmd/vos und cmd/vos-core ist grün.
- CLI `vos members add --department/--fee-type`: Die Werte gehen unverändert als JSON-Felder an die bestehende API, und alle Prüfungen laufen auf dem Server. Die lokale Prüfung „--fee-type braucht --department“ fragt nichts ab. `errDepartmentRequired` greift nur bei `400` mit `department_id = required`. Das hängt allein vom Bereich des eigenen Kontos ab und verrät nichts über Dritte.
- Neuer Text für eine nackte 403 (`bareForbidden`, core/cmd/vos/client.go): Er zählt nur die möglichen Ursachen auf (Abteilung außerhalb, Konto, Rechteausweitung) und legt sich nicht fest. Der Server unterscheidet die Fälle ohnehin nicht. Es gibt also kein neues Orakel, und die Meldung wiederholt keine Eingabe.
- `vos departments list`: Nur der Hilfetext wurde geändert („-“ für nicht gezählte Abteilungen). Es gibt keine neue Abfrage.
- Doku-Tabelle „Meldungen und was zu tun ist“ (docs/rollen.md) und die Ergänzung in docs/mitglieder.md stimmen mit dem Serververhalten überein. Sie beschreiben ausdrücklich, dass für Mitglieder außerhalb immer 404 kommt und dass 403 die Ursache nicht nennt.
- Keine neue Abhängigkeit, keine Migration, keine neue Datenart, keine neuen Logausgaben.

Urteil: OK
