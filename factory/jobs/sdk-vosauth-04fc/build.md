## Runde 1
Status: FERTIG
Commits:
- 4a0aec8 sdk/vosauth: move token checks from imkerei into the SDK
- 20babc1 sdk/vosauth: add code flow helpers, use them in imkerei

Geändert:
- `modules/imkerei/internal/vosauth/*` → `sdk/vosauth/*` (git mv, eigener Commit nur mit Verschiebung und Importpfaden, damit `git log --follow` sauber bleibt; `call.go`, `idtoken.go`, `jwks.go` inhaltlich unverändert).
- `sdk/vosauth/jose.go`: nur der Paketkommentar entfällt, er steht jetzt in `doc.go`.
- `sdk/vosauth/doc.go`: Paketkommentar mit Verweis auf `sdk/pflicht-endpunkte.md`, `docs/module-anmeldung.md` und die Testvektoren.
- `sdk/vosauth/oidc.go`: `NewSecret`, `AuthRequest`/`AuthorizeURL`, `ClientCredentials`/`ExchangeCode`, Code aus `session.newSecret`, `Login` und `redeem` übernommen (gleiche Konstanten 64 KiB/10 s, gleiche Fehlertexte, gleiche Reihenfolge von Status- und Größenprüfung); neu nur `Prompt`, der bei leerem Wert fehlt.
- `sdk/vosauth/vosauth_test.go`: Vektorpfad `../testdata/vos-call/`, Helfer statt `vostest` (Fälle unverändert).
- `sdk/vosauth/keys_test.go`: Kopie von `modules/imkerei/internal/vostest` als ungeexportierte Testhelfer, weil `sdk/` keinen Modul-Code importieren darf (und Go `internal/` von außen ohnehin verbietet).
- `sdk/vosauth/oidc_test.go`: tabellengetrieben `AuthorizeURL` (exakte Query wie der bisherige Login, mit `prompt`, maskierte Werte), `ExchangeCode` (Basic mit Sonderzeichen in id/secret nach RFC 6749 §2.3.1, alle Form-Felder, Content-Type/Accept, Status 400/500, genau 64 KiB ok, 64 KiB+ zu groß, fehlendes/leeres `id_token`, kein JSON, Frist ≤ 10 s am Request-Kontext, langsamer Kern, kaputter Endpunkt; Fehlertexte enthalten weder Code, Verifier, Secret, Token noch den Endpunkt-Pfad), `NewSecret` (32 Byte base64url).
- `sdk/vosauth/imports_test.go`: hält fest, dass das Paket nur Standardbibliothek und `sdk/` importiert (AK 7).
- `modules/imkerei/internal/session/oidc.go`, `session.go`: rufen `vosauth.NewSecret`, `vosauth.AuthorizeURL`, `vosauth.ExchangeCode`; `redeem`, `newSecret` und die Konstanten dazu entfallen. Cookies, Ablage, Callback-Prüfungen, Seiten und Logs unverändert.
- `modules/imkerei/cmd/imkerei/main.go`, `internal/api/server.go`, `internal/api/env_test.go`, `internal/api/vos_test.go`: nur Importpfad.
- `modules/imkerei/Dockerfile`: `COPY sdk/vosauth ./sdk/vosauth`; `Dockerfile.dockerignore`: `!sdk/vosauth`, `sdk/**/testdata`, `sdk/**/*_test.go`.
- `sdk/pflicht-endpunkte.md`: Hinweis in „Prüfung im Modul“ und „Go-Referenz“, dass Go-Module `sdk/vosauth` nutzen.
- `docs/architektur.md`: Absatz in Abschnitt 4 zu importierbaren Go-Paketen in `sdk/`, Zeile `sdk/` in Abschnitt 12 ergänzt.
- `modules/imkerei/README.md`: Zeile `internal/vosauth` entfernt, Verweis auf `sdk/vosauth` bei `internal/session` (sonst zeigte die Tabelle auf ein Paket, das es nicht mehr gibt).

Prüfungen:
- `./scripts/check` – grün (web übersprungen, im Worktree kein `node_modules`; keine Änderung unter `web/`). Protokoll `.cache/check.log`.
- `go test -race -count=1 ./sdk/vosauth/... ./modules/imkerei/...` in `golang:1`, `CGO_ENABLED=1` – grün (`.cache/race.log`).
- `docker build -f modules/imkerei/Dockerfile .` – grün; Build-Stufe enthält unter `/src/sdk` nur `vosauth/{doc,oidc,jwks,idtoken,call,jose}.go`, das Endimage (scratch) nur `/imkerei`, `/data`, `/LICENSE`, `/NOTICE` (`.cache/docker-build.log`). Tag `vereinos-imkerei:sdk-vosauth-04fc` bleibt stehen, die Build-Stufe habe ich wieder entfernt.
- `./scripts/browsercheck` (Modul-Modus, echte Anmeldung über den Testkern) – 80/80 grün (`.cache/browsercheck/20261104T143744Z`).
- `go list -deps ./sdk/vosauth`: außer `codeberg.org/oerm/vereinos/sdk/vosauth` nur Standardbibliothek (inkl. ihrer `vendor/golang.org/x/...`). `go.mod`, `go.sum`, `sdk/testdata`, `core/` gegenüber dem Basis-Commit 76093f9 unverändert.
- `git log --follow sdk/vosauth/call.go` zeigt e541ae4 „Imkerei: Go backend …“.
- `grep -rn "imkerei/internal/vosauth" .` findet nichts.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Diff für Diff vergleichen: `git show 4a0aec8` ist reine Verschiebung (call/idtoken/jose/jwks 100 % gleich); in `20babc1` `sdk/vosauth/oidc.go` gegen das entfernte `redeem`/`Login` aus `session/oidc.go` legen.
- `ClientCredentials` hat die Felder `ID` und `Secret` (die Spec nennt den Typ, nicht die Felder).
- `ExchangeCode` mit `client == nil` würde wie vorher `redeem` paniken; der Doc-Kommentar verlangt einen Client mit Zeitlimits. Bewusst nicht geändert, um das Verhalten byte-gleich zu halten.
- `keys_test.go` dupliziert `modules/imkerei/internal/vostest` (Testcode). Ein öffentliches Testpaket im SDK wäre eine API-Erweiterung außerhalb der Spec; Kandidat für b-ii, wenn der Chat dieselben Helfer braucht.
