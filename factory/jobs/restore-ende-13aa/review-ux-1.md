# UX-Review Runde 1
Geprüft: Diff main...HEAD (Texte de/en, Dialog-Ansicht signIn, Karte oben, Zeile in der Übersicht, Hilfeseiten), Spec und build.md. Der Code lief nicht im Browser, die Beurteilung stützt sich auf Texte und Beschreibung im Bericht.

## Befunde
1. [niedrig] de.json `check.access` – „Zugänge sind wieder offen … sperre oder widerrufe sie erneut“ sind drei Handlungen in einem langen Satz. → Optional kürzen, z. B. „Zugänge, die du gesperrt hattest, sind wieder offen. Eingeladene und Gäste mit Link können wieder rein. Prüfe das unter Personen.“ Kein Muss.
2. [niedrig] `check.documents` – „Lösche sie von Hand erneut“ nennt nicht, wo. → „… im Modul Dokumente“ ergänzen, falls der Modulname so heißt.
3. [niedrig] en `restoreFailed` / de `restoreFailed` – „Wiederherstellung gescheitert“ beruhigt nicht. Die Karte sagt bei „zurückgenommen“, dass VereinOS zum alten Stand zurückkehrte. → Optional „… der vorige Stand ist noch da“ in der Karte hervorheben. Die Übersichtszeile kann knapp bleiben.
4. [niedrig] Hilfe de – nutzt „Übersicht der Verwaltung“, die Oberfläche sagt „Administration“ nur für die Funktion. Als Menüname ist „Verwaltung“ üblich, deshalb stimmig. → Keine Änderung nötig.
5. [niedrig] Hilfe en, Schritt 6 – „Sign in again with To the sign-in“ klingt etwas holprig, weil es der Knopfname so vorgibt. → Akzeptabel, dieselbe Beschriftung wie in der Oberfläche.

## Bewertung
- Ablauf Wiederherstellen → Hinweis → Anmeldung → Ergebnis oben → „Verstanden“: Er ist nun in sich geschlossen. Der Hinweis bleibt stehen, der Satz „Fertig, das Backup ist eingespielt. Du musst dich neu anmelden.“ ist klar und freundlich. Der zweite Satz sagt, was danach kommt. Es gibt einen Hauptknopf mit Fokus, ein „Später“ fehlt bewusst und ist begründet (ohne Anmeldung geht nichts). Nach der Anmeldung landet man auf Backup statt auf der Startseite, ohne Rückfrage und ohne doppelte Eingabe.
- Texte: einfaches Deutsch, kein Fachjargon, Vokabular Funktion/Zugang/Personen konsistent. In en steht „roles“ für Funktion, passend zum Rest der Datei. Die drei Prüfpunkte sind handlungsorientiert. „Verstanden“ / „Got it“ sind einheitlich mit bestehenden Schlüsseln.
- Übersichtszeile: Zwei klar unterscheidbare Zustände (Info und Fehler), kein Alarm bei `refused`, still ohne Rechte oder bei Fehler. Das ist stimmig mit dem Muster des Kern-Updates.
- Zustände: Escape im Dialog (Hinweis bleibt auf der Seite), Handy (Karte oben), Rückweg ohne 401, Neuladen, fehlende Rechte (still) und Fehler sind bedacht und getestet.
- Barrierefreiheit: `role="status"`, Fokus auf Knopf bzw. Kartenüberschrift, reduzierte Bewegung, Tokens statt fester Farben.
- Abweichung „Fortschritt ansehen“ (`watchId`) ist für die Nutzer ein Gewinn: Nach Neuladen sieht man das Ergebnis, und der Kasten „läuft“ bleibt nicht fälschlich stehen.
- Hilfeseiten de und en sind deckungsgleich und beschreiben Schritt 6, die Karte oben und die Zeile in der Übersicht.

Urteil: OK
