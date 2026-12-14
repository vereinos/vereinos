## Runde 1
Status: FERTIG
Commits: 4973d0dc finanzen: sub cash boxes kept by roles of the core (F3b) (davor Merge von main mit F3a, fast-forward ohne Konflikte)
Geändert:
- `modules/finanzen/module.json` – Version 2026.11.13, Recht `finanzen.teilkasse` (ohne `right_requires`), Rollenvorschlag `abteilungskassierer`, Benachrichtigungsart `finanzen.scope`.
- `internal/store/migrations/0007_sub_cash.sql`, `internal/store/subcash.go` – Tabelle `sub_cash_roles` (Konto ↔ Rollen-ID, CHECK auf Rollenformat, Trigger ≤ 8 je Konto), `SubCashes`, `SetSubCash` (ersetzt, schreibt `SCOPE_CHANGED`/`UPDATED` nur bei Änderung), `CheckRoleIDs`, `EntryAccounts` (Konten einer Buchung samt Umbuchungs-Partner für die Storno-Prüfung).
- `internal/store/audit.go` – Aktion `SCOPE_CHANGED`.
- `internal/coredir/coredir.go` – `RolesOf(ctx, sub)`: Rollenverzeichnis-Cache nur `role_id → subs`, höchstens `MaxAge` = 60 s, Neuabfrage mit `If-None-Match`/304; jeder Fehler (auch 403) verwirft den Cache und liefert `ErrUnavailable`, nie ältere Daten; Uhr über `Config.Now`.
- `internal/api/server.go` – `route` mit Pflichtfeld `partial partialAccess` (Nullwert `partialDeny`, dazu `partialAllow`, `partialFiltered`), benannte Felder in der Tabelle, `s.api(rt)` mit Vorrang des vereinsweiten Rechts, Bereich nur bei `finanzen.teilkasse` und gefilterter Route; zwei neue Einrichten-Routen; `too_many_roles`; `Notifier` in `Config`; `newServer`/`handler` für Tests.
- `internal/api/scope.go` – Typ `scope` (Nullwert = kein Konto), `subCashScope`, `GET /api/sub-cash`, `PUT /api/accounts/{id}/sub-cash`, Benachrichtigung `finanzen.scope` nach dem Commit (Fehler nur mit Route/Status geloggt).
- `internal/api/{entries,drafts,counts,handlers,ui}.go` – Filter je Spec-Tabelle; Zähl-Routen über `{id}` (fremd → `404 not_found`); `/api/me` mit `sub_cash`, fehlt bei Kernfehler; alle übrigen Handler nur um den Parameter `scope` erweitert.
- `internal/api/records.go`, `docs/datenschutz/finanzen.md` – neue Datenart `sub_cash_roles`, `role_directory` (Inhaber ≤ 60 s im Speicher), `SCOPE_CHANGED`, Abweichung Konzept 7 (Export/Erase unverändert).
- `modules/finanzen/README.md` – Rechte, Abschnitt „Teilkassen (F3b)“ mit Routentabelle inkl. der fünf Zähl-Routen; `docs/finanzen-verfahren.md` Versionszeile.
- `cmd/finanzen/main.go` – Notifier nur verdrahtet, wenn der Sender nicht nil ist.
- `internal/fakecore` – Inhaber je Rolle (`SetMembers`), ETag/304, Zähler `RoleCalls`.
- Tests: `internal/api/subcash_test.go` (Probe-Route ohne Feld → 403; Vergleich der offenen Routen mit der Spec; alle Routen mit leerem Bereich; Matrix je offener Route × {vereinsweit, eigenes Konto, fremdes Konto, Recht ohne Rolle, Kern down}; Listen, Entwürfe, `draft_id`, Umbuchung/Storno, Restore-Sperre, Ablauf nach 60 s und gelöschte Rolle, lesen+teilkasse, buchen ohne Verzeichnisabfrage, Einrichten inkl. Benachrichtigungsfehler, Logs), `internal/store/subcash_test.go` (Migration ab 0005 und ab 0006, Grenzen, Trigger/CHECK, `EntryAccounts`), `internal/coredir` `TestRolesOf`; bestehende Versionsprüfungen auf `latestVersion(t)` umgestellt.
Prüfungen: ./scripts/check – grün (# skipped 0, keine Go-SKIPs)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `/api/me` ist `partialAllow` und berechnet `sub_cash` selbst für jede Sitzung mit `finanzen.teilkasse` (auch mit `finanzen.lesen`); Kernfehler → ohne `sub_cash`, 200; Store-Fehler → 500.
- `POST /api/entries` prüft `to_account_id` immer, wenn gesetzt (nicht nur bei `TRANSFER`); Reihenfolge: Body-Konten (403) vor `draft_id` (404 `draft_not_found`, wie für unbekannte Entwürfe).
- Entwürfe/Storno: Prüfung „lesen, dann handeln“ im Handler. Konto einer Buchung ist unveränderlich; ein Entwurf könnte zwischen Prüfung und PUT/DELETE von einer vereinsweiten Sitzung verschoben werden (kleines Fenster, bewusst nicht im Store gelöst).
- `PUT …/sub-cash` fragt zuerst den Kern (je Rolle `RoleKnown`, ≤ 8 Aufrufe), dann prüft der Store das Konto; unbekanntes Konto mit nicht erreichbarem Kern ergibt daher 503 statt 404. Gleiche Liste erneut → 200 ohne Audit und ohne Benachrichtigung.
- Benachrichtigungsschlüssel `finanzen-scope-<Konto-ID>-<UUID>` (jede Änderung eigene Meldung, keine Personendaten); Notifier läuft synchron nach dem Commit mit `notify.CallTimeout` 5 s.
- Der Cache in `coredir` hält die Sperre während des Abrufs (ein Abruf für gleichzeitige Anfragen).

## Runde 2
Status: FERTIG
Commits: 068ac721 Merge branch 'main' into factory/finanzen-f3b-teilkassen-cca1 (K-F3, S3-i; ohne Konflikte) · 1ca561c2 finanzen: check draft scope in the store, unblock role directory
Geändert:
- `modules/finanzen/internal/store/drafts.go` – `UpdateDraft`, `DeleteDraft`, `BookDraft` bekommen `within func(accountID string) bool` und prüfen das Konto des Entwurfs in ihrer eigenen Transaktion (`readDraftWithin`; außerhalb → `ErrDraftNotFound`; `nil` lässt kein Konto zu, fail-closed); `store.AnyAccount` für vereinsweite Aufrufer. `DeleteDraft` läuft dafür jetzt in einer Transaktion (Lesen + `DELETE`).
- `internal/api/server.go`, `drafts.go`, `entries.go` – Handler übergeben `sc.has`. `deleteDraft` und `bookEntry` haben keine eigene Vorprüfung mehr; `updateDraft` behält `ownDraft` nur, damit ein fremder Entwurf weiter `404` vor einem ungültigen Body liefert.
- `internal/coredir/coredir.go` – `RolesOf` hält die Sperre nicht mehr während des Abrufs: ein gemeinsamer Abruf (Kanal), Wartende enden mit `ctx.Done()` (`ErrUnavailable` + Kontextfehler); nach einem Fehlschlag `RetryAfter` = 3 s sofort `ErrUnavailable` ohne Kernaufruf; Cache wird beim Fehler weiter verworfen (nie ältere Inhaber). Bricht nur der Aufrufer ab (sein ctx), startet keine Pause. Abruf in `fetchHolders` ausgelagert.
- Tests: `store.TestDraftWithin` (Entwurf nach der Prüfung auf B1 verschoben → Update/Delete/Book `ErrDraftNotFound`, Entwurf unverändert, keine Buchung; `nil`), `api.TestSubCashDraftMoved` (Store-Hülle `movingStore` verschiebt den Entwurf direkt vor der Store-Aktion; PUT/DELETE/POST mit `draft_id` → `404 draft_not_found`, Entwurf bleibt auf B1), `coredir.TestRolesOf` um `RetryAfter` ergänzt, `coredir.TestRolesOfHanging` (hängender Kern: Wartender endet nach 50 ms mit `DeadlineExceeded`, danach Pause ohne Kernaufruf, nach `RetryAfter` wieder Daten; abgebrochener Leader startet keine Pause).
- `modules/finanzen/README.md` – Empfehlung, nur Rollen mit eigenem `finanzen.teilkasse` zuzuordnen, Hinweis auf `core.roles.write` und neu angelegte Rollen mit gleicher `id`; `RetryAfter`; Routentabelle nennt die Prüfung in derselben Transaktion. `docs/datenschutz/finanzen.md` – derselbe Hinweis kurz unter Maßnahmen.
Prüfungen: ./scripts/check – grün (# fail 0, # skipped 0). `-race` lokal nicht möglich (kein cgo im Image).
Review-Punkte:
- Security 1 / Code 2 (TOCTOU Entwürfe): behoben (Store-Transaktion, Test).
- Security 2 / Code 1 (Mutex in `RolesOf`): behoben (Single-Flight mit ctx, 3 s Fehlerpause, fail-closed, Test).
- Security 3 (Doku Rollenzuordnung): behoben in README und Datenschutz-Doku. Kennzeichen „Rolle enthält `finanzen.teilkasse`“ in `GET /api/sub-cash` nicht umgesetzt: Das Rollenverzeichnis liefert laut `sdk/kern-erreichen.md` keine Rechte der Rollen, dafür wäre ein neues Kern-Recht/-Feld nötig.
- Code 3 (`putSubCash` 503 statt 404, `RoleKnown` je Rolle): nicht übernommen – Verhalten, kein Text/Doku-Befund, im Review als optional markiert und in Runde 1 dokumentiert; Kandidat für F3c.
Hinweise für Reviewer:
- `BookDraft` prüft weiterhin zuerst die Restore-Sperre, dann den Entwurf: Eine Teilkasse mit fremdem Entwurf bekommt bei Restore-Sperre jetzt `409 restore_unconfirmed` statt vorher `404` (die Sperre ist vereinsweit, kein Existenz-Orakel). Bestehender `TestRestore` setzt diese Reihenfolge voraus.
- `RetryAfter` läuft über die injizierte Uhr `Config.Now`; der Fehlerzeitpunkt wird nach dem Abruf gesetzt.
