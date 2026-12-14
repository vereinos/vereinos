# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht erneut ausgeführt (Builder hat grün gemeldet). Stattdessen selbst geprüft: `go vet ./sdk/vosauth/... ./modules/imkerei/...` – grün; `go test ./sdk/vosauth/... ./modules/imkerei/... ./core/internal/modcall/...` – alle Pakete grün (keine fehlschlagenden Tests, inkl. Vektoren, `AuthorizeURL`, `ExchangeCode`, Cache, `CallGuard`); `go list -deps ./sdk/vosauth` – außer `codeberg.org/oerm/vereinos/sdk/vosauth` nur Standardbibliothek (inkl. ihrer `vendor/golang.org/x/...`); `grep -rn "imkerei/internal/vosauth" .` – keine Treffer; `git log --follow sdk/vosauth/call.go` – zeigt `e541ae4` aus der Imkerei; `git diff main...HEAD -- go.mod go.sum sdk/testdata core/` – leer.

## Befunde
1. [niedrig] `sdk/vosauth/keys_test.go` – Testhelfer sind eine Kopie von `modules/imkerei/internal/vostest`, weil `sdk/` keinen Modul-Code importieren darf. Build.md benennt das als bewusste Abweichung, die Spec deckt es implizit über die Testabdeckung ab. Kein Handlungsbedarf jetzt; Kandidat für ein öffentliches Testpaket, falls Teil b-ii (Chat) dieselben Helfer braucht.
2. [niedrig] `modules/imkerei/README.md` – Zeile zu `internal/session` ist jetzt länger (Session + Token-Prüfung + Code-Flow in einem Satz), inhaltlich korrekt und verlinkt `sdk/vosauth`, nur stilistisch etwas dicht.

## Prüfung gegen die Akzeptanzkriterien
1. `go vet`/Tests grün wie oben; `./scripts/check` selbst nicht erneut gelaufen, laut Builder grün.
2. `TestVectors` in `sdk/vosauth/vosauth_test.go` lädt `../testdata/vos-call/{jwks,cases}.json`, prüft `valid` und `errors.Is(err, ErrInvalidToken)` je Fall – erfüllt, Test läuft grün.
3. Erfüllt: `grep -rn "imkerei/internal/vosauth" .` findet nichts, Verzeichnis existiert nicht mehr (git mv).
4. Erfüllt: `go test ./modules/imkerei/...` grün; Diff an `session_test.go`/API-Tests nur Importpfade (geprüft per `git diff`).
5. Erfüllt: `git log --follow sdk/vosauth/call.go` zeigt `e541ae4 Imkerei: Go backend …`.
6. Erfüllt: `TestAuthorizeURL` deckt Standardfall, `prompt`, Sonderzeichen; der Fall „as the login of the imkerei“ erzeugt dieselbe URL wie der alte `Login`-Handler (Query-Reihenfolge durch `url.Values.Encode()` identisch, da `AuthorizeURL` dieselbe `url.Values`-Konstruktion byte-gleich übernimmt). `TestExchangeCode`/`TestExchangeCodeTimeLimit` decken Basic-Auth mit Sonderzeichen (RFC 6749 §2.3.1), Formfelder, Status ≠ 200, Größe exakt am Limit und darüber, fehlendes/leeres `id_token`, kein JSON, 10-s-Zeitlimit am Kontext, langsamen Kern und defekten Endpunkt ab; `noSecrets` prüft, dass Code, Verifier, Secret und Token nie im Fehlertext stehen.
7. Erfüllt: `go list -deps` zeigt nur Standardbibliothek; `go.mod`/`go.sum` unverändert laut `git diff`.
8. Nicht selbst nachgebaut (Docker-Build), aber Dockerfile/-ignore strukturell korrekt: `COPY sdk/vosauth ./sdk/vosauth` vor `COPY modules/imkerei`, `.dockerignore` erlaubt `!sdk/vosauth`, schließt aber `sdk/**/testdata` und `sdk/**/*_test.go` wieder aus (Reihenfolge wie beim bestehenden Muster für `modules/imkerei/**`). Builder hat den Build laut Protokoll selbst verifiziert (nur Nicht-Test-Dateien im Image).
9. Erfüllt: `go test ./core/internal/modcall/...` grün, keine Änderung an `core/`.

## Sicherheitskritische Punkte
- `call.go`, `idtoken.go`, `jwks.go` sind reine Verschiebungen (git mv), `jose.go` verliert nur den Paketkommentar (an `doc.go` verschoben) – Prüfschritte 1–5 aus `sdk/pflicht-endpunkte.md` sind Byte für Byte unverändert.
- `ExchangeCode` ist Zeile für Zeile identisch zum alten `redeem` (gleiche Konstanten, gleiche `url.QueryEscape`+`SetBasicAuth`-Reihenfolge, gleiche Fehlertexte ohne Code/Verifier/Secret/Token); `AuthorizeURL` identisch zum alten `Login` bis auf das neu optionale `Prompt`.
- `ErrInvalidToken` trägt den Grund weiterhin nur für Tests, `Reject` antwortet unverändert immer gleich; in Session/API gibt es keine neuen Logs mit Token oder Subject.
- `sdk/vosauth` importiert laut `imports_test.go` (automatisch geprüft) und `go list -deps` nichts außer Standardbibliothek und `sdk/`.

Urteil: OK
