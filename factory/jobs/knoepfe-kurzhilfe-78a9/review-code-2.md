# Code-Review Runde 2
Prüfungen: ./scripts/check – grün

Geprüft: Commit a8742cf83 (Kurzprüfung).

## Befunde
1. [niedrig] web/ui/src/components/tooltip.tsx:~151 – Der Escape-Listener fängt jedes Esc, solange irgendeine Kurzhilfe offen ist, auch wenn der Fokus in einem Texteingabefeld oder IME liegt. Das ist gewollt (WCAG 1.4.13, im Test abgedeckt), aber im Code nur teils begründet → kein Handlungsbedarf.
2. [niedrig] web/ui/src/components/tooltip.tsx:~188 – `if (!shown) return children;` steht nach allen Hooks, die Hook-Reihenfolge bleibt stabil. Alles in Ordnung, nur zur Kenntnis.

Prüfpunkte:
- Listener-Aufräumen: `keydown` (Capture) wird im Cleanup des Layout-Effekts mit denselben Argumenten entfernt. Beim Schließen, bei Änderung von side/text und beim Unmount läuft der Cleanup. `hide` ist per `useCallback` stabil (`clear` ebenfalls), der Effekt startet nicht unnötig neu. Der Listener existiert nur, solange die Kurzhilfe offen ist.
- Tests: 3 neue Unit-Tests (Esc bei Hover-Öffnung mit Fokus woanders und umgebender Handler bekommt das erste Esc nicht; offen bei Tastaturfokus trotz Maus; leeres Label rendert nichts) und eine E2E-Erweiterung. Sie prüfen Verhalten. Angepasste Textprüfungen in person-access, roles, admin-modules(-tabs).
- `modules.refreshAt`: im ganzen Worktree kein Treffer mehr (außer Node-Modulen/Build ausgeschlossen). Neuer Schlüssel `modules.refreshButton` wird in admin-modules.tsx benutzt.
- i18n-Parität: de und en haben dieselben Änderungen (refreshAt entfernt, refreshButton ergänzt, gleiche Schlüssel in hint.*). Der Paritätstest in ./scripts/check ist grün.
- Dokumentation (docs/architektur.md §7) passt zum neuen Verhalten.

Urteil: OK
