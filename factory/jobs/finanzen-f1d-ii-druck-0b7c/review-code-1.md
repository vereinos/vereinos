# Code-Review Runde 1

(Vom Orchestrator aus dem Bericht des Reviewers abgelegt; der Reviewer hat die Datei nicht selbst geschrieben.)

Prüfungen: ./scripts/check grün (Web-Teil im Worktree übersprungen, web/ unberührt).

- limits.Lights-Umbau ohne Verhaltensänderung; current_test.go im Commit davor (AK 7).
- lightsOf ist die einzige Stelle für die Ampeln, JSON und Druck identisch (AK 4).
- sharePercent ohne Überlauf, Grenzfälle getestet.
- CSV: 9 Spalten, Bestände nur im Abschnitt Konto.
- AK 1–8 je einem Test zugeordnet.

## Befunde
1. [niedrig] Negative Grundlage zeigt „-1 %“; optional Anteil leer lassen.
2. [niedrig] sharePercent weicht bei Grenzen, die kein Vielfaches von 100 Cent sind, minimal ab (nur Hinweis).

Urteil: OK
