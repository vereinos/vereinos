# UI-Review Runde 1

Geprüft: Diff `web/spenden/src` (`setup.tsx`, `de.json`, `en.json`, `setup.test.tsx`) und die Fotos `11-einrichtung-mitgliedsbeitrag-ohne-vereinsdaten.png` (mobile-hell, mobile-dunkel, desktop-hell) aus dem Lauf 20261204T123230Z (Bericht: 48/48 grün).

- Material 3: nur `Alert` (destructive) und `Button` (outline) aus `web/ui`, keine festen Farben, keine Inline-Styles.
- Responsiv: bei 360 px kein Querlauf, Text bricht um, Knopf mindestens 48 px (`min-h-12`); Desktop unauffällig.
- Hell/Dunkel: Text und Knopftext auf `error-container` über 4,5:1 (aus den Fotofarben gerechnet: Knopftext etwa 5,0 hell, 5,5 dunkel).
- Barrierefreiheit: `role="alert"`, Ursache steht im Text (nicht nur Farbe), Knopf per Tastatur erreichbar; nach „Zu den Vereinsdaten“ geht der Fokus durch den Schrittwechsel auf die Überschrift (`setup-wizard.tsx`). Feldfehler in Schritt 1 mit `aria-invalid` und Fokus am benannten Feld.
- PWA/Sprachen: nichts Externes; neue Schlüssel in de und en, die deutschen Texte brechen sauber um.

## Befunde
1. [niedrig] web/spenden/src/pages/setup.tsx:266 – Der Outline-Knopf auf `error-container` liegt beim Hover (hell, `primary/8` darüber) rechnerisch knapp unter 4,5:1 (etwa 4,46), der Rahmen im Dunkeln knapp unter 3:1 (etwa 2,95; der Knopf bleibt durch seinen Text erkennbar). → Bei Gelegenheit den Knopf unter den Alert setzen oder in `web/ui` eine Knopfvariante für `error-container` vorsehen.
2. [niedrig] web/spenden/src/pages/setup.tsx:143 – Nennt die 400 das Feld Postleitzahl, steht der längere Text `setup.club.refused` bei 360 px in der schmalen Spalte (ein Drittel der Breite) und wird sehr hoch (aus dem Raster in `settings.tsx` abgeleitet, kein Foto). → Bei Gelegenheit den Fehlertext kürzen.

Urteil: OK
