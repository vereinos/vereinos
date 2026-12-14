# Security-Review Runde 2

Geprüft: Commit 4eeea0d, verglichen mit review-security-1.md und build.md „## Runde 2“.

## Befunde

Keine.

## Ohne Befund geprüft
- security-1 [hoch] (rehost per Unicode-Host) ist behoben. `baseURLCode` (core/internal/ai/settings.go:515) lehnt jeden Nicht-ASCII-`Hostname()` als `invalid_chars` ab, und zwar nach dem Parsen. Damit ist auch die escapte Form `%C4%B0` abgedeckt. `origin()` faltet nur noch ASCII (`asciiLower`) und gibt für Nicht-ASCII `""` zurück. Bei ASCII-Hosts lässt der `http.Transport` den Namen unverändert (keine IDNA-Umwandlung). Ein gleicher Origin bedeutet deshalb dasselbe Wählziel, abgesehen von ASCII-Groß-/Kleinschreibung, die DNS ohnehin nicht unterscheidet.
- Weitere Umgehungsversuche habe ich mit einer Kopie von `origin` und `baseURLCode` in golang:1-alpine nachgespielt. Basis war `https://api.openai.com/v1`:
  - Userinfo `a@b@host`, `host@evil`: `u.User != nil` ergibt `invalid`.
  - Query `?x`, ein leeres `?` (ForceQuery) und Fragment `#x` ergeben `invalid`. Ein leeres `#` geht durch, hat aber denselben Host und wird nicht gesendet, also keine Umgehung.
  - Leerzeichen, Backslash, Tab und Steuerzeichen ergeben `invalid_chars` bzw. einen Parse-Fehler.
  - Prozent-Escapes im Host wie `%2e` oder `%00` lehnt `url.Parse` ab. `%25` ergibt einen anderen Host und damit rehost.
  - Vollbreite Zeichen (`ａpi`) ergeben `invalid_chars`.
  - Großes Schema bzw. großer Host ergeben denselben Origin. Das ist korrekt, denn das Schema wird vor dem Speichern klein geschrieben, und der CHECK greift nicht mehr mit 500.
  - Leerer Port `host:` ergibt Standardport. Der Transport verwendet dann ebenfalls den Standardport, das ist konsistent.
  - Führende Nullen im Port (`:0443`), Trailing-Dot, Unterstrich-Host, IPv4 in Dezimal- oder Oktalform (`2130706433`, `0177.0.0.1`), andere IPv6-Schreibweisen (`[::1]`, `[::ffff:…]`) und Zone-IDs ergeben jeweils eine andere Zeichenkette und damit rehost, also die vorsichtige Richtung. Zone-IDs werden zwar ASCII-gefaltet, aber Link-local-Ziele lehnt `allowedAddr` ohnehin ab.
  - Doppelter Port und fehlender Host (`https:/…`, `https:///…`) ergeben einen Parse-Fehler bzw. `invalid`.
- Altzeilen:
  - `Set` mit `KeepAPIKey` meldet `rehost`, sobald `origin(old)` leer ist. Der alte Schlüssel wird nie übernommen, auch nicht auf einen ASCII-Host.
  - Eine neue Nicht-ASCII-Adresse scheitert vorher in `validate`.
  - `ready()` prüft `hostASCII`, bevor der Schlüssel entschlüsselt wird. `Run` und `Test` sind die einzigen Wege, die die gespeicherte Adresse samt Schlüssel verwenden (ai.go:146/169), und senden dann nichts und protokollieren nichts.
  - Die Log-Warnung enthält weder Host noch URL.
  - `POST /test` antwortet `409 base_url_invalid` ohne Interna.
  - `ErrHostNotASCII` umhüllt `ErrDisabled`, deshalb bleiben bestehende Aufrufer auf der sicheren Seite.
- Die Kleinschreibung des Schemas per `strings.Cut` auf das erste `://` betrifft nur das Schema. Danach prüft `baseURLCode` das Ergebnis vollständig.
- Die CLI nutzt denselben Pfad (`Set` → `validate` → `baseURLCode`), die Tests decken das ab. Neue Texte in Oberfläche und CLI enthalten keine Eingaben und keine Schlüssel.
- Tests: `go test ./core/internal/ai/ ./core/cmd/vos-core/` ist grün.
- Keine neue Abhängigkeit, keine Migration, keine neuen personenbezogenen Daten.

Urteil: OK
