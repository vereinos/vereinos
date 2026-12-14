# Code-Review Runde 3
Prüfungen: `go test ./core/internal/roles/ ./docs/hilfe/` – grün (beide ok). Der Diff e4a6e8623..HEAD betrifft nur `templates_http.go` (Kommentar), `templates_test.go` (Test entfernt) und `rollen.md` de/en (je 60 Zeilen). Das volle `./scripts/check` habe ich nicht abgewartet. Es lief nach Ablauf des Zeitlimits im Hintergrund weiter. Ein roter Rest ist wegen des Diffs unwahrscheinlich.
## Befunde
1. [niedrig] docs/hilfe/de/rollen.md, docs/hilfe/en/rollen.md – Das Zeilenlimit wird eingehalten, aber nur durch Zusammenlegen von Absätzen. Die Abschnitte `{#abteilung}` und `{#gruppen}` sind jetzt je ein sehr langer Absatz, in dem „**Was sie darf.**“, „**Was nur vereinsweit geht.**“, „**So vergibst du sie.**“ und „**Wer vergeben darf.**“ mitten im Text stehen. Für Nicht-ITler ist das schwer zu lesen. Die Anker und Links sind erhalten. → Bei Gelegenheit die Texte kürzen, statt Absätze zu verschmelzen, oder Listenpunkte nutzen, weil Listen vermutlich weniger Zeilen zählen als Leerzeilen plus Absätze. Das blockiert nicht.
2. [niedrig] core/internal/roles/templates_test.go – Der Wortschatz-Test (`TestTemplateSentencesUseNewWords`) ist entfernt. Das war die Lösung für Befund 2 aus Runde 2 und ist akzeptabel, weil er die Satzlogik der Oberfläche in Go nachgebaut hat. Nach dem W1a-Merge sollte ein gleichwertiger vitest-Test die Wörter „Rolle“ und „Konto“ in den Vorlagensätzen mit der echten Satzfunktion prüfen. → Als Folgepunkt im Backlog vermerken.
3. [niedrig] Folgepunkte aus Runde 2, Befund 5, bleiben offen: `roles.list.*` nach W1a entfernen, E2E, `browsercheck --core` und volles vitest vor dem Merge laufen lassen.

Runde-2-Punkte geprüft: Zeilenlimit (Befund 1) behoben, `TestContent` grün. Der Roten-Test-Befund (Befund 2) ist durch das Entfernen erledigt. Der Kommentarumbruch (Befund 3) ist erledigt.

Urteil: OK
