# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
1. [niedrig] `core/cmd/vos-core/main_test.go` – deckt nur `printConfigErrors` ab; der eigentliche Ablauf von AK 10 (Exit-Code 2 bei ungültiger `VOS_ADDR`, Zeileninhalt, normaler Start und `/vos/health` bei gültiger Konfiguration) wurde laut `build.md` nur manuell per Docker verifiziert. Das ist laut Vorgabe als „beschriebener Ablauf“ zulässig und die Doku dazu ist ehrlich und nachvollziehbar (inkl. Hinweis auf die `go run`-Eigenheit mit Exit-Status). Ein `os/exec`-Test, der das gebaute Binary mit `VOS_ADDR=8300` startet und Exit-Code/Stderr prüft, wäre aber reproduzierbar und würde eine Regression in `main()` automatisch fangen → optional ergänzen, kein Blocker für diese Runde.
2. [niedrig] `docs/konfiguration.md:9` – der Hinweis „Host darf leer sein (`:8300` = alle Schnittstellen)“ ist technisch korrekt (so lässt `Validate` es zu), steht aber direkt neben dem Standardwert, der laut Spec bewusst nur auf `127.0.0.1` lauscht. Ein zusätzlicher Satz, dass dies eine bewusste Operator-Entscheidung ist und vom sicheren Standard abweicht, würde Missverständnisse vermeiden.

Stichprobenhafte Prüfung gegen alle elf Akzeptanzkriterien (Defaults, Vorrang-Tabellentest, `VOS_CONFIG` fehlend/vorhanden, unbekannter Schlüssel, kaputtes/doppeltes/zu großes JSON, `Validate`-Tabellentest, mehrere Fehler gleichzeitig mit Quelle, world-writable unter Linux, `UnknownEnv`, manueller AK-10-Ablauf, `./scripts/check`) ergab keine Abweichungen; Implementierung bleibt bei Standardbibliothek, sammelt Fehler konsistent mit `core/internal/manifest`-Stil, liest Dateien ohne TOCTOU (Open+Stat am Handle) und mit Größenlimit, loggt bei unbekannten Variablen nur Namen nie Werte, und `main()` ruft `config.Load` als allerersten Schritt auf und startet den Server nie bei ungültiger Konfiguration (fail-closed).

Urteil: OK
