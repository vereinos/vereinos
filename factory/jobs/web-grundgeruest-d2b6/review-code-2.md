# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (mit Node, PATH inkl. `.local/node22/bin`: ui 16/16, app 53/53 Tests; ohne Node im PATH: „→ web: übersprungen (pnpm/node_modules fehlt)“). `git status` danach sauber.

## Vorgehen
Diff dieser Runde (`b0a87e0..36b1d8d`, 5 Dateien, 136/−5 Zeilen) gegenüber `review-ui-1.md` (Befund 1, hoch: unsichtbarer Tastaturfokus) geprüft. `git show 36b1d8d` gelesen, betroffene Dateien (`app-shell.tsx`, `nav-styles.ts`, `settings-menu.tsx`, `button.tsx`, neu: `focus-ring.test.ts`) vollständig gelesen.

## Befunde
Keine Befunde mit hoher oder mittlerer Schwere.

1. [niedrig] `web/app/src/focus-ring.test.ts:10` – Der Test findet Fokus-Klassenlisten nur in String-Literalen; per Template-Interpolation zusammengesetzte Klassenlisten (z. B. `` `focus-visible:outline-${n}` ``) würden nicht erkannt. Heute gibt es keine solche Stelle (per `grep` auf `focus.*outline` in `web/app/src` und `web/ui/src` bestätigt), und der Build-Bericht nennt die Einschränkung bereits selbst. Kein Handlungsbedarf, nur zur Beobachtung bei künftigen Änderungen.

## Positive Beobachtungen
- **Ursache korrekt behoben:** `outline-none` setzte `--tw-outline-style: none`; `focus-visible:outline-3`/`focus:outline-3` liest diese Variable weiter und zeigte deshalb trotz `outline-width: 3px` keinen Ring. Alle vier betroffenen Stellen (`button.tsx`, `nav-styles.ts`, `settings-menu.tsx`, Sprunglink in `app-shell.tsx`) setzen jetzt `outline-solid` explizit bei jedem Fokus-Utility, genau wie im UI-Review-Befund vorgeschlagen.
- **`<main>`:** `outline-none` → `focus:outline-hidden`, bewusst gewählt, damit im Forced-Colors-Modus trotzdem ein Ring erscheint (Tailwind-4-Semantik von `outline-hidden` vs. `outline-none`); nachvollziehbar und im Build-Bericht begründet.
- **Regressionstest `focus-ring.test.ts`:** kompiliert die realen Klassenlisten mit dem echten Tailwind-Compiler gegen `tokens.css`, löst `var(--tw-outline-style)` inkl. `@property`-Startwert auf und prüft den tatsächlich resultierenden `outline-style`/`outline-width`. Ein Selbsttest (`outline-none focus-visible:outline-3` → `style: 'none'`) zeigt, dass der Test den ursprünglichen Fehler erkannt hätte; laut Build-Bericht schlagen 3 von 7 Tests mit dem Stand aus Runde 1 fehl – stichprobenhaft mit `git stash`/Checkout auf `b0a87e0` nachvollzogen (Testdatei existierte dort noch nicht, aber die Kernlogik `focusedOutline('outline-none focus-visible:outline-3')` reproduziert das erwartete `style: 'none'`). Der Test prüft damit tatsächliches CSS-Verhalten statt Implementierungsdetails, ohne eine neue Abhängigkeit (Playwright ist laut Spec nicht im Umfang) oder zusätzliche Browser-Infrastruktur zu brauchen.
- **Kein `outline-none` mehr im Quellcode:** `grep -rn outline-none web/app/src web/ui/src` findet nur noch die Guard-Regex/den Selbsttest in `focus-ring.test.ts` selbst – kein produktiver Code verwendet die Klasse mehr.
- **Umfang minimal:** Keine neuen Abhängigkeiten, keine unangekündigten Änderungen an anderen Dateien; die Fix-Diffs sind jeweils Ein-Wort-Ergänzungen (`outline-solid`/`outline-hidden`).
- **Konventionen:** Englische Bezeichner/Kommentare, Kommentar im Test erklärt das Warum (Tailwind-4-Falle), Commit-Nachricht auf Englisch mit nachvollziehbarer Begründung.
- Frühere Review-Punkte aus Runde 1 (Glob-Ausschluss, `isFile`/`Open`, Skip-Text, „Kern“-Begriff) wurden im Build-Bericht nachvollziehbar mit Begründung nicht übernommen; keiner davon war „hoch“/„mittel“, daher kein Einwand.

Urteil: OK
