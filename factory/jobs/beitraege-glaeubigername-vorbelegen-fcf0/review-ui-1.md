# UI-Review Runde 1
Verzeichnis: /home/[geschwärzt]/vereinos/.worktrees/beitraege-glaeubigername-vorbelegen-fcf0, Commit f1446340.
Befehle: `git rev-parse --short HEAD`, `git diff main...HEAD -- web/`, Lesen von field.tsx, button.tsx, de/en.json und des Builder-Berichts `.cache/browsercheck/20261128T204531Z` (beitraege/einrichtung grün in allen 4 Spalten). `browsercheck` nicht neu gestartet; der Bericht des Builders gilt für denselben Inhalt.

## Geprüft, ohne Befund
- Material 3: nur Tokens (`text-body-medium`, `text-on-surface-variant`), vorhandene Komponenten (Button outline, Field, Alert); keine festen Farben, keine Inline-Styles. Hinweis nicht im Fehlerton.
- Bedienelement: Button `min-h-12` (48 px), `min-w-0`/`break-words` im `dd`, kein horizontaler Überlauf bei langen Namen.
- Barrierefreiheit: „vorbelegt“-Hinweis hängt über Field per `aria-describedby` am Input; „Übernehmen“ verweist per `aria-describedby` auf den Abweichungshinweis; Fokusring kommt aus dem Button; keine Information nur über Farbe. Ohne Knopf (Name passt nicht) steht der Grund als Text da.
- Offline/Fehler: Fehler des Kerns = kein Name, kein Fehlerdialog. Keine externen Ressourcen.
- Sprachen: Texte de/en über i18n; Namen als `„{{name}}“` umbrochen.

## Befunde
1. [niedrig] web/beitraege/src/pages/setup.tsx:479-483 – Kommt der Kern-Name spät, füllt sich das Feld und der Hinweis wechselt von kurzem Längenhinweis zu langem „vorbelegt“-Text (bei 360 px und Finnisch mehrzeilig). Das ist ein kleiner Layoutsprung unter dem Feld, nur bei später Antwort. → Optional: Hinweis-Text bei beiden Zuständen gleich hoch halten (z. B. `prefilled` kürzen) oder Hinweis erst nach Antwort rendern; kein Blocker.
2. [niedrig] web/beitraege/src/pages/setup.tsx:479-483 – Der Längenhinweis („höchstens 70 Zeichen“) entfällt, solange vorbelegt; sobald der Nutzer tippt, kommt er zurück. Beim Tippen verschwindet der Hinweis damit unangekündigt. → Akzeptabel; alternativ beide Sätze nennen.
3. [niedrig] web/beitraege/src/pages/setup.tsx:97-112 – Das späte Befüllen des Feldes wird Screenreadern nicht angesagt (kein `role="status"`); der Hinweis wird erst beim Fokussieren des Feldes gelesen. → Reicht, weil Feld mit Label und Beschreibung erreichbar ist; optional Live-Region.
4. [niedrig] Abdeckung – Der Browsercheck prüft nur den Standardzustand von `/einrichten`; die Zustände „vorbelegt“, „weicht ab mit Knopf“ und „weicht ab ohne Knopf“ sind nur per vitest (coreclub.test.tsx), nicht visuell in 360 px/dunkel geprüft. Die Bauweise (Tokens, Umbruch) lässt keine Verletzung erwarten. → Bei Gelegenheit einen Fall mit abweichendem Kern-Namen in den Browsercheck aufnehmen.

Keine kritischen, hohen oder mittleren Befunde.

Urteil: OK
