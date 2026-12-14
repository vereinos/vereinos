## Runde 1
Status: FERTIG
Commits: 84a2a4e2 imkerei: help page for moves, one-click undo, small W1/W4/W5 fixes
Geändert:
- `docs/hilfe/de|en/imkerei-wanderung.md` – neue Hilfeseite mit den acht IDs der Spec, Aufbau/Ton wie `imkerei-varroa.md`, keine personenbezogenen Beispiele.
- `docs/hilfe/hilfe_test.go` – Seite in `want` und `required`.
- `web/app/src/lib/help.ts` – `HELP_PAGES` um `imkerei-varroa` und `imkerei-wanderung`.
- `components/action-form.tsx` – optionale Vorgabe `newType` für neue Aktionen (Standard weiter Fütterung).
- `pages/inspection-form.tsx` – `InspectionCreateState.action?: 'TREATMENT'`; `InspectionCreatePage` liest den State einmal (andere Werte ignoriert) und gibt `startAction` an `InspectionForm`, das den Aktionsdialog beim ersten Anzeigen mit „Behandlung“ öffnet; Abbrechen lässt die leere Durchsicht.
- `components/varroa-count.tsx`, `pages/hive-detail.tsx` (2×), `pages/hive-form.tsx` – Links mit `encodeURIComponent`; „Behandlung eintragen“ mit State `{ action: 'TREATMENT' }`.
- `components/hive-moves.tsx`, `components/hive-actions.tsx` – `MoveUndo`/`ConfirmDialog` entfernt; `useMoveUndo` setzt sofort zurück, Statusmeldung `move.undo.done` im vorhandenen `role="status"` der Aktionen, Fehler als `role="alert"` unter dem Eintrag (mit Ernte-Link), Knopf während des Laufs `aria-busy`/`aria-disabled` (fokussierbar, Doppelklick sendet nichts). Nach Erfolg verschwindet der Knopf mit dem Eintrag, der Fokus geht auf die Überschrift „Aktionen“ (bleibt im Verlauf).
- `pages/hive-detail.tsx` – `HiveDetailState.move`; öffnet „Umsetzen“, wenn online und `canEdit`, Router-State wird danach geleert.
- `pages/hive-form.tsx` – Link „Umsetzen“ (`move.formLink`) unter dem Formular-Hinweis.
- `pages/year-report.tsx` – Je Volk: Karten mit `<dl>` (`md:hidden`) und Tabelle (`hidden md:block`), dieselben Begriffe (`yearReport.apiary`, `yearReport.short.*`).
- `components/queen.tsx` – „Entfernen“ `variant="ghost"` + `text-error hover:bg-error/8`, bleibt letzter Knopf; Kommentar am Farbpunkt.
- `test/fake-server.ts` – `undoSplit` nennt `varroaCounts` und `queens` (ohne die per Ableger umgesetzte Königin, wie `store/split.go`); `route` dekodiert Pfadsegmente wie der Go-Server (nötig für den Test mit ID `a/b c`).
- `locales/de.json`, `en.json` – neu `move.undo.done`, `move.formLink`; weg `move.undo.title`, `move.undo.text` (gezielte Zeilenänderung, keine Umformatierung).
- Tests: `chart-contrast.test.tsx` (neu), `links.test.tsx` (neu), `varroa.test.tsx`, `moves.test.tsx`, `queens.test.tsx`, `split.test.tsx`.
- `web/e2e/flows/imkerei/wanderung.spec.ts` – Rückgängig ohne Dialog mit Statusmeldung, Link aus dem Formular, Karte statt Zeile unter 768 px.
- `modules/imkerei/module.json` 2026.11.19; `packaging/module-images.json` ohne `imkerei` (Chat-Pin unverändert); `modules/imkerei/internal/api/mcptool_test.go` prüft die Manifest-Version fest, daher dort 2026.11.18 → 2026.11.19 (einzige Go-Änderung, nur Test).
- `modules/imkerei/README.md` – Verweise auf die Hilfeseite in „Wanderung“ und „Jahresbilanz“, Rückgängig ohne Rückfrage, Karten am Handy.

Prüfungen:
- ./scripts/check – grün (inkl. typecheck und vitest aller Pakete, ohne `--testTimeout`).
- `go test ./docs/hilfe/` grün.
- ./scripts/browsercheck --flow varroa / wanderung / grundablauf / koenigin – jeweils grün (Exit 0, 4/4 Projekte: 360 px/Desktop, hell/dunkel).
- `git diff main -- web/ui` leer.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Kontrast Achsentexte: `fill-on-surface-variant` erreicht ≥ 4,5:1 gegen `surface` und `background` (Grund des Layouts) für `DEFAULT_SEED` und `#b25e00`, hell und dunkel; deshalb kein Wechsel auf `fill-on-surface`. Der Test liest die Rolle aus der gerenderten Klasse, ein späterer Wechsel bleibt also abgedeckt.
- Breakpoint `md` ist das Tailwind-Standard-`md` (48rem), wie in der Spec verlangt; das Modul nutzt sonst `medium:` (37,5rem). Zwischen 600 und 768 px stehen also noch Karten.
- „Rückgängig“ beschäftigt nutzt `aria-disabled` statt `disabled`, damit der Fokus beim Fehlerfall auf dem Knopf bleibt.
- Die Statusmeldung folgt der Spec wörtlich: „… steht wieder auf <Stand>.“
- Router-State `action` beim Neuladen derselben Seite öffnet den Dialog erneut (der State wird nicht geleert, weil `from` daneben gebraucht wird); `move` wird wie `planNext` geleert.
