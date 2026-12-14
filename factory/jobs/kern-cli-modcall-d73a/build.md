# Build: vos-core-Unterbefehle und modcall-Grenzen

## Runde 1
Status: FERTIG
Commits: 1d5b8ae Reject unknown vos-core commands; bound iat/exp in modcall
Geändert:
- `core/cmd/vos-core/main.go` – Verteilung in `dispatch(args, env) (code, serve)`; `version`/`--version`, `help`/`-h`/`--help`, unbekannte Befehle Exit 2 (`exitUsage`) mit `coreUsage` auf stderr, alles vor `config.Load`; Doc-Kommentar nennt `version`/`help`.
- `core/cmd/vos-core/main_test.go` – `TestMain` setzt im Kindprozess `os.Args` auf Programmname + Argumente nach `--` (`childArgs`), ohne `--` nur `os.Args[:1]`; neue Tests `TestDispatch` (tabellengetrieben), `TestUsageNamesEveryCommand`, `TestChildArgs`, Kindprozess-Test `TestMainUnknownCommand` (`vos-core bakup` mit gültiger `core.json`: Exit 2, Datenordner bleibt leer, keine Zeile „vos-core configuration“, stdout leer, 30-s-Zeitlimit).
- `core/cmd/vos-supervisor/main.go` (+ neues `main_test.go`) – `printVersion` fängt genau `version`/`--version` vor `supervisor.Main` ab; alles andere unverändert an `supervisor.Main`.
- `core/cmd/vos/main.go`, `main_test.go` – `--version` als Alias; `help`/`-h`/`--help` → Usage auf stdout, Exit 0; Usage nennt beides; Tests für Version, Hilfe und Exit 2 (ohne Argumente, `--version x`, `help members`, `bakup`).
- `core/internal/modcall/verify.go` – `MaxSafeInt = 1<<53 - 1`; Schritt 4 lehnt `iat < 0 || exp > MaxSafeInt` vor der Lebensdauerprüfung ab („time out of range“).
- `core/internal/modcall/verify_test.go` – fünf neue Fälle in `buildVectors` (AK 7 und 8).
- `sdk/testdata/vos-call/cases.json`, `jwks.json` – mit `-update` neu erzeugt (neue Schlüssel, alle Signaturen neu, 44 Fälle; `jwks.json` ohne `d`).
- `sdk/pflicht-endpunkte.md` – Schritt 4 nennt `0 ≤ iat`, `exp ≤ 2^53 − 1 (9007199254740991)` mit Begründung.
- `docs/konfiguration.md` – ein Satz in „Fehlermeldungen und Exit-Codes“ zu unbekanntem Befehl, `version`, `help`.
- `docs/cli.md` – ein Satz in „Fehler und Exit-Codes“ zu `--version`, `help` und Exit 2.
- `docs/supervisor.md` – ein Satz unter dem Befehlsblock (nur angehängt).
- `docs/installation.md` – eine Tabellenzeile „Welche Version läuft?“ in der Fehlersuche (nur angehängt).
Prüfungen: ./scripts/check – grün. Zusätzlich Windows-Build `GOOS=windows go build ./...` und `go vet` der geänderten Pakete in `golang:1-alpine` – grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Gegenprobe Teil B: Mit ausgeschalteter neuer Regel scheitern in `TestVerify` genau die drei neuen Ablehnungsfälle (`iat = -1`, `exp = 2^53`, Überlauf), alle anderen Fälle bleiben gleich; die `now`-Werte entsprechen der Spec (0, `iat`, 1793016000).
- Die Vektordatei enthält beim Überlauf-Fall `iat = -4611686018427387905` als JSON-Zahl im Token; ein JS-Prüfer muss sie wie im SDK beschrieben im Rohtext prüfen (Spec „Später“).
- Kindprozess-Argumente: Statt einer Umgebungsvariable folgen Argumente für `main` nach `--` (`exec.Command(os.Args[0], "-test.run=^$", "--", "bakup")`); das Test-Binary wertet nach `--` keine Flags mehr aus. Ohne `--` gilt wie in der Spec `os.Args[:1]`.
- `exitUsage` und `exitConfig` sind beide 2; die bekannten Unterbefehle laufen unverändert vor der Prüfung auf `version`/`help`.
- `vos` gibt bei `flag.ErrHelp` innerhalb eines Unterbefehls weiter die Usage auf stderr mit Exit 0 aus (nicht im Umfang, siehe Spec „Später“).
- `vos-supervisor --help` bleibt wie in der Spec vorgesehen bei stderr/Exit 2 (liegt in `core/internal/supervisor`).

Status: OK
