# UX-Review Runde 2

Gesehen: alle 12 Fotos in mobile-hell/verknupfen/ und alle 9 in mobile-hell/gefuhrtes-storno/ (siehe unten). Texte de und en aus dem Diff (be1052ec, c0c2deab), Hilfe de/en (je 40 Zeilen) gelesen. Zustand „wartet auf Freigabe“ nur am Text beurteilt (kein Foto, nur vitest).

## Runde-1-Befunde
1. Irrtum beim Verknüpfen – behoben. Dialog (verknupfen/01, 05): „Die Verknüpfung bleibt bestehen. Fehlt dadurch eine Buchung, trägst du sie von Hand im Kassenbuch nach. Die Kassenprüfung sieht, was verknüpft wurde.“ Ehrlich, vier kurze Sätze, kein Fachjargon. Hilfe de/en sagt dasselbe und nennt den Unterschied: „Ignorieren“ lässt sich zurücknehmen, Verknüpfen nicht.
2. Stichtag-Satz im Dialog – behoben, jetzt per Foto: verknupfen/01 zeigt direkt unter dem Irrtum-Satz „Nach der ersten Buchung oder Verknüpfung steht der Stichtag fest – auch nach einem Storno.“ samt Link „Stichtag prüfen oder ändern“. Bei schon festem Stichtag (05, 11) erscheint er korrekt nicht.
3. „Storno wartet auf Freigabe“ – am Text behoben. `inbox.steps.waiting`/`requested` nennen die zweite Person, hängen den Baustein `approvalNotice.sent`/`tell` an (wie bei allen anderen Freigaben: „Du bekommst Bescheid“ bzw. „Sag ihr Bescheid“), sagen, dass das Storno im Kassenbuch hinter „Zu den Freigaben“ steht, und bieten für die Antragstellerin den Link unten; Hilfe verweist auf „Wer bekommt Bescheid?“. Ohne Foto: Layout des Zustands nicht gesehen.
4. Zwei Stornos – behoben, per Foto gesehen (gefuhrtes-storno/06): „Das Storno im Kassenbuch (Beleg K1-2026-0014) hebt die erste Buchung auf. Verknüpfe den Storno-Vorschlag der Quelle damit, dann ist er erledigt – es wird nichts gebucht.“ Verständlich; Hilfe ergänzt.

Niedrige Punkte aus Runde 1: Zustand als Chip neben „Schritt n“ (gefuhrtes-storno/01, 02, 04, 06: „offen“, Schloss „nach Schritt 1“) behoben; Kartenknopf „Mit Beleg K1-2026-0007 verknüpfen“ (verknupfen/03, 04, 08) sichtbar und bricht bei 360 px sauber um; en „version“/„progress“ behoben; Grund bei deaktiviertem „Stornieren“ (`inbox.steps.noEntry`) vorhanden, nur per vitest belegt.

## Fotos (mobile-hell)
verknupfen/
- 01: Bestätigung vor der ersten Verknüpfung – Irrtum-Satz, Stichtag-Hinweis mit Link, Hilfelink, Buchungskarte läuft unter den Knöpfen weg (Scroll-Verlauf sichtbar).
- 02: dieselbe Bestätigung nach unten gescrollt – Buchungskarte vollständig, Knöpfe „Abbrechen“/„Verknüpfen“ kleben unten.
- 03: „Schon gebucht?“ mit Kandidat – Erklärsatz, ähnliche Buchung, Knopf „Mit Beleg K1-2026-0007 verknüpfen“ (Umbruch in zwei Zeilen).
- 04: dasselbe weiter unten – Knopf ganz sichtbar, „Andere Buchung suchen“, darunter Formular „Buchen“.
- 05: Bestätigung bei schon festem Stichtag – nur Irrtum-Satz, kein Stichtag-Hinweis.
- 06: Knopfzeile derselben Bestätigung, identisch mit 05 (Dialog passt auf den Schirm).
- 07: Suchdialog – Hinweis zur Betragsfilterung, Von/Bis, Textfeld mit Hilfetext, ein Treffer beginnt unten.
- 08: Suchdialog gescrollt – Treffer mit Knopf „Mit Beleg K1-2026-0008 verknüpfen“.
- 09: Suche ohne Treffer – „In diesem Zeitraum steht keine passende Buchung. Zeitraum erweitern oder den Vorschlag buchen.“ (nächster Schritt genannt).
- 10: Fehler „entry_linked“ – roter Hinweis „Diese Buchung gehört schon zu einem anderen Vorschlag … Wähle eine andere oder ignoriere diesen Vorschlag“, „Andere Buchung suchen“ darunter; keine Sackgasse.
- 11: Verknüpfen aus der Suche, Hinweis – wie 05 für K1-2026-0008.
- 12: Knöpfe dazu, identisch mit 11.

