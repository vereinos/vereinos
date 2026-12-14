# UI-Review Runde 1
Geprüft: ReturnDialog, collection.tsx, collection-new.tsx, Locales (Stichprobe), Diff gegen spec.md/build.md. Browsercheck laut build.md 40/40 grün.

## Befunde
1. [niedrig] web/beitraege/src/components/return-dialog.tsx:193 – Der Grund für den gesperrten „Buchen“-Knopf erscheint erst über den Knöpfen, weit unter dem Auslöser (Häkchen/Zahler). Auf 360 px liegt er evtl. außerhalb des Sichtfelds → optional direkt am Auslöser zeigen oder `aria-live="polite"` ergänzen.
2. [niedrig] return-dialog.tsx:145 – MD01/AC04-Warnung hat Symbol, Text und `role="note"`, aber `bg-error-container`/`on-error-container` sind Token-konform; Kontrast hängt am Theme, vom Browsercheck abgedeckt. Kein Handlungsbedarf, nur Hinweis.
3. [niedrig] return-dialog.tsx:140 – Option-Text „Code – Text (Folge)“ ist in Finnisch/Griechisch lang; native `<select>` bricht um, kein Layoutproblem. Nur beobachten.
4. [niedrig] collection-new.tsx (Vorabankündigung) – Warnung nutzt `border-outline` und neutrales Symbol: nicht nur Farbe, gut. Der `sr-only`-Präfix verdoppelt für Screenreader ggf. den Titel; unkritisch.

Positiv: nur Tokens, keine Inline-Styles oder festen Farben; Knöpfe `w-full` am Handy, Häkchen/Radios `min-h-12`; Fokus auf erstem Feld (`data-autofocus`); `aria-label` enthält den sichtbaren Text (Label-in-Name); Offline-Grund sichtbar und per `aria-describedby`; `fieldset`/`legend` für Radiogruppe und Wiedereinzug; Platzhalter-Vorschau erhält Fokus; keine externen Ressourcen.

Urteil: OK
