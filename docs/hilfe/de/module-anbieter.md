# Module anderer Anbieter

Die meisten Module kommen von VereinOS selbst. Daneben könnt ihr Anbieter hinzufügen, denen euer Verein vertraut, etwa einen Dienstleister, der ein Modul für euch baut. Deren Module stehen dann unter **Verwaltung → Module** im Reiter **Hinzufügen** neben denen von VereinOS. Über den Listen in **Installiert** und **Hinzufügen** lässt sich mit **Alle**, **VereinOS** oder dem Kurznamen eines Anbieters wählen, welche Herkunft angezeigt wird; die Auswahl erscheint, sobald Module von mehr als einer Herkunft da sind.

## Wer ein Modul herausgibt {#herausgeber}

Auf jeder Karte steht der **Herausgeber**: „VereinOS“ oder der Kurzname des Anbieters, etwa `acme`. Module anderer Anbieter tragen zusätzlich das Kennzeichen **Nicht von VereinOS**. Der Herausgeber gehört fest zum Modul: Updates kommen nur von ihm, nie von einem anderen Anbieter und auch nicht von VereinOS. Bietet VereinOS ein Modul mit demselben Kurznamen an, gilt das von VereinOS; bieten es nur mehrere andere Anbieter an, erscheint es gar nicht. Ein installiertes Modul bleibt bei seinem Herausgeber.

## Was „nicht von VereinOS“ heißt {#nicht-von-vereinos}

VereinOS hat ein solches Modul nicht geprüft. Es läuft abgeschottet wie jedes Modul, mit den Grenzen und Rechten, die es beim Installieren nennt, und kommt nicht an die Daten anderer Module. Mit diesen Rechten kann es aber alles tun, was sein Anbieter programmiert hat, etwa Angaben über Mitglieder lesen, wenn es „Mitglieder lesen“ darf. Installiere es deshalb nur, wenn euer Verein dem Anbieter vertraut, und lies die Rechte im Dialog genau. Darauf weist der Dialog beim Installieren und bei jedem Update hin. Im Prüfprotokoll steht bei jedem Installieren und Aktualisieren, von welchem Herausgeber das Modul kam.

## Datenschutz {#datenschutz}

Für die Daten eurer Mitglieder bleibt euer Verein verantwortlich, auch wenn ein Modul von einem anderen Anbieter kommt. Darf ein Modul Angaben über Mitglieder lesen oder speichern, verarbeitet es sie im Auftrag des Vereins. Dafür braucht es meist einen Vertrag zur Auftragsverarbeitung nach Art. 28 DSGVO, den der Anbieter nennen oder zum Abschluss anbieten kann. Klärt das mit dem Anbieter, bevor ihr ihn hinzufügt.

## Anbieter hinzufügen {#abonnieren}

