# UI-Review Runde 1

## Geprüft
Diff `main...HEAD` im Worktree (Honig-Oberfläche `web/imkerei/src/pages/honey/*`, Lager-Erweiterung `pages/inventory/stock-item-card.tsx`/`stock-movement-dialog.tsx`, Druckseiten `modules/imkerei/internal/ui/honeylabels.go`/`.css` und `honeytrace.go`/`.css`) gegen `spec.md`/`build.md`.

## Befunde
Keine Befunde hoch/mittel.

Beobachtungen ohne Handlungsbedarf:
- React-Seiten verwenden ausschließlich M3-Tokens (`text-title-*`, `bg-surface-container-low`, `text-on-surface-variant` usw.), vorhandene Komponenten (`Field`, `Modal`, `Button`, `Badge`, `ConfirmDialog`, `selectClass`) statt Neubauten; `no-fixed-colors.test.ts` wurde passend für `lib/honey.ts` erweitert (nur Format/Intro in `localStorage`, keine Serverdaten).
- Dialoge nutzen `SHEET` (Vollbild unter 600 px) wie die übrigen Module-Dialoge; Formularfelder mit Labels/Hints/Fehlertexten über `Field`; Offline-Zustände durchgängig mit `aria-describedby`/Grundtext (`offline-reason`-Muster) statt reiner Deaktivierung ohne Erklärung.
- Konfliktkennzeichnung nie nur über Farbe: `LotConflictMark` zeigt Icon + Text (Badge), die Druckseite `honeytrace.go` markiert Konfliktzeilen zusätzlich über eine eigene Text-Spalte „Konflikt“ (ja/nein), nicht nur über `.conflict`-Fettung.
- Die serverseitig gerenderten Druckseiten (`honeylabels.go/css`, `honeytrace.go/css`) folgen bewusst dem bestehenden Muster von `medicinerecord.go` (eigenständiges `html/template`, `color-scheme: light dark`, Systemfarben `Canvas`/`CanvasText`/`GrayText`, `@media print` erzwingt helles Theme) – das ist für reine Druck-/Rohseiten außerhalb der React-App konsistent mit dem bisherigen Vorbild und keine M3-Regression; CSP ist `style-src 'sha256-…'` ohne externe Schriften/CDNs.
- Rückverfolgungstabelle ist bei 360 px über `.scroll` (horizontal scrollbar, mit `tabindex="0"` und sichtbarem Fokusring `outline: 2px solid Highlight`) statt Seitenrolle gelöst; Etikettenformular im Dialog bleibt einspaltig/Grid mit 2 Spalten für kurze Zahlenfelder (Anzahl/Leerfelder), passt bei 360 px.
- Texte durchgehend über i18n-Schlüssel (`honey.*`, `inventory.*`), de/en laut Build-Bericht vollständig; Mengen/Daten über `formatNumber`/`formatDate` (sprachabhängig, keine harten Formate).
- Hinweis „Etiketten-Inhalt ist Vorlage nach ungeprüften Annahmen R1–R3“ ist sowohl im Dialog als auch auf der Druckseite (nur am Bildschirm, `@media print` ausgeblendet) vorhanden, wie gefordert.
- Offene manuelle Prüfung aus `build.md` (physischer Andruck 70×37 in Chrome) ist kein UI-Review-Befund, sondern eine im Job selbst vermerkte offene Handprüfung.

## Nicht vertieft geprüft
Tatsächliches Rendering im Browser/axe (lag außerhalb dieser Code-Review); laut Build-Bericht lief `./scripts/browsercheck` grün (92/92), nur Hinweise „axe ungeprüft“ bei Dialogen, keine harten Befunde.

Urteil: OK
