# Nachprüfung der automatisch gemergten Jobs in Themenpaketen

> **Überholt (Stand 2026-12-08):** Die Pakete dieser Datei hat der Maintainer bis 2026-12-08 abgearbeitet. Was noch offen ist, steht im Abschnitt „Nachträglich prüfen“ in [`backlog.md`](backlog.md); die aktuelle Zusammenstellung steht in [`nachpruefung-2026-12.md`](nachpruefung-2026-12.md).

Stand: 2026-12-02. Quelle: Abschnitt „Nachträglich prüfen“ in `factory/backlog.md`.

In der Quelle stehen **317 offene Zeilen**. Diese Datei ordnet sie in **12 Pakete**. Jede Zeile steht in genau einem Paket. Passt eine Zeile zu mehreren Themen, steht sie im Paket mit dem höheren Risiko.

So ist die Datei gedacht:

- Die Pakete sind nach Risiko sortiert, das höchste zuerst.
- Der Maintainer entscheidet je Paket: **pauschal abhaken**, **Stichprobe** oder **einzeln prüfen**. Die Empfehlung im Paket ist nur ein Vorschlag.
- „Die wichtigsten Punkte“ nennen die Zeilen, in denen eine fachliche Entscheidung steckt. Wer nur diese Punkte liest und bestätigt, hat die Stichprobe gemacht.
- Die vollständige Liste am Ende jedes Pakets nennt Titel und Merge-Commit jeder Zeile. Abgehakt wird weiterhin im Backlog; diese Datei ändert das Backlog nicht.
- Alle Aussagen stützen sich nur auf den Text der Zeilen im Backlog. Der Code wurde für diese Datei nicht erneut gelesen.
- Alle Jobs hatten vor dem Merge ein Security-Review und ein Code-Review mit dem Urteil „OK“. Die Nachprüfung fragt deshalb vor allem: Ist die getroffene Regel die, die der Verein will?

## Übersicht

| Nr. | Paket | Zeilen | Empfehlung |
|---|---|---|---|
| 1 | Kasse: Vier-Augen-Freigaben und Teilkassen (Modul Finanzen) | 13 | einzeln prüfen |
| 2 | Beiträge: Lastschrift, Mandate und Sollstellung | 19 | Stichprobe von 8 genannten Zeilen, dazu der Banktest |
| 3 | Kern: Rechte, Rollen, Gruppen, Gastkonten und was Module sehen dürfen | 44 | Stichprobe von 8 genannten Zeilen; die offenen Handprüfungen auf der Test-VM ersetzen den Rest |
| 4 | Anmeldung, Sitzungen, Schlüssel und die Grenze zwischen Kern und Modul | 14 | Stichprobe von 6 genannten Zeilen |
| 5 | Betrieb: Paket, Backup, Modul-Updates, Transport, Web-Terminal und Lieferkette | 40 | Stichprobe: die 8 genannten Zeilen lesen und die offenen Handprüfungen auf der Test-VM abarbeiten; den Rest pauschal abhaken |
| 6 | Spenden: Zuwendungsbestätigungen und Spenderdaten | 18 | Stichprobe von 7 genannten Zeilen |
| 7 | Vereinskasse: Buchführung, Jahresabschluss, Kassenprüfung und Eingangskorb (Modul Finanzen) | 39 | Stichprobe von 8 genannten Zeilen, den Rest pauschal abhaken |
| 8 | Daten an Dritte: Mail, Push, KI-Gateway und Anbindung von KI-Anwendungen | 15 | Stichprobe von 7 genannten Zeilen, dazu die Proben mit einem echten Postfach |
| 9 | Datenschutz: Auskunft, Löschung, Verarbeitungsverzeichnis, Import und Export | 25 | Stichprobe von 8 genannten Zeilen |
| 10 | Imkerei: Bestandsbuch, Verkauf, Daten im Browser und Kartendienste | 64 | Stichprobe von 8 genannten Zeilen, den Rest pauschal abhaken |
| 11 | Chat | 10 | pauschal abhaken, nachdem die 3 genannten Punkte zur Kenntnis genommen sind |
| 12 | Werkzeuge, Tests, Übersetzungs-Prüfung und gemeinsame Oberflächen-Bausteine | 16 | pauschal abhaken |
| | **Summe** | **317** | |

## Paket 1: Kasse: Vier-Augen-Freigaben und Teilkassen (Modul Finanzen) (13 Zeilen)

Hier wurde festgelegt, welche Handlungen in der Vereinskasse eine zweite Person bestätigen muss, wer bestätigen darf und was ohne Freigabe erlaubt bleibt. Dazu kommt die Teilkasse: Abteilungskassierer sehen und buchen nur ihre eigene Kasse. Schlimmstenfalls kann eine einzelne Person Geld bewegen oder die Kontrolle abschalten, obwohl der Verein glaubt, es gelte das Vier-Augen-Prinzip. Mehrere Regeln wurden nicht vom Maintainer entschieden, sondern „nach Empfehlung“ oder vom Orchestrator festgelegt.

**Empfehlung:** einzeln prüfen. Es sind nur 13 Zeilen, und fast jede enthält eine fachliche Regel darüber, wer allein handeln darf; genau diese Regeln kann kein automatisches Review für den Verein entscheiden.

### Die wichtigsten Punkte

- **Finanzen F4d-vi: Vier-Augen für Kontoänderungen** (`108a5d46`): Diese Regel hat der Orchestrator festgelegt, der Maintainer hat nur nicht widersprochen: Sechs Kontoänderungen brauchen eine zweite Person (Anlegen, Deaktivieren, Reaktivieren, Kassenart, Teilkassen-Zuordnung, Anfangsbestand). Frei bleiben Name, Standard-Bereich, IBAN-Endziffern und gewöhnliche Umbuchungen; die Rolle für Benachrichtigungen war hier noch frei und braucht seit F4d-ix (`3e83338b`) ebenfalls eine Freigabe. Bestätigende ohne Leserecht sehen Rollennamen und Bestände des Kontos. Außerdem fehlt die Datei des zweiten Oberflächen-Reviews. Bitte ausdrücklich bestätigen.
- **Finanzen F4d-ii Vier-Augen für Ausschalten und Jahresabschluss** (`6cfb2a1e`): Das Ausschalten des Vier-Augen-Prinzips und der Jahresabschluss werden zum Antrag. Es gibt bewusst keinen Notausgang im Modul; der Ausweg führt über die Verwaltung des Kerns. Das Recht „Buchen“ allein reicht zum Bestätigen dieser beiden Anträge nicht. Bitte bestätigen, dass ein kleiner Verein mit nur einer berechtigten Person damit zurechtkommt.
- **Finanzen F4d-i Vier-Augen (Backend, Storno)** (`2451a2c0`): Mehrere Festlegungen stammen aus der Empfehlung der Spezifikation: wer ein Storno freigibt (das Recht „Bestätigen“ oder „Buchen“ eines anderen Kontos, eine Teilkasse nie), der Schalter ist ab Werk aus, und es gibt keine Sperre, wenn nur eine berechtigte Person existiert. Bitte bestätigen.
- **Finanzen F4d-iii Oberfläche Freigaben** (`761eb5b1`): Die Zeile sagt, das Ein- und Ausschalten sei mit dem Recht „Kasse einrichten“ frei und werde nur protokolliert. Die spätere Zeile F4d-ii macht das Ausschalten zum Antrag. Bitte in der Oberfläche prüfen, dass das Ausschalten heute wirklich eine zweite Person braucht.
- **Finanzen F4d-viii: Vier-Augen für Festkasse öffnen und schließen** (`138239f0`): Festkasse öffnen und schließen darf bestätigen, wer „Bestätigen“ hat oder wer „Einrichten“ und „Buchen“ zusammen hat. Die Zeile nennt eine bekannte Lücke (Konto direkt anlegen oder deaktivieren umgeht die Kontrolle), die erst F4d-vi schließt. Bitte bestätigen, dass die Lücke jetzt zu ist.
- **Finanzen F4d-vii: Vier-Augen für die Differenz der Kassenzählung** (`476e01b9`): Eine Zähldifferenz wird erst mit der Bestätigung gebucht (Variante A, Entscheidung vom 2026-12-01). Frei bleiben die Zählung ohne Differenz, die offene Ladenkasse und eine gewöhnliche Ausgabe oder Umbuchung vor der Zählung. Bestätigende ohne Leserecht sehen Stückelung, Beträge und Kategorienamen. Bitte bestätigen, dass die freien Wege gewollt sind.
- **Finanzen F4d-ix: Vier-Augen für die Rolle für Benachrichtigungen** (`3e83338b`): Die Rolle für Benachrichtigungen zu ändern braucht eine Freigabe. Frei bleiben der Wechsel zwischen „leer“ und „vorstand“ sowie das Einschalten von Vier-Augen samt Rolle im selben Schritt. Bitte bestätigen.
- **Finanzen F3b** (`2c1475d0`): Teilkassen werden über Rollen des Kerns zugeordnet, und ein Abteilungskassierer darf in seiner Kasse stornieren (Entscheidung vom 2026-11-26). Bitte einmal mit einer Testperson prüfen, dass sie keine fremde Kasse sieht.

