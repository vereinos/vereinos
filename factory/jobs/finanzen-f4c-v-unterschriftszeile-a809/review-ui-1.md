# UI-Review Runde 1

Geprüft: Diff `web/finanzen/src` (closing.tsx, index.css, Locales, Tests) und die Druck-Screenshots (mobile/desktop, hell/dunkel; `nachweis-und-wiederoffnen/02-druckansicht-2024.png` und `druckansicht-mit-unterschriftszeile/01-…png`). Die Dunkel-Varianten zeigen im Druck wie erwartet schwarz auf weiß.

## Befunde
1. [niedrig] web/finanzen/src/pages/closing.tsx:~635 – Vereinsname ist `text-title-medium` (normales Gewicht). Die Server-Druckseiten setzen `.club` mit `font-weight: 600` (report.css:14). Der Blattkopf wirkt dadurch auf Papier etwas zurückhaltender als bei Kassenbericht/Übersicht → optional `font-medium`/`font-semibold` ergänzen.
2. [niedrig] Blattkopf-Reihenfolge – Name, Titel, Zustandssatz, „Gedruckt am“ ist stimmig und entspricht der Server-Reihenfolge (Name über h1). Die Abstände (Gedruckt am, dann Abschnittstitel) sind am Handy großzügig, aber nicht störend. Kein Handlungsbedarf.
3. [niedrig] Unterschriftszeile, Mobil-Screenshot (`mobile-hell/druckansicht-unterschriftszeile`) – das Bild ist ein Ausschnitt ohne Seitenrand, sodass die Linie bis an die Kante läuft. Die `@page`-Ränder sind gesetzt, am echten Blatt kein Problem.

Bewertung der Unterschriftszeile (verglichen mit `.sign`):
- Platz: `mt-12` (3 rem) zum Text, entspricht `.sign` (3rem); über der Linie bleibt der Raum der Leerfläche zum Unterschreiben. Reicht.
- Linie: `border-t border-current` ist 1 px und im Druck schwarz, sichtbar in allen vier Screenshots. Beschriftung klein (`text-body-medium`) unter der Linie, `pt-1` (0,25 rem gegenüber 0,2 rem) ist praktisch gleich.
- Zwei Felder: `flex-1` mit `gap-8` (2 rem wie `.sign`), auch bei 360 px nebeneinander, kein Überlauf; `min-w-0` und `break-words` fangen lange Übersetzungen (Finnisch usw.) ab.
- `break-inside: avoid` ist für `[data-print-sign]` in index.css gesetzt. Es hängt im Nachweis-Container direkt hinter dem Erklärsatz, es gibt genau eine Zeile (auch bei mehreren Abschlüssen).
- Bildschirm: `hidden print:flex`, unsichtbar. Offenes Jahr: kein Vereinsname, keine Zeile (Test vorhanden).
- Tokens: keine festen Farben, keine Inline-Styles, `border-current` statt Farbwert. Texte über i18n (de + en vorhanden). Keine Rolle/Alt nötig, rein dekorativ-leere Felder.

Keine Befunde der Schwere hoch oder mittel.

Urteil: OK
