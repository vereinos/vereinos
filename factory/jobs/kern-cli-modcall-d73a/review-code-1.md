# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (zusätzlich `go test ./core/cmd/... ./core/internal/modcall/... -count=1` frisch grün, `packaging` grün; `web` übersprungen, da pnpm/node_modules fehlt – keine Änderung in `web/` in diesem Job)

## Befunde
Keine.

Stichproben, die die Akzeptanzkriterien abdecken:
- AK1/AK3: `TestDispatch` (core/cmd/vos-core/main_test.go) deckt `[]`, `version`, `--version`, `help`/`-h`/`--help`, `bakup`, `--foo`, `version x`, zusätzlich `-version` und `""` ab; Exit-Codes, stdout/stderr exakt wie Spec. Bestehende Kindprozess-Tests (`TestMainRejectsBadPublicURL`, recover_test.go, tls_test.go) laufen unverändert ohne `--` und landen über `childArgs` bei `os.Args[:1]` → serve, wie gefordert.
- AK2: `TestMainUnknownCommand` startet den echten Binary-Pfad mit `bakup`, prüft Exit 2, leeres `stdout`, keine Zeile „vos-core configuration“ (die echte Startup-Logzeile, per grep verifiziert) und einen leeren Datenordner (kein `core.lock`), mit 30-s-Zeitlimit über `context.WithTimeout`.
- AK4: `TestPrintVersion` (core/cmd/vos-supervisor/main_test.go) prüft `version`/`--version` sowie Negativfälle (`serve --version`, `-version`, …) ohne Docker.
- AK5: `TestVersionAndModules` (core/cmd/vos/main_test.go) prüft `--version` = `version`, `--help`/`-h`/`help` auf stdout mit Exit 0, und dass `--version x`, `help members`, `bakup` bei Exit 2 mit Usage auf stderr bleiben.
- AK6: `packaging/` unverändert (Diff leer), `go test ./packaging/...` grün.
- AK7/AK8: Die fünf neuen Vektoren in `buildVectors` entsprechen exakt den Werten der Spec (`iat=-1,exp=59`; `iat=2^53-60,exp=2^53` bzw. `exp=2^53` je als ungültig/gültig; Überlauf-Fall mit `now=1793016000` = 2026-10-26T12:00:00Z, wie `vecNow`); per Stichprobe aus `sdk/testdata/vos-call/cases.json` geprüft (Base64-Payloads dekodiert, Werte stimmen). `jwks.json` enthält keinen privaten Schlüssel (`d`-Feld fehlt).
- Reihenfolge in `verify.go`: Die neue Bereichsprüfung (`Iat < 0 || Exp > MaxSafeInt`) steht vor der Lebensdauerprüfung, verhindert so den Überlauf von `exp - iat` bei den genannten Extremwerten.
- Doku (`docs/cli.md`, `docs/konfiguration.md`, `docs/supervisor.md`, `docs/installation.md`, `sdk/pflicht-endpunkte.md`) passt inhaltlich zur Umsetzung, je ein angehängter Satz/eine Zeile wie in der Spec vorgesehen.
- Einfachheit/Konventionen: keine neue Abhängigkeit, Standardbibliothek (`slices.Index`) für `childArgs`, tabellengetriebene Tests, Kommentare erklären das Warum (z. B. `exitUsage`/`exitConfig` beide 2, Kindprozess-Argumente nach `--`). Einziger (nicht blockierender) Stilpunkt: `childArgs` prüft `i > 0` statt `i >= 0` bei `slices.Index(args, "--")` – da `args[0]` stets der Programmname ist, kann `"--"` praktisch nie an Index 0 stehen; harmlos, aber `i >= 0` wäre minimal klarer.
- Umfang eingehalten: keine Änderungen in `core/internal/supervisor`, `backchannel`, `modules/`, `web/`; `calltoken.go` unverändert; keine neuen Server-Flags.

Urteil: OK
