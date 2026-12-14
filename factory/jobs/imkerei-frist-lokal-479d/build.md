## Runde 1
Status: FERTIG
Commits: 8f041f9 imkerei: medicine record hold ends in the club time zone
Geändert:
- `modules/imkerei/cmd/imkerei/main.go` – `VOS_TIMEZONE` (Standard `store.DefaultZone`), `loadZone` vor `store.Open` (Fehler bei ungültigem Namen und `Local`, Meldung `imkerei: VOS_TIMEZONE "<wert>": …`, Exit 1 über `run`), `zone=` in der Log-Zeile „listening“, `import _ "time/tzdata"`.
- `modules/imkerei/internal/store/store.go` – `DefaultZone = "Europe/Berlin"`, `Options.Location`, Zone im `Store` (`loc`), bei `nil` in `Open` geladen (Fehler ist Fehler von `Open`).
- `modules/imkerei/internal/store/holds.go` – `holdEnd` rechnet Jahr und Ende in der Zone; `holdAdministrations`/`holdAcquisitions` bekommen die Zone; `PurgeHolds` reicht `s.loc` durch; Kommentare „club time zone“.
- `modules/imkerei/internal/store/{apiaries,hives,split,members}.go` – Aufrufer reichen `s.loc` durch.
- `modules/imkerei/internal/api/vos.go` – Löschfrist in `/vos/records` de/en: Vereinszone statt „(UTC)“, mit `VOS_TIMEZONE`.
- `modules/imkerei/README.md` – Zeile `VOS_TIMEZONE` in „Umgebung“, eingebettete Zeitzonendaten unter „Image“, lokale Frist und UTC-Speicherung unter „Sperre“, Satz zur Korrektur des jüngsten Eintrags (Extremfall), Tabelle der Datenarten angepasst.
- Tests: `holds_test.go` (`TestHolds` und `TestHoldExtends` auf Berlin, `TestHoldEnd` mit Silvester-, UTC- und Grenzfällen, neu `TestHoldMovesOldEnd` für Kriterium 4), `members_test.go`/`inventory_test.go` (Fixtures `newShareFixtureIn`/`stockIn` mit Zone), `main_test.go` (`TestConfigFromEnv` mit Zone, neu `TestLoadZone`), `api/inventory_test.go` (Fristende in Berlin), `api/inspections_test.go` (Records-Text ohne „(UTC)“, mit Europe/Berlin und `VOS_TIMEZONE`).
Prüfungen: ./scripts/check – grün (Web übersprungen, pnpm/node_modules fehlt im Worktree). Manuell (Kriterium 6): Image gebaut; ohne `VOS_TIMEZONE` Log `zone":"Europe/Berlin"`, mit `America/New_York` startet es mit dieser Zone (eingebettetes tzdata), mit `Mars/Olympus` Exit 1 und `imkerei: VOS_TIMEZONE "Mars/Olympus": unknown time zone Mars/Olympus`. Testimage danach entfernt.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichungen von der Spec: keine inhaltlichen. In `TestHolds` liegt der jüngste Eintrag jetzt einen Monat statt ein Jahr vor „jetzt“ (2026 statt 2025), damit Kriterium 3 mit den Uhren `2031-12-31T22:59:59Z`/`23:00:00Z` wörtlich geprüft wird. Kriterium 2 wird als Fall in `TestHoldEnd` über `Open(…, Options{Location: time.UTC})` (Fixture `stockIn`) geprüft.
- Zusätzlich angepasst, was die Spec nicht nennt: `TestHoldOnErase` in `internal/api/inventory_test.go` erwartete das UTC-Ende (`2031-01-01T00:00Z`), jetzt `2030-12-31T23:00Z`; die Tabelle der Datenarten im README nannte ebenfalls „UTC“.
- `loadZone` lehnt `Local` vor `time.LoadLocation` ab, weil `LoadLocation("Local")` sonst `time.Local` liefert (im scratch-Image UTC, auf dem Host abhängig).
- Ein leeres `VOS_TIMEZONE` gilt wie fehlend (Standard), wie bei den übrigen Variablen über `or`.
