# UX-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/pages/settings-menu.tsx`, `club-wizard.tsx`, `help.tsx` – Beim Wechsel zu einer künftig nachgeladenen Sprache (sobald `OFFERED` über `de`/`en` hinauswächst) bleibt laut Spezifikation absichtlich der alte Text stehen, bis die neue Sprache da ist; es gibt dabei keinen Lade-Hinweis (Spinner/„wird geladen …“). Bei den heute angebotenen Sprachen (`de`, `en`, beide fest eingebunden) ist das unsichtbar, weil kein Netzwerk-Nachladen stattfindet. Sobald die erste echte Zusatzsprache in `OFFERED` kommt (z. B. bei langsamer Verbindung), merkt eine ältere Nutzerin am Handy evtl. nicht, dass die Auswahl schon gegriffen hat → bei der ersten Freigabe einer Zusatzsprache prüfen, ob ein kurzer, dezenter Lade-Zustand (z. B. Radio-Knopf kurz deaktiviert) nötig ist. Kein Hindernis für diese Runde, da nur `de`/`en` angeboten werden.
2. [niedrig] `scripts/i18ncheck` – Die Fehlermeldungen („key not in en“, „placeholders [...] en has [...]“, „unknown language code x“) sind technisch-englisch und richten sich an Entwickler/Übersetzer, die `./scripts/check` oder die Weblate-Pipeline betreuen, nicht an Vereinsvorstände. Das ist für ein internes Prüfwerkzeug vertretbar (entspricht der Konvention „Code/Kommentare auf Englisch“), aber falls das Tool je direkt von Freiwilligen aufgerufen wird, wäre eine kurze deutsche Zusammenfassung am Ende hilfreich. Kein Blocker.

## Hinweise ohne Einstufung
- Die vom Builder selbst benannte Abweichung „25 statt 26 Dateien“ betrifft die Spezifikationszählung, nicht die Oberfläche: Die angebotene Auswahl (`OFFERED`) bleibt unverändert `['de','en']`, Nutzer sehen also keinen Unterschied.
- Die Sprachnamen (`language.<code>`) sind in de/en identisch und als Eigenname hinterlegt (z. B. „Polski“, „Ελληνικά“) – das ist für die Auswahlliste freundlich und sprachunabhängig lesbar, sobald weitere Sprachen angeboten werden.
- Die Rückfall-Reihenfolge `en → de` statt bisher `de` ist eine bewusste, in der Spezifikation begründete Verhaltensänderung (verständlicher für fremdsprachige Nutzer); die Texte selbst (z. B. „Sprache wählen“, Einführungstext im Einrichtungsassistenten) sind weiterhin klar und ohne Fachjargon.
- Kein neuer Assistent in diesem Umfang, daher „Später“/„Jetzt nicht“ nicht einschlägig – passt zur Spezifikation („Kein neuer Assistent“).
- CONTRIBUTING.md „Übersetzen“ richtet sich an technische Mitwirkende (Einrichtung von Codeberg Translate), nicht an Endnutzer; Sprache und Detailtiefe sind dafür angemessen.

Urteil: OK
