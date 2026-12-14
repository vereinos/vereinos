# Spenden: kurze Zeitlimits beim Kern, ein gemeinsamer Registerabruf

## Ziel
Hängt der Kern, ohne die Verbindung abzulehnen, warten Anfragen an spenden heute bis zu 10 s (`coreCheckLimit`). Beim Register kommt hinzu, dass `refresh` unter `c.mu` läuft. Wartende hängen dann am Mutex, können nicht aufgeben und holen danach nacheinander selbst ab. Danach verzögert ein hängender Kern jede Anfrage höchstens um ein kurzes, dokumentiertes Limit, gleichzeitige Anfragen teilen sich einen Abruf, und ohne Auskunft wird weiter abgelehnt (fail-closed).

## Umfang
- `modules/spenden/internal/coredir/coredir.go` (Muster aus finanzen F11, Commit 9ef1c6a4, im Modul nachgebaut, nichts geteilt; `sdk/` hat dafür keinen Platz):
  - `CoreTimeout = 3 * time.Second` und `Config.Timeout` (0 → `CoreTimeout`, nur Tests setzen weniger). `get` begrenzt **jede** HTTP-Anfrage an den Kern damit (Rollen, Registerseite, Adressen-Batch). Ein ganzer Registerabruf über mehrere Seiten ist zusätzlich durch `RegisterTimeout = 10 * time.Second` begrenzt, damit ein langsamer Kern Seite für Seite nicht ewig bindet.
  - Ein gemeinsamer Registerabruf `refreshRegister` (Goroutine, `context.WithoutCancel(ctx)` + `RegisterTimeout`, `done`-Kanal, Zustand nur unter `mu`, **kein** Netzaufruf unter `mu`). `Members`, `MemberKnown`, `MemberOfSub` und `AccountOf` warten per `select` auf `done` oder ihr eigenes ctx und lesen danach den Zustand einmal, ohne Schleife und ohne eigenen Abruf. Wer aufgibt, bricht den Abruf nicht ab.
  - Pause nach Fehlschlag: `FailRetryAfter = 3 * time.Second` ab **Ende** des Abrufs. In dieser Zeit wird der Kern nicht gefragt. `MemberOfSub`/`AccountOf` liefern sofort `ErrUnavailable`. `Members`/`MemberKnown` antworten wie bisher aus dem Cache, sofern `failed()` es erlaubt (Ausfall < `StaleFor`), sonst `ErrUnavailable`. Die Pause gilt nicht für die Nachfrage nach einem fehlenden Pseudonym (`RetryAfter`, 2 s), die bleibt wie sie ist.
  - Frische (Sicherheit): `fetched`/`ok` zählen ab **Beginn** des Abrufs, der das Register geholt hat (bisher ab Ende). Für `MemberOfSub` und `AccountOf` überbrückt nie ein älterer Stand einen Ausfall.
  - `ForgetMember` (aus `/vos/erase`) verwirft den Cache **und** das Ergebnis eines gerade laufenden Abrufs (Generationszähler). Ein Abruf, der vor dem Löschen begann, darf das gelöschte Mitglied nicht zurückschreiben. Wartende bekommen dann `ErrUnavailable`. Der nächste Aufruf startet einen neuen Abruf.
  - `recover` in `refreshRegister`: Eine Panik zählt als Fehlschlag (mit Pause). Sie setzt in jedem Pfad den Zustand zurück, gibt den Abruf frei, schließt `done` und loggt nur Typ (`%T`) und `debug.Stack()`, nie den Wert.
  - `RoleKnown` und `Addresses`: ein Abruf je Aufruf ohne Teilen, begrenzt durch `get`. Bei `Addresses` gilt das Limit je Batch, und nach dem ersten Fehler wird wie bisher abgebrochen. `ClubName` bleibt (hat schon `ClubTimeout`, Pause ab Ende).
  - Paketkommentar und Kommentare der Konstanten nennen die Limits.
- `modules/spenden/internal/api`: `coreCheckLimit` entfällt (`server.go`). `listMembers`, `checkMember`, `erasedMeanwhile` (donors.go), `memberOf` (mine.go), `plan` (imports.go), `checkRole` (handlers.go), `coreAddresses` und `memberNames` (receipts.go) geben ihr ctx direkt weiter. Statuscodes und Fehlercodes bleiben unverändert (`503 core_unavailable`).
- `modules/spenden/internal/fakecore/fakecore.go`: `HoldRegister()` und `HoldRoles()` wie `HoldClub()` (Rückgabe `release`). Gezählt wird über die vorhandenen `RegisterFetches()` und einen neuen Zähler `RoleCalls()`.
- Tests tabellengetrieben in `coredir/coredir_test.go` und `api/*_test.go`. Uhr über `Config.Now`, Limit über `Config.Timeout` (z. B. 200 ms). Echte Wartezeiten mit großzügigen Grenzen (Limit + 1 s).
- README spenden (Abschnitt Meine Spenden/Kern): Limit 3 s, Pause 3 s, gemeinsamer Abruf, Frische ab Beginn. `docs/datenschutz/spenden.md` nur, wenn sich dort eine Aussage ändert (30 s/15 min bleiben).
- Version spenden in `module.json`: 2026.11.15 → **2026.11.16**.

## Nicht im Umfang
- `receiptmail.lookupLimit` (10 s) bleibt als äußere Grenze des Mail-Workers. `AccountOf` endet jetzt vorher.
- Zeitlimits des HTTP-Clients in `cmd/spenden/main.go` (bleiben äußere Grenze), Rollen-Cache für `RoleKnown`, Änderungen an `ClubName`.
- Andere Module (beitraege u. a.), gemeinsames Paket in `sdk/`.
- Oberfläche, Migration, neuer Vertrag.

