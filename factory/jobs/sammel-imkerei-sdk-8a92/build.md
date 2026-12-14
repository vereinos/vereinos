## Runde 1
Status: FERTIG
Commits: 34f40c2 Share test keys in vosauthtest; CallGuard with dynamic issuer
Geändert:
- `sdk/vosauth/vosauthtest/vosauthtest.go` (verschoben aus `modules/imkerei/internal/vostest`): gemeinsames Testpaket mit `Key`, `NewKey`, `JWKS(keys...)`, `Sign`, `CallToken`, `IDHeader`, `IDClaims`. Nur Standardbibliothek. `JWKS` braucht kein `testing.TB` mehr (Panik nur bei Nicht-P-256), damit Fakecore es im Server-Handler aufrufen kann.
- `sdk/vosauth/vosauthtest/guard_test.go`: neuer Wächter. `go list -deps` für `core/cmd/*` (ohne `vos-testcore`) und `modules/*/cmd/*` darf weder `vosauthtest` noch `…/internal/fakecore` enthalten. Jede `modules/*/Dockerfile.dockerignore` muss `sdk/vosauth/vosauthtest` enthalten und bei einem Modul mit `internal/fakecore` auch dessen Zeile.
- `sdk/vosauth/vosauthtest/imports_test.go`: stellt sicher, dass das Paket nur die Standardbibliothek nutzt.
- `sdk/vosauth/keys_test.go` gelöscht. `vosauth_test.go` und `options_test.go` nutzen jetzt `vosauthtest`.
- `sdk/vosauth/call.go`: `CallGuard` hat die neuen Felder `IssuerFrom` (Interface mit `Get`) und `Refused`. Abgelehnt wird, wenn genau eines von `Issuer`/`IssuerFrom` nicht gesetzt ist, `Get` einen Fehler liefert oder einen leeren Issuer zurückgibt.
- `sdk/vosauth/vosauth_test.go`: `TestCallGuard` ist tabellengetrieben. Abgedeckt sind fester und dynamischer Issuer, `*Issuer` aus einem Discovery-Server, ein `Get`-Fehler, ein fremder Issuer, ein leerer Issuer, beide Felder gesetzt, keines gesetzt, keine Schlüssel und ein fremdes Modul. Jeder Fall läuft mit und ohne `Refused`. Geprüft werden 401, `WWW-Authenticate` und `RejectBody`.
- `sdk/vosconform/conformtest/conformtest.go`: `Options.Raw` sowie `Options.Issuer` und `Options.Kid`. `checkRefusals` sendet health, records, export und erase je ohne Token und mit einem gefälschten Token. Danach muss der Export noch Daten haben.
- `sdk/vosconform/conformtest/conformtest_test.go`: `TestRunWithRaw` lässt das Referenzmodul hinter `CallGuard` laufen. `TestRefusals` zeigt, dass der Test fehlschlägt bei einem Modul ohne Token-Prüfung (8 Fehler) und bei einem, das jedes Bearer-Token annimmt (4 Fehler).
- `modules/chat/internal/fakecore/fakecore.go`: `Key` ist ein Alias auf `vosauthtest.Key`. Eigenes `NewKey`, `JWKS` und `Sign` sind entfallen, Signaturen laufen über `vosauthtest` (Core merkt sich `t`). Sonst unverändert.
- `modules/chat/internal/login/login_test.go`: nutzt `vosauthtest.NewKey` und `Key.Sign`.
- `modules/chat/internal/vos/vos.go`: nutzt `vosauth.CallGuard` mit `IssuerFrom` statt des eigenen `verify`. Ein nil-`*Issuer` wird bewusst nicht zugewiesen, sonst entstünde ein typisiertes nil im Interface. Die Logzeile `call token refused` mit `path` liegt jetzt in `Refused`.
- `modules/chat/internal/vos/vos_test.go`: `TestConformance` setzt `Raw`, `Issuer` und `Kid`. Neu ist `TestRefusalLog`: genau eine Logzeile `{level, msg, path}`, ohne Subject, Token oder Query.
- `modules/imkerei/internal/api/{env,vos}_test.go`: nutzen `vosauthtest`. Die Konformtests setzen `Raw`, `Issuer` und `Kid` (über `conformOptions`).
- `modules/{chat,imkerei}/Dockerfile.dockerignore`: schließen `sdk/vosauth/vosauthtest` aus, Chat zusätzlich `modules/chat/internal/fakecore`.
- `web/imkerei/src/leaflet-private.test.ts`: neuer Leaflet-Wächter. Er prüft die Version, den Pin in `package.json` und ob `_removeTile`/`_abortLoading` Funktionen sind. Mit Test-Doubles ist belegt, dass er rot wird, wenn `_abortLoading` oder `_removeTile` fehlt, die Version abweicht oder `package.json` einen Bereich statt einer festen Version nennt. Jede Fehlermeldung nennt `cspTileLayer in components/map-surface.tsx`.
- `web/imkerei/src/components/map-surface.tsx`: Der Kommentar nennt den Test.
- `web/chat/src/components/composer.tsx`: höchstens eine Datei-Zeile (`failed` vor `wait`). `aria-describedby` verweist nur auf die sichtbare Zeile.
- `web/chat/src/files.test.tsx`: neuer Fall mit einer gescheiterten und einer ladenden Datei. Es gibt genau ein `p[data-failed]` und kein `-wait`. Nach dem Entfernen der gescheiterten Datei erscheint `-wait`, und `aria-describedby` folgt jeweils.
- `web/chat/src/send.test.ts`: neuer Store-Test für `send()`. Mit einer `error`-Datei liefert er `'failed_files'`, mit `uploading`+`queued` liefert er `'uploading'`. Es gibt kein `POST …/messages`, Entwurf und Dateien (dieselbe Liste) bleiben.
- Doku: `sdk/pflicht-endpunkte.md` beschreibt `CallGuard`/`IssuerFrom`/`Refused`, `vosauthtest` und `Raw`. `modules/imkerei/README.md` und `modules/chat/README.md` sind angepasst.
Prüfungen:
- `./scripts/check` grün (`.cache/check.log`). Vorher `pnpm install --frozen-lockfile`.
- `go test -race -count=1` im Image `golang:1` mit `CGO_ENABLED=1` für `sdk/vosauth/...`, `sdk/vosconform/...`, `modules/chat/...` und `modules/imkerei/...`: grün (`.cache/race.log`).
- Gegenproben:
  - Mit `_ "…/vosauthtest"` und `_ "…/fakecore"` in `modules/chat/cmd/vos-chat/main.go` meldet `TestNotInPrograms` beide Pakete.
  - Ohne die Zeile in `modules/imkerei/Dockerfile.dockerignore` schlägt `TestNotInBuildContexts` fehl.
  - Beide Änderungen sind wieder entfernt.
