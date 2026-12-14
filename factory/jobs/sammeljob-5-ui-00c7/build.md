## Runde 1
Status: FERTIG
Commits: d9ec50b ui: 48 px targets as findings, skip links, dialog error placement
Geändert:
- `web/app/src/components/help-link.tsx` (+ `help-link.test.tsx`): Link `inline-flex min-h-12 items-center gap-1`, Symbol `shrink-0`, Unterstreichung am Text-`span`; `className` (z. B. `text-on-error-container`) gewinnt weiter über `text-primary`.
- `web/app/src/components/skip-link.ts` (neu), `app-shell.tsx`: gemeinsame Klasse der Sprunglinks, fokussiert `inline-flex min-h-12 items-center`. Padding nur mit Fokus (`focus:px-6`, kein `py-3`): Sonst gewinnt es über das `padding: 0` von `sr-only`, und der versteckte Link misst 48 × 24 px (so im ersten `--core`-Lauf als target gemeldet).
- `web/app/src/pages/admin-terminal.tsx`: Sprunglink „Terminal überspringen“ direkt vor `TerminalView`, `onClick` mit `preventDefault`, Fokus auf „Beenden“ oder die Zielmarke `[data-terminal-after]` (`tabIndex=-1`) nach dem Terminal; i18n `admin.terminal.skip` (de/en).
- `web/app/src/components/module-dialogs.tsx`: je Dialog eine Fehlerstelle unter der Knopfzeile (`id`, `tabIndex=-1`, `aria-live="assertive"`, `aria-atomic`); „Entfernen“ hat bei Fehler `aria-describedby`, Fokus bleibt dort; Hinzufügen unverändert in der Logik (Fokus auf den Fehler nur, wenn der Eintrag verschwunden ist).
- `web/app/src/pages/roles.tsx`: Link „Zu den Konten“ `inline-flex min-h-12 items-center` (Fund aus `--core`, 93 × 20 px).
- `web/imkerei/src/components/page.tsx`: Brotkrumen `min-w-12`.
- `web/imkerei/src/components/layout.tsx`: Sprunglink wie im Kern (Padding nur mit Fokus, fokussiert `min-h-12`; war versteckt 32 × 24 px).
- `web/imkerei/src/components/action-list.tsx`: Link „Zur Durchsicht“ in `ActionMeta` `inline-flex min-h-12 items-center` (Fund `imkerei/volk-offline`, 82 × 16 px).
- `web/e2e/src/check.ts`: `target` in `findings`, Label bei Checkbox/Radio, Stretched Link über `offsetParent`, versteckte Bedienelemente ohne Label (≤ 4 px **oder `opacity: 0`**) zählen nicht.
- `web/e2e/src/findings.ts`, `report.ts`, `report.test.ts`: `SELFTEST_KINDS` mit `target`, kein `target` mehr unter „Hinweise“; neuer Test „a control under 48 px is a finding, not a hint“.
- `core/cmd/vos-testcore/selftest.go` (+ Test), `web/e2e/flows/selftest.spec.ts`: Knopf 32 × 32 px; dazu Sprunglink, Stretched Link, Checkbox im Label und Textfeld mit `opacity: 0`, die nicht gemeldet werden dürfen (auch nach Fokus auf den Sprunglink, dann ≥ 48 px).
- `web/e2e/flows/core/terminal.spec.ts`: Tab vom Schalter „Bildschirmleser-Modus“ auf den Sprunglink, ≥ 48 px, Schritt „Sprunglink“, Enter → Fokus auf „Beenden“, nichts an die Shell.
- `docs/browserpruefung.md`: target als Befund, Ausnahmen, Selbsttest mit target, Ablauf `core/terminal`.
- Tests: `app-shell.test.tsx`, `admin-terminal.test.tsx`, `admin-modules(-manage).test.tsx`, `roles.test.tsx`, Imkerei `app-nav.test.tsx`, `components/page.test.tsx`, `components/action-list.test.tsx`.

Prüfungen:
- `./scripts/check` – grün (Exit 0, nichts übersprungen).
- `./scripts/browsercheck --selftest` – Exit 1, genau axe, target, overflow, console, csp und der absichtlich gescheiterte Test („Selbsttest: erkannt axe, console, csp, overflow, target …“); „Selbsttest“ selbst bestanden.
- `./scripts/browsercheck --core` – Exit 0, 64/64 grün, 80 Tests, keine Befunde.
- `./scripts/browsercheck` (Imkerei) – Exit 0, 108 Tests bestanden, keine Befunde.
- `./scripts/browsercheck --module chat` – Exit 0, 24 Tests bestanden, keine Befunde.
- `web/e2e/allow.ts` unverändert leer.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Fortsetzung eines abgebrochenen Builders: Dessen Änderungen geprüft und übernommen; ergänzt wurden das Padding der Sprunglinks (Kern und Imkerei), „Zu den Konten“, „Zur Durchsicht“ und die Regel `opacity: 0`.
- Abweichung/Ergänzung zur Spec (Umfang 7): Das Eingabefeld von xterm (`textarea.xterm-helper-textarea`, `opacity: 0`, 8 × 16 px) wurde als target gemeldet. Statt eines `allow.ts`-Eintrags (bräuchte einen Folgejob im Backlog) zählt die Prüfung unsichtbare Bedienelemente mit `opacity: 0` ohne Label nicht, wie die versteckten Sprunglinks; die Zielfläche ist dort die Terminalfläche. Der Selbsttest sichert die Regel ab. Bitte prüfen, ob die Regel zu weit ist (etwa Knöpfe, die erst bei Hover erscheinen – auf Touch-Geräten ohnehin fragwürdig).
- Die Meta-Zeile unter einer Maßnahme der Imkerei wird durch den 48-px-Link höher; gewollt nach der Fabrik-Regel.
- `admin-transport.tsx` ist unverändert (nur indirekt über HelpLink).
- Später: Desktop-Projekte auf 48 px (oder 24 px nach WCAG 2.5.8) prüfen; Checkboxen nach M3 mit eigener Zielfläche.

