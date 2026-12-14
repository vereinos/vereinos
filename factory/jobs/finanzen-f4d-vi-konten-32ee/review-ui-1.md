# UI-Review Runde 1

Gesehen (Pfad `WT/.cache/browsercheck/20261201T094448Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/<projekt>/kontoanderungen-mit-freigabe/`):
mobile-hell und mobile-dunkel: 01-deaktivieren-beantragen, 02-freigaben-eigene-kontoanderung, 03-freigaben-kontoanderung-einer-anderen-person, 04-freigaben-konto-hat-sich-geandert, 05-konto-anlegen-mit-vier-augen; dazu desktop-hell 03 und 05.

Code: Diff `web/finanzen` ohne feste Farben, ohne Inline-Styles (Suche nach #hex, rgb, style=, color= leer); Hinweis über `Alert` aus `@vereinos/ui`, Icon `aria-hidden`.

## Befunde
1. [mittel] web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts (Test „Kontoänderungen mit Freigabe“) – Für die Anträge bei Kassenart, Anfangsbestand und Rollen zuordnen gibt es keine Fotos (in allen vier Ordnern nur 01–05; die Fotos in `einrichtung/` und `teilkasse/` zeigen die Dialoge ohne Vier-Augen-Hinweis). Ob Hinweis (`FourEyesHint` in opening-dialog.tsx:79, sub-cash-dialog.tsx:121, account-dialog.tsx:274) und Knöpfe bei 360 px sichtbar/erreichbar sind, ist nicht belegt; nur Vitest. → je ein Foto „Kassenart beantragen“, „Anfangsbestand beantragen“, „Rollen zuordnen beantragen“ in hell/dunkel bei 360 px, Dialoganfang und Knöpfe.
2. [mittel] 05-konto-anlegen-mit-vier-augen.png (mobile-hell/-dunkel) – Bei 360 px zeigt das Foto Titel und Hinweis, aber weder „Anlegen beantragen“ noch „Abbrechen“ (Dialog läuft unten über den Rand des Fotos, nur Hilfetext sichtbar). Erreichbarkeit der Knöpfe am Handy nicht belegt (auf Desktop ja). → Foto nach Scrollen im Dialog ergänzen oder Knopfleiste fest am Dialogende halten; belegen.
3. [niedrig] 01-deaktivieren-beantragen.png vs. 05 – Im Deaktivieren-Dialog steht der Hinweis als schlichter Text ohne Alert-Kasten und ohne Symbol, im Anlegen-Dialog als `Alert` mit Symbol; der Hinweis ist dort nicht als Hinweis abgesetzt (Absatz mit Leerzeile davor und danach vermischt sich mit der Erklärung). → denselben `FourEyesHint` verwenden (wie `account-dialog.tsx:274`) oder Absatz deutlicher trennen.
4. [niedrig] 05 mobile – Hinweis-Alert hat links größeren Einzug als der übrige Dialogtext (Symbolspalte), Text nimmt ca. 60 % Breite; bei Finnisch wird er hoch. → akzeptabel, ggf. Symbol oberhalb auf kleinen Breiten.

## Positiv geprüft
- Karte (02, 03, 04): gleiche Karte wie die bestehenden Freigabe-Karten (Titel, Status „Wartet“ mit Symbol und Text, Zeilen „vorher → nachher“, Bestand, Fristen). Bestätigen/Ablehnen/Zurückziehen hoch genug (~96 px bei Foto-Skala 2x, also ≥ 48 px), „Bestätigen“ gefüllt primär, nicht rot; „Zurückziehen“ umrandet.
- Dialogknopf „Deaktivieren beantragen“ ist primär (grün), nicht rot; Hinweis steht direkt unter dem Titel und der Knopf ist im selben Bild erreichbar (01, hell und dunkel).
- Hilfe-Symbole: „Freigaben in der Hilfe“ trägt Text und steht in der Karte allein in einer Zeile, aber mit sichtbarem Beschriftungstext (kein Symbol-Einzelknopf); „Hilfe“ neben „Zum Kassenbuch“ ok.
- Fehler `account_changed` (04): rote Fläche mit Text, Information nicht nur über Farbe; sagt, was zu tun ist; Kontrast gut.
- Hell/Dunkel: Kontrast in 01–05 sichtbar ausreichend; Fokusrahmen auf „Kürzel“ deutlich (05). Keine Seitenrolle bei 360 px sichtbar; Desktop (03) nutzt zwei Spalten, Karte der neuen Art passt zu den anderen.
- Keine externen Schriften/CDNs im Diff; alle Texte über i18n (de + en).

Urteil: ÄNDERUNGEN
