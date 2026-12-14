# UX-Review Runde 1
## Befunde
Geprüft: Diff (Locales, Seiten, Hilfe), Fotos in `.cache/browsercheck/20261130T073332Z/vorjahr/screenshots/finanzen-vorjahr/haushalt/`. Angesehen: `mobile-hell/haushaltsplan-aus-dem-vorjahr/04-haushaltsplan-aus-dem-vorjahr-meldung.png` und `mobile-dunkel/…/04-…-meldung.png` (360 px): Meldung "Version 1 aus dem Haushaltsplan 2023 übernommen – Beträge bitte prüfen." steht gut lesbar über "Versionen", mit deutlichem Fokusrahmen, hell wie dunkel, nichts läuft über.

Entscheidungen E1 bis E5: in de und en wie vom Maintainer beschlossen umgesetzt (E1 de/en, E2 de/en, E3 unverändert, E4 "Gesamt Soll und Ist" / "Total planned and actual", E5 beide Texte, `mayNot` de "Bitte wende dich an den Kassenwart." / en "Please ask the treasurer."). Alles über i18n.

1. [niedrig] Hilfe `#aufstellen` (de/en) – Der Absatz "Aus dem Vorjahr übernehmen" bleibt mit rund neun Sätzen lang, die Unterpunkte bringen aber eine klare Gliederung (Deaktivierte Kategorien, Wenn die Übernahme nicht geht). Besser als vorher; Aussagen vollständig erhalten. → nichts nötig.
2. [niedrig] Hilfe `#nachtrag` (de/en) – Zwei Absätze zu einem verschmolzen (nur wegen der 60-Zeilen-Grenze). Leicht schlechter lesbar, der Satz "Solange ein Entwurf besteht …" hängt jetzt am Ende eines langen Absatzes. → bei Gelegenheit wieder trennen, wenn die Grenze es zulässt.
3. [niedrig] Hilfe `#soll-ist` (de/en) – Besser als vorher: der Block "Auf Papier und als Tabelle" mit drei Punkten (Kassenbericht, Arbeitsstand, CSV) ist schneller zu erfassen als der frühere Riesenabsatz. Alle Aussagen erhalten (Version/Tag/Gremium, "Das Soll ist nicht Gegenstand der Kassenprüfung.", Nachtrag nach Kassenprüfung, Handy/Druck, CSV-Details); nur Tabelle heißt nun "Gesamt Soll und Ist" (E4). Der englische Text erklärt die deutschen Begriffe weiter in Klammern. → nichts nötig.
4. [niedrig] Hilfe, Listen – Leerzeilen vor Listen entfernt. Nach CommonMark darf eine Aufzählung einen Absatz unterbrechen, goldmark rendert sie daher als Liste (nicht selbst gerendert; `TestContent` und `./scripts/check` sind laut Build grün). Bei Wiki-Export oder anderen Renderern bleibt ein Restrisiko. → falls ein Renderer die Listen als Fließtext zeigt, Leerzeilen wieder setzen und Zeilengrenze anpassen.
5. [niedrig] `restore_unconfirmed_budget` – Der neue Satz nennt nur noch die Handlung, nicht mehr den Grund; so vom Maintainer gewollt, handlungsorientiert und verständlich. → nichts nötig.

Die Meldung nach der Übernahme ist fokussiert (Live-Region) und sichtbar; Leer-, Lade- (Platzhalter in Angebotshöhe) und Rechte-Zustand sind bedacht.
Urteil: OK
