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

- **Finanzen F4d-vi: Vier-Augen für Kontoänderungen** (`b33a8cf4`): Diese Regel hat der Orchestrator festgelegt, der Maintainer hat nur nicht widersprochen: Sechs Kontoänderungen brauchen eine zweite Person (Anlegen, Deaktivieren, Reaktivieren, Kassenart, Teilkassen-Zuordnung, Anfangsbestand). Frei bleiben Name, Standard-Bereich, IBAN-Endziffern und gewöhnliche Umbuchungen; die Rolle für Benachrichtigungen war hier noch frei und braucht seit F4d-ix (`7fc32935`) ebenfalls eine Freigabe. Bestätigende ohne Leserecht sehen Rollennamen und Bestände des Kontos. Außerdem fehlt die Datei des zweiten Oberflächen-Reviews. Bitte ausdrücklich bestätigen.
- **Finanzen F4d-ii Vier-Augen für Ausschalten und Jahresabschluss** (`4dc2dd90`): Das Ausschalten des Vier-Augen-Prinzips und der Jahresabschluss werden zum Antrag. Es gibt bewusst keinen Notausgang im Modul; der Ausweg führt über die Verwaltung des Kerns. Das Recht „Buchen“ allein reicht zum Bestätigen dieser beiden Anträge nicht. Bitte bestätigen, dass ein kleiner Verein mit nur einer berechtigten Person damit zurechtkommt.
- **Finanzen F4d-i Vier-Augen (Backend, Storno)** (`c1f74ccc`): Mehrere Festlegungen stammen aus der Empfehlung der Spezifikation: wer ein Storno freigibt (das Recht „Bestätigen“ oder „Buchen“ eines anderen Kontos, eine Teilkasse nie), der Schalter ist ab Werk aus, und es gibt keine Sperre, wenn nur eine berechtigte Person existiert. Bitte bestätigen.
- **Finanzen F4d-iii Oberfläche Freigaben** (`f12d6d7e`): Die Zeile sagt, das Ein- und Ausschalten sei mit dem Recht „Kasse einrichten“ frei und werde nur protokolliert. Die spätere Zeile F4d-ii macht das Ausschalten zum Antrag. Bitte in der Oberfläche prüfen, dass das Ausschalten heute wirklich eine zweite Person braucht.
- **Finanzen F4d-viii: Vier-Augen für Festkasse öffnen und schließen** (`9be59db8`): Festkasse öffnen und schließen darf bestätigen, wer „Bestätigen“ hat oder wer „Einrichten“ und „Buchen“ zusammen hat. Die Zeile nennt eine bekannte Lücke (Konto direkt anlegen oder deaktivieren umgeht die Kontrolle), die erst F4d-vi schließt. Bitte bestätigen, dass die Lücke jetzt zu ist.
- **Finanzen F4d-vii: Vier-Augen für die Differenz der Kassenzählung** (`76a2e2a4`): Eine Zähldifferenz wird erst mit der Bestätigung gebucht (Variante A, Entscheidung vom 2026-12-01). Frei bleiben die Zählung ohne Differenz, die offene Ladenkasse und eine gewöhnliche Ausgabe oder Umbuchung vor der Zählung. Bestätigende ohne Leserecht sehen Stückelung, Beträge und Kategorienamen. Bitte bestätigen, dass die freien Wege gewollt sind.
- **Finanzen F4d-ix: Vier-Augen für die Rolle für Benachrichtigungen** (`7fc32935`): Die Rolle für Benachrichtigungen zu ändern braucht eine Freigabe. Frei bleiben der Wechsel zwischen „leer“ und „vorstand“ sowie das Einschalten von Vier-Augen samt Rolle im selben Schritt. Bitte bestätigen.
- **Finanzen F3b** (`cf72e41c`): Teilkassen werden über Rollen des Kerns zugeordnet, und ein Abteilungskassierer darf in seiner Kasse stornieren (Entscheidung vom 2026-11-26). Bitte einmal mit einer Testperson prüfen, dass sie keine fremde Kasse sieht.

### Alle Zeilen des Pakets

- Finanzen F3b – `cf72e41c`
- Finanzen F3c-ii – `2d40efcf`
- Finanzen F3c-iii: Teilkasse mit Leserecht – `858ca96a`
- Finanzen F3c-iv: Gegenkonto einer Umbuchung – `725c49e8`
- Finanzen F11: Zeitlimits für Anfragen an den Kern (3 s, ein gemeinsamer Rollenabruf, fail-closed) – `c259d7f5`
- Finanzen F4d-i Vier-Augen (Backend, Storno) – `c1f74ccc`
- Finanzen F4d-iii Oberfläche Freigaben – `f12d6d7e`
- Finanzen F4d-ii Vier-Augen für Ausschalten und Jahresabschluss – `4dc2dd90`
- Finanzen F4d-v: Benachrichtigung „Freigabe wartet“ – `56d8a410`
- Finanzen F4d-viii: Vier-Augen für Festkasse öffnen und schließen – `9be59db8`
- Finanzen F4d-vi: Vier-Augen für Kontoänderungen – `b33a8cf4`
- Finanzen F4d-vii: Vier-Augen für die Differenz der Kassenzählung – `76a2e2a4`
- Finanzen F4d-ix: Vier-Augen für die Rolle für Benachrichtigungen – `7fc32935`

## Paket 2: Beiträge: Lastschrift, Mandate und Sollstellung (19 Zeilen)

Das Modul Beiträge speichert Bankverbindungen, erzeugt Dateien für den Lastschrifteinzug und bucht Zahlungen, Rücklastschriften und Gebühren. Schlimmstenfalls zieht der Verein falsche Beträge ein, eine Bank lehnt die Datei ab, oder eine Bankverbindung wird für Unberechtigte sichtbar. Die Rechtspunkte (Fristen, Gebühren, Wortlaute) wurden laut den Zeilen am 2026-11-23 und 2026-11-24 freigegeben; offen sind vor allem die Proben auf der Test-VM und bei echten Banken.

**Empfehlung:** Stichprobe von 8 genannten Zeilen, dazu der Banktest. Die Regeln sind bereits freigegeben, aber hier fließt echtes Geld, und der Test mit echten Banken steht ausdrücklich noch aus.

### Die wichtigsten Punkte

- **Beiträge B3a-1 Einzugslauf** (`a571fe2e`): Vor dem ersten echten Einzug muss eine Testdatei bei Sparkasse, Volksbank und einer Direktbank eingereicht werden. Einzugsläufe werden 8 Jahre aufbewahrt. Bitte den Banktest als eigene Aufgabe einplanen.
- **Beiträge B2b Mandate** (`bf8f3034`): Die Bankverbindung des Vereins (Gläubiger) konnte hier mit dem Recht „Einrichten“ ohne frische Bestätigung geändert werden; als Auflage sollte B3a das nachholen. Bitte bestätigen, dass die Änderung im Einzugslauf jetzt wirklich bestätigt werden muss. Mandate verfallen nach 36 Monaten.
- **Beiträge B2a Mandate** (`546ccd49`): Die Bankverbindung wird verschlüsselt gespeichert, Anfang und letzte vier Stellen stehen im Klartext. Jedes Anzeigen der vollen Nummer wird 2 Jahre protokolliert, beendete Mandate bleiben 14 Monate. Auf der Test-VM ist noch zu prüfen, was nach dem Einspielen eines Kern-Backups passiert.
- **Beiträge B1b Sollstellung** (`4fe0d558`): Sollposten und Zahlungen sind unveränderlich und bleiben bis zum 31.12. plus 8 Jahre. Bei einer Löschanfrage werden sie gesperrt statt gelöscht. Bitte die Frist bestätigen.
- **Beiträge B3b-1 Rücklastschrift/Wiedereinzug** (`7eb8c376`): Bei einer Rücklastschrift wird die Bankgebühr als neuer Sollposten an das Mitglied weitergegeben, außer bei fehlendem Mandat (Grund MD01). Bei MD01 und geschlossenem Konto wird das Mandat ungültig. Bitte bestätigen.
- **Beiträge B6 Abrechnung je Abteilung** (`e6484864`): Die Abrechnung je Abteilung zeigt Summen; Zeilen mit nur ein oder zwei Mitgliedern sind personenbezogen. Für Druck und CSV gibt es kein Prüfprotokoll. Der Rechtspunkt R10 wurde vom Orchestrator auf einen späteren Job verschoben. Bitte bestätigen.
- **Beiträge B9-ii Rollenvorschläge und Menügruppe** (`2c6d30a6`): Die Rollenvorschläge „kassenpruefer“ und „vorstand“ bekommen das Leserecht der Beiträge. Wer den Vorschlag übernimmt, erweitert eine bestehende Rolle, und die Inhaber sehen sofort Ermäßigungen je Mitglied und Mandate mit verdeckter Bankverbindung. Bitte bestätigen, dass das gewollt ist.
- **Beiträge B9-i Feed für die Vereinskasse** (`0c75e39a`): Das Modul meldet der Vereinskasse je Einzugslauf eine Sammelsumme, Rücklastschriften einzeln und sonst Tagessummen, nie Mitglieder oder Bankverbindungen. Die Körnung wurde am 2026-11-30 freigegeben; bitte einmal im Eingangskorb ansehen.

