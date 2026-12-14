# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] core/internal/modsetup/modsetup.go (start/Close) – `closed` unter `mu` verhindert `running.Add` nach `Wait`; `TestNoCallAfterClose` prüft Aufrufzahl und `fetching` über Status, Refresh und RefreshAll. Kein Handlungsbedarf.
2. [niedrig] web/ui/src/components/setup-wizard.tsx – `hint` ist Pflicht-Prop, Tests angepasst, Hinweis wird immer gezeigt. Kein Handlungsbedarf.
3. [niedrig] web/app admin-modules.tsx, module-dialogs.tsx – „fortsetzen“ nur bei `later`, `unknown` zeigt eigenen Text `offered`; Tests und de/en-Texte angepasst. Kein Handlungsbedarf.
Gesamtstand gegen main: Spec-Umfang (Manifest, Vertrag, Kern-Cache, Schreibtisch, Modulübersicht, Hülle, Konformität, Doku) abgedeckt, Tests je Kriterium vorhanden, keine neuen Abhängigkeiten.
Urteil: OK
