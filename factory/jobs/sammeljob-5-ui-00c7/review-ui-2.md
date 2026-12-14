# UI-Review Runde 2

## Befunde

Keine.

## Prüfung der Runde-1-Befunde

- **Ausnahme `opacity: 0` zu weit (mittel, Runde 1):** Behoben. `web/e2e/src/check.ts` fasst die Ausnahme jetzt enger: `hidden = tiny(4) || (style.opacity === '0' && tiny(16))`, also nur noch eine Richtung ≤ 16 px bei `opacity: 0` (das xterm-Feld bleibt mit 8 × 16 px ausgenommen). Der Selbsttest (`core/cmd/vos-testcore/selftest.go`) bekommt einen zweiten Knopf `button.reveal „Mehr“` (32 × 32 px, `opacity: 0` bis Hover/Fokus), der laut `web/e2e/flows/selftest.spec.ts` als target erwartet wird. Im tatsächlichen Lauf (`.worktrees/sammeljob-5-ui-00c7/.cache/bc-selftest-r2/…/report.json`) stehen beide Funde: `button.tiny „Klein“: 32 × 32 px` und `button.reveal „Mehr“: 32 × 32 px`, `selftest.ok: true`. Die Doku (`docs/browserpruefung.md`) beschreibt die 16-px-Grenze und ergänzt einen eigenen Absatz „Hover- und Fokus-Enthüllungen“, der klarstellt, dass größere Boxen weiter gemeldet werden und Abläufe sie im sichtbaren Zustand selbst prüfen müssen.
- **Zielmarke „Ende des Terminals“ (niedrig/ux, Runde 1 als Teilpunkt erwähnt, hier verlangte Prüfung):** `[data-terminal-after]` trägt jetzt sichtbaren i18n-Text (`admin.terminal.endMark`, de: „Ende des Terminals“, en: „End of the terminal“), ist per `sr-only` versteckt und wird bei Fokus mit `focus:not-sr-only` sichtbar; Fokusrahmen über Design-Token `focus:outline-ring` (kein fester Farbwert), `outline-3`/`outline-offset-2` nur über Tailwind-Utilities, keine Inline-Styles. `admin-terminal.test.tsx` prüft Text, `focus:not-sr-only` und `focus:outline-ring` für beide Sprachen. Kein `aria-label` auf dem `div`, nachvollziehbar begründet (axe `aria-prohibited-attr`), der sichtbare Text übernimmt die Benennung.

## Sonstige Prüfpunkte (keine Befunde)

- **Belege:** `.cache/bc-selftest-r2` (Exit 1, erwartete Funde inkl. beider target-Treffer), `.cache/bc-core-r2`, `.cache/bc-imkerei-r2`, `.cache/bc-chat-r2` (alle Exit 0) liegen im Worktree vor und stützen die Angaben aus `build.md`.
- **Code-Hygiene:** `admin-terminal.tsx` nutzt jetzt `cn(skipLinkClass, 'self-start')` statt Template-String; Kommentar in `selftest.go` umbrochen.
- **M3/Tokens:** Keine neuen festen Farbwerte, Fokusrahmen und Textfarbe über bestehende Tokens (`outline-ring`, `text-on-surface-variant`).

Urteil: OK
