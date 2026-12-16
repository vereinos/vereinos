# Datenschlüssel und Restore-Markierung

Ein Modul, das besonders schützenswerte Felder verschlüsseln muss (etwa IBANs in Beiträge), bekommt dafür einen Schlüssel vom Kern – nicht aus seinem eigenen Volume. Wer ein Modul-Backup oder das Volume stiehlt, kann die Felder damit nicht lesen. Außerdem erfährt das Modul, ob seine Daten aus einem Backup oder einem Schnappschuss zurückgespielt wurden (etwa um Lastschriften danach erst nach einer Bestätigung wieder einzuziehen).

## Anfordern

Im Manifest:

```json
"data_key": true
```

Nur Module mit diesem Feld bekommen Schlüssel und Markierung; alle anderen bleiben unverändert. Das Feld braucht keine Zustimmung beim Update.

Ein solches Modul lässt sich **nur über den Kern** installieren (*Verwaltung → Module*): Nur er kennt `core.key`. `vos-supervisor install --manifest` bricht mit einem Hinweis darauf ab. Ein Update auf der Kommandozeile oder per Transport behält die vorhandene Schlüsseldatei; braucht erst die neue Version einen Schlüssel, geht das Update nur über den Kern.

## Dateien im Container

| Datei | Variable | Inhalt |
|---|---|---|
| `/run/secrets/data_key` | `VOS_DATA_KEY_FILE` | 32 Byte, roh (kein Text, kein Zeilenende) |
| `/run/secrets/restored_at` | `VOS_RESTORED_AT_FILE` | leer, oder eine Zeile RFC 3339 in UTC, z. B. `2026-10-01T03:00:00Z` |

Beide sind read-only. Das Modul liest sie über die Variablen, nicht über feste Pfade.

### `data_key`

