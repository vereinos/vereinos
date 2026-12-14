# Build: kern-konfiguration-absichern-6b94

## Runde 1
Status: FERTIG
Commits: e61ad5d core: reject foreign-owned config, warn when reachable from network
Geändert:
- `core/internal/config/config.go`: Paketvariable `geteuid = os.Geteuid`, reine Funktion `checkOwner(fileUID, euid int) error`, Aufruf `checkFileOwner(info)` in `readFile` direkt nach der `o+w`-Prüfung am selben `f.Stat()`-Ergebnis; `Validate`-Meldung `is not host:port, e.g. 127.0.0.1:8300`; neue Methode `LoopbackOnly()`.
- `core/internal/config/owner_unix.go` (`//go:build !windows`): liest `*syscall.Stat_t.Uid`; liefert `Sys()` kein `Stat_t`, wird fail-closed abgelehnt („cannot determine the file owner“).
- `core/internal/config/owner_windows.go`: keine Prüfung.
- `core/internal/config/config_test.go`: Tabellentests `TestCheckOwner`, `TestLoopbackOnly` (inkl. Standard-addr und `8300`), Integrationstest `TestLoadFileOwner` (fremde euid → Fehler mit Pfad, „owned by uid“, beiden UIDs, `chown`; echte euid → OK), `TestLoadReportsOwnerAndEnvErrorsTogether` (Besitzerfehler + ungültige `VOS_LOG_LEVEL`, als joined error); bestehende `host:port`-Erwartungen angepasst.
- `core/cmd/vos-core/main.go`: genau eine Stelle nach dem Log `vos-core configuration`: `slog.Warn` bei `!cfg.LoopbackOnly()` mit nur `addr`.
- `docs/konfiguration.md`: Abschnitte „Erreichbarkeit im Netz“ (Warnzeile zitiert, Empfehlung Reverse-Proxy/Firewall/nie ohne TLS), Besitzerregel mit zitierter Fehlermeldung und `/tmp`-Hinweis, Warnzeile für unbekannte `VOS_*` mit `VOS_ADRR`-Beispiel, Exit-Code-2-Hinweis mit `RestartPreventExitStatus=2`, „Wo landen die Meldungen?“ (stderr, `journalctl -u <dienst>`); Fehlerbeispiel `host:port` aktualisiert.

Prüfungen:
- `./scripts/check` – grün.
- `GOOS=windows go vet ./core/...` (plus `go test -c` für das config-Paket) per `docker run -e GOOS=windows golang:1-alpine` – grün.
- Neue Tests laufen wirklich (Container mit `-u $(id -u)`, also nicht root, kein Skip).
- Manueller Ablauf mit gebautem Binary: `VOS_ADDR=0.0.0.0:8300` → `/vos/health` antwortet `{"status":"ok",…}`, Log enthält `WARN vos-core is reachable from the network; securing it (TLS via reverse proxy, firewall, access restrictions) is the administrator's responsibility addr=0.0.0.0:8300`; Standard-addr → keine WARN-Zeile. `VOS_ADRR=…` → `WARN unknown VOS_ environment variables, not used by vos-core names=[VOS_ADRR]`. Datei mit Besitzer 1001, Prozess als `nobody` (65534) → `config file /tmp/etc/core.json: owned by uid 1001, must be owned by root or the user running vos-core (uid 65534), fix with chown` zusammen mit dem log_level-Fehler, Exit 2; nach `chown 65534` startet der Kern.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Die Warnung hat eine feste Nachricht und `addr` als strukturiertes Feld statt `on <addr>` im Text (Spec: „sinngemäß“); so bleibt die Nachricht für Log-Filter stabil und die Zeile enthält trotzdem `addr=0.0.0.0:8300`.
- `LoopbackOnly` vergleicht `localhost` ohne Groß-/Kleinschreibung (`strings.EqualFold`), da Hostnamen case-insensitiv sind; alle anderen Hostnamen gelten als netz-erreichbar.
- Besitzerprüfung nutzt ausschließlich das `info` aus `f.Stat()` am offenen Handle, kein `os.Stat`/`os.Lstat` auf den Pfad.
- Die Beispielzeilen in der Doku sind ohne den Zeitstempel-Präfix des Standard-Loggers zitiert, sonst wörtlich gleich mit dem Code.
- Keine neuen Abhängigkeiten; Dateien von `kern-speicher`/`web-grundgeruest` nicht angefasst.

## Runde 2
Status: FERTIG
Commits: acbfaa6 core: log startup warnings regardless of log_level
Geändert:
- `core/cmd/vos-core/main.go`: neue Funktion `logStartup(l *slog.Logger, setLevel func(slog.Level), cfg config.Config)`; schreibt die Netz-Warnung und die Warnung zu unbekannten `VOS_*` **vor** `setLevel(cfg.SlogLevel())`, danach die Info-Zeile `vos-core configuration`. `main` ruft sie mit `slog.Default()` und `slog.SetLogLoggerLevel` auf. Logausgabe-Format unverändert (Standard-Logger), nur die Reihenfolge: Warnungen stehen jetzt vor der Konfigurationszeile.
- `core/cmd/vos-core/main_test.go`: `TestLogStartup` mit `slog.LevelVar`-Handler (startet wie der Prozess-Logger bei info): Netz-Warnung und `VOS_ADRR`-Warnung erscheinen bei `log_level=error`, Konfigurationszeile dort nicht; bei info alles; Loopback ohne unbekannte Variablen nur die Konfigurationszeile; Level danach korrekt gesetzt. Gegenprobe: mit `setLevel` vor den Warnungen schlagen die beiden error-Fälle fehl.
- `docs/konfiguration.md`: Netz-Warnung „erscheint immer, auch bei `log_level: error`“; Warnung zu unbekannten `VOS_*` „unabhängig von `log_level`“; Hinweis, dass die Konfigurationszeile bei `warn`/`error` fehlt; Behebung beim falschen Besitzer nennt neben `chown root …` auch `chown <dienstbenutzer> …`.
Prüfungen:
- `./scripts/check` – grün.
- `GOOS=windows go vet ./core/...` und `go test -c ./core/cmd/vos-core` per `docker run -e GOOS=windows golang:1-alpine` – grün.
- Manuell: gebautes Binary mit `VOS_LOG_LEVEL=error VOS_ADDR=0.0.0.0:8399 VOS_ADRR=x` gibt beide WARN-Zeilen aus und keine Info-Zeilen.
Review-Punkte:
- Security 1 (Warnung fehlt bei `log_level: error`, Doku-Satz falsch): behoben gemäß Entscheidung 1; Warnung kommt vor dem Setzen des Levels, Doku-Satz stimmt jetzt, Test belegt es. Die im Befund mitgenannte `VOS_*`-Warnung ist gleich mitbehandelt.
- Besitzerregel (decision.md, Punkt 1): unverändert gemäß Entscheidung 2.
- UX 2 (`chown` nur auf root): behoben gemäß Entscheidung 3.
- Code 1 (`otherEUID`-Überlauf), UX 1 (Benutzername statt UID), UX 3 (Warnung nur Englisch): Reviews verlangten keine Änderung, nicht übernommen.
Hinweise für Reviewer:
- Die Warnungen umgehen das Level nur, weil sie vor `SetLogLoggerLevel` laufen und der Standard-Logger bei info startet (Warn > Info). Ein eigener ungefilterter Handler hätte das Logformat geändert, das die Doku wörtlich zitiert.
- Im Worktree liegt eine unversionierte Datei `vos-core-bin` (Build-Rest aus Runde 1); sie ist nicht committet.
