# Entscheidungen für das übernächste Release (Gruppe B)

> Zum Durchgehen nach dem Release 2026.12.0 (Maintainer 2026-12-07). Vorbereitet beim Aufräumen am 2026-12-07.

Stand 2026-12-07. Jede Entscheidung hat eine Frage, Optionen zum Ankreuzen und eine Empfehlung. Die Empfehlungen sind fachliche Vorschläge der Fabrik, keine Rechts- oder Steuerberatung; wo „Steuerberatung“ steht, sollte eine fachkundige Person den Punkt bestätigen. Quellen: `factory/backlog.md` („Noch offen beim Maintainer“ und „Späteres Release“), `factory/ideen.md`, die Konzepte unter `docs/` und die Sammeljobs vom 2026-12-04 bis 2026-12-07.

## Finanzen

### F1 Barkasse mit Bestand 0 (R3-h, aus F3a-ii)

**Frage:** Soll eine aktive Barkasse mit Einzelaufzeichnung, deren Bestand 0 ist, weiter alle 31 Tage ans Zählen erinnern?

- [ ] A: Ja, wie heute (R3-h vom 2026-11-27 bleibt unverändert).
- [ ] B: Nein, bei Bestand 0 ohne Buchung seit der letzten Zählung keine Erinnerung. **(Empfehlung)**
- [ ] C: Erinnerung bei Bestand 0 nur noch einmal je Quartal.

**Begründung:** Eine leere Kasse ohne Bewegung hat nichts zu zählen; die Erinnerung stumpft sonst gegen die wichtigen Erinnerungen ab. Die Regel „eine leere Kasse ohne Buchungen bekommt keine“ gibt es schon für neue Kassen, B setzt sie nur fort. Die Jahresend-Erinnerung (ab 27.12., nur Kassen mit Bestand) bleibt unberührt.

### F2 Geprüft-Stand auf /closing ohne Prüfrecht (F4c-iv)

**Frage:** Soll die Abschlussseite `/closing` den Geprüft-Stand (Prüfvermerk mit Datum) auch Personen ohne Prüfrecht zeigen?

- [ ] A: Ja, nur „geprüft am …“ ohne Inhalt des Prüfberichts (braucht `audited_on` in der Antwort). **(Empfehlung)**
- [ ] B: Nein, wie heute nur mit Prüfrecht.

**Begründung:** Wer abschließen oder lesen darf, muss wissen, ob ein Jahr schon geprüft ist (z. B. vor einem Wiederöffnungs-Antrag). Ein Datum ohne Namen und ohne Befunde ist keine neue personenbezogene Sichtbarkeit.

### F3 Abgabe Teilkasse → Hauptkasse über die Bereichsgrenze (F3b)

**Frage:** Soll eine Teilkasse Geld an die Hauptkasse abgeben können, wenn beide verschiedenen Bereichen zugeordnet sind?

- [ ] A: Ja, als Umbuchung zwischen Konten; die Bereiche ändern sich dabei nicht, weil Umbuchungen keine Einnahme oder Ausgabe sind. **(Empfehlung, nach Bestätigung durch die Steuerberatung)**
- [ ] B: Nein, die Teilkassenführung bittet die Kassenwartin, die Umbuchung selbst zu buchen (wie heute).
- [ ] C: Ja, aber nur mit Vier-Augen-Freigabe.

**Begründung:** Abgaben von Theke oder Abteilungskasse an die Hauptkasse sind Alltag. Eine Umbuchung verschiebt nur Bestand zwischen Konten; die Zuordnung zu Bereichen hängt an Einnahmen und Ausgaben. Weil die Buchungsregel neu ist, sollte eine fachkundige Person das kurz bestätigen.

### F4 Zeuge der Zählung (F3a-iii, R3-k)

**Frage:** Soll eine zweite Person eine Zählung in ihrer eigenen Sitzung als Zeuge bestätigen können?

