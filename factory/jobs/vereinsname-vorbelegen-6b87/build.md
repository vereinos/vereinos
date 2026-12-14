## Runde 1
Status: FERTIG
Commits: 038a4140 spenden: prefill the club name from the core, hint on difference
Geändert:
- `modules/spenden/internal/coredir/club.go` (neu): `ClubName(ctx)` nach Vorbild finanzen (Stand F11) – 2 s Zeitlimit, ETag-Cache `ClubMaxAge` 60 s, ein Abruf zugleich (`fetching` per `defer` zurückgesetzt, auch bei Panik), Pause `ClubRetryAfter` 3 s ab Ende des Abrufs, `404` = kein Name mit Pause `ClubMaxAge` und nur Debug-Log, Warnung höchstens alle `ClubWarnEvery` 10 min, Abbruch des Aufrufers ohne Pause/Warnung; eigene Konstanten, weil `RetryAfter` im Spenden-`coredir` die Register-Wiederholung meint. Nutzt das vorhandene `get` (404 über `statusError`).
- `modules/spenden/internal/coredir/coredir.go`: `Config.Logger` (nil = verwerfen), Feld `club`, Paketkommentar.
- `modules/spenden/internal/coredir/club_test.go` (neu): tabellengetrieben 200/Markup/""/404/500/401/kaputtes JSON/ohne Name/null/kein String/zu lang; Cache + 304; Pausen nach 404 und Fehler mit Abrufzähler; Zeitlimit; Pause ab Ende (Uhr läuft während des Abrufs); parallele Aufrufe = ein Abruf; Abbruch; `fetching`-Reset inkl. Panik; kein Log enthält den Namen.
- `modules/spenden/internal/fakecore/fakecore.go`: Route `GET /api/v1/module/club` mit `SetClubName`, `SetClubRoute` (404), `SetClubAnswer` (Status/Rumpf), `ClubCalls`, `HoldClub`; Vorgabe-Name `ClubName`.
- `modules/spenden/internal/api/{server,handlers}.go`: Route `GET /api/settings/core-club` (`spenden.einrichten`), immer `200 {"name": …|null}` (Name getrimmt, leer = null, ohne Directory null); `Directory` um `ClubName` erweitert.
- `modules/spenden/internal/api/coreclub_test.go` (neu), `api_test.go` (Route in `TestRights`), `env_test.go` (Logger am Directory, damit Log-Prüfungen greifen).
- `modules/spenden/cmd/spenden/main.go`: Logger an `coredir`.
- `web/spenden/src/api/hooks.ts`, `lib/api.ts`: `useCoreClub(enabled)` mit eigenem Key `['coreClub']` (nicht unter `settings`, damit Speichern den Kern nicht neu fragt), `retry: false`, Fehler → `null`, Name getrimmt.
- `web/spenden/src/pages/setup.tsx`: Vorbelegung einmalig, nur bei `settings.club_name === null` und leerem Feld, auch bei später Antwort; der Updater prüft das Feld erneut, eine Eingabe gewinnt immer. Hinweis „vorbelegt“, solange das Feld den übernommenen Namen hält. Kein `mutate`-Callback beteiligt (der Assistent speichert wie bisher über `api.putSettings` mit `await`).
- `web/spenden/src/pages/settings.tsx`: `ClubFields` bekommt `savedName` und `nameHint`, holt den Kern-Namen selbst (nur mit `spenden.einrichten`) und zeigt bei Abweichung (nach `trim`, exakt) den Hilfstext; Feld bleibt unverändert. Hinweise als `hint` von `Field` (Material-Token `text-on-surface-variant`, `aria-describedby`).
- `web/spenden/src/locales/{de,en}.json`: `settings.club.coreNameDiffers`, `setup.club.prefilled` – die in der Spec empfohlenen Wortlaute, nur in den Locale-Dateien.
- `web/spenden/src/coreclub.test.tsx` (neu), `test/fake-server.ts` (`coreClub`, Route mit Rechteprüfung).
- `web/e2e/flows/spenden/einrichtung.spec.ts`: nach dem Speichern sichtbarer Abweichungshinweis (Testkern heißt „Musterverein Testhausen e. V.“) + `vos.check`, damit axe/hell/dunkel/360 px den Hinweis sehen.
- `docs/konzept-spenden.md` (Tabelle 3.1 und Absatz unter „Einrichtung“), `docs/hilfe/{de,en}/spenden.md` (ein Satz unter Einstellungen), `modules/spenden/README.md` (Endpunkt), `modules/spenden/module.json` 2026.11.14 → 2026.11.15.
Prüfungen:
- `./scripts/check` – grün: `spenden test: Tests 448 passed (448)`, `# pass 78`, `# fail 0`, `# skipped 0`, `✓ all checks passed`.
- `./scripts/browsercheck --module spenden` – grün (Exit 0), 44/44 grün, Zeile: `Tests: 44 bestanden`.
- `go test -race -count=1 -run Club` in `golang:1` (CGO_ENABLED=1, `--network none`) für `coredir` und `api` – ok.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung von finanzen: `ClubRetryAfter` 3 s (wie finanzen `RetryAfter`), `ClubMaxAge` 60 s (wie finanzen `MaxAge`) als eigene Konstanten.
- Der Endpunkt trimmt den Kern-Namen und liefert für nur Leerzeichen `null`; die Oberfläche trimmt ebenfalls.
- Der Hinweis „vorbelegt“ verschwindet, sobald der Mensch den Namen ändert (er sagt dann nicht mehr die Wahrheit); bei leerem Feld nach Löschen wird nicht erneut vorbelegt (einmalig).
- Vorbelegung und Abweichung schließen sich aus (Vorbelegung nur ohne gespeicherten Namen); im Assistenten zeigt Schritt 1 bei gespeichertem, abweichendem Namen den Abweichungshinweis.
- Mensch-Prüfpunkte (Wortlaute) offen; Änderung nur in `de.json`/`en.json` (und die beiden Sätze in der Hilfe).
