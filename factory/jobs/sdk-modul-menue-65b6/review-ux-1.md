# UX-Review Runde 1

## Befunde
1. [niedrig] `sdk/nav.md`, Abschnitt „Navigation“ – Der Hinweis, dass eine SPA nach `preventDefault()` `aria-current` selbst setzen muss (sonst bleibt der alte Eintrag markiert), steht nur im Codebeispiel, nicht als Warnsatz im Fließtext → kurzer Satz ergänzen, etwa „Ohne diesen Schritt bleibt der zuvor aktive Eintrag markiert.“
2. [niedrig] Build-Bericht (`build.md`) nennt „Ziel-Hinweise unter 48 px“ aus der Browserprüfung; laut Bericht stammen alle acht aus der Imkerei, keiner aus `<vos-nav>`. Für künftige Reviewer wäre ein expliziter Vermerk in `sdk/nav.md` oder im Prüfbericht hilfreich, dass dieser Befund modulfremd ist, damit er nicht versehentlich `<vos-nav>` angelastet wird.

## Prüfung
- **Assistent:** nicht zutreffend – `<vos-nav>` ist reines Navigationselement ohne Assistentenfluss; Spec schließt „Später“/„Jetzt nicht“ explizit aus. Passt.
- **Ablauf:** wenige, klare Interaktionen (Klick, „Mehr“ öffnen/schließen, Tastatur); sinnvolle Defaults (max. 5 Ziele sichtbar, Rest unter „Mehr“); nichts wird doppelt eingegeben, da das Element nur bestehende `<a>`-Kinder liest.
- **Texte:** `navLabel`, `navMore`, `navClose` in de/en vorhanden, kurz, ohne Fachjargon, vollständig über i18n (`web/topbar/src/locales/{de,en}.json`) geführt und deckungsgleich in den Schlüsseln.
- **CLI:** nicht betroffen (kein CLI-Bezug in diesem Umfang).
- **Zustände:** leer (ohne gültige Einträge kein Rendering, kein reservierter Platz), viele Einträge (>5 → 4 + „Mehr“), Fokus/Tastatur (Pfeile, Escape mit Fokus-Rückgabe, Tab-Falle im Sheet), ohne Rechte (Modul filtert selbst, im Vertrag klar als keine Sicherheitsgrenze dokumentiert), ohne KI nicht relevant – alle plausibel bedacht und laut Build-Bericht per vitest/Browserprüfung abgedeckt.
- **Screenshots** (`WT/.cache/browsercheck/full1/screenshots/sdk/nav/`, mobil/desktop, hell/dunkel): Bar unten am Handy mit Symbol+Beschriftung und „Mehr“, Rail links am Desktop unter der Leiste, „Mehr“-Fläche mit sichtbarem „Schließen“-Knopf, letzter Seitenabsatz bleibt beim Scrollen vollständig über der Bar sichtbar – deckt sich mit der Spec.

Urteil: OK
