# UI-Review Runde 2

Geprüft: `git diff b44d33f0..1ccce5ef -- web/` (Seiten, Komponenten, lib). Fotos aus `.cache/browsercheck/20261205T200017Z`: mobile-hell alle 12, mobile-dunkel 07/08, desktop-hell 07/09, desktop-dunkel 06. Eigene Browser- oder Testläufe: keine.

Stand der 6 mittleren Befunde aus Runde 1:

| Nr. | Befund | Stand |
| --- | --- | --- |
| 1 | R16-Hinweis zweispaltig | behoben: `flex-col`, einspaltig in mobile-hell 09, mobile-dunkel 08 und desktop-hell 09; die neue Warnung „Danach nicht mehr löschbar“ ebenso |
| 2 | Vorschau in Schritt 5 wird ausgehängt | behoben: `answer ?? preview.last` während `pending`, Statuszeile, Fokus auf `#import-marked`, Live-Meldung |
| 3 | Veralteter Probe-Fehler in Schritt 2 | behoben: der Hook setzt `error: null` bei neuer Eingabe; mobile-hell 02 ohne Fehler (Rest siehe 1 unten) |
| 4 | Fehler ohne `role` | für Vorschau, Übernahme, drei Versuche und Dateifehler behoben (Rest siehe 2 unten) |
| 5 | Kein Wiederholen bei vorübergehenden Fehlern | behoben: „Erneut versuchen“ bei offline, 5xx und `import_timeout` |
| 6 | Kopfzeilen-Feld nicht leerbar | behoben: Eingabetext lokal, nur 1 bis 100 wird übernommen, `blur` stellt den letzten Wert wieder her |

Auf den geprüften Fotos: kein seitlicher Überlauf bei 360 px, Bedienelemente ausreichend groß, hell und dunkel gut lesbar. Der neue Differenztext mit Prüfliste bricht sauber um. Im Diff keine festen Farben oder Inline-Styles.

## Befunde
1. [niedrig] web/finanzen/src/pages/import.tsx:308 (mit lib/import.ts:458) – Aus dem Code abgeleitet, nicht im Browser beobachtet: Setzen die Vorschläge die Spalten, gibt es einen Render, in dem `columnProblems` schon leer ist, `preview.error` aber noch die Probe-Antwort trägt (der Hook löscht sie erst im folgenden Effekt). Der Alert mit `role="alert"` kann dann kurz aufblitzen und angesagt werden. → Den Fehler nur zeigen, wenn er zur aktuellen Eingabe gehört (Schlüssel der Eingabe beim Fehler merken und im Render vergleichen).
2. [niedrig] web/finanzen/src/components/import-balances.tsx:68 – Der Hinweis „Anfangsbestand fehlt“ hat weiter keine Rolle (Rest von Befund 4). „Weiter“ meldet das Hindernis per `role="alert"`, deshalb nur niedrig. → `role="status"` ergänzen.
3. [niedrig] web/finanzen/src/pages/import.tsx:311 und 536 – Scheitert die Neuberechnung in Schritt 5, wird die Liste doch ausgehängt (Filter und Markierungen weg). Beim Klick auf „Erneut versuchen“ verschwindet der Knopf samt Fokus. → `preview.last` auch beim vorübergehenden Fehler stehen lassen; nach dem Wiederholen den Fokus auf den Schritttitel setzen.
4. [niedrig] Aus Runde 1 teilweise offen: Breite am Desktop außerhalb der Bestandsliste (desktop-dunkel 06, desktop-hell 09) sowie doppelte Zeilennummer und leere Spalten in der Fehlertabelle. → Folgezeile, kein Blocker.

Urteil: OK
