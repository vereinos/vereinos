# UX-Review Runde 1

Geprüft: Spec, Build und Diff aus Sicht einer Vereinsleitung ohne IT-Kenntnisse (Tablet, kleiner Laptop). Kein Assistent nötig: Es ist ein Schalter, keine Aufgabe.

## Was gut ist
- Der Knopf sitzt in der Leiste selbst und ist mit 48 x 48 px groß genug. Das Symbol (Seitenleiste mit Pfeil) zeigt die Richtung.
- Die Wörter in den Einstellungen sind klar: „Seitenleiste“ mit „Mit Beschriftung“ und „Nur Symbole“. Man muss nicht raten, was gemeint ist. Kein Fachjargon, Begriff durch `vocabulary.test.ts` abgesichert.
- Standard ist ausgeklappt, also ändert sich für Nutzer nichts, bis sie selbst umschalten.
- Zwei Wege zur selben Einstellung (Knopf und Profilmenü), beide zeigen denselben Zustand.
- Unter 600 px gibt es weder Knopf noch Menügruppe. Es erscheint also keine Einstellung ohne Wirkung.
- Rückgängig ist ein Klick, keine Rückfrage. Die Wahl bleibt nach dem Neuladen und nach dem Abmelden erhalten. Der Fokus bleibt auf dem Knopf.
- Alle Texte laufen über i18n (de + en), Farben über Tokens, Übergang nur mit `motion-safe`.
- Eingeklappt bleiben Name (für Screenreader) und `title` an jedem Link. Der aktive Eintrag bleibt markiert.

## Befunde
1. [niedrig] Navigation, `title` an den Links – Der Name erscheint nur beim Darüberfahren mit der Maus. Auf Tablets (Berührung) und bei Tastaturbedienung sieht man ihn nicht. Das ist die Zielgruppe der Funktion. Wer eingeklappt hat und ein Symbol nicht kennt, kann den Namen nicht sehen, außer er klappt wieder aus. Die Spec nimmt das bewusst in Kauf („Später“, Tooltip-Bauteil aus `knoepfe-kurzhilfe-78a9`) → Bei der Übernahme des Tooltips diesen Punkt zuerst umstellen. Bis dahin das Profilmenü oder den Knopf als Rückweg lassen, so wie es ist.
2. [niedrig] Navigation, Knopf – Das Symbol allein sagt vielen nicht, dass es die Beschriftung betrifft. Der Hinweis „Beschriftung ausblenden / einblenden“ erscheint wieder nur per Maus. Dazu ist der Knopf ganz unten am Rand der Leiste und bei hohen Fenstern weit von den Zielen entfernt → Kein Eingriff nötig, weil das Profilmenü denselben Schalter mit Worten bietet. Optional dort einen kurzen Hinweis geben, z. B. „Auch über den Knopf unten in der Leiste“.
3. [niedrig] Navigation, niedrige Fenster – Bei etwa 600 px Höhe in der Verwaltung (7 Ziele plus Knopf) kann der Knopf an die Ziele stoßen. Das steht im Build und fiel im Browsercheck nicht auf → Beobachten; falls es auftritt, die Leiste scrollbar machen.
4. [niedrig] Navigation, `title` unter 600 px – Bei gespeichertem „Nur Symbole“ erscheint der `title` auch auf der unteren Leiste, wo die Beschriftung sichtbar ist. Harmlos, im Build erklärt → Keine Änderung.

Zustände: leer, lädt, Fehler, ohne Rechte und ohne KI sind hier nicht berührt. Bei wenigen erlaubten Zielen schrumpft die Leiste, der Knopf bleibt. Bei gesperrtem `localStorage` gilt die Wahl nur für den Besuch (wie Farbschema), das ist akzeptabel.

Urteil: OK
