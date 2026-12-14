# Kern: Konfiguration aus Datei und Umgebung

## Ziel
Wer vos-core betreibt (Debian-Paket, systemd, Entwickler mit `go run`), kann bisher nur `VOS_ADDR` setzen; Tippfehler fallen nicht auf. Danach liest der Kern seine Einstellungen aus `/etc/vereinos/core.json` und `VOS_*`-Variablen, prüft sie vollständig vor dem Start und bricht mit einer Meldung ab, die jeden Fehler mit Schlüssel und Quelle nennt.

## Umfang
- Neues Paket `core/internal/config` (`config.go`, `config_test.go`), nur Standardbibliothek.
- `type Config struct { Addr, DataDir, LogLevel string }`, JSON-Schlüssel `addr`, `data_dir`, `log_level`:
  - `addr` / `VOS_ADDR`, Standard `127.0.0.1:8300`; muss `host:port` sein, Port 1–65535 (`net.SplitHostPort`, `strconv`).
  - `data_dir` / `VOS_DATA_DIR`, Standard `/var/lib/vereinos`; nur nicht leer. Keine Existenz- oder Rechteprüfung, kein Anlegen (Sache des Jobs „kern-speicher“).
  - `log_level` / `VOS_LOG_LEVEL`, Standard `info`; erlaubt `debug|info|warn|error`.
- Vorrang: Standardwerte < Datei < Umgebung. Eine gesetzte, aber leere Variable zählt als „nicht gesetzt“.
- Dateipfad: `VOS_CONFIG`, sonst `/etc/vereinos/core.json`. Fehlt die Standarddatei, ist das in Ordnung (Entwicklung). Fehlt eine per `VOS_CONFIG` angegebene Datei, ist das ein Fehler.
- Datei-Lesen: höchstens 1 MiB, `DisallowUnknownFields`, genau ein JSON-Objekt (Restdaten nach dem Objekt = Fehler), JSON-Syntaxfehler mit Zeile/Spalte. Auf Nicht-Windows-Systemen wird eine für alle schreibbare Datei (`mode & 0o002`) abgelehnt.
- API (testbar ohne echte Umgebung):
  - `func Defaults() Config`
  - `func Load(environ []string) (Config, error)` – `environ` im Format von `os.Environ()`; liest Datei, wendet Umgebung an, ruft `Validate` auf.
  - `func (c Config) Validate() error` – sammelt **alle** Fehler mit `errors.Join` (Stil wie `core/internal/manifest`).
  - `func (c Config) SlogLevel() slog.Level`
- Jede Fehlermeldung nennt Schlüssel, ungültigen Wert und Quelle, z. B. `addr: "8300" is not host:port (from VOS_ADDR)` bzw. `(from /etc/vereinos/core.json)`. Dafür merkt sich `Load` intern die Quelle je Feld.
- Unbekannte `VOS_*`-Variablen (außer den vier oben) werden als Liste zurückgegeben (`Config.UnknownEnv []string`, nicht in JSON) und von `main` als Warnung geloggt, nicht als Fehler – andere Werkzeuge (Supervisor, CLI) dürfen das Präfix später nutzen.
- `core/cmd/vos-core/main.go`: ruft `config.Load(os.Environ())` vor allem anderen auf. Bei Fehler: auf stderr `vos-core: invalid configuration:` und je Fehler eine Zeile `  - …`, dann Exit-Code 2. Bei Erfolg: `slog`-Standardlogger mit `SlogLevel()`, Info-Log mit `addr`, `data_dir`, `log_level` und genutzter Konfigurationsdatei (oder „none“), Warnung für `UnknownEnv`, dann wie bisher `cfg.Addr` verwenden.
- Neue Seite `docs/konfiguration.md` (Deutsch): Tabelle Schlüssel / Variable / Standard / Prüfung, Vorrang, Beispieldatei, Exit-Codes.

