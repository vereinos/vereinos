# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Kryptografie `sdk/vosdatakey/vosdatakey.go`: HKDF-SHA256 (Salt nil, 32 Byte) je Info, AES-256-GCM mit Standard-Nonce (12 Byte) aus `crypto/rand`, Ausgabe `nonce‖ciphertext‖tag`; `Open` prüft die Mindestlänge vor dem Slicen, liefert bei jedem Fehler `nil, ErrOpen` (kein Orakel über Fehlerart); HMAC-SHA256 mit eigener HKDF-Ableitung je Info. Keine deterministische Verschlüsselung.
- Domänentrennung: Infos (`beitraege iban enc/hmac v1`, `key check v1`, `sepa ids v1`) und AD (`mandates.iban\x00<id>`, `…\x00amended`, `settings.creditor_iban`) unverändert in `crypt`; Tests decken andere Info/AD/Schlüssel, AD-Präfix, AD mit angehängtem `\x00`, gekippte Bits in Nonce/Text/Tag, zu kurz/leer ab. Doku fordert eine Info je Zweck und `\x00` als AD-Trenner.
- Bitgleiche Kompatibilität: `TestVector` aus Commit 7e515773 gegen das alte `crypt.go` (Export in den Scratchpad) selbst ausgeführt – grün; derselbe Vektor ist am HEAD in `crypt_test.go` und `sdk/vosdatakey/vosdatakey_test.go` grün. `settings.key_check`, IBAN-HMAC und SEPA-ID-Schlüssel bleiben damit gleich.
- Geheimnisse: Fehler von `Load`/`New` enthalten nur Pfad-Fehlerursache bzw. Byteanzahl (PathError wird auf `pe.Err` reduziert, Pfad und Inhalt fehlen); Panics in `Derive` geben nur den Fehlertext von hkdf/aes/gcm aus, keinen Schlüssel; das Paket loggt nicht. `TestLoad` prüft, dass der Inhalt nicht im Fehler steht.
- Aliasing: `New` kopiert `raw` (`bytes.Clone`), `Sub.Bytes` und damit `SEPAIDKey` geben Kopien zurück; Tests (`TestCopies`) belegen beides.
- Fehleridentität: `crypt.ErrKey/ErrOpen` sind dieselben Werte wie in `vosdatakey`; keine Stelle in `beitraege` vergleicht die alten Fehlertexte.
- Modulgrenzen/Lieferkette: `sdk/vosdatakey` nur Standardbibliothek (Import-Test), `go.mod`/`go.sum` unverändert; `beitraege` importiert nur `sdk/vosdatakey` zusätzlich, Allowlist in `cmd/beitraege/main_test.go` entsprechend eng erweitert.
- Unverändert: `modules/beitraege/internal/{store,api}` und `cmd/` außer Test.
- Docker-Build-Kontext: `Dockerfile` kopiert nur `sdk/vosdatakey`, `Dockerfile.inputs` nennt es, `.dockerignore`-Allowlist lässt es zu; `sdk/**/*_test.go` bleibt draußen. `go test` für `sdk/vosdatakey`, `modules/beitraege/...` und `packaging/...` grün.
- DSGVO: keine neuen personenbezogenen Daten, Löschfristen und `/vos/export`/`/vos/erase` nicht berührt.

Urteil: OK
