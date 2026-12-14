# UI-Review Runde 2
Geprüft: Commit `31d3bb9af` (Dialog, neue Datei `backup-restore-result.tsx`, Abschnitt), statisch. Tests der Seite laufen (30 grün). Browsercheck steht weiter für Etappe c aus.

## Behoben
1. [mittel, behoben] Schrittansage: `RestoreProgress` setzt den Schritt in den `role="status"`-Text („… Schritt n von 5: Name“, `backup-restore-result.tsx:94`). Jeder Schrittwechsel ändert den Text und wird angesagt. Zustände wie „Zurückrollen“, „Neustart“ und „verloren“ haben eigene Texte.
2. [mittel, behoben] Byte-Fortschritt: Der Byte-Text ist `aria-hidden`. Der `<progress>` trägt `aria-valuetext`. Die Live-Region ist `sr-only` und ändert sich nur in 10-%-Schritten (`ANNOUNCE_STEP`, Zeile 29 und 60). Das ist sauber.
3. [niedrig, behoben] Fehlerregion: `role="alert"` mit `empty:sr-only` (`backup-restore-dialog.tsx:400`) ist immer im DOM. Das Busy-`role="status"` (Zeile 407) ist neu.
4. [niedrig, behoben] Escape/„Später“ beim Upload: `later()` zeigt `closeNote` in einem Status (de und en vorhanden) und setzt den Fokus auf „Abbrechen“. Die Notiz wird nach dem Upload zurückgesetzt.
5. [niedrig, behoben] Spur: `border-outline-variant` und `bg-outline-variant` (WebKit und Moz). Die Füllung ist `primary`.
6. [niedrig, behoben] `Intl.ListFormat(i18n.language, …)` (Zeile 803).
7. [niedrig, behoben] Druck: `print:max-h-none print:overflow-visible` am Protokoll.

## Befunde
1. [niedrig] web/app/src/components/backup-restore-result.tsx:25 – `outline-variant` für Spur und Rahmen sichert 3:1 gegen den Dialog nicht in jedem Thema; das ist nur gemessen verlässlich → im Browsercheck (Etappe c, hell und dunkel, axe) messen. Kein Blocker.

Keine neuen Probleme bei festen Farben, Inline-Styles, Zielgrößen oder Umbruch gefunden.

Urteil: OK
