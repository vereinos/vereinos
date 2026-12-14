# UI-Review Runde 2

Geprüft: Diff `6d0e101..7a2ed3e` (Commit 7a2ed3e) gegenüber Runde 1 (Urteil OK). `./scripts/check`-relevante Teile nachvollzogen: `pnpm -C web test -- --run` (159 + 16 Tests, grün), `pnpm -C web -r typecheck` (grün). Kein Browserlauf nötig, da nur Texte, eine Farbklasse und ein nicht sichtbarer Event-Listener geändert wurden; Worktree danach wieder ohne `node_modules`/`.cache`.

## Befunde

Keine. Im Einzelnen geprüft:

- **403-Hinweis (Kontrast hell/dunkel):** `pages/members.tsx` und `pages/member-edit.tsx` nutzen jetzt `bg-surface-container-high text-on-surface` statt `bg-error-container text-on-error-container`. Beide Rollen kommen aus `web/ui/src/theme.ts` (`SchemeTonalSpot` aus `@material/material-color-utilities`), das Paar ist bereits an anderer Stelle im Produkt im Einsatz (`components/settings-menu.tsx:95`), also wiederverwendetes M3-Tonpaar und kein Einzelfall. `on-surface`/`surface-container-high` sind im M3-Farbsystem so konstruiert, dass der Tonabstand in beiden Modi weit über 4,5:1 liegt (on-surface ~Ton 10/90 gegen surface-container-high ~Ton 92/17), die konkreten Hex-Werte hängen zwar von der zur Laufzeit gesetzten Vereinsfarbe ab (`applyTheme()`), das gilt aber systematisch für jede Saatfarbe dieses Farbsystems. `role="alert"` bleibt erhalten, der Zustand wird also weiterhin angesagt, nicht nur über Farbe vermittelt. Kein fester Farbwert, keine Inline-Styles.
- **Textlängen de/en bei 360 px:** Der geänderte `invalid_chars`-Text (de/en, deutlich länger als vorher) und der neue `notice.leftUntil`-Text landen beide in `<p>`-Elementen ohne feste Breite, `white-space:nowrap` oder `truncate` (`member-form.tsx` Fehlertext mit `empty:sr-only`, `member-edit.tsx:105` Status-`<p>` in einem `flex flex-col`-Container mit `max-w-2xl`). Sie brechen normal um, es gibt keinen neuen Container mit fixer Breite oder Spalten-Layout, das bei 360 px überlaufen könnte. Das 403-`<p>` selbst ist unverändert in Größe/Padding (`rounded-large p-4`), nur die Farbklassen wurden getauscht, daher bleibt die Zeilenhöhe/Treffergröße wie in Runde 1 geprüft.
- **Weitere Änderungen ohne UI-Fläche:** `pageshow`-Listener in `app-shell.tsx`, `lib/reload.ts`, der `signal?.aborted`-Check in `lib/members.ts` und der reine Kommentar in `member-form.tsx` sind nicht sichtbar bzw. ändern kein Markup/CSS.
- **Keine Regression:** Die bisher geprüften Punkte aus Runde 1 (Fokus auf `h1`, Live-Regionen, 48 px, kein horizontaler Scroll, Fokusringe) sind von dieser Runde nicht betroffen; die einzige strukturelle Änderung an den Fehlerzuständen ist der Farbtausch, der Kontrast eher verbessert als verschlechtert (vorher `error-container`, ebenfalls kontrastsicher, jetzt neutral passend zum nicht-fehlerhaften Charakter einer 403).

Urteil: OK
