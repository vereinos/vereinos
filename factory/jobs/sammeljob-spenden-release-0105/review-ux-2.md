# UX-Review Runde 2

Geprüft: `git show 5df304f6 -- web/spenden` (neuer Text `setup.club.refusedAll` und seine Anzeige). Nichts ausgeführt, keine Fotos angesehen.

- Verständlichkeit: de und en sind klar, ohne Fachjargon, passend zu `setup.club.refused`. „Du“-Ansprache wird nicht verletzt.
- Nächster Schritt: „alle Angaben prüfen“ mit Beispiel (unsichtbare Sonderzeichen); danach erneut „Weiter“. Kein Feld wird zu Unrecht beschuldigt.
- Keine Sackgasse: Die Eingaben bleiben erhalten, „Weiter“ versucht es erneut, „Später“ und „Jetzt nicht“ bleiben nutzbar. Der Hinweis steht als `role="alert"` unter dem Formular bei den Assistenten-Knöpfen.

## Befunde
1. [niedrig] Schritt 1, `setup.club.refusedAll` – Hilft das Prüfen nicht, nennt der Text keinen weiteren Weg. → Später ergänzen: „Klappt es weiterhin nicht, wende dich an die Person, die VereinOS betreut.“
2. [niedrig] Schritt 1, `setup.tsx` – Scheitert der nächste Klick auf „Weiter“ schon an der Prüfung im Browser, bleibt der alte allgemeine Hinweis neben den Feldfehlern stehen. → Später `clubRefused` auch dort zurücksetzen.

Urteil: OK