## Nicht im Umfang
- Logik für Datenverzeichnis, Datenbank (Job „kern-speicher“) und Oberfläche (Job „web-grundgeruest“).
- Neu-Laden zur Laufzeit (SIGHUP), Schreiben der Konfiguration, Einstellungen in der Oberfläche.
- Geheimnisse in der Konfiguration (Schlüssel, Passwörter) – gibt es noch keine.
- Kommandozeilen-Flags, CLI-Befehl `vos config …`, Änderungen an `CLAUDE.md` oder `scripts/`.
- Weitere Einstellungen (Instanz test/prod, öffentliche URL, TLS).

## Akzeptanzkriterien
1. `Load` ohne Datei und ohne `VOS_*` liefert `Defaults()`.
2. Tabellentest Vorrang: Datei überschreibt Standard, Umgebung überschreibt Datei, je Feld.
3. `VOS_CONFIG` auf nicht vorhandene Datei → Fehler mit Pfad; Standardpfad fehlt → kein Fehler (Test über `VOS_CONFIG`-freies environ und injizierbaren Standardpfad, z. B. unexportierte Variable).
4. Unbekannter Schlüssel in der Datei (`"adr": …`) → Fehler, der `adr` nennt.
5. Kaputtes JSON → Fehler mit Zeile und Spalte; zwei JSON-Objekte hintereinander → Fehler; Datei > 1 MiB → Fehler.
6. Tabellentest `Validate`: gültige/ungültige `addr` (`:8300` gültig, `8300`, `host:0`, `host:70000`, `host:abc` ungültig), `log_level` (`debug`…`error` gültig, `verbose` ungültig), `data_dir` leer ungültig.
7. Mehrere Fehler gleichzeitig (z. B. ungültige `addr` aus Datei und ungültiges `VOS_LOG_LEVEL`) erscheinen alle in einer Fehlermeldung, jeweils mit Quelle.
8. Auf Linux: Datei mit Modus 0666 → Fehler „world-writable“; 0644 → ok (Test mit `t.Skip` auf Windows).
9. `VOS_ADRR=x` landet in `UnknownEnv`, `Load` liefert keinen Fehler.
10. `VOS_ADDR=8300 go run ./core/cmd/vos-core` beendet sich sofort mit Exit-Code 2 und der Zeile `  - addr: "8300" is not host:port (from VOS_ADDR)`; ohne Variable startet der Kern wie bisher auf `127.0.0.1:8300`, `/vos/health` antwortet.
11. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Keine personenbezogenen Daten in der Konfiguration; geloggt werden nur die drei Felder und der Dateipfad. Die Warnung zu unbekannten Variablen loggt nur Namen, nie Werte.
- Fehlermeldungen geben den Wert wieder; zulässig, weil keine Geheimnisse enthalten sind. Kommen später Geheimnisse hinzu, müssen sie in Meldungen und Logs maskiert werden (Kommentar im Code).
- Sicherer Standard: `addr` lauscht nur auf `127.0.0.1`; Datei begrenzt auf 1 MiB; für alle schreibbare Datei wird abgelehnt.
- Fail-closed: ungültige Konfiguration startet den Server nie, auch nicht teilweise.
- Paket liegt unter `core/internal/` und ist damit für Module nicht importierbar.

## Vorbild
Home Assistant prüft `configuration.yaml` vor dem Start und nennt den fehlerhaften Schlüssel samt Fundstelle. Übernommen: alle Fehler auf einmal, mit Quelle, kein Start bei ungültiger Konfiguration. Strenges JSON-Lesen und Fehlersammlung wie in `core/internal/manifest`.

## Später
- `vos-core --check-config` bzw. `vos config check` (für `ExecStartPre` in systemd und vor dem Transport).
- Felder `instance` (test/prod, Oberfläche rot markiert), `public_url` (OIDC), TLS.
- Konfiguration als Teil der „Stand“-Datei (Transport Test → Produktion).
- Geheimnisse aus Dateien (`*_FILE`-Variablen, systemd-Credentials) mit Maskierung.
