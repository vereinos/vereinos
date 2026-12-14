# Security-Review Runde 1
## Befunde
(keine)
## Ohne Befund geprüft
- `GET /vos/setup` (`api/setup.go`, `server.go`): hängt im `/vos/`-Mux hinter `s.Calls.Wrap`, d. h. nur mit gültigem Aufruf-Token des Kerns; `vosMethod(GET)` liefert `405` mit `Allow: GET`. Antwort enthält nur Vertrag, Modul-ID, Zustand und Zähler, keine Texte, kein URL, kein `subject`. Fehler über `vosFail` → `500 internal`, Details nur im Log (Fehlertext ohne Personendaten). Kein Kernaufruf. `conformtest.Setup` mit `Raw` (401 ohne/mit gefälschtem Token, 405) grün.
- `GET/PUT /api/setup`: Route mit `RightSetup` (`finanzen.einrichten`) über den gemeinsamen `api`-Wrapper: Sitzung (401), Origin-Prüfung für Nicht-GET vor der Rechteprüfung (403), Recht serverseitig (403), JSON-Content-Type (415), `MaxBytesReader` (413). `decode` mit `DisallowUnknownFields` und genau einem JSON-Wert; fehlendes `state` und alles außer `later|dismissed|done` → `400 invalid`. Tests für 401, 403 je Fremdrecht und fremden Origin vorhanden.
- `PutSetupState`: parametrisiertes SQL, Upsert idempotent (`WHERE setup.state <> excluded.state`), in Transaktion; kein Prüf- und kein Logeintrag mit Inhalt.
- Migration `0005_setup.sql`: rein additiv (neue Tabelle, `STRICT`), `CHECK (id = 1)` und `CHECK (state IN …)`, keine Personenspalte; Migrationstest 0004→0005 mit Daten vorhanden.
- `Store.Setup`: zwei feste Abfragen, parametrisiert, keine Personendaten im Ergebnis (nur Bool-Werte und Jahr).
- `opening_locked` in `GET /api/accounts`: bleibt `finanzen.lesen`, verrät nur „im Jahr gebucht ja/nein“, was mit demselben Recht im Kassenbuch ohnehin sichtbar ist; `EXISTS` in derselben Abfrage, parametrisiert, kein N+1; ohne `year` (0) immer `false`.
- DSGVO: `setup` hält keine Person, daher korrekt keine Änderung an `/vos/records`, `/vos/export`, `/vos/erase`.
- `web/e2e/flows/finanzen/steps.ts`: `ensureSetup` entfernt; verbliebene `fetch`-Aufrufe sind nur lesend (`GET /api/setup`, `/api/accounts`, `/api/restore`), Schreiben läuft über die Oberfläche (AK 11).
- Oberfläche: `?step=` wird über `Number` auf Schritte abgebildet, kein `dangerouslySetInnerHTML`, Navigation nur auf feste interne Pfade; Einstiege nur ausgeblendet, Durchsetzung serverseitig.
- Manifest: `provides.setup` mit `finanzen.einrichten`, keine neuen `permissions`.
- Lieferkette: keine neuen Abhängigkeiten (go.mod, package.json, Lockfile unverändert).
- `go test ./modules/finanzen/...` grün.
Urteil: OK
