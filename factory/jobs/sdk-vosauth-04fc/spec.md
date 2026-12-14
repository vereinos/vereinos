# SDK-Paket sdk/vosauth (Teil b-i: Paket + Imkerei)

## Ziel
Imkerei und Chat prüfen Aufruf-Token des Kerns, JWKS und ID-Token heute mit je eigenem Code. Zwei Kopien sicherheitskritischer Logik laufen auseinander, und jedes neue Modul bräuchte eine dritte. Danach gibt es ein gemeinsames, gegen `sdk/testdata/vos-call` getestetes Go-Paket `sdk/vosauth`. Die Imkerei nutzt es und verhält sich dabei genau wie vorher.

## Umfang
- **Einbindung (festgelegt):** Es gibt nur ein Go-Modul (`go.mod` im Wurzelverzeichnis, `codeberg.org/oerm/vereinos`). Module importieren `codeberg.org/oerm/vereinos/sdk/vosauth` so, wie `sdk/vosconform` heute `sdk/contracts` importiert. Kein eigenes `go.mod`, keine neue externe Abhängigkeit (nur Standardbibliothek).
- **Neues Paket `sdk/vosauth/`:** Es entsteht durch `git mv` aus `modules/imkerei/internal/vosauth/`, damit die Historie erhalten bleibt (`call.go`, `idtoken.go`, `jose.go`, `jwks.go`, `vosauth_test.go`). Die öffentliche API bleibt unverändert: `VerifyCall`, `CallClaims`, `CallGuard`, `Reject`, `RejectBody`, `ErrInvalidToken`, `Keys`, `KeySet`, `ParseJWKS`, `Cache`/`NewCache`, `RefetchInterval`, `VerifyIDToken`, `IDTokenCheck`, `Identity` sowie die Konstanten. Paketkommentar (`doc.go`) mit Verweis auf `sdk/pflicht-endpunkte.md`.
- **Neu in `sdk/vosauth/oidc.go`:** die Bausteine des Code-Flows, herausgelöst aus `modules/imkerei/internal/session/oidc.go`, Verhalten byte-gleich:
  - `NewSecret() string`: 32 Byte aus `crypto/rand`, base64url ohne Padding.
  - `AuthorizeURL(authorizeEndpoint string, a AuthRequest) string`. `AuthRequest{ClientID, RedirectURI, State, Nonce, Verifier, Prompt}` ergibt response_type=code, scope=openid und PKCE S256. `Prompt` wird nur gesetzt, wenn nicht leer (für den Chat in b-ii).
  - `ExchangeCode(ctx, client *http.Client, tokenEndpoint string, c ClientCredentials, code, redirectURI, verifier string) (idToken string, err error)`: client_secret_basic mit form-kodierten Teilen (RFC 6749 §2.3.1), Zeitlimit 10 s, Antwort höchstens 64 KiB. Fehler enthalten nur Statuscodes oder feste Texte, nie Code oder Token (wie `redeem` heute).
- **Imkerei umstellen:** Die Importe in `cmd/imkerei/main.go`, `internal/api/server.go` und `internal/session/*.go` zeigen auf `sdk/vosauth`. `session` behält Cookies, Ablage der laufenden Anmeldungen, Callback-Prüfungen (state, iss, error-Code, Code-Länge), UI-Seiten und Logs. Es ruft nur noch `vosauth.NewSecret`, `vosauth.AuthorizeURL` und `vosauth.ExchangeCode` auf, `redeem` und `newSecret` entfallen.
- **Tests:** Der Vektortest ist mitgewandert (Pfad `../testdata/vos-call/` anpassen). Neue tabellengetriebene Tests für `AuthorizeURL` (exakte Query) und `ExchangeCode` mit `httptest.Server`: Basic-Header mit Sonderzeichen in id/secret, Form-Felder, Status ≠ 200, zu große Antwort, fehlendes `id_token`, Zeitlimit, keine Token oder Codes in Fehlertexten. `session_test.go` bleibt inhaltlich unverändert und grün.
- **Image-Bau Imkerei:** `modules/imkerei/Dockerfile` bekommt `COPY sdk/vosauth ./sdk/vosauth`. `modules/imkerei/Dockerfile.dockerignore` bekommt `!sdk/vosauth` und schließt `sdk/**/*_test.go` und `sdk/**/testdata` aus.
- **Doku:** In `sdk/pflicht-endpunkte.md` (Abschnitt zur Prüfung des Aufruf-Tokens) steht ein kurzer Hinweis, dass Go-Module `sdk/vosauth` nutzen sollen. Dazu ein Absatz in `docs/architektur.md` Abschnitt 4 oder 12, dass `sdk/` auch importierbare Go-Pakete für Module enthält.

