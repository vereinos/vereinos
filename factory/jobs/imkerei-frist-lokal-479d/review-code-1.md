# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Web wie gewohnt übersprungen, pnpm/node_modules fehlt im Worktree)

## Befunde
Keine.

Stichproben, die ich geprüft habe:
- `cmd/imkerei/main.go`: `loadZone` lehnt `"Local"` vor `time.LoadLocation` ab (sonst würde `LoadLocation("Local")` host-abhängig `time.Local` liefern), Fehlermeldung enthält `VOS_TIMEZONE "<wert>"`, `run` lädt die Zone vor `store.Open` und bricht mit Exit 1 ab, `import _ "time/tzdata"` für das `scratch`-Image, Log-Zeile „listening“ trägt `zone=`.
- `internal/store/store.go`/`holds.go`: `Options.Location`, `DefaultZone = "Europe/Berlin"`, `holdEnd` rechnet Jahr und Ende in `loc`; alle Aufrufer (`holdAdministrations`, `holdAcquisitions`, `PurgeHolds`, sowie `apiaries.go`, `hives.go`, `members.go`, `split.go`) reichen konsequent `s.loc` durch – keine verbliebene Stelle mit hartcodiertem `time.UTC` in der Fristrechnung gefunden.
- Keine Migration, wie von der Spec gefordert: `TestHoldMovesOldEnd` belegt, dass ein alter UTC-Endwert beim nächsten `PurgeHolds` vor Fristende auf den neuen Wert (`...T23:00:00Z`) gezogen wird, ohne dass vorher gelöscht wird.
- `TestHoldEnd` deckt alle vier Spec-Fälle ab (Kriterium 1, inkl. Silvester- und Ablauf-Grenzfall mit `22:59:59Z`/`23:59:59Z`) und zusätzlich die UTC-Gegenprobe (Kriterium 2) über `Options{Location: time.UTC}`.
- `TestHolds` prüft Kriterium 3 wörtlich mit den Uhren `2031-12-31T22:59:59Z` (0 gelöscht) und `2031-12-31T23:00:00Z` (3 gelöscht); die vom Bauer-Agenten dokumentierte Abweichung (jüngster Eintrag einen Monat statt ein Jahr vor „jetzt“) ändert nichts am geprüften Verhalten und ist im build.md offen benannt.
- `TestConfigFromEnv`/`TestLoadZone` decken Kriterium 5 ab (Standard, `VOS_TIMEZONE=UTC`, Fehler bei `Mars/Olympus` und `Local`, Variable in der Meldung).
- `/vos/records` (`internal/api/vos.go`) und der zugehörige Test `TestVosInspections` in `inspections_test.go` prüfen, dass „(UTC)“ verschwunden ist und `Europe/Berlin`/`VOS_TIMEZONE` in de/en vorkommen (Kriterium 7); zusätzlich wird die Tabelle `medicine_record_holds` jetzt auch beim Löschen eines Volks erwartet (in `TestBoxes`), was zur geänderten Rechnung passt.
- README enthält `VOS_TIMEZONE` in der Umgebungstabelle, die lokale Frist unter „Sperre“ (inkl. UTC-Speicherung als Beispiel) und den Satz zum Extremfall der Korrektur des jüngsten Eintrags (Kriterium 8).
- Verbleibende „UTC“-Stellen im README (Status-Übergang `SCHEDULED`→`OVERDUE`, Fortschrittsanzeige) betreffen laut Spec ausdrücklich nicht im Umfang stehende Tagesgrenzen anderer Funktionen – korrekt unverändert gelassen.
- Modulgrenzen eingehalten: nur Standardbibliothek (`time`, `time/tzdata`), kein Kern-Paket importiert; Kommentare und Namen auf Englisch, Konventionen aus `CLAUDE.md` eingehalten.

Urteil: OK
