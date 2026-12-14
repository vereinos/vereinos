# Chat auf sdk/vosauth umstellen (SDK Teil b-ii)

## Ziel
Der Chat prüft Aufruf-Token, JWKS und ID-Token noch mit eigenem Code (`modules/chat/internal/vostoken`), und `login` baut den Code-Flow selbst nach. Damit gibt es zwei Kopien sicherheitskritischer Logik. Danach nutzt der Chat dasselbe Paket `sdk/vosauth` wie die Imkerei. Nach außen verhält er sich gleich, die wenigen Abweichungen sind unten einzeln begründet und mindestens so streng wie vorher.

## Umfang
- **`sdk/vosauth/jwks.go`, Optionen für `Cache`:** `NewCacheWith(url string, client *http.Client, o CacheOptions) *Cache` mit `CacheOptions{Now, OnError, Refetch, RetryAfterError, Timeout}`. Ein Nullwert bedeutet den heutigen Wert: `RefetchInterval` 60 s, nach Fehler ebenfalls 60 s, Zeitlimit 10 s. `NewCache` ruft `NewCacheWith` mit Nullwerten auf, die Imkerei bleibt unverändert. Nach einem fehlgeschlagenen Laden gilt `RetryAfterError` statt `Refetch` (dazu ein Feld für das letzte Ergebnis neben `fetched`).
- **Neu `sdk/vosauth/discovery.go`:** `Issuer` mit `NewIssuer(discoveryURL, client, IssuerOptions{Now, Static, RetryAfterError, Timeout})` und `(*Issuer).Get(ctx) (string, error)`. Ist `Static` gesetzt, wird sofort dieser Wert geliefert. Sonst wird `issuer` aus `<core>/.well-known/openid-configuration` des Rückkanals gelesen (höchstens 64 KiB, Status 200, nicht leer). Der erste Erfolg gilt dauerhaft, nach einem Fehler wird frühestens nach `RetryAfterError` neu geladen. Das entspricht genau `vostoken.Keys.Issuer`.
- **`sdk/vosauth/idtoken.go`:** `nonce` wird mit `subtle.ConstantTimeCompare` verglichen wie bisher im Chat. Das ändert nach außen nichts. Sonst bleibt die Datei unverändert.
- **Chat, Aufruf-Token (`internal/vos`, `cmd/vos-chat/main.go`):** `main` baut `vosauth.NewCacheWith(cfg.CoreURL+"/oidc/jwks", client, {Refetch: 60 s, RetryAfterError: 5 s, Timeout: 5 s})` und `vosauth.NewIssuer(cfg.CoreURL+"/.well-known/openid-configuration", client, {Static: cfg.Issuer, RetryAfterError: 5 s, Timeout: 5 s})`. Ist `CoreURL` leer, gibt es keinen Cache, und jeder Aufruf wird abgewiesen wie heute. `vos.Handler` holt den Issuer und ruft dann `vosauth.VerifyCall`. Bei jedem Fehler, auch wenn der Issuer unbekannt ist, antwortet `vosauth.Reject`.
- **Chat, Anmeldung (`internal/login`):** `random()` wird durch `vosauth.NewSecret` ersetzt, der Aufbau der URL durch `vosauth.AuthorizeURL` (`Prompt: "none"` bei `silent=1`) und `exchange` durch `vosauth.ExchangeCode`. Das ID-Token prüft `vosauth.VerifyIDToken` mit `Issuer: settings.Issuer` (bei vollständiger Anmeldekonfiguration immer gesetzt) und `ClientID: settings.ClientID`. Danach kommt zusätzlich `subject.Valid(id.Sub)`, sonst `invalid_id_token`. Cookies, `validRandom`, Callback-Prüfungen, Fehlercodes (`invalid_state`, `invalid_issuer`, `token_exchange_failed`, `invalid_id_token`, `oauthErrors`) und Logs bleiben im Chat. `login.New` erhält statt `*vostoken.Verifier` die `vosauth.Keys`.
- **Neu `modules/chat/internal/subject`:** `MaxLen = 255` und `Valid(s)` (1–255 druckbare ASCII-Zeichen ohne Leerzeichen), unverändert aus `vostoken` übernommen. `api` und `vos` nutzen `subject.Valid`.
- **`modules/chat/internal/vostoken/` wird gelöscht.** Die Tests ziehen um: Vektoren und ID-Token-Fälle sind in `sdk/vosauth` schon abgedeckt. Neu in `sdk/vosauth`: Tests für `RetryAfterError`, `Timeout` und `Issuer` (statisch, aus Discovery, Wartezeit nach Fehler, zu große Antwort, leerer `issuer`). Diese Fälle stammen aus `TestUnknownKidReload` und `TestIssuerFromDiscovery`. Der Chat bekommt einen Test für `subject.Valid`, sein `login_test` einen Fall „sub mit Leerzeichen → invalid_id_token“. Die Chat-Tests nutzen weiter `internal/fakecore`.
- **Image:** `modules/chat/Dockerfile` bekommt `COPY sdk/vosauth ./sdk/vosauth` vor `COPY modules/chat`. `Dockerfile.dockerignore` bekommt `!sdk/vosauth`, `sdk/**/*_test.go` und `sdk/**/testdata`, wie bei der Imkerei.

