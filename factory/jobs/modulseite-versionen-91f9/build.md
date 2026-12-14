## Runde 1
Status: FERTIG
Commits: 6cc24518 Show module versions on cards and an update badge on the tab
Geändert:
- `web/app/src/components/module-card.tsx`: Versionszeile `[data-version]` („Version …“, `text-body-small text-on-surface-variant`) unter Kurzbeschreibung/Kopf, nur bei nicht leerer Version; Update-Hinweis nutzt `modules.hint.update`, „Zum Update“ jetzt `variant="secondary"` (M3 tonal: secondary-container); Sperrgrund, Handy-Hinweis, `cardHint` unverändert.
- `web/app/src/pages/admin-modules.tsx`: Reiter „Updates“ mit Badge `[data-updates-badge]` (`rounded-full bg-error text-on-error text-label-small min-h-4 min-w-4 px-1`, `aria-hidden`), `ariaLabel` bleibt `modules.tabs.updatesCount`.
- `web/app/src/components/tabs.tsx`: nur Doku-Kommentar („dot“ → „badge“).
- `web/app/src/locales/de.json`, `en.json`: `modules.hint.update` neu, `modules.tabs.updatesDot` entfernt (stand nur in de/en).
- `web/app/src/pages/admin-modules-update.test.tsx`: neuer Test für Version 2026.12.1, Hinweis „Update auf 2026.12.2 verfügbar“, Dialog `[data-versions]` „Version 2026.12.1 → 2026.12.2“, leere Version ohne Zeile; englischer Text; alte Texterwartungen angepasst.
- `web/app/src/pages/admin-modules-tabs.test.tsx`: Reitertexte mit Badge „1“, `aria-hidden`, aria-label; nach „Jetzt nicht“ kein Badge und kein aria-label.
- `web/app/src/pages/admin-modules.test.tsx`: die Karte zeigte bisher bewusst keine Version; Erwartung umgestellt (Version da, Speicher/CPU/Datum weiterhin nicht).
- `web/e2e/flows/core/module-update.spec.ts`: neuer Hinweistext, Versionszeile und Badge „2“ im Browserablauf.
Prüfungen:
- `./scripts/check` – erster Lauf grün (vor der letzten kleinen Änderung, Leerzeichen vor dem Badge). Zwei weitere Läufe unter Last (Load 60–100, parallele Builds) rot nur durch Zeitüberschreitungen in nicht berührten Tests (u. a. `finanzen` book.test „Test timed out in 15000ms“, `imkerei` batch.test, beim ersten Wiederholversuch `admin-modules-manage`/`admin-import`/`security` mit `main()` null). Danach gezielt: `pnpm typecheck` grün, alle App-Tests (111 Dateien, 2699 Tests) grün, die zuvor roten Dateien einzeln grün.
- `./scripts/browsercheck --core` (alle 43 Abläufe, 360 px/Desktop, hell/dunkel): grün, 284 Tests, keine Befunde.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Der erste Browsercheck fand axe `label-content-name-mismatch` am Reiter: sichtbarer Text „Updates1“ war nicht Teil von „Updates, 1 verfügbar“. Gelöst mit einem echten Leerzeichen zwischen „Updates“ und dem Badge (Kommentar im Code); der Badge ist dafür nicht mehr in einem Flex-Container, sondern `inline-flex align-middle`.
- `modules.update.available` bleibt, weil `module-updates.tsx` es ohne installierte Version weiter nutzt; auf Karte und Detailseite (gleiche `HintLine`) steht jetzt der neue Text.
- Screenshot 360 px dunkel: `.worktrees/modulseite-versionen-91f9/.cache/browsercheck/20261208T131553Z/screenshots/core/module-update/mobile-dunkel/modul-mit-zustimmung-aktualisieren/01-ubersicht-mit-update.png`.
