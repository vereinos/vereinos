# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag), laut build.md Runde 2 grün (.cache/check-r2.log)

## Befunde

Keine. Der Commit `4eeea0d` behebt den hoch eingestuften Fund aus `review-security-1.md` (Unicode-Host umgeht die rehost-Regel, da `strings.ToLower` `İ` (U+0130) zu `i` faltet, der Transport den Host aber als Punycode anwählt):

- `baseURLCode` (core/internal/ai/settings.go:515-517) lehnt jeden Host ab, dessen `Hostname()` nicht reines ASCII ist (`invalid_chars`), geprüft am bereits per `url.Parse` entschachtelten Host. Nachgeprüft: Go dekodiert Prozent-Escapes im Host-Teil beim Parsen (`http://k%C4%B0.lan` → `Hostname() = "kİ.lan"`), die Prüfung greift also auch für die kodierte Schreibweise, nicht nur für das wörtliche Unicode-Zeichen. Das deckt sich mit den neuen Tabellenfällen in `TestHTTPRehost` („dotted capital I“, „escaped capital I“, „unicode of punycode“) und `TestSetValidation`.
- `origin()` (settings.go:459-469) liefert `""` für einen Nicht-ASCII-Host und faltet nur ASCII klein (`asciiLower` statt `strings.ToLower`); das schließt den ursprünglichen Fehlerpfad (`İ` → `i`).
- `Set` mit `KeepAPIKey` (settings.go:275-287): Ist der gespeicherte Host nicht ASCII, liefert `origin(old.BaseURL) == ""`, also greift immer `CodeRehost` – eine Bestandszeile kann ihren Schlüssel nie mehr an eine neue Adresse weitergeben (`TestHTTPStoredHostNotASCII`).
- `ai.go`: `ErrHostNotASCII` umhüllt `ErrDisabled` (`errors.Is` bleibt für alte Aufrufer unverändert), `ready()` (ai.go:190-193) verweigert eine gespeicherte Nicht-ASCII-Zeile vor dem Entschlüsseln des Schlüssels – der Schlüssel wird nie angerührt, es wird nichts gesendet und nichts protokolliert (per Test bestätigt: `f.dials.Load() == 0`, `len(f.calls()) == 0`).
- `http.go`: `POST /test` prüft `ErrHostNotASCII` vor dem allgemeineren `ErrDisabled` (Reihenfolge korrekt, da Ersteres Letzteres umhüllt) und antwortet `409 base_url_invalid`.
- Nebenfund korrekt behoben: Das DB-Schema (`core/internal/store/migrations/0035_ai_settings.sql:14`) prüft `base_url GLOB 'https://*' OR base_url GLOB 'http://*'` – `GLOB` ist fallsensitiv, ein Großschema (`HTTPS://…`) wäre vorher an diesem CHECK mit 500 gescheitert. `validate()` schreibt das Schema jetzt vor der Prüfung klein (settings.go:375-379), bevor `baseURLCode` und die Speicherung laufen; `TestSetAccepts`/`TestHTTPRehost` („capital scheme“) und der CLI-Test „unicode host“ decken das ab.
- CLI (`aicmd.go`): `ai set` erklärt `invalid_chars` mit Punycode-Hinweis, `ai test` unterscheidet `ErrHostNotASCII` von `ErrDisabled`; beide über dieselbe `Set`/`validate`/`baseURLCode`-Kette wie die HTTP-API, kein Parallelcode.
- Oberfläche/i18n/Hilfe/Datenschutz-Doku konsistent mit dem neuen Feldcode und dem 409-Code ergänzt; Tests für alle drei 409-Fälle und den Feldfehler vorhanden.

Kleinere Beobachtung, kein Änderungsbedarf: Die deutschen/englischen Oberflächentexte zu `invalid_chars` nennen nur „Umlaute“ bzw. „accented letters“, obwohl die Regel jedes Nicht-ASCII-Zeichen betrifft (auch z. B. kyrillische oder chinesische Namen). Das ist nur ein Hilfetext, die Serverprüfung ist korrekt allgemein; keine Sicherheits- oder Korrektheitslücke.

Urteil: OK
