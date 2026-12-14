# UI-Review Runde 1
## Befunde
1. [niedrig] web/spenden/src/pages/setup.tsx:~190 – Der Hinweis „Aus der Vereinsverwaltung übernommen“ erscheint erst, wenn die Kern-Antwort da ist, und verschwindet beim ersten Tastendruck im Namensfeld. Die Felder darunter springen dabei um ca. 2–4 Zeilen (bei 360 px), auch unter dem Cursor. → Akzeptabel, weil die Antwort schnell kommt und einmalig ist. Optional: Hinweis nur beim Übernehmen zeigen und danach stehen lassen, bis der Schritt verlassen wird.
2. [niedrig] web/spenden/src/pages/settings.tsx:~211 – Der Abweichungs-Hinweis kommt ebenfalls verspätet (Layoutsprung, wenn die Antwort nach dem ersten Rendern eintrifft). `useCoreClub` hat staleTime 60 s, daher meist sofort aus dem Cache. → Kein Eingriff nötig.
3. [niedrig] web/spenden/src/components/field.tsx:36 – Der Hinweis hängt per `aria-describedby` am Feld, wird aber nicht angekündigt, wenn er nachträglich erscheint, sondern erst beim nächsten Fokus. Für ein Vorschlagsfeld vertretbar. → Optional `role="status"`, nur wenn gewünscht; nicht nötig.

## Geprüft ohne Befund
- Material 3: Der Hinweis nutzt die vorhandene Komponente `Field` (Hilfstext `text-body-small text-on-surface-variant`, Tokens). Keine festen Farben, keine Inline-Styles im Diff. Fehler (`text-error`, `aria-invalid`) bleiben getrennt, der Hinweis ist kein Fehler.
- `aria-describedby`: hintId und errorId werden korrekt kombiniert; die `id`s kommen aus `useId`.
- Fokus: Das Eingabefeld wird bei Vorbelegung oder Hinweis nicht neu gemountet (cloneElement, gleiche Position). Der Fokus bleibt im Feld. Ein getippter Name wird nie überschrieben (Prüfung im Updater).
- Umbruch bei 360 px: Screenshot mobile-hell zur Abweichung zeigt den Hinweis umbrochen, ohne horizontales Scrollen, lesbar (Zeilen im Hilfstext-Stil, Kontrast ausreichend). Dunkel-Screenshot 04 zeigt nur eine andere Scrollposition (Einstellungen unten), der Hinweis selbst wurde dort nicht gesehen. Das Hilfstext-Token `on-surface-variant` ist in beiden Themen das Standard-Token mit AA-Kontrast.
- Lange Texte (Finnisch, Deutsch): Hilfstext ist ein Fließtext-Absatz mit `min-w-0`, bricht um. Der Vereinsname im Text (`„{{name}}“`) kann lang sein, `break-words` ist am Absatz nicht gesetzt; sehr lange Wörter ohne Leerzeichen könnten überlaufen (praktisch unwahrscheinlich, niedrig).
- PWA/Offline: Ein Fehler der Kern-Abfrage zählt als „kein Name“, kein Retry, keine Fehleranzeige. Passt.
- i18n: Texte in de und en vorhanden.

Urteil: OK
