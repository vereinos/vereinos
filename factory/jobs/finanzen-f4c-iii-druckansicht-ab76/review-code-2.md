# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (`✓ all checks passed`, `# skipped 0`)

## Befunde
1. [niedrig] web/app/src/index.css:37 – `@page { margin: 15mm }` gilt für alle Druckseiten der Kern-Oberfläche. Der Sicherungsschlüssel-Bogen hat zusätzlich `padding: 1rem`, der Rand wird dadurch etwas größer; die übrigen Druckansichten setzen `#main` auf `padding: 0` und rechnen nicht mit eigenem Rand. Keine Nebenwirkung, die zu beheben wäre → keine Änderung nötig.
2. [niedrig] web/finanzen/src/pages/closing.tsx (PrintedAt) – `beforeprint`-Listener wird im Effekt-Cleanup sauber abgemeldet; `flushSync` im Ereignis-Handler ist hier zulässig (kein Render-Lauf). Der Handler läuft auch beim Drucken fremder Seiten im Modul, aber nur solange die Komponente gemountet ist; kostet nichts. → kein Handlungsbedarf.
3. [niedrig] Playwright wendet `@page` nicht an (laut build.md), der 15-mm-Rand ist nur im gebauten CSS geprüft, nicht im Bild. Akzeptabel, im Bericht benannt.

## Geprüft
- Merge 0471b8fe: `git diff main...HEAD -- modules/finanzen/` zeigt nur die Version 2026.11.29 und in der README die vorangestellte F4c-iii-Angabe. Die F3a-ii-Angabe, F3c-iv usw. stehen unverändert dahinter; nichts verloren.
- HelpLink immer `print:hidden`, Sprunglink `print:hidden`, Umbruchschutz, Rahmen (web/topbar/package.json, packaging/, Dockerfile.inputs) unverändert.
- Fokus per Effekt mit Zähler ersetzt den `setTimeout`; der Zähler löst auch bei gleichem Fehler erneut aus. Korrekt.
- i18n de/en für `closing.proof.printedAt` vorhanden; Test deckt Druckzeit-Aktualisierung und die Sichtbarkeit ab (Verhalten, nicht Implementierung); Browsertest „Druckansicht ohne Link und Knopf“ neu.
- `try/finally` im Druck-Helfer korrekt. Entfernte Doppelregeln: nav-Regel in app bleibt zu Recht (eigene React-Navigation).

Urteil: OK
