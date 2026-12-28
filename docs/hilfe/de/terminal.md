# Terminal

Das **Terminal** unter **Verwaltung → Terminal** ist ein Fenster, in das du Befehle tippst. Es ist für Fachleute gedacht. Für die tägliche Arbeit im Verein brauchst du es nicht: Alles Wichtige geht auch über die normalen Seiten.

## Wofür es da ist {#wofuer}

Mit dem Terminal fragst du VereinOS mit kurzen Befehlen ab, zum Beispiel wenn dir jemand beim Suchen eines Fehlers hilft. Es läuft in einem abgeschotteten Bereich ohne Internet und kennt nur Befehle für VereinOS, nicht für den Server selbst. Du bist darin schon angemeldet und darfst genau das, was dein Zugang auch sonst darf. Tippe nur Befehle ein, die du verstehst oder denen du vertraust.

## Verlassen {#verlassen}

- **Beenden:** Tippe `exit` und drücke Eingabe, oder wähle unter dem Terminal **Beenden**. Von selbst endet es nach 15 Minuten ohne Eingabe und spätestens nach 60 Minuten.
- **Nur mit der Tastatur weiter zur Seite:** Drück Esc und gleich danach Tab. Das Terminal läuft dabei weiter.
- **Ein Befehl hört nicht auf:** Drück Strg und C zusammen.

Dateien, die du im Terminal anlegst, sind nach dem Beenden weg.

## Die wichtigsten Befehle {#befehle}

Tippe den Befehl ab und drücke Eingabe. Diese Befehle zeigen nur etwas an und ändern nichts:

- `vos version` zeigt, welche Version läuft.
- `vos system health` zeigt den Zustand des Servers wie **Verwaltung → System**.
- `vos members list` zeigt die Mitgliederliste.
- `vos departments list` zeigt die Abteilungen.
- `vos groups list` zeigt die Gruppen.
- `vos roles list` zeigt die Funktionen mit ihren Rechten.
- `vos-supervisor list` zeigt die Module mit Version und Zustand.
- `vos-supervisor backup list` zeigt die Backups der Module.

Dieser Befehl löst etwas aus; du bestätigst ihn danach im Browser neben dem Terminal:

- `vos-supervisor backup create --all` sichert alle Module mit eigenen Daten.

Ob ein Befehl geht, hängt von deinen Rechten ab.

## Alle Befehle {#alle}

`vos help` zeigt alle Befehle mit einer kurzen Erklärung, `vos-supervisor help` die für Module. Diese Hilfe und die Ausgaben der Befehle gibt es nur auf Englisch.
