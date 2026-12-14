# UX-Review Runde 1

Geprüft: Diff web/ und docs/, Screenshots 01 (Bildschirm) und 02 (Druckansicht) für desktop-hell und mobile-hell.

## Befunde
1. [niedrig] Druckansicht Abschlussnachweis, oben rechts – Der Link „Hilfe“ (Kopfzeile der Seite) steht mit auf dem Blatt. Er ist auf Papier nutzlos und wirkt wie ein Rest der Bildschirmoberfläche. Das ist kein Rückschritt der Korrektur, aber derselbe Fehler wie Leiste und Menü, nur kleiner. → Mit `print:hidden` ausblenden. Kostet eine Zeile; ich empfehle, es noch in diesen Job zu nehmen. Als Folgezeile ist es ebenfalls vertretbar.
2. [niedrig] Blatt, Kopf – Der Vereinsname fehlt. Wer das Blatt in der Kassenprüfung vorlegt oder abheftet, sieht nicht, zu welchem Verein es gehört. Die Leiste „Vereinskasse“ ist jetzt zu Recht weg, damit steht auf dem Blatt gar kein Verein mehr. → Folgezeile: Vereinsname in den Druckkopf.
3. [niedrig] Blatt, Kopf oder Fuß – Es gibt kein Datum des Ausdrucks. „Abgeschlossen am 27.11.2026, 12:35“ ist da und ist das wichtigere Datum, ein Ausdruck vom Datum her aber nicht von einer späteren Fassung unterscheidbar. → Folgezeile: „Gedruckt am …“ nur auf Papier.
4. [niedrig] Blatt, Fuß – Kettenkopf und Prüfwert sind in einem Satz unter der Karte erklärt („Kontrollnummern über alle Buchungen und Zählungen des Jahres …“). Das reicht für den Zweck und steht auch auf dem Blatt. Zum Abheften fehlt ein Platz für Datum und Unterschrift der Kassenprüfer. → Folgezeile, optional: Zeile „Geprüft am / Unterschrift“.
5. [niedrig] Blatt, Rand – Im Screenshot liegt der Text bündig am linken Rand (Innenabstand 0). Beim echten Drucken setzt der Browser den Seitenrand selbst, der Screenshot ist nur eine Emulation. → Beim Test mit echtem PDF/Druckvorschau einmal bestätigen; ggf. `@page { margin }` setzen.
6. [niedrig] Mobil (360 px, Druckansicht) – Die langen Hashwerte brechen auf zwei Zeilen um und bleiben lesbar. Auf Papier ist das unkritisch. Keine Änderung nötig.

## Bestätigt, keine Verschlechterung
- Leiste, Menü und Schaltflächen sind auf Papier weg, nichts verdeckt den Text; Schrift ist dunkel auf hell, auch bei dunklem Schema. Das Blatt ist deutlich besser als vorher.
- Auf dem Blatt stehen Jahr 2024, Abschlusszeitpunkt, Kettenkopf, Prüfwert, Anzahl Buchungen und Zählungen, Endbestände je Konto mit bestätigtem Kontoauszug sowie die Erklärung der beiden Kontrollnummern.
- Fokus im Dialog „Wiederöffnen beantragen“: Bei leerem Grund geht der Fokus ans Feld (Feld trägt `aria-invalid`, Fehlertext steht darunter). Nach Zurückziehen, Ablehnen und Bestätigen landet er auf der Überschrift, nicht mehr im Nichts. Das hilft Tastatur- und Screenreader-Nutzern. Es gibt keine neuen Texte, damit ist i18n nicht betroffen.
- Der Fokus wird erst nach dem Neuladen gesetzt; das ist richtig, weil die Schaltfläche danach verschwunden ist.

Urteil: OK
