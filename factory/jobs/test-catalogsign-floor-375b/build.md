# Build: Kern Test reparieren – catalogsign floor_tag

## Runde 1
Status: FERTIG
Commits: 88e42ddc catalog-sign: refuse a module pinned twice; floor test reads pins
Geändert:
- `scripts/catalog-sign`: lehnt ein doppelt gepinntes Modul ab („<pins>: <id> is pinned twice“, Exit 1); Exit-Code-Kommentar ergänzt.
- `core/internal/supervisor/catalogsign_test.go`: neuer Tabellenfall „pinned twice“; Subtest „floor tag“ hängt spenden nur noch an, wenn es nicht gepinnt ist, und leitet die ausgelassenen Module aus der Ausgabe ab statt einer festen Erwartung.
Prüfungen: ./scripts/check – grün (TestCatalogSign/floor_tag lief zusätzlich mit -test.v gegen den echten Kern v2026.11.14: 2 von 5 signiert, beitraege, finanzen, spenden ausgelassen)
Review-Punkte: – (Runde 1)

Ursache:
1. Zu enge Erwartung im Test: Seit den Pins von 2026.12.0 (64f32978) brauchen auch beitraege 2026.11.24 und finanzen 2026.11.78 einen neueren Kern als 2026.11.14 (`unknown field "group"`). Der Test erwartete wörtlich „left out: spenden …“ als einzige Auslassung.
2. Doppelmeldung: Der Test hängte spenden an die Pins an, obwohl 2026.12.0 spenden schon pinnt – also doppelter Schlüssel in module-images.json. Das Skript nahm den Doppel-Pin klaglos an, meldete spenden zweimal und zählte 6 statt 5 Pins; wäre das Modul angenommen worden, hätte der Katalog den Eintrag doppelt enthalten (und `grep "^$id "` hätte zwei Zeilen geliefert). Das ist ein echter Fehler im Skript: Ein doppelter Pin ist ein Eingabefehler wie „pin for another version“ und bricht jetzt vor jeder Prüfung ab. Sonst bleibt das Verhalten gleich.

Test „floor tag“ jetzt: spenden muss weiterhin ausgelassen werden (bekannt inkompatibel); jede Auslassung muss „needs a core newer than <floor>“ sein; die Zusammenfassung muss genau die ausgelassenen Module in Reihenfolge nennen; jeder Pin ist entweder im importierten Katalog oder genau einmal ausgelassen; Einträge + Auslassungen = Pins. Keine fest verdrahtete Modulliste.

Hinweise für Reviewer:
- Ein „echtes“ Ableiten aus den Pins, welche Manifeste über der Untergrenze liegen, geht ohne den Validator des Floor-Kerns nicht (alle fünf Manifeste unterscheiden sich vom Stand des Tags). Der Test prüft daher Vollständigkeit und Eindeutigkeit der Aufteilung, die der echte Floor-Kern liefert.
- Doku (docs/installation.md, CONTRIBUTING.md) nicht geändert: Keine Aussage dort wird durch die Ablehnung doppelter Pins falsch.
