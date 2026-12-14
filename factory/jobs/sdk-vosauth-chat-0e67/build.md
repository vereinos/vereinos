## Runde 1
Status: FERTIG
Commits: 0f6463a chat: verify tokens and sign in through sdk/vosauth
Geändert:
- `sdk/vosauth/jwks.go` – `CacheOptions` + `NewCacheWith`; Feld `failed` neben `fetched`, nach einem Fehler gilt `RetryAfterError` statt `Refetch`; Zeitlimit konfigurierbar; `NewCache` = `NewCacheWith` mit Nullwerten (60 s / 60 s / 10 s wie vorher). Neu: `client == nil` ergibt einen Client mit dem Zeitlimit (vorher Panik), das ersetzt die Vorgabe aus `vostoken.NewKeys`.
- `sdk/vosauth/discovery.go` (neu) – `Issuer`/`NewIssuer`/`IssuerOptions`/`Get`: `Static` sofort; sonst `issuer` aus dem Discovery-Dokument (Status 200, ≤ 64 KiB, nicht leer, `Accept: application/json`), erster Erfolg dauerhaft, nach Fehler frühestens nach `RetryAfterError` (Nullwert 60 s, Zeitlimit 10 s). Die Sperre wird beim Laden gehalten wie in `vostoken.Keys.Issuer`.
- `sdk/vosauth/idtoken.go` – `nonce` mit `subtle.ConstantTimeCompare`.
- `sdk/vosauth/doc.go` – `Issuer` in der Paketübersicht.
- `sdk/vosauth/options_test.go` (neu) – `RetryAfterError` (503 und kaputtes JSON → 5 s, danach Erfolg → `Refetch`), Nullwerte von `NewCacheWith`, Zeitlimit; `Issuer` statisch (keine Anfrage), aus Discovery mit Wartezeit nach Fehler und dauerhaftem Erfolg, abgelehnt bei 404, leerem/fehlendem/falsch typisiertem `issuer`, kein JSON, > 64 KiB, ohne URL; Zeitlimit.
- `sdk/vosauth/vosauth_test.go` – zwei Nonce-Fälle (Präfix, länger) für den neuen Vergleich.
- `modules/chat/internal/subject` (neu) – `MaxLen`, `Valid` unverändert aus `vostoken`, mit Tabellentest.
- `modules/chat/internal/vos/vos.go` – `Handler` hat `Keys`, `Issuer`, `ModuleID` statt `Verifier`; `verify` holt den Issuer, dann `vosauth.VerifyCall`; fehlt eins davon oder schlägt etwas fehl → `vosauth.Reject`. `subject()` heißt jetzt `querySubject()` (Namenskonflikt mit dem Paket).
- `modules/chat/internal/login/login.go` – `NewSecret`, `AuthorizeURL` (`Prompt: "none"` bei `silent=1`), `ExchangeCode`, `VerifyIDToken` mit `Issuer: settings.Issuer`, `ClientID: settings.ClientID`, danach `subject.Valid`; `New` nimmt `vosauth.Keys`. Cookies, `validRandom`, Callback-Prüfungen, Fehlercodes und Logs unverändert.
- `modules/chat/internal/api/api.go` – `subject.Valid` (Import als `subj`, weil die Handler einen Parameter `subject` haben).
- `modules/chat/cmd/vos-chat/main.go` – Cache (60 s / 5 s / 5 s) und Issuer (`Static: cfg.Issuer`, 5 s / 5 s) nur bei gesetztem `CoreURL`; fehlgeschlagene JWKS-Ladevorgänge werden als Warnung geloggt (wie in der Imkerei; nur Fehlertext, kein Token).
- `modules/chat/internal/vostoken/` – gelöscht.
- Tests Chat: `login_test` (Konstruktor, `NewSecret`, Fehlercode jetzt im Body geprüft, neue Fälle „aud as list“, „no name“, „sub with space“ → `invalid_id_token`, Parameterzahl bei `/login` und `/login?silent=1`), `vos_test` (Konstruktor über `keysOf`, neuer `TestIncompleteHandlerRefuses`), `main_test` (neu `TestIssuerFromDiscovery`: Proxy vor `fakecore`, Discovery zuerst 503 → 401 `unauthorized\n`, nach 5 s − 1 ns keine neue Anfrage, nach 5 s angenommen, danach keine Anfrage mehr).
- `modules/chat/Dockerfile`, `Dockerfile.dockerignore` – `COPY sdk/vosauth`, `!sdk/vosauth`, `sdk/**/*_test.go`, `sdk/**/testdata`.
- `modules/chat/README.md` – Paketübersicht (`vostoken` raus, `subject` rein, Verweis auf `sdk/vosauth`).

