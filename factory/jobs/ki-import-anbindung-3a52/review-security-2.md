# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- core/cmd/vos-core/clubimport_wiring.go (`aiSuggester.Status`): Das Verhalten ist unverändert. Ein Fehler von `ai.Service.Get` ergab schon vorher einen Fehler. Jetzt wird er nur mit `ai settings: %w` umhüllt, und `clubimport.SuggestStatus` umhüllt ihn noch einmal. „Nicht eingerichtet/nicht freigegeben“ gibt `Available: false` und `nil` zurück. Ein Lesefehler führt also nicht zu „verfügbar“ (fail-closed), das prüft `TestAiSuggesterStatusError`. Der Fehler läuft über `h.fail` (Standardpfad: generische 500, Detail nur im Log). Der zusätzliche Text enthält weder Werte noch personenbezogene Daten.
- security-1 #1: Der Hinweis lautet jetzt in de/en und in docs/import.md „Namen von Mitgliedern werden ersetzt“. Das entspricht dem, was der Kern auch bei bestätigter Kopfzeile garantiert (`NamesIn` → `Known`). Erledigt.
- security-1 #2: Die fehlende NFC/NFD-Normalisierung steht als zweite Grenze in docs/datenschutz/ki.md, mit Folge und Bedingung (nur bei bestätigter Kopfzeile). Keine neue Abhängigkeit. Als Folgepunkt vertretbar.
- security-1 #3 (Ratenbegrenzung pro Konto): bleibt laut Orchestrator im Backlog. Es ist ein niedriger Befund und blockiert nicht.
- web/app/src/pages/admin-import.tsx: Das Warten auf `aiStatusLoaded` kann nicht hängen bleiben oder abbrechen. Das Promise hat einen Ablehnungs-Handler und wird deshalb immer erfüllt. Die neue Notizzeile zeigt nur einen festen i18n-Text, kein HTML und keine Anbieterdaten. Am Auslösen des KI-Aufrufs ändert sich nichts: Er läuft weiterhin nur auf Knopfdruck.
- Merge da5d268 ohne Konflikte; neue Abhängigkeiten gibt es nicht (Go und pnpm unverändert).

Urteil: OK
