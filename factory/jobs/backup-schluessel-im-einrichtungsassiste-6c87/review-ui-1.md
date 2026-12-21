# UI-Review Runde 1
## Befunde
1. [niedrig] web/app/src/components/copy-status.tsx:8 – `role="status"` und `aria-live="polite"` doppeln sich, einige Screenreader lesen dann doppelt vor → nur `role="status"` behalten.
2. [niedrig] web/app/src/components/wizard-backup.tsx:84 – Der Zustand „loading“ zeigt den Text „Du legst ihn hier einmal an“ ohne Knopf, bis der Bericht da ist. Das ist kurz und ohne Layoutsprung, aber nicht angesagt → optional `aria-busy` auf der Karte.
3. [niedrig] web/app/src/components/backup-setup-dialog.tsx:280 – Der Knopf „Kopieren“ hat kein `type="button"`. Im Schritt `key` steht er in keinem Formular, daher ohne Wirkung → zur Sicherheit `type="button"` setzen.

Geprüft, ohne Befund:
- Material 3: Nur Token-Klassen (`bg-surface-container-low`, `rounded-large`, `text-title-medium`, `text-primary`, `text-on-surface-variant`), keine festen Farben, keine Inline-Styles. Button, Dialog, HelpLink und `wrapButtonClass` sind wiederverwendet. Die Kopier-Hilfe ist aus `domain-setup` ausgelagert, nichts doppelt gebaut.
- 360 px: Die Knopfreihe nutzt `flex-wrap`. `wrapButtonClass` lässt lange Beschriftungen (de/fi) umbrechen. Der Schlüssel steht in `break-all`, daher keine horizontale Rolle. Am Handy ersetzt `desktop.line` den Knopf, dieselbe Ausnahme wie auf der Backup-Seite.
- Hell/Dunkel: Nur Tokenpaare (`on-error-container` auf `error-container`, `text-primary` für das Symbol). Das Häkchen im Zustand „eingerichtet“ hat zusätzlich Text, die Information hängt nicht an der Farbe. Der Browsercheck war nach Build-Bericht grün, axe-color-contrast bleibt wie üblich ungeprüft.
- Barrierefreiheit: Die Karte ist `section` mit `aria-labelledby`. Die Live-Region steht immer im DOM, so wird auch die erste Meldung vorgelesen. Der Wechsel über `key={n}` liest dieselbe Meldung erneut vor. Der Fehlerfall hat eigenen Text. Symbole sind `aria-hidden`. Dialoge stehen außerhalb des Formulars, daher kein Submit-Durchschlag.
- PWA/Offline: Keine externen Ressourcen. Fehler beim Lesen oder Kopieren fallen auf Text mit Verweis zurück.
- Sprachen: Texte stehen in de und en, keine festen Breiten, kein Abschneiden.

Urteil: OK