- Abgeleitet mit HKDF-SHA256 aus `core.key` und der Modul-ID (Info `vereinos module data v1`, `0x00`, Modul-ID). Jedes Modul bekommt einen eigenen; derselbe `core.key` ergibt nach Entfernen und Neuinstallation denselben Schlüssel.
- Der Kern speichert den Schlüssel nicht und schreibt ihn in kein Log; er schickt ihn bei jeder Installation und jedem Update mit. Der Supervisor sieht nur diesen abgeleiteten Schlüssel, nie `core.key`.
- Der Supervisor überschreibt eine vorhandene Datei nie mit einem anderen Schlüssel: Der Auftrag scheitert dann mit `data_key_changed`, und nichts wird geändert (etwa nach einer Wiederherstellung des Kerns mit einem anderen `core.key`).
- Wie das Modul verschlüsselt, entscheidet es selbst (empfohlen: AES-256-GCM mit zufälliger Nonce je Wert, die Modul-ID oder Spalte als zusätzliche Daten). Schlüssel für einzelne Zwecke leitet es selbst mit HKDF davon ab; Go-Module nehmen dafür [`sdk/vosdatakey`](#go-paket-sdkvosdatakey).

### `restored_at`

- **Leer:** Die Daten wurden nie zurückgespielt.
- **Eine Zeit:** Die Daten stammen von diesem Zeitpunkt (Datenzeit). Geschrieben bei `vos-supervisor backup restore` (Zeit des Backups) und beim Zurückspielen des Schnappschusses nach einem gescheiterten Update (Beginn des Updates).
- **Unlesbar** (fehlt, kein gültiges Format): Das Modul behandelt die Daten als „gerade zurückgespielt“ (fail-safe).

Der Supervisor schreibt die Datei, solange das Modul gestoppt ist, und bevor es wieder startet. Er schreibt sie an Ort und Stelle (gleiche Datei), damit ein schon angelegter Container den neuen Inhalt sieht. Das Modul vergleicht die Zeit mit dem, was es selbst gespeichert hat (z. B. die zuletzt bestätigte Datenzeit), und entscheidet, was zu tun ist; die Datei selbst setzt es nie zurück.

## Go-Paket `sdk/vosdatakey`

Module in Go verwenden den Schlüssel über `github.com/vereinos/vereinos/sdk/vosdatakey` statt eigener Kryptografie (nur Standardbibliothek, `beitraege` nutzt es über `internal/crypt`):

```go
const KeySize = 32
var ErrKey, ErrOpen error                             // errors.Is prüfen
func Load(path string) (*Key, error)                  // Inhalt von VOS_DATA_KEY_FILE; fehlt oder ≠ 32 Byte → ErrKey
func New(raw []byte) (*Key, error)                    // kopiert raw
func (k *Key) Derive(info string) *Sub                // HKDF-SHA256(info), ohne Salt, 32 Byte → AES-256-GCM
func (s *Sub) Seal(plain, ad []byte) ([]byte, error)  // nonce(12)‖Chiffrat‖Tag(16), Nonce zufällig
func (s *Sub) Open(sealed, ad []byte) ([]byte, error) // jeder Fehler → ErrOpen, Ergebnis nil
func (s *Sub) Bytes() []byte                          // Kopie des abgeleiteten Schlüssels
func (k *Key) HMAC(info string, msg []byte) []byte    // HMAC-SHA256 mit HKDF(info), 32 Byte
func (k *Key) Check(info, text string) string         // hex(HMAC(info, text)), Wert für key_check
```

- **Ein Zweck = eine Info.** Jede Verwendung bekommt eine eigene Info mit Modul-ID und Version, etwa `"beitraege iban enc v1"`, `"beitraege iban hmac v1"`, `"spenden receipt enc v1"`. Dieselbe Info nie für zwei Zwecke und nie zugleich für `Derive` und `HMAC`. Eine Info ändert sich nie, sonst öffnen sich gespeicherte Werte nicht mehr.
- **AD bindet den Wert** an Spalte und Datensatz, damit er sich nicht in eine andere Zeile oder Spalte kopieren lässt: `<tabelle>.<spalte>`, dann `\x00` als Trenner vor der ID, z. B. `mandates.iban\x00<id>`. Zusammengesetzte AD trennt ihre Teile immer mit `\x00`.
- **`key_check`:** Beim ersten Start speichert das Modul `Check(<eigene Info>, <fester Text>)`; weicht der Wert später ab, hat sich der Datenschlüssel geändert, und das Modul öffnet keine verschlüsselten Felder, statt Unsinn zu liefern.
- Das Paket loggt nicht; Schlüssel und Klartexte stehen nie in Fehlern.

**Testvektor** (Schlüssel 32 × `0x01`, Klartext `DE89370400440532013000`; mit dem Code von `beitraege` vor dem Umzug aufgezeichnet, in `sdk/vosdatakey/vosdatakey_test.go`):

| Aufruf | Ergebnis (hex) |
|---|---|
| `Derive("beitraege iban enc v1").Open(·, "mandates.iban\x00m-1")` | öffnet `5ac871df…4816c44779` |
| `Derive("beitraege iban enc v1").Open(·, "settings.creditor_iban")` | öffnet `c688dae5…fb41c573a9a7` |
| `Check("beitraege key check v1", "vereinos beitraege key check v1")` | `00354ae2bdcf82b4f5f264c6212d5a9532e08a45e655849640d48bbd7dc9ea04` |
| `HMAC("beitraege iban hmac v1", Klartext)` | `635895d17c5003839780793e0c3b6a26f4deb73c4a61b1a87b89d133c264c4e1` |
| `Derive("beitraege sepa ids v1").Bytes()` | `0cbef9c65d8c6ad5f317b414006f72da9be7a13f34d4c2d2910cb6b573ffe55e` |

Die Chiffrate stehen vollständig im Test (die Nonce ist zufällig, darum prüft der Vektor nur das Öffnen).

## Was nicht abgedeckt ist

- **Nicht im Backup:** Weder das Modul-Backup noch der Schnappschuss vor einem Update enthält `data_key` oder `restored_at`; beide liegen außerhalb des Volumes unter `secrets/<id>/` des Supervisors. Zum Wiederherstellen der verschlüsselten Felder auf einem anderen Server braucht es zusätzlich das Kern-Backup mit `core.key`.
- **Schnappschüsse am Supervisor vorbei** (VM-Schnappschuss, Kopie des Volumes von Hand) erkennt die Markierung nicht (siehe [Backup](../docs/backup.md#schnappschüsse-am-supervisor-vorbei)).
- **Verlust von `core.key`:** Ohne den alten `core.key` lassen sich die verschlüsselten Felder nicht mehr lesen. Der Kern legt darum nur beim ersten Start einen Schlüssel an; fehlt er später, startet er nicht und verweist auf das Kern-Backup. Ein neuer Schlüssel per `vos-core --new-core-key` ändert `data_key`, ein Update des Moduls endet dann mit `data_key_changed` (siehe [core.key verloren oder ersetzt](../docs/backup.md#corekey-verloren-oder-ersetzt)).
- **Kein Schutz gegen einen übernommenen Server:** Wer den Server beherrscht, liest den Schlüssel wie das Modul.

## Entfernen

`remove` löscht `data_key` immer (er lässt sich jederzeit neu ableiten). `restored_at` bleibt ohne `--purge` bei den behaltenen Daten und geht erst mit `--purge` (siehe [Supervisor](../docs/supervisor.md)). Beides sind keine personenbezogenen Daten.
