# UX-Review Runde 2

Geprüft: Commit 97f03df gegen review-ux-1.md (Komponenten, Texte de/en, Hilfe, Tests).

## Befunde
Behoben aus Runde 1:
- Befund 1 (mittel): „Folgeschritte planen“ steht bei abgeschlossener Ernte mit bestehendem Volk im Aktionsbereich (nur mit Schreibrecht, offline gesperrt mit Begründung). Es öffnet den Assistenten neu, auch nach „Jetzt nicht“. Hilfetext ergänzt. Behoben.
- Befund 2: „Rückgängig“ auch nach „Nicht nötig“, Meldung verschwindet nach 10 s. Die Begründung, bei „Verschieben“ keins anzubieten, ist nachvollziehbar.
- Befund 3: „Mehr“ heißt jetzt „Ändern“ mit Stift-Symbol.
- Befund 4: Ernte ohne Volk bietet keinen Assistenten an; gesperrtes „Übernehmen“ wird erklärt; Bestätigung „Aufgaben angelegt“ als role=status.
- Befund 5, 6, 8: Offline-Text mit Handlungshinweis, Ladefehler mit „Noch einmal versuchen“, Hilfe ergänzt.

Neu:
1. [niedrig] `harvest-detail.tsx` – „Folgeschritte planen“ bleibt auch sichtbar, nachdem die Aufgaben schon angelegt wurden. Ein zweiter Durchlauf legt für offene Aufgaben nichts doppelt an, die Meldung „Aufgaben angelegt“ erscheint aber trotzdem. → Beobachten; ggf. Meldung nur bei tatsächlich neuen Aufgaben.
2. [niedrig] `harvest-follow-up.tsx` – Beim Neuaufbau des Assistenten (key) gehen geänderte Daten verloren; unkritisch, da er bei „Später“ ohnehin neu startet.
3. [niedrig] Übersicht – Doppelte Anzeige „Wartezeit endet“ (Aufgabe und Hinweis) weiter offen, wie in Runde 1 vermerkt (Beobachten).

Der Nutzerweg (Später, Jetzt nicht, Wiederaufnahme über Knopf) ist jetzt vollständig und ohne Sackgasse. Keine Befunde „hoch“ oder „mittel“.

Urteil: OK
