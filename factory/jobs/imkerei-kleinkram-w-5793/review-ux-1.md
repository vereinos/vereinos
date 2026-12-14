# UX-Review Runde 1
## Befunde
1. [niedrig] year-report.tsx, Karten – "Honig kg" und "Eingewintert" stehen als Abkürzungen der Tabellenköpfe auch in der Karte, obwohl dort Platz für ganze Wörter wäre → später eigene, ausgeschriebene Bezeichnungen für die Karte prüfen; die Spec verlangt aber gleiche Begriffe, daher kein Muss.
2. [niedrig] year-report.tsx, Karten – `<ul aria-labelledby>` ohne Rolle-Wirkung, zudem steht h3 je Volk unter der Überschrift des Abschnitts; passt, aber die Reihenfolge der Überschriften im Druck (Karten bei < 768 px) ist ungeprüft → beim nächsten Browsercheck Druckansicht ansehen.
3. [niedrig] hive-moves.tsx, Rückgängig – Nach Erfolg geht der Fokus auf die Überschrift "Aktionen" und die Statusmeldung wird gelesen. Das ist gut. Der Fehlerfall hat keinen Wiederholen-Hinweis, die Meldung sagt aber je Grund, was zu tun ist → kein Handlungsbedarf.
4. [niedrig] hive-form.tsx, Link "Umsetzen" – Linkziel öffnet den Dialog nur mit Bearbeiten-Recht und Verbindung; bei Offline oder nur Ansehen landet man ohne Erklärung auf der Volksseite → optional kurzer Hinweis, wenn der Dialog nicht öffnet.
5. [niedrig] Behandlung eintragen – Der Dialog öffnet vorgewählt, Abbrechen lässt die leere Durchsicht, Standardwerte stimmen. Ein Neuladen öffnet den Dialog erneut (im Build vermerkt) → akzeptabel.

Positiv: Rückgängig ohne Rückfrage mit klarer Statusmeldung (de/en, freundlich, nennt Volk und Stand), Fehlermeldungen nennen den Grund und den Weg (Ernte-Link), Touch-Ziel des Links min-h-12, Entfernen mit Fehlerfarbe nur über Tokens, Karten mit dl und gleichen Begriffen, alle Texte in de und en, Hilfeseite ohne personenbezogene Beispiele. Ein Assistent entsteht nicht, "Später/Jetzt nicht" nicht nötig. Leere Jahresbilanz hat weiter den Leer-Text.

Urteil: OK