- [ ] A: Ja, optional je Kasse, wie in der Backlog-Zeile beschrieben.
- [ ] B: Nein, zurückstellen; die Vier-Augen-Freigabe der Zählung (F4d-vii) deckt die zweite Person schon ab. **(Empfehlung)**

**Begründung:** Mit F4d-vii bestätigt bereits eine zweite Person die Zählung, bevor sie wirkt. Ein zusätzlicher Zeuge brächte ein zweites, ähnliches Verfahren und neue personenbezogene Daten (`witness_sub`) ohne klaren Mehrwert.

### F5 Rechte der anfragenden Person beim Bestätigen (Vier-Augen)

**Frage:** Soll das Modul beim Bestätigen einer Freigabe prüfen, ob die Person, die sie beantragt hat, ihre Rechte noch hat?

- [ ] A: Ja, der Kern liefert dafür die Rechte fremder Konten (neue Kern-Schnittstelle, neue Sichtbarkeit).
- [ ] B: Nur prüfen, ob das Konto der anfragenden Person noch aktiv ist.
- [ ] C: Nein; Anträge verfallen nach 7 Tagen, und die bestätigende Person sieht, wer beantragt hat. Ein Satz in der Hilfe genügt. **(Empfehlung)**

**Begründung:** Das Zeitfenster ist kurz und die zweite Person prüft ohnehin den Inhalt. Option A öffnet Rechte-Daten fremder Konten für ein Modul, das widerspricht der Modulgrenze und der Datensparsamkeit.

### F6 Planvorschlag aus dem Ist des Vorjahres (F5-v)

**Frage:** Soll der Haushaltsplan einen Vorschlag aus den Ist-Zahlen des Vorjahres anbieten?

- [ ] A: Ja, nur als Entwurf mit Hinweis „Vorschlag aus dem Ist des Vorjahres – bitte prüfen“. **(Empfehlung)**
- [ ] B: Nein, die Übernahme des Vorjahresplans (F5-iv) reicht.

**Begründung:** Viele Vereine planen „wie letztes Jahr, nur echt“. Als Entwurf ändert der Vorschlag nichts Beschlossenes und braucht keine neue Rechtsfrage.

### F7 Orientierungswert für die freie Rücklage (F6-v, R8-b Option 2)

**Frage:** Soll das Modul „⅓ des Überschusses der Vermögensverwaltung = x €“ als Orientierung neben dem Hinweis `free_cap` anzeigen?

- [ ] A: Nur der Hinweistext wie heute (Option 1). **(Empfehlung)**
- [ ] B: Zusätzlich der Orientierungswert (Option 2).
- [ ] C: Grenze rechnen und Zuführung sperren (Option 3).

**Begründung:** Die Höchstgrenze besteht aus zwei Teilen; den zweiten Teil („10 % der übrigen zeitnah zu verwendenden Mittel“) kann das Modul aus der Einnahmen-Überschuss-Rechnung nicht sicher ableiten. Ein halber Wert sieht wie die ganze Grenze aus und kann zu falschen Zuführungen verleiten.

### F8 Kontoabgleich: Hinweise zu Kontoauszug und E-Rechnung (F7a/F7b, R14)

**Frage:** Reichen Hinweistexte, dass Kontoauszug und elektronisch empfangene Rechnungen außerhalb von VereinOS revisionssicher aufbewahrt werden müssen?

- [ ] A: Ja, Hinweistexte wie im Konzept; VereinOS speichert die Auszüge nicht als Beleg. **(Empfehlung)**
- [ ] B: Nein, VereinOS soll Auszüge und E-Rechnungen selbst revisionssicher archivieren.

**Begründung:** Ein revisionssicheres Archiv ist ein eigenes, großes Vorhaben mit eigener Haftung. Der Kontoabgleich (F7a/F7b, Vorarbeit X2 in Gruppe A) bringt den Nutzen auch ohne Archiv.

### F9 Gleiche Spaltenbreiten im Druck der Soll-Ist-Tabellen

**Frage:** Darf sich das Druckbild ändern, damit alle Soll-Ist-Tabellen eines Berichts gleich breite Spalten haben (`table-layout: fixed`)?

