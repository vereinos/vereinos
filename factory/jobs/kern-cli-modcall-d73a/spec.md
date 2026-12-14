# vos-core-Unterbefehle und modcall-Grenzen

## Ziel
Wer `vos-core version` oder einen Tippfehler wie `vos-core bakup` eingibt, startet heute den Server: Er loggt die Konfiguration und scheitert erst am Lock. Danach meldet jedes der drei Programme (`vos-core`, `vos-supervisor`, `vos`) unbekannte Aufrufe gleich (Exit-Code 2, kurze Usage) und nennt mit `version`/`--version` seine Version. Außerdem begrenzt die Referenzprüfung `modcall.Verify` `iat`/`exp` so, dass `exp − iat` nicht überläuft und eine TypeScript-Umsetzung genau gleich entscheidet.

## Umfang
**Teil A: Verteilung der Unterbefehle**
- `core/cmd/vos-core/main.go`: Die Verteilung kommt in eine testbare Funktion, etwa `dispatch(args []string, env recoverEnv) (code int, serve bool)`. Regeln:
  - keine Argumente: Server wie bisher (`vos-core.service` ruft `/usr/bin/vos-core` ohne Argumente auf);
  - bekannte Unterbefehle (`recover`, `oidc-client`, `audit`, `inbox`, `ingress`, `module-health`, `external-login`, `tls`, `config`, `backup`) unverändert;
  - `version` oder `--version` (als einziges Argument): `version.Version` + Zeilenumbruch auf stdout, Exit 0, ohne Konfiguration zu laden und ohne Log;
  - `help`, `-h`, `--help`: kurze Usage auf stdout, Exit 0. Die Usage nennt jeden Unterbefehl mit einer Zeile, „ohne Argumente: Server starten“ und die Exit-Codes;
  - alles andere (auch `version extra`, `--foo`): `vos-core: unknown command "<arg>"` und die Usage auf stderr, Exit 2 (`exitUsage = 2`, gleicher Wert wie `exitConfig`; `RestartPreventExitStatus=2` passt also auch hier).
  - Der Doc-Kommentar oben in main.go nennt `version`.
- `core/cmd/vos-core/main_test.go`: `TestMain` setzt im Kindprozess (`VOS_CORE_TEST_RUN_MAIN=1`) `os.Args = os.Args[:1]`, bevor es `main()` ruft; sonst wäre `-test.run=^$` ein unbekannter Unterbefehl (betrifft Tests in main_test.go, recover_test.go, tls_test.go). Neuer tabellengetriebener Test für `dispatch`.
- `core/cmd/vos-supervisor/main.go` (nur die Verteilung): `version`/`--version` vor `supervisor.Main` abfangen, gleiche Ausgabe wie oben. Unbekannte Befehle meldet `supervisor.Main` schon mit Exit 2 und Usage; das bleibt.
- `core/cmd/vos/main.go`: `--version` als Alias für `version`; `help`, `-h`, `--help` geben die Usage auf stdout mit Exit 0 aus (heute Exit 2). Ohne Argumente bleibt es bei Usage auf stderr, Exit 2.
- Doku: je ein Satz in `docs/konfiguration.md` (Abschnitt „Fehlermeldungen und Exit-Codes“), `docs/cli.md` und `docs/supervisor.md`; in `docs/installation.md` (Fehlersuche) eine Zeile „Welche Version läuft? `vos-core --version`“.

**Teil B: Grenzen in `modcall.Verify`**
- `core/internal/modcall/verify.go`: Konstante `MaxSafeInt = 1<<53 - 1`. In Schritt 4, **vor** der Lebensdauerprüfung: `iat < 0 || exp > MaxSafeInt` → Ablehnung („time out of range“). Damit kann `exp − iat` nicht überlaufen (heute nimmt die Prüfung z. B. `iat = −2^62 − 1`, `exp = 2^62` bei jedem heutigen `now` an: Die Differenz läuft ins Negative über und besteht `exp − iat ≤ 300`) und alle zulässigen Werte sind in JavaScript exakt darstellbar (`Number.isSafeInteger`).
- `core/internal/modcall/verify_test.go`: neue Fälle in `buildVectors`, Vektoren mit `-update` neu erzeugt (dass sich dabei Schlüssel und alle Signaturen ändern, ist erwartet).
- `sdk/pflicht-endpunkte.md`: Schritt 4 nennt `0 ≤ iat`, `exp ≤ 2^53 − 1 (9007199254740991)` mit kurzer Begründung (kein Überlauf, gleiche Entscheidung in JavaScript).

