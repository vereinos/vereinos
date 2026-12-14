# UI-Review Runde 2
Geprüft: Commit 3a1e7cd83 gegen review-ui-1.md.

## Befunde
1. [niedrig] copy-from-person.tsx:~311 – Die Zeile `data-copy-undone` ist zugleich `role="status"` und wird fokussiert (`tabIndex={-1}`). Mehrere Screenreader sagen dann den Text zweimal an (Fokus und Live-Region). Der Fokus ist die verlässliche Ansage, denn die Zeile wird nicht eingeblendet, sondern gefüllt, und der Fokus folgt im selben Commit. → Nur beobachten, im Browsercheck mit Screenreader prüfen. Falls es doppelt klingt, `role="status"` weglassen. Kein Blocker: eine doppelte Ansage ist besser als gar keine.
2. [niedrig] copy-from-person.tsx:~311 – `focus:outline-hidden` blendet den Fokusring aus. Das ist vertretbar, weil die Zeile kein Bedienelement ist und der Fokus nur programmatisch gesetzt wird (WCAG 2.4.7 gilt nicht für Nicht-Bedienelemente). Der Fokus ist dann nur für Screenreader erkennbar. → Optional ein dezenter Ring (`focus-visible:` mit Token), damit sehende Tastaturnutzer sehen, wo sie sind.

## Bewertung der Punkte aus Runde 1
- Befund 1 (Fokusverlust): behoben. Das `useEffect` auf `undone` läuft nach dem Rendern, wenn die Zeile schon Text hat und damit sichtbar ist (`empty:hidden` greift nicht). Der Fokus landet also auf einem sichtbaren Element. Der Test prüft `document.activeElement`.
- Leeren bei Änderungen (Befund 3): behoben. `handChanges` zählt Änderungen in Schritt 2 und 3, `useEffect(() => setUndone(false), [changes])` leert die Zeile. „Zurücksetzen“ selbst zählt nicht mit, die Zeile bleibt also zunächst stehen. Beim Öffnen und bei „Übernehmen“ wird `undone` ebenfalls zurückgesetzt (Zeilen 84, 145). Der Fokus geht beim Leeren nicht verloren, weil die Änderung vom Nutzer an einem anderen Element ausgelöst wird und der Fokus dort liegt.
- Befund 2 (Live-Region erscheint mit Inhalt): unverändert, nur Beobachtung.
- Neue Texte: „Übernahme rückgängig“ / „Undo taking over“ sind klarer. Sie sind etwas länger, aber der Knopf bricht um (`wrapButtonClass`, `min-h-12`). Finnisch und 360 px sind unkritisch. `scopeMismatch` ist länger, aber reiner Fließtext. Keine festen Farben, keine Inline-Styles.

Urteil: OK