## Nicht im Umfang
- Chat (`modules/chat/internal/vostoken`, `login`): siehe „Später“.
- Änderungen an Prüfregeln, Konstanten, Fehlertexten, HTTP-Antworten, Cookie-Namen oder Logs der Imkerei.
- Änderungen am Kern (`core/internal/modcall`, `oidc`, `jws`) und an den Testvektoren.

## Akzeptanzkriterien
1. `./scripts/check` ist grün, auch `gofmt` und `go vet`.
2. `go test ./sdk/vosauth/...` führt jeden Fall aus `sdk/testdata/vos-call/cases.json` gegen `VerifyCall` aus. Jeder Fall liefert das erwartete `valid`, ungültige Fälle liefern `errors.Is(err, ErrInvalidToken)`.
3. `modules/imkerei/internal/vosauth/` existiert nicht mehr. `grep -rn "imkerei/internal/vosauth" .` findet nichts.
4. `go test ./modules/imkerei/...` ist grün, ohne inhaltliche Änderung an `session_test.go` oder den API-Tests. Erlaubt sind nur angepasste Importpfade.
5. `git log --follow sdk/vosauth/call.go` zeigt die Historie aus der Imkerei.
6. Die Tests von `AuthorizeURL` und `ExchangeCode` decken die Fälle aus „Umfang“ ab. `AuthorizeURL` ohne `Prompt` ergibt dieselbe URL wie der bisherige `Login`-Handler.
7. `go list -deps ./sdk/vosauth` enthält außer `codeberg.org/oerm/vereinos/sdk/...` nur Pakete der Standardbibliothek. `go.mod` und `go.sum` sind unverändert.
8. `docker build -f modules/imkerei/Dockerfile .` läuft durch, und das Image enthält keine Testdateien und keine Testdaten von `sdk/`.
9. `go test ./core/internal/modcall/...` ist grün; die Vektoren sind unverändert.

## Sicherheit & Datenschutz
- Sicherheitskritisch: Reihenfolge und Inhalt der Prüfschritte 1–5 aus `sdk/pflicht-endpunkte.md` bleiben exakt. Das Review vergleicht Diff für Diff, dass nur verschoben bzw. extrahiert wurde.
- `ErrInvalidToken` trägt den Grund nur für Tests. Er erreicht nie Aufrufer oder Logs, `Reject` antwortet immer gleich.
- `ExchangeCode` gibt weder Code noch Verifier, Client-Secret oder Token in Fehlern aus. Token und `sub`/`name` gelangen nie in Logs.
- Modulgrenze: `sdk/vosauth` importiert nichts aus `core/internal` oder `modules/`. Module importieren weiterhin nur `sdk/`.
- Es kommen keine neuen personenbezogenen Daten und keine neuen Löschfristen hinzu.

## Vorbild
Die eigene Imkerei-Implementierung, die bereits gegen die Vektoren läuft, wird zur Referenz befördert. Das entspricht dem Gedanken eines gemeinsamen Add-on-SDK (Home Assistant), wo Module Hilfsbibliotheken nutzen statt Protokollcode zu kopieren.

## Später
- **Teil b-ii, Chat umstellen:** `vostoken` und `login` auf `sdk/vosauth`. Vorher muss geklärt werden, wie die heutigen Abweichungen im Paket abgebildet werden, ohne das Verhalten des Chats zu ändern:
  - `Keys` mit Issuer aus dem Discovery-Dokument des Rückkanals und `failRetry` 5 s nach einem fehlgeschlagenen Laden, statt `RefetchInterval` 60 s.
  - `fetchTimeout` 5 s statt 10 s.
  - `VerifyIDToken` gibt nur `sub` zurück, mit `MaxSubjectLen` 255, `ValidSubject` und `aud` als Array.
  - `prompt=none` (silent).
  - Die Fehlercodes `invalid_state`, `invalid_issuer` usw. bleiben im Chat.

  Dazu gehören COPY und Dockerignore für das Chat-Image.
- Optionaler `CallGuard`-Konformtest in `sdk/vosconform`, der ein Modul gegen die Vektoren prüft.
