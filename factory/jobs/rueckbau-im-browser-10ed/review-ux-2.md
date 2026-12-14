# UX-Review Runde 2

Geprüft: Diff seit `baa6b2bd` in `web/app/src/components/module-rollback.tsx`, `module-card.tsx`, `pages/admin-modules.tsx`, Locales de/en, `docs/hilfe/de|en/module.md`, `docs/supervisor.md`, CLI-Texte in `core/internal/supervisor/rollback.go` und `update.go`.

Stand der Befunde aus Runde 1:
- 1 (mittel, zurückkehrende Löschungen): behoben. `dialog.erasures` (de/en) sagt jetzt „Was seitdem darin gelöscht wurde, ist wieder da.“ vor dem Satz zu Mitgliedern und Konten. Die Hilfe nennt das mit dem Beispiel Buchung/Termin.
- 2 (mittel, Weg von der Karte): behoben. Bei einem abgebrochenen Update zeigt die Karte den Knopf „Update zurücknehmen“ (nur mit Recht und bei verwalteten Modulen), er öffnet die Detailseite. Der Hilfe-Link zeigt auf `#vorige-version`. Bei `restore_pending` bleibt alles wie bisher.
- 3 (niedrig, Knopftext): behoben, „Zurücknehmen“/„Take back“.
- 4 (niedrig, roter Kasten bei `interrupted`): behoben. Der Dialog nutzt dafür einen ruhigen Satz („… bekommt seine Daten von vor dem Update am … zurück.“) ohne roten Kasten und ohne roten Knopf.
- 5 (niedrig, Uhrzeit bei „möglich bis“): behoben.
- 6 (niedrig, CLI): behoben. Die Zeiten stehen jetzt in Ortszeit, die Warnung sagt, dass der Rückbau über die Kommandozeile Löschungen nicht nachholt. Der Hinweis steht auch in `docs/supervisor.md`.

## Befunde
1. [niedrig] `ModulePrevious` bei `interrupted` – Der Hinweis `maybeRunning` („Läuft das Update gerade noch auf dem Server …“) steht immer da, auch wenn sicher kein Update mehr läuft. Für seltene Nutzer ist das etwas Rauschen, das sachlich aber stimmt und nachvollziehbar begründet ist (laufendes und abgebrochenes CLI-Update sind nicht zu unterscheiden). → So lassen. Optional später nur zeigen, wenn das Update erst vor Kurzem begonnen hat.
2. [niedrig] CLI-Warnung – Der Verweis „(docs/backup.md)“ ist ein Repository-Pfad. Auf einem installierten Server liegt die Datei so nicht vor. → Optional auf die Wiki- bzw. Hilfe-Adresse verweisen.

Urteil: OK
