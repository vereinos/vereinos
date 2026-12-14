## Runde 1
Status: FERTIG
Commits: e71b89f core: sign calls to module endpoints with a short-lived token
Geändert:
- `core/internal/jws/jws.go` (+Test): `SignES256Typed` mit frei wählbarem `typ`; `SignES256` ruft es mit `JWT` auf (ID-Tokens/VAPID unverändert).
- `core/internal/oidc/calltoken.go` (+Test): `CallSigner`/`NewCallSigner` lesen den aktiven Signaturschlüssel (legen nie einen an), `CallToken(module, method, target)` stellt das Token mit genau `iss aud iat exp jti htm vos_path` aus; `CallTokenType`, `CallTokenTTL`, `ErrNoSigningKey`.
- `core/internal/oidc/provider.go`, `keys.go`: Issuer-Ableitung (`issuerOf`) und Schlüssel-Query geteilt, sonst unverändert.
- `core/internal/modcall/` (neu): `Client` (Do/Health, frisches Token je Anfrage, TCP/Unix über `ingress.ParseUpstream`, Zeitlimits 2/15/30 s, keine Weiterleitungen, kein Cookie, Antwortgrenze als Parameter, Health 1 MiB, Fehler ohne URL), `Verify`, `ParseJWKS`, `Reject`.
- `core/cmd/vos-core/modulehealth.go` (+Test), `main.go`: `vos-core module-health <id>`.
- `sdk/pflicht-endpunkte.md`: Vertrag mit Prüfregeln 1–6, Ablehnung, Vektorformat.
- `sdk/testdata/vos-call/{jwks.json,cases.json}`: 39 Fälle (6 gültig), JWKS nur öffentlich; erzeugt mit `go test ./core/internal/modcall -run TestVectors -update`.
- `docs/ingress.md` (Restrisiko), `docs/module-anmeldung.md` (Verweis), `docs/cli.md` (Abschnitt „Server-Befehl: Modul prüfen“).
Prüfungen: ./scripts/check – grün (web übersprungen, kein node_modules im Worktree)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Akzeptanzkriterien → Tests: 1 `modcall.TestVerify` (dieselben Fälle wie die Vektoren) + `oidc.TestCallToken` (echtes ID-Token des Providers abgelehnt); 2 `oidc.TestCallToken`; 3 `modcall.TestClient` (TCP und Unix-Socket), `TestClientErrorsHideTarget`, `TestClientRefusesTargets`; 4 `TestModuleHealth`, `TestModuleHealthRefuses`; 5 `modcall.TestVectors`; 6 Ingress-Tests unverändert; 7 Log-Puffer in `TestClient`, `TestClientErrorsHideTarget`, `TestModuleHealth` (auch Prüfprotokoll unverändert).
- Bewusste Verschärfungen gegenüber dem Wortlaut der Spec (im Vertrag beschrieben, in den Vektoren abgedeckt): genau ein `Authorization`-Header; Schema `Bearer` ohne Rücksicht auf Groß-/Kleinschreibung (RFC 7235); Token ≤ 4096 Zeichen; Header mit `crit` abgelehnt; alle Claims Pflicht mit Typ (`aud` nur String, `iat`/`exp` ganze Zahl), `jti` nicht leer; `exp > iat`; Claim-Namen exakt (Go-Structs würden sie case-insensitiv lesen, deshalb Map-Dekodierung); base64url strikt.
- `NewCallSigner` legt keinen Schlüssel an (anders als `oidc.New`): Ein Schlüssel, den der laufende Kern nicht hat, stünde nicht in dessen JWKS. Ohne Schlüssel endet `module-health` mit Exit 1 und Hinweis „Start vos-core once“; die Spec nennt den Fall nicht ausdrücklich, Exit 1 fällt unter „sonst“.
- `Provider` bekommt (noch) keine Methode für Aufruf-Tokens im laufenden Kern; #23/#24 können `CallSigner` dort ergänzen.
- `modcall.Client` verweigert Targets außerhalb `/vos/` und solche, die nicht Byte für Byte so gesendet würden (`ErrInvalidTarget`), damit `vos_path` stets dem gesendeten Target entspricht.
- Nicht angefasst: `core/internal/supervisor`, `web/`, Migrationen, `docs/architektur.md`.
