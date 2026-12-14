# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (alle Prüfungen bestanden).

## Geprüft
- Code 1, 2, 3, 4, 5 aus Runde 1: behoben. In `docs/hilfe` gibt es keinen Menüpfad „Verwaltung → Rollen/Konten“ und keine „Rollenverwaltung“ mehr, außer in den Selbsttest-Daten. Die Rolle-Einträge in `keptWords` sind entfernt. Der Test schneidet nur die zitierten Wendungen aus dem Text (`keptPhrases`), der Rest der Seite bleibt geprüft. Ungenutzte Wendungen und fehlende Gründe schlagen fehl. Das Menüpfad-Verbot hebelt keine Seitenausnahme für „konto“ aus. Der Selbsttest deckt Wendung, Menüpfad, „administrators“ und die ungenutzte Wendung ab.
- Unbenannte Rechte: `otherRightText`/`rightText` nummerieren je Modul (oder je `pool` bei entfernten Modulen). `RightIdDetails` zeigt genau eine Kennung. Der Modulname bleibt als Fälschungsschutz erhalten. Die Tests mit zwei unbenannten Rechten (`CHAT`) decken Kästchen, Lückenhinweis, Rückfrage, Ansage, „Benötigt“, Zusammenfassung und Karte ab.

## Befunde
1. [niedrig] docs/hilfe/vocabulary_test.go (Schleife über `phrases[lang]`) – Die Wendungen werden in Map-Reihenfolge ausgeschnitten. Das ist heute unkritisch, weil sich keine Wendung mit einer anderen überschneidet. Kommt später eine Wendung hinzu, die eine andere enthält, hängt das Ergebnis vom Zufall ab. → Bei Bedarf nach Länge absteigend sortieren. Aktuell nur eine Notiz.
2. [niedrig] web/app/src/components/role-editor.tsx (`otherRightText`) – `rightName` wird je unbenanntem Recht des Moduls erneut aufgerufen. Das Rendern kostet damit O(n²) je Modul. Bei realen Rechtemengen (einstellig bis zweistellig) ist das vernachlässigbar. → Keine Änderung nötig.
3. [niedrig] Offen laut build.md: Browsercheck (`./scripts/browsercheck --core`, Fokusring `summary`) lief nicht. Das ist keine Code-Frage, aber vor dem Merge nachzuholen.

## Positiv
- Das Sammel-Details der entfernten Rechte entfällt zugunsten je einer Zeile mit eigener Kennung, ohne toten Code (`IdList` wird weiter benutzt).
- `label` nutzt überall `rightText`, daher gibt es keine gleichlautenden Einträge mehr.
- Die Ausnahmeliste ist kürzer und begründet je Wendung.

Urteil: OK
