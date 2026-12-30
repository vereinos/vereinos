# UI-Review Runde 2

Geprüft: Änderung seit 624b4d76c (Oberfläche, Texte de/en, `import-liste.spec.ts`) und Stichproben der Screenshots aus `20261229T170229Z` (360 px hell und dunkel, Desktop dunkel). Nichts selbst ausgeführt; `check` und Browsercheck sind laut `build.md` grün.

Befunde aus Runde 1:
1. Fokus nach „Erlauben“ auf der Seite des Moduls: behoben. Die Meldung wird fokussiert, `import-liste.spec.ts` prüft `toBeFocused`.
2. Markierung und Fokus bei Zuordnungsfehlern: behoben (`aria-invalid`, `aria-describedby` auf die Meldung, Fokus auf das Ziel).
3. Hinweis zum Mitglied: behoben (`fieldset` mit `legend` und Hinweis darüber).
4. Gleichnamige Knöpfe bei mehreren Listen: behoben (`aria-describedby` auf die `h3`).
5. Hinweis am Handy: behoben („Das geht auch am Handy.“).
6. Vorlesen von Ergebnis und „Neu prüfen“: behoben (`describedBy` an der Überschrift).
7. Aufnahme mit Herkunft `manual`: ergänzt, im dunklen Thema bei 360 px gut lesbar.

In Ordnung: nur Tokens, keine festen Farben oder Inline-Styles, keine externen Quellen; in den angesehenen Bildern bei 360 px keine Seitenrolle, Gruppe und lange Texte brechen sauber um. Die neuen Zustände (offener Speicherstand, „Unklar“ mit fehlender Erlaubnis) nutzen vorhandene Bausteine und hängen nicht an der Farbe.

## Befunde
Keine neuen.

Urteil: OK