- `go list -deps ./modules/chat/cmd/vos-chat ./modules/imkerei/cmd/...` enthält 0 Treffer für vosauthtest/fakecore.
- Docker-Builds von Chat und Imkerei (Endimage und Stage `build`) gelingen. In der Build-Stage fehlen `sdk/vosauth/vosauthtest`, `modules/chat/internal/fakecore` und `vostest`. Die Test-Images sind wieder gelöscht, kein Prune.
- `./scripts/browsercheck` (Imkerei) mit Exit 0 (`.cache/browsercheck/20261109T124108Z`). `./scripts/browsercheck --module chat` mit Exit 0 (`.cache/browsercheck/20261109T124507Z`).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichung von der Spec:** Außer `Raw` hat `conformtest.Options` die optionalen Felder `Issuer` und `Kid`. Ohne sie kennt `conformtest` den `kid` des Test-Kerns nicht. Das gefälschte Token würde dann schon bei Schritt 2 (unbekannter `kid`) abgelehnt, und die Signaturprüfung bliebe ungetestet. Mit beiden Feldern unterscheidet sich das Token nur in der Signatur. Ohne sie läuft der Test weiter, prüft dann aber schwächer. Chat und Imkerei setzen beide.
- Der Abschnitt mit den abgelehnten Aufrufen läuft vor allen anderen Prüfungen von `Run`. Die Prüfung „Export hat danach noch Daten“ steht dort ausdrücklich mit eigener Meldung.
- `TestCallGuard` behandelt auch einen leeren Issuer aus `Get` ohne Fehler als Ablehnung. Das ist strenger als die Spec, damit der Guard geschlossen bleibt.
- Chat: Liegen Datei-Fehler und Upload gleichzeitig vor, liefert `ChatStore.send` weiter `'uploading'` (Reihenfolge unverändert), die Oberfläche zeigt dagegen `failed`. Die Spec verlangt für den Store nur die beiden Einzelfälle. `send` wird bei gesperrtem Senden ohnehin nicht aufgerufen.
- Fakecore merkt sich `t` aus `New` für Signaturen. Ein `t.Fatal` im Fehlerfall (praktisch unmöglich) käme dann vom Test des Aufrufers.
- `vos-testcore` ist vom Wächter ausgenommen, denn es ist der Kern des Browserchecks und wird nicht ausgeliefert.

