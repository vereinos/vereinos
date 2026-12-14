# SDK X1a: gemeinsames Paket `sdk/vosdatakey` für den Datenschlüssel

## Ziel
`beitraege` verschlüsselt IBANs mit dem Datenschlüssel des Kerns (`sdk/datenschluessel.md`), der Code liegt aber in `modules/beitraege/internal/crypt` und ist für andere Module nicht importierbar. `spenden` (S1a) und später `ehrenamt` brauchen dasselbe (Konzept Spenden Abschnitt 4, E1, E13). Danach gibt es ein generisches, geprüftes Paket `sdk/vosdatakey` ohne IBAN-Begriffe; `beitraege` nutzt es mit bitgleichem Ergebnis.

## Umfang
- **Neu `sdk/vosdatakey/`** (`doc.go`, `vosdatakey.go`, Tests), nur Standardbibliothek, Paketname `vosdatakey`, Import `codeberg.org/oerm/vereinos/sdk/vosdatakey`. Logik 1:1 aus `crypt.go` übernommen: HKDF-SHA256 (Salt nil, 32 Byte) je Zweck, AES-256-GCM mit zufälliger 12-Byte-Nonce, Ausgabe `nonce‖ciphertext‖tag`, HMAC-SHA256.
- **Schnittstelle** (endgültig):
  ```go
  const KeySize = 32
  var ErrKey  = errors.New("vosdatakey: data key unavailable")
  var ErrOpen = errors.New("vosdatakey: value does not open")
  type Key struct{ /* raw key, unexported */ }
  func Load(path string) (*Key, error)          // Inhalt von VOS_DATA_KEY_FILE; "" oder ≠ 32 Byte → ErrKey
  func New(raw []byte) (*Key, error)            // kopiert raw; ≠ KeySize → ErrKey
  func (k *Key) Derive(info string) *Sub        // HKDF(info) → AES-256-GCM
  func (s *Sub) Seal(plain, ad []byte) ([]byte, error)
  func (s *Sub) Open(sealed, ad []byte) ([]byte, error) // jeder Fehler → ErrOpen, nil-Ergebnis
  func (s *Sub) Bytes() []byte                   // Kopie des abgeleiteten Schlüssels (z. B. SEPA-IDs)
  func (k *Key) HMAC(info string, msg []byte) []byte    // HMAC-SHA256 mit HKDF(info), 32 Byte roh
  func (k *Key) Check(info, text string) string         // hex(HMAC(info, text)), Wert für key_check
  ```
  Abweichung von der vorab genannten Liste: `Check` bekommt zusätzlich `info`, weil der bestehende `key_check` von `beitraege` mit dem Zweck `"beitraege key check v1"` abgeleitet ist; nur so bleibt er gleich und jedes Modul hat einen eigenen Zweck. `Derive` gibt keinen Fehler zurück: HKDF mit 32 Byte, `aes.NewCipher` mit 32 Byte und `cipher.NewGCM` können nicht scheitern; ein trotzdem auftretender Fehler ist ein Programmfehler (`panic`).
- **`modules/beitraege/internal/crypt`** wird zur dünnen Hülle über `vosdatakey`: öffentliche API (`KeySize`, `ErrKey`, `ErrOpen`, `Keys`, `Load`, `New`, `Seal/Open`, `SealOld/OpenOld`, `SealCreditor/OpenCreditor`, `IBANHMAC`, `Check`, `SEPAIDKey`) bleibt in Namen und Signaturen gleich; `crypt.ErrKey`/`ErrOpen` sind dieselben Werte wie in `vosdatakey` (`errors.Is` gilt für beide). Infos, AD-Werte (`mandates.iban\x00<id>`, `…\x00amended`, `settings.creditor_iban`) und `checkText` bleiben als Konstanten in `crypt` und werden als Parameter übergeben. `store`, `api`, `cmd` bleiben unverändert.
- **Testvektor:** Vor dem Umbau erzeugt die Implementierung mit dem alten Paket und festem Schlüssel `bytes.Repeat({1}, 32)` ein Chiffrat für `Seal("m-1", "DE89370400440532013000")`, ein `SealCreditor`, die Werte `Check()`, `IBANHMAC("DE89370400440532013000")` und `SEPAIDKey()` und legt sie als Hex-Konstanten in `crypt_test.go` ab (das Chiffrat enthält seine Nonce). Derselbe Vektor steht – ohne IBAN-Wrapper, mit Info/AD ausgeschrieben – in `sdk/vosdatakey`-Tests.
- **Import-Test** `sdk/vosdatakey/imports_test.go` wie in `sdk/vosauth` (nur Standardbibliothek und `sdk/`).
- **Docker:** `modules/beitraege/Dockerfile` kopiert `sdk/vosdatakey`, `Dockerfile.inputs` nennt es.
- **Doku:** `sdk/datenschluessel.md` bekommt Abschnitt „Go-Paket `sdk/vosdatakey`“ (Schnittstelle, ein Zweck = eine Info, AD-Empfehlung, Testvektor); `docs/architektur.md` (Abschnitt `sdk/`, Verzeichnisbaum) nennt das Paket.

