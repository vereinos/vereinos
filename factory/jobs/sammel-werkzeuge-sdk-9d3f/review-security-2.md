# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (`help` nach Unterbefehl, supervisor.go) behoben: `Main` fängt nach einem Befehl nur noch `-h`/`--help` ab (`isFlagHelp`), das bloße `help` nur als einziges Argument. `stop help`, `start help`, `remove help` landen wieder bei der Befehlsfunktion; `TestModuleNamedHelp` belegt mit installiertem Modul `help`, dass Stopp (`stop vos-help …`), Start (ein `up`) und Entfernen (`down`, `state.json` weg) tatsächlich ausgeführt werden, Exit 0 nur nach erfolgter Aktion.
- `manifest.ReservedIDs` unverändert; keine Änderung an Docker-, Pfad-, Rechte- oder Verzeichnisprüfung im Supervisor (nur Befehlsauswahl). `list help` endet jetzt mit Exit 2 statt stiller Hilfe.
- CLI `vos`: gleiche Regel; `help` nach einem Befehl wird als Argument behandelt und führt nicht zu einer Aktion mit Exit 0 (`members help`, `version help` → unknown command, `login help` → Argumentfehler, alle Exit 2). Keine Änderung an Authentifizierung, Token-Handling oder `baseURL`-Prüfung.
- Neue Fehlermeldungen (`unknownCommand`, `missing subcommand`, `missing file`) geben Benutzereingaben nur über `%q` aus (keine Steuerzeichen-Injection ins Terminal); volle Hilfe ist statischer Text, keine Interna.
- `CONTRIBUTING.md` beschreibt die neue Regel samt Begründung korrekt.
- Keine neuen Abhängigkeiten.
- Tests: `go test ./core/cmd/vos ./core/internal/supervisor` grün.
- Hinweis `vos-core module-health help` (gleiche Form, nur lesend): außerhalb des Umfangs, laut Auftrag als Backlog-Eintrag vorgesehen.

Urteil: OK
