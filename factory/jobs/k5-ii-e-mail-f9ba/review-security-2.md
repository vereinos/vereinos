# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (Schema vs. Go bei `provides.mail`) ist behoben bzw. dokumentiert. Das Muster in `sdk/module.schema.json` schließt jetzt die Format-Zeichen (Cf) der BMP aus. Die Liste stimmt genau mit `unicode.Is(unicode.Cf, r)` von Go für U+0000–U+FFFF überein (gegengeprüft mit golang:1-alpine: 00AD, 0600–0605, 061C, 06DD, 070F, 0890–0891, 08E2, 180E, 200B–200F, 202A–202E, 2060–2064, 2066–206F, FEFF, FFF9–FFFB). Es bleiben zwei Abweichungen, die JSON Schema nicht ausdrücken kann: gleiches `kind` mit anderem Namen und Cf außerhalb der BMP. Beide stehen in der Schema-Beschreibung und im Testkommentar, und die Testdaten `refused/duplicate-kind-other-name.json` und `refused/name-format-astral.json` belegen sie. `schemaAccepts` lässt die Abweichung nur dort zu. Der Kern lehnt beide Fälle weiter ab, und bei der Installation entscheidet der Kern.
- `refused/name-format.json` (U+202E) wird jetzt von Schema und Kern abgelehnt. Die Anzahl der Testdateien (11) ist fest geprüft, eine stillschweigend fehlende Datei fällt also auf.
- `sdk/mail.md` nennt die Regel „ohne Steuer- und Formatzeichen“ passend zum Code.
- CLI `vos mail broadcast`: Ein unbekannter Zustand des Postfachs führt jetzt zu einer festen Meldung. Der Zustand vom Server erscheint nicht in der Ausgabe, und es wird nichts gesendet (abgebrochen wird vor `resolveTarget` und vor jedem POST). Tests decken `password_missing` und einen unbekannten Zustand ab.
- Hilfe (de/en) und Usage: Sie beschreiben Exit 2 ohne `--yes` und `--dry-run` richtig und warnen davor, den Text über stdin zu schicken, weil `vos` den Code dann nicht mehr lesen kann. Daraus entsteht kein neues Risiko.
- E2E-Ablauf `web/e2e/flows/core/posteingang.spec.ts`: Er ist reiner Test, stellt nichts zu, nutzt eine erzeugte Mini-PDF ohne personenbezogene Daten und endet mit „Jetzt nicht“.
- Keine neuen Abhängigkeiten, keine Geheimnisse und keine personenbezogenen Daten in Logs oder Testdaten.
- `go test ./core/internal/manifest/ ./core/cmd/vos/` grün.

Urteil: OK