## Akzeptanzkriterien
1. Tabellengetrieben für `Members`, `MemberKnown`, `MemberOfSub` und `AccountOf` mit hängendem Fake-Kern (`HoldRegister`) und `Timeout` 200 ms, ohne Cache: Jeder Aufruf endet nach höchstens Limit + 1 s mit `ErrUnavailable`. Ein weiterer Aufruf innerhalb von `FailRetryAfter` (Testuhr, ab Ende des Abrufs) erhöht `RegisterFetches()` nicht. Ein Test prüft `CoreTimeout == 3s`, und dass `Config{}` dieses Limit hat.
2. Gleichzeitig: 20 Goroutinen rufen gemischt die vier Methoden während eines gehaltenen Abrufs. Nach `release` bekommen alle das Ergebnis desselben Abrufs und `RegisterFetches()` steigt um genau 1. Bleibt der Abruf über das Limit hängen, enden alle nach höchstens Limit + 1 s mit `ErrUnavailable`, und es bleibt bei genau einem Abruf. Bei 200 aufgebenden Aufrufern (ctx abgebrochen) bleibt es ebenfalls bei einem Abruf, und keine Goroutine bleibt übrig (nach dem Muster `TestRolesOfManyGiveUp`/`waitRoleCalls`).
3. Fail-closed: Das Register wurde erfolgreich bei t0 geholt, die Testuhr steht auf t0 + `FreshFor` + 1 s, der Kern hängt. Dann liefern `MemberOfSub` und `AccountOf` `ErrUnavailable` und nie den alten Stand, `Members` liefert den alten Stand (Ausfall < `StaleFor`). Bei 401/403 wird der Cache sofort verworfen, wie bisher.
4. Panik im Abruf (Transport, der beim ersten Request paniziert): Der Aufruf liefert `ErrUnavailable` und das Modul lebt weiter. Der Abruf ist freigegeben. Das Log enthält `type=string`, `stack=` und `refreshRegister`, aber nicht den Panikwert. Nach `FailRetryAfter` liefert ein neuer Aufruf das Register.
5. `ForgetMember` während eines gehaltenen Abrufs: Nach `release` enthält der Cache das Ergebnis dieses Abrufs nicht, und der nächste `MemberKnown` fragt den Kern neu (`RegisterFetches()` +1).
6. `RoleKnown` und `Addresses` enden bei hängendem Kern (`HoldRoles` bzw. gehaltene Adressroute) nach höchstens Limit + 1 s mit `ErrUnavailable`.
7. API mit hängendem Kern (Limit 200 ms), tabellengetrieben: `GET /api/members`, `GET /api/my`, `POST /api/my/receipts/{id}/copy`, `POST /api/donors` (Mitglied) und `PUT /api/settings` (mit `notify_role`) antworten nach höchstens Limit + 1 s mit `503 core_unavailable`, nie mit 200/201 aus altem oder fehlendem Stand. `GET /api/me` ohne Modulrecht liefert 503, mit Recht 200 und `self: false`.
8. `./scripts/check` ist grün. `coreCheckLimit` kommt in `modules/spenden` nicht mehr vor. Die Version von spenden ist 2026.11.16.

## Sicherheit & Datenschutz
- Betroffene Routen (alle lehnen im Fehlerfall ab, kein fail-open):
  - Zuordnung Konto → Mitglied: `GET /api/me` (`self`), `GET /api/my`, `POST /api/my/receipts/{id}/copy`. Ohne frisches Register gilt 503 bzw. `self: false`.
  - Mitgliedsprüfung: `GET /api/members`, `POST /api/donors`, `PUT /api/donors/{id}`, `POST /api/imports/preview`, `POST /api/imports`.
  - Rollenprüfung `notify_role` bei `PUT /api/settings`: Ohne Auskunft gilt 503, es wird nichts gespeichert.
  - Namen und Anschriften: Bestätigungs-, Lauf- und Nachweis-Routen mit Mitgliedern. Ohne Namen gilt 503, ohne Kern-Anschrift wie bisher die Anschrift von Hand oder `409 address_missing`.
  - Mail-Worker (`AccountOf`): Ohne Auskunft wird nichts versendet, die Mail wartet.
- `erasedMeanwhile` bleibt bewusst „nur ein klares Nein zählt“. Das ist kein Rechte-Entscheid, sondern ein Nachlöschen.
- Ein gelöschtes Mitglied wird durch einen laufenden Abruf nicht wieder in den Cache geschrieben (AK 5).
- Register, `sub`-Zuordnung und Anschriften bleiben nur im Speicher. Die gelöste Goroutine lebt höchstens `RegisterTimeout`. Im Log stehen keine Pseudonyme, `sub`, Namen, URLs mit Cursor oder Panikwerte.
- Modulgrenze: nur die Kern-API (`/api/v1/module/roles`, `/register`, `/addresses`, `/club`). Kein Import aus `modules/finanzen`, keine neue Abhängigkeit.

## Vorbild
finanzen F11 (`modules/finanzen/internal/coredir/coredir.go`: `CoreTimeout`, `refreshHolders`, `recover` mit Typ und Stack). Das Muster entspricht `singleflight.DoChan`, umgesetzt von Hand mit der Standardbibliothek: ein Mutex, ein `done`-Kanal, Zustand nur unter `mu`.

## Später
- Register vorab im Hintergrund nachladen, bevor `FreshFor` abläuft, damit `/api/my` seltener wartet.
- Gleiches Muster für beitraege und weitere Module mit Abrufen beim Kern.
