# UX-Review Runde 2
Geprüft: Commit fc8be5f1 (web/finanzen, locales de, Hilfe de/en), Wortlaute in build.md (Stand Runde 2), Karte/Dialog in carry-correction.tsx.

## Prüfung der fünf Befunde aus Runde 1
1. Vormerkung geht verloren – behoben. `closing.carry.keep` steht sichtbar auf der Seite (nur wenn korrigierbar), der Dialogtext wiederholt es, die Hilfe hat einen eigenen „Wichtig“-Absatz mit dem Weg zurück („einfach noch einmal vormerken“).
2. Zahlenbeispiel/Folge – behoben. Jede Karte nennt mit den echten Beträgen: neuer Anfangsbestand, Betrag, Einnahme/Ausgabe, Datum, „So bleibt der Bestand am 1.1. gleich.“ Die Hilfe rechnet 500/520/20 € nachvollziehbar und richtig vor (Einnahme, weil der Anfangsbestand sinkt und der 1.1. gleich bleiben muss); der Gegenfall (Ausgabe) ist benannt.
3. Grund – behoben. Zwei Beispiele, ehrlicher Ausweg „Ursache nicht mehr feststellbar“, „ohne Namen“, Aufbewahrung 10 Jahre; der Server nimmt den Ausweg an (Test).
4. Nicht korrigierbare Fälle – behoben. Zwei getrennte Texte: negativ mit Betrag und Begründung, zu groß mit Höchstbetrag; beide mit konkretem Weg (Kassenbuch prüfen), Ansprechperson und Hinweis, dass der Abschluss danach geht. Falsche Kategorie-Richtung und Ladefehler der Kategorien sind eigens erklärt, der Knopf ist dann aus.
5. Hilfe als Textblock – behoben. Eigene Seite mit Abschnitten, Beispiel als Liste, fünf nummerierte Schritte, Grund-Liste, Fehlerfälle als Liste; de und en haben gleichen Aufbau (je 48 Zeilen), Absatzpaare in finanzen-abschluss wieder getrennt.

Verständlichkeit, Ehrlichkeit, Beratung: Texte sind in „du“-Ansprache, ohne Schuldzuweisung, ohne Rechtsberatung. Steuerliches wird nur als „klärst du bei Bedarf mit der Steuerberatung“ abgegeben; Endgültigkeit, Wiederöffnen (Antrag, zweite Person) und dass eine zweite Korrektur entstehen kann, sind offen gesagt. Das Häkchen trägt die Endgültigkeit selbst. Alle Texte laufen über i18n.

## Befunde
1. [niedrig] Hilfe finanzen-uebertragskorrektur.md, Schritt 3 und closing.carry.areaHint – „Bereich“ (ideell, Zweckbetrieb …) wird nicht erklärt; wer die Bereiche nicht kennt, bleibt unsicher, ob die Vorgabe passt → ein Halbsatz „(der Teil des Vereins, dem die Buchung zugeordnet wird, z. B. ideeller Bereich)“ oder Verweis auf die Hilfe zu Bereichen. Kein Hindernis, da die Vorgabe meist stimmt.
2. [niedrig] Hilfe, Abschnitt „Wenn es nicht geht“ – der Schlüssel `cash_difference` steht in Code-Schrift; für Laien Technik, aber hier nur in der Hilfe und hilfreich für Betreuer → belassen oder mit „(für die Person, die einrichtet)“ markieren.
3. [niedrig] closing.carry.notCorrectableLarge – „Der Endbestand oder der Unterschied ist größer als …“ sagt nicht, welcher von beiden; die Zahlen stehen auf der Karte, daher verkraftbar → optional den auslösenden Betrag nennen.
4. [niedrig] Hilfe, Abschnitt „Nach dem Abschluss“ – ein langer Absatz (ca. 7 Sätze) mit Zählhinweis, Buchungstext, Kassenbuch, Steuer und Berichten → bei Gelegenheit in eine kurze Aufzählung teilen; kein Blocker.
5. [niedrig] Ungeprüft – Fokusring des Häkchens im Dunkelthema (laut build.md nicht im Browser gesehen); nur Struktur per vitest. Bekannt, nicht neu.

Keine hohen oder mittleren Befunde. Zustände (leer, lädt, Fehler, ohne Recht, Kategorie fehlt/falsche Richtung, offline) sind bedacht; „Später/Jetzt nicht“ nicht anwendbar, da kein Assistent.

Urteil: OK
