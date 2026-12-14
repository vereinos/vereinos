## Runde 1
Status: FERTIG
Commits: 307d1b1 core: load config from file and VOS_* env, validate before start
Geändert:
- `core/internal/config/config.go` – neues Paket (nur Standardbibliothek): `Defaults`, `Load(environ)`, `Validate`, `SlogLevel`, Quelle je Feld (unexportiert), `File` und `UnknownEnv` (beide `json:"-"`), striktes Datei-Lesen.
- `core/internal/config/config_test.go` – Tabellentests für alle Akzeptanzkriterien 1–9 plus Randfälle (null in Datei, leere `VOS_CONFIG`, Datei genau 1 MiB, IPv6, `host:+80`).
- `core/cmd/vos-core/main.go` – `config.Load(os.Environ())` als erster Schritt; bei Fehler je Zeile `  - …` auf stderr und Exit 2; sonst `slog.SetLogLoggerLevel`, Info-Log der drei Felder und Datei (`none`), Warnung mit Namen unbekannter `VOS_*`-Variablen.
- `core/cmd/vos-core/main_test.go` – Test für die Ausgabe der Fehlerliste (verschachtelte `errors.Join` werden flach je Zeile ausgegeben).
- `docs/konfiguration.md` – neue Seite: Tabelle Schlüssel/Variable/Standard/Prüfung, Datei, Vorrang, Beispieldatei, Fehlermeldungen, Exit-Codes.
Prüfungen: ./scripts/check – grün
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- AK 10 manuell geprüft (Docker, golang:1-alpine): gebautes Binary mit `VOS_ADDR=8300` gibt `  - addr: "8300" is not host:port (from VOS_ADDR)` aus und endet mit Exit 2. `go run` selbst meldet `exit status 2` und endet mit 1 – das ist Verhalten des Go-Werkzeugs, nicht änderbar; in `docs/konfiguration.md` vermerkt. Ohne Variable: Start auf `127.0.0.1:8300`, `/vos/health` antwortet `{"status":"ok",...}`.
- Dateifehler und Validierungsfehler der Umgebung werden zusammen gemeldet (`errors.Join(fileErr, cfg.Validate())`); bei kaputter Datei werden deren Werte verworfen, die Umgebung wird trotzdem geprüft. Bei Fehler liefert `Load` eine leere `Config`.
- Quelle bei Defaults bzw. von Hand gebauter `Config` ist leer; dann entfällt der Zusatz `(from …)` (Defaults sind per Test gültig, der Fall tritt über `Load` nicht auf).
- Unbekannter Schlüssel nutzt die Meldung der Standardbibliothek (`json: unknown field "adr"`), mit Dateipfad davor. Syntax- und Typfehler bekommen Zeile/Spalte aus `SyntaxError.Offset` bzw. `UnmarshalTypeError.Offset`.
- Datei wird mit `os.Open` + `f.Stat()` geprüft (Modus am geöffneten Handle, kein TOCTOU), gelesen über `io.LimitReader(1 MiB + 1)`.
- Unbekannte `VOS_*` mit leerem Wert werden wie die bekannten als „nicht gesetzt“ behandelt und nicht gemeldet; Liste ist sortiert und ohne Duplikate.
- Kommentar zur künftigen Maskierung von Geheimnissen steht an `Validate`.
