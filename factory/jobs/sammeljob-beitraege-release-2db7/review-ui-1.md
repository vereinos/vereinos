# UI-Review Runde 1

Geprüft: Diff `web/beitraege/src` (Rücklastschrift-Dialog, Locales, Typ, Tests), `web/e2e/flows/beitraege/ruecklastschrift.spec.ts`, Fotos `02-rucklastschrift-gebuhr-mit-mitgliederauswahl.png` (mobile-hell, mobile-dunkel, desktop-hell), Browsercheck `20261204T123339Z` (grün, 60/60).

- Tokens: keine festen Farben, keine Inline-Styles; vorhandene Komponenten und Klassen, nur Code entfernt bzw. umgestellt.
- 360 px: keine horizontale Seitenrolle; der Dialog scrollt in sich, "Buchen" und "Abbrechen" sind am Ende vollständig im Bild und volle Breite. Desktop: beide Knöpfe rechts unten im Bild.
- Touch-Ziele: Radiozeilen und Häkchenzeile `min-h-12`, Knöpfe 48 px, Hilfelink `min-h-12`.
- Hell/Dunkel: in den Fotos gut lesbar; Rand des nicht gewählten Radios im Dunkeln rund 3,7:1 (am Foto gemessen). axe meldet `color-contrast` im Dialog nur als "ungeprüft", die Elemente nutzen die Standard-Tokens.
- Barrierefreiheit: `fieldset`/`legend`, Radios mit Label, Auswahl nicht nur über Farbe, gesperrtes "Buchen" mit sichtbarer Begründung (`aria-describedby`).
- PWA/Sprachen: nichts Externes; die vier gelöschten Schlüssel fehlen in de und en gleichermaßen; lange deutsche Texte brechen um.

## Befunde
1. [niedrig] web/beitraege/src/components/return-dialog.tsx:72 – Hat ein Posten kein Mitglied (laut build.md nur theoretisch), verlangt der Hinweis "Wähle, wer die Gebühr trägt.", ohne dass es eine Auswahl gibt; ohne Gebühr lässt sich weiter buchen, wenn das Feld geleert wird → bei Gelegenheit eigener Hinweistext.
2. [niedrig] web/beitraege/src/components/return-dialog.tsx:179 – Die Radios stehen in Pseudonym-Reihenfolge, für Nutzer also zufällig (im Foto "Mia Quitte" vor "Ida Apfel") → nach angezeigtem Namen sortieren.
3. [niedrig] web/beitraege/src/components/return-dialog.tsx:182 – Der Name im Radio-Label hat kein `min-w-0 break-words`; ein sehr langer Name ohne Trennstelle könnte bei 360 px überstehen (bestand schon vorher) → Klassen ergänzen.
4. [niedrig] web/beitraege/src/components/return-dialog.tsx:149 – Bei 360 px ist der gewählte Grund im Auswahlfeld abgeschnitten ("AM04 – Konto nicht gedeckt…", unverändert von diesem Job); die Wirkung steht darunter als Text → kein Handlungsbedarf in diesem Job.

Urteil: OK
