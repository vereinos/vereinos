# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff `POST /api/varroa-counts`: `apiWith` verlangt `RightWrite`, sonst `RightHelp` nur über `helperPrefixes` mit `SharesOnly` (eigene Stände eines Helfers zählen nicht). Im Store prüft `writableHive(…, RoleEditor)` in derselben Transaktion: fremder Stand oder fremdes Volk ergibt 404 (`getHive` über `accessCTE`), VIEWER 403. Die `apiary_id` kommt immer aus dem Volk, nie vom Client, also kein IDOR über `apiaryId`/`hiveId`.
- Idempotenz: Die Rechte werden vor der ID-Suche geprüft. Eine Wiederholung gilt nur für dieselbe Person und dasselbe Volk (`ErrReplay`, 200), sonst `ErrIDTaken` (409). Die Antwort wird über `VarroaCount(actor)` neu gelesen, damit kommt kein fremder Datensatz zurück. Die Client-ID wird als UUID geprüft, die Oberfläche erzeugt sie mit `newId()` im Befehl, sodass die Warteschlange dieselbe ID erneut sendet.
- Validierung serverseitig (`varroaCountIn`): Methode aus fester Liste; Tage als `YYYY-MM-DD` im Bereich 1900–2200, nicht in der Zukunft (+1 Tag); Windel 1–30 Tage, nur bei Milbenfall; `beeGrams` 1–500, nur bei Proben; `mites` 0–100000; Notiz ≤ 1000 Zeichen. Die Fehlertexte nennen keine Werte. Dieselben Grenzen hält Migration 0019 als CHECK in einer STRICT-Tabelle, dazu `MaxBody` und Origin-Prüfung aus `apiWith`.
- `DELETE /api/varroa-counts/{id}`: Lesen über `accessCTE` (sonst 404), `CanDelete` erlaubt OWNER immer und EDITOR nur für den eigenen Eintrag (`created_by_sub`), sonst 403. Ein entkoppelter Eintrag (NULL) ist für Helfer nicht löschbar.
- `GET /api/varroa-counts` und `/{id}`: Filter `hiveId` und Datum laufen als benannte Parameter innerhalb von `accessCTE`, `apiaryId` zusätzlich über `requireRole(RoleViewer)`. Keine SQL-Injection; die dynamischen Tabellennamen in `hives.go`/`members.go`/`varroa.go` sind Konstanten.
- `GET /api/varroa/status`: `VarroaStatus` liest nur Völker und Behandlungen über `accessCTE` des Akteurs (Helfer nur an freigegebenen Ständen). `apiaryId` wird per `Store.Role` geprüft (fremd: 404). Keine Seiteneffekte.
- Schwellen: `PUT` und `reset` nur mit `RightWrite`, nicht in `helperRoutes`, immer auf `sess.Sub`, also keine fremden Schwellen änderbar. `GET` ohne `apiaryId` verlangt `RightWrite`. Mit `apiaryId` (Helfer-Route nur mit Stand) liefert `keeperFor(RoleViewer)` die Schwellen der Halterin ohne `confirmedAt`. Werte 0–1000 werden geprüft, ebenso NaN, 12 eindeutige Monate und die CHECK in SQL.
- Umzug eines Volks nimmt `varroa_counts.apiary_id` mit, sodass Helfer des alten Standes nichts mehr sehen. Rückgängig machen eines Ablegers mit Zählungen ist ein Konflikt.
- DSGVO: Export enthält die Zählungen je Volk, die eigenen Schwellen und an fremden Ständen nur die Verknüpfung (`authoredVarroaCounts`). Erase entfernt die Schwellen und die Bestätigung, eigene Zählungen per CASCADE mit Stand/Volk und `created_by_sub` an fremden Ständen über `authoredTables`. Reconcile entkoppelt nach `MissingRetention`. `/vos/records` hat drei neue Einträge mit Zweck, Kategorien, Frist und Empfängern. Es gibt keine neuen Logs; der Request-Logger schreibt nur Methode, Route, Status und Dauer.
- Oberfläche: kein `innerHTML`; `localStorage` enthält nur den Merker `dismissed` für „Jetzt nicht“. Die Offline-Warteschlange nutzt den bestehenden Weg mit Konto-Header (412 bei Kontowechsel).
- Lieferkette: keine neuen Abhängigkeiten (Go und pnpm). Manifest-Rechte unverändert, kein Zugriff auf Docker, Host oder Kern.
- `go test ./modules/imkerei/...` grün, darunter `api/varroa_test.go` (VIEWER 403, fremder Stand 404, Wiederholung ohne Dublette, Helfer löscht nur Eigenes) und `store/varroa_test.go` (Migration, CHECK-Grenzen, Freigaben, Export/Erase).

Urteil: OK
