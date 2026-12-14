# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: `members/http.go` übernimmt den Principal aus `Authorize` erst nach erfolgreicher Prüfung in den Kontext (unexportierter `principalKey`, von außen nicht setzbar). 401/403/500 der Autorisierung erreichen den Mux nicht und schreiben weder Daten noch Einträge. Fehlt der Principal oder ist die ID leer, lehnt `checkActor` ab: 500 `internal`, keine Zeile (`TestAPIAuditFailure`).
- Akteur: `auth.Identify` liefert `sess.AccountID` (zufällige UUIDv4), also eine pseudonyme Konto-ID und keinen Login-Namen. Das Ziel `member/<uuid>` passt in die 64 Zeichen von `audit.checkID`.
- Atomarität/fail closed: `record` → `AppendTx` läuft in derselben `st.Tx` wie INSERT/UPDATE/DELETE. Fehler werden mit `%w` weitergegeben, `store.Tx` rollt zurück. Abgedeckt sind ein Akteur mit 65 Zeichen (`ErrInvalidEntry`) und eine umbenannte `audit_log`-Tabelle (`TestAuditFailsClosedOnBrokenStore`, auch für `PurgeExpired`). Lesen geht weiter.
- Keine Umgehung: Andere Schreibpfade auf `members` als die vier protokollierten gibt es in `core/` nicht (grep über INSERT/UPDATE/DELETE).
- Update ohne echte Änderung: Die Transaktion schreibt nichts, `updated_at` bleibt gleich und es gibt keinen Eintrag. Die Prüfung `left_on < joined_on` entfällt dabei nur, wenn keine Werte geändert wurden, und ist dann unkritisch.
- Purge: Auswahl und Löschung je ID in derselben Transaktion, je Mitglied ein `member.erase` mit `system/members` und `reason=retention`. Bei 0 Löschungen gibt es keinen Eintrag. Das slog-Protokoll nennt nur die Anzahl, danach folgt weiter der WAL-Checkpoint.
- Eingaben/Injection: Alle SQL-Anweisungen sind parametrisiert. Die Details enthalten nur feste Schlüssel und Feldnamen aus einer Code-Liste, keine Nutzereingaben. Die bestehenden Grenzen bleiben: Body 16 KiB, Content-Type-Prüfung gegen CSRF, `DisallowUnknownFields`.
- DSGVO/Datensparsamkeit: Im Prüfprotokoll stehen keine Namen oder Daten, nur Feldnamen. `TestAuditHoldsNoPersonalData` liest alle Spalten (`SELECT *`) samt Details nach Create, Update, Leave, ersetztem Leave, zweitem Create und Purge. `TestLogsHoldNoPersonalData` ist grün. Fehlertexte (`checkActor`, `audit.validate`) enthalten keine Werte. Die Löschfrist folgt `audit.DefaultRetention`, eine neue Datenart entsteht nicht. Über `ListBySubject` sind die Einträge für Auskunftsersuchen auffindbar (`TestAuditListBySubject`).
- Geheimnisse: keine neuen Schlüssel, Tokens oder Zufallsquellen.
- Lieferkette: keine neue Abhängigkeit (nur `slices` aus der Standardbibliothek), `go.mod` unverändert. Keine Migration.
- Härtung: `Cache-Control: no-store` und Fehlerantworten ohne Interna (`internal`) bleiben unverändert. Container und Header sind nicht berührt.
- Modulgrenzen: nicht berührt. `access`, `roles`, `auth` und `webui` sind unverändert.
- `go test` für `core/internal/members`, `core/internal/audit` und `core/cmd/vos-core` sowie `go vet ./core/...` sind grün.

Urteil: OK
