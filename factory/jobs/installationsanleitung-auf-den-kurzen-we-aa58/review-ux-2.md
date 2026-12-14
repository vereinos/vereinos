# UX-Review Runde 2

Geprüft: Nacharbeit 4ee96cf1c gegen review-ux-1.md (README.md, docs/installation.md), aus Sicht einer Vereinsleitung an der Server-Konsole.

Anker geprüft, alle gültig: #kurzer-weg, #fragen-im-terminal (neu, H3), #fehlersuche, #installation-auf-debian-13 (H1), #was-der-kurze-weg-weniger-schützt (neu, H4, Umlaut wie bei GitHub), #selbst-prüfen-ausführlicher-weg, #was-installsh-tut, #hinter-apache-oder-nginx, #signatur-prüfen. Die alten Verweise auf „Kurzer Weg, Fragen im Terminal“ sind auf den neuen Anker umgestellt. Inhaltlich gegen das Skript geprüft: „Einmal-Code 60 Minuten“ stimmt (install.sh), „Enter prüft noch einmal“ stimmt, Aufräumen auch nach Abbruch stimmt (trap in get.sh).

## Stand der Befunde aus Runde 1

1. Fertig-Satz: erledigt. „Fertig ist es, wenn am Ende die Adresse und der Einmal-Code stehen“ steht fett direkt nach „Was du siehst“. Technik liegt unter „Für Technik-Interessierte“.
2. Deutsch/Englisch und „Nothing was changed“: erledigt. Hinweis auf beide Sprachen, Zeilen mit deutscher Bedeutung, eigener Absatz „Wenn etwas nicht klappt“ mit Entwarnung, Handlung und Kontakt.
3. Fenster offen lassen, `verein.example` als eigene Domain, Wartezeit bei DNS: erledigt (Schritte 2 bis 4).
4. Voraussetzungen: erledigt. Drei Laienpunkte vorn (Server, Domain, Administrator „root“ erklärt), Technik in „Technische Voraussetzungen“. „Ohne Domain“ ist als Test eingeordnet.
5. Ein Befehl: erledigt. Nur der kurze Befehl im Laienteil, die gehärtete Fassung steht im Technikteil. README und Anleitung nennen denselben Befehl.
6. README erklärt root und DNS-Einträge: erledigt.
7. Doppelte Versionsnennung: im README erledigt (eine Nennung im Installationsabschnitt, „dem ersten veröffentlichten“, Hinweis auf Releases). Siehe Befund 2.
8. `sudo: not found`: erledigt.
9. Anker bei „Ohne Domain“: erledigt.
10. Verbindungsabbruch und Wiederholbarkeit: erledigt, samt `dpkg --configure -a`.

## Befunde

1. [niedrig] docs/installation.md, Voraussetzungen, Punkt „Eine eigene Domain“ – „über einen Tunnel von deinem Rechner aus“ ist für Laien unverständlich und lenkt vom Hauptweg ab. → Kürzen: „Zum Ausprobieren geht es auch ohne Domain (nur für Techniker, siehe …)“.
2. [niedrig] README.md, „Schon da“ – nennt Release 2026.12.5 weiterhin; im Abschnitt Installation steht es zusätzlich im Befehl und in „dem ersten veröffentlichten“. Das ist nur noch eine leichte Wiederholung, kein Widerspruch. → Kann bleiben.
3. [niedrig] docs/installation.md, „Fragen im Terminal“ – die Domain-Frage ist sehr ausführlich (www, dreimal, ungültige Eingabe). Eine Vereinsleitung braucht nur „Domain eintippen, z. B. verein.de“. → Optional die Randfälle in „Für Technik-Interessierte“ verschieben.
4. [niedrig] docs/installation.md, Schritt 4 – der Verweis „Schritt 3 und 4 oben“ führt zum Seitenanfang, nicht zur Stelle. → Optional umformulieren („die Schritte 3 und 4 der Liste am Seitenanfang“).

Neue Verwirrung durch die Nacharbeit: keine. Die Reihenfolge Fertig-Satz, Wenn etwas nicht klappt, Fragen, Technik trägt den Laien durch den Ablauf.

Urteil: OK
