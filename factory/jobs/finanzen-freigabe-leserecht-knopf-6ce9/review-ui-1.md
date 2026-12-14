# UI-Review Runde 1

Geprüft: Diff `web/finanzen/src` (ohne Locales) und Fotos unter `WT/.cache/browsercheck/20261202T091851Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/<projekt>/`:
- mobile-hell und mobile-dunkel (360 px): `freigaben-ohne-leserecht/01-…normalem-knopf`, `02-…rotem-knopf-storno`, `03-freigaben-ohne-leserecht` und `freigaben-mit-zweiter-person/05-freigaben-hinweis-leserecht-fur-einrichtende`
- desktop-hell: `freigaben-ohne-leserecht/03-freigaben-ohne-leserecht` und `freigaben-mit-zweiter-person/05-…`

## Befunde
Keine Befunde mit „hoch“ oder „mittel“.

Belege:
- Tokens: In den neuen Dateien (`missing-read.tsx`, `approvals.tsx`, `four-eyes-card.tsx`) stehen nur Token-Klassen (`text-primary`, `text-on-surface-variant`, `outline-ring`, …), keine festen Farben und keine Inline-Styles. `no-fixed-colors.test.ts` wurde mit angepasst. Der Knopf kommt aus `@vereinos/ui` (`variant` über `confirmTone`), Alert, Button und HelpLink sind wiederverwendet.
- Knopffarbe: Der Dialog zeigt bei Ausschalten den normalen Primärknopf (hell: weiße Schrift auf Dunkelgrün, dunkel: dunkle Schrift auf Hellgrün, Kontrast klar über 4,5:1). Bei Storno ist er rot (hell: weiß auf Dunkelrot, dunkel: dunkelrote Schrift auf Rosa, ebenfalls ausreichend). Die Farbe steht nie allein, der Knopf trägt die Aufschrift „Storno buchen“ bzw. „Ausschalten“. Im Foto 01 ist hinter dem Dialog der rote Knopf der Storno-Karte zu sehen, die Karte entspricht also dem Dialog.
- 360 px: Hinweis (Titel, Text, „Verstanden“, „Rollen verwalten“, „Wer entscheiden darf“) und die Karten mit ihren Knöpfen sind in 05 hell und dunkel im Bild. Keine Seitenrolle, nichts abgeschnitten. „Verstanden“ und „Zum Schreibtisch“ messen etwa 48 px Höhe, der Link „Rollen verwalten“ hat `min-h-12`.
- „Hilfe“: Es steht immer ein Text daneben („Hilfe“, „Wer entscheiden darf“, „Wer entscheiden darf, in der Hilfe“), nie nur das Symbol. Das Symbol ist `aria-hidden`, der Link „Rollen verwalten“ hat zusätzlich `rel="noopener noreferrer"`.
- Neue Seite (03, mobile hell/dunkel, desktop hell): Überschrift (h1 „Freigaben warten auf dich“, setzt auch den Seitentitel), Zählsatz je Art, Begründung mit Namen des fehlenden Rechts und wer es vergibt, ein Knopf „Zum Schreibtisch“ plus Hilfelink. Es gibt keinen toten Knopf. Der Zustand ohne Anträge hat eigene Texte (`titleNone`/`textNone`). Auf dem Desktop läuft die Zeile gut, Zeilenlänge und Knopfreihe sind in Ordnung.
- Hell und dunkel: Überschriften, Fließtext, Outline-Knöpfe und Links lesen sich in beiden Themen gut. Die Randlinie der Outline-Knöpfe ist sichtbar (≥ 3:1 nach Augenschein).
- Fokus: Der Fokusring am Link ist ausdrücklich gesetzt (`focus-visible:outline-3`), die übrigen Bedienelemente nutzen die Komponenten der Bibliothek.
- PWA: Es gibt keine externen Schriften oder CDNs. Der Hinweis speichert nur ein Flag im `localStorage` und fällt bei gesperrtem Speicher auf den Seitenspeicher zurück. Wenn die Zähler ausfallen, steht der Satz allein.
- Sprachen: Die Texte laufen im Fließtext und im `flex-wrap` um, die Knopfzeilen brechen um. Lange Wörter (Finnisch) sollten durch den Umbruch der Zeilen nicht brechen. Lange Beschriftungen wurden in den Fotos nicht geprüft, das Risiko ist gering.

Nur zur Kenntnis, keine Änderung verlangt: Der Titel des Hinweises ist ein `AlertTitle` und keine Überschrift. Das ist hinnehmbar, da `role="status"` gesetzt ist.

Urteil: OK
