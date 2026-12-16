## Runde 1
Status: FERTIG
Commits: b91c2d309 Document responsibility tiers in project governance
Geändert:
- `docs/architektur.md` – erster Absatz: „Standard- und Community-Module“ ersetzt durch „Die Module des **offiziellen Katalogs**“ (Wortlaut der Spec).
- `docs/projektfuehrung.md` – Kopfzeile „Stand: 2026-12-16.“; neuer Abschnitt „Wer verantwortet was“ (Tabelle und Liste für Stufe 3) vor „Das entscheidet nur der Maintainer“; dort neuer Schlusssatz der Einleitung, zwei geänderte Punkte und neuer Punkt zu `sdk/`, `docs/architektur.md`, `LICENSE`, `SECURITY.md`, `.claude/`; zweiter Punkt in „Das darf Claude ohne Rückfrage“ durch den neuen Wortlaut ersetzt; in „Feste Regeln“ Community Store neu, Satz zur Ausnahme 2026.12.6 an den Halbjahres-Zyklus angehängt, „Drei Stränge“ und „SDK-Versionierung“ neu (nach Community Store).
Prüfungen: ./scripts/check – grün (web übersprungen, pnpm/node_modules fehlt im Worktree)
Review-Punkte: keine (Runde 1)
Hinweise für Reviewer:
- Wortlaut ist wörtlich aus der Spec übernommen. Einzige Ergänzung nach Spec-Vorgabe („Verweis auf merge-job und land behalten“): am Ende des PR-Punkts in „Das darf Claude ohne Rückfrage“ der Satz „Werkzeuge: `factory/tools/merge-job` für Jobs, `factory/tools/land` für Kleinkram.“ – als eigener Satz, damit der freigegebene Text unverändert bleibt.
- Der alte Hinweis „(Dauer-Erlaubnis des Maintainers)“ und „kein Bypass“ entfallen, weil der neue Wortlaut den Punkt vollständig ersetzt.
- Der neue Punkt unter „Das entscheidet nur der Maintainer“ steht am Ende der Liste; „Drei Stränge“ und „SDK-Versionierung“ stehen direkt nach „Community Store“, vor der Sprachregel.
- Der „Stand“ in `docs/architektur.md` (2026-12-02) ist absichtlich nicht geändert; die Spec verlangt nur den einen Satz.