Wer Module verwalten darf, fügt einen Anbieter unter **Verwaltung → Module** im Reiter **Anbieter** hinzu; den Vertrag zur Auftragsverarbeitung klärt ihr vorher mit dem Anbieter, siehe [Datenschutz](#datenschutz). Der Assistent **Anbieter hinzufügen** fragt nach drei Angaben, die dir der Anbieter nennt:

- einem **Kurznamen**, etwa `imkerbund` (3 bis 32 Zeichen: Kleinbuchstaben, Ziffern und Bindestriche, beginnt mit einem Buchstaben, nicht mit `vereinos`),
- der **Adresse** seines Katalogs, die mit `https://` beginnt,
- seinem **Schlüssel**, einer Zeile, die mit `ssh-ed25519` beginnt.

Der Assistent zeigt dazu den **Fingerabdruck** des Schlüssels in Vierergruppen. Hat dir der Anbieter einen Fingerabdruck genannt, etwa am Telefon, vergleiche ihn; das ist keine Pflicht, schützt aber vor einem untergeschobenen Schlüssel. Zum Hinzufügen bestätigst du dich mit deinem Passkey; an einem Vereinsterminal geht das nicht. Danach holt VereinOS sofort den ersten Katalog und zeigt, ob es geklappt hat. Seine Module stehen dann unter **Hinzufügen**, mit dem Kennzeichen **Nicht von VereinOS**. **Später** merkt sich Kurzname, Adresse und Schlüssel in diesem Browser, etwa wenn du den Anbieter erst nach dem Schlüssel fragen musst. Öffnest du den Reiter **Anbieter** wieder, geht es mit **Fortsetzen** weiter. **Jetzt nicht** vergisst die Angaben. Am Handy siehst du die Liste; hinzufügen und beenden geht am Computer.

Klappt der erste Abruf nicht, etwa weil die Adresse einen Tippfehler hat oder der Schlüssel nicht passt, wähle **Angaben korrigieren**: Deine Angaben bleiben stehen, und beim erneuten Hinzufügen ersetzt VereinOS das gerade angelegte Abo. Hat jemand anderes es inzwischen geändert, bleibt es stehen, und der Assistent sagt dir das. Später geht das so: **Abo beenden** und den Anbieter mit den richtigen Angaben neu hinzufügen. Hat der Anbieter nur seinen Katalog repariert, holst du ihn in der Liste mit **Jetzt abrufen**, ohne auf den nächsten Abruf zu warten.

Ab dann holt VereinOS den Katalog etwa stündlich und zusätzlich, wenn jemand die Modulseite öffnet (dann höchstens alle 15 Minuten). Neue Module und Updates erscheinen so spätestens nach etwa einer Stunde; mit **Jetzt abrufen** in der Liste geht es sofort. Bei jedem Abruf sieht der Anbieter die Adresse eures Servers und die Uhrzeit, keine Angaben über Mitglieder. Der Katalog muss öffentlich im Internet liegen: Adressen im eigenen Netz (etwa `192.168.…` oder `10.…`) ruft VereinOS nicht ab. Den Katalog nimmt VereinOS nur an, wenn er mit dem Schlüssel des Anbieters unterschrieben ist und nicht älter als der bisherige. In der Liste steht bei jedem Anbieter, wann der letzte Abruf war und wie er ausging.

Jedes Hinzufügen steht im Prüfprotokoll, und alle, die Module verwalten dürfen, bekommen eine Mitteilung. Ein Anbieter kann nie Module von VereinOS ersetzen oder für VereinOS unterschreiben. Ein Modul bekommt nur die Rechte, denen du beim Installieren zustimmst, und lässt sich jederzeit wieder **entfernen**.

## Abo beenden {#abo-beenden}

**Abo beenden** in der Liste fragt nach und nennt die installierten Module des Anbieters. Sie laufen weiter, bekommen aber keine Updates mehr. Über **Entfernen** neben jedem Modul nimmst du es ganz heraus. Auch das Beenden steht im Prüfprotokoll und wird allen gemeldet, die Module verwalten dürfen.

## Schlüsselwechsel {#schluesselwechsel}

Ein Anbieter kann in seinem Katalog vorab einen Ersatzschlüssel ankündigen. Verliert er seinen Schlüssel oder wird er ihm gestohlen, unterschreibt er mit dem Ersatzschlüssel weiter, und VereinOS übernimmt ihn von selbst; der alte Schlüssel gilt dann nicht mehr. Alle, die Module verwalten dürfen, bekommen dazu die Mitteilung **Anbieter … hat seinen Schlüssel gewechselt** mit dem neuen Fingerabdruck, und der Wechsel steht im Prüfprotokoll. Vergleiche den Fingerabdruck auf einem zweiten Weg mit dem Anbieter, etwa auf seiner Webseite oder am Telefon. Passt er nicht, beende das Abo. Bei Anbietern, die auf dem Server eingetragen sind, wechselt der Schlüssel nicht von selbst; dort trägt die Person, die den Server betreut, den neuen Schlüssel selbst ein.

## Anbieter auf dem Server {#vertrauen}

Die Person, die den Server betreut, kann einen Anbieter auch auf dem Server eintragen: mit seinem Schlüssel in der Datei `/etc/vereinos/allowed_signers`, die nur der Administrator des Servers (root) ändern darf. Seinen signierten Katalog spielt sie dort per Befehl ein:
```
sudo -u vereinos-supervisor vos-supervisor catalog import katalog.json
```
Ein solcher Anbieter steht im Reiter **Anbieter** mit **Auf dem Server eingetragen** und lässt sich nur dort entfernen. Löscht die Person seine Zeile wieder, laufen seine Module weiter, bekommen aber keine Updates mehr.

## Herausgeber wechseln {#wechsel}

Ein installiertes Modul wechselt nie den Herausgeber, auch nicht nach **Entfernen** mit **Daten behalten**: Die behaltenen Daten bleiben an den bisherigen Herausgeber gebunden, damit kein anderer Anbieter sie bekommt. Soll dasselbe Modul künftig von einem anderen Anbieter kommen, sichere zuerst, was du behalten willst. Entferne es dann mit **Daten unwiderruflich löschen** und installiere es danach neu. Wurde es schon ohne Löschen der Daten entfernt, löscht die Person, die den Server betreut, die Daten im Terminal:
```
sudo -u vereinos-supervisor vos-supervisor remove <id> --purge
```
Ohne diesen Schritt scheitert die Installation mit dem Hinweis, dass das Modul oder seine Daten zu einem anderen Herausgeber gehören. Es wird dann nichts geändert.

## Selbst Module anbieten {#anbieten}

Wer selbst Module für Vereine anbieten will, etwa als Dienstleister, findet alle Schritte vom Manifest bis zum signierten Katalog in der Anleitung [Module anbieten](https://github.com/vereinos/vereinos/blob/main/docs/module-anbieten.md). Vereine tragen euch danach wie oben unter [Anbieter hinzufügen](#abonnieren) ein.
