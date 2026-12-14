# UI-Review Runde 1

## Befunde
Keine Befunde mit Einstufung „hoch“ oder „mittel“.

1. [niedrig] web/chat/src/components/add-members.tsx:81 – Erfolgsmeldung nach dem Hinzufügen läuft nur über eine `sr-only`-Liveregion (`role="status"`), sichtbar bestätigt nichts im Layout → optional zusätzlich einen kurzen sichtbaren Hinweis einblenden, falls Nutzende ohne Screenreader den Erfolg noch deutlicher sehen sollen (nicht zwingend, Spec verlangt nur die Liveregion).
2. [niedrig] web/chat/src/components/confirm-dialog.tsx:70 – `backdrop:bg-scrim/32` und `bg-surface-container-high` sind M3-Tokens, aber der Hinweis im Build-Log zu Safari-Fokusverhalten bei Mausklick (Opener wird nicht fokussiert) sollte im Ablauf `chat/gruppe` (Tastaturpfad) im Blick bleiben, falls später automatisierte Maus-Abläufe hinzukommen.

## Prüfung
- **Material 3:** Alle neuen Komponenten (`new-group.tsx`, `group-info.tsx`, `add-members.tsx`, `confirm-dialog.tsx`, `people.tsx`) verwenden ausschließlich Tokens (`text-error`, `text-on-surface-variant`, `border-outline-variant`, `bg-surface-container-high`, `rounded-extra-large`, `variant="destructive"` usw.) und bestehende `Button`/`Input`/`Textarea`/`Label`-Komponenten aus `web/ui`. Keine Inline-Styles oder feste Hex-/RGB-Werte gefunden; `no-fixed-colors.test.ts` lief laut Build-Bericht grün.
- **Responsiv:** `min-w-0`/`truncate`/`break-words` konsequent an Listen, Chips, Dialogtexten und der Hauptspalte (`app.tsx`) gesetzt; der im ersten Lauf gefundene Seitenroller bei 363 px wurde mit `min-w-0` an der Listenspalte behoben – Browserbericht bestätigt 0 Überlauf-Befunde bei 360 px. Bedienelemente sind über `min-h-12`/`size-icon` auf ≥ 48 px ausgelegt; das als Hinweis vermerkte 20-px-Kästchen liegt innerhalb eines 48-px-`label`-Ziels, analog zu den bestehenden Radios auf `/neu/rolle` – konsistent mit vorhandenem Muster, kein neuer Mangel.
- **Hell/Dunkel:** Browserprüfung zeigt 20/20 grün über alle vier Kombinationen (Desktop/Mobil × hell/dunkel) inkl. `chat/gruppe`; keine eigene feste Farbe, die Kontrastprobleme verursachen könnte.
- **Barrierefreiheit:** Fokus nach Seitenwechsel auf der Überschrift (`tabIndex=-1` + `.focus()`), Fehler mit `role="alert"`, Erfolge/Bestätigungen mit `role="status"`, Bestätigungsdialog mit nativem `<dialog>`, Fokus auf „Abbrechen“, Escape schließt, Fokus zurück auf Auslöser oder `fallback`. Symbole in der Liste mit `role="img"` und sprechendem `aria-label` statt Farbe allein. axe-Befunde: keine neuen (laut Bericht nur 7 „ungeprüft“, keine Fehler).
- **PWA/CDN:** Keine externen Schriften/CDNs hinzugefügt; `ConfirmDialog` bewusst ohne Dialog-Bibliothek gebaut, um keine `<style>`-Elemente einzuführen, die die CSP blockieren würde (Kommentar im Code). CSP im Bericht unverändert restriktiv (`self` + lokaler Dev-Port).
- **Sprachen:** Lange Namen/Beschreibungen über `truncate`/`break-words` abgefangen; `i18ncheck` laut Build-Bericht grün, neue Schlüssel in `de.json` und `en.json` vorhanden.

Urteil: OK
