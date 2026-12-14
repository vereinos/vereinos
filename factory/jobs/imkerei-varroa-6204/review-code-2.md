# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (zweiter Lauf, Exit 0). Der erste Lauf war rot im Workspace web/app (nicht berührt vom Commit) bei Systemlast ~112 und parallel laufendem vitest; ohne Änderung wiederholt grün, passt zum Lastverhalten, das der Builder beschreibt. `vitest run varroa.test.tsx --testTimeout=30000` in web/imkerei: 9/9 grün.

## Befunde
1. [niedrig] web/imkerei/src/components/varroa-count.tsx:~401 – Der Link nutzt `hive.id` ohne `encodeURIComponent`, `queue.tsx` kodiert. `hive-detail.tsx` tut es ebenfalls nicht, daher konsistent mit der Seite; keine Änderung nötig.
2. [niedrig] web/imkerei/src/varroa.test.tsx – Das Umbruchverhalten der Segmente (grid-cols-3) und das Raster unter 420 px sind in jsdom nicht prüfbar; sie sind durch den browsercheck (360 px/Desktop) abgedeckt, wie im Build beschrieben. Kein Handlungsbedarf.

Geprüft und in Ordnung: Der Link „Behandlung eintragen“ erscheint nur mit `canEdit`, das Ziel `/hives/:id/inspections/create` ist als Route vorhanden (app.tsx:131) und wird im Test per href geprüft. Das Abzeichen „Vorgabe – bitte prüfen“ steht genau einmal, mit Karte im Titel, nach „Später“ über den Monaten; der Test deckt Initialzustand, „Später“ und Zurücksetzen ab. `aria-live` liegt nur noch am Ergebnistext, und der Container ist bei fehlendem Wert nicht live, was die Live-Region beim Erscheinen des Ergebnisses sauber auslöst. Der Offline-Banner und der neue Probentext sind getestet. Hilfetexte de/en und README sind an die Oberfläche angeglichen. Kein toter Code und keine neue Abhängigkeit.

Urteil: OK
