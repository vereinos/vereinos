# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht vollständig gelaufen (Auftrag: Rechner ausgelastet, voller Lauf durch den Orchestrator vor dem Merge). Gezielt: vitest `admin-modules-tabs`, `admin-modules-update`, `admin-modules` – grün (3 Dateien, 97 Tests); `pnpm typecheck` – grün. Laut build.md: Browsercheck `--core` grün, erster voller check-Lauf grün, spätere Läufe nur durch Zeitüberschreitungen in nicht berührten Tests rot.

Abgleich mit der Spec:
- AK 1: Versionszeile `[data-version]` mit `modules.version` (vorhandener Schlüssel „Version {{version}}“), `text-body-small text-on-surface-variant`, nur bei nicht leerer Version; Test für 2026.12.1 und für leere Version vorhanden.
- AK 2: `modules.hint.update` (de/en), „Zum Update“ mit `variant="secondary"`, Dialog `[data-versions]` „Version 2026.12.1 → 2026.12.2“ getestet; Sperrgrund, Handy-Hinweis und `cardHint` unverändert.
- AK 3: Badge `[data-updates-badge]` mit `aria-hidden`, Tokens `bg-error`/`text-on-error` vorhanden (Kontrast in `theme.test.ts` ≥ 4.5 abgesichert), `ariaLabel` bleibt `updatesCount`; nach „Jetzt nicht“ kein Badge, kein aria-label (getestet). `updatesDot` kommt in `web/` nirgends mehr vor (grep).
- Update-Dialog unverändert; e2e-Ablauf an neue Texte und Badge angepasst.
- Das Leerzeichen vor dem Badge gegen axe `label-content-name-mismatch` ist sinnvoll und kommentiert.

## Befunde
1. [niedrig] web/app/src/components/module-card.tsx:349 – Die Versionszeile hat kein `wrap-anywhere`, anders als Name und Kurzbeschreibung; eine ungewöhnlich lange Version eines fremden Anbieters könnte auf 360 px überlaufen. → `wrap-anywhere` ergänzen.
2. [niedrig] web/app/src/pages/admin-modules.test.tsx:115 – `textContent.replace('Version 2026.10.0', '')` prüft indirekt über Text; ausreichend, aber spröde. → Optional: Prüfung über den Text ohne `[data-version]`-Knoten.

Urteil: OK
