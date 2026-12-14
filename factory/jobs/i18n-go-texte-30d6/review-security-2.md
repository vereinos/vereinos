# Security-Review Runde 2

Umfang: nur Commit d69052f (`core/internal/i18n/translate.go`, `translate_test.go`).

## Befunde

Keine.

## Ohne Befund geprüft
- **Eingaben:** `lang` kann aus Konto oder Anfrage kommen. Er dient nur als Map-Schlüssel (`c[l][...]`). Ein unbekannter Wert liefert über die nil-Map den Leerstring, ohne Panic und ohne Pfad- oder Dateizugriff. `chain()` hat für jede Eingabe höchstens drei Glieder, die Schleife ist also begrenzt.
- **Platzhalter:** `fill` ersetzt `{{count}}` und die Variablen nur einmal und wertet Variablenwerte nicht erneut aus. Daraus entsteht keine Template-Injection. Das Escaping bleibt wie in Runde 1 Sache des Aufrufers (html/template oder Text-Mail).
- **Seiteneffekte:** Die `vars` des Aufrufers bleiben unverändert (eigene Kopie, Test vorhanden). Die neue Regel für `fr` (0 und 1 ergeben „one“) ist reine Grammatik.
- **Zugriff, Modulgrenzen, Geheimnisse, Härtung:** nicht berührt.
- **DSGVO:** keine neuen Daten und keine neuen Logs.
- **Lieferkette:** keine neue Abhängigkeit.
- Tests `core/internal/i18n` grün.

Urteil: OK
