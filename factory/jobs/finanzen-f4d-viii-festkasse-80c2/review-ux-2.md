# UX-Review Runde 2

Angesehen: Fotos 01, 06, 08 (mobile-hell, 360 px), Diff a54d76b2 (de.json, en.json, Hilfe de/en Festkasse und Freigaben, close-box-dialog.tsx, approvals.tsx), `mineText` in de.json. Die en-Texte wurden gelesen, nicht Wort für Wort verglichen.

## Zu den Punkten
1. Adressat der Fehlertexte: behoben. `cash_box_changed`, `not_counted`, `count_stale`, `count_new_year`, `target_counted`, `year_closed`, `invalid` (Schließen und Öffnen), de+en: "Lehne den Antrag ab oder bitte die beantragende Person, ihn zurückzuziehen, neu zu zählen und neu zu beantragen." Dazu überall "Nichts ist gebucht, die Freigabe bleibt offen". Die eigene Karte (`mineText`, Schließen) behält "ziehe den Antrag zurück, zähle neu und beantrage neu". Hilfe "Freigaben" nennt jetzt die zweite Person als Adressatin. Foto 08: roter Hinweis liest sich für die entscheidende Person klar und sagt, was zu tun ist.
2. Schließen-Dialog (Foto 06): erster Absatz "Nach der Bestätigung wird der gezählte Bestand von 20,00 € am 01.12.2026 auf K1 · Girokonto zurückgebucht und die Kasse deaktiviert." Gut. Der Hinweis ist auf 8 Zeilen gekürzt und nennt die Vorwarnung "Wird vorher auf ihr gebucht oder neu gezählt, gilt der Antrag nicht mehr." Knopf "Schließen beantragen" ist grün, nicht mehr rot. Gut; "Abbrechen" und "Wie schließe ich eine Kasse?" sind erreichbar.
3. Hilfe `#vier-augen` (de/en): Die Aufzählung (Zwei Personen / Vor Ort / Zweite Person fehlt / Bis zur Bestätigung / Noch nicht geschützt) ist kurz, sachlich und belehrt nicht. Antrag vor dem Fest, Ausweg über die Administration mit Link, "Noch nicht geschützt ... Das kommt mit einem eigenen Schritt" ohne Termin. Ehrlich und verständlich. Genehmigt.
4. Karte "Festkasse öffnen": "eine neue Barkasse, in der am Ende nur gezählt wird" statt "offene Ladenkasse". Gut. Namenszeile jetzt wie die anderen Zeilen.
5. Nicht übernommener Punkt (Hinweis über den Knöpfen wiederholen): Begründung trägt. Foto 01 zeigt den Hinweis am Dialoganfang vollständig, der Knopf heißt selbst "Öffnen beantragen", und eine Wiederholung verlängerte den Dialog auf dem Handy. Akzeptiert.

## Befunde
1. [niedrig] Öffnen-Dialog (Foto 01), Einleitung – Dort steht noch "(offene Ladenkasse)" in Klammern, genau der Jargon, den die Karte jetzt nicht mehr hat. → Klammer streichen oder gleich wie die Karte formulieren ("eine Barkasse, in der am Ende nur gezählt wird").
2. [niedrig] Hilfe `#vier-augen`, Punkt "Zweite Person fehlt" – "die Administration im Kern": "Kern" ist Fachjargon für ehrenamtliche Vorstände. → "die Administration des Systems" oder wie in den übrigen Hilfetexten benennen.
3. [niedrig] Wartemeldung nach dem Antrag – nennt nicht, wer bestätigen darf (UX 4 aus Runde 1, vom Builder unter "Offen für später" geführt). → Fürs Backlog.
4. [niedrig] Foto 01, Vier-Augen-Hinweis im Öffnen-Dialog – 10 Zeilen, deutlich länger als der gekürzte Hinweis im Schließen-Dialog (8 Zeilen). → Bei Gelegenheit ähnlich kürzen ("Eine zweite Person muss binnen 7 Tagen bestätigen, erst dann wird die Kasse angelegt und das Wechselgeld umgebucht.").

Alle Befunde niedrig, fürs Backlog. Keine neuen Befunde ab "mittel".

Urteil: OK