### Alle Zeilen des Pakets

- Finanzen F3b – `2c1475d0`
- Finanzen F3c-ii – `21cd63e3`
- Finanzen F3c-iii: Teilkasse mit Leserecht – `2a5950ec`
- Finanzen F3c-iv: Gegenkonto einer Umbuchung – `0f6c7097`
- Finanzen F11: Zeitlimits für Anfragen an den Kern (3 s, ein gemeinsamer Rollenabruf, fail-closed) – `9ef1c6a4`
- Finanzen F4d-i Vier-Augen (Backend, Storno) – `2451a2c0`
- Finanzen F4d-iii Oberfläche Freigaben – `761eb5b1`
- Finanzen F4d-ii Vier-Augen für Ausschalten und Jahresabschluss – `6cfb2a1e`
- Finanzen F4d-v: Benachrichtigung „Freigabe wartet“ – `5b0240b8`
- Finanzen F4d-viii: Vier-Augen für Festkasse öffnen und schließen – `138239f0`
- Finanzen F4d-vi: Vier-Augen für Kontoänderungen – `108a5d46`
- Finanzen F4d-vii: Vier-Augen für die Differenz der Kassenzählung – `476e01b9`
- Finanzen F4d-ix: Vier-Augen für die Rolle für Benachrichtigungen – `3e83338b`

## Paket 2: Beiträge: Lastschrift, Mandate und Sollstellung (19 Zeilen)

Das Modul Beiträge speichert Bankverbindungen, erzeugt Dateien für den Lastschrifteinzug und bucht Zahlungen, Rücklastschriften und Gebühren. Schlimmstenfalls zieht der Verein falsche Beträge ein, eine Bank lehnt die Datei ab, oder eine Bankverbindung wird für Unberechtigte sichtbar. Die Rechtspunkte (Fristen, Gebühren, Wortlaute) wurden laut den Zeilen am 2026-11-23 und 2026-11-24 freigegeben; offen sind vor allem die Proben auf der Test-VM und bei echten Banken.

**Empfehlung:** Stichprobe von 8 genannten Zeilen, dazu der Banktest. Die Regeln sind bereits freigegeben, aber hier fließt echtes Geld, und der Test mit echten Banken steht ausdrücklich noch aus.

### Die wichtigsten Punkte

- **Beiträge B3a-1 Einzugslauf** (`bdafb59a`): Vor dem ersten echten Einzug muss eine Testdatei bei Sparkasse, Volksbank und einer Direktbank eingereicht werden. Einzugsläufe werden 8 Jahre aufbewahrt. Bitte den Banktest als eigene Aufgabe einplanen.
- **Beiträge B2b Mandate** (`dde52045`): Die Bankverbindung des Vereins (Gläubiger) konnte hier mit dem Recht „Einrichten“ ohne frische Bestätigung geändert werden; als Auflage sollte B3a das nachholen. Bitte bestätigen, dass die Änderung im Einzugslauf jetzt wirklich bestätigt werden muss. Mandate verfallen nach 36 Monaten.
- **Beiträge B2a Mandate** (`19382044`): Die Bankverbindung wird verschlüsselt gespeichert, Anfang und letzte vier Stellen stehen im Klartext. Jedes Anzeigen der vollen Nummer wird 2 Jahre protokolliert, beendete Mandate bleiben 14 Monate. Auf der Test-VM ist noch zu prüfen, was nach dem Einspielen eines Kern-Backups passiert.
- **Beiträge B1b Sollstellung** (`c559fea5`): Sollposten und Zahlungen sind unveränderlich und bleiben bis zum 31.12. plus 8 Jahre. Bei einer Löschanfrage werden sie gesperrt statt gelöscht. Bitte die Frist bestätigen.
- **Beiträge B3b-1 Rücklastschrift/Wiedereinzug** (`98a20bef`): Bei einer Rücklastschrift wird die Bankgebühr als neuer Sollposten an das Mitglied weitergegeben, außer bei fehlendem Mandat (Grund MD01). Bei MD01 und geschlossenem Konto wird das Mandat ungültig. Bitte bestätigen.
- **Beiträge B6 Abrechnung je Abteilung** (`4048425e`): Die Abrechnung je Abteilung zeigt Summen; Zeilen mit nur ein oder zwei Mitgliedern sind personenbezogen. Für Druck und CSV gibt es kein Prüfprotokoll. Der Rechtspunkt R10 wurde vom Orchestrator auf einen späteren Job verschoben. Bitte bestätigen.
- **Beiträge B9-ii Rollenvorschläge und Menügruppe** (`d2b8d97b`): Die Rollenvorschläge „kassenpruefer“ und „vorstand“ bekommen das Leserecht der Beiträge. Wer den Vorschlag übernimmt, erweitert eine bestehende Rolle, und die Inhaber sehen sofort Ermäßigungen je Mitglied und Mandate mit verdeckter Bankverbindung. Bitte bestätigen, dass das gewollt ist.
- **Beiträge B9-i Feed für die Vereinskasse** (`f08cd856`): Das Modul meldet der Vereinskasse je Einzugslauf eine Sammelsumme, Rücklastschriften einzeln und sonst Tagessummen, nie Mitglieder oder Bankverbindungen. Die Körnung wurde am 2026-11-30 freigegeben; bitte einmal im Eingangskorb ansehen.

### Alle Zeilen des Pakets

- Beiträge B1a: Modul-Gerüst – `debd1d04`
- Beiträge B1b Sollstellung – `c559fea5`
- Beiträge B4a Oberfläche – `46cf331c`
- Beiträge B2a Mandate – `19382044`
- Beiträge B4b-i Zahlungen – `8a99884a`
- Beiträge B2b Mandate – `dde52045`
- Beiträge B4b-ii Einrichtungs-Assistent – `52fbefc0`
- Beiträge B3a-1 Einzugslauf – `bdafb59a`
- Beiträge B3a-2 Buchen/Zurückweisen – `36b22fe3`
- Beiträge B5-i Oberfläche Mandate/Einzug – `e26893ad`
- Beiträge B3b-2 Vorabankündigung/Kassenprüfung – `cc28ec99`
- Beiträge B5-ii Oberfläche Buchen/Zurückweisen – `91d0a77f`
- Beiträge B3b-1 Rücklastschrift/Wiedereinzug – `98a20bef`
- Beiträge B5-iii Oberfläche Rücklastschrift/Wiedereinzug – `8fde27fa`
- Beiträge B5-iv Liste/Kassenprüfung – `07679dd2`
- Beiträge: SEPA-Gläubigername aus dem Kern vorbelegen – `a48bde25`
- Beiträge B6 Abrechnung je Abteilung – `4048425e`
- Beiträge B9-i Feed für die Vereinskasse – `f08cd856`
- Beiträge B9-ii Rollenvorschläge und Menügruppe – `d2b8d97b`

## Paket 3: Kern: Rechte, Rollen, Gruppen, Gastkonten und was Module sehen dürfen (44 Zeilen)

Diese Zeilen führen neue Rechte ein oder ändern, wer welche Mitgliederdaten sieht und bearbeitet: Rollen über Gruppen, der Geltungsbereich für Abteilungsleitungen, Gastkonten für Helfer, der Rollen-Editor und die Wege, über die Module Daten aus dem Kern abrufen. Schlimmstenfalls bekommt eine Person über eine Gruppe oder einen Bereich mehr Rechte als gedacht, oder ein Modul erhält Namen und Anschriften, ohne dass der Vorstand zugestimmt hat. Viele Zeilen haben eine offene Handprüfung auf der Test-VM.

**Empfehlung:** Stichprobe von 8 genannten Zeilen; die offenen Handprüfungen auf der Test-VM ersetzen den Rest. Die Technik wurde je Job geprüft, aber das Zusammenspiel von Gruppen, Bereich und Gästen zeigt sich erst beim Durchspielen mit Testpersonen.

### Die wichtigsten Punkte