- [ ] A: Ja. **(Empfehlung)**
- [ ] B: Nein, Druck bleibt wie heute.

**Begründung:** Gleiche Spalten lassen sich auf Papier Bereich für Bereich vergleichen; das hilft bei der Mitgliederversammlung. Inhalte ändern sich nicht.

### F10 Kassenbericht auf dem Handy (360 px)

**Frage:** Wie soll der Kassenbericht am schmalen Bildschirm aussehen, damit der Endbestand nicht aus dem Bild läuft?

- [ ] A: Kartenansicht je Konto mit beschrifteten Werten, Endbestand hervorgehoben (Vorschlag aus dem UI-Review). **(Empfehlung)**
- [ ] B: Tabelle bleibt, letzte Spalte klebt rechts (sticky).
- [ ] C: Zugänge/Abgänge am Handy ausblenden.

**Begründung:** Die Karten zeigen alle Werte ohne waagerechtes Scrollen und passen zum Muster, das Imkerei (Jahresbilanz) und die Rücklagen in Finanzen schon nutzen. C versteckt Zahlen, die die Kassenprüfung braucht.

## Beiträge

### B1 Storno einer falsch erfassten Zahlung

**Frage:** Wie soll eine versehentlich erfasste Zahlung rückgängig gemacht werden?

- [ ] A: Echtes Storno: Umbau der Tabelle `payments`, Gegenbuchung im Feed an die Vereinskasse (mindert die Einnahme statt eine Ausgabe zu erzeugen). **(Empfehlung)**
- [ ] B: Storno nur, solange die Finanzen die Zahlung noch nicht übernommen haben; danach Erstattung.
- [ ] C: Wie heute nur über eine Erstattung, dazu ein Hinweis in der Hilfe.

**Begründung:** Heute blähen Fehlbuchungen Einnahmen und Ausgaben im Kassenbericht auf; das ist eine falsche Darstellung. Ein Storno mit Gegeneintrag ist der übliche, nachvollziehbare Weg und passt zu Finanzen (Storno mit Gegenbuchung).

### B2 Erinnerung und Vorabankündigung per E-Mail (B7, R9)

**Frage:** Wie weit sollen Zahlungserinnerungen gehen?

- [ ] A: Nur freundliche Erinnerung ohne Verzugszinsen und ohne Rechtsfolgen; Mustertext im Assistenten. **(Empfehlung)**
- [ ] B: Erinnerung plus Mahnstufe mit Satzungshinweis (Ausschluss), Text frei einstellbar.

**Begründung:** Verzug und Ausschluss richten sich nach der Satzung des Vereins und gehören in die Hand des Vorstands. Eine freundliche Erinnerung deckt den häufigsten Fall ab und hat kein rechtliches Risiko.

### B3 DATEV-Buchungsstapel für Beiträge (B6-iii, R10)

**Frage:** Soll Beiträge einen eigenen DATEV-Export der Abrechnung je Abteilung bekommen?

- [ ] A: Ja, nach Muster Imkerei 3e-iii mit vorbelegten Konten „bitte prüfen“.
- [ ] B: Ja, aber ohne vorbelegte Konten; der Verein trägt sie ein.
- [ ] C: Zurückstellen; Beiträge laufen über den Feed in die Finanzen, ein DATEV-Weg gehört dorthin. **(Empfehlung)**

**Begründung:** Vereine mit dem Finanzen-Modul buchen Beiträge schon dort. Ein zweiter DATEV-Weg doppelt die Pflege von Konten und kann zu doppelter Erfassung beim Steuerbüro führen.

## Spenden und Kassenprüfung

### S1 Prüfprotokoll der Spenden für die Kassenprüfung lesbar machen

**Frage:** Soll die Kassenprüfung das Prüfprotokoll von Spenden lesen können, wie es das Verarbeitungsverzeichnis als Zweck nennt?

