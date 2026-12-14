# UX-Review Runde 1

## Befunde
1. [niedrig] `labels-dialog.tsx` – „Anzahl“-Feld erlaubt 0 (Hint „0 bis {{max}}“); ein Druck mit 0 Etiketten ergäbe eine leere Seite, ohne dass das Formular das verhindert oder erklärt → optional einen Hinweis/Minimalwert 1 erwägen, ist aber unkritisch, da Server und Vorschau robust bleiben.
2. [niedrig] `/honey` – Einführungstext "Später" merkt sich den Zustand nur im Komponenten-State (nicht `localStorage`); nach Neuladen der Seite erscheint die Einführung wieder, auch wenn man sie kurz zuvor mit „Später“ weggelegt hat. Entspricht der Spezifikation Zeile 17 vermutlich ("bis zum nächsten Besuch"), für wenig technikaffine Ehrenamtliche könnte „nächster Besuch“ aber auch als „nach Neuladen“ interpretiert werden – an Alltagssprache eines Imkers im Garten mit schlechtem Netz orientiert ist das akzeptabel, kein Änderungsbedarf.

## Würdigung
Der Weg Ernte → Charge → Abfüllung → Etiketten → Rückverfolgung ist wie im Konzept (Abschnitt 5 Nr. 2–5) umgesetzt und für ehrenamtliche Imker gut verständlich:

- Einführung auf `/honey` mit „Später“/„Jetzt nicht“ vorhanden (Intro-Komponente, drei Schritte Glasart → Charge → Abfüllen), „Jetzt nicht“ dauerhaft über `localStorage`, „Später“ bis zum nächsten Besuch – wie build.md beschreibt.
- Charge anlegen: sinnvolle Vorbelegung (Losnummer-Vorschlag, Menge = Summe der gewählten Ernten, Sorte/Datum aus der neuesten Ernte), Checkbox-Liste statt mehrfacher Eingabe, Einstieg auch direkt von der Ernte („Als Charge einlagern“, nur Halterin).
- Wartezeit-Konflikte sind rot hervorgehoben, mit klarer Erklärung, was zu tun ist („Prüfung bestätigen“ mit Pflicht-Notiz); Abfüllen ist sichtbar gesperrt mit Begründungstext (`honey.fillings.needsAck`), kein Rückfrage-Dialog nötig, da die Notiz selbst die Bestätigung ist.
- Abfüllen zeigt eine verständliche Vorschau der Lagerabbuchungen, markiert fehlenden Bestand als Warnung (keine Sperre, wie gefordert), bucht nur online mit klar beschriebenem Grund bei fehlendem Netz, danach direkter Weg zu „Etiketten drucken“.
- Etiketten-Formular ist knapp (Abfüllung, Format mit gemerkter letzter Wahl, Anzahl/Leerfelder/Ursprungsland/Zusatzzeile mit sinnvollen Vorgaben), öffnet die Server-Seite im neuen Tab wie das Bestandsbuch; deutlicher Laienhinweis, dass der Etiketteninhalt eine ungeprüfte Vorlage ist und vor Nutzung zu prüfen ist, inklusive Drucker-Hinweis „Ränder: keine“/„Tatsächliche Größe“.
- Rückverfolgung zeigt Ernten, Völker, Behandlungen und Abfüllungen auf einen Blick, Druck/CSV als Links wie gewohnt, mit Offline-Hinweis.
- Lager zeigt Fertigware als eigene, nicht anlegbare Gruppe mit Los-Auswahl bei Bewegungen; Texte durchgängig klar, ohne Fachjargon, mit konkreten Handlungsanweisungen in Fehlertexten (z. B. „Erst die Wartezeit-Prüfung bestätigen, dann abfüllen.“, „Buche den Erwerb im Lager nach, dann stimmt der Bestand wieder.“).
- Alle Texte laufen über i18n (de/en), 360-px-Sheets, Material-3-Tokens, keine `dangerouslySetInnerHTML`; „Abbrechen“ in allen Dialogen vorhanden.

Beide Befunde sind niedrig und ändern das Urteil nicht.

Urteil: OK
