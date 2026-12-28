# Code-Review Runde 3
Prüfungen: ./scripts/check – grün

Geprüft: nur Commit 8ac8f0053. `./scripts/browsercheck` habe ich nicht ausgeführt.

Beide Befunde aus Runde 2 sind behoben: Der Text zu `namesake_in_register` (Oberfläche de/en, Hilfe de/en, docs/import.md) deckt den Fall ohne Importknopf und mehrere verbleibende Zeilen ab; der ausgegebene Export-Befehl läuft wörtlich und ist mit `TestExportToEditRuns` abgedeckt.

Rechte, gespeicherte und ausgehende Daten: keine Änderung. Der Commit ändert nur Texte, Doku, Tests, eine CSS-Klasse und den Wortlaut der CLI-Ausgabe. Der empfohlene Export-Befehl nennt dieselben vier Spalten wie zuvor, die Ausgabedatei heißt jetzt `members-export.csv`. Keine neuen Anfragen, Abhängigkeiten oder Änderungen unter `.claude/`.

## Befunde
1. [niedrig] core/cmd/vos/import.go:465 – „such as email“: Hat der Verein E-Mail ausgeschaltet (gerade dann möglich, wenn die Kontaktdaten erst nachgetragen werden sollen), bricht `vos export` mit angehängtem `email` mit „unknown column“ ab. Die Meldung nennt die erlaubten Spalten, es entsteht kein Schaden. → Bei Gelegenheit „such as email, if the club has it turned on“.

Urteil: OK