- [ ] A: Ja, eigene Leseroute nur mit dem Prüfrecht: Aktion, Zeit, Nummer; die handelnde Person nur als Rolle bzw. Kontoname, keine Spenderdaten. **(Empfehlung)**
- [ ] B: Nein; das Verzeichnis wird angepasst und nennt als Zweck nur noch Auskunft und Nachweis gegenüber Behörden.

**Begründung:** Die Prüfung soll nachvollziehen können, wer wann Bestätigungen ausgestellt, ersetzt oder widerrufen hat. Mit A stimmt das Verzeichnis wieder mit dem Code überein, ohne neue Spenderdaten zu zeigen. Sinnvoll zusammen mit S2.

### S2 Engeres Prüfrecht in Spenden und Beiträge

**Frage:** Sollen Kassenprüferinnen in Spenden und Beiträge weniger sehen als heute (nur Summen und Nummernlisten, keine Sachspenden-Details, Ermäßigungsarten oder Mandatsdetails)?

- [ ] A: Ja, eigenes Prüfrecht mit eingeschränkter Sicht in beiden Modulen. **(Empfehlung)**
- [ ] B: Nein, Prüfer sehen weiter, was das Leserecht zeigt.

**Begründung:** Datensparsamkeit ist eine Leitplanke von VereinOS. Für die Prüfung genügen Summen, Nummernlisten und Stichproben; Ermäßigungsarten können Rückschlüsse auf persönliche Verhältnisse zulassen.

### S3 Aufwandsspende (S6, EA3, R6)

**Frage:** Gelten die zwei offenen Lesarten aus R6: Fälligkeit = Einreichung, frühestens Ende des Abrechnungszeitraums; und zählt der Verzicht auf eine Vergütung gegen den Freibetrag der Person?

- [ ] A: Beide Lesarten wie im Konzept (vorsichtig: Verzicht zählt gegen den Freibetrag), nach Bestätigung durch die Steuerberatung. **(Empfehlung)**
- [ ] B: Andere Lesart nach Steuerberatung (bitte notieren).
- [ ] C: Aufwandsspende ganz zurückstellen.

**Begründung:** Die vorsichtige Lesart schützt den Verein vor zu hohen Bestätigungen (Haftung nach § 10b Abs. 4 EStG, R14 im Spenden-Konzept). Weil Fehler hier Haftung auslösen, ist eine fachkundige Bestätigung vor dem Bau sinnvoll.

## Ehrenamt

### E1 Umfang des Ehrenamt-Pakets im übernächsten Release

**Frage:** Wie viel vom Ehrenamt-Paket (X1b, EA1a bis EA7, S6) soll ins übernächste Release?

- [ ] A: Erste Etappe „Abrechnen und Auszahlen“: X1b, EA1a–EA1d, EA2, EA4a, EA4b; Verzicht/Aufwandsspende (EA3, S6, EA4c), SEPA-Datei (EA5), Mail (EA6) und Feed (EA7) später. **(Empfehlung)**
- [ ] B: Das ganze Paket.
- [ ] C: Ehrenamt erst nach dem Kontoabgleich in den Finanzen (F7a/F7b).

**Begründung:** Abrechnungen von Übungsleitern sind für viele Vereine regelmäßige Arbeit; die erste Etappe bringt diesen Nutzen schon. Verzicht und Aufwandsspende hängen an R6 und an der Haftung und können warten. Das hält den Release-Umfang beherrschbar.

### E2 Hinweis zur Vorstandsvergütung (R5, EA1a)

**Frage:** Welchen Hinweis zeigt der Einrichtungs-Assistent zur Vergütung des Vorstands?

- [ ] A: Hinweis wie im Konzept, mit Haftungsgrenze § 31a BGB (3.300 € ab 2026) – erst nach Prüfung des Gesetzeswortlauts.
- [ ] B: Hinweis ohne Betrag: „Vorstandsvergütung nur, wenn die Satzung sie erlaubt (§ 27 Abs. 3 BGB).“ **(Empfehlung)**

**Begründung:** Der Betrag in § 31a BGB ist laut Konzept nicht im Wortlaut geprüft. Ein Hinweis ohne Betrag ist richtig, auch wenn sich die Grenze ändert, und braucht keine jährliche Pflege.

