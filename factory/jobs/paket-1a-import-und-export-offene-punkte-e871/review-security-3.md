# Security-Review Runde 3
Geprüft: nur Commit 8ac8f0053.

## Befunde
Keine.

## Änderungen an Rechten, Daten und Abhängigkeiten
- **Rechte, gespeicherte Daten, nach außen gehende Daten, Abhängigkeiten:** keine Änderung. `.claude/`, `sdk/`, `packaging/`, `modules/` und `core/internal/` sind unberührt.

## Ohne Befund geprüft
- Export-Befehl der CLI: fester Text ohne Werte aus Datei oder Register, also keine Injection beim Kopieren. Er nennt nur ID, Name und Eintritt; Kontaktdaten muss man ausdrücklich ergänzen.
- Ausgabedatei `members-export.csv`: `vos export` überschreibt nichts (`O_EXCL`) und legt die Datei mit Rechten 0600 an (`export.go:86`, `:155`).
- Hinweise der CLI: weiter nur Zahlen, Zeilen und Codes, keine Namen.
- Texte zu `namesake_in_register`: reine i18n-Texte, kein HTML. Die Prüfung im Kern ist unverändert.
- `preview-step.tsx`: nur Abstand; die Sperre ohne Haken bleibt.
- Neuer Test `TestExportToEditRuns`: arbeitet im temporären Ordner gegen einen nachgebauten Kern, keine echten Daten oder Geheimnisse.
- Tests `TestExport*` und `TestImport*` in `core/cmd/vos` selbst ausgeführt: grün. `./scripts/check` und Browsercheck nicht selbst wiederholt.

## Hinweis ohne Einfluss auf das Urteil
- Der erste Browsercheck in `build.md` war rot: HTTP 500 mit `audit: append: disk I/O error (6410)`, Ursache ungeklärt. Dieser Commit ändert keinen Code des Kern-Servers. Den Fehler habe ich nicht untersucht; er sollte getrennt geklärt werden, weil er das Prüfprotokoll betrifft.

Urteil: OK
