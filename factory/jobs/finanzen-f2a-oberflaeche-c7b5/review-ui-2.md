# UI-Review Runde 2
Geprüft: Commit ad9e3c12 (area-chip.tsx, restore-banner.tsx), Browsercheck 20261126T083755Z (16/16 grün, axe ohne Verstöße), Screenshot Buchen aufgeteilt mobil hell. Nicht selbst neu ausgeführt.

## Befunde
1. [niedrig] Restore-Dialog – Der Browsercheck-Screenshot zeigt nur die Seite nach der Bestätigung, nicht den offenen Dialog als Karten bei 360 px. Die Karten sind im Code und per Test belegt (Label sichtbar, `w-full`, `break-words`), visuell aber nicht bestätigt. → Optional einen Screenshot des offenen Dialogs im Ablauf „wiederherstellung“ ergänzen.
2. [niedrig] area-chip.tsx:36 – Das unsichtbare Select (`opacity-0`, `-inset-px`) deckt den ganzen Chip ab; Fokusring über `focus-within` am Chip, Label per `htmlFor`, Wert `aria-hidden` (Select trägt den Wert für Screenreader). Zielhöhe 48 px (`min-h-12`) ist erreicht. Kein Handlungsbedarf.

## Zu Runde 1
- Befund 1 (Chip abgeschnitten): behoben. Der Screenshot zeigt „Bereich: / wirtschaftlicher Geschäftsbetrieb“ vollständig, umgebrochen, auf voller Breite, mit Chevron, Token-Farben (secondary-container), kein Überlauf. Ab `sm` `w-fit sm:max-w-full`, lange Namen (fi) brechen über `break-words`.
- Befund 2 (Restore-Tabelle): behoben. Unter 840 px je Konto/Jahr eine Karte mit `dl` und sichtbarem Feldlabel, Eingabe `w-full`; darüber Tabelle mit `sr-only`-Label. Die Grenze 840 px statt 600 px ist akzeptabel (strengere Variante). Nur Tokens, keine festen Farben.

Urteil: OK