### E3 Aufbewahrung der Doppel und Belege (R13, EA1a, gilt auch für Spenden)

**Frage:** Wie lange bewahrt VereinOS Doppel von Zuwendungsbestätigungen und Belege des Ehrenamts auf?

- [ ] A: Wie heute: Doppel 10 Jahre, übrige Belege 8 Jahre (E3 vom 2026-11-24).
- [ ] B: Alles 8 Jahre (§ 147 AO nach BEG IV), sobald die Steuerberatung das bestätigt; vorher A. **(Empfehlung)**
- [ ] C: Frist je Verein einstellbar.

**Begründung:** Die 10 Jahre waren eine Vorsichtsentscheidung zulasten der Datensparsamkeit. Ist 8 Jahre ausreichend, sollte VereinOS nicht länger speichern. Eine einstellbare Frist verschiebt die Rechtsfrage auf jeden einzelnen Verein.

### E4 Pauschalen, Fahrtkosten und Lohn-Hinweis (R1, R2, R4, R10, EA1b)

**Frage:** Werden die Werte und Regeln aus dem Konzept freigegeben (Übungsleiterpauschale 3.300 €, Ehrenamtspauschale 960 € ab 2026, Fahrtkosten 0,30 €/km Pkw und 0,20 €/km Motorrad, Hinweis „nicht steuerfrei – Lohn/Minijob prüfen“ über den Pauschalen)?

- [ ] A: Ja, nach Abgleich mit dem Gesetzestext bzw. durch die Steuerberatung. **(Empfehlung)**
- [ ] B: Werte nicht fest im Code, sondern je Jahr in den Einstellungen.

**Begründung:** Feste Konstanten je Jahr mit `409 allowance_year_unknown` verhindern stille Fehler; B verlagert die Prüfung auf jeden Verein und lädt zu Tippfehlern ein.

### E5 SEPA-Überweisungsdatei (EA5, R12)

**Frage:** Soll Ehrenamt später eine SEPA-Überweisungsdatei (pain.001) erzeugen?

- [ ] A: Ja, aber erst nach einem Upload-Test bei zwei bis drei Banken, wie bei der Lastschrift. **(Empfehlung)**
- [ ] B: Nein, die Überweisungsliste zum Abtippen reicht.

**Begründung:** Die Datei spart bei vielen Auszahlungen Zeit und Tippfehler bei IBANs. Ohne Banktest besteht das Risiko, dass Banken die Datei ablehnen.

## Kern, Katalog und Oberfläche

### K1 Seite „Meine Rechte“

**Frage:** Darf jede Person auf einer eigenen Seite ihre Rollen, Gruppen und Rechte mit Herkunft sehen, auch ohne `core.roles.read`/`core.groups.read`?

- [ ] A: Ja, nur die eigenen Rollen und Gruppen mit Namen (neue Antwort von `/me/rights`). **(Empfehlung)**
- [ ] B: Nur die Rechte ohne Herkunft.
- [ ] C: Nicht bauen.

**Begründung:** Es sind eigene Daten, die die Person ohnehin per Auskunft (Art. 15 DSGVO) bekommen könnte. Gruppennamen können besondere Kategorien berühren (Art. 9), deshalb streng nur die eigenen.

### K2 Katalog-Format 2 und Pakete (Deployment, K-F2a bis K-F2c)

**Frage:** Wie soll der Katalog künftig mit Modulen umgehen, die einen neueren Kern brauchen, und wie kommen Pakete hinzu?

- [ ] A: Format 2 mit `requires.core` je Modul; ein Supervisor lehnt nur den einzelnen unverträglichen Eintrag ab; Pakete in einer eigenen, signierten Datei `vereinos-packages.json`. Alles in einem Formatschritt. **(Empfehlung)**
- [ ] B: Nur `requires.core`, unverträglicher Katalog wird als Ganzes abgelehnt.
- [ ] C: Format 1 bleibt; Kompatibilität nur über die Release-Notizen.

