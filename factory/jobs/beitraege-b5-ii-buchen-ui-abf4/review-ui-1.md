# UI-Review Runde 1
## Befunde
1. [niedrig] web/beitraege/src/pages/collection.tsx:~216 – Bei `restore.locked` nennt der Hinweis (`collection.closeLocked`) den Grund sichtbar, hängt aber nicht per `aria-describedby` an den gesperrten Knöpfen. Screenreader hören den Grund nur beim Durchlesen der Seite. → Dem Hinweis eine id geben und `aria-describedby` an beiden Knöpfen setzen, wenn `locked`.
2. [niedrig] collection.tsx:~216 – Der „Als gebucht vermerken“-Knopf zeigt vor dem Ausführungstag „Ab <Tag> möglich“. Ist zugleich `me` nicht geladen, bleibt er ohne sichtbaren Grund gesperrt, und der Text nennt dann einen Tag, der schon erreicht sein kann. → Nur den Grund zeigen, wenn `today` bekannt ist.
3. [niedrig] collection.tsx RejectDialog – Der „Zurückweisen“-Knopf ist gesperrt, wenn kein Häkchen gesetzt ist oder offline. Der Grund steht nur beim Häkchen bzw. gar nicht (offline). → Wie im ConfirmDialog einen Offline-Hinweis zeigen, falls dort einer vorhanden ist.
4. [niedrig] collection.tsx – Der Hinweis „Gebucht weicht ab“ nutzt nur `text-error` (Farbe) ohne Symbol. Der Text ist aber ausführlich, daher keine Information nur über Farbe. → Kein Handlungsbedarf, ein Icon wäre nur ein Gewinn.

Geprüft ohne Befund:
- Material 3: Nur Token-Klassen (`text-error`, `border-error`, `text-on-error-container`, `accent-primary`), keine festen Farben und keine Inline-Styles. `Modal`, `ConfirmDialog`, `Button` und `HelpLink` werden wiederverwendet.
- Responsiv: Die Knöpfe sind am Handy volle Breite (`w-full sm:w-auto`). Die Bedienelemente haben `min-h-12`, auch das Häkchen mit Label (Zeile ≥ 48 px). Die Spalte „Unterschrieben“ erscheint ab `lg` (1024 px). Die Karten bleiben unverändert.
- Barrierefreiheit: Echtes `<input type="checkbox">` mit Label und Fokus (`data-autofocus`). Der Dialog hat Titel und Beschreibung. Der Grund für die Sperre vor dem Ausführungstag steht sichtbar und per `aria-describedby`. Der Fokus ist an den HelpLinks sichtbar. Der Banner-Link hat einen eigenen Namen.
- PWA/Offline: Die Bestätigung ist offline gesperrt, es gibt keine externen Ressourcen.
- Sprachen: Die Knöpfe und Texte brechen um (`flex-wrap`, `items-start`). Die Länge der Texte ist unkritisch für Deutsch und Finnisch. Alle Texte laufen über i18n (de und en vorhanden).

Urteil: OK
