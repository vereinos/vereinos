# UI-Review Runde 2
Statische Prüfung (kein Browser) von web/app/src/pages/people.tsx im Worktree.

## Befunde aus Runde 1
1. Live-Region (mittel): behoben. people.tsx:415-417 rendert `<p role="status" aria-atomic="true" data-people-count>` immer, also auch bei loading, error und leerer Liste. Nur der Inhalt wird bedingt gefüllt. `empty:sr-only` verhindert eine leere sichtbare Zeile.
2. Häkchen am Statusfilter (mittel): behoben. people.tsx:570 zeigt das Häkchen bei jeder Breite (`hidden medium:block` entfällt). Das Segment hat `flex-auto min-w-0 px-3` und der Text `truncate`. Ob „Ausgetreten“ und die finnischen Texte bei 360 px ganz sichtbar bleiben, ist statisch nicht belegt. Das prüft `./scripts/browsercheck --core`.
3. wrap-anywhere (niedrig): behoben. Die zweite Zeile (`data-person-second`, :517) hat `wrap-anywhere`.
4. Chips als Gruppe benannt (niedrig, optional): unverändert, kein Blocker.
5. Filter bei URL-Filtern (niedrig): behoben. :152 startet `filtersOpen` mit `FILTER_PARAMS.some((k) => params.get(k))`. Der Bereich ist also aufgeklappt, wenn die URL Filter enthält.
6. Ziel „Personen“ bei nur `core.accounts.read` (niedrig): statisch nicht erneut verifiziert, kein Blocker.

## Befunde
Keine neuen Befunde mit Stufe hoch oder mittel.
1. [niedrig] web/app/src/pages/people.tsx:570-571 – Häkchen (ca. 18 px) und `truncate` konkurrieren auf 360 px um die Breite. → Im Browsercheck bei Finnisch prüfen, ob die gewählte Option abgeschnitten wird.

Urteil: OK