- **Vereinsstruktur Teil 3-i: Rollen über Gruppen im Kern** (`dc16fa7`): Rollen können jetzt an Gruppen hängen, auch an Gruppen mit Regel. Wer in die Gruppe rutscht, erhält die Rolle. Bitte bestätigen, dass die Warnung beim Binden einer Rolle an eine Regelgruppe ausreicht und der letzte Administrator weiter geschützt ist.
- **Vereinsstruktur Teil 4-iii Schreiben im Bereich** (`0c65989f`): Abteilungsleitungen dürfen Mitglieder in ihrem Bereich anlegen und ändern. Bitte mit einer Testperson prüfen, dass sie kein Mitglied einer anderen Abteilung ändern kann.
- **Gastkonten Job 1** (`e894707`): Gastkonten melden sich über einen Link an und sind zentral gesperrt für alles, was nicht ausdrücklich freigegeben ist. Der Schalter ist ab Werk aus. Bitte bestätigen, dass er aus bleiben soll, bis die Handprüfungen der Gast-Zeilen erledigt sind.
- **Kritische Verwaltungsaktionen nur am Computer** (`b458f0a`): Rollen, Module, Terminal und das Löschen von Mitgliedern sind am Handy gesperrt. Die Ausnahme „Desktop-Ansicht“ hebt die Sperre auf und hinterlässt einen Eintrag im Prüfprotokoll. Bitte bestätigen, dass diese Ausnahme gewollt ist.
- **Kern K-A Anschrift für Module** (`3dc11f60`): Module erhalten Anschriften nur mit einem eigenen Recht und einer gespeicherten Zustimmung, die bei Installation, Update oder Einrichten abgefragt wird (R15, freigegeben am 2026-11-24). Bitte den Zustimmungstext einmal lesen.
- **Kern: Mitgliederverzeichnis für Module** (`8ec921d`): Jedes Modul mit dem Recht „core.members.read“ erhält Anzeigename und Kennung aller aktiven Konten. Bitte bestätigen, dass das für Chat und Imkerei so gewollt ist.
- **Kern K4 Stammdaten** (`87cb6cc`): Wer ein Stammdaten-Feld (zum Beispiel das Geburtsdatum) ausschaltet, löscht die dort gespeicherten Angaben. Bitte bestätigen, dass die Oberfläche davor deutlich warnt.
- **Kern K-S2: Vereinsname für Module** (`b05b0801`): Jedes Modul darf den Vereinsnamen ohne Berechtigung abrufen (Entscheidung vom 2026-11-27). Bitte nur zur Kenntnis nehmen.

### Alle Zeilen des Pakets

