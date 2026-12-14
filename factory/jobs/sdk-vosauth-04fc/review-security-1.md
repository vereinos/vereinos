# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Prüfschritte unverändert: `sdk/vosauth/call.go`, `idtoken.go` und `jwks.go` sind byte-gleich mit `main:modules/imkerei/internal/vosauth/*`. In `jose.go` fehlt nur der Paketkommentar, der jetzt in `doc.go` steht. Reihenfolge der Schritte 1–5, Konstanten (MaxTokenLen, ClockSkew, MaxCallLifetime, maxSafeInt), Prüfungen von typ/alg/kid, Neuladen der JWKS höchstens alle 60 s, `Reject`/`RejectBody` und der nicht offengelegte Grund von `ErrInvalidToken` sind gleich geblieben.
- `sdk/vosauth/oidc.go` gegen das entfernte `redeem`/`Login`/`newSecret`: Form-Felder, `client_secret_basic` mit `url.QueryEscape`, Zeitlimit 10 s, höchstens 64 KiB (LimitReader +1), Status- vor Größenprüfung, `url.Error` ausgepackt (Endpunkt-URL nicht im Fehler), feste Fehlertexte, leeres `id_token` abgelehnt. PKCE S256, `scope=openid`, state/nonce/verifier aus `crypto/rand` (32 Byte). `Prompt` wird nur gesetzt, wenn es nicht leer ist, und die Imkerei setzt es nicht. Aufrufparameter in `session` (`m.cfg.Client`, `m.tokenURL`, `m.redirectURI`, `p.verifier`) passen zu vorher.
- Callback-Prüfungen in `session` (state, iss, error-Code, Code-Länge 512) sind unverändert. Das Log `session: token endpoint` enthält nur den Fehler ohne Code oder Token. `session_test.go` ist unverändert.
- Vektortest: Pfad `../testdata/vos-call/`, Schleife über die Fälle unverändert. `go test ./sdk/vosauth/... ./modules/imkerei/...` ist grün (selbst ausgeführt). `sdk/testdata`, `core/`, `go.mod` und `go.sum` sind unverändert.
- Modulgrenze: `sdk/vosauth` nutzt nur die Standardbibliothek. `imports_test.go` sichert das ab, es gibt keinen Import aus `core/internal` oder `modules/`.
- Testschlüssel: `keys_test.go` erzeugt die Schlüssel zur Laufzeit, es stehen keine privaten Schlüssel im Code.
- Image: Die Dockerignore-Allowlist schließt `sdk/**/testdata` und `sdk/**/*_test.go` nach `!sdk/vosauth` aus (die letzte passende Regel gilt). `COPY` nimmt nur `sdk/vosauth`. Das Endimage ist `scratch` mit `/imkerei`, `/data`, `LICENSE` und `NOTICE` und läuft als `USER 65532:65532` (am Image-Tag geprüft).
- Lieferkette: keine neue Abhängigkeit. DSGVO: keine neuen Daten, Logs oder Löschfristen.
Urteil: OK
