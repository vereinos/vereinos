## Runde 1
Status: FERTIG
Commits: 1f0318b core: add member register with default-deny API and retention purge
Geändert:
- `core/internal/store/migrations/0002_members.sql` – Tabelle `members` (STRICT), je Spalte ein Zweck-Kommentar, Indizes `members_left_on` und `members_name`; zusätzlich CHECKs (Namenslänge, Datumsform, `left_on >= joined_on`, `id NOT NULL`) als zweite Verteidigungslinie
- `core/internal/access/` (neu) – `Right`, `MembersRead/Write`, `Principal`, `Authorizer`, `ErrUnauthenticated`, `ErrForbidden`, `DenyAll` + Tests
- `core/internal/members/members.go` (neu) – Service `Create/Get/List/Update/Leave/PurgeExpired`, `Status`, `EraseAfter`; Prüfung der Namen und Daten, UUIDv4 aus `crypto/rand`, Uhr über `now` injizierbar
- `core/internal/members/http.go` (neu) – REST-API unter `/api/v1/members`; Rechte-Prüfung als Erstes (GET/HEAD → read, alles andere → write), 16-KiB-Limit, `DisallowUnknownFields`, `Cache-Control: no-store`
- `core/internal/members/*_test.go` (neu) – Schema-, Service-, Lösch-, HTTP- und Log-Tests
- `core/internal/server/server.go` – nur additiv: `type Option`, `WithAPI(prefix, h)`, `NewHandler(version, opts...)`; `/vos/health` und `securityHeaders` unverändert
- `core/internal/config/config.go` – `member_retention_years` / `VOS_MEMBER_RETENTION_YEARS`, Standard 3, 0–10; Typfehler in der Datei nennen jetzt den erwarteten Typ („a whole number“ statt immer „a string“)
- `core/cmd/vos-core/main.go` – `run()` öffnet `<data_dir>/core.db`, startet Löschlauf (sofort, dann alle 24 h), wartet nach `Shutdown` auf offene Anfragen und den Löschlauf, schließt dann den Store; `newHandler(cfg, st)` mit `access.DenyAll{}`
- `core/cmd/vos-core/handler_test.go` (neu) – DenyAll-Test über `newHandler`, `purgeLoop`, `run`
- `docs/konfiguration.md` – neuer Schlüssel, Beispiel, Exit-Code 1 bei Datenbankfehler
- `docs/mitglieder.md` (neu) – Felder, Zweck, Löschfrist mit Begründung und Beispielen, API, Fehlercodes, Hinweis auf 401 bis zur Anmeldung
Prüfungen: ./scripts/check – grün
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichungen von der Spec, bewusst:**
  - AK 1 „`SchemaVersion() == 2`“ ist als `>= 2` plus „Migration 2 heißt `members`“ getestet (`members_test.go: TestMembersTable`). Grund: Der parallele Job `kern-pruefprotokoll-736b` bringt 0003; ein `== 2` würde nach dessen Merge ohne Textkonflikt rot. Den exakten Stand prüft schon `store.TestOpenCreatesDirectoryAndFile` (== neueste eingebettete Migration). Der Test liegt im Paket `members`, damit `store/*_test.go` für den Parallel-Job konfliktfrei bleibt.
  - Zusätzliche Feldcodes: `invalid_chars` (Steuerzeichen u. a. – die Spec verlangt die Ablehnung, nennt aber keinen Code), `after_left` (PATCH setzt `joined_on` hinter ein vorhandenes `left_on`; benennt das Feld, das der Client geändert hat) und `invalid` für die Query-Parameter `status/limit/offset`. Alle in `docs/mitglieder.md` dokumentiert.
  - Kaputtes JSON, unbekannte Felder und falsche Typen ergeben `400 {"error":"invalid_body"}` ohne `fields`: Feldnamen aus dem Body wären eingegebene Werte.
  - Zusätzlich `415` ohne `Content-Type: application/json` – schützt nach Einführung von Cookie-Sitzungen (#5) vor CSRF über einfache Formulare.
  - `Leave` am Austrittstag selbst: Status `left` (Spec: „active, solange left_on … nach heute liegt“).
  - `erase_after` = letzter Aufbewahrungstag (`<Jahr+N>-12-31`), gelöscht wird beim ersten Lauf danach. Wird aus der aktuellen Frist berechnet.
  - `GET /api/v1/members` antwortet `{"members":[…],"limit":…,"offset":…}`.
- `limit > 500` wird auf 500 gekappt (AK 3), `limit < 1` oder keine Zahl ergibt 400.
- „Heute“ (Status, Löschlauf) folgt der Zeitzone des Servers; `created_at/updated_at` in UTC.
- Sortierung binär (Codepunkte): „Özdemir“ steht hinter „Z“. In `docs/mitglieder.md` als Grenze vermerkt.
- `main.go`: Der bisherige Code beendete den Prozess, sobald `ListenAndServe` zurückkam – das passiert schon bei *Beginn* von `Shutdown`. Jetzt wird auf das Ende von `Shutdown` gewartet, bevor der Store schließt.
- Unerwartete Fehler des Authorizers ergeben 500 (geloggt) statt 401, damit ein Ausfall nicht als „nicht angemeldet“ erscheint; Daten werden auch dann nicht ausgeliefert.
- `TestPurgeLeavesNoTraceOnDisk` prüft, dass ein gelöschter Name weder in `core.db` noch im WAL steht; `TestLogsHoldNoPersonalData` erfasst den Default-Logger während Anlegen, Ändern, Austritt, Fehlern, Löschlauf und einem internen Fehler (Store geschlossen).
- Keine neue Abhängigkeit. Den Go-Cache `.cache/` aus `scripts/go-run` habe ich nach der Prüfung aus dem Worktree entfernt.

## Runde 2
Status: FERTIG
Commits: 12fff36 members: reject invisible format chars and names without letters
Geändert:
- `core/internal/members/members.go` – `forbiddenRune` lehnt jetzt die ganze Kategorie Cf ab (U+200B, U+2060, U+FEFF, U+00AD, Bidi-Steuerzeichen, Tag-Zeichen …), U+200C/U+200D bleiben erlaubt; `checkName` verlangt zusätzlich mindestens einen Buchstaben (`unicode.IsLetter`), beides mit Code `invalid_chars`
- `core/internal/members/members_test.go` – neuer Tabellentest `TestCheckName` (25 Fälle: erlaubte Namen mit Akzent, Ziffer, ZWNJ/ZWJ; abgelehnte Cf-Zeichen; Namen ohne Buchstaben), dazu Zeilen in `TestCreate` (nur ZWSP, ZWSP im Namen, nur Ziffern) und `TestUpdate` (nur BOM)
- `core/internal/members/http.go` – `list`: `limit`/`offset` werden nur bei gültigem Wert übernommen (kein toter Pfad mehr)
- `core/cmd/vos-core/main.go` – Service wird einmal in `run()` gebaut, `newHandler(svc)` bekommt ihn
- `core/cmd/vos-core/handler_test.go` – angepasst; Test für ungültige Frist prüft jetzt `run()` (Abbruch vor dem Lauschen) statt `newHandler`
- `docs/konfiguration.md`, `docs/mitglieder.md` – geänderte Löschfrist gilt erst nach Neustart von `vos-core`, ohne Neustart gilt die alte Frist weiter; Beschreibung von `invalid_chars` erweitert
Prüfungen: ./scripts/check – grün
Review-Punkte:
- Security 1 (Cf-Zeichen): behoben wie entschieden (Cf ablehnen außer ZWNJ/ZWJ, mindestens ein Buchstabe, Tabellentests)
- Security 2 (Doku Neustart): behoben in beiden Dokumenten
- Code 1 (doppelte Service-Konstruktion): behoben
- Code 2 (toter Pfad limit/offset): behoben
- Code 3 (AK 1 `>= 2`): unverändert, vom Menschen mit der Entscheidung abgenommen
Hinweise für Reviewer:
- Die bisher einzeln aufgezählten Bidi-Zeichen (U+061C, U+200E/F, U+202A–E, U+2066–9) gehören alle zu Cf und sind durch die Kategorie abgedeckt; die Einzelliste ist entfallen.
- Ein Name ohne Buchstaben (nur Ziffern, Satzzeichen, Symbole oder Kombinationszeichen) bekommt ebenfalls `invalid_chars` – kein neuer Code, damit Clients nichts Neues kennen müssen.
- Bekannte Grenze: Unsichtbare Zeichen, die Unicode als Buchstabe führt (z. B. U+3164 Hangul Filler, Kategorie Lo), erfüllen die Buchstabenregel. Nicht Teil der Entscheidung; ggf. Folgejob.
- Bestehende Datensätze werden nicht nachträglich geprüft; die Regel greift bei Anlegen und Ändern.

## Merge mit main
Commit: 8ff8c13 Merge branch 'main' into factory/kern-mitglieder-4769 (main bis 6d9db97, web-grundgeruest-d2b6)
Konflikt: nur `core/internal/server/server.go`; `server_test.go`, Konfiguration und Doku liefen automatisch zusammen.
Auflösung:
- Die naheliegende Kombination (`WithAPI`-Optionen + `mux.Handle("GET /", webui.Handler())`) lässt `http.ServeMux` beim Start mit einem Musterkonflikt abbrechen: „GET /“ passt auf weniger Methoden, „/api/v1/members/“ auf weniger Pfade, keins ist spezifischer (getestet, Panic in `TestWithAPI`).
- Daher wird die Oberfläche jetzt methodenlos unter `/` eingehängt, hinter `getOnly`, das alles außer GET/HEAD mit `405` und `Allow: GET, HEAD` beantwortet – wie vorher der Mux für „GET /“. `/api/v1/members…` und `GET /vos/health` sind spezifischer und gewinnen; alle Methoden gehen weiter an die Mitglieder-API (dort zuerst die Rechteprüfung).
- Unbekannte `/api`-Pfade: GET/HEAD → `404` aus `webui.reserved` (unverändert); andere Methoden → `405`, wie auf main vorher.
- Tests: `TestWithAPI` um DELETE, PROPFIND (gehen an die API), `/api`, `/api/`, HEAD/POST auf unbekannte `/api`-Pfade, POST `/`, POST `/vos/health`, SPA-Fallback `/mitglieder` (200 oder 503 ohne UI-Build, kein API-Aufruf) und PUT `/mitglieder` (405, Allow) erweitert; `TestNewHandlerDeniesAllMemberRequests` prüft zusätzlich `GET /api/v1/unknown` → 404 über das echte `newHandler`.
Prüfungen: ./scripts/check – grün (Go komplett; Web-Schritt übersprungen, weil `web/node_modules` im Worktree fehlt)
Aufgeräumt: `.cache/` entfernt, keine Build-Artefakte im Worktree.