**Begründung:** Ein Formatschritt statt zwei schont ältere Installationen. Das Überspringen eines einzelnen Eintrags schwächt die Signatur nicht, weil die Katalogdatei als Ganzes signiert bleibt. Ein ganz abgelehnter Katalog würde Vereine von allen Updates abschneiden.

### K3 Wortlaut „Vereinsverwaltung“ (modulübergreifend)

**Frage:** Welche Wörter gelten in Kern und Modulen?

- [ ] A: Der Bereich heißt „Verwaltung“, die Seite mit den Vereinsdaten „Vereinseinstellungen“ (en „club settings“); „Vereinsverwaltung“ und „Administration“ entfallen. **(Empfehlung)**
- [ ] B: Überall „Vereinsverwaltung“.

**Begründung:** Der Kern nutzt schon „Verwaltung → System“ und „Vereinseinstellungen“. A deckt die Backlog-Zeile und die zwei Wortlaut-Zeilen in `ideen.md` mit einer Entscheidung ab.

### K4 60-Zeilen-Grenze der Hilfeseiten

**Frage:** Wie geht es mit vollen Hilfeseiten weiter, bei denen Builder Absätze zu sehr langen Zeilen zusammenziehen?

- [ ] A: Grenze bleibt; volle Seiten werden in Unterseiten geteilt, und eine Zeile darf höchstens z. B. 600 Zeichen haben. **(Empfehlung)**
- [ ] B: Grenze auf 100 Zeilen anheben.
- [ ] C: Grenze abschaffen.

**Begründung:** Die Grenze soll kurze Seiten erzwingen; zusammengezogene Zeilen mit bis zu 1.790 Zeichen umgehen sie und sind schwerer zu lesen. Eine Zeichengrenze je Zeile schließt diese Lücke.

## Imkerei

### I1 Bestandsbuch: § 8 TAMG, Tierarzt, Korrekturen (Mensch-Prüfpunkt)

**Frage:** Genügt das Bestandsbuch den Anforderungen, und wie werden Korrekturen geführt?

- [ ] A: Eine fachkundige Person prüft § 8 TAMG bzw. die Tierarzneimittel-Nachweisverordnung gegen Art. 108 Abs. 2 VO (EU) 2019/6; danach Tierarzt-Feld bei verschreibungspflichtigen Mitteln nur, wenn verlangt; Korrekturen künftig als Storno statt Löschen. **(Empfehlung)**
- [ ] B: Bestandsbuch bleibt wie heute; Hinweis in README und Hilfe, dass die Prüfung offen ist.

**Begründung:** Ein Nachweisbuch, in dem gelöscht werden kann, ist bei einer Kontrolle schwer zu erklären; Storno statt Löschen entspricht dem Vorgehen in den Finanzen. Die Rechtsprüfung muss ein Mensch machen.

## Fabrik

### FA1 Browserprüfung in Builder und Approver

**Frage:** Soll ein grüner `./scripts/browsercheck --flow …` für Jobs mit Oberfläche Pflicht werden (Änderung an `.claude/agents/`, braucht eine zweite Person)?

- [ ] A: Ja, sobald der sporadische axe-Befund in `imkerei/planung` (Gruppe A) behoben ist. **(Empfehlung)**
- [ ] B: Ja, sofort.
- [ ] C: Nein, bleibt freiwillig.

**Begründung:** Viele Kleinkram-Zeilen sind Befunde, die eine Browserprüfung früher gefunden hätte. Solange Volläufe aber sporadisch rot werden, würde eine Pflicht Jobs ohne echten Fehler blockieren.

## Merkposten ohne Entscheidung

- Banktest der Einzugsdatei vor dem ersten echten Einzug (Pflicht, kein Release-Blocker; Entscheidung vom 2026-12-02).
- Grenzwerte 2028 nachtragen, sobald sie beschlossen sind (F1d, steht in `ideen.md`).
- Abnahmen von Hand (Chat, Windows-PC) stehen in Gruppe A von `spaeter.neu.md`.
