# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Produktiver Go-Code unverändert: Der Diff ändert nur `core/cmd/vos-testcore/*` sowie die Tests `modules/finanzen/internal/api/subcash_test.go` und `docs/hilfe/hilfe_test.go`. `server.go` mit der Routentabelle und `scope.go` mit `subCashScope` sind unberührt. `TestSubCash*` und `TestPartialTable` laufen grün.
- Testkern nicht in Release oder Paket: `scripts/release` und `packaging/` nennen `vos-testcore` nicht. `packaging_test.go` (Prüfung ab Zeile 622) stellt das sicher und läuft grün. Gebaut wird der Testkern nur über das eigene Dockerfile der Browserprüfung.
- Testkern-Flag `-mixed-rights`: Jedes Recht wird gegen `provides.rights` geprüft, `core.admin` lässt den Start scheitern (`TestRunMixedRights`). Ohne das Flag hat Lea keine Rechte und keine Rolle. `rolesOf` kopiert die Rollenliste und lässt die globale `roles` unverändert. Kai behält genau `-partial-rights`.
- Allein der Server entscheidet: Lese-Routen mit `RightRead` gelten für die Mischform vereinsweit. Das deckt `finanzen.lesen` ohnehin, die Oberfläche zeigt also nichts zusätzlich an. Schreib-, Zähl- und Entwurfs-Routen (`RightBook` + `partialFiltered`) laufen über `subCashScope`. Der erweiterte Go-Test hält fest: Entwürfe nur eigene, Storno und Zählvorschau fremder Konten `404`, Zählliste fremder Barkasse `200`.
- Keine Rechte aus Client-Zustand abgeleitet, die mehr fremde Daten zeigen: `permissionsOf` verengt nur. `bookAccounts`/`mayBook` blenden Aktionen aus. `read`, `close`, `confirm`, `audit` und `setup` sind unverändert, die Mischform ist kein `subCash`, `/audit` bleibt „kein Zugriff“. URL-Parameter (`?account=`, `?draft=`) erweitern nichts: Ein fremdes Konto fällt auf eine eigene Kasse zurück, ein fremdes Gegenkonto im Entwurf wird geleert.
- Fail-closed: Fehlt `sub_cash`, ist `bookAccounts` gleich `[]` und `book` gleich `false`, nie `'all'` (Vitest-Tabelle in `lib/rights.test.ts`). Das Kassenbuch zeigt dann die Meldung mit „Erneut versuchen“, das nur `/api/me` neu lädt.
- Reine Teilkasse (Kai): Lese-Routen bleiben serverseitig gefiltert. `book` verlangt jetzt mindestens eine eigene Kasse, die Oberfläche wird also strenger, nicht weiter. Neu ist nur der Storno-Hinweis bei Umbuchungen. Lesen + buchen ergibt `'all'` wie bisher, auch mit zusätzlicher Teilkasse.
- Storno von Umbuchungen: Die Oberfläche bietet ihn auf eigenen Kassen an. Der Server prüft beide Hälften des Paars und antwortet mit `404`, die Oberfläche zeigt dazu nur einen Text. Das ist kein Datenleck, denn die Gegenbuchung ist mit `finanzen.lesen` ohnehin lesbar.
- Personendaten und Logs: keine neuen Datenarten und keine neuen Logs. `account_ids` sind keine Personendaten. Lea ist erfunden und existiert nur im Testkern bzw. im e2e-Ablauf.
- Lieferkette: keine neuen Abhängigkeiten (Go und pnpm unverändert).
- Fake-Server (nur Tests): bildet F3b für die Mischform nach, kein Einfluss auf das Produkt.

Urteil: OK