gefuhrtes-storno/
- 01: Schritt 1 „Buchung stornieren“ offen – Überschrift „Quelle hat einen gebuchten Eintrag geändert“, Chip „offen“, Buchungsdaten.
- 02: Schritt 1 mit „Stornieren“, darunter Schritt 2 gesperrt („nach Schritt 1“) mit Erklärung, „Später“ mit Merktext.
- 03: Storno-Dialog – Tag und Grund vorbelegt („Geändert in der Quelle Spenden“), Hilfelink „Wie storniere ich richtig?“.
- 04: nach dem Storno – Schritt 1 „Storniert mit Beleg K1-2026-0011“, Schritt 2 „Neuen Stand buchen“ offen, „Später“.
- 05: Formular „Buchen“ mit neuem Stand vorbelegt („… AG neu“), „Buchen“/„Ignorieren“.
- 06: Schritt 2 „Mit dem Storno verknüpfen“ mit Erklärtext, Storno-Karte, Knopf „Mit Beleg K1-2026-0014 verknüpfen“.
- 07: dasselbe gescrollt – Knopf, „Später“, „Ignorieren“.
- 08: Bestätigung beim Verknüpfen des Stornos – Irrtum-Satz, kein Stichtag-Hinweis (Stichtag steht), Buchungskarte.
- 09: Knöpfe dazu, identisch mit 08.

Sackgassen: keine gefunden. Jede Stelle nennt den nächsten Schritt (Suche ohne Treffer, Fehler „bereits verknüpft“, Schritt 2, „Später“ mit Merktext).

## Befunde
Keine neuen Befunde ab „mittel“.

Niedrig, fürs Backlog:
1. [niedrig] gefuhrtes-storno/06 – Beleg „K1-2026-0014“ bricht im Fließtext hinter „K1-“ um und liest sich wie zwei Zahlen → geschützter Bindestrich (U+2011) oder `whitespace-nowrap` um die Belegnummer.
2. [niedrig] Statusbereich „wartet auf Freigabe“ – ohne Foto; bei nächster Gelegenheit einmal real ansehen, sobald ein E2E mit Vier-Augen ohne Störung paralleler Abläufe möglich ist.
3. [niedrig] Bestätigung (verknupfen/01) – bei erster Verknüpfung mit vier Absätzen lang; Karte liegt unter dem Falz, Scroll-Verlauf zeigt es aber. Beobachten, ob Vorstände den Dialog bis zu „Verknüpfen“ lesen; ggf. Irrtum-Satz zur Hilfe auslagern.
4. [niedrig] gefuhrtes-storno/08–09 und verknupfen/05–06, 11–12 sind jeweils Duplikate (Hinweis/Knöpfe identisch, nichts scrollt) → Foto-Paar zu einem zusammenlegen.
5. [niedrig] de-Intro Storno (01) „Ein früherer Stand ist schon gebucht“ vs. Schritt 2 „Neuen Stand buchen“: in de einheitlich, kein Problem; nur beim Übersetzen weiterer Sprachen bei „version“ bleiben.

Urteil: OK
