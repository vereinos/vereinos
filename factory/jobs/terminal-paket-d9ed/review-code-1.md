# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (keine Fails, keine übersprungenen Go-Tests; `web` wird mangels `pnpm install` übersprungen, das ist Umgebungssache und nicht Teil dieses Jobs)

## Befunde
– keine

## Anmerkungen (nicht befundwürdig)
- Die im Build-Protokoll dokumentierte Abweichung von Akzeptanzkriterium 2 (kein `t.Skip`-root-only-Test, sondern eine injizierte Naht `terminalManager.group`) ist vom Orchestrator ausdrücklich verlangt und im Diff nachvollziehbar sauber umgesetzt: `TestTerminalGroup/foreign group without setgid` deckt den 503-Pfad über die Naht ab (kein `docker run`, kein verbliebenes `<tid>/`, Log mit beiden Gruppen und Hinweis auf `systemd-tmpfiles`), `TestTerminalGroup/setgid` deckt den Erfolgsfall über das echte Dateisystem ab (ein Benutzer darf setgid auf seinem eigenen Ordner setzen, dafür ist kein root nötig), `TestTerminalGroup/group fails` deckt den 500-Fall bei fehlgeschlagener Gruppenabfrage ab. Das entspricht sinngemäß dem Akzeptanzkriterium 2.
- `ensureIngressDir`: Der Vergleich `fi.Mode().Perm() != ingressDirMode` ist korrekt, weil `Perm()` nur die unteren 9 Bit liefert und das setgid-Bit (`os.ModeSetgid`) ausklammert – ein vorhandener `02750`-Ordner wird dadurch nicht angefasst, ein `0700`-Ordner weiterhin auf `0750` gebracht. Deckt sich mit `TestIngressDirKeepsSetgid`.
- `checkGroup` wird nach `ensureIngressDir` und vor `docker run` aufgerufen; bei Fehlschlag greift das bestehende `defer` in `create`, das den Eintrag vergisst und das Verzeichnis per `discard` entfernt – kein verbliebenes `<tid>/`, kein hängender Docker-Aufruf. Das erfüllte Akzeptanzkriterium 2 wurde im Test geprüft (`len(f.d.runs) != 0`, `os.ReadDir(f.root)`, `len(f.m.open) != 0`).
- Ein Fehler der Gruppenabfrage selbst führt zu `500 internal` statt `503 terminal_unavailable` (kein `%w: errTerminalUnavailable`-Wrap) – sinnvoll begründet im Build-Protokoll: das ist kein erwarteter Konfigurationsfall.
- `packaging/tmpfiles.conf` und `packaging_test.go` verlangen beide neuen Zeilen wörtlich; `socket_other.go`/`socket_unix.go` trennen die Unix-spezifische Gruppenabfrage sauber vom plattformneutralen No-op (-1), passend zu den Build-Konstraints der bestehenden Datei.
- Dokumentation (`docs/terminal.md`, `docs/supervisor.md`, `docs/installation.md`, `docs/abnahme-debian-vm.md`) wurde konsistent an das neue Verhalten angepasst; keine veralteten Aussagen zur alten Gruppenvererbung gefunden.
- Keine unnötigen Abhängigkeiten, keine Polling-Schleifen zusätzlich eingeführt, keine personenbezogenen Daten in der neuen Fehlermeldung (nur Pfade und Gruppen-IDs).
- Akzeptanzkriterium 5 (Test auf echter VM) ist laut Build-Protokoll bewusst nicht automatisiert geprüft worden (VM durfte nicht dauerhaft verändert werden); das ist im Umfang der Spec ausdrücklich als „nicht im Umfang“ für `./scripts/check“ vermerkt und wird in der VM-Abnahme (Schritt 7, Punkt 5) nachgeholt.

Urteil: OK