## Nicht im Umfang
- Keine Änderung an Formaten, Infos, AD oder Verhalten von `beitraege`; keine Migration, kein Neuverschlüsseln.
- Kein `sdk/vossepa` (X1b), kein `sdk/vosprint`, nichts für `spenden` außer dem Paket.
- Kein Schlüsselwechsel/Rotation, keine Änderung an Kern oder Supervisor.

## Akzeptanzkriterien
1. `go test ./sdk/vosdatakey/...` grün; `imports_test.go` schlägt fehl, sobald ein Nicht-Standard-Import außerhalb `sdk/` hinzukommt.
2. Testvektor: das mit dem alten Paket erzeugte Chiffrat öffnet sich mit `New(key).Derive("beitraege iban enc v1").Open(ct, []byte("mandates.iban\x00m-1"))` und mit `crypt.Open("m-1", ct)` zum ursprünglichen Klartext; ebenso der `SealCreditor`-Vektor.
3. `crypt.Check()`, `crypt.IBANHMAC(…)` und `crypt.SEPAIDKey()` liefern nach dem Umbau dieselben Hex-Werte wie die vor dem Umbau aufgezeichneten Konstanten (also bleibt `settings.key_check` gleich).
4. `Seal` zweimal mit gleichem Klartext ergibt verschiedene Werte; Länge = 12 + len(plain) + 16; Klartext nicht enthalten.
5. `Open` liefert `ErrOpen` und `nil` bei: anderer AD, anderem Schlüssel, anderer Info, gekipptem Bit in Nonce oder Tag, zu kurzem/leerem Wert, AD mit angehängtem `\x00`, AD als Präfix (Tabellentest).
6. Verschiedene Infos ergeben verschiedene Schlüssel: `Derive(a).Bytes() ≠ Derive(b).Bytes()`, `HMAC(a,m) ≠ HMAC(b,m)`, kein abgeleiteter Schlüssel gleicht dem Rohschlüssel; gleiche Info und gleicher Schlüssel sind stabil.
7. `Bytes()` gibt eine Kopie zurück (Ändern des Ergebnisses ändert den nächsten Aufruf nicht); `New` kopiert `raw`.
8. `Load`: `""`, fehlende Datei, Ordner, 31 Byte, 33 Byte (mit `\n`), leere Datei, Text → `errors.Is(err, ErrKey)`; die Fehlermeldung enthält den Dateiinhalt nie (Test wie `TestLoad` heute).
9. Alle bestehenden Tests von `modules/beitraege/...` laufen unverändert grün (`crypt_test.go` darf nur Testvektoren ergänzen; Tests, die auf interne Felder von `Keys` zugreifen, werden auf gleichwertige Prüfungen über die öffentliche API umgestellt).
10. `git diff` zeigt keine Änderung in `modules/beitraege/internal/{store,api}` und `cmd/` außer ggf. Tests.
11. Das Image von `beitraege` baut (`Dockerfile` + `Dockerfile.inputs` enthalten `sdk/vosdatakey`; `packaging/epoch_test.go` grün).
12. `./scripts/check` grün; `go.mod` ohne neue Abhängigkeit.

## Sicherheit & Datenschutz
- Schlüssel und Klartexte erscheinen nie in Fehlern oder Logs; das Paket loggt nicht.
- Je Zweck eine eigene Info (Domänentrennung), AD bindet den Wert an Spalte und Datensatz; die Doku fordert ein `\x00` als Trenner in zusammengesetzter AD.
- Nonce aus `crypto/rand` (scheitert laut Go nie); keine deterministische Verschlüsselung im Produktivcode.
- Modulgrenzen: `sdk/vosdatakey` importiert nichts aus `core/internal` oder `modules/`; Module importieren nur das SDK-Paket.
- Keine neuen personenbezogenen Daten, keine Löschfristen berührt.

## Vorbild
Eigenes Muster aus `beitraege` (Konzept Beiträge, Datenschlüssel) und `sdk/vosauth` (SDK-Paket mit Import-Test und Testvektoren). HKDF-Zweck-Infos nach RFC 5869, wie age/Tink je Zweck eigene Schlüssel ableiten.

## Später
- X1b `sdk/vossepa`; Nutzung durch `spenden` (S1a: `"spenden receipt enc v1"`, eigene `key_check`-Info) und `ehrenamt`.