### Abweichungen im Verhalten (bewusst, jeweils mindestens gleich streng)
1. `aud` als Liste mit einem Eintrag wird abgelehnt (sdk nimmt nur einen String an). Der Kern stellt `aud` immer als String aus (`core/internal/oidc/http.go`). Den Testfall „aud as list“ ändern wir auf „wird abgelehnt“.
2. Das ID-Token muss `name` enthalten (höchstens 512 Zeichen) und darf `vos_rights` nur innerhalb der Grenzen tragen. Der Kern setzt `name` immer (ohne `omitempty`).
3. Das ID-Token darf höchstens 16 KiB groß sein statt 64 KiB. Token des Kerns sind weit kleiner.
4. Laden des JWKS: Gleichzeitige Anfragen teilen sich ein Laden, und die Sperre wird dabei nicht gehalten (Verhalten von `Cache`). Fehlertexte im Log heißen `vosauth: …` statt `vostoken: …`, beim Tausch des Codes erscheint die URL nicht mehr im Fehler.
5. Beim Aufruf-Token wird der Issuer vor dem Schlüssel ermittelt. Die Antwort bleibt in jedem Fall `Reject`.

## Nicht im Umfang
- Gemeinsames Testpaket `sdk/vosauth/vosauthtest`: Der Chat braucht es nicht (er hat `fakecore`). Ein Paket außerhalb von `_test.go` käme außerdem in die Image-Kontexte.
- Änderungen an der Imkerei, am Kern, an `sdk/testdata/vos-call`, an `CallGuard` und an Cookie-Namen oder Fehlercodes des Chats.
- Migration.

## Akzeptanzkriterien
1. `./scripts/check` ist grün.
2. `modules/chat/internal/vostoken/` existiert nicht mehr, `grep -rn "internal/vostoken" .` findet nichts.
3. `go test ./modules/chat/...` ist grün. Gegenüber vorher ändern sich nur Importe, Konstruktoren und die Fälle der Abweichungen 1–3.
4. `go test ./sdk/vosauth/...` ist grün und enthält die neuen Tests zu `CacheOptions` (fehlgeschlagenes Laden → nächster Versuch frühestens nach `RetryAfterError`, Erfolg → nach `Refetch`, Zeitlimit greift) und zu `Issuer`.
5. `go test ./modules/imkerei/...` ist grün, ohne Änderung an Imkerei-Dateien. `NewCache` verhält sich wie vorher (bestehende Cache-Tests unverändert grün).
6. Chat-Test: Ohne konfigurierten Issuer wird ein gültiges Aufruf-Token angenommen, sobald `/.well-known/openid-configuration` antwortet. Vorher antwortet der Chat mit 401 und dem Body `unauthorized\n`, und nach einem Fehler fragt er frühestens nach 5 s erneut an.
7. Chat-Test: `/login?silent=1` leitet mit `prompt=none` weiter, `/login` ohne `prompt`. Die übrigen Parameter sind identisch zu vorher.
8. `go list -deps ./modules/chat/...` enthält kein `core/internal`, `go.mod` und `go.sum` sind unverändert.
9. `docker build -f modules/chat/Dockerfile .` läuft durch, und der Build-Kontext enthält keine `_test.go` und kein `testdata` aus `sdk/`.

## Sicherheit & Datenschutz
- Die Prüfschritte 1–5 aus `sdk/pflicht-endpunkte.md` laufen für den Chat nun über den vektorgetesteten Code. Das Review prüft jede der Abweichungen 1–5 gegen das alte Verhalten.
- Die Begrenzung der Ladevorgänge bleibt: höchstens ein Laden pro 60 s bei Erfolg, pro 5 s nach Fehler. Gefälschte `kid`s können den Kern nicht häufiger belasten als heute.
- Der Grund in `ErrInvalidToken` erreicht weder Antworten noch Logs zusammen mit Token. Token, Code, Verifier, Secret, `sub` und `name` kommen nie in Logs.
- Der Issuer aus der Discovery ist nur so vertrauenswürdig wie der Rückkanal, der auch das JWKS liefert (wie heute). Er wird nur verwendet, wenn kein Issuer konfiguriert ist.
- Modulgrenze: Der Chat importiert nur `sdk/vosauth`, und `sdk/vosauth` importiert weiterhin nichts aus `core/` oder `modules/`. Es kommen keine neuen Daten und keine neuen Löschfristen hinzu.

## Vorbild
`sdk-vosauth-04fc` (Imkerei auf `sdk/vosauth`). Wie dort zählt die Gleichheit des Verhaltens im Diff. Optionen haben Nullwerte, die das bisherige Verhalten ergeben, nach dem Muster gemeinsamer Hilfsbibliotheken für Add-ons in Home Assistant.

## Später
- `sdk/vosauth/vosauthtest` als gemeinsames Testpaket, sobald ein drittes Modul Testschlüssel braucht.
- `CallGuard` mit dynamischem Issuer (`IssuerFunc`), damit der Chat ihn statt des eigenen Handler-Codes nutzen kann.
- Konformtest für `CallGuard` in `sdk/vosconform`.