- Austritt zurücknehmen, recover-Hinweis, member_left_on – `4fe5900`
- Kern: Mitgliederverzeichnis für Module – `8ec921d`
- Sammeljob: vos-core help, Austritt-Folgen – `772d207`
- Rollen: Es muss immer ein Admin geben – `d4ef9dd`
- Stand-Datei (#18) – `ff8acad`
- 403 mit fehlendem Recht – `f5319d2`
- Transport #19d-i: Rollen-Definitionen – `72853d8`
- Vereinsstruktur Teil 1a – `f494267`
- Kleinkram VM-Test (#48, #49) – `3cd567d`
- Rollen-Editor (#50) – `ed8785c`
- Gastkonten Job 1 – `e894707`
- Rollen-Vorschläge für Module – `1090b4b`
- Gastkonten Oberfläche – `4e1f79f`
- Gastkonten Job 3 – `b580e2f`
- Gastkonten Job 4a – `e4e8b5d`
- Rollen-Seite mit Abhängigkeiten der Rechte – `34db4be`
- Gastkonten Job 4b: Gäste in Modulen – `038804a`
- Gastkonten Job 5: Imkerei-Helfer mit Gästen – `5fc5dff`
- Kritische Verwaltungsaktionen nur am Computer – `b458f0a`
- Gastkonten Job 5b: Imkerei für Gäste am Handy – `cb75bb5`
- Vereinsstruktur Teil 2a: Gruppen im Kern – `1adb2fe`
- Vereinsstruktur Teil 2b: Gruppen-Oberfläche – `37d7bcd`
- Vereinsstruktur Teil 2c: Gruppen – Druck, Export, CLI – `d8005be`
- Vereinsstruktur Teil 3-i: Rollen über Gruppen im Kern – `dc16fa7`
- Vereinsstruktur Teil 3-ii: Oberfläche Rollen über Gruppen – `2a7281c`
- Sammeljob 11: Kleinkram Gruppen, Rollen, Epoch-Test – `d571b16`
- Vereinsstruktur Teil 3b-i: Transport der Struktur – `1662e37`
- Vereinsstruktur Teil 3b-ii: Transport-Oberfläche – `8a0b9cf`
- Kalender Vereinstermine – `df97bb6`
- Kern K4 Stammdaten – `87cb6cc`
- Kern K2 Systemzustand – `e8ea6e9`
- Vereinsstruktur Teil 4-i Geltungsbereich – `80e7667`
- Beiträge V1-1 Rückweg-API – `aa4058b`
- Vereinsstruktur Teil 4-ii – `0c2d8486`
- Vereinsstruktur Teil 4-iii Schreiben im Bereich – `0c65989f`
- Vereinsstruktur Teil 4-iv: Bearbeiten und Anlegen für Abteilungsleitungen – `28e321f2`
- Kleinkram Kalender, 4-ii, 4-iv – `dbd21090`
- Kleinkram Kern V2/Backup/K5-ii-e – `8c3b30c9`
- Kern K-A Anschrift für Module – `3dc11f60`
- Kern K-F3 – `a2e15722`
- Kern K-F1 – `a80fe34a`
- Kern K-S1: Selbstbedienung der Module – `c4bf90c0`
- Kern K-S2: Vereinsname für Module – `b05b0801`
- Kern K-F3: Buchungsvorschläge im Zustimmungsdialog – `d3c4fb2a`

## Paket 4: Anmeldung, Sitzungen, Schlüssel und die Grenze zwischen Kern und Modul (14 Zeilen)

Hier geht es um die Grundlagen der Sicherheit: wie sich der Kern gegenüber Modulen ausweist, wie Module zurück zum Kern sprechen, wie lange ein Gerät angemeldet bleibt und wo Schlüssel liegen. Schlimmstenfalls kann ein Modul sich als ein anderes ausgeben, eine gestohlene Sitzung bleibt monatelang gültig, oder ein Schlüssel ist für die falschen Prozesse lesbar. Ein Fehler hier wirkt auf alle Module zugleich.

**Empfehlung:** Stichprobe von 6 genannten Zeilen. Es gibt hier kaum fachliche Entscheidungen, aber die wenigen Punkte mit Dateirechten und Laufzeiten sollte ein Mensch einmal bewusst gesehen haben.

### Die wichtigsten Punkte

- **Angemeldet bleiben auf dem Handy** (`05760d9`): Ein Handy bleibt 90 beziehungsweise 180 Tage angemeldet; das Token wird bei jeder Nutzung gewechselt, und eine Wiederverwendung wird erkannt. Bitte die beiden Fristen bestätigen und die Handprüfung auf dem Handy nachholen.
- **Rückweg vom Modul zum Kern (Teil 4)** (`9da7c8d`): Der Socket für den Rückweg vom Modul zum Kern ist für alle beschreibbar (Rechte 0666) und liegt in einem Ordner mit eingeschränkten Rechten; die Zuordnung zum Modul hängt am Socket. Bitte bestätigen, dass diese Bauweise bekannt und gewollt ist.
- **Beiträge V3b core.key-Schutz** (`fdf1f3e4`): Der Kern startet nicht mehr, wenn die Datenbank da ist, aber der Schlüssel „core.key“ fehlt. Mit dem neuen Befehl „--new-core-key“ lässt sich ein neuer Schlüssel erzeugen. Bitte die Wiederherstellung nach docs/backup.md einmal auf der Test-VM durchspielen.
- **Beiträge V3a Modul-Datenschlüssel** (`cb96bd1`): Der Datenschlüssel eines Moduls liegt mit den Rechten 0644 in einem Ordner mit 0700. Auf der Test-VM ist zu prüfen, dass der Container ihn unter rootless Docker lesen kann und sonst niemand.
- **Lokaler Test: public_url *.localhost** (`9c6bc61`): Cookies heißen jetzt immer mit dem Präfix „__Host-“; doppelte Cookies gelten als abgemeldet. Bitte nach einem Update einmal prüfen, dass bestehende Anmeldungen sauber neu starten.
- **SDK Teil b-ii: Chat auf sdk/vosauth** (`b95cbd4`): Die Prüfung der Token im Chat ist strenger geworden (zum Beispiel ist der Name Pflicht). Nur zur Kenntnis: Ein älteres Modul eines Dritten könnte daran scheitern.

### Alle Zeilen des Pakets

- Kern: Pflicht-Endpunkte der Module nur mit Token des Kerns – `abb3c89`
- Module nach der Installation erreichbar – `36c3558`
- Rückweg vom Modul zum Kern (Teil 4) – `9da7c8d`
- SDK Teil b-i: Paket sdk/vosauth – `8e7b664`
- SDK Teil b-ii: Chat auf sdk/vosauth – `b95cbd4`
- Sammeljob Imkerei-Karte, SDK-Testpaket, Chat-Dateien – `759f371`
- Modul-Anmeldung folgt weiter (#53) – `976e287`
- Lokaler Test: public_url *.localhost – `9c6bc61`
- Angemeldet bleiben auf dem Handy – `05760d9`
- Sammeljob 7: Kern nach VM-Test – `aa2d951`
- Beiträge V3a Modul-Datenschlüssel – `cb96bd1`
- Beiträge V3b core.key-Schutz – `fdf1f3e4`
- Module: Einrichtungs-Assistent (V2) – `b3af6442`
- SDK X1a vosdatakey – `a3515937`

## Paket 5: Betrieb: Paket, Backup, Modul-Updates, Transport, Web-Terminal und Lieferkette (40 Zeilen)

Diese Zeilen betreffen alles, was mit hohen Rechten auf dem Server läuft: das Debian-Paket und seine Dienste, die Backups, das Installieren und Aktualisieren von Modulen und des Kerns mit Rückweg, der signierte Katalog, Kataloge Dritter und das Web-Terminal. Schlimmstenfalls macht ein Update die Installation unbrauchbar, ein Backup lässt sich nicht zurückspielen, oder ein unsigniertes Modul wird installiert. Neue Abhängigkeiten in diesem Paket sind filippo.io/age mit filippo.io/hpke, github.com/coder/websocket, @xterm/xterm, busybox-static als Paket-Abhängigkeit, procps und moby/buildkit für den Bau.

**Empfehlung:** Stichprobe: die 8 genannten Zeilen lesen und die offenen Handprüfungen auf der Test-VM abarbeiten; den Rest pauschal abhaken. Ob ein Update oder Rückweg funktioniert, zeigt nur der Lauf auf der Test-VM, nicht das Lesen des Merge-Commits.

### Die wichtigsten Punkte

- **Betrieb #19c-i: Kern-Update mit Rollback** (`95dcae7`): Ein Dienst mit Root-Rechten aktualisiert den Kern, prüft die Signatur des Release und geht bei Fehlern automatisch zurück. Kopien der Datenbank bleiben 7 Tage liegen. Die Probe mit einem echten und einem absichtlich kaputten Release steht noch aus.
- **Betrieb #20d** (`95f062d`): Vor jedem Paket-Update laufen als Root die Backups von Kern und Modulen; schlägt eines fehl, bricht das Update ab. Mit „VOS_UPGRADE_WITHOUT_BACKUP=1“ lässt sich das übersteuern. Bitte bestätigen, dass dieser Schalter gewollt ist.
- **Betrieb #20c: Rückweg mit lokalem Schnappschuss** (`04245f3`): Beim Modul-Update liegt bis zum Erfolg oder Rückweg eine unverschlüsselte Kopie der Moduldaten auf dem Server. Nach einem Rückweg muss eine zwischenzeitliche Löschung wiederholt werden. Bitte bestätigen.
- **Module #20b-iii-b: Herausgeber in der Oberfläche** (`e12639d`): Module fremder Herausgeber lassen sich jetzt auch über die Oberfläche installieren, mit Warnhinweis. Bitte bestätigen, dass das im ersten Release so offen sein soll.
- **Web-Terminal 21b** (`61d1149`): Das Web-Terminal bekommt das neue Recht „core.terminal.use“ und bringt die Abhängigkeit github.com/coder/websocket mit. Bitte bestätigen, wer dieses Recht ab Werk hat.
- **SBOM und Signatur (#30, Teil b)** (`8324363`): Releases werden mit einem SSH-Schlüssel signiert. Bitte den Fingerabdruck in packaging/allowed_signers (SHA256:Y5a25cbBI8cWEgqUt4rG6qW1/uMIYf9FIVVLKOgzcxE) mit dem eigenen Schlüssel vergleichen.
- **Kern K3-i Backup außer Haus** (`4e342d3`): Für die Kopie außer Haus gibt es einen neuen Systembenutzer und einen Dienst, der fremde Dateien lesen darf. Die Abnahme nach docs/abnahme-debian-vm.md Abschnitt 9 steht aus.
- **Deployment: Katalog und Mindest-Kernversion** (`625cf282`): Der Katalog soll künftig aus einem frischen Klon außerhalb der Fabrik-Ordner signiert werden; unverträgliche Module werden weggelassen und gemeldet. Die Zeile enthält Aufgaben für den Maintainer (Anleitung lesen, einmal probesignieren).

### Alle Zeilen des Pakets

- Oberfläche: Modulübersicht Teil 1 (#16) – `8e68133`
- Modulübersicht Teil 2: installieren und entfernen aus dem Katalog (#16) – `4de8952`
- Supervisor: Backup und Wiederherstellung (#17) – `77e6674`
- Installation: Debian-Paket (#22) – `2df1093`
- Backup-Zeitplan und Nacharbeiten am Debian-Paket – `30e3836`
- Module unter Docker Desktop erreichbar – `ed62906`
- Supervisor: Backup für SQLite-Module – `05b64be`
- Lizenzhinweise und Image-Digests (#30, Teil a) – `ea2a405`
- SBOM und Signatur (#30, Teil b) – `8324363`
- Ingress: Leerlauf statt 30 s, lange Event-Streams – `5a89840`
- Modul-Updates #20a – `f469ff4`
- Web-Terminal 21a – `1d8b4e1`
- Web-Terminal 21b – `61d1149`
- Web-Terminal 21c – `c19c5b5`
- Web-Terminal 21d – `2809d44`
- Web-Terminal 21e – `d13bbe0`
- Modul-Knöpfe – `68db703`
- Transport #19b-i: Modul-Updates aus Plan anwenden – `33943ce`
- Transport #19b-ii: Oberfläche – `633de88`
- Module #20b-i: signierter Katalog – `d823e3f`
- Module #20b-ii-a: Update-Auftrag und Bindung – `da1008c`
- Module #20b-ii-b: Zustimmung beim Update – `9ec4db5`
- Module #20b-ii-c: Knopf Aktualisieren – `f810664`
- Module #20b-iii-a: Kataloge Dritter – `2603468`
- Paket: procps und Maintainer-Skript-Test – `5d558c0`
- Transport #19d-ii: Konfiguration als Handschritt – `ee031fe`
- Module #20b-iii-b: Herausgeber in der Oberfläche – `e12639d`
- Betrieb #20c: Rückweg mit lokalem Schnappschuss – `04245f3`
- Betrieb #20d – `95f062d`
- Betrieb #19c-i: Kern-Update mit Rollback – `95dcae7`
- Betrieb #19c-ii: Oberfläche Kern-Update – `5d23744`
- Sammeljob 6 – `f4a56af`
- Terminal im Debian-Paket (#46) – `4f66025`
- Release: Modul-Images pinnen (#47) – `6fe8c5e`
- Release: Modul-Images reproduzierbar über Commits – `ddd38d0`
- Backup ab Werk (K1) – `c9d804e`
- Kern K3-i Backup außer Haus – `4e342d3`
- Kern K3-ii Assistent Backup außer Haus – `b372bb36`
- Kleinkram Backup K1, K2, K3 – `62adf7f9`
- Deployment: Katalog und Mindest-Kernversion – `625cf282`

## Paket 6: Spenden: Zuwendungsbestätigungen und Spenderdaten (18 Zeilen)

Das Modul Spenden speichert Spender mit Anschrift, stellt Zuwendungsbestätigungen aus und meldet Summen an die Vereinskasse. Schlimmstenfalls weicht eine Bestätigung vom amtlichen Muster ab, was den Verein in die Haftung bringen kann, oder Spenderdaten werden für zu viele Personen sichtbar. Die meisten Rechtspunkte wurden laut den Zeilen zwischen dem 2026-11-24 und dem 2026-11-30 freigegeben.

**Empfehlung:** Stichprobe von 7 genannten Zeilen. Die Wortlaute sind freigegeben, aber das Sachspenden-Muster und das Druckbild sind ausdrücklich noch gegen das amtliche Formular zu prüfen.

### Die wichtigsten Punkte

- **Spenden S3-i** (`7686ba13`): Vor dem ersten Release mit Sachspende muss der Wortlaut des Musters gegen das aktuelle Formular 034123 geprüft werden; gebaut wurde nach der Fassung von 2012. Der Builder hat außerdem selbst festgelegt: Kaufpreis „unbekannt“ ist möglich, und die Notiz steht nicht auf der Bestätigung. Bitte bestätigen.
- **Spenden S2a Einzelbestätigung** (`4047faab`): Die Einzelbestätigung nutzt den gezeigten Mustertext, druckt die Zweckbindung nicht und sperrt nicht nach § 60a. Das Doppel wird verschlüsselt aufbewahrt und braucht zum Lesen den Schlüssel „core.key“. Bitte bestätigen.
- **Spenden S2b Sammelbestätigung** (`5c1d4468`): Die Sammelbestätigung gilt für das Kalenderjahr, und eine Bareinzahlung zählt mit (R9). Die Migration 0002 wurde nachträglich geändert, weil das Modul noch nicht veröffentlicht war. Bitte bestätigen, dass wirklich keine Installation die alte Fassung hat.
- **Spenden S5-i** (`487fbed0`): Erstmals gibt es Seiten ohne Modulrecht: Jedes Mitglied sieht seine eigenen Spenden und Bestätigungen und kann eine Abschrift holen. Bitte mit zwei Testpersonen prüfen, dass niemand fremde Spenden sieht.
- **Spenden S7-ii Rollenvorschlag und Menügruppe** (`3cf4362c`): Der Rollenvorschlag „kassenpruefer“ erhält das Leserecht der Spenden und sieht damit Namen externer Spender mit Ort und alle Zuwendungen mit Betrag. Am 2026-11-30 bestätigt; bitte nur zur Kenntnis nehmen.
- **Spenden S7-i Feed für die Vereinskasse** (`401e9e09`): Das Modul meldet der Vereinskasse Tagessummen der Geldspenden. Aus den Änderungen lassen sich Einzelbeträge ablesen, aber keine Namen. Eine Löschung ändert das Gemeldete nicht; die Frist beträgt 8 Jahre. Bitte bestätigen.
- **Spenden S4b-ii** (`7f970943`): Die Abnahme auf der Test-VM steht aus: ein Jahreslauf mit mindestens drei Spendern, einer davon ohne Anschrift, und der Vergleich des Druckbilds.

### Alle Zeilen des Pakets

- Spenden S1a Modul-Gerüst – `f0a42fd2`
- Spenden S1b Spender/Zuwendungen – `8f07c538`
- Spenden S1c CSV-Import – `6c5af33c`
- Spenden S2a Einzelbestätigung – `4047faab`
- Spenden S2b Sammelbestätigung – `5c1d4468`
- Spenden S4a Oberfläche – `25485549`
- Spenden S4b-i Oberfläche Bestätigungen – `d59d65bb`
- Spenden S4b-ii – `7f970943`
- Spenden S4b-iii – `184a3018`
- Spenden S3-i – `7686ba13`
- Spenden S5-i – `487fbed0`
- Spenden S5-ii: Mail „Bestätigung liegt bereit“ – `ae9d6e44`
- Spenden S5-iii: „Meine Spenden“ unter „Für mich“ – `9867272b`
- Spenden: Vereinsname aus dem Kern vorbelegen – `aaed097c`
- Spenden: Kern-Abfragen nach dem Muster von finanzen/coredir – `69cfe3db`
- Spenden Kleinkram (S5-ii, S5-iii, Kern-Abfragen, Vereinsname) – `a6c81463`
- Spenden S7-i Feed für die Vereinskasse – `401e9e09`
- Spenden S7-ii Rollenvorschlag und Menügruppe – `3cf4362c`

## Paket 7: Vereinskasse: Buchführung, Jahresabschluss, Kassenprüfung und Eingangskorb (Modul Finanzen) (39 Zeilen)

Diese Zeilen bauen das Kassenbuch: unveränderliche Buchungen mit Prüfkette, Kassenzählung, Jahresabschluss mit Sperre und Wiederöffnen, Kassenprüfung, Haushaltsplan, Rücklagen und den Eingangskorb, der Vorschläge aus Spenden und Beiträgen abholt. Schlimmstenfalls stimmt ein Abschluss nicht, eine Buchung fehlt unbemerkt, oder Aufzeichnungen werden zu früh gelöscht. Die Zeilen nennen zu fast jeder Regel ein Freigabedatum; einige Druckseiten sollen noch einmal wirklich gedruckt werden.

**Empfehlung:** Stichprobe von 8 genannten Zeilen, den Rest pauschal abhaken. Die fachlichen Regeln wurden laut den Zeilen einzeln freigegeben; zu prüfen bleiben die wenigen Stellen, an denen eine Regel eine Kontrolle bewusst lockert.

### Die wichtigsten Punkte

- **Finanzen F3a** (`1d2e64dd`): Die Tageslosung wird als offene Ladenkasse geführt; wer gezählt hat, bleibt 10 Jahre gespeichert. Die Annahmen dazu sind in docs/finanzen-verfahren.md markiert. Bitte diese markierten Annahmen einmal lesen.
- **Finanzen F1b-i Buchen** (`413295d4`): Buchungen sind unveränderlich und über eine Prüfkette verbunden; korrigiert wird nur per Storno. Wer gebucht hat, bleibt als Teil der Aufzeichnung gespeichert, auch nach einer Löschanfrage. Bitte bestätigen.
- **Finanzen F4a-iii: Übertragskorrektur** (`8f3e405e`): Stimmt der Übertrag nicht, bucht der Abschluss die Differenz am 1. Januar des Folgejahrs als Kassendifferenz und überspringt dafür die Tagessperre der Zählung. Eine Pflicht-Zählung gibt es nicht mehr. Bitte bestätigen.
- **Finanzen F4a-ii** (`e9ad1bbe`): Ein abgeschlossenes Jahr lässt sich nur mit einem Antrag wieder öffnen, den eine zweite Person bestätigt. Die Gründe stehen als freier Text in der Datenbank. Bitte bestätigen.
- **Finanzen F5-i: Haushaltsplan (Datenmodell und API)** (`a76394cd`): Beim Haushaltsplan darf im abgeschlossenen Jahr nachgetragen werden, und wer den Plan erstellt hat, gilt für die Kassenprüfung nicht als befangen (Entscheidungen vom 2026-11-28). Bitte bestätigen.
- **Finanzen F8-v: Jahresabschluss-Prüfliste mit Eingangskorb** (`ec5d4e51`): Offene Einträge im Eingangskorb sperren den Jahresabschluss. Eine gestörte oder nicht angeschlossene Quelle sperrt nicht, sondern erzeugt nur einen Hinweis. Nach dem Update muss eine wartende Freigabe neu beantragt werden. Bitte bestätigen, dass der Hinweis genügt.
- **Finanzen F8-iii-b: Eingangskorb Verknüpfen und geführtes Storno** (`65edcb85`): Wer lesen und buchen darf, kann einen Eingang mit einer vorhandenen Buchung verknüpfen und ihn so ohne neue Buchung erledigen. Das ist an der Zeile und im Prüfprotokoll nachvollziehbar. Bitte bestätigen, dass das ohne zweite Person erlaubt bleibt.
- **Finanzen F8-ii: Eingangskorb Entscheidungen (nur Backend)** (`5d63479a`): Ein Storno-Vorschlag lässt sich ohne Vergleich der Beträge verknüpfen, und die Warnung vor einer Doppelbuchung lässt sich bestätigen und übergehen. Bitte bestätigen.

Zusätzlich bitten drei Zeilen um einen echten Ausdruck oder Blick am Gerät: „Finanzen F4c-i“ (`fc22e00d`), „Finanzen F4c-iii“ (`d1c4dfdb`) und „Finanzen F4c-iv“ (`a8357149`). In „Finanzen F8-iii“ (`2fa5f1de`) weicht das Verhalten bei Speicherfehlern bewusst von der Spezifikation ab.

### Alle Zeilen des Pakets

- Finanzen F1a Modul-Gerüst – `965da8f0`
- Finanzen F1a-ii Kategorien/Kostenstellen – `750400b1`
- Finanzen F1b-i Buchen – `413295d4`
- Finanzen F1b-ii – `c41fd726`
- Finanzen F1d – `b844cbb2`
- Finanzen F2a-i – `866f3abb`
- Finanzen F2a-ii – `8c6e9570`
- Finanzen F2a-iii – `1388cca0`
- Finanzen F2b-i – `dea6a91c`
- Finanzen F3a – `1d2e64dd`
- Finanzen F4a – `cce09dd4`
- Finanzen F4b – `f470784f`
- Finanzen F4a-ii – `e9ad1bbe`
- Finanzen F9: Menügruppe und Kassenbuch – `7be14baa`
- Finanzen F4c-i: Oberfläche Jahresabschluss und Wiederöffnen – `fc22e00d`
- Finanzen F4c-ii: Oberfläche Kassenprüfung – `3121fad2`
- Finanzen F4a-iii: Übertragskorrektur – `8f3e405e`
- Finanzen F3a-ii: Festkasse und Erinnerung – `0b152cd0`
- Finanzen F4c-iii: Druckansicht und Fokus – `d1c4dfdb`
- Finanzen F3a-iv: Vermerk Rückbuchung aus festen Daten – `dc3ff625`
- Finanzen F4c-iv: Fehler der Kassenprüfung – `a8357149`
- Finanzen F4a-iv: Kassenbericht bei 360 px – `77c038f4`
- Finanzen Kleinkram: Druck, Hilfe, Panik-Log – `46be66a3`
- Finanzen F5-i: Haushaltsplan (Datenmodell und API) – `a76394cd`
- Finanzen F5-iii-b: Soll und Ist im Kassenbericht, im Druck und als CSV – `eb1ed0fd`
- Finanzen F5-iv: Erste Planversion aus dem Vorjahresplan übernehmen – `c7e8b366`
- Finanzen: Haushaltsplan für das Folgejahr – `2237f702`
- Finanzen F6-i Rücklagen-Liste (Backend) – `8997d395`
- Finanzen: Stand-Schutz Planpositionen – `bfc72fc0`
- Finanzen F8-i: Eingangskorb (Abholen aus Spenden/Beiträgen) – `e25ce786`
- Finanzen F8-ii: Eingangskorb Entscheidungen (nur Backend) – `5d63479a`
- Finanzen F6-iii: Rücklagen über alle Jahre – `a7981e61`
- Finanzen F6-iv: Bewegungen-CSV einer Rücklage – `2dbf7479`
- Finanzen F8-iii: Oberfläche Eingangskorb – `2fa5f1de`
- Finanzen F8-ii-b: Eingangskorb Stichtag ändern, Ignorieren zurücknehmen – `d61c8fac`
- Finanzen F8-v: Jahresabschluss-Prüfliste mit Eingangskorb – `ec5d4e51`
- Finanzen F8-iii-b: Eingangskorb Verknüpfen und geführtes Storno – `65edcb85`
- Finanzen F8-iv: Abstimmung je Quelle in der Prüfseite – `1711489c`
- Finanzen F8-ii-e: Eingangskorb Verknüpfung lösen – `1d54ffc9`

## Paket 8: Daten an Dritte: Mail, Push, KI-Gateway und Anbindung von KI-Anwendungen (15 Zeilen)

In diesen Zeilen verlassen Daten die Installation: Rundmails und Einladungen über einen Postfach-Anbieter, Push-Nachrichten über die Dienste der Gerätehersteller, Anfragen an einen KI-Anbieter und Werkzeuge, über die eine KI-Anwendung Termine oder Imkerei-Daten abruft. Schlimmstenfalls erhält ein Mitglied Werbung trotz Widerspruch, oder persönliche Angaben landen ohne Einwilligung bei einem Anbieter außerhalb Europas. Die Zeile zum Gateway für KI-Anwendungen bringt fünf neue Abhängigkeiten mit.

**Empfehlung:** Stichprobe von 7 genannten Zeilen, dazu die Proben mit einem echten Postfach. Hier wurden Regeln getroffen, wann ein Widerspruch übergangen werden darf und was eine KI-Anwendung ohne neue Zustimmung erhält.

### Die wichtigsten Punkte

- **Kern K5-ii-d Mail-Folgen 2** (`f72aea08`): Eine Abteilungsleitung mit dem neuen Recht „core.mail.mandatory“ darf eine Pflichtmitteilung an ihre Abteilung senden, die den Widerspruch übergeht; die Begründung steht nur im Prüfprotokoll. Außerdem kann sie ein Mitglied abmelden, und das wirkt vereinsweit. Bitte beides bestätigen.
- **Kern K5-ii-b: Mail-Wiederholung, Pflichtmitteilungen, Mail für Module** (`b2527075`): Module dürfen über den Kern Mails senden. Der Inhalt liegt bis zum Versand im Kern, der Status 90 Tage. Vereinsweite Pflichtmitteilungen ignorieren den Widerspruch. Die Probe mit echtem Postfach und Serverausfall steht aus.
- **MCP-Gateway 29a** (`40b004e`): Der Kern wird zum Autorisierungsserver für KI-Anwendungen. Das Recht „core.mcp.use“ gilt nur, wenn es ausdrücklich vergeben wurde, auch für Administratoren. Antworten gehen an den KI-Anbieter, also möglicherweise in ein Drittland. Neue Abhängigkeiten: go-sdk, x/oauth2, jsonschema-go, segmentio und uritemplate. Bitte die Abhängigkeiten bestätigen.
- **MCP 29b** (`e617b7a`): Module können eigene Werkzeuge für KI-Anwendungen anbieten. Neue Werkzeuge werden ohne neue Zustimmung der Person nutzbar. Bitte bestätigen, dass das gewollt ist.
- **MCP 29c** (`1f83e21`): Über das Werkzeug „my_events“ gehen Titel und Ort eigener Termine an die KI-Anwendung. Ähnlich geben „MCP 29b-ii“ und „MCP hive_summary“ Stände, Völker und Kennzahlen weiter. Bitte bestätigen.
- **KI-Gateway Teil a (#26)** (`f95a6c5`): Der Kern baut ausgehende Verbindungen zu einem KI-Anbieter erst nach ausdrücklicher Einrichtung auf; Namen werden vorher durch Platzhalter ersetzt, der Zugangsschlüssel liegt verschlüsselt in der Datenbank. Bitte bestätigen, dass ab Werk nichts nach außen geht.
- **Push: Einwilligung bestehender Geräte** (`bbeb04d`): Push-Nachrichten gehen nur noch an Geräte mit Einwilligung in der aktuellen Fassung; bestehende Geräte müssen neu zustimmen. Der Dialogtext stützt sich auf Artikel 49 der Datenschutz-Grundverordnung. Bitte den Text einmal lesen.

### Alle Zeilen des Pakets

- Push: Einwilligung bestehender Geräte – `bbeb04d`
- KI-Gateway Teil a (#26) – `f95a6c5`
- KI-Gateway Teil b: Admin-Oberfläche (#26) – `3db080d`
- KI-Gateway Teil c: Zuordnungsvorschlag im Import – `0bba145`
- MCP-Gateway 29a – `40b004e`
- MCP 29b – `e617b7a`
- MCP 29b-ii – `a7e5d06`
- MCP 29c – `1f83e21`
- MCP hive_summary – `f7c50f9`
- Kern K5-i Einladung per Mail – `74d182b`
- Kern K5-ii-a Rundmail – `8fb9e777`
- Kern K5-ii-b: Mail-Wiederholung, Pflichtmitteilungen, Mail für Module – `b2527075`
- Kern K5-ii-c Mail-Folgen – `f97f8db9`
- Kern K5-ii-d Mail-Folgen 2 – `f72aea08`
- Kern K5-ii-e Mail-Folgen 3 – `ed9aff9b`

## Paket 9: Datenschutz: Auskunft, Löschung, Verarbeitungsverzeichnis, Import und Export (25 Zeilen)

Diese Zeilen setzen die Pflichten der Datenschutz-Grundverordnung um: Auskunft als ZIP-Datei, Löschung über Kern und alle Module, das Verarbeitungsverzeichnis sowie Import und Export von Mitgliederlisten. Schlimmstenfalls bleibt nach einer Löschung etwas zurück (zum Beispiel nach dem Einspielen eines Backups), ein Export gibt zu viel preis, oder ein Import überschreibt Mitgliederdaten falsch. Die Angaben zu Drittländern im Verzeichnis können veralten.

**Empfehlung:** Stichprobe von 8 genannten Zeilen. Die Wege sind durch einen gemeinsamen Vertrag und Tests abgesichert; zu bestätigen sind die wenigen fachlichen Entscheidungen und drei offene Handprüfungen mit echten Programmen.

### Die wichtigsten Punkte

- **DSGVO: Löschung über Kern und alle Module (#24, Teil a)** (`8428763`): Die Löschung eines Kontos stößt die Löschung in jedem Modul an, auch wenn die Person noch aktives Mitglied ist (Entscheidung vom 2026-11-04). Bitte bestätigen.
- **DSGVO: Löschung auf Antrag (#24, Teil b)** (`e3dee6e`): Nach dem Einspielen eines Backups werden frühere Löschungen wiederholt; das Löschprotokoll enthält keine Namen. Bitte einmal auf der Test-VM prüfen, dass eine gelöschte Person nach der Wiederherstellung wieder verschwindet.
- **SDK: vos-records.v2 Teil b (#45)** (`cd4fda3`): Das Verzeichnis nennt für Push und Anmeldung die Rechtsgrundlagen je Anbieter. Die Zeile bittet ausdrücklich, den Stand des Abkommens mit den USA (Stand 2026-11) selbst nachzuprüfen.
- **Import #27 c-i: Mitglieder aktualisieren** (`31a7ab4`): Ein Import überschreibt Vorname, Nachname, Eintritt und Austritt bestehender Mitglieder und kann einen Austritt eintragen. Der Schutz des letzten Administrators gilt dabei. Bitte bestätigen.
- **Export #28 c-iii** (`7317694`): Der Vereins-Export enthält das Bestandsbuch der Imkerei einschließlich gesperrter Einträge, mit Lieferant und anwendender Person. Bitte bestätigen, wer diesen Export ziehen darf.
- **Vereinsstruktur Teil 1b** (`08c0360`): Zugehörigkeiten zu Abteilungen lassen sich importieren und exportieren; die Zeile verweist auf besonders geschützte Daten nach Artikel 9. Bitte bestätigen, dass der Hinweis in der Oberfläche ausreicht.
- **Export-Assistent Teil b-i: XLSX und Rollen (#28)** (`c885c5d`): Handprüfung offen: eine Beispiel-Datei in LibreOffice und Excel öffnen; es darf kein Reparaturhinweis erscheinen, und Formel-Versuche müssen als Text stehen.
- **Export-Assistent Teil b-ii: Kalender und CLI (#28)** (`425ea50`): Handprüfung offen: die Kalenderdatei in Thunderbird und Google importieren. Vereinstermine für alle lassen sich ohne eigenes Recht exportieren; bitte bestätigen.

### Alle Zeilen des Pakets

- Modulverwaltung: Folgen und Meldung bei fehlendem Image – `e165bad`
- SDK: Vertrag für /vos/export, /vos/erase, /vos/records (Teil a) – `5a354b9`
- DSGVO: Auskunft als ZIP (#23, Teil a) – `e723a85`
- DSGVO: Löschung über Kern und alle Module (#24, Teil a) – `8428763`
- DSGVO: Auskunft mit allen Kerndaten (#23, Teil b) – `f945209`
- DSGVO: Löschung auf Antrag (#24, Teil b) – `e3dee6e`
- DSGVO: Verarbeitungsverzeichnis (#25) – `ae4b661`
- Kern: Datenauskunft ohne 404 – `8b9b318`
- DSGVO: Angaben zum Verantwortlichen (#44) – `6f40819`
- SDK: Vertrag vos-records.v2 (#45, Teil a) – `24c6714`
- SDK: vos-records.v2 Teil b (#45) – `cd4fda3`
- Export-Assistent: Mitgliederliste (#28, Teil a) – `9a30ef3`
- Export-Assistent Teil b-i: XLSX und Rollen (#28) – `c885c5d`
- i18n Teil c-i: Sprache am Konto (#12) – `d197e5f`
- Import-Assistent: Mitgliederliste aus CSV (#27, Teil a) – `66fb8a1`
- Export-Assistent Teil b-ii: Kalender und CLI (#28) – `425ea50`
- Import XLSX und CLI (#27) – `9d368bd`
- Export Moduldaten #28 c-i – `eabe12b`
- Import #27 c-i: Mitglieder aktualisieren – `31a7ab4`
- Export #28 c-ii: Völkerliste – `5f54754`
- Export #28 c-iii – `7317694`
- i18n #12 c-iii – `33f8aae`
- Import #27 c-ii – `298cfe7`
- Vereinsstruktur Teil 1b – `08c0360`
- Beiträge V1-2 Löschung/Auskunft Mitglieder – `5ebc1b05`

## Paket 10: Imkerei: Bestandsbuch, Verkauf, Daten im Browser und Kartendienste (64 Zeilen)

Das größte Paket: Das Modul Imkerei mit Ständen, Völkern, Durchsichten, Freigaben für Helfer, dem Bestandsbuch für Tierarzneimittel, Honig-Chargen, Verkauf und der Erfassung ohne Netz. Schlimmstenfalls wird ein Bestandsbuch-Eintrag zu früh gelöscht oder falsch gerundet, ein Helfer sieht mehr als den freigegebenen Stand, oder Notizen bleiben unverschlüsselt auf einem fremden Handy liegen. Neue Abhängigkeiten sind Leaflet, date-fns, eingebettete GeoNames-Daten und für Tests fake-indexeddb.

**Empfehlung:** Stichprobe von 8 genannten Zeilen, den Rest pauschal abhaken. Die meisten Zeilen sind Fachfunktionen mit Export und Löschweg nach festem Muster; wichtig sind nur die gesetzlichen Fristen, der Verkauf und die Daten, die das Gerät oder ein Kartendienst erhält.

### Die wichtigsten Punkte

- **Imkerei: Bestandsbuch-Frist ab Jahresende** (`474cb90`): Gesperrte Einträge des Bestandsbuchs bleiben bis zum 1. Januar des sechsten Jahres nach dem jüngsten Eintrag und werden dann gelöscht; die Frist verlängert sich, solange das Buch weitergeführt wird. Bitte die Frist bestätigen.
- **Imkerei 1d-i: Behandlungen, Tierarzneimittel-Lager, Sperre** (`695bdbe`): Tierarzneimittel-Einträge werden bei einer Löschanfrage gesperrt statt gelöscht. Die Rechtsfrage dazu gilt laut Zeile seit dem 2026-10-27 als entschieden. Bitte nur zur Kenntnis nehmen.
- **Imkerei 3e-i: Verkauf im Kern** (`5bc56e4`): Der Verkauf speichert Kunden und eine Kopie der Käuferdaten mit Fristen von 3 beziehungsweise 10 Jahren und hat einen Schalter „gewerblich“. Bitte die beiden Fristen und die Wirkung des Schalters bestätigen.
- **Imkerei DATEV-Export** (`7691f80`): Der DATEV-Export nutzt die Konten 8192 und 4184 mit 0 Prozent ab 2026. Die Zeile bittet, das mit dem Steuerbüro abzugleichen.
- **Imkerei 2g-i: Offline-Erfassung** (`2c63ad2`): Ohne Netz erfasste Durchsichten liegen bis zu 14 Tage unverschlüsselt im Browser des Geräts. Eine Löschanfrage erreicht den Browser nicht. Die Abwägung steht in der Spezifikation; bitte bestätigen.
- **Imkerei 2g-ii-c-ii-a: bestehende Durchsicht ohne Netz bearbeiten** (`a2466c5`): Für die Bearbeitung ohne Netz speichert der Browser je Volk drei Durchsichten der letzten 90 Tage mit Notizen, 7 Tage lang (Entscheidung „Variante A“). Bitte bestätigen.
- **Imkerei 2h-iii-b: Adresssuche über Nominatim** (`2fb7186`): Die Adresssuche schickt nach einem Klick den Suchbegriff und die IP-Adresse vom Browser an nominatim.openstreetmap.org; ähnlich lädt die Karte Kacheln von einem Kartendienst. Bitte bestätigen, dass der Klick als Einwilligung genügt.
- **Imkerei 3c-i: Honig-Chargen und Abfüllung** (`f6420ee`): Honig-Chargen und Abfüllung: Die Zeile nennt einen Punkt „R4 offen“. Die spätere Zeile „Imkerei 3c-ii“ meldet R1 bis R5 als freigegeben am 2026-11-19. Bitte bestätigen, dass R4 damit erledigt ist.

### Alle Zeilen des Pakets

- Imkerei Etappe 1a: Go-Backend – `c27a46e`
- Imkerei 1b: Helfer und Freigaben – `ce09d90`
- Imkerei 1c-i: Durchsichten und Zargen – `74341f7`
- Imkerei 1c-ii-a: Aktionen und Zargen-Protokoll – `efce80d`
- Imkerei 1c-ii-b: Bewertung berechnen – `3316548`
- Imkerei 1c-ii-c: Sammel-Durchsicht, Stand-Modus, Schnellkontrolle – `c2c9f91`
- Imkerei 1c-ii-d: Statuswechsel und Ableger – `32e71d4`
- Imkerei 1d-i: Behandlungen, Tierarzneimittel-Lager, Sperre – `695bdbe`
- Imkerei 1c-ii-e: eigene Futtersorten – `2ebefb7`
- Imkerei: Bestandsbuch-Frist ab Jahresende – `474cb90`
- Imkerei: Bestandsbuch-Frist in lokaler Zeit – `bdabbd1`
- Imkerei 2c-i: Stand-Modus, Schnellkontrolle, Speicher-Stelle – `805cce7`
- Imkerei 2c-ii: Sammel-Durchsicht – `264161c`
- Imkerei 2g-i: Offline-Erfassung – `2c63ad2`
- Imkerei 2g-Konto: Offline-Abgleich nur fürs eigene Konto – `a5a43cb`
- Imkerei 2g-ii-a: Sammel-Durchsicht idempotent im Backend – `e234979`
- Imkerei 2g-ii-b: Sammel-Durchsicht ohne Netz – `cabaddd`
- Imkerei 2g-ii-e: Warnung bei wartenden Offline-Einträgen – `ca23657`
- Imkerei 2g-ii-c-i: Durchsicht und Schnellkontrolle am Volk ohne Netz – `5ca276a`
- Imkerei 2g-ii-d: Planen ohne Netz – `4633afa`
- Imkerei 2g-ii-c-ii-a: bestehende Durchsicht ohne Netz bearbeiten – `a2466c5`
- Imkerei 2g-ii-c-ii-b-i: wartende eigene Durchsichten bearbeiten – `e6e22db`
- Imkerei 2h-i: Karte der Stände – `e39e039`
- Imkerei: Sammeljob kleine Offline-Folgen – `ec8b77d`
- Imkerei 2h-ii: Übersichtskarte aller Stände – `aef36b3`
- Imkerei 2d-i: Behandlung als Aktion, eigene Mittel – `b4c7406`
- Imkerei 2g-ii-c-ii-b-ii: geplante Durchsicht ohne Netz erfassen – `bc3f408`
- Imkerei: Behandlungsmengen ohne Rundungsverlust – `d5b8613`
- Imkerei 2h-iii-a: eigener Ortsindex – `4e6ba12`
- Imkerei 2g-ii-c-ii-b-iii: Durchsicht ohne Netz löschen – `95189bb`
- Imkerei 2d-ii-a: Lager in der Oberfläche – `58a3a5a`
- Imkerei 2d-iii: Bestandsbuch und Betriebsdaten in der Oberfläche – `f5e777c`
- Imkerei: Sammeljob Offline-Folgen – `44306ff`
- Imkerei: Sammeljob Folgen Behandlungen, Lager, Mengen – `4c3766b`
- Imkerei 2d-ii-b: Chargen-Vorschlag, Lagerposten zurückholen – `17bab8c`
- Imkerei 2h-iii-b: Adresssuche über Nominatim – `2fb7186`
- Imkerei 2e: Freigaben in der Oberfläche – `16bff16`
- Imkerei: Kontobindung der Offline-Warteschlange zentral – `b0e116d`
- Imkerei 2f-i: Startseite Übersicht – `ee9be6d`
- Imkerei 2f-ii: Diagramme am Volk – `82ae092`
- Imkerei: Sammeljob Folgen Aktionen, Ableger, Navigation, Freigaben – `7363957`
- Imkerei 2f-iii: Lageplan der Völker – `cfcb30e`
- Imkerei 2b-iii-c: Durchsicht aus der Planung mit Vorbelegung – `f5e5cc8`
- Imkerei 2b-iii-d: Sammel-Durchsicht aus fälligen Völkern – `4f90b0f`
- Imkerei: Sammeljob Planung, Sammel-Durchsicht, Lageplan, i18n-Test – `ee5cd76`
- Imkerei: Zeitzone des Vereins im Backend – `633377b`
- Imkerei: Helfer sehen Halterin und Chargen, Link Futtersorten weg – `19a27a7`
- Imkerei 3a-i Honigernte – `f069f0c`
- Imkerei 3a-ii Ernte-Oberfläche – `383e12e`
- Imkerei 3b Lager – `0c31fe9`
- Sammeljob 9: Imkerei-Kleinkram – `b2d2009`
- Imkerei 3c-i: Honig-Chargen und Abfüllung – `f6420ee`
- Imkerei 3c-ii: Honig-Oberfläche und Etiketten – `84fe99d`
- Imkerei: Gebinde statt Glasarten – `d46193b`
- Imkerei 3d: Belege – `2ed77f5`
- Imkerei 3e-i: Verkauf im Kern – `5bc56e4`
- Imkerei 3e-ii: Verkauf in der Oberfläche – `8b8cad3`
- Imkerei W1 Varroa – `d64194c`
- Imkerei W2 Offline-Aktionen – `6dda96c`
- Imkerei W3 Aufgaben – `420bb74`
- Imkerei W4 Königinnen – `e1f605d`
- Imkerei W5 Wanderung – `029fc4a`
- Imkerei DATEV-Export – `7691f80`
- Imkerei: Hilfe Wanderung/Jahresbilanz und Kleinkram W1/W4/W5 – `a35a3594`

## Paket 11: Chat (10 Zeilen)

Das Modul Chat speichert Nachrichten, Gruppen und Dateien und meldet dem Kern Benachrichtigungen und Zähler für Ungelesenes. Schlimmstenfalls bleibt nach einer Löschung ein Rest (zum Beispiel im Suchindex), oder eine Datei wird an jemanden ausgeliefert, der nicht im Gespräch ist. Geld und gesetzliche Aufbewahrung sind nicht berührt.

**Empfehlung:** pauschal abhaken, nachdem die 3 genannten Punkte zur Kenntnis genommen sind. Das Modul hat feste Löschwege nach dem gemeinsamen Vertrag, und die Browserprüfung deckt es inzwischen ab.

### Die wichtigsten Punkte

- **Chat Teil 2a: Oberfläche** (`5b83ce5`): Jedes Konto kann mit jedem anderen Konto ein Direktgespräch beginnen. Bitte bestätigen, dass das in jedem Verein gewollt ist.
- **Chat Teil 3a: Dateien** (`3a96d85`): Dateien: 25 MiB je Datei, 5 GiB insgesamt, gleiche Dateien werden nur einmal gespeichert. Die Zeile nennt ein Restrisiko: Über Kontingent oder Zeitverhalten könnte jemand erkennen, ob eine Datei schon vorhanden ist. Bitte dieses Restrisiko annehmen oder ablehnen.
- **Chat Teil 3d-i: Gruppen aus Rollen** (`9baeb82`): Gruppen können an Rollen hängen; der Abgleich entfernt Mitglieder, die die Rolle verlieren, aus der Gruppe. Bitte bestätigen.

### Alle Zeilen des Pakets

- Modul: Chat (Teil 1) – `96210f2`
- Chat Teil 2a: Oberfläche – `5b83ce5`
- Chat Teil 3a: Dateien – `3a96d85`
- Chat Teil 3b-i: Benachrichtigungen ohne Text, Stummschalten – `eda90c6`
- Chat Teil 3b-ii: Ungelesen-Zähler – `325640f`
- Chat: Sammeljob kleine Folgen – `01b34c7`
- Chat-Suche – `eb15d1e`
- Chat Teil 3d-i: Gruppen aus Rollen – `9baeb82`
- Chat 3d-ii: Rollengruppen in der Oberfläche – `69e743d`
- Sammeljob Chat – `aae9a30`

## Paket 12: Werkzeuge, Tests, Übersetzungs-Prüfung und gemeinsame Oberflächen-Bausteine (16 Zeilen)

Diese Zeilen ändern Prüfskripte, die Browserprüfung, den Testkern, die Prüfung der Übersetzungen und die gemeinsame Menüleiste. Sie stehen in der Liste, weil sie Skripte oder ausgelieferte Dateien anfassen. Schlimmstenfalls meldet eine Prüfung fälschlich „grün“; Daten von Mitgliedern sind nicht berührt, und mehrere Zeilen sagen ausdrücklich „kein Produktivcode“ oder „nicht im Release“.

**Empfehlung:** pauschal abhaken. Keine Zeile enthält eine fachliche Regel, und ein Fehler würde sich bei der nächsten Prüfung selbst zeigen.

### Die wichtigsten Punkte

- **i18n Teil b (#12)** (`9310a52`): Die Platzhalter in den Texten der Leiste heißen jetzt {{x}}. Module, die eigene Texte an die Leiste geben, müssen dazu passen; die Zeile bittet, das zu prüfen.
- **i18n Teil a (#12)** (`eee4cf2`): Findet sich für eine Person keine passende Sprache, ist die Standardsprache jetzt Englisch. Bitte bestätigen, dass das für deutsche Vereine gewollt ist.

### Alle Zeilen des Pakets

- SDK: gemeinsames Modul-Menü `<vos-nav>` – `d508aa4`
- Browserprüfung: Image-Namen je Worktree eindeutig – `fb91374`
- Tests: wackelige Tests unter Last stabilisieren – `3edb21e`
- Browserprüfung: report.md mit allen Abläufen – `1e1b37c`
- Browserprüfung für Kern-Seiten – `75c54c1`
- Browserprüfung: Chat-Modul – `0457aeb`
- Sammeljob: CLI, Testkern-Hinweisseite, SDK-Leiste – `964d192`
- i18n Teil a (#12) – `eee4cf2`
- i18n Teil b (#12) – `9310a52`
- i18n Teil c-ii-a (#12) – `657d8d2`
- browsercheck: gescheiterte Tests werten – `8c21641`
- Sammeljob 8: Texte Gäste, Rollen, Am Computer – `195c16d`
- Sammeljob 10: Kleinkram – `14d20fc`
- Finanzen F10-i: Browserprüfung mit abgeschlossenem Vorjahr – `dc8e2c01`
- Finanzen F10-ii: Browserprüfung Kassenprüfung – `37c34efd`
- Finanzen F10-iii: Browserprüfung Übertragskorrektur – `d9ce486e`

## Kontrolle

Offene Zeilen in der Quelle: **317**. Summe der Zeilen aller Pakete: **317**. Die Zahlen sind gleich, keine Zeile fehlt und keine steht doppelt.

Nachgezählt wurde so:

```sh
# offene Zeilen in der Quelle
awk '/^## Nachträglich prüfen/{f=1;next} /^## /{f=0} f' factory/backlog.md | grep -c '^- \[ \]'
# Zeilen in den Paketen dieser Datei
awk '/^### Alle Zeilen des Pakets/{f=1;next} /^#/{f=0} f && /^- /' factory/nachpruefung.md | wc -l
```

Je Paket: Paket 1 = 13, Paket 2 = 19, Paket 3 = 44, Paket 4 = 14, Paket 5 = 40, Paket 6 = 18, Paket 7 = 39, Paket 8 = 15, Paket 9 = 25, Paket 10 = 64, Paket 11 = 10, Paket 12 = 16.
