# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- **Überlauf in `modcall.Verify` geschlossen** (`core/internal/modcall/verify.go:176-181`): Nach `iat ≥ 0` und `exp ≤ 2^53 − 1` lehnt `exp <= iat` (Kurzschluss vor der Subtraktion) jedes `exp ≤ iat` ab, auch ein sehr negatives `exp`. `exp − iat` wird also nur für `0 ≤ iat < exp ≤ 2^53 − 1` gerechnet: kein Überlauf möglich. `iat` ist dadurch auch nach oben durch `2^53 − 2` begrenzt.
- **Weitere Grenzfälle bei `nbf`/`now`/Leeway:** Es gibt kein `nbf`-Claim. `time.Unix(iat|exp, 0)` mit Werten ≤ 2^53 liegt weit im darstellbaren Bereich von `time.Time`; `now.Add(30 s)` und `time.Unix(exp).Add(30 s)` laufen nicht über. In JavaScript kann `exp + 30` über 2^53 hinausgehen und gerundet werden, die Entscheidung `now < exp + 30` bleibt aber für jedes `now ≤ 2^53 − 1` gleich (gerundeter Wert ≥ 2^53 > now). `-0` liest Go als 0, JavaScript als `-0 ≥ 0`: gleiche Entscheidung.
- **Abweichung Go/JS bei `1.0`/`1e3`** bleibt wie in der Spec unter „Später“: Go ist dort strenger als JavaScript; ausnutzbar wäre das nur mit einem vom Kern signierten Token, und der Aussteller (`core/internal/oidc/calltoken.go`) setzt `iat`/`exp` als `int64` aus der aktuellen Zeit. Kein neuer Fehlerfall durch diesen Job.
- **Ablehnung bleibt einheitlich:** neue Regel nutzt `fail(...)` → `ErrInvalidToken`, Antwort weiter über `Reject` (401, gleicher Body); kein Token, kein Grund nach außen.
- **Testvektoren** (`sdk/testdata/vos-call/`): `jwks.json` und `cases.json` enthalten kein `d` (kein privater Schlüssel); 44 Fälle, die fünf neuen mit `now` laut Spec (0, `2^53 − 61`, `2^53 − 59`, 1793016000). Ohne die neue Regel wären die drei Ablehnungsfälle gültig (laut build.md gegengeprüft, rechnerisch nachvollzogen). Kein weiterer Verifizierer im Repository (keine TS-/Modul-Umsetzung), der durch die neuen Vektoren bricht.
- **Verteilung `vos-core`** (`core/cmd/vos-core/main.go`, `dispatch`): Nur `len(args) == 0` führt zu `config.Load`, Lock und Server. `version`/`help` schreiben nur auf stdout, ohne Konfiguration, `core.key`, Datenbank oder Lock; alles andere (auch `""`, `-version`, `version x`) endet mit Exit 2 vor `config.Load`. Die Fehlermeldung gibt nur `args[0]` mit `%q` aus (Steuerzeichen maskiert), keine Umgebung. Kindprozess-Test belegt: kein `core.lock`, keine Startup-Logzeile.
- **Bekannte Unterbefehle** laufen unverändert vor der Prüfung auf `version`/`help` mit denselben Argumenten (`args[1:]`) und derselben `recoverEnv`.
- **`vos-supervisor`:** `printVersion` greift nur bei genau `version`/`--version`, vor `signal.NotifyContext` und `supervisor.Main`, ohne Docker; alles andere geht unverändert an `supervisor.Main`.
- **`vos`:** `--version`/`help`/`-h`/`--help` nur als einziges Argument; keine Anmeldedaten, kein Netz.
- **Paket/Units:** `vos-core.service` → `/usr/bin/vos-core` ohne Argumente (Server); `vos-core-backup.service` → `vos-core backup create --keep-days …`; `vos-supervisor.service` → `vos-supervisor serve --socket … --socket-group …`; `vos-supervisor-backup.service` → `vos-supervisor backup create --all --keep-days …`; `install.sh`/`postinst` → `vos-core config get|set …`. Alle laufen über bekannte Unterbefehle bzw. `supervisor.Main`, keiner ist betroffen. `RestartPreventExitStatus=2` passt zu `exitUsage = 2`.
- **Tests:** `go test -count=1 ./core/cmd/... ./core/internal/modcall/... ./packaging/...` grün (über `./scripts/go-run`); Kindprozess-Tests nutzen `VOS_ADDR=127.0.0.1:0` und Temp-Verzeichnisse.
- **Lieferkette:** keine neue Abhängigkeit (`slices`, `io`, `fmt` aus der Standardbibliothek).
- **DSGVO/Geheimnisse:** keine personenbezogenen Daten, keine Schlüssel im Code oder Log betroffen.

Urteil: OK
