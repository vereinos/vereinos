# Finanzen F11: kurze Zeitlimits beim Kern für Rollen und Abteilungen

## Ziel
Hängt der Kern, ohne die Verbindung abzulehnen, warten heute Anfragen einer Teilkasse (jede Route mit `partialFiltered`, `GET /api/me`) sowie die Einrichtungsseiten bis zu 10–15 s, und nach einem abgebrochenen Aufruf holen die Wartenden nacheinander selbst ab. Danach verzögert ein hängender Kern jede Anfrage höchstens um ein kurzes, dokumentiertes Limit. Anschließend kommt eine klare Antwort (503 `core_unavailable`). Ohne Rollenauskunft gibt es weiter keine Teilkassen-Rechte (fail-closed).

## Umfang
- `modules/finanzen/internal/coredir/coredir.go`
  - Neue Konstante `CoreTimeout = 3 * time.Second` und `Config.Timeout` (0 → `CoreTimeout`, nur für Tests kleiner). Begründung: Der Kern läuft auf demselben Rechner und antwortet sonst in Millisekunden. 3 s liegt weit darüber und gleicht Lastspitzen auf kleiner Hardware aus. Es bleibt aber unter der Geduld eines Menschen und unter 10/15 s des HTTP-Clients. Ein fälschliches 503 kostet bei Rechten mehr als beim Vereinsnamen, deshalb gilt hier 1 s mehr als `ClubTimeout` (2 s).
  - `RolesOf` mit gemeinsamem, vom Aufrufer gelöstem Abruf: Wer den Abruf startet, startet ihn in einer Goroutine mit `context.WithTimeout(context.WithoutCancel(ctx), Timeout)`. Alle Aufrufer, auch der Starter, warten per `select` auf `done` oder auf ihr eigenes ctx. Der Abruf setzt unter `mu` entweder `holders/etag/checked` oder `failed = Now()` **nach** dem Abruf, also mit der Pause `RetryAfter` ab dem Ende. Danach schließt er `done`. Wartende lesen nach `done` den Zustand einmal. Ist er weder frisch noch gescheitert, gilt `ErrUnavailable`, ohne Schleife und ohne eigenen Abruf. Ein abgebrochenes ctx eines Aufrufers beendet nur dessen Warten, der gemeinsame Abruf läuft weiter. Die Goroutine lebt höchstens `Timeout`.
  - Ablauf des eigenen Limits zählt als Fehler des Kerns (Pause `RetryAfter`). Der Abbruch eines Aufrufers zählt nicht, weil er den Abruf gar nicht mehr abbricht.
  - Frische-Grenze (Sicherheit): Ein Stand gilt höchstens `MaxAge` (60 s) ab **Beginn** des Abrufs, der ihn geholt oder per 304 bestätigt hat. Das bleibt wie heute und ist konservativ. Nach Ablauf wartet jeder Aufrufer auf den laufenden Abruf, begrenzt durch `Timeout`. Scheitert dieser, gilt `ErrUnavailable` und **nie** der alte Stand. Kein „stale-while-revalidate“ über die Frist hinaus. Begründung: Nimmt der Verein jemandem die Rolle (z. B. nach einem Vorfall), wirkt das spätestens nach 60 s + `Timeout`. Ein hängender oder gezielt gestörter Kern darf diese Frist nicht verlängern. Innerhalb der Frist wird gar nicht gefragt, ein vorgezogenes Nachladen ist nicht nötig.
  - `RoleKnown`, `Roles`, `Departments` (und damit `DepartmentIDs`): `get` begrenzt jeden Abruf mit `Timeout`. Ein Abruf je Aufruf, ohne Teilen: Das sind seltene Einrichtungsseiten mit eigenem Recht.
  - Paketkommentar und Kommentare von `RolesOf`/`RetryAfter` nennen das Limit und die Frische-Grenze.
- `modules/finanzen/internal/coredir/club.go`: `failed` = `c.cfg.Now()` nach dem Abruf (Pause ab Ende). `fetching = false` wird per `defer` unter `mu` gesetzt. `checked` bleibt der Beginn. Sonst bleibt alles wie bisher, also auch „Wartende bekommen sofort den letzten Stand oder ""“.
- `modules/finanzen/internal/api/server.go` u. a.: `coreCheckLimit` (10 s) entfällt, das Limit liegt in `coredir`. `subCashScope`, `checkRole`, `checkDepartment`, `listRoles`, `listDepartments` geben `r.Context()` direkt weiter. Routen mit vollem Recht (`whole`) fragen den Kern weiterhin nicht nach Rollen.
- `modules/finanzen/internal/fakecore/fakecore.go`: `HoldRoles()` und `HoldDepartments()` wie `HoldClub()` (Rückgabe `release`).
- Tests in `coredir/coredir_test.go`, `coredir/club_test.go` und `api/subcash_test.go`. Uhr über `Config.Now`, Limit über `Config.Timeout` (z. B. 200 ms). Bei echten Wartezeiten gelten großzügige Grenzen (Limit + 1 s).
- Der Fehlertext existiert bereits (`web/finanzen/src/locales/*.json`, `error.code.core_unavailable`: „VereinOS antwortet gerade nicht. … bitte gleich noch einmal.“). Daher keine Oberflächenänderung.
- Version finanzen: von 2026.11.33 auf die nächste freie Version nach dem Merge mit main (F4c-v läuft parallel).

