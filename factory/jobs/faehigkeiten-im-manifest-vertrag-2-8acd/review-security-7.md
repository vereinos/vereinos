# Security-Review Runde 7

Zwei Aufgaben: Nachprüfung von `de0275b1e..4e3f34bc9` (nur Doku) und Prüfung dessen, was mit dem Zweig öffentlich wird. Gelesen, nichts auf einem echten Server ausgeführt.

## Befunde
1. [mittel] Selbsttests, Doku, Code-Kommentar, Bau-Bericht und eine Commit-Nachricht zum Service Worker – Zusammen beschreiben sie den Nachweis der Grenze ausführlicher als der bestätigte Absatz „Grenze beim Update“ in `docs/ingress.md`. Die Wirkung ist begrenzt (nur Seiten des eigenen Moduls, zeitlich befristet, das Modul muss schon installiert sein). Eingestuft als „mittel“, weil der Maintainer solche Stellen vor dem Push selbst sehen will. → Der Maintainer entscheidet vor dem Push: so veröffentlichen, bis zum Release mit der Abhilfe warten oder die Stellen kürzen. Die Fundstellen hat die Koordination einzeln bekommen.

## Ohne Befund geprüft
- **Doku-Diff:** Die 15 Sekunden der einmaligen Übernahme passen zum Code (`ModulesSlow`). Die Umgebung in Schritt 12.2 ist dieselbe wie in Schritt 13. Der Hinweis, den „next step“ nicht auszuführen, gilt nur für Schritt 13 und schwächt nichts ab. Die niedrigen Befunde aus Security-Review 6 und die Punkte 1 und 2 aus Code-Review 6 sind damit behoben.
- **Privates:** keine Fundstelle in den ausgewählten Job-Dateien, den neuen Zeilen von `factory/backlog.md` und `factory/board.json`, den Commit-Nachrichten und den neuen Zeilen des Zweigs. Namen und Module in den Tests sind erfunden. Der Probelauf von `factory/tools/archive` wählte vor dieser Datei 7 Dateien und meldete keine Treffer. In den Commit-Nachrichten meldet `fab scan` nur die übliche noreply-Adresse der Co-Autor-Zeile.
- **Stand der Veröffentlichung:** Der Zweig liegt noch nicht auf GitHub. Änderungen an Dateien und Commit-Nachrichten sind also noch ohne `--force` möglich.

Urteil: ÄNDERUNGEN
