# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Nur die Test-Logger sind betroffen: `ReplaceAttr` steht ausschließlich in `_test.go`-Dateien (members/log_test.go, finanzen api/env_test.go, daily_test.go, inbox/fetch_test.go, imkerei api/env_test.go). Die Produktiv-Logger in server.go, fetch.go und ids.go bleiben unverändert.
- Ausgeblendete Felder: `time` (wird von slog selbst gesetzt) und `duration_ms`. Im Produktivcode wird `duration_ms` überall als `time.Since(..).Milliseconds()` geschrieben, also nur als int64 (finanzen api/server.go:497, inbox/fetch.go:276, inbox/ids.go:293/304, imkerei api/server.go:540). Darin kann keine Personenangabe landen. Ersetzt wird nur auf oberster Ebene (`len(groups)==0`), ein gleichnamiges Feld in einer Gruppe würde weiter geprüft.
- Imkerei: Die alte Regex `duration_ms=\d+` hat genau dieses Feld unkenntlich gemacht, auch innerhalb von Gruppen. Der feste Wert 0 im Test-Handler deckt dieselbe Stelle ab und ist mindestens so streng. Alle übrigen Logzeilen werden weiter vollständig nach `secretWords` durchsucht.
- ID-Ersetzung members/fields_test.go: Die zufällige Mitglieds-ID darf im Audit-Log und Log stehen. Der Audit-Eintrag wird vorher exakt gegen `want` geprüft, und log_test erwartet die ID ausdrücklich im Fehlerlog. Ersetzt wird nur der exakte ID-String, die Marker (`erika`, `4711`, `0815`, `1964`, `kaputt`) werden im übrigen Text weiter gesucht.
- ID-Ersetzung finanzen vos_test.go: Die Konto-ID gehört zum Export (`AccountID == a.ID` wird oben geprüft) und ist keine Personenkennung. IBAN-Fragment, Name, Marker und Rolle werden weiter im ganzen restlichen Body gesucht.
- Purge-Logzeile: Die erwartete Zahl der `=` sinkt von 4 auf 3, nur weil `time` wegfällt. Zusätzliche Felder fallen also weiter auf.
- web/finanzen/src/lib/return-focus.ts: Hier ändert sich nur die Fokussteuerung im DOM (useEffect statt setTimeout, Rückfall auf `#main h1`). Es gibt keine Netzwerkzugriffe, kein innerHTML, keine Speicherung und keine Nutzereingaben in Selektoren. Sicherheitlich unbedenklich.
- Keine neuen Abhängigkeiten. Die Versionsanhebung in module.json ist ohne Belang.
Urteil: OK