## Nicht im Umfang
- Erinnerungslauf `internal/daily`: Er ruft `coredir` nicht auf (nur Store und Notifier), deshalb ändert sich hier nichts. Zeitlimits des Notifiers sind ein eigenes Thema.
- Zeitlimits des HTTP-Clients in `cmd/finanzen/main.go` (bleiben als äußere Grenze), Rollen-Cache für `Roles`/`RoleKnown`, Parallelisierung von `ClubName` und `RolesOf` in `/api/me`.
- Andere Module (spenden, beitraege) mit ähnlichen Abrufen.

## Akzeptanzkriterien
1. `RolesOf` mit hängendem Fake-Kern (`HoldRoles`) und `Timeout` 200 ms endet nach höchstens Limit + 1 s mit `ErrUnavailable`. Ein weiterer Aufruf innerhalb von `RetryAfter` (Testuhr, gemessen ab Ende des Abrufs) fragt den Kern nicht (`RoleCalls` unverändert). Ein Test prüft `CoreTimeout == 3s`.
2. Gleichzeitig: 20 Goroutinen rufen `RolesOf` während eines gehaltenen Abrufs. Nach `release` bekommen alle dieselben Rollen und `RoleCalls` steigt um genau 1. Bleibt der Abruf über das Limit hängen, enden alle nach höchstens Limit + 1 s mit `ErrUnavailable`, und es bleibt bei genau einem Abruf.
3. Abgebrochenes ctx: Bricht der Aufrufer, der den Abruf gestartet hat, sein ctx ab, kehrt er sofort mit `ErrUnavailable` zurück. Ein zweiter, wartender Aufrufer bekommt nach `release` das Ergebnis desselben Abrufs (`RoleCalls` +1, kein serielles Nachholen).
4. Frische-Grenze: Erfolgreicher Stand bei t0. Die Testuhr steht auf t0 + `MaxAge` + 1 s, der Kern hängt. Dann liefern alle Aufrufe (auch gleichzeitige) `ErrUnavailable` und nie die alten Rollen. Bei t0 + `MaxAge` − 1 s kommt der alte Stand ohne Abruf.
5. `Roles`, `RoleKnown` und `Departments` enden bei hängendem Kern nach höchstens Limit + 1 s mit `ErrUnavailable`. `GET /api/roles` und `GET /api/departments` antworten dann mit 503 `core_unavailable`.
6. API mit hängendem Kern: Eine Teilkassen-Sitzung bekommt auf `GET /api/accounts` nach höchstens Limit + 1 s 503 `core_unavailable`. Eine Sitzung mit vollem Recht bekommt dieselbe Route sofort (< 500 ms) mit 200, ohne Rollenabruf. `GET /api/me` der Teilkassen-Sitzung antwortet mit 200 ohne `sub_cash`.
7. `ClubName`: Nach einem Abruf, der am Limit scheitert, beginnt die Pause `RetryAfter` am Ende des Abrufs (Testuhr rückt während des Abrufs vor). `fetching` wird in jedem Pfad über `defer` zurückgesetzt. Die bestehenden Club-Tests bleiben grün.
8. `./scripts/check` ist grün. `coreCheckLimit` kommt im Code nicht mehr vor. Die Version von finanzen ist erhöht.

## Sicherheit & Datenschutz
- Fail-closed bleibt: Ohne gültige Rollenauskunft (Fehler, Zeitüberschreitung, Frist abgelaufen) gibt es keine Teilkassen-Rechte und 503. Ein leerer Rollensatz wird nie als Ersatz für „unbekannt“ geliefert.
- Entzogene Rollen wirken spätestens nach `MaxAge` + `CoreTimeout` (≤ 63 s), unabhängig vom Zustand des Kerns.
- Der gelöste Abruf trägt keine Werte über `Timeout` hinaus. Rolleninhaber bleiben nur im Speicher, wie heute. Keine Namen oder Inhaber im Log.
- Modulgrenze: nur Kern-API (`/api/v1/module/roles`, `/departments`, `/club`), keine neue Abhängigkeit.

## Vorbild
Muster von `golang.org/x/sync/singleflight` (`DoChan`: ein Abruf, alle warten, Aufrufer kann aufgeben), von Hand mit Standardbibliothek. Neue Abhängigkeit gibt es nicht. Der Entwurf ist bewusst so klein, dass er ohne `-race` durch Lesen prüfbar ist: ein Mutex, ein `done`-Kanal, Zustand nur unter `mu`.

## Später
- Gleiches Muster für spenden/beitraege, falls dort Rollen oder Abteilungen beim Kern abgefragt werden.
- `/api/me`: Vereinsname und Rollen parallel abrufen (heute im schlimmsten Fall 2 s + 3 s).