### Alle Zeilen des Pakets

- Beiträge B1a: Modul-Gerüst – `627f738b`
- Beiträge B1b Sollstellung – `4fe0d558`
- Beiträge B4a Oberfläche – `bb08649e`
- Beiträge B2a Mandate – `546ccd49`
- Beiträge B4b-i Zahlungen – `4462c737`
- Beiträge B2b Mandate – `bf8f3034`
- Beiträge B4b-ii Einrichtungs-Assistent – `9976f152`
- Beiträge B3a-1 Einzugslauf – `a571fe2e`
- Beiträge B3a-2 Buchen/Zurückweisen – `40a5f320`
- Beiträge B5-i Oberfläche Mandate/Einzug – `bcd068d6`
- Beiträge B3b-2 Vorabankündigung/Kassenprüfung – `a4d56cba`
- Beiträge B5-ii Oberfläche Buchen/Zurückweisen – `26792076`
- Beiträge B3b-1 Rücklastschrift/Wiedereinzug – `7eb8c376`
- Beiträge B5-iii Oberfläche Rücklastschrift/Wiedereinzug – `b6094832`
- Beiträge B5-iv Liste/Kassenprüfung – `6d145490`
- Beiträge: SEPA-Gläubigername aus dem Kern vorbelegen – `4fdbec5c`
- Beiträge B6 Abrechnung je Abteilung – `e6484864`
- Beiträge B9-i Feed für die Vereinskasse – `0c75e39a`
- Beiträge B9-ii Rollenvorschläge und Menügruppe – `2c6d30a6`

## Paket 3: Kern: Rechte, Rollen, Gruppen, Gastkonten und was Module sehen dürfen (44 Zeilen)

Diese Zeilen führen neue Rechte ein oder ändern, wer welche Mitgliederdaten sieht und bearbeitet: Rollen über Gruppen, der Geltungsbereich für Abteilungsleitungen, Gastkonten für Helfer, der Rollen-Editor und die Wege, über die Module Daten aus dem Kern abrufen. Schlimmstenfalls bekommt eine Person über eine Gruppe oder einen Bereich mehr Rechte als gedacht, oder ein Modul erhält Namen und Anschriften, ohne dass der Vorstand zugestimmt hat. Viele Zeilen haben eine offene Handprüfung auf der Test-VM.

**Empfehlung:** Stichprobe von 8 genannten Zeilen; die offenen Handprüfungen auf der Test-VM ersetzen den Rest. Die Technik wurde je Job geprüft, aber das Zusammenspiel von Gruppen, Bereich und Gästen zeigt sich erst beim Durchspielen mit Testpersonen.

### Die wichtigsten Punkte

- **Vereinsstruktur Teil 3-i: Rollen über Gruppen im Kern** (`7db41ca`): Rollen können jetzt an Gruppen hängen, auch an Gruppen mit Regel. Wer in die Gruppe rutscht, erhält die Rolle. Bitte bestätigen, dass die Warnung beim Binden einer Rolle an eine Regelgruppe ausreicht und der letzte Administrator weiter geschützt ist.
- **Vereinsstruktur Teil 4-iii Schreiben im Bereich** (`4cdd0b6f`): Abteilungsleitungen dürfen Mitglieder in ihrem Bereich anlegen und ändern. Bitte mit einer Testperson prüfen, dass sie kein Mitglied einer anderen Abteilung ändern kann.
- **Gastkonten Job 1** (`03a05f9`): Gastkonten melden sich über einen Link an und sind zentral gesperrt für alles, was nicht ausdrücklich freigegeben ist. Der Schalter ist ab Werk aus. Bitte bestätigen, dass er aus bleiben soll, bis die Handprüfungen der Gast-Zeilen erledigt sind.
- **Kritische Verwaltungsaktionen nur am Computer** (`755ca3f`): Rollen, Module, Terminal und das Löschen von Mitgliedern sind am Handy gesperrt. Die Ausnahme „Desktop-Ansicht“ hebt die Sperre auf und hinterlässt einen Eintrag im Prüfprotokoll. Bitte bestätigen, dass diese Ausnahme gewollt ist.
- **Kern K-A Anschrift für Module** (`edc8d9f1`): Module erhalten Anschriften nur mit einem eigenen Recht und einer gespeicherten Zustimmung, die bei Installation, Update oder Einrichten abgefragt wird (R15, freigegeben am 2026-11-24). Bitte den Zustimmungstext einmal lesen.
- **Kern: Mitgliederverzeichnis für Module** (`564e220`): Jedes Modul mit dem Recht „core.members.read“ erhält Anzeigename und Kennung aller aktiven Konten. Bitte bestätigen, dass das für Chat und Imkerei so gewollt ist.
- **Kern K4 Stammdaten** (`b439df8`): Wer ein Stammdaten-Feld (zum Beispiel das Geburtsdatum) ausschaltet, löscht die dort gespeicherten Angaben. Bitte bestätigen, dass die Oberfläche davor deutlich warnt.
- **Kern K-S2: Vereinsname für Module** (`4af6f638`): Jedes Modul darf den Vereinsnamen ohne Berechtigung abrufen (Entscheidung vom 2026-11-27). Bitte nur zur Kenntnis nehmen.

### Alle Zeilen des Pakets

