# UX-Review Runde 1
## Befunde
1. [niedrig] web/finanzen/src/pages/budget.tsx (send/run) – Der Hinweis steht als Alert oben auf der Seite und bleibt bis zur nächsten Aktion stehen (kein Auto-Ausblenden), das ist gut. Der Fokus geht nach dem Schließen auf die Versionsüberschrift darunter, nicht auf den Hinweis. Bei langer Liste am Handy liegt der Hinweis dadurch knapp über dem Sichtbereich; Screenreader hören ihn über role="alert" → optional den Fokus auf den Hinweis statt auf die Überschrift setzen. Nicht blockierend.
2. [niedrig] Text – Die eingetippte Position ist weg, der Hinweis sagt das offen und nennt den nächsten Schritt („trage die Änderung noch einmal ein“). Das ist laut Maintainer entschieden, kein Befund. Ein Vorbefüllen des Dialogs wäre später eine Verbesserung.

Geprüft:
- de und en vorhanden (`error.code.budget_changed_budgetLines`), de-Wortlaut entspricht der Entscheidung, en gleichwertig und verständlich, kein Fachjargon. Der Schlüssel ist vom allgemeinen `budget_changed` getrennt und per Test abgesichert.
- Dialog schließt sich bei 409, Seite lädt neu, Hinweis erscheint nur einmal (Test), andere Fehler bleiben im Dialog.
- Verfahrensdoku Abschnitt 14: Absatz zur Oberfläche gibt den Wortlaut und das Verhalten (Dialog schließt, Neuladen) richtig wieder und passt zur Umsetzung. Der Änderungsvermerk (2026.11.43) stimmt mit Spec und Code überein.

Urteil: OK
