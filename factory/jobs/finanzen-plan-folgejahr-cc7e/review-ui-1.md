# UI-Review Runde 1

Betroffen: `web/finanzen/src/pages/budget.tsx`, Texte in `locales/de.json` und `en.json`, E2E-Ablauf `folgejahr.spec.ts`. Die gemeinsame Komponente `web/ui/src/components/select.tsx` ist im Diff nicht enthalten.

Angesehene Fotos (WT/.cache/browsercheck/20261130T084938Z/screenshots/finanzen/):
- folgejahr/{mobile-hell,mobile-dunkel,desktop-hell,desktop-dunkel}/haushaltsplan-folgejahr/01-haushaltsplan-folgejahr.png (alle vier). Es gibt dort je Modus ein Foto, nicht je Projekt.
- haushalt/mobile-hell/haushaltsplan/02-haushaltsplan-entwurf.png
- haushalt/desktop-dunkel/haushaltsplan/01-haushaltsplan-entwurf.png

## Befunde
1. [niedrig] web/finanzen/src/pages/budget.tsx:~255 – Der Hinweis „noch nicht eröffnet“ ist nicht per `aria-describedby` an die Jahr-Auswahl gebunden. Er steht als eigener Kasten hinter dem Einleitungstext. Die Information ist trotzdem erreichbar: Die Option selbst heißt „2027 (noch nicht eröffnet)“, und der Hinweis ist normaler Seitentext. → Optional `id` am Alert und `aria-describedby` an der Auswahl, solange `year === next`. Kein Muss.
2. [niedrig] budget.tsx:~255 – `role="status"` am bedingt eingehängten Alert. Beim Jahreswechsel wird die Region neu eingefügt und nicht überall zuverlässig angesagt. Das ist unkritisch, weil der Fokus auf der Auswahl bleibt, die den neuen Wert („… noch nicht eröffnet“) vorliest, und weil die Überschrift auf „Haushaltsplan 2027“ wechselt. Eine zusätzliche Live-Region ist nicht nötig. Der Test prüft die Rolle, das reicht.
3. [niedrig] budget.tsx:~217 – In `choose` verdeckt `const next` die neue äußere Konstante `next`. Das ist funktional korrekt, aber leicht zu verwechseln, und `no-shadow` könnte anschlagen. → Eine der beiden umbenennen, z. B. `params`.
4. [niedrig] budget.tsx:~228 – `max-w-80` (320 px) am Kasten. Der Pfeil sitzt weiter am Ende des Select-Wrappers, also am Feldrand (Fotos Desktop: Pfeil rechtsbündig im Feld, nichts verschoben). Die Textlänge „2027 (noch nicht eröffnet)“ passt bei 320 px mit `pr-12` und steht auf den Fotos in einer Zeile. Längere Übersetzungen (Finnisch, Griechisch) würden im nativen `<select>` abgeschnitten, ohne das Layout zu brechen. Akzeptabel.

Weitere Prüfpunkte, alle ohne Befund:
- Andere Seiten: Die Änderung liegt nur in `budget.tsx` (`className="max-w-40"` entfällt dort), `ui/select.tsx` ist unverändert. Die Auswahlen in Spenden und App sind nicht berührt. Auf dem Haushalt-Foto (Mobil hell, Desktop dunkel) ist die Auswahl „2026“ unverändert in Ordnung, Pfeil am Feldrand.
- 360 px (Foto mobile, hell und dunkel): kein Seitenüberlauf, Auswahl 48 px hoch und volle Breite bis 320 px, Hinweis bricht sauber um, Schaltfläche volle Breite. Der Test prüft zusätzlich `scrollWidth` und `clientWidth`.
- Hell und Dunkel: Kontrast von Hinweiskasten, Text und Fokus-/Rahmenfarben auf den Fotos gut lesbar. Tokens durchgehend (`Alert`, `text-label-large`), keine festen Farben, keine Inline-Styles.
- Die Information hängt nicht an Farbe allein. Der Kasten trägt Text, die Option trägt den Zusatz „(noch nicht eröffnet)“.
- i18n: `budget.yearNotOpened` und `budget.notOpenedNote` sind in de und en vorhanden, mit `{{year}}`, ohne feste Texte im Code.
- Das Folgejahr ist nie vorausgewählt (`budgetYear`). Auf den Fotos gibt es im Folgejahr keine Links zu Übersicht, Soll-Ist oder Kassenbericht, und der E2E-Test prüft das über die hrefs in `main`.
- Der Kasten ist `print:hidden`. PWA: keine neuen Ressourcen, Offline-Verhalten unverändert (Aufstellen-Schaltflächen bestehender Code).

Urteil: OK
