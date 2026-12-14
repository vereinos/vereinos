# UI-Review Runde 1
Geprüft: Diff web/ (topbar/src/data.ts, nav.ts, topbar.ts, Tests, e2e), Screenshots in .cache/browsercheck/fin1 (mobil hell/dunkel, Desktop hell/dunkel), Bericht group1 (4/4 grün, axe ohne Verstoß).

## Befunde
1. [niedrig] web/topbar/src/nav.ts:316 – Seiten auf fremdem Host (`foreign`) sehen aus wie Seiten auf dem eigenen Host; kein Hinweis, dass die Seite neu geladen wird (kein SPA-Wechsel). Für Tastatur- und Screenreader-Nutzer ist das unkritisch, weil es normale Links bleiben (Modulwechsel im selben Verein, gleicher Menüstil wie in M3 Navigation Bar üblich) → optional im Wiki/SDK erwähnen; kein Zusatzsymbol nötig, in einer Navigationsleiste wäre es Lärm.
2. [niedrig] web/topbar/src/topbar.ts:432ff – Die Gruppenkachel „Finanzen“ zeigt wie Module den Anfangsbuchstaben „F“ (Screenshot 02-raster-mit-gruppe); kein eigenes Symbol. Konsistent mit dem Raster, nur nicht unterscheidbar von einem Modul → optional später Gruppensymbol.
3. [niedrig] web/topbar/src/nav.ts:278 – Bei mehr als 5 Einträgen (Gruppe bis 6 Seiten plus eigene Links) landen die letzten in „Mehr“; das ist die bestehende, getestete Logik (MAX_DESTINATIONS = 5, aria-current des Rests markiert „Mehr“). Im Screenshot (4 Einträge, 360 px) passen Beschriftungen ohne Umbruch; bei Finnisch/Griechisch sind lange Labels durch das Limit 40 Zeichen und die bestehenden Leistenstile (ellipsis/Umbruch) abgedeckt → keine Änderung nötig.

## Prüfpunkte
- Material 3 / Tokens: nav-styles.ts und styles.ts unverändert, keine neuen Farben, Inline-Styles oder Komponenten; Kachel nutzt die vorhandene `tile`-Klasse inkl. `aria-current`-Hervorhebung. OK.
- 360 px: Leiste mit 4 Einträgen sauber, Aktiv-Pille sichtbar, Raster mit 2 Kacheln (Verein, Finanzen), keine horizontale Rolle (overflow-Check grün). Ziele ≥ 48 px durch den target-Check grün. OK.
- Hell/Dunkel: beide Themen in den Screenshots lesbar, Aktivzustand nicht nur über Farbe (Pille plus fettere Schrift); axe grün. OK.
- Barrierefreiheit: `aria-current="page"` auf Gruppenseite bzw. der Kachel, bei doppelter Adresse wird aria-current vom eigenen Link übernommen (mergeEntries, getestet); Links sind echte `<a>`, Tastaturbedienung und Fokus unverändert; Sichtbarkeit von „Mehr“ als Button mit aria-expanded. OK.
- Fremde Links: normale Links ohne `vos-nav-navigate`, Strg/Cmd-Klick und Rechtsklick funktionieren; keine externen Schriften oder CDNs. OK.
- Robustheit: Gruppendaten werden vom Menü erneut geprüft (https, Icon, Label), Ereignis fälschbar, aber gefiltert. Offline/ohne Daten bleibt `groups` leer und die Leiste zeigt nur eigene Links. OK.
- Sprachen: Label über `localized` mit Rückfall en/de; Texte aus dem Kern, nicht hart codiert. OK.

Urteil: OK
