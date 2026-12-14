## Runde 1
Status: FERTIG
Commits: 7246042 Keep setgid on terminal and ingress dirs so vos-core can bind
Geändert:
- `packaging/tmpfiles.conf`: zwei `d`-Zeilen für `/run/vereinos-supervisor/ingress` und `/terminal` (2750, `vereinos-supervisor:vereinos`), damit `<id>/` und `<tid>/` die Gruppe `vereinos` erben; `postinst` repariert damit auch bei einem Update.
- `core/internal/supervisor/ingress.go`: `ensureIngressDir` chmoddet den Elternordner nur noch, wenn `Perm() != 0750`; ein vorhandenes setgid-Bit bleibt. Kommentar angepasst.
- `core/internal/supervisor/socket_unix.go` / `socket_other.go`: `pathGroup` (Gruppe per `Lstat`/`Stat_t`; außerhalb Unix -1 als No-op).
- `core/internal/supervisor/terminal.go`: neues Feld `group func(string) (int, error)` (Naht, Standard `pathGroup`) und `checkGroup` in `create` nach `ensureIngressDir`, vor `docker run`; bei Abweichung `errTerminalUnavailable` mit Pfad, beiden GIDs und dem Hinweis auf setgid / `systemd-tmpfiles --create vereinos.conf`.
- `core/internal/supervisor/ingress_test.go`: `TestIngressDirKeepsSetgid` (02750 bleibt mit setgid, `<id>/` hat die Gruppe des Elternordners; 0700 wird 0750).
- `core/internal/supervisor/terminal_test.go`: `TestTerminalGroup` – fremde Gruppe ohne setgid → 503 `terminal_unavailable`, kein `docker run`, kein `<tid>/`, nichts offen, Log nennt Gruppen und setgid; Fehler der Gruppenabfrage → 500 ohne `docker run`; echtes `02750` auf `<root>` → Terminal startet, setgid bleibt, `<tid>/` hat die Gruppe von `<root>`.
- `packaging/packaging_test.go`: `TestCoreUnitPaths` verlangt beide tmpfiles-Zeilen wörtlich als ganze Zeile.
- `docs/terminal.md`, `docs/supervisor.md`, `docs/installation.md`: tmpfiles-Ordner mit setgid, Gruppe `vereinos` auf `<tid>/`/`<id>/`, neue 503-Prüfung; veraltete Aussage „`<id>/` bekommt die Gruppe des Supervisors“ ersetzt.
- `docs/abnahme-debian-vm.md`: Schritt 7, Punkt 5 (Terminal öffnen, `vos status`, `stat` beider Ordner).
Prüfungen: ./scripts/check – grün (kein übersprungener Test)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung von Akzeptanzkriterium 2 auf Wunsch des Auftraggebers: kein root-only-Test mit `t.Skip` (`./scripts/check` verlangt „skipped 0“). Der 503-Fall läuft ohne root über die injizierte `terminalManager.group`; der Erfolgsfall mit setgid nutzt das echte Dateisystem (ein Benutzer darf auf seinem eigenen Ordner setgid setzen). Eine echte fremde Gruppe ohne root ist im Docker-Testlauf (`-u uid:gid`, keine Zusatzgruppen) nicht herstellbar.
- Ein Fehler der Gruppenabfrage selbst (stat scheitert) ergibt 500 `internal`, nicht 503 – er ist kein Konfigurationsfall, sondern unerwartet.
- Akzeptanzkriterium 5 (VM mit neuem Paket) ist nicht geprüft: Die VM durfte nicht dauerhaft geändert werden. Lesend bestätigt (2026.11.0): `/run/vereinos-supervisor/terminal` ist `drwxr-x--- vereinos-supervisor:vereinos` (ohne setgid), `ingress/` existiert dort noch nicht. Das muss die VM-Abnahme nach dem Update zeigen.
- Unter `RestrictSUIDSGID=` filtert seccomp nur explizit gesetzte S_ISGID-Modi; das vom Kernel bei `mkdir` vererbte setgid-Bit ist davon nicht betroffen, und das spätere `chmod` auf `01733`/`01731` löscht es auf `<id>/`/`<tid>/`, ohne die Gruppe zu ändern.
