# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (zusätzlich verifiziert: `GOOS=windows go vet ./core/...` und `go build` per `docker run -e GOOS=windows golang:1-alpine` – grün; neue Tests liefen als nicht-root-Benutzer ohne Skip; manueller Lauf des gebauten Binaries mit `VOS_ADDR=0.0.0.0:8311` zeigt `/vos/health` ok und die WARN-Zeile mit `addr=0.0.0.0:8311`, mit `VOS_ADDR=127.0.0.1:8312` erscheint keine WARN-Zeile)

## Befunde
1. [niedrig] `core/internal/config/config_test.go:244` – `otherEUID` liefert `os.Geteuid() + 1`; bei einer euid am oberen uid_t-Rand (praktisch irrelevant in CI/Dev-Containern) würde das überlaufen. Kein Handlungsbedarf, nur zur Kenntnis.

## Abgleich mit Akzeptanzkriterien
1. `TestCheckOwner` (config_test.go:222) deckt UID 0 bei beliebiger euid, UID==euid und fremde UID (Fehlertext mit beiden UIDs und `chown`) ab, inkl. sinnvoller Zusatzfälle.
2. `TestLoadFileOwner` (config_test.go:260) über `Load`: fremde euid → Fehler mit Pfad und „owned by uid“; echte euid → kein Fehler. `otherEUID` skippt korrekt unter Windows und als root.
3. Besitzerprüfung sitzt in `readFile` (config.go:179) direkt nach der `o+w`-Prüfung und nutzt ausschließlich das schon vorhandene `info` von `f.Stat()` – kein zusätzliches `os.Stat`/`os.Lstat`. `TestLoadReportsOwnerAndEnvErrorsTogether` (config_test.go:293) zeigt den gemeinsamen `errors.Join`-Fehler mit ungültigem `VOS_LOG_LEVEL`.
4. `owner_windows.go` (`//go:build windows`) ist ein No-op; mit Docker verifiziert: `GOOS=windows go vet ./core/...` und `go build ./core/...` grün.
5. `TestLoopbackOnly` (config_test.go:307) deckt alle genannten wahr/falsch-Fälle plus den Standard-`addr` ab.
6. Manuell nachvollzogen (siehe oben): `VOS_ADDR=0.0.0.0:...` startet normal, `/vos/health` antwortet, WARN-Zeile mit `addr=...` und Admin-Hinweis erscheint; mit Standard-`addr` fehlt sie.
7. `Validate`-Meldung und alle abhängigen Tests (`TestValidate`, `TestLoadNamesSourceOfEachError`, `TestLoadReportsFileAndEnvErrorsTogether`) sind auf `is not host:port, e.g. 127.0.0.1:8300` angepasst und grün.
8. `docs/konfiguration.md` enthält alle vier Ergänzungen; die zitierten Zeilen (Warnung Netz-Erreichbarkeit, Besitzerfehler, `VOS_ADRR`-Warnung, Exit-Code-2-Hinweis) stimmen wortgleich mit dem tatsächlichen Code-Output überein (im manuellen Lauf nachgeprüft).
9. `./scripts/check` grün (s. o.).

## Weitere Beobachtungen (ohne Befund)
- Scope eingehalten: nur `core/internal/config/`, `core/cmd/vos-core/main.go`, `docs/konfiguration.md` geändert; `core/internal/store`, `core/internal/server`, `core/internal/webui`, `web/`, `go.mod`, `scripts/check`, `CLAUDE.md` unberührt.
- Keine neue Abhängigkeit; `owner_unix.go` nutzt nur `syscall`/`io/fs`/`errors` aus der Standardbibliothek.
- Keine `t.Parallel()`-Nutzung in den neuen/bestehenden Tests, daher keine Race-Gefahr durch die Mutation der Paketvariable `geteuid` in Tests.
- Warnzeile loggt ausschließlich `addr`, keine weiteren Werte – passt zur Datensparsamkeit-Vorgabe.
- Fail-closed bleibt erhalten: Besitzerfehler führt über `errors.Join` zu Exit-Code 2, der Server startet nicht.

Urteil: OK
