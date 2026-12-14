# UX-Review Runde 2

## Befunde

Geprüft wurde der Nacharbeits-Commit `7fc6d54` (`web/imkerei/src/pages/batch/batch-section.tsx`, Tests, i18n, Backlog).

- Befund 1 [mittel] aus Runde 1 (Fehler beim Laden der Sammel-Durchsichten sieht aus wie „keine offen“): behoben. `batches.isError` zeigt jetzt einen `Alert` (`role="alert"`) mit Text, der ausdrücklich sagt „Vielleicht ist hier eine offen“, plus Knopf „Noch einmal versuchen“ (`refetch`). Bei Status 0 (kein Netz) ein eigener, passender Text (`batch.loadOffline`). Beide Texte über i18n in de/en, Ton klar und handlungsorientiert.
- Befund 2 [niedrig] aus Runde 1 (kein Ladezustand): ebenfalls behoben. `batches.isPending` zeigt eine schlichte Statuszeile (`role="status"`, „Sammel-Durchsichten werden geladen …“), bewusst nur Text statt Skeleton, damit die Stand-Seite bei „keine offen“ nicht springt – nachvollziehbare Entscheidung für die Zielgruppe.
- Tests decken beide neuen Zustände ab (Fehler mit Wiederholen, Offline auf Englisch, Ladezeile verschwindet nach Ankunft der Daten) – keine Regression erkennbar; der bestehende Lösch-Testfall bleibt unverändert funktionsfähig.
- Rückgenommener Backlog-Eintrag ist eine reine Dokumentationsentscheidung des Orchestrators, nicht UX-relevant.

Keine neuen UX-Befunde durch die Nacharbeit. Die in Runde 1 als „niedrig“ eingestuften Punkte (Kontrollkästchen 20×20 px, doppelte Prüfung in `batchReplay`) wurden laut `build.md` bewusst nicht geändert; das ist für diese Runde kein Blocker.

Urteil: OK
