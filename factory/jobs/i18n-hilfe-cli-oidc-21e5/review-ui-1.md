# UI-Review Runde 1

## Geprüfter Umfang
`git -C WT diff main...HEAD -- web/` betrifft: `web/app/src/lib/help.ts`, `web/app/src/pages/help.tsx` (+ Test), `web/e2e/flows/chat/sprache.spec.ts` (neu), `web/e2e/src/i18n.ts` (+ Test), `web/e2e/package.json`. Relevante Oberfläche: Hilfe-Seite (`help.tsx`). Der E2E-Ablauf `sprache.spec.ts` und `i18n.ts` (Testwerkzeug) sind kein Produktionscode mit eigener Oberfläche, werden aber auf Konsistenz mit der UI-Erwartung mitgeprüft.

## Befunde

Keine Befunde mit hoch oder mittel. Im Einzelnen geprüft:

- **`lang`-Attribut / Screenreader-Aussprache:** `help.tsx` fragt jetzt mit `i18n.language` (statt `sourceLanguage(...)`) an, übernimmt aber weiterhin `load.page.lang` – also die vom Kern tatsächlich gelieferte Sprache – für das `lang`-Attribut des `<article>` (Zeile `help.tsx:139`). Bei Rückfall auf `en`/`de` liest ein Screenreader die Seite also korrekt in der ausgelieferten Sprache vor, nicht in der angefragten. Der Vitest-Fall (`help.test.tsx`, neuer Test „asks in the interface language …“) deckt genau das ab (Anfrage `fr`, Artikel bekommt `lang="en"`). Passt zur Spec (AK 4).
- **Ladezustand beim Sprachwechsel:** Der `useEffect` in `help.tsx` setzt bei jeder Änderung von `lang` (über `i18n.language`) sofort `setLoad({state:'loading'})`, bevor die neue Anfrage läuft (Zeile 57–59). Die Ladeanzeige nutzt `role="status"` (implizit `aria-live=polite`) und ist i18n-isiert (`t('help.loading')`). Der Fokus bleibt during eines Sprachwechsels bewusst auf dem Sprachknopf (Kommentar Zeile 89 „After a language change the focus stays on the language button“) – nachvollziehbar und zugänglich.
- **Keine festen Farben:** Die geänderten Zeilen in `help.ts`/`help.tsx` betreffen nur Typen/Logik (kein Markup/CSS-Diff). Die unveränderten Klassen in `help.tsx` (z. B. `text-primary`, `bg-surface-container-low`, `outline-ring`) nutzen weiterhin Design-Tokens aus `web/ui`, keine Inline-Styles oder Hex-Werte im Diff.
- **i18n:** Alle neuen/entfernten Strings bleiben über `t(...)` bzw. vorhandene Sprachdateien geführt; keine neuen hartkodierten UI-Texte im Diff. Die Buttonbeschriftung je Sprache (`t(\`language.${l}\`, { lng: l })`) ist unverändert und zeigt den Sprachnamen in der jeweiligen Sprache selbst – guter Kontrast zur reinen Farbcodierung (keine Information nur über Farbe).
- **`web/e2e/src/i18n.ts`:** Erweiterung um Sprachparameter mit Code-Validierung per Regex (`^[a-z]{2,3}(-[A-Za-z]+)?$`) verhindert Pfad-Traversal bei Testdateien; sauber, kein Einfluss auf Produktions-UI.
- **`sprache.spec.ts`:** Prüft `<html lang="…">`, Leiste und Chat-Überschriften in beiden Sprachen über echte Rollen/Namen (`getByRole`), nicht über Text-Matching allein – das deckt A11y-Rollen/Labels ab. Kein eigenes neues Markup, daher keine Material-3- oder Responsive-Fragen hier.

Zu PWA/Offline, Responsive (360 px) und Hell/Dunkel: Im Diff gibt es keine neuen Komponenten oder Layout-Änderungen, nur Datenfluss (welche Sprache angefragt wird und welche geliefert wird) und ein Testablauf. Keine Auswirkung erkennbar.

Urteil: OK
