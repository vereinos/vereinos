# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (Bedingung für die Auftragsverarbeitung) ist mit Commit 61f64012b behoben. In der Hilfe (de/en, `#datenschutz`) und im Assistenten-Text `privacy` (de/en) hängt der Vertrag jetzt daran, ob der Anbieter Angaben über Mitglieder bekommt: weil sein Modul sie ihm schickt oder weil er den Server betreut. Er hängt nicht mehr am Lesen durch das Modul. Damit gibt es keinen Widerspruch mehr zur Aussage beim Katalog-Abruf („keine Angaben über Mitglieder“).
- Die Aussagen bleiben richtig: Der Verein bleibt verantwortlich. Art. 28 DSGVO und der Vertrag zur Auftragsverarbeitung sind genannt, mit „meist“. Nirgends steht, dass kein Vertrag nötig sei. „Anbieter hinzufügen“ fragt jetzt „ob“ ein Vertrag nötig ist. Hilfe de und en sagen inhaltlich dasselbe.
- Umgestellte Absätze: Die Sätze zu Prüfprotokoll und Mitteilung und der Satz „kann nie Module von VereinOS ersetzen“ sind nur verschoben worden. Der weggefallene Satz zu Rechten und Entfernen steht weiter auf der Seite, nämlich in `#nicht-von-vereinos` (Zeile 11), in `#abo-beenden` (Zeile 35) und im Assistenten (`rights`). Es geht also kein Sicherheitshinweis verloren.
- Zugriff, Eingaben, Geheimnisse, Modulgrenzen, Härtung, Lieferkette: Der Commit ändert nur Texte und einen Test, nichts an Server, API, Rechten oder Abhängigkeiten. Der Text wird weiter über `t()` als Textknoten gerendert, ohne Interpolation.
- Tests: `go test ./docs/hilfe/...` ist grün. Der vitest `admin-modules-publishers.test.tsx` ist grün (40/40) und prüft den neuen Wortlaut.
Urteil: OK