## Runde 2
Status: FERTIG
Commits: f220f56 Forge refusal tokens at the module's clock; guard ! re-includes
Geändert:
- `sdk/vosconform/conformtest/conformtest.go` – `Options.Now` (Standard `time.Now`), `forger` stellt das gefälschte Token zu dieser Uhr aus; Kommentar am Import von `vosauthtest`, warum `testing` und Testschlüssel hier zulässig sind.
- `sdk/vosconform/conformtest/conformtest_test.go` – neuer Fall „all but the signature checked“ in `TestRefusals`: Modul (`claimsOnly`) prüft Header, iss, aud, htm, vos_path, iat/exp zu fester Uhr 2026-10-26, nur die Signatur nicht; erwartet 4 Fehler.
- `modules/chat/internal/vos/vos_test.go`, `modules/imkerei/internal/api/vos_test.go` – übergeben ihre Testuhr (`t0` bzw. `e.now`) als `Now`.
- `sdk/vosauth/vosauthtest/guard_test.go` – `excluded`/`reincludes`: nach der (letzten) Ausschlusszeile darf keine `!`-Regel folgen, die denselben Pfad, einen Pfad darunter oder ein Verzeichnis darüber (auch per Wildcard, führender/abschließender `/`) wieder einschließt; tabellengetriebener `TestExcluded`.
- `sdk/vosauth/call.go` – Kommentar am XOR-Ausdruck in `allowed`.
Prüfungen: ./scripts/check – grün (`.cache/check-r2.log`). `go test -race -count=1` (golang:1, CGO_ENABLED=1) für `sdk/vosauth/...`, `sdk/vosconform/...`, `modules/chat/...`, `modules/imkerei/...` – grün (`.cache/race-r2.log`).
Gegenproben:
- Fall „all but the signature checked“ ohne `Now` (Wanduhr): `0 failures, want 4` – das Modul wäre durchgekommen; mit `Now` rot wie verlangt (`.cache/gegenprobe-now.log`).
- `!sdk/vosauth` ans Ende von `modules/chat/Dockerfile.dockerignore` gehängt: `TestNotInBuildContexts` rot mit „!sdk/vosauth after sdk/vosauth/vosauthtest takes it back in“; danach zurückgesetzt (`.cache/gegenprobe-dockerignore.log`).
Review-Punkte:
- review-security-1 #1 (Testuhr im Forger): behoben, mit Gegenprobe.
- review-security-1 #2 (`!`-Regel nach der Ausschlusszeile): behoben, mit Gegenprobe.
- review-code-1 #1 (Kommentar zum Import von vosauthtest): behoben.
- review-code-1 #2: laut Review kein Nachbesserungsbedarf, nichts geändert.
- review-code-1 #3 (Kommentar am XOR): behoben.
Hinweise für Reviewer: `reincludes` folgt der Regel „letzte passende Zeile gewinnt“ vereinfacht mit `path.Match` je Pfadebene; `**` wird dabei wie `*` behandelt (genau eine Pfadebene); eine `!`-Regel mit `**` über mehrere Ebenen (z. B. `!**/vosauthtest`) erkennt der Wächter nicht. Das ist für die heutigen Allowlists ohne solche Muster bewusst einfach gehalten. Eine `!`-Regel vor der Ausschlusszeile ist erlaubt (wird von ihr überstimmt).
