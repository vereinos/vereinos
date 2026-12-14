# UI-Review Runde 1
Geprüft: Diff web/, Quelltext yes-no.tsx, donation-dialog.tsx, donation-list.tsx, Screenshots sachspende (mobile hell/dunkel, Schritte 02 und 03), browsercheck 32/32 grün.

## Befunde
1. [niedrig] web/spenden/src/components/yes-no.tsx:~70 – `aria-invalid` auf `<fieldset>` (Rolle group) ist laut ARIA nicht überall zulässig; axe war laut Bericht bei 31 Prüfungen „ungeprüft“, der Fehlerfokus hängt aber an diesem Attribut → Fehlerfokus über `data-invalid` suchen (steht schon da) und `aria-invalid` weglassen; Fehlertext bleibt über aria-describedby gebunden.
2. [niedrig] web/spenden/src/components/donation-list.tsx:~128 und ~160 – `line-clamp-2` kürzt lange Sachbezeichnungen (bis 300 Zeichen) ohne Möglichkeit, den Rest zu lesen → `title` oder die volle Bezeichnung im Detail/Aria-Label ergänzen; der Umbruch selbst (`break-words`, `min-w-0`) ist richtig.
3. [niedrig] Erfassungsdialog (Screenshots 02/03) – Der Dialog scrollt intern, Kopf und Knöpfe sind in den Screenshots nicht sichtbar; die Erreichbarkeit von „Speichern/Abbrechen“ bei 360 px ist damit nur über die grünen Zielgrößen-/Überlauftests belegt → bei Gelegenheit prüfen, ob die Knopfleiste im FormDialog fest (sticky) steht.

## Beobachtet, in Ordnung
- Nur Token-Klassen (bg-tertiary-container, text-on-tertiary-container, text-error, text-on-surface-variant, rounded-medium), keine festen Farben, keine Inline-Styles; Badge-Variante `tertiary` und Komponenten (Field, Input, Select, Badge, Button, HelpLink) wiederverwendet.
- yes-no.tsx: fieldset/legend, Radiogruppe mit eigenem Namen, nichts vorgewählt, Labels min-h-12 (48 px), Hinweis/Notiz/Fehler per aria-describedby; Fehler tragen Text, Hinweis ist ein Kasten mit Text im Tertiärcontainer (nicht nur Farbe); Fehlerfokus geht aufs erste Eingabefeld der Gruppe bzw. aufs Feld.
- Checkbox „Es ist eine Sache“: Zielgröße 48 px, Hinweis und Fehler angebunden, aria-invalid gesetzt.
- Hell und Dunkel: Fehlerrot, Hinweistext und Tertiärkasten in den Screenshots gut lesbar, Rahmen der Eingaben und Radios sichtbar. Kein horizontales Scrollen bei 360 px.
- Liste: Karten unter 840 px, Tabelle darüber mit overflow-x-auto; lange Wörter brechen um. Texte laufen über i18n (de/en). Keine externen Schriften oder CDNs.

Urteil: OK
