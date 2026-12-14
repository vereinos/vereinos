## Runde 1
Status: FERTIG
Commits: 131bf34 Export club events and add the vos export command
Geändert:
- `core/internal/calendar/ics.go` – Schreiber auf `io.Writer` umgestellt und als `ICS` (Begin/Event/End, `ICSFields`) exportiert; `writeICS` des Abo-Feeds nutzt ihn unverändert; `inLang` → `InLang`.
- `core/internal/calendar/ics_test.go`, `testdata/feed-{de,en}.ics` – Golden-Test: Dateien vor dem Umbau mit dem alten Schreiber erzeugt (`-update`), nach dem Umbau byte-gleich.
- `.gitattributes` – `*.ics -text`, sonst würde `eol=lf` die CRLF der Golden-Dateien zerstören.
- `core/internal/calendar/club.go` (+Test) – `ClubEvents(ctx, konto, seitengröße, fn)` und `CountClubEvents`: nur `audience='all'`, `visibleSources`, aktives Konto; zeitgebundene und ganztägige Termine je seitenweise gelesen und nach Beginn (Mitternacht Berlin, ganztägig zuerst, dann ID) zusammengeführt; relative URL wird absolut.
- `core/internal/calendar/calendar.go` – Sortierung als `compareEvents` herausgezogen (geteilt von `list` und `ClubEvents`).
- `core/internal/clubexport/*` – Art `calendar` (ohne Recht, `Lang`), Format `ics` (Pflichtspalten title/start/end), Parameter `lang`, `CalendarSource`-Interface, `eventRow` (Berlin-Zeit, ganztägiges Ende inklusiv, JSON RFC 3339), ICS-Adapter, `GET /kinds`, `NewHandler(s, id, authz)`; `count()` hält die Rollenliste in der Anfrage (einmal lesen); Kommentar in `checkColumns`; Tab als CSV-Trennzeichen (für die CLI).
- `core/cmd/vos-core/clubexport_wiring.go` – Kalender und Identifier verdrahtet (Kalender optional, weil der Schreibtisch vor dem Kalender gebaut wird).
- `core/cmd/vos/export.go`, `client.go` (`stream`), `main.go` – `vos export`, Ctrl+C über `signal.NotifyContext`, Usage; Reauth-Texte allgemein („This command needs…“, „nothing was done“).
- `core/internal/records/records.go` – `export_wizard` nennt Vereinstermine (nur die vier Text-Zeilen des Eintrags).
- `web/app` – Art „Vereinstermine“ ohne Recht, `ics` nur dort, `lang` = Oberflächensprache (de, sonst en), iCalendar ergänzt fehlende Pflichtspalten; Texte de+en; Verwaltungs-Hinweis aktualisiert.
- `web/e2e/flows/core/export.spec.ts` – Browserablauf um Vereinstermine/iCalendar erweitert.
- Doku: `docs/export.md`, `docs/datenschutz/export.md`, `docs/datenschutz/pruefprotokoll.md`, `docs/kalender.md`, `docs/cli.md`.
- Testhilfen: `clubexport/helpers_test.go` (echter `calendar.Service`, zählende Rollenquelle), `clubimport/*_test.go` (neue Signaturen).
Prüfungen: ./scripts/check – grün (Log `.cache/check.log`); ./scripts/browsercheck --core – grün, 40/40, Exit 0 (`.cache/browsercheck/20261109T110345Z`).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Akzeptanzkriterien 1–8, 10 in `clubexport/calendar_test.go` und `calendar/club_test.go`, 9 in `vos/export_test.go`, 11 in `admin-export.test.tsx`. **AK 12 (Thunderbird/Google-Import, LibreOffice) ist manuell und nicht ausgeführt.**
- Abweichung vom Spec-Beispiel: statt `ClubEvents(ctx, accountID, limit, offset)` ein Callback mit Seitengröße, weil zeitgebundene und ganztägige Termine nur so exakt nach Beginn (Zeitzone) sortiert seitenweise zu lesen sind (Offset über eine gemischte Sortierung bräuchte die Berlin-Umrechnung in SQL).
- Termine können laut Modul-Validierung keine Zeilenumbrüche enthalten; das Maskieren von Zeilenumbrüchen in ICS prüfen die bestehenden Tests `TestEscapeAndFold` und der Golden-Test.
- JSON: `end` ganztägiger Termine ebenfalls inklusiv (wie CSV/XLSX), leere `location`/`description`/`url` sind `null`.
- `lang` in der Oberfläche: andere Oberflächensprachen als de senden `en`, weil der Kern nur de|en annimmt (sonst 400).
- `--sep tab`: dafür akzeptiert der Kern jetzt `\t` als Trennzeichen (auch im Assistenten-Stand gültig; die Oberfläche bietet es nicht an).
- `NewHandler` hat eine neue Signatur; `records.go` wird parallel von ki-gateway geändert (andere Stelle, Merge sollte glatt gehen).
