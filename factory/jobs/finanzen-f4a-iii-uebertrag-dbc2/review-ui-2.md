# UI-Review Runde 2
Geprüft am Code (`git show fc8be5f1 -- web/`). Der Konflikt ist im Browserlauf nicht erzeugbar.

## Befunde
1. [niedrig] carry-correction.tsx (Entfernen-Knopf, `useEffect` auf `removed`) – Der Fokus geht auf den Knopf „Vormerken“. Ist dieser `disabled` (`wrongDirection`, `missing`), nimmt er keinen Fokus an, und der Fokus fällt auf `body`. Das ist praktisch kaum erreichbar, weil dafür vorher ein Vormerken möglich gewesen sein muss. → Bei deaktiviertem Knopf auf die Kartenüberschrift (`tabIndex={-1}`) ausweichen.
2. [niedrig] carry-correction.tsx (`Row`) – `<dt>` hat kein `break-words`. Sehr lange Beschriftungen (Finnisch) können bei 360 px überlaufen. Sie stehen in `flex-wrap` und sind kurze Sätze, daher nur ein Hinweis. → `min-w-0 break-words` am `dt`.
3. [niedrig] audit.tsx (Fragment in `Items`) – Die Einrückung der eingefügten Zeilen passt nicht zum Format. Das ist nur Kosmetik, ein Prettier-Lauf behebt es.

## Vorherige Befunde
- Befund 1 (Row/nowrap, Zeile „Konto“): behoben. Die Zeile „Konto“ im Dialog ist gestrichen. `Row` hat `amount`, nur Beträge sind `nowrap tabular-nums`. Text bricht mit `break-words min-w-0`. „Nicht gesetzt“ läuft über `amount={false}`.
- Befund 2 (Fokus und Meldung nach Entfernen): behoben. `removed` und `onNote` laufen im selben Event und werden gebündelt. Der Knopf behält über die stabile `key` und `ref` sein Element. Der Effekt setzt den Fokus nach dem Rendern. `<p role="status" class="empty:hidden">` steht schon vor der Meldung im DOM, also wird „Vormerkung entfernt.“ gemeldet. `open()` setzt `removed` zurück, und die Meldung gilt nur für die eine Karte.
- Befund 3 (eindeutige Knöpfe): behoben. Beide Knöpfe haben `aria-describedby` auf die `h3` der Karte, ID aus `useId` plus Index.
- Befund 4 (Fokus auf das erste Fehlerfeld): behoben. `box.current.querySelector('[aria-invalid="true"]')` im `setTimeout`. `Field` setzt `aria-invalid` am Input, und das Häkchen setzt es selbst. Die Reihenfolge Grund, dann Häkchen stimmt mit dem DOM überein. Das Muster ist dasselbe wie in `reverse-dialog` und `restore-banner`.
- Befund 5 (aria-live am Zähler): behoben, das Attribut ist entfernt.
- Befund 6 (offline): `FormDialog` hat die Option `local`, der Standard ist `false`. Alle anderen Dialoge bleiben offline gesperrt. Der Dialog hat `local`, und Vormerken geht offline. Der Abschluss selbst braucht weiter Verbindung. Der Knopf „Vormerken“ ist bis zu den Kategorien deaktiviert (`categories === undefined`). Wenn das Laden fehlschlägt, steht ein `Alert role="status"`.

## Neu geprüft, ohne Befund
- Kennzeichnung unter „Nachbuchungen“ (`lateCarry`): Text, nicht nur Farbe, in de und en. Der Verweis auf „Übertragskorrekturen am 1.1.“ stimmt mit dem Abschnittstitel (`audit.facts.carry`) überein. Der Absatz steht in `<li>`, bricht um und enthält keine festen Farben.
- `NotCorrectable`: Text in `<p>` mit Betrag. Unterschieden wird nach negativem Bestand und Überschreitung der Grenze. Der Hinweis zur Richtung der Kategorie (`categoryDirection`) steht in `text-error` mit Text.
- Hilfeseite `finanzen-uebertragskorrektur` existiert in de und en.
- Tokens: nur Material-3-Klassen, keine festen Farben, keine Inline-Styles. Wiederverwendet: Alert, Button, Field, Input, FormDialog, HelpLink. Der Dialoginhalt ist in einem `flex-col gap-4`-Container.
- i18n: neue Schlüssel in de und en (`removed`, `lateCarry`, und die weiteren Schlüssel im Diff).

Urteil: OK
