# UI-Review Runde 2
## Befunde
1. [niedrig] web/finanzen/src/pages/closing.tsx:Row – Vorrundenbefund (nowrap) behoben: nur Beträge (`amount`) bleiben `whitespace-nowrap`, sonstige Werte `min-w-0 break-words`, Quelle als eigener umbrechender Text (`sourceNote`). Kein horizontales Scrollen mehr zu erwarten. Kein weiterer Handlungsbedarf.
2. [niedrig] closing.tsx:468 – Kasten `select-all` mit `break-words`, Token-Klassen (`bg-surface-container`, `border-outline-variant`), keine festen Farben. Er ist lesbar und per Tippen/Klick komplett markierbar. Es gibt keinen Kopieren-Knopf, und der Kasten ist per Tastatur nicht fokussierbar (Text ist aber normal lesbar und markierbar). → Optional später ein „Kopieren“-Knopf (≥ 48 px), kein Muss.
3. [niedrig] closing.tsx:365 – Bankabweichungs-Hinweis (`closing-off`, `text-error`, `aria-describedby` nur wenn kein `why`) ist logisch richtig: Der Knopf bleibt aktiv, der Hinweis wird vorgelesen, die Information steckt im Satz und nicht nur in der Farbe. Fehlertext auf Surface erreicht mit dem Token den Kontrast von 4,5:1 (Token-Paarung). → Keine Änderung.
4. [niedrig] closing.tsx:513/index.css:40 – `break-inside: avoid` für `[data-print-closing] article` greift (Nachweiskarten sind `article`). Befund 5 der Vorrunde erledigt. Die Erklärzeile (`proof.explain`) steht außerhalb der Karten, `text-on-surface-variant` wird im Druck über `CanvasText` überschrieben, also lesbar.
5. [niedrig] Browserprüfung (20261126T164543Z, Exit 0, 44/44 grün) – Die Screenshots zeigen nur das offene Jahr ohne Fehlerzustand. Kette-/Zählungs-Kasten, Bankabweichung, Konflikt und Nachweis mit Erklärzeile sind visuell nicht belegt (Tests in `closing.test.tsx` decken die Logik ab). → Bei nächster Gelegenheit einen Ablauf mit unterbrochener Kette und Bankabweichung in `browsercheck` ergänzen, um 360 px und Finnisch/Dunkelmodus der langen Texte zu sehen.

## Geprüft ohne Befund
Design-Tokens statt fester Farben, keine Inline-Styles; Komponenten (`Button`, `HelpLink`, Row) wiederverwendet; Mobil 360 px (Screenshot ohne Überlauf, Bedienelemente groß); hell/dunkel laut Browserprüfung grün inkl. axe; Status stets als Symbol plus Wort; Offline-Grund als sichtbarer Text; keine externen Ressourcen; Bestätigungsknopf nennt das Jahr, was Verwechslung vorbeugt.

Urteil: OK
