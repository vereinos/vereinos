# Code-Review Runde 2
Verzeichnis: /home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-ii-haushaltsplan-ui-08ae, Commit 19e9dd42 (Nacharbeit `git diff b64e6749..HEAD`)
Prüfungen: `./scripts/check` – grün („all checks passed“). `./scripts/browsercheck --module finanzen` – grün (Exit 0, 76/76 Abläufe, 167 Tests, Durchgang Vorjahr grün, Ordner .cache/browsercheck/20261128T212120Z).

## Prüfung der Nacharbeit
1. AdoptDialog: `seen` (Hash, Summen) kommt aus dem `useState`-Initialisierer, Häkchen und `lines_sha256` nutzen nur `seen`. Der Dialog bleibt beim Neuladen bestehen (`key` auf die Version-ID). Der Test (Fokuswechsel, alter Hash gesendet, 409, Entwurf bleibt) prüft das Verhalten. Kein Befund.
2. `changedLines`: Schlüssel (Kategorie, Bereich, Richtung), eine Stelle, Reihenfolge bleibt beim Ändern stabil (Ersetzen am Platz), Entfernen erhält die übrige Reihenfolge. Zeile fehlt: Entfernen ändert nichts, Ändern hängt an. Schlüsseländerung beim Ändern: `submit` prüft zuerst mit `changedLines(b.lines, editing, null)`, also ohne die eigene alte Zeile. Eine Kollision mit einer anderen Zeile erkennt `checkLine`, und `changedLines` fügt sie nie doppelt ein. Doppelte Schlüssel in der Eingabe kann es nach Server-Vertrag nicht geben. Bei doppelten Schlüsseln träfe `findIndex` die erste Zeile. Die Testtabelle (6 Fälle) und der Test „nach Neuladen“ prüfen Ergebnisse (Reihenfolge, Beträge), nicht die Implementierung.
3. Druckregeln: Die Selektoren für den Abschlussnachweis sind nur um `:is(…)` erweitert. Die Seiten haben nie beide Marker, und die Regeln des Nachweises bleiben gleich. Die neuen `break-*`-Regeln sind auf `[data-print-budget]` beschränkt. Der Abschlussnachweis läuft in den browsercheck-Abläufen (grün) weiter.
4. Druckprüfung im E2E: Sie nutzt `emulateMedia`, `expect`-Auto-Retry und `expect.poll`, keine festen Wartezeiten. Am Ende wird zurückgesetzt. Die Prüfung zu `rgb(…)`-Werten ist deterministisch und lief in allen vier Projekten grün.
5. Texte: `budget.adopt.help`, `budget.supplement.text`, `budget.shownMark` und die angepasste `budget_changed` stehen in de und en. i18ncheck läuft in `check` grün.

## Befunde
1. [niedrig] web/finanzen/src/budget.test.tsx (Tabelle `changedLines`) – Die Funktion hat keinen Fall „Schlüssel beim Ändern auf den einer anderen Zeile“. Das ist durch `checkLine` davor abgesichert und dort getestet, aber nicht als Zusammenspiel → optional ein vitest-Fall in der Seite (Ändern auf einen vorhandenen Schlüssel zeigt den Fehler, kein `PUT`).
2. [niedrig] web/finanzen/src/index.css – Die Selektoren `section[data-area] > dl` und `section[aria-labelledby='budget-total']` hängen an Attributen und Struktur der Seite. Ändert sich das Markup, fällt die Regel still weg. Das E2E prüft nur Farben und Überlauf, nicht die Seitenumbrüche → optional ein Kommentar dazu. Kein Handlungsbedarf.

Urteil: OK
