# Security-Review Runde 1
## Befunde
1. [niedrig] modules/beitraege/internal/coredir/club.go:149 – `unsafeRune` lässt Zeilen- und Absatztrenner U+2028/U+2029 (Zl/Zp) durch. Der Kern (`core/internal/club/club.go:290`) lehnt sie ab; sie erreichen das Modul also nur bei einem fehlerhaften Kern. Dann erschiene der Name mit Zeilenumbruch im Hinweis. React escaped den Text, `sepa.Fits` setzt `fits` auf `false`, und `store.validText` prüft beim Speichern unabhängig davon. Die Spec verlangt bewusst dieselbe Regel wie `store.validText`, und spenden macht es genauso. → Optional in einem späteren Job (für spenden und beitraege zusammen, dann auch in `validText`): zusätzlich `unicode.In(r, unicode.Zl, unicode.Zp)` prüfen. Hinweis: Der Kern lässt U+200C/U+200D zu, das Modul nicht. Ein solcher Name ergibt nur `null` (strenger, kein Sicherheitsproblem).
## Ohne Befund geprüft
- Unicode-Klassen: `unicode.IsControl` deckt C0, DEL und C1 ab. `Cf` deckt die Bidi-Steuerzeichen (U+200E/F, U+202A–202E, U+2066–2069, U+061C), Zero-Width (U+200B–200D, U+2060, U+FEFF), U+00AD, U+FFF9–FFFB und Tag-Zeichen (U+E0001, U+E0020–E007F) ab. Ungültiges UTF-8 und Längen über 100 lehnt die Funktion weiter als Fehler ab.
- Antwort: Ein unsicherer Name wird zu `""`, das ergibt nach `TrimSpace` `name: null` mit `fits: false` und Status 200 (handlers.go:105–113). Der Test `coreclub_test.go` deckt U+0007, U+202E und U+200B ab.
- Log: Der Pfad zum unsicheren Namen ist kein Fehler, es gibt also keine Warnung und keine Pause. Die Warnmeldung bei anderen Fehlern enthält nur einen festen Text, weder JSON-Fehler noch Name. `TestClubNameUnsafe` prüft, dass das Log leer bleibt.
- Caching: Das Modul merkt sich `""` mit `ok`, ETag und `checked` für `ClubMaxAge`. Ein 304 auf dieselbe ETag bleibt korrekt bei `""`, und ein neuer Name gilt nach `ClubMaxAge`, wie der Test zeigt. Es gibt keinen Dauerzustand und keine Last auf den Kern.
- Kein Einfluss auf gespeicherte Daten: `decodeClubName` betrifft nur die Antwort von `core-club`. `PUT /api/settings/creditor` validiert weiter mit `store.ValidCreditorName`/`validText`, SEPA-Dateien nutzen nur den gespeicherten Gläubiger. Es gibt keine Migration und keinen neuen Schreibpfad.
- Zugriff: Die Route bleibt `beitraege.einrichten` (server.go:202). Es gibt keine neuen Endpunkte, Rechte oder Manifest-Rechte, nur die Version in `module.json` ändert sich.
- Oberfläche: Der Name wird als React-Text ausgegeben, ohne `dangerouslySetInnerHTML`. Die i18n-Interpolation läuft weiter über `t()`. Die Live-Regionen geben keine zusätzlichen Daten preis.
- Lieferkette: keine neuen Abhängigkeiten (Go: nur `strings`/`unicode` aus der Standardbibliothek).
- DSGVO: Der Vereinsname wird weiter weder gespeichert noch geloggt. Es gibt keine neuen personenbezogenen Daten, `/vos/export` und `/vos/erase` bleiben unberührt.
- Tests: `go test ./modules/beitraege/internal/coredir/ ./modules/beitraege/internal/api/ -run 'Club|CoreClub'` ist grün.
Urteil: OK
