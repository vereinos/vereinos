# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/app/src/components/module-install-finish.tsx (Trouble) – Der Fokus-Rückgabe-Cleanup hängt davon ab, dass React die Layout-Cleanups vor dem Entfernen des DOM ausführt. Der Test deckt das für Domain-Link und „Erneut prüfen“ ab, es gibt keinen weiteren Fehlerpfad → kein Handeln nötig.
2. [niedrig] module-install-finish.tsx (AddressLine) – `spoken` startet mit `null`, der erste Zustand erscheint erst nach dem Effekt (ein Frame später). Gewollt, damit die Live-Region angesagt wird; durch den renderToString-Test belegt → kein Handeln nötig.

Geprüft: Fokus nach Wegfall von „Erneut prüfen“/Domain-Link (getestet, beide Wege), `cursor-not-allowed` an beiden gesperrten Knöpfen (getestet), leere Live-Region beim ersten Rendern (getestet), Zusatzsatz nach Zeitende (de/en, getestet de), „Frage deine Administration …“ ohne `core.system.read` (getestet, `domainAllowed` aus vorhandenen Rechten, keine neue Abfrage). Freigegebene Texte: Der Diff berührt sie nicht; `slow` und `askAdmin` kommen in `freigegebene-texte.md` nicht vor. Keine Regression erkennbar.

Urteil: OK
