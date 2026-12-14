# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (all checks passed). Browsercheck nicht ausgeführt (läuft anderswo).

Hinweis: `spec.md` im Job beschreibt Etappe 1 (Kern-Texte); `build.md` und der Diff setzen die dort unter „Später“ genannte Etappe 2 (Vereinskasse) um. Geprüft wurde gegen den Abschnitt „Etappe 2“ und den Auftrag aus build.md.

## Befunde
1. [niedrig] packaging/module-images.json – Der finanzen-Pin ist entfernt, bis `scripts/release` einen neuen schreibt. Das ist wie in früheren Commits begründet und `check` ist grün. → Beim nächsten Release prüfen, dass der Eintrag wieder erscheint.
2. [niedrig] web/app/src/vocabulary.test.ts (TREASURY_RULES) – Die Konto-Regel der Kasse ist eine enge Wendungsliste. Ein neues „Konto“ im Sinn von Zugang rutscht durch, wenn es nicht in der Liste steht. Das ist als bewusster Kompromiss dokumentiert und durch einen Tabellentest abgedeckt. → Keine Änderung nötig.
3. [niedrig] modules/finanzen/internal/api/records_vocabulary_test.go – Die Regex für „Vorstand“ (`Vorstand[^,)]|Vorstand$|[^ ]Vorstand`) ist schwer zu lesen. Der Tabellentest deckt sie ab. → Optional: kurzer Kommentar, welche Form erlaubt ist („, Vorstand,“ oder „Vorstand)“ in Klammern).
4. [niedrig] Die englischen Texte behalten „role“ und „account“, wie der Kern, und werden dort nur bei „board“ und den Menüwegen angeglichen. Die Begründung in build.md passt zu den bestehenden Regeln. → Kein Handlungsbedarf.

Geprüft ohne Befund:
- Es bleibt kein „Rolle“ in `web/finanzen/src/locales/de.json`. Das „Konto“ in den übrigen Texten sind Kassen- und Bankkonten. „Vorstand“ steht nur an den 9 begründeten Ausnahmestellen.
- Kein deutscher Go-Text mit „Rolle“ in `modules/finanzen` außer `fakecore.go` (Testhilfe).
- Die Ausnahmen im Vokabeltest haben Gründe, und veraltete Ausnahmen lassen den Test scheitern (gleiches Muster wie web/app).
- Die Records-Änderung betrifft nur den `De`-Text. Fristen, Zwecke und Empfänger bleiben unverändert (nach Stichprobe des Diffs).
- Modulversion 2026.11.79, README und Änderungstabelle sind nachgezogen. Der Diff berührt weder `modules/*` außer finanzen noch andere `web/<modul>`.

Urteil: OK