## Runde 2
Status: FERTIG
Commits: a2812af ui: narrow the opacity 0 exception, name the terminal end mark
Geändert:
- `web/e2e/src/check.ts`: Ausnahme `opacity: 0` ohne Label nur noch, wenn die Box in einer Richtung höchstens 16 px misst (xterm-Eingabefeld 8 × 16 px bleibt ausgenommen); Doku-Kommentar von `smallTargets` angepasst.
- `core/cmd/vos-testcore/selftest.go` (+ `testcore_test.go`): zweiter Knopf `button.reveal „Mehr“`, 32 × 32 px, `opacity: 0` bis Hover/Fokus – muss als target gemeldet werden; langer Kommentar umbrochen und auf „fünf Arten von Fehlern“ angepasst (auch der Seitentext).
- `web/e2e/flows/selftest.spec.ts`: erwartet als target genau `[TINY, REVEAL]`, vor und nach Fokus auf den Sprunglink.
- `docs/browserpruefung.md`: Ausnahme mit 16-px-Grenze beschrieben; neuer Punkt „Hover- und Fokus-Enthüllungen“ (im sichtbaren Zustand per `vos.check()` prüfen, nicht auf die Ausnahme verlassen); Selbsttest-Absatz um den Hover-Knopf ergänzt.
- `web/app/src/pages/admin-terminal.tsx`: Zielmarke `[data-terminal-after]` hat sichtbaren Text „Ende des Terminals“ / „End of the terminal“ (i18n `admin.terminal.endMark`; `end` ist schon das Objekt der Beendigungsgründe), `sr-only` bis zum Fokus, dann sichtbar mit Fokusrahmen (`focus:outline-3 … focus:outline-ring`); Sprunglink-Klasse jetzt über `cn(skipLinkClass, 'self-start')`.
- `web/app/src/locales/{de,en}.json`, `admin-terminal.test.tsx`: neuer Schlüssel, Test auf Text, `focus:not-sr-only`, Fokusrahmen und beide Sprachen.
- `scripts/browsercheck`: Hilfetext zu `--selftest` nennt jetzt auch target (stand im UX-Review als erledigt, fehlte aber).

Prüfungen:
- `./scripts/check` – grün (Exit 0, nichts übersprungen).
- `./scripts/browsercheck --selftest` – Exit 1, erwartet: genau axe, console, csp, overflow, target (zwei Funde: `button.tiny „Klein“` und `button.reveal „Mehr“`, je 32 × 32 px) und der absichtlich gescheiterte Test; „Selbsttest: erkannt axe, console, csp, overflow, target und der absichtlich gescheiterte Test.“ (`.cache/bc-selftest-r2`).
- `./scripts/browsercheck --core` – Exit 0, 80 Tests bestanden, keine Befunde (`.cache/bc-core-r2`).
- `./scripts/browsercheck` (Imkerei) – Exit 0, 108 Tests bestanden, keine Befunde (`.cache/bc-imkerei-r2`).
- `./scripts/browsercheck --module chat` – Exit 0, 24 Tests bestanden, keine Befunde (`.cache/bc-chat-r2`).
- `web/e2e/allow.ts` unverändert leer.

Review-Punkte:
- ui [mittel] Ausnahme `opacity: 0` zu weit – behoben: engere Variante (nur Box ≤ 16 px in einer Richtung, nicht „oder nicht fokussierbar“); Selbsttest mit fokussierbarem Hover-Knopf, der gemeldet wird; Doku zu Hover/Fokus-Enthüllungen.
- ux [niedrig] Zielmarke ohne Namen/Fokusrahmen – behoben (sichtbarer i18n-Text bei Fokus, Fokusrahmen). Kein `aria-label` auf dem `div`: ARIA verbietet es auf generischen Elementen (axe `aria-prohibited-attr`), der Text benennt die Marke.
- ux [niedrig] Text „Terminal überspringen“ – keine Änderung verlangt.
- code [niedrig] Template-String statt `cn()` – behoben.
- code [niedrig] langer Kommentar in `selftest.go` – behoben.
- code [niedrig] `opacity: 0`-Regel im Blick behalten – mit dem ui-Punkt erledigt.

Hinweise für Reviewer:
- Ein per `opacity: 0` versteckter Knopf mit Box ≤ 16 px in einer Richtung bleibt ausgenommen; das ist in der Doku als Fall für einen Ablauf im sichtbaren Zustand beschrieben.
- Die Zielmarke wird nur fokussiert, wenn keine Sitzung läuft (sonst „Beenden“); im Ablauf `core/terminal` ist dieser Fall nicht angefahren, die Vitest-Prüfung deckt ihn ab.