## Nicht im Umfang
- Änderungen in `core/internal/supervisor` (auch nicht dessen Usage-Text oder `--help`-Exit-Code), `backchannel`, `modules/`, Konten/Rollen, `web/`; keine Migration.
- Aussteller der Aufruf-Tokens (`core/internal/oidc/calltoken.go`): stellt `iat = jetzt` aus, braucht keine Änderung.
- Flags für den Server-Modus (`vos-core --addr …`); Einstellungen bleiben bei Umgebung und `core.json`.

## Akzeptanzkriterien
1. Test `dispatch`: `[]` → serve; `["version"]`, `["--version"]` → Exit 0, stdout genau `version.Version + "\n"`, stderr leer; `["help"]`, `["-h"]`, `["--help"]` → Exit 0, Usage auf stdout; `["bakup"]`, `["--foo"]`, `["version","x"]` → Exit 2, stderr enthält `unknown command` und die Usage, stdout leer, kein Server.
2. Kindprozess-Test: `vos-core bakup` mit `VOS_DATA_DIR` auf ein leeres Temp-Verzeichnis endet mit Exit 2 und legt dort **keine** `core.lock` an, stderr enthält keine Startup-Logzeile.
3. Die bestehenden Kindprozess-Tests (main_test, recover_test, tls_test) bleiben grün.
4. `vos-supervisor version` und `--version` geben die Version aus, Exit 0 (Test in core/cmd/vos-supervisor über eine kleine testbare Funktion, ohne Docker).
5. `vos --version` = `vos version`; `vos --help` → Exit 0, Usage auf stdout (Test in core/cmd/vos/main_test.go).
6. `packaging/packaging_test.go` und `packaging/check-units` unverändert grün; alle Aufrufe in Units, `install.sh` und `postinst` (`vos-core`, `vos-core config get|set`, `vos-core backup create …`, `vos-supervisor serve|backup …`) funktionieren unverändert.
7. `modcall.Verify` lehnt ab (je als Vektor mit `valid: false`; `now` jeweils so gewählt, dass der Fall ohne die neue Regel gültig wäre): `iat = −1, exp = 59`; `iat = 2^53 − 60, exp = 2^53`; `iat = −2^62 − 1, exp = 2^62, now = 1793016000` (Überlauf; vor diesem Job fälschlich gültig).
8. Grenzfälle gültig (`valid: true`): `iat = 0, exp = 60, now = 0`; `iat = 2^53 − 61, exp = 2^53 − 1, now = iat`.
9. `TestVectors` liest die neu erzeugten `sdk/testdata/vos-call/*.json` und besteht; `jwks.json` enthält keinen privaten Schlüssel.
10. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- `version`/`help` laden weder Konfiguration noch `core.key`, öffnen keine Datenbank und nehmen kein Lock: kein Risiko, Daten zu berühren oder einen laufenden Kern zu stören.
- Fehlermeldung bei unbekanntem Befehl wiederholt nur das erste Argument (keine Umgebung, keine Konfiguration).
- Teil B verschärft nur: Jede Ablehnung bleibt `ErrInvalidToken` mit der einheitlichen 401-Antwort; kein Grund nach außen, kein Token im Log. Keine personenbezogenen Daten betroffen.

## Vorbild
- Übliche Unix-CLIs/Go-Werkzeuge (`go version`, `docker --version`): Version auf stdout, Exit 0; unbekannter Befehl Exit 2 (wie `vos` und `vos-supervisor` es schon halten).
- RFC 7493 (I-JSON) und `Number.MAX_SAFE_INTEGER`: Ganzzahlen nur im Bereich ±(2^53 − 1), damit JSON-Zahlen sprachübergreifend gleich gelesen werden.

## Später
- `vos-supervisor --help` gibt die Usage auf stderr mit Exit 2 aus statt stdout/Exit 0 (liegt in `core/internal/supervisor`, nicht in diesem Job).
- Gemeinsame `--help`-Regel für Unterbefehle aller drei Programme (heute je Unterbefehl leicht verschieden).
- `iat`/`exp` als `1.0` oder `1e3`: Go lehnt ab, JavaScript liest nach `JSON.parse` eine ganze Zahl; ein Vektor dafür und ein Satz im SDK, dass Umsetzungen die Zahl im Rohtext prüfen müssen.
