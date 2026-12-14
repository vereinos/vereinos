## Runde 1
Status: FERTIG
Commits:
- 7e515773 beitraege: record crypt test vector before the move to sdk
- ab6d3d23 sdk: add vosdatakey, the shared data key package

Geändert:
- `sdk/vosdatakey/doc.go`, `vosdatakey.go`: neues Paket mit genau der Schnittstelle aus der Spec (`KeySize`, `ErrKey`, `ErrOpen`, `Key`, `Load`, `New`, `Derive`, `Sub.Seal/Open/Bytes`, `HMAC`, `Check`), Logik 1:1 aus `crypt.go`, nur Standardbibliothek; `Derive` paniert nur bei unmöglichen HKDF/AES/GCM-Fehlern.
- `sdk/vosdatakey/vosdatakey_test.go`: Testvektor mit ausgeschriebenen Infos/AD, Seal/Open-Tabellentest (AK 4/5), Domänentrennung (AK 6), Kopien (AK 7), `New`/`Load` (AK 8).
- `sdk/vosdatakey/imports_test.go`: Import-Test wie in `sdk/vosauth`.
- `modules/beitraege/internal/crypt/crypt.go`: dünne Hülle über `vosdatakey`, öffentliche API unverändert, `ErrKey`/`ErrOpen` sind die Werte aus `vosdatakey`; Infos, AD und `checkText` bleiben hier.
- `modules/beitraege/internal/crypt/crypt_test.go`: Testvektor (im ersten Commit gegen das alte Paket grün), `TestDerivedKeys` statt interner Felder über `vosdatakey` mit denselben Infos, `TestErrors` für `errors.Is` gegen beide Pakete.
- `modules/beitraege/cmd/beitraege/main_test.go`: Import-Allowlist um `sdk/vosdatakey` ergänzt (nur Test).
- `modules/beitraege/Dockerfile`, `Dockerfile.inputs`, `Dockerfile.dockerignore`: `sdk/vosdatakey` kopieren/nennen/in den Kontext lassen.
- `modules/beitraege/module.json`: 2026.11.15 → 2026.11.16, weil sich die Image-Eingaben und damit das Image ändern.
- `sdk/datenschluessel.md`: Abschnitt „Go-Paket `sdk/vosdatakey`“ (Schnittstelle, ein Zweck = eine Info, AD mit `\x00`, key_check, Testvektor).
- `docs/architektur.md`: Paket im Abschnitt `sdk/` und im Verzeichnisbaum.

Prüfungen: ./scripts/check – grün (web übersprungen, `web/node_modules` fehlt; web/ nicht geändert). `docker build -f modules/beitraege/Dockerfile .` baut. `go.mod` unverändert.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Testvektor zuerst mit dem alten Paket erzeugt und als eigener Commit 7e515773 eingecheckt; der zweite Commit lässt `crypt_test.go` mit denselben Konstanten grün.
- `Sub.Seal` hat laut Spec einen Fehlerwert, liefert aber immer nil (`crypto/rand.Read` scheitert nicht). `crypt.seal` behält seine Signatur ohne Fehler und paniert im unmöglichen Fall statt den Fehler zu verschlucken.
- `Key.HMAC` leitet bei jedem Aufruf per HKDF ab (kein Cache): einfach, ein paar HMAC-Runden je Aufruf; `crypt` ruft es nur bei IBAN-Eingabe und Start auf.
- `store`, `api`, `cmd` unverändert außer der Import-Allowlist in `cmd/beitraege/main_test.go` (AK 10 erlaubt Tests).
- Versionskonflikt mit B5-iv möglich (beide 2026.11.16).
