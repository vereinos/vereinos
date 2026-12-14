# UI-Review Runde 1

Geprüft: `git diff main...HEAD -- web/` (3 Dateien, je 7 Zeilen hinzu und weg).

- `web/app/src/lib/desk.ts`: Variable `b` in `deskText` heißt jetzt `byLang`. Das Verhalten bleibt gleich, die Oberfläche ändert sich nicht.
- `web/app/src/locales/de.json` und `en.json`: Die Beispiel-Domains sind jetzt neutral (`verein.example`, `myclub.example`, `name@example.org`). Die Texte werden kaum länger oder kürzer, der Umbruch bleibt also gleich. Die Schlüssel und Platzhalter (`{{host}}`, `{{placeholder}}`) bleiben unverändert. Beide Quellsprachen sind angepasst.

Es gibt keine Änderungen an Komponenten, CSS, Tokens, Farben oder Layout. Material 3, Responsivität, Hell/Dunkel, Barrierefreiheit und PWA sind nicht betroffen.

## Befunde
Keine.

Urteil: OK