- Austritt zurücknehmen, recover-Hinweis, member_left_on – `8f1cb96`
- Kern: Mitgliederverzeichnis für Module – `564e220`
- Sammeljob: vos-core help, Austritt-Folgen – `a31c3cd`
- Rollen: Es muss immer ein Admin geben – `e612042`
- Stand-Datei (#18) – `5c3d803`
- 403 mit fehlendem Recht – `0f31bd7`
- Transport #19d-i: Rollen-Definitionen – `b11070a`
- Vereinsstruktur Teil 1a – `13804ec`
- Kleinkram VM-Test (#48, #49) – `0a06e2b`
- Rollen-Editor (#50) – `1e17bbf`
- Gastkonten Job 1 – `03a05f9`
- Rollen-Vorschläge für Module – `5a8b2e6`
- Gastkonten Oberfläche – `47294a5`
- Gastkonten Job 3 – `4eea776`
- Gastkonten Job 4a – `d123cdc`
- Rollen-Seite mit Abhängigkeiten der Rechte – `db16619`
- Gastkonten Job 4b: Gäste in Modulen – `1e06f1c`
- Gastkonten Job 5: Imkerei-Helfer mit Gästen – `4ff684a`
- Kritische Verwaltungsaktionen nur am Computer – `755ca3f`
- Gastkonten Job 5b: Imkerei für Gäste am Handy – `a5c1554`
- Vereinsstruktur Teil 2a: Gruppen im Kern – `d3ac561`
- Vereinsstruktur Teil 2b: Gruppen-Oberfläche – `2e8aef0`
- Vereinsstruktur Teil 2c: Gruppen – Druck, Export, CLI – `5bfe578`
- Vereinsstruktur Teil 3-i: Rollen über Gruppen im Kern – `7db41ca`
- Vereinsstruktur Teil 3-ii: Oberfläche Rollen über Gruppen – `2ffe03f`
- Sammeljob 11: Kleinkram Gruppen, Rollen, Epoch-Test – `8591fe2`
- Vereinsstruktur Teil 3b-i: Transport der Struktur – `fcd680f`
- Vereinsstruktur Teil 3b-ii: Transport-Oberfläche – `33cfce8`
- Kalender Vereinstermine – `827b60d`
- Kern K4 Stammdaten – `b439df8`
- Kern K2 Systemzustand – `22477f9`
- Vereinsstruktur Teil 4-i Geltungsbereich – `7fa9e7f`
- Beiträge V1-1 Rückweg-API – `fa091e8`
- Vereinsstruktur Teil 4-ii – `d525f3a8`
- Vereinsstruktur Teil 4-iii Schreiben im Bereich – `4cdd0b6f`
- Vereinsstruktur Teil 4-iv: Bearbeiten und Anlegen für Abteilungsleitungen – `772a3929`
- Kleinkram Kalender, 4-ii, 4-iv – `36500098`
- Kleinkram Kern V2/Backup/K5-ii-e – `1c3d8ba1`
- Kern K-A Anschrift für Module – `edc8d9f1`
- Kern K-F3 – `2f60ae05`
- Kern K-F1 – `380d343c`
- Kern K-S1: Selbstbedienung der Module – `cbdc8df8`
- Kern K-S2: Vereinsname für Module – `4af6f638`
- Kern K-F3: Buchungsvorschläge im Zustimmungsdialog – `3d05466b`

## Paket 4: Anmeldung, Sitzungen, Schlüssel und die Grenze zwischen Kern und Modul (14 Zeilen)

Hier geht es um die Grundlagen der Sicherheit: wie sich der Kern gegenüber Modulen ausweist, wie Module zurück zum Kern sprechen, wie lange ein Gerät angemeldet bleibt und wo Schlüssel liegen. Schlimmstenfalls kann ein Modul sich als ein anderes ausgeben, eine gestohlene Sitzung bleibt monatelang gültig, oder ein Schlüssel ist für die falschen Prozesse lesbar. Ein Fehler hier wirkt auf alle Module zugleich.

**Empfehlung:** Stichprobe von 6 genannten Zeilen. Es gibt hier kaum fachliche Entscheidungen, aber die wenigen Punkte mit Dateirechten und Laufzeiten sollte ein Mensch einmal bewusst gesehen haben.

### Die wichtigsten Punkte

- **Angemeldet bleiben auf dem Handy** (`9f6d19e`): Ein Handy bleibt 90 beziehungsweise 180 Tage angemeldet; das Token wird bei jeder Nutzung gewechselt, und eine Wiederverwendung wird erkannt. Bitte die beiden Fristen bestätigen und die Handprüfung auf dem Handy nachholen.
- **Rückweg vom Modul zum Kern (Teil 4)** (`fe382b4`): Der Socket für den Rückweg vom Modul zum Kern ist für alle beschreibbar (Rechte 0666) und liegt in einem Ordner mit eingeschränkten Rechten; die Zuordnung zum Modul hängt am Socket. Bitte bestätigen, dass diese Bauweise bekannt und gewollt ist.
- **Beiträge V3b core.key-Schutz** (`e54eab73`): Der Kern startet nicht mehr, wenn die Datenbank da ist, aber der Schlüssel „core.key“ fehlt. Mit dem neuen Befehl „--new-core-key“ lässt sich ein neuer Schlüssel erzeugen. Bitte die Wiederherstellung nach docs/backup.md einmal auf der Test-VM durchspielen.
- **Beiträge V3a Modul-Datenschlüssel** (`544c55d`): Der Datenschlüssel eines Moduls liegt mit den Rechten 0644 in einem Ordner mit 0700. Auf der Test-VM ist zu prüfen, dass der Container ihn unter rootless Docker lesen kann und sonst niemand.
- **Lokaler Test: public_url *.localhost** (`deb13af`): Cookies heißen jetzt immer mit dem Präfix „__Host-“; doppelte Cookies gelten als abgemeldet. Bitte nach einem Update einmal prüfen, dass bestehende Anmeldungen sauber neu starten.
- **SDK Teil b-ii: Chat auf sdk/vosauth** (`20a118c`): Die Prüfung der Token im Chat ist strenger geworden (zum Beispiel ist der Name Pflicht). Nur zur Kenntnis: Ein älteres Modul eines Dritten könnte daran scheitern.

### Alle Zeilen des Pakets

- Kern: Pflicht-Endpunkte der Module nur mit Token des Kerns – `1c7260d`
- Module nach der Installation erreichbar – `576dd38`
- Rückweg vom Modul zum Kern (Teil 4) – `fe382b4`
- SDK Teil b-i: Paket sdk/vosauth – `2d9313b`
- SDK Teil b-ii: Chat auf sdk/vosauth – `20a118c`
- Sammeljob Imkerei-Karte, SDK-Testpaket, Chat-Dateien – `c18300b`
- Modul-Anmeldung folgt weiter (#53) – `4d9a432`
- Lokaler Test: public_url *.localhost – `deb13af`
- Angemeldet bleiben auf dem Handy – `9f6d19e`
- Sammeljob 7: Kern nach VM-Test – `41fcb9d`
- Beiträge V3a Modul-Datenschlüssel – `544c55d`
- Beiträge V3b core.key-Schutz – `e54eab73`
- Module: Einrichtungs-Assistent (V2) – `01ed1ef9`
- SDK X1a vosdatakey – `839a92e1`

## Paket 5: Betrieb: Paket, Backup, Modul-Updates, Transport, Web-Terminal und Lieferkette (40 Zeilen)

Diese Zeilen betreffen alles, was mit hohen Rechten auf dem Server läuft: das Debian-Paket und seine Dienste, die Backups, das Installieren und Aktualisieren von Modulen und des Kerns mit Rückweg, der signierte Katalog, Kataloge Dritter und das Web-Terminal. Schlimmstenfalls macht ein Update die Installation unbrauchbar, ein Backup lässt sich nicht zurückspielen, oder ein unsigniertes Modul wird installiert. Neue Abhängigkeiten in diesem Paket sind filippo.io/age mit filippo.io/hpke, github.com/coder/websocket, @xterm/xterm, busybox-static als Paket-Abhängigkeit, procps und moby/buildkit für den Bau.

**Empfehlung:** Stichprobe: die 8 genannten Zeilen lesen und die offenen Handprüfungen auf der Test-VM abarbeiten; den Rest pauschal abhaken. Ob ein Update oder Rückweg funktioniert, zeigt nur der Lauf auf der Test-VM, nicht das Lesen des Merge-Commits.

### Die wichtigsten Punkte

- **Betrieb #19c-i: Kern-Update mit Rollback** (`63f5365`): Ein Dienst mit Root-Rechten aktualisiert den Kern, prüft die Signatur des Release und geht bei Fehlern automatisch zurück. Kopien der Datenbank bleiben 7 Tage liegen. Die Probe mit einem echten und einem absichtlich kaputten Release steht noch aus.
- **Betrieb #20d** (`4ee0ca8`): Vor jedem Paket-Update laufen als Root die Backups von Kern und Modulen; schlägt eines fehl, bricht das Update ab. Mit „VOS_UPGRADE_WITHOUT_BACKUP=1“ lässt sich das übersteuern. Bitte bestätigen, dass dieser Schalter gewollt ist.
- **Betrieb #20c: Rückweg mit lokalem Schnappschuss** (`7eeae53`): Beim Modul-Update liegt bis zum Erfolg oder Rückweg eine unverschlüsselte Kopie der Moduldaten auf dem Server. Nach einem Rückweg muss eine zwischenzeitliche Löschung wiederholt werden. Bitte bestätigen.
- **Module #20b-iii-b: Herausgeber in der Oberfläche** (`87e7dfb`): Module fremder Herausgeber lassen sich jetzt auch über die Oberfläche installieren, mit Warnhinweis. Bitte bestätigen, dass das im ersten Release so offen sein soll.
- **Web-Terminal 21b** (`7dc85cb`): Das Web-Terminal bekommt das neue Recht „core.terminal.use“ und bringt die Abhängigkeit github.com/coder/websocket mit. Bitte bestätigen, wer dieses Recht ab Werk hat.
- **SBOM und Signatur (#30, Teil b)** (`1075743`): Releases werden mit einem SSH-Schlüssel signiert. Bitte den Fingerabdruck in packaging/allowed_signers (SHA256:Y5a25cbBI8cWEgqUt4rG6qW1/uMIYf9FIVVLKOgzcxE) mit dem eigenen Schlüssel vergleichen.
- **Kern K3-i Backup außer Haus** (`4101d8b`): Für die Kopie außer Haus gibt es einen neuen Systembenutzer und einen Dienst, der fremde Dateien lesen darf. Die Abnahme nach docs/abnahme-debian-vm.md Abschnitt 9 steht aus.
- **Deployment: Katalog und Mindest-Kernversion** (`df4ddca3`): Der Katalog soll künftig aus einem frischen Klon außerhalb der Fabrik-Ordner signiert werden; unverträgliche Module werden weggelassen und gemeldet. Die Zeile enthält Aufgaben für den Maintainer (Anleitung lesen, einmal probesignieren).

### Alle Zeilen des Pakets

- Oberfläche: Modulübersicht Teil 1 (#16) – `9e9f711`
- Modulübersicht Teil 2: installieren und entfernen aus dem Katalog (#16) – `dc044bb`
- Supervisor: Backup und Wiederherstellung (#17) – `0550d4c`
- Installation: Debian-Paket (#22) – `3b15930`
- Backup-Zeitplan und Nacharbeiten am Debian-Paket – `5fc6e45`
- Module unter Docker Desktop erreichbar – `4ea2d3c`
- Supervisor: Backup für SQLite-Module – `55b99f8`
- Lizenzhinweise und Image-Digests (#30, Teil a) – `a4bc86d`
- SBOM und Signatur (#30, Teil b) – `1075743`
- Ingress: Leerlauf statt 30 s, lange Event-Streams – `cc1bde6`
- Modul-Updates #20a – `b6f5c9f`
- Web-Terminal 21a – `4e22f9f`
- Web-Terminal 21b – `7dc85cb`
- Web-Terminal 21c – `d4a4dd2`
- Web-Terminal 21d – `1c1fa21`
- Web-Terminal 21e – `8f65d77`
- Modul-Knöpfe – `0d0e244`
- Transport #19b-i: Modul-Updates aus Plan anwenden – `5c8ff91`
- Transport #19b-ii: Oberfläche – `9d78b14`
- Module #20b-i: signierter Katalog – `708e8d5`
- Module #20b-ii-a: Update-Auftrag und Bindung – `d7c5d4e`
- Module #20b-ii-b: Zustimmung beim Update – `152be08`
- Module #20b-ii-c: Knopf Aktualisieren – `4e4b003`
- Module #20b-iii-a: Kataloge Dritter – `199a098`
- Paket: procps und Maintainer-Skript-Test – `a99965a`
- Transport #19d-ii: Konfiguration als Handschritt – `1470473`
- Module #20b-iii-b: Herausgeber in der Oberfläche – `87e7dfb`
- Betrieb #20c: Rückweg mit lokalem Schnappschuss – `7eeae53`
- Betrieb #20d – `4ee0ca8`
- Betrieb #19c-i: Kern-Update mit Rollback – `63f5365`
- Betrieb #19c-ii: Oberfläche Kern-Update – `83b5779`
- Sammeljob 6 – `4f840fc`
- Terminal im Debian-Paket (#46) – `e796478`
- Release: Modul-Images pinnen (#47) – `0722bcd`
- Release: Modul-Images reproduzierbar über Commits – `57e8861`
- Backup ab Werk (K1) – `e4a5a52`
- Kern K3-i Backup außer Haus – `4101d8b`
- Kern K3-ii Assistent Backup außer Haus – `d81d2753`
- Kleinkram Backup K1, K2, K3 – `cfa2ea9c`
- Deployment: Katalog und Mindest-Kernversion – `df4ddca3`

## Paket 6: Spenden: Zuwendungsbestätigungen und Spenderdaten (18 Zeilen)

Das Modul Spenden speichert Spender mit Anschrift, stellt Zuwendungsbestätigungen aus und meldet Summen an die Vereinskasse. Schlimmstenfalls weicht eine Bestätigung vom amtlichen Muster ab, was den Verein in die Haftung bringen kann, oder Spenderdaten werden für zu viele Personen sichtbar. Die meisten Rechtspunkte wurden laut den Zeilen zwischen dem 2026-11-24 und dem 2026-11-30 freigegeben.

**Empfehlung:** Stichprobe von 7 genannten Zeilen. Die Wortlaute sind freigegeben, aber das Sachspenden-Muster und das Druckbild sind ausdrücklich noch gegen das amtliche Formular zu prüfen.

### Die wichtigsten Punkte

- **Spenden S3-i** (`4c3c3625`): Vor dem ersten Release mit Sachspende muss der Wortlaut des Musters gegen das aktuelle Formular 034123 geprüft werden; gebaut wurde nach der Fassung von 2012. Der Builder hat außerdem selbst festgelegt: Kaufpreis „unbekannt“ ist möglich, und die Notiz steht nicht auf der Bestätigung. Bitte bestätigen.
- **Spenden S2a Einzelbestätigung** (`082d9e16`): Die Einzelbestätigung nutzt den gezeigten Mustertext, druckt die Zweckbindung nicht und sperrt nicht nach § 60a. Das Doppel wird verschlüsselt aufbewahrt und braucht zum Lesen den Schlüssel „core.key“. Bitte bestätigen.
- **Spenden S2b Sammelbestätigung** (`ede59dd4`): Die Sammelbestätigung gilt für das Kalenderjahr, und eine Bareinzahlung zählt mit (R9). Die Migration 0002 wurde nachträglich geändert, weil das Modul noch nicht veröffentlicht war. Bitte bestätigen, dass wirklich keine Installation die alte Fassung hat.
- **Spenden S5-i** (`888216d6`): Erstmals gibt es Seiten ohne Modulrecht: Jedes Mitglied sieht seine eigenen Spenden und Bestätigungen und kann eine Abschrift holen. Bitte mit zwei Testpersonen prüfen, dass niemand fremde Spenden sieht.
- **Spenden S7-ii Rollenvorschlag und Menügruppe** (`cbb89129`): Der Rollenvorschlag „kassenpruefer“ erhält das Leserecht der Spenden und sieht damit Namen externer Spender mit Ort und alle Zuwendungen mit Betrag. Am 2026-11-30 bestätigt; bitte nur zur Kenntnis nehmen.
- **Spenden S7-i Feed für die Vereinskasse** (`13b868c6`): Das Modul meldet der Vereinskasse Tagessummen der Geldspenden. Aus den Änderungen lassen sich Einzelbeträge ablesen, aber keine Namen. Eine Löschung ändert das Gemeldete nicht; die Frist beträgt 8 Jahre. Bitte bestätigen.
- **Spenden S4b-ii** (`bd02d5f6`): Die Abnahme auf der Test-VM steht aus: ein Jahreslauf mit mindestens drei Spendern, einer davon ohne Anschrift, und der Vergleich des Druckbilds.

### Alle Zeilen des Pakets

- Spenden S1a Modul-Gerüst – `4ef54170`
- Spenden S1b Spender/Zuwendungen – `f228f365`
- Spenden S1c CSV-Import – `a429edff`
- Spenden S2a Einzelbestätigung – `082d9e16`
- Spenden S2b Sammelbestätigung – `ede59dd4`
- Spenden S4a Oberfläche – `f44c147f`
- Spenden S4b-i Oberfläche Bestätigungen – `21746070`
- Spenden S4b-ii – `bd02d5f6`
- Spenden S4b-iii – `2bae9cc6`
- Spenden S3-i – `4c3c3625`
- Spenden S5-i – `888216d6`
- Spenden S5-ii: Mail „Bestätigung liegt bereit“ – `d394895e`
- Spenden S5-iii: „Meine Spenden“ unter „Für mich“ – `82a4a8e6`
- Spenden: Vereinsname aus dem Kern vorbelegen – `94276506`
- Spenden: Kern-Abfragen nach dem Muster von finanzen/coredir – `aa08f710`
- Spenden Kleinkram (S5-ii, S5-iii, Kern-Abfragen, Vereinsname) – `e2890c97`
- Spenden S7-i Feed für die Vereinskasse – `13b868c6`
- Spenden S7-ii Rollenvorschlag und Menügruppe – `cbb89129`

## Paket 7: Vereinskasse: Buchführung, Jahresabschluss, Kassenprüfung und Eingangskorb (Modul Finanzen) (39 Zeilen)

Diese Zeilen bauen das Kassenbuch: unveränderliche Buchungen mit Prüfkette, Kassenzählung, Jahresabschluss mit Sperre und Wiederöffnen, Kassenprüfung, Haushaltsplan, Rücklagen und den Eingangskorb, der Vorschläge aus Spenden und Beiträgen abholt. Schlimmstenfalls stimmt ein Abschluss nicht, eine Buchung fehlt unbemerkt, oder Aufzeichnungen werden zu früh gelöscht. Die Zeilen nennen zu fast jeder Regel ein Freigabedatum; einige Druckseiten sollen noch einmal wirklich gedruckt werden.

**Empfehlung:** Stichprobe von 8 genannten Zeilen, den Rest pauschal abhaken. Die fachlichen Regeln wurden laut den Zeilen einzeln freigegeben; zu prüfen bleiben die wenigen Stellen, an denen eine Regel eine Kontrolle bewusst lockert.

### Die wichtigsten Punkte

- **Finanzen F3a** (`641f768a`): Die Tageslosung wird als offene Ladenkasse geführt; wer gezählt hat, bleibt 10 Jahre gespeichert. Die Annahmen dazu sind in docs/finanzen-verfahren.md markiert. Bitte diese markierten Annahmen einmal lesen.
- **Finanzen F1b-i Buchen** (`6b2442fb`): Buchungen sind unveränderlich und über eine Prüfkette verbunden; korrigiert wird nur per Storno. Wer gebucht hat, bleibt als Teil der Aufzeichnung gespeichert, auch nach einer Löschanfrage. Bitte bestätigen.
- **Finanzen F4a-iii: Übertragskorrektur** (`e590d58d`): Stimmt der Übertrag nicht, bucht der Abschluss die Differenz am 1. Januar des Folgejahrs als Kassendifferenz und überspringt dafür die Tagessperre der Zählung. Eine Pflicht-Zählung gibt es nicht mehr. Bitte bestätigen.
- **Finanzen F4a-ii** (`18f9ab45`): Ein abgeschlossenes Jahr lässt sich nur mit einem Antrag wieder öffnen, den eine zweite Person bestätigt. Die Gründe stehen als freier Text in der Datenbank. Bitte bestätigen.
- **Finanzen F5-i: Haushaltsplan (Datenmodell und API)** (`66cce488`): Beim Haushaltsplan darf im abgeschlossenen Jahr nachgetragen werden, und wer den Plan erstellt hat, gilt für die Kassenprüfung nicht als befangen (Entscheidungen vom 2026-11-28). Bitte bestätigen.
- **Finanzen F8-v: Jahresabschluss-Prüfliste mit Eingangskorb** (`f1bb3b98`): Offene Einträge im Eingangskorb sperren den Jahresabschluss. Eine gestörte oder nicht angeschlossene Quelle sperrt nicht, sondern erzeugt nur einen Hinweis. Nach dem Update muss eine wartende Freigabe neu beantragt werden. Bitte bestätigen, dass der Hinweis genügt.
- **Finanzen F8-iii-b: Eingangskorb Verknüpfen und geführtes Storno** (`1b6110cd`): Wer lesen und buchen darf, kann einen Eingang mit einer vorhandenen Buchung verknüpfen und ihn so ohne neue Buchung erledigen. Das ist an der Zeile und im Prüfprotokoll nachvollziehbar. Bitte bestätigen, dass das ohne zweite Person erlaubt bleibt.
- **Finanzen F8-ii: Eingangskorb Entscheidungen (nur Backend)** (`699aca9f`): Ein Storno-Vorschlag lässt sich ohne Vergleich der Beträge verknüpfen, und die Warnung vor einer Doppelbuchung lässt sich bestätigen und übergehen. Bitte bestätigen.

Zusätzlich bitten drei Zeilen um einen echten Ausdruck oder Blick am Gerät: „Finanzen F4c-i“ (`05ecf0df`), „Finanzen F4c-iii“ (`2ca7c4c1`) und „Finanzen F4c-iv“ (`5e28bba8`). In „Finanzen F8-iii“ (`36f2f86a`) weicht das Verhalten bei Speicherfehlern bewusst von der Spezifikation ab.

### Alle Zeilen des Pakets

- Finanzen F1a Modul-Gerüst – `50fbbfa1`
- Finanzen F1a-ii Kategorien/Kostenstellen – `232b2f5f`
- Finanzen F1b-i Buchen – `6b2442fb`
- Finanzen F1b-ii – `3f6fc470`
- Finanzen F1d – `d37fe3e6`
- Finanzen F2a-i – `6d47e17d`
- Finanzen F2a-ii – `bdea6932`
- Finanzen F2a-iii – `65fc513a`
- Finanzen F2b-i – `d35beae3`
- Finanzen F3a – `641f768a`
- Finanzen F4a – `32e09593`
- Finanzen F4b – `ea603171`
- Finanzen F4a-ii – `18f9ab45`
- Finanzen F9: Menügruppe und Kassenbuch – `dc7a3ae2`
- Finanzen F4c-i: Oberfläche Jahresabschluss und Wiederöffnen – `05ecf0df`
- Finanzen F4c-ii: Oberfläche Kassenprüfung – `5f1ee567`
- Finanzen F4a-iii: Übertragskorrektur – `e590d58d`
- Finanzen F3a-ii: Festkasse und Erinnerung – `f02b26ec`
- Finanzen F4c-iii: Druckansicht und Fokus – `2ca7c4c1`
- Finanzen F3a-iv: Vermerk Rückbuchung aus festen Daten – `99b4c242`
- Finanzen F4c-iv: Fehler der Kassenprüfung – `5e28bba8`
- Finanzen F4a-iv: Kassenbericht bei 360 px – `c7a72def`
- Finanzen Kleinkram: Druck, Hilfe, Panik-Log – `f6245cfd`
- Finanzen F5-i: Haushaltsplan (Datenmodell und API) – `66cce488`
- Finanzen F5-iii-b: Soll und Ist im Kassenbericht, im Druck und als CSV – `33b54d7f`
- Finanzen F5-iv: Erste Planversion aus dem Vorjahresplan übernehmen – `4d09d9d3`
- Finanzen: Haushaltsplan für das Folgejahr – `9eb84c69`
- Finanzen F6-i Rücklagen-Liste (Backend) – `8c4007dc`
- Finanzen: Stand-Schutz Planpositionen – `f563aacf`
- Finanzen F8-i: Eingangskorb (Abholen aus Spenden/Beiträgen) – `1f5e0ed1`
- Finanzen F8-ii: Eingangskorb Entscheidungen (nur Backend) – `699aca9f`
- Finanzen F6-iii: Rücklagen über alle Jahre – `4238bd19`
- Finanzen F6-iv: Bewegungen-CSV einer Rücklage – `b00e9a6d`
- Finanzen F8-iii: Oberfläche Eingangskorb – `36f2f86a`
- Finanzen F8-ii-b: Eingangskorb Stichtag ändern, Ignorieren zurücknehmen – `92e85590`
- Finanzen F8-v: Jahresabschluss-Prüfliste mit Eingangskorb – `f1bb3b98`
- Finanzen F8-iii-b: Eingangskorb Verknüpfen und geführtes Storno – `1b6110cd`
- Finanzen F8-iv: Abstimmung je Quelle in der Prüfseite – `7354ee54`
- Finanzen F8-ii-e: Eingangskorb Verknüpfung lösen – `095bcad3`

## Paket 8: Daten an Dritte: Mail, Push, KI-Gateway und Anbindung von KI-Anwendungen (15 Zeilen)

In diesen Zeilen verlassen Daten die Installation: Rundmails und Einladungen über einen Postfach-Anbieter, Push-Nachrichten über die Dienste der Gerätehersteller, Anfragen an einen KI-Anbieter und Werkzeuge, über die eine KI-Anwendung Termine oder Imkerei-Daten abruft. Schlimmstenfalls erhält ein Mitglied Werbung trotz Widerspruch, oder persönliche Angaben landen ohne Einwilligung bei einem Anbieter außerhalb Europas. Die Zeile zum Gateway für KI-Anwendungen bringt fünf neue Abhängigkeiten mit.

**Empfehlung:** Stichprobe von 7 genannten Zeilen, dazu die Proben mit einem echten Postfach. Hier wurden Regeln getroffen, wann ein Widerspruch übergangen werden darf und was eine KI-Anwendung ohne neue Zustimmung erhält.

### Die wichtigsten Punkte

- **Kern K5-ii-d Mail-Folgen 2** (`3f7160a8`): Eine Abteilungsleitung mit dem neuen Recht „core.mail.mandatory“ darf eine Pflichtmitteilung an ihre Abteilung senden, die den Widerspruch übergeht; die Begründung steht nur im Prüfprotokoll. Außerdem kann sie ein Mitglied abmelden, und das wirkt vereinsweit. Bitte beides bestätigen.
- **Kern K5-ii-b: Mail-Wiederholung, Pflichtmitteilungen, Mail für Module** (`b88c8e3b`): Module dürfen über den Kern Mails senden. Der Inhalt liegt bis zum Versand im Kern, der Status 90 Tage. Vereinsweite Pflichtmitteilungen ignorieren den Widerspruch. Die Probe mit echtem Postfach und Serverausfall steht aus.
- **MCP-Gateway 29a** (`3d8eb52`): Der Kern wird zum Autorisierungsserver für KI-Anwendungen. Das Recht „core.mcp.use“ gilt nur, wenn es ausdrücklich vergeben wurde, auch für Administratoren. Antworten gehen an den KI-Anbieter, also möglicherweise in ein Drittland. Neue Abhängigkeiten: go-sdk, x/oauth2, jsonschema-go, segmentio und uritemplate. Bitte die Abhängigkeiten bestätigen.
- **MCP 29b** (`d2e1042`): Module können eigene Werkzeuge für KI-Anwendungen anbieten. Neue Werkzeuge werden ohne neue Zustimmung der Person nutzbar. Bitte bestätigen, dass das gewollt ist.
- **MCP 29c** (`4ae63d6`): Über das Werkzeug „my_events“ gehen Titel und Ort eigener Termine an die KI-Anwendung. Ähnlich geben „MCP 29b-ii“ und „MCP hive_summary“ Stände, Völker und Kennzahlen weiter. Bitte bestätigen.
- **KI-Gateway Teil a (#26)** (`dbb0eb0`): Der Kern baut ausgehende Verbindungen zu einem KI-Anbieter erst nach ausdrücklicher Einrichtung auf; Namen werden vorher durch Platzhalter ersetzt, der Zugangsschlüssel liegt verschlüsselt in der Datenbank. Bitte bestätigen, dass ab Werk nichts nach außen geht.
- **Push: Einwilligung bestehender Geräte** (`5e59998`): Push-Nachrichten gehen nur noch an Geräte mit Einwilligung in der aktuellen Fassung; bestehende Geräte müssen neu zustimmen. Der Dialogtext stützt sich auf Artikel 49 der Datenschutz-Grundverordnung. Bitte den Text einmal lesen.

### Alle Zeilen des Pakets

- Push: Einwilligung bestehender Geräte – `5e59998`
- KI-Gateway Teil a (#26) – `dbb0eb0`
- KI-Gateway Teil b: Admin-Oberfläche (#26) – `54f4e38`
- KI-Gateway Teil c: Zuordnungsvorschlag im Import – `64f9244`
- MCP-Gateway 29a – `3d8eb52`
- MCP 29b – `d2e1042`
- MCP 29b-ii – `a37c698`
- MCP 29c – `4ae63d6`
- MCP hive_summary – `c66215a`
- Kern K5-i Einladung per Mail – `3ee47cb`
- Kern K5-ii-a Rundmail – `c23d8dc6`
- Kern K5-ii-b: Mail-Wiederholung, Pflichtmitteilungen, Mail für Module – `b88c8e3b`
- Kern K5-ii-c Mail-Folgen – `59b1ab96`
- Kern K5-ii-d Mail-Folgen 2 – `3f7160a8`
- Kern K5-ii-e Mail-Folgen 3 – `a9b31414`

## Paket 9: Datenschutz: Auskunft, Löschung, Verarbeitungsverzeichnis, Import und Export (25 Zeilen)

Diese Zeilen setzen die Pflichten der Datenschutz-Grundverordnung um: Auskunft als ZIP-Datei, Löschung über Kern und alle Module, das Verarbeitungsverzeichnis sowie Import und Export von Mitgliederlisten. Schlimmstenfalls bleibt nach einer Löschung etwas zurück (zum Beispiel nach dem Einspielen eines Backups), ein Export gibt zu viel preis, oder ein Import überschreibt Mitgliederdaten falsch. Die Angaben zu Drittländern im Verzeichnis können veralten.

**Empfehlung:** Stichprobe von 8 genannten Zeilen. Die Wege sind durch einen gemeinsamen Vertrag und Tests abgesichert; zu bestätigen sind die wenigen fachlichen Entscheidungen und drei offene Handprüfungen mit echten Programmen.

### Die wichtigsten Punkte

- **DSGVO: Löschung über Kern und alle Module (#24, Teil a)** (`6a38e52`): Die Löschung eines Kontos stößt die Löschung in jedem Modul an, auch wenn die Person noch aktives Mitglied ist (Entscheidung vom 2026-11-04). Bitte bestätigen.
- **DSGVO: Löschung auf Antrag (#24, Teil b)** (`6b7810a`): Nach dem Einspielen eines Backups werden frühere Löschungen wiederholt; das Löschprotokoll enthält keine Namen. Bitte einmal auf der Test-VM prüfen, dass eine gelöschte Person nach der Wiederherstellung wieder verschwindet.
- **SDK: vos-records.v2 Teil b (#45)** (`9cbc8c0`): Das Verzeichnis nennt für Push und Anmeldung die Rechtsgrundlagen je Anbieter. Die Zeile bittet ausdrücklich, den Stand des Abkommens mit den USA (Stand 2026-11) selbst nachzuprüfen.
- **Import #27 c-i: Mitglieder aktualisieren** (`49ee2f6`): Ein Import überschreibt Vorname, Nachname, Eintritt und Austritt bestehender Mitglieder und kann einen Austritt eintragen. Der Schutz des letzten Administrators gilt dabei. Bitte bestätigen.
- **Export #28 c-iii** (`9fd9805`): Der Vereins-Export enthält das Bestandsbuch der Imkerei einschließlich gesperrter Einträge, mit Lieferant und anwendender Person. Bitte bestätigen, wer diesen Export ziehen darf.
- **Vereinsstruktur Teil 1b** (`c479037`): Zugehörigkeiten zu Abteilungen lassen sich importieren und exportieren; die Zeile verweist auf besonders geschützte Daten nach Artikel 9. Bitte bestätigen, dass der Hinweis in der Oberfläche ausreicht.
- **Export-Assistent Teil b-i: XLSX und Rollen (#28)** (`9e63d96`): Handprüfung offen: eine Beispiel-Datei in LibreOffice und Excel öffnen; es darf kein Reparaturhinweis erscheinen, und Formel-Versuche müssen als Text stehen.
- **Export-Assistent Teil b-ii: Kalender und CLI (#28)** (`5cc3a3e`): Handprüfung offen: die Kalenderdatei in Thunderbird und Google importieren. Vereinstermine für alle lassen sich ohne eigenes Recht exportieren; bitte bestätigen.

### Alle Zeilen des Pakets

- Modulverwaltung: Folgen und Meldung bei fehlendem Image – `0d0351d`
- SDK: Vertrag für /vos/export, /vos/erase, /vos/records (Teil a) – `cf8b6d4`
- DSGVO: Auskunft als ZIP (#23, Teil a) – `070858d`
- DSGVO: Löschung über Kern und alle Module (#24, Teil a) – `6a38e52`
- DSGVO: Auskunft mit allen Kerndaten (#23, Teil b) – `dc5677c`
- DSGVO: Löschung auf Antrag (#24, Teil b) – `6b7810a`
- DSGVO: Verarbeitungsverzeichnis (#25) – `e40da4f`
- Kern: Datenauskunft ohne 404 – `c7c13b2`
- DSGVO: Angaben zum Verantwortlichen (#44) – `1d7c240`
- SDK: Vertrag vos-records.v2 (#45, Teil a) – `d27c89a`
- SDK: vos-records.v2 Teil b (#45) – `9cbc8c0`
- Export-Assistent: Mitgliederliste (#28, Teil a) – `451c852`
- Export-Assistent Teil b-i: XLSX und Rollen (#28) – `9e63d96`
- i18n Teil c-i: Sprache am Konto (#12) – `5cbd1fc`
- Import-Assistent: Mitgliederliste aus CSV (#27, Teil a) – `f652064`
- Export-Assistent Teil b-ii: Kalender und CLI (#28) – `5cc3a3e`
- Import XLSX und CLI (#27) – `de0e260`
- Export Moduldaten #28 c-i – `45094fe`
- Import #27 c-i: Mitglieder aktualisieren – `49ee2f6`
- Export #28 c-ii: Völkerliste – `d635b70`
- Export #28 c-iii – `9fd9805`
- i18n #12 c-iii – `9f7cfb6`
- Import #27 c-ii – `d1e8689`
- Vereinsstruktur Teil 1b – `c479037`
- Beiträge V1-2 Löschung/Auskunft Mitglieder – `d8913ab2`

## Paket 10: Imkerei: Bestandsbuch, Verkauf, Daten im Browser und Kartendienste (64 Zeilen)

Das größte Paket: Das Modul Imkerei mit Ständen, Völkern, Durchsichten, Freigaben für Helfer, dem Bestandsbuch für Tierarzneimittel, Honig-Chargen, Verkauf und der Erfassung ohne Netz. Schlimmstenfalls wird ein Bestandsbuch-Eintrag zu früh gelöscht oder falsch gerundet, ein Helfer sieht mehr als den freigegebenen Stand, oder Notizen bleiben unverschlüsselt auf einem fremden Handy liegen. Neue Abhängigkeiten sind Leaflet, date-fns, eingebettete GeoNames-Daten und für Tests fake-indexeddb.

**Empfehlung:** Stichprobe von 8 genannten Zeilen, den Rest pauschal abhaken. Die meisten Zeilen sind Fachfunktionen mit Export und Löschweg nach festem Muster; wichtig sind nur die gesetzlichen Fristen, der Verkauf und die Daten, die das Gerät oder ein Kartendienst erhält.

### Die wichtigsten Punkte

- **Imkerei: Bestandsbuch-Frist ab Jahresende** (`fb680ca`): Gesperrte Einträge des Bestandsbuchs bleiben bis zum 1. Januar des sechsten Jahres nach dem jüngsten Eintrag und werden dann gelöscht; die Frist verlängert sich, solange das Buch weitergeführt wird. Bitte die Frist bestätigen.
- **Imkerei 1d-i: Behandlungen, Tierarzneimittel-Lager, Sperre** (`57641ae`): Tierarzneimittel-Einträge werden bei einer Löschanfrage gesperrt statt gelöscht. Die Rechtsfrage dazu gilt laut Zeile seit dem 2026-10-27 als entschieden. Bitte nur zur Kenntnis nehmen.
- **Imkerei 3e-i: Verkauf im Kern** (`b0df49d`): Der Verkauf speichert Kunden und eine Kopie der Käuferdaten mit Fristen von 3 beziehungsweise 10 Jahren und hat einen Schalter „gewerblich“. Bitte die beiden Fristen und die Wirkung des Schalters bestätigen.
- **Imkerei DATEV-Export** (`0b0d7eb`): Der DATEV-Export nutzt die Konten 8192 und 4184 mit 0 Prozent ab 2026. Die Zeile bittet, das mit dem Steuerbüro abzugleichen.
- **Imkerei 2g-i: Offline-Erfassung** (`d95f8ca`): Ohne Netz erfasste Durchsichten liegen bis zu 14 Tage unverschlüsselt im Browser des Geräts. Eine Löschanfrage erreicht den Browser nicht. Die Abwägung steht in der Spezifikation; bitte bestätigen.
- **Imkerei 2g-ii-c-ii-a: bestehende Durchsicht ohne Netz bearbeiten** (`1842e5a`): Für die Bearbeitung ohne Netz speichert der Browser je Volk drei Durchsichten der letzten 90 Tage mit Notizen, 7 Tage lang (Entscheidung „Variante A“). Bitte bestätigen.
- **Imkerei 2h-iii-b: Adresssuche über Nominatim** (`a752ba2`): Die Adresssuche schickt nach einem Klick den Suchbegriff und die IP-Adresse vom Browser an nominatim.openstreetmap.org; ähnlich lädt die Karte Kacheln von einem Kartendienst. Bitte bestätigen, dass der Klick als Einwilligung genügt.
- **Imkerei 3c-i: Honig-Chargen und Abfüllung** (`185643d`): Honig-Chargen und Abfüllung: Die Zeile nennt einen Punkt „R4 offen“. Die spätere Zeile „Imkerei 3c-ii“ meldet R1 bis R5 als freigegeben am 2026-11-19. Bitte bestätigen, dass R4 damit erledigt ist.

### Alle Zeilen des Pakets

- Imkerei Etappe 1a: Go-Backend – `ee44616`
- Imkerei 1b: Helfer und Freigaben – `7e10ee0`
- Imkerei 1c-i: Durchsichten und Zargen – `12b1fb7`
- Imkerei 1c-ii-a: Aktionen und Zargen-Protokoll – `d829612`
- Imkerei 1c-ii-b: Bewertung berechnen – `f09ee1b`
- Imkerei 1c-ii-c: Sammel-Durchsicht, Stand-Modus, Schnellkontrolle – `9b2c863`
- Imkerei 1c-ii-d: Statuswechsel und Ableger – `e82bf36`
- Imkerei 1d-i: Behandlungen, Tierarzneimittel-Lager, Sperre – `57641ae`
- Imkerei 1c-ii-e: eigene Futtersorten – `6fdeabb`
- Imkerei: Bestandsbuch-Frist ab Jahresende – `fb680ca`
- Imkerei: Bestandsbuch-Frist in lokaler Zeit – `ea1a3dc`
- Imkerei 2c-i: Stand-Modus, Schnellkontrolle, Speicher-Stelle – `6d16cca`
- Imkerei 2c-ii: Sammel-Durchsicht – `466a079`
- Imkerei 2g-i: Offline-Erfassung – `d95f8ca`
- Imkerei 2g-Konto: Offline-Abgleich nur fürs eigene Konto – `f127787`
- Imkerei 2g-ii-a: Sammel-Durchsicht idempotent im Backend – `c3ac6fc`
- Imkerei 2g-ii-b: Sammel-Durchsicht ohne Netz – `44f2e47`
- Imkerei 2g-ii-e: Warnung bei wartenden Offline-Einträgen – `58658aa`
- Imkerei 2g-ii-c-i: Durchsicht und Schnellkontrolle am Volk ohne Netz – `cbb659e`
- Imkerei 2g-ii-d: Planen ohne Netz – `b73363f`
- Imkerei 2g-ii-c-ii-a: bestehende Durchsicht ohne Netz bearbeiten – `1842e5a`
- Imkerei 2g-ii-c-ii-b-i: wartende eigene Durchsichten bearbeiten – `c2c11c3`
- Imkerei 2h-i: Karte der Stände – `f599e90`
- Imkerei: Sammeljob kleine Offline-Folgen – `39f2116`
- Imkerei 2h-ii: Übersichtskarte aller Stände – `a7728e1`
- Imkerei 2d-i: Behandlung als Aktion, eigene Mittel – `3fb5aa5`
- Imkerei 2g-ii-c-ii-b-ii: geplante Durchsicht ohne Netz erfassen – `1e0ef81`
- Imkerei: Behandlungsmengen ohne Rundungsverlust – `bbe8faa`
- Imkerei 2h-iii-a: eigener Ortsindex – `dd60343`
- Imkerei 2g-ii-c-ii-b-iii: Durchsicht ohne Netz löschen – `e6914bd`
- Imkerei 2d-ii-a: Lager in der Oberfläche – `aa2976c`
- Imkerei 2d-iii: Bestandsbuch und Betriebsdaten in der Oberfläche – `9a7aeb3`
- Imkerei: Sammeljob Offline-Folgen – `295359a`
- Imkerei: Sammeljob Folgen Behandlungen, Lager, Mengen – `f0fc5d1`
- Imkerei 2d-ii-b: Chargen-Vorschlag, Lagerposten zurückholen – `0c742b8`
- Imkerei 2h-iii-b: Adresssuche über Nominatim – `a752ba2`
- Imkerei 2e: Freigaben in der Oberfläche – `3a60141`
- Imkerei: Kontobindung der Offline-Warteschlange zentral – `e91bb4f`
- Imkerei 2f-i: Startseite Übersicht – `e2972cf`
- Imkerei 2f-ii: Diagramme am Volk – `b707b0d`
- Imkerei: Sammeljob Folgen Aktionen, Ableger, Navigation, Freigaben – `e0c82dc`
- Imkerei 2f-iii: Lageplan der Völker – `d36576f`
- Imkerei 2b-iii-c: Durchsicht aus der Planung mit Vorbelegung – `3ceb6fe`
- Imkerei 2b-iii-d: Sammel-Durchsicht aus fälligen Völkern – `c09acb8`
- Imkerei: Sammeljob Planung, Sammel-Durchsicht, Lageplan, i18n-Test – `c1c6db8`
- Imkerei: Zeitzone des Vereins im Backend – `49cbdd1`
- Imkerei: Helfer sehen Halterin und Chargen, Link Futtersorten weg – `42d02f5`
- Imkerei 3a-i Honigernte – `2bda779`
- Imkerei 3a-ii Ernte-Oberfläche – `879ffdb`
- Imkerei 3b Lager – `3b42b44`
- Sammeljob 9: Imkerei-Kleinkram – `2887069`
- Imkerei 3c-i: Honig-Chargen und Abfüllung – `185643d`
- Imkerei 3c-ii: Honig-Oberfläche und Etiketten – `2863684`
- Imkerei: Gebinde statt Glasarten – `40a5904`
- Imkerei 3d: Belege – `c6283d3`
- Imkerei 3e-i: Verkauf im Kern – `b0df49d`
- Imkerei 3e-ii: Verkauf in der Oberfläche – `d64c9f2`
- Imkerei W1 Varroa – `9c4d9b2`
- Imkerei W2 Offline-Aktionen – `9577d02`
- Imkerei W3 Aufgaben – `ac829e2`
- Imkerei W4 Königinnen – `64f7be7`
- Imkerei W5 Wanderung – `b22b4a5`
- Imkerei DATEV-Export – `0b0d7eb`
- Imkerei: Hilfe Wanderung/Jahresbilanz und Kleinkram W1/W4/W5 – `56250fb0`

## Paket 11: Chat (10 Zeilen)

Das Modul Chat speichert Nachrichten, Gruppen und Dateien und meldet dem Kern Benachrichtigungen und Zähler für Ungelesenes. Schlimmstenfalls bleibt nach einer Löschung ein Rest (zum Beispiel im Suchindex), oder eine Datei wird an jemanden ausgeliefert, der nicht im Gespräch ist. Geld und gesetzliche Aufbewahrung sind nicht berührt.

**Empfehlung:** pauschal abhaken, nachdem die 3 genannten Punkte zur Kenntnis genommen sind. Das Modul hat feste Löschwege nach dem gemeinsamen Vertrag, und die Browserprüfung deckt es inzwischen ab.

### Die wichtigsten Punkte

- **Chat Teil 2a: Oberfläche** (`c023813`): Jedes Konto kann mit jedem anderen Konto ein Direktgespräch beginnen. Bitte bestätigen, dass das in jedem Verein gewollt ist.
- **Chat Teil 3a: Dateien** (`4ff10c6`): Dateien: 25 MiB je Datei, 5 GiB insgesamt, gleiche Dateien werden nur einmal gespeichert. Die Zeile nennt ein Restrisiko: Über Kontingent oder Zeitverhalten könnte jemand erkennen, ob eine Datei schon vorhanden ist. Bitte dieses Restrisiko annehmen oder ablehnen.
- **Chat Teil 3d-i: Gruppen aus Rollen** (`69fc56f`): Gruppen können an Rollen hängen; der Abgleich entfernt Mitglieder, die die Rolle verlieren, aus der Gruppe. Bitte bestätigen.

### Alle Zeilen des Pakets

- Modul: Chat (Teil 1) – `6c02c60`
- Chat Teil 2a: Oberfläche – `c023813`
- Chat Teil 3a: Dateien – `4ff10c6`
- Chat Teil 3b-i: Benachrichtigungen ohne Text, Stummschalten – `90f4571`
- Chat Teil 3b-ii: Ungelesen-Zähler – `3a29247`
- Chat: Sammeljob kleine Folgen – `1a944a7`
- Chat-Suche – `1a6f6b0`
- Chat Teil 3d-i: Gruppen aus Rollen – `69fc56f`
- Chat 3d-ii: Rollengruppen in der Oberfläche – `d1b4163`
- Sammeljob Chat – `34e6332`

## Paket 12: Werkzeuge, Tests, Übersetzungs-Prüfung und gemeinsame Oberflächen-Bausteine (16 Zeilen)

Diese Zeilen ändern Prüfskripte, die Browserprüfung, den Testkern, die Prüfung der Übersetzungen und die gemeinsame Menüleiste. Sie stehen in der Liste, weil sie Skripte oder ausgelieferte Dateien anfassen. Schlimmstenfalls meldet eine Prüfung fälschlich „grün“; Daten von Mitgliedern sind nicht berührt, und mehrere Zeilen sagen ausdrücklich „kein Produktivcode“ oder „nicht im Release“.

**Empfehlung:** pauschal abhaken. Keine Zeile enthält eine fachliche Regel, und ein Fehler würde sich bei der nächsten Prüfung selbst zeigen.

### Die wichtigsten Punkte

- **i18n Teil b (#12)** (`94c577c`): Die Platzhalter in den Texten der Leiste heißen jetzt {{x}}. Module, die eigene Texte an die Leiste geben, müssen dazu passen; die Zeile bittet, das zu prüfen.
- **i18n Teil a (#12)** (`0c12f62`): Findet sich für eine Person keine passende Sprache, ist die Standardsprache jetzt Englisch. Bitte bestätigen, dass das für deutsche Vereine gewollt ist.

### Alle Zeilen des Pakets

- SDK: gemeinsames Modul-Menü `<vos-nav>` – `b64b9ef`
- Browserprüfung: Image-Namen je Worktree eindeutig – `9034111`
- Tests: wackelige Tests unter Last stabilisieren – `fa17718`
- Browserprüfung: report.md mit allen Abläufen – `d951ffc`
- Browserprüfung für Kern-Seiten – `a65caff`
- Browserprüfung: Chat-Modul – `698c88d`
- Sammeljob: CLI, Testkern-Hinweisseite, SDK-Leiste – `c52f5f6`
- i18n Teil a (#12) – `0c12f62`
- i18n Teil b (#12) – `94c577c`
- i18n Teil c-ii-a (#12) – `e54e2ef`
- browsercheck: gescheiterte Tests werten – `2ee9cfd`
- Sammeljob 8: Texte Gäste, Rollen, Am Computer – `c3d3ce3`
- Sammeljob 10: Kleinkram – `64a5f75`
- Finanzen F10-i: Browserprüfung mit abgeschlossenem Vorjahr – `17d6fdc2`
- Finanzen F10-ii: Browserprüfung Kassenprüfung – `73323331`
- Finanzen F10-iii: Browserprüfung Übertragskorrektur – `b0722fff`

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
