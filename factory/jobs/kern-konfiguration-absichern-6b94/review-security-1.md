# Security-Review Runde 1
## Befunde
1. [niedrig] core/cmd/vos-core/main.go:30,36-38 – Die Warnung zur Netz-Erreichbarkeit wird erst nach `slog.SetLogLoggerLevel(cfg.SlogLevel())` ausgegeben. Bei `VOS_LOG_LEVEL=error VOS_ADDR=0.0.0.0:8300` fällt die WARN-Zeile weg, der Kern lauscht dann ohne jeden Hinweis im Netz. Damit stimmt auch der Satz in docs/konfiguration.md („Lauscht der Kern nicht nur lokal, protokolliert er beim Start eine Warnung“) nicht. Das Risiko bleibt gering, weil der Admin beides selbst einstellt → Die Warnung vor dem Setzen des Log-Levels ausgeben oder unabhängig vom Level schreiben. Alternativ in der Doku sagen, dass sie bei `log_level: error` entfällt. (Dasselbe gilt schon vorher für die Warnung zu unbekannten `VOS_*`.)

## Ohne Befund geprüft
- Besitzerprüfung erfolgt am offenen Handle (`f.Stat()` → `checkFileOwner(info)`), kein `os.Stat`/`os.Lstat` auf den Pfad, also kein TOCTOU. Bei Symlinks prüft sie das tatsächlich geöffnete Ziel.
- Fail-closed: Liefert `Sys()` kein `*syscall.Stat_t`, wird abgelehnt. Ein Besitzerfehler läuft über `errors.Join` in Exit 2, der Server startet nicht.
- Regel „UID 0 oder euid“ entspricht der Spec. Die Gruppe und das Elternverzeichnis sind laut Spec ausdrücklich nicht im Umfang.
- Windows: `checkFileOwner` macht dort bewusst nichts. `GOOS=windows go vet ./core/...` ist grün (selbst ausgeführt).
- `LoopbackOnly`: Hostnamen werden nicht aufgelöst. Leerer Host, `0.0.0.0`, `::`, Zonen-IPs und ungültige Werte führen zur Warnung, also wird im Zweifel gewarnt. Nur `localhost` (ohne Rücksicht auf Groß-/Kleinschreibung) und Loopback-IPs gelten als lokal.
- Netz-Erreichbarkeit wird nicht verhindert, nur gemeldet. Das ist die verbindliche Entscheidung des Menschen in der Spec und kein Befund.
- Logs/DSGVO: Die Warnung loggt nur `addr`. Die Fehlermeldung enthält nur Pfad und UIDs, keine personenbezogenen Daten und keine Konfigurationswerte. Keine neuen Datenflüsse, `/vos/export` und `/vos/erase` sind nicht betroffen.
- Eingaben: Größenlimit (1 MiB), strenge JSON-Prüfung und `o+w`-Prüfung bleiben unverändert. Keine Shell- oder Pfad-Injection, weil der Pfad nur an `os.Open` geht.
- Geheimnisse: keine im Code oder Log. Testhilfe `geteuid` ist eine nicht exportierte Paketvariable unter `core/internal/`.
- Modulgrenzen und Zugriff: keine neuen Endpunkte, kein Docker-, Host- oder Fremd-DB-Zugriff, Supervisor unberührt.
- Lieferkette: keine neuen Abhängigkeiten, nur die Standardbibliothek (`syscall`, `io/fs`), `go.mod` unverändert.
- Doku: Empfehlungen (Reverse-Proxy mit TLS, Firewall, nie ohne TLS ins Internet, kein `/tmp`, Besitzer root, Modus 0644, `RestartPreventExitStatus=2`) sind sicherheitlich korrekt.
- Tests: `go test` im Paket config (Owner/Loopback/Together) und `go vet ./core/...` grün.

Urteil: OK
