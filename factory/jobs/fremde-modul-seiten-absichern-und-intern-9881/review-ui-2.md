# UI-Review Runde 2

Geprüft (statisch am Diff von 5a4324122, ohne eigene Sichtprüfung im Browser und ohne eigenen Testlauf): `module-browser-origins.tsx`, Install-Assistent, Update-Dialog, Modul-Details, Texte de/en.

Runde 1: alle drei Befunde sind behoben (Text `originsAdded`, `translate="no"` mit `font-mono`, Netzzugang und Adressen im Assistenten vor der Zustimmung).

Ohne Befund: nur Design-Tokens und Klassen ohne feste Farben oder Inline-Styles, damit Hell/Dunkel wie im Bestand; keine neuen Bedienelemente; lange Adressen brechen um (`wrap-anywhere` in `OriginList`, in den Details vom `dd` geerbt); das Globus-Symbol ist `aria-hidden`, die Aussage steht als Text da; keine externen Schriften oder CDNs; die neuen Schlüssel stehen in de und en, die übrigen Sprachen haben keine `modules.*`-Einträge und fallen auf Englisch zurück.

## Befunde
1. [niedrig] web/app/src/components/module-browser-origins.tsx:14 – Die sichtbare Überschrift ist nicht mit der Liste verknüpft; im Update-Dialog stehen neue und wegfallende Adressen als zwei gleichartige, unbenannte Listen untereinander → `useId()` am `<p>` und `aria-labelledby` am `<ul>`.

Urteil: OK