Prüfungen:
- `./scripts/check` – grün (mit `pnpm install --frozen-lockfile` in `web/`; Protokoll `WT/.cache/check.log`).
- `go test -race -count=1 ./sdk/vosauth/... ./modules/chat/... ./modules/imkerei/...` in `golang:1`, `CGO_ENABLED=1` – grün (`WT/.cache/race.log`).
- `docker build -f modules/chat/Dockerfile .` – läuft durch; Build-Kontext mit derselben `.dockerignore` geprüft: aus `sdk/` nur die sieben Nicht-Test-Dateien von `sdk/vosauth`, 0 `_test.go`/`testdata` im Kontext. Hilfsimages danach entfernt.
- `grep -rn "internal/vostoken" .` – nichts; `go list -deps ./modules/chat/...` – kein `core/internal`; `go.mod`/`go.sum` und `modules/imkerei/` unverändert.
- `TestImage` des Chats (`VOS_CHAT_IMAGE_TEST=1`) nicht gelaufen (braucht lokales Go mit Docker-CLI).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Abweichungen 1–3 sind im `login_test` als Fälle abgebildet („aud as list“, „no name“; 16 KiB deckt `sdk/vosauth` ab). Abweichung 4: der Tausch-Fehler im Log enthält keine URL mehr (`ExchangeCode` packt `url.Error` aus), JWKS-Fehler erscheinen jetzt über `OnError` als eigene Warnung „loading the JWKS of the core failed“ mit `vosauth: jwks: …` (vorher nur eingebettet im `invalid_id_token`-Log). Abweichung 5: Der Issuer wird vor jeder Prüfung geholt, also auch für Anfragen ohne Token. Ohne konfigurierten Issuer kann so eine unauthentifizierte Anfrage das Discovery-Dokument laden lassen – höchstens einmal pro 5 s nach Fehler, nach dem ersten Erfolg nie mehr, also nicht häufiger als die JWKS-Ladevorgänge. So steht es in der Spec („holt den Issuer und ruft dann `VerifyCall`“).
- Chat nutzt für die Aufruf-Prüfung `cfg.ModuleID` wie vorher (nicht die Konstante `moduleID` aus `vos.go`). Ein leerer `ModuleID` im Handler weist alles ab.
- Neben der Spec: `NewCacheWith`/`NewIssuer` vertragen `client == nil` (Client mit Zeitlimit). Ohne das hätte der Chat in Produktion (dort ist `options.client` nil) beim ersten Laden eine Panik ausgelöst. `NewCache` der Imkerei bekommt immer einen Client und merkt davon nichts.
- `login` prüft `s.keys != nil` vor `VerifyIDToken` (sonst Panik). Wegen `cfg.SignIn()` ⇒ `CoreURL` kommt das nicht vor, ist aber billig.
- `records.go` des Chats unberührt (paralleler Job sdk-records-v2-8de6).

## Runde 2
Status: FERTIG
Commits: 7aedbbd vosauth: refuse empty typ header, fix chat package overview
Geändert:
- `sdk/vosauth/jose.go` – `checkHeader` lehnt ein vorhandenes, aber leeres `typ` ab (wie früher `vostoken`); fehlendes `typ` bleibt beim ID-Token erlaubt.
- `sdk/vosauth/vosauth_test.go` – ID-Token-Fälle „empty typ“ und „typ not a string“ (beide abgelehnt).
- `modules/chat/README.md` – Paketübersicht: Prüfung der Aufruf-Tokens steht jetzt bei `internal/vos`, `internal/login` nennt nur ID-Token, JWKS, Issuer, Code-Flow.
Prüfungen: ./scripts/check – grün (Protokoll `.cache/check-r2.log`); `go test -race -count=1 ./sdk/... ./modules/chat/... ./modules/imkerei/...` im Image golang:1 mit CGO_ENABLED=1 – grün (`.cache/race-r2.log`), darin die Testvektoren `sdk/testdata/vos-call`, die Chat- und die Imkerei-Tests.
Review-Punkte:
- review-security-1 [niedrig] leeres `typ`: behoben, mit Testfall.
- review-code-1 [niedrig] README-Paketübersicht: behoben.
Hinweise für Reviewer: Aufruf-Token waren schon vorher bei leerem `typ` abgelehnt (nur `vos-call+jwt` erlaubt); die Änderung wirkt praktisch nur auf ID-Token. Der Kern stellt kein Token mit leerem `typ` aus, Aufruf- und ID-Token des Kerns bleiben gültig (Vektoren und Modul-Tests grün).
