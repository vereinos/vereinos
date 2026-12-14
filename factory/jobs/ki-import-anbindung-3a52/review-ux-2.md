# UX-Review Runde 2

## Befunde
Keine neuen Befunde.

## Würdigung (nicht änderungsrelevant)
- ux-1 #1 (mittel, „kein Treffer“ als roter Fehler) ist behoben: Der Hinweis „Die KI hat keine passende Spalte gefunden“ steht jetzt in einer eigenen, neutral eingefärbten (`text-on-surface-variant`), `aria-live="polite"` Zeile im KI-Bereich statt in der roten, assertiven Fehlerzeile. Die Zeile liegt schon vor der eigentlichen Meldung im DOM (gut für Screenreader) und wird bei jedem Schrittwechsel/jeder Aktion zuverlässig geleert, sodass sie nicht aus Versehen von einem früheren Lauf stehen bleibt.
- ux-1 #3 (niedrig, Layout-Sprung) ist behoben: Schritt „Zuordnung“ öffnet erst, nachdem der KI-Status bekannt ist (`await aiStatusLoaded.current`). Das Promise löst sowohl bei Erfolg als auch bei Fehler auf (kein Hänger, falls `GET /suggestion` scheitert oder nie antwortet läuft es über denselben Reject-Pfad in `setAiStatus(null)`), die Seite bleibt also auch ohne KI-Dienst nutzbar. Die Wartezeit fällt nur an, wenn der Status langsamer da ist als Dateiwahl + Vorschau, was laut Hinweisen für Reviewer der Normalfall ist.
- ux-1 #2 (niedrig, langer Pflichttext) blieb bewusst unverändert in der Struktur; die Präzisierung „Namen von Mitgliedern werden ersetzt“ (statt nur „Namen“) macht den Satz an dieser Stelle klarer, ohne ihn zu verlängern – passt zur Beobachtung aus Runde 1.
- Die Fehlerbehandlung in `aiSuggester.Status` (Kontext beim Verpacken von Fehlern) und die dokumentierte Grenze zur Unicode-Normalisierung sind reine Backend-/Doku-Änderungen ohne Auswirkung auf den beobachtbaren Ablauf für Vorstände/Kassierer.
- `HelpLink` < 48 px (ui-1 #1) wurde absichtlich nicht in diesem Job behoben, da es eine vorbestehende Eigenschaft der gemeinsamen Komponente ist und nicht zum Umfang „nur Text/Doku“ passt; das ist eine nachvollziehbare Abgrenzung, keine neue UX-Lücke dieses Diffs.

Urteil: OK
