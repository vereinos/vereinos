# UX-Review Runde 2
## Befunde
Die drei mittleren Befunde aus Runde 1 sind behoben.

- Befund 1 (Weg zur Rolle): Der Dialog nennt drei Schritte in Alltagssprache, mit „Rollenverwaltung öffnen“ und „Hilfe zu Rollen“. Der Leerzustand verweist auf diese Schritte. „Kern“ kommt in den Nutzertexten nicht mehr vor. Die Hilfe #teilkassen ist eine nummerierte Liste mit kurzen Absätzen.
- Befund 2 (Grund und Prüfen): Der Hinweis sagt „… sonst sieht die Person die Kasse nicht“. Die Erfolgsmeldung sagt „bis zu einer Minute … Prüfe danach mit der Person, ob sie die Kasse sieht“.
- Befund 3 (Minute und Neuprüfen): „Dir ist noch keine Kasse zugeordnet“ nennt die Wartezeit und hat „Erneut prüfen“.
- Befunde 4 bis 7 sind ebenfalls umgesetzt: „Das ist so gewollt“ mit „Zum Kassenbuch“, entschärfter Titel mit „Deine Buchungen sind nicht verloren“, „Grenze erreicht“, Erklärung zu „gibt es nicht mehr“. Texte liegen in de und en vor.

Neue, kleine Punkte:
1. [niedrig] Dialog und Hilfe – Der Dialog nennt drei Schritte, die Hilfe vier (Schritt 4 ist „hier zuordnen“, im Dialog in Schritt 3 enthalten). → Beim nächsten Anfassen angleichen. Das ist kein Blocker.
2. [niedrig] Dialog am Handy – Die Rollenliste beginnt erst nach den Schritten, den zwei Links und dem Hinweis. → Die Schritte könnten einklappbar sein („So bekommt eine Person ihre Kasse“), wenn schon Rollen existieren. Optional.
3. [niedrig] Hinweis „Ordne nur Rollen zu …“ – Er steht zwischen den Links und „Welche Rollen zuordnen?“, zwei Hilfe-Links stehen kurz hintereinander. → Optional zusammenlegen. Das ist kein Blocker.

## UI (Screenshots, Lauf 20261126T150929Z, Ablauf teilkasse, 360 px)
- „Zuordnungsdialog offen“ hell und dunkel: Der Kontrast ist gut, die Tokens stimmen, die Schrift ist groß und die Ziele sind gut tippbar. Die Liste ist lesbar und die Reihenfolge logisch: Zweck, Schritte, Links, Hinweis, Rollen.
- „Kai: Kein Zugriff“ dunkel: Klare Überschrift, verständlicher Text, „Zum Kassenbuch“ als gut sichtbarer Knopf, Hilfe-Link darunter. Die Navigation unten bleibt erreichbar.
- Der Dialog ist am Handy länger und scrollt als Ganzes, „Speichern“ steht am Ende. Das ist vertretbar. Er ist ein einzelner, kurzer Vorgang, der Vollbild-Dialog scrollt natürlich, und es gibt kein verschachteltes Scrollen. Die Schritte sind für den seltenen Nutzer genau das, was fehlte. Der e2e-Schritt prüft, dass „Speichern“ per Scroll erreichbar ist. Ein fester Fuß wäre nur bei deutlich längeren Listen nötig (maximal 8 Rollen, bisher unkritisch).

Urteil: OK
