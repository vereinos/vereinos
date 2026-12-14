# UI-Review Runde 2

## Befunde

Keine.

Positiv geprüft:
- **Befund ui 1 (Runde 1, mittel) behoben:** `wrapButtonClass` (`web/app/src/components/wrap-button.ts`, `max-w-full py-2 text-center whitespace-normal`) sitzt jetzt an allen vier Knöpfen im Assistenten (`module-update-dialog.tsx:123,132,140,150` → neue Zeilen mit `className={wrapButtonClass}`), nicht nur am Karten-Knopf. Belegt durch:
  - Unit-Test `web/app/src/pages/admin-modules-update.test.tsx` („lets every button of the dialog wrap its label on a narrow screen“): prüft für den normalen Fall (Später/Jetzt nicht/Jetzt aktualisieren) und den unmöglichen Fall (Jetzt nicht/Schließen), dass jeder Knopf `whitespace-normal` in seiner Klasse trägt.
  - e2e `web/e2e/flows/core/module-update.spec.ts` (`buttonsWrapAt360`): setzt bei 360 px testweise einen langen Text in jeden Dialogknopf und prüft per `getBoundingClientRect`/`scrollWidth`/`clientWidth`, dass der Knopf innerhalb der Dialogbox bleibt und der Text nicht überläuft – einmal mit 3 Knöpfen (Imkerei, normaler Fall), einmal mit 2 (Kasse, unmöglicher Fall). Build.md dokumentiert die Gegenprobe (ohne `wrapButtonClass` scheitert die Prüfung in allen vier Varianten), was die Aussagekraft des Tests stützt.
  - Browsercheck `core/module-update` (Bericht `.cache/browsercheck/20261112T080332Z`): 4/4 grün, keine neuen Befunde; Screenshot `mobile-hell/02-update-nicht-moglich.png` zeigt „Jetzt nicht“ und „Schließen“ nebeneinander sauber im 360-px-Dialog, Fehlerbereich über Material-3-Tokens (`bg-error-container`/`text-on-error-container` sichtbar als Rot mit dunklem Text, guter Kontrast).

- **Neuer „Jetzt nicht“-Knopf beim nicht möglichen Update, Fokus aufs Menü ⋮:** Im Diff (`module-update-dialog.tsx:30-42`) erscheint „Jetzt nicht“ jetzt unabhängig von `unsupported.length`, legt die Version per `onNotNow`/`dismissUpdate` wie im normalen Fall beiseite. In `admin-modules.tsx:552-556` ruft `returnFocus` bei gesetzter `putAsideID` gezielt `[data-menu]` innerhalb der passenden `article[data-module=...]` auf – das ist exakt der ⋮-Menü-Auslöser (`data-menu` in `module-dialogs.tsx:511`), nicht ein beliebiges Element. Belegt durch:
  - Unit-Test „"Not now" also puts aside an update that is not possible“: Hinweis verschwindet von der Karte, `localStorage`-Eintrag gesetzt, `document.activeElement` ist exakt `card().querySelector('[data-menu]')`, kein POST ausgelöst.
  - e2e-Ergänzung in `module-aktionen`-Abschnitt von `module-update.spec.ts`: nach Klick auf „Jetzt nicht“ im unmöglichen Fall verschwindet der Update-Knopf auf der Kasse-Karte, und das Menü ⋮ (`t('modules.menu', ...)`) ist fokussiert.
  - Hilfe-Text (`docs/hilfe/{de,en}/module.md`) wurde entsprechend auf „Jetzt nicht und Schließen“ angepasst, Browsercheck-Screenshot zeigt den Knopf korrekt angezeigt und beschriftet.

- Bestehende Befunde aus Runde 1: niedrig/Hilfelink-Zielfläche und axe-„ungeprüft“ laut Build-Auftrag bewusst nicht in dieser Runde behoben (Review-Punkte-Abschnitt bestätigt das); keine neuen Hinweise im Browsercheck-Bericht dieser Runde über die bereits bekannten hinaus.
- Keine weiteren UI-relevanten Änderungen in diesem Diff (Go-/Schema-Änderungen zu doppelten `permissions` betreffen keine Oberfläche; JSDoc-Umbruch in `admin-modules.tsx:770-774` ist rein kosmetisch im Kommentar).

Urteil: OK
