# Module anderer Anbieter

Die meisten Module kommen von VereinOS selbst. Daneben kann die Person, die den Server betreut, Anbieter eintragen, denen euer Verein vertraut, etwa einen Dienstleister, der ein Modul für euch baut. Deren Module stehen dann unter **Verwaltung → Module** im Reiter **Hinzufügen** neben denen von VereinOS.

## Wer ein Modul herausgibt {#herausgeber}

Auf jeder Karte steht der **Herausgeber**: „VereinOS“ oder der Kurzname des Anbieters, etwa `acme`. Module anderer Anbieter tragen zusätzlich das Kennzeichen **Nicht von VereinOS**. Der Herausgeber gehört fest zum Modul: Updates kommen nur von ihm, nie von einem anderen Anbieter und auch nicht von VereinOS. Bietet VereinOS ein Modul mit demselben Kurznamen an, gilt das von VereinOS; bieten es nur mehrere andere Anbieter an, erscheint es gar nicht. Ein installiertes Modul bleibt bei seinem Herausgeber.

## Was „nicht von VereinOS“ heißt {#nicht-von-vereinos}

VereinOS hat ein solches Modul nicht geprüft. Es läuft abgeschottet wie jedes Modul, mit den Grenzen und Rechten, die es beim Installieren nennt, und kommt nicht an die Daten anderer Module. Mit diesen Rechten kann es aber alles tun, was sein Anbieter programmiert hat, etwa Angaben über Mitglieder lesen, wenn es „Mitglieder lesen“ darf. Installiere es deshalb nur, wenn euer Verein dem Anbieter vertraut, und lies die Rechte im Dialog genau. Darauf weist der Dialog beim Installieren und bei jedem Update hin. Im Prüfprotokoll steht bei jedem Installieren und Aktualisieren, von welchem Herausgeber das Modul kam.

## Anbieter eintragen {#vertrauen}

Welchen Anbietern der Server vertraut, legt allein die Person fest, die den Server betreut: mit dem Schlüssel des Anbieters in der Datei `/etc/vereinos/allowed_signers`, die nur der Administrator des Servers (root) ändern darf. Den Fingerabdruck des Schlüssels bestätigt der Anbieter auf einem zweiten Weg, etwa am Telefon. Er signiert seinen Katalog, und der Supervisor nimmt ihn nur mit gültiger Signatur an:
```
sudo -u vereinos-supervisor vos-supervisor catalog import katalog.json
```
In der Verwaltungsoberfläche kann niemand einen Anbieter hinzufügen, auch nicht mit allen Rechten. Löscht die Person die Zeile des Anbieters wieder, laufen seine Module weiter, bekommen aber keine Updates mehr.

## Herausgeber wechseln {#wechsel}

Ein installiertes Modul wechselt nie den Herausgeber, auch nicht nach **Entfernen** mit **Daten behalten**: Die behaltenen Daten bleiben an den bisherigen Herausgeber gebunden, damit kein anderer Anbieter sie bekommt. Soll dasselbe Modul künftig von einem anderen Anbieter kommen, sichere zuerst, was du behalten willst. Entferne es dann mit **Daten unwiderruflich löschen** und installiere es danach neu. Wurde es schon ohne Löschen der Daten entfernt, löscht die Person, die den Server betreut, die Daten im Terminal:
```
sudo -u vereinos-supervisor vos-supervisor remove <id> --purge
```
Ohne diesen Schritt scheitert die Installation mit dem Hinweis, dass das Modul oder seine Daten zu einem anderen Herausgeber gehören. Es wird dann nichts geändert.
