# UI-Review Runde 1
## Befunde
1. [niedrig] web/app/src/pages/member-new.tsx:107 – Die Hinweisbox mit Knopf nutzt `role="note"`; bei Ladefehler ist das okay, aber der Fehler wird nicht als `role="alert"`/`status` angekündigt, wenn er nach dem Laden erscheint → optional `role="status"` für den Fehlerfall.
2. [niedrig] web/app/src/components/department-dialogs.tsx:~250 – Mit `aria-labelledby` auf dem Radio (innerhalb `<label>`) ist die Lösung korrekt: Name nur der Text, Hinweis als Beschreibung, ganze Zeile bleibt 48-px-Ziel (browsercheck bei 360 px grün). Kein Mangel; Hinweis: Browser lesen Beschreibungen deaktivierter Radios in manchen Screenreadern nur beim Navigieren, der Hinweis bleibt aber sichtbar und damit nicht nur ARIA-abhängig.
3. [niedrig] web/app/src/pages/member-edit.tsx:317 – Hinweisbox mit `role="note"`, `text-body-medium`, `bg-secondary-container`/`text-on-secondary-container` (Token-Paar, AA in beiden Themen), steht oben vor der Liste, Text bricht normal um. Kein Mangel.

Geprüft ohne Mangel: Nur Tokens, keine festen Farben/Inline-Styles; `Button` (min-h-12) wiederverwendet; Knopf in `member-new` ≥ 48 px, `items-start` und Textumbruch tragen lange Übersetzungen (Finnisch/Deutsch); `departmentWay` über `aria-describedby` am Select verknüpft; alle Texte über i18n (de/en); keine externen Ressourcen, keine Offline-Änderung.

Urteil: OK
