# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- **Befund 1 aus Runde 1 (REPLACE und Trigger) ist behoben.** Geprüft an einer frischen Kopie von HEAD 2ab2a49 im Scratchpad (`wt3`). Dort liefen die Angriffstests aus Runde 1 erneut, zusätzlich ein neuer Test `zz_attack_r2_test.go`. Alle Umgehungen aus Runde 1 werden jetzt abgewiesen: `REPLACE` mit `builtin=0`, `INSERT OR REPLACE` mit dem unveränderten Datensatz `builtin=1` (auch über `store.Tx`), UPSERT, INSERT mit `builtin=1` und `UPDATE role_rights SET role_id='admin'`. Danach gilt jedes Mal `builtin=1`, und die Admin-Zuweisungen sind unverändert.
- **Neue Trigger, gezielt auf Lücken angegriffen.** Alle folgenden Versuche wurden abgewiesen, und `admin` blieb unverändert (2 Admins, keine Rechte, `builtin=1`):
  - auf `roles`: `REPLACE` mit `builtin=1`, `INSERT OR ROLLBACK`, `INSERT OR FAIL`, `UPDATE OR REPLACE … SET builtin=1` auf eine normale Rolle, `UPDATE OR IGNORE … SET id='admin'`;
  - auf `role_rights`: `INSERT … SELECT` und `UPDATE OR REPLACE … SET role_id='admin'`;
  - auf `role_assignments`: UPSERT mit `DO UPDATE SET role_id`/`principal_id`. Das löst `role_assignments_no_update` aus.
  - `DELETE FROM role_assignments` mit und ohne `WHERE role_id='admin'` bei 2 Admins. Der Trigger zählt pro Zeile, bricht an der letzten Zeile ab, und die ganze Anweisung wird zurückgerollt.
  - REPLACE auf `role_assignments` kann keine Zeile entfernen. Der einzige eindeutige Schlüssel ist (principal_id, role_id), und `created_at` hat keinen Default. Der Builder hat das per Test belegt.
- **Grenzfälle mit Tabellen-Neubau.** Ein naives `DROP TABLE roles` in einer Transaktion bei aktiven Fremdschlüsseln, etwa durch eine spätere Migration, scheitert jetzt an `role_assignments_keep_admin`. Ohne den Trigger würde der implizite Cascade still alle Rollen-Zuweisungen löschen. `DROP TABLE role_assignments` löst wie dokumentiert keinen Trigger aus. Ein Neubau dieser Tabelle in einer Migration bleibt also möglich.
- **Kein Stilllegen des Systems:**
  - Der Service benutzt kein UPDATE auf `role_assignments` (`ON CONFLICT DO NOTHING`), kein REPLACE und kein INSERT mit `builtin<>0`.
  - Ersteinrichtung ohne Admin über `Assign`: Sie funktioniert, weil `role_assignments` keinen Insert-Trigger hat.
  - `RemovePrincipal` durch `system` bei einem von 2 Admins: funktioniert. Beim letzten Admin kommt `ErrLastAdmin` aus dem Service und kein Trigger-Fehler (500).
  - Wettlauf zweier Admins, die sich gleichzeitig selbst entfernen: 30-mal wiederholt. Es blieb immer genau ein Admin, und der zweite Aufruf endete mit `ErrLastAdmin`, nie mit einem Trigger-Fehler. Das liegt an `BEGIN IMMEDIATE`: Service-Prüfung und Trigger sehen dieselbe Zählung.
  - `DeleteRole` normaler Rollen ist von `role_assignments_keep_admin` nicht betroffen.
  - Die neuen Trigger blockieren nichts, was der Service vorher erlaubt hat. Bei Löschungen nach Art. 17 bleibt es bei der bisherigen Regel: Der letzte Admin kann sich nicht löschen.
- **`roles_builtin_no_insert` und INSERT OR IGNORE.** Ein `INSERT OR IGNORE` auf `admin` bricht jetzt ab. Im Code kommt das nicht vor, und eine spätere Seed-Migration dieser Art würde schon im Test scheitern, nicht erst im Betrieb.
- **Befund 2 aus Runde 1 (`role.unassign` bei `DeleteRole`) ist behoben.** `ListBySubject(p)` zeigt nach dem Löschen der Rolle `role.assign` und `role.unassign` mit `reason=role_deleted`. Beide Einträge entstehen in derselben Transaktion wie das Löschen, nach der Rechteprüfung in `loadForChange`. Die Inhaber werden innerhalb der Schreibtransaktion gelesen, deshalb gibt es keinen TOCTOU. Ins Protokoll kommen nur pseudonyme Principal-IDs und die Rollen-ID.
- **Rechteausweitung (Wiederholung der Tests aus Runde 1):** Service- und HTTP-Angriffe ergeben weiterhin 403, 404, 400 bzw. 409 `builtin`. `HasRight(kw, imkerei…)` bleibt false, und im Prüfprotokoll entsteht kein neuer Eintrag (Delta 0).
- **Migration:** 0004 ist noch nicht auf `main`, die Änderung an derselben Datei ist deshalb zulässig. Die Konvention in `store/doc.go` stimmt mit dem beobachteten Verhalten von SQLite überein.
- **Lieferkette:** `go.mod` und `go.sum` sind unverändert.
- **Prüfläufe:** `go vet ./...` und `go test -count=1 ./...` sind in der Kopie grün.

Urteil: OK
