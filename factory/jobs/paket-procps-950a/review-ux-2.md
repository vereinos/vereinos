# UX-Review Runde 2

## Befunde

1. [niedrig] `docs/hilfe/{de,en}/module.md`, Abschnitt „Starten, anhalten und sichern“ – Der zusammengefasste Listenpunkt **Sichern** trägt jetzt zwei Themen (Einzelsicherung und Alle-Module-Sichern) in einem Absatz, getrennt nur durch ein Semikolon bzw. einen neuen Satz mit fett gesetztem Stichwort. Für ungeübte Leser auf dem Handy ist das etwas dichter als die vorherige Zwei-Punkte-Lösung, aber noch gut lesbar, weil **Alle Module sichern** fett hervorgehoben bleibt und als eigener Satz beginnt. Kein Informationsverlust. → Keine Änderung nötig, bei künftigen Kürzungen aber nicht noch mehr in diesen einen Punkt packen.

## Weitere Prüfung
- „Supervisor verbinden“: Die drei Befehle (`systemctl status vos-supervisor`, `sudo systemctl start vos-supervisor`, `sudo vos-core config get supervisor_socket`) stehen wieder als eigener Codeblock mit je einem Befehl pro Zeile – gut kopierbar, der aus Runde 1 bemängelte Rückschritt ist behoben. Die Erklärung direkt danach („Der erste … sonst startet ihn der zweite … Der dritte …“) ordnet jeden Befehl eindeutig zu, nichts geht verloren gegenüber der ursprünglichen Fassung. Der bestehende Verweis „Im Block darunter läuft der zweite Befehl“ bezieht sich weiterhin klar auf den direkt folgenden Einrichtungsblock (4 Zeilen) und wird durch den neuen Prüfblock darüber nicht missverständlich, da „im Block darunter“ ausdrücklich auf das unmittelbar Folgende zeigt.
- „Anmeldung einrichten“: Der wiederhergestellte Satz „VereinOS muss dafür nicht neu starten“ / „VereinOS does not need a restart for that“ sitzt sauber im Satzfluss nach „siehe [Nach dem Installieren]“ und gibt die in Runde 1 vermisste Beruhigung zurück, ohne den Rest des Satzes zu verändern.
- de und en sind in allen drei Stellen inhaltlich und strukturell identisch (gleiche Befehle, gleiche Dreiteilung der Erklärung, gleiche Satzstellung des wiederhergestellten Satzes, gleiche Zusammenfassung des Sichern-Punkts). Keine Bedeutungsabweichung gefunden.
- Alle neun Abschnitts-Anker sind unverändert vorhanden, die Oberfläche verlinkt sie weiter korrekt.
- CLI/Assistent/Zustände: Die Änderung betrifft weiterhin nur Hilfetexte (keine neuen CLI-Ausgaben, keine Assistenten-Schritte, keine neuen Zustände leer/lädt/Fehler/ohne Rechte/ohne KI) – dort nichts zu prüfen.
- Die Abweichung von AK 5 (60 statt höchstens 55 Zeilen, laut `build.md` für Runde 2 ausdrücklich bis 60 erlaubt) ist kein UX-Problem für sich: Die Seite bleibt klar gegliedert, keine Überschrift oder Leerzeile wurde zu diesem Zweck geopfert.

Urteil: OK
