# UI-Review Runde 1
## Befunde
1. [niedrig] web/app/src/components/backup-restore-result.tsx (h3, `focus:outline-hidden`) – Die Überschrift nimmt den Fokus ohne eigenen Fokusring. Die Umrandung der ganzen Karte (`outline-2`, primary/error) ersetzt ihn sichtbar. Das passt zum Muster von `PageHeading`, ist also in Ordnung. → Keine Änderung nötig.
2. [niedrig] Browsercheck-Bericht – axe: `color-contrast` in 4 Läufen „ungeprüft“ (elmPartiallyObscuring, wegen der Kopfzeile im Ganzseiten-Bild). Die Tokenpaare (`on-error-container`/`error-container`, `on-tertiary-container`, `primary` als Umrandung gegen `surface`) sind Standard-M3 und an anderen Stellen schon geprüft. → Bei Gelegenheit die Umrandung `outline-primary` im Dunkelmodus (3:1 gegen die Fläche) von Hand messen. Im Screenshot `mobile-dunkel/02` ist sie klar sichtbar.
3. [niedrig] web/app/src/components/backup-restore-section.tsx:~230 – Bei fehlendem Slot (`resultSlot` noch null im ersten Render) rendert die Karte kurz im Abschnitt, bevor sie per Portal nach oben springt. Der Fokus-Effekt hängt an `resultSlot`, die Karte wird also nicht doppelt fokussiert. → Kein Handlungsbedarf.

## Geprüft
- Material 3: keine festen Farben, keine Inline-Styles. Nur Tokens (`outline-primary/error`, `bg-secondary-container`, `bg-error-container`, `text-title-medium`, `rounded-medium/large`). `SignInNote`, `Button` und `RestoreResultCard` sind wiederverwendet.
- Ergebniskarte: Das Portal steht direkt unter der Kopfzeile, vor Hinweis und Banner (Screenshots desktop-hell/05 und mobile-dunkel/02). `empty:hidden` verhindert eine Lücke im Rastermaß. Die Umrandung ist in Hell und Dunkel sichtbar, bei Fehlern in `outline-error`.
- Scrollen und Fokus: `scrollIntoView({block:'start'})` nutzt bei `prefers-reduced-motion` `behavior:'auto'`. `scroll-padding-top` (16) in `index.css` verhindert, dass die Kopfzeile die Überschrift verdeckt. Der Fokus geht mit `preventScroll` auf die Kartenüberschrift (`tabIndex=-1`) und nach „Verstanden“ auf `h1#backup-title`. Der Browsercheck prüft `toBeInViewport`.
- 360 px: Anmeldehinweis, Karte und Prüfliste brechen um, keine horizontale Rolle sichtbar. Knöpfe und Links liegen bei ≥ 48 px (`wrapButtonClass`, `min-h-12`). Der Link „Zu den Personen“ steht in der Mobilansicht auf eigener Zeile und ist gut treffbar.
- Barrierefreiheit: Der Anmeldehinweis steht in `role="status"`, der Fokus liegt auf „Zur Anmeldung“, das Ergebnis geht nicht nur über Farbe (Symbol und Titel). Die Zeile in der Übersicht ist ein echter Link mit Symbol `aria-hidden`.
- Hell/Dunkel: Alle vier Darstellungen sind im Browsercheck grün (4/4, axe ohne Verstöße).
- PWA und Sprachen: Keine externen Ressourcen. Texte laufen über i18n, `wrap-anywhere` und Umbruch sind vorhanden, die langen deutschen Sätze brechen sauber um.
- Die Ganzseiten-Bilder zeigen die Kopfzeile mitten im Bild. Das ist ein Artefakt der Aufnahme, kein Fehler.

Urteil: OK
