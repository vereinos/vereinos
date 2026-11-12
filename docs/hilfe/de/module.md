# Module

Module erweitern VereinOS, etwa um die Imkerei. Unter **Verwaltung → Module** siehst du, welche Module laufen und wie viel Speicher und Rechenzeit sie brauchen. Mit dem Recht „Module installieren und entfernen“ fügst du dort auch Module hinzu, startest, hältst an, sicherst und entfernst sie.

## Supervisor verbinden {#verbinden}

Der **Supervisor** ist das Programm, das die Module auf dem Server startet und anhält. VereinOS fragt ihn über eine Datei auf dem Server, einen sogenannten Socket. Ist er nicht verbunden, zeigt die Seite nur die Module, die für die Anmeldung eingetragen sind, mit dem Zustand „unbekannt“. Mit dem Debian-Paket läuft er als Dienst `vos-supervisor` unter dem Benutzer `vereinos-supervisor`, und der Socket ist schon eingetragen. Prüfen kannst du das im Terminal des Servers (wie das geht: [Eine Einstellung ändern](/hilfe/konfiguration#config-set)), ein Befehl pro Zeile:
```
systemctl status vos-supervisor
sudo systemctl start vos-supervisor
sudo vos-core config get supervisor_socket
```
Der erste soll „active (running)“ zeigen; sonst startet ihn der zweite. Der dritte soll `/run/vereinos-supervisor/supervisor.sock` zeigen. Lade die Seite danach neu; steht dort „Zustand gerade nicht abrufbar“, läuft der Supervisor nicht, oder VereinOS darf den Socket nicht öffnen. Nur ohne das Paket startest du den Supervisor selbst und trägst den Socket ein (`vereinos-supervisor` und `vereinos` sind die Benutzer von Supervisor und VereinOS; heißen sie bei dir anders, nimm diese Namen). Im Block darunter läuft der zweite Befehl, bis du ihn beendest; die letzten beiden tippst du in einem zweiten Terminal:
```
sudo install -d -m 0750 -o vereinos-supervisor -g vereinos /run/vereinos-supervisor
sudo -u vereinos-supervisor vos-supervisor serve --socket /run/vereinos-supervisor/supervisor.sock --socket-group vereinos
sudo vos-core config set supervisor_socket /run/vereinos-supervisor/supervisor.sock
sudo systemctl restart vos-core
```

## Was die Zustände bedeuten {#zustaende}

Der Supervisor fragt höchstens alle 10 Sekunden nach. Nach einer Änderung kann es also kurz dauern, bis „Aktualisieren“ den neuen Zustand zeigt.
- **läuft:** Das Modul arbeitet normal.
- **startet:** Es wird gerade gestartet. Das dauert meist nur Sekunden.
- **angehalten:** Jemand hat es angehalten, etwa mit **Anhalten**. Es braucht dann keinen Speicher.
- **gestört:** Es stürzt immer wieder ab, seine Datenbank läuft nicht, oder seine Oberfläche hat mehrmals nicht geantwortet. Die anderen Module laufen weiter.
- **unbekannt:** VereinOS weiß es gerade nicht, etwa weil der Supervisor nicht verbunden ist.

## Speicher und Rechenzeit {#verbrauch}

Jedes Modul bringt feste Grenzen mit. Der Balken zeigt, wie viel Speicher es gerade belegt, verglichen mit seiner Grenze. Hat das Modul eine eigene Datenbank, zählt sie mit. Die Rechenzeit ist der Anteil an den Prozessorkernen, die das Modul nutzen darf. Ist ein Wert gerade nicht bekannt, steht dort nur die Grenze.

## Modul installieren {#installieren}

**Modul hinzufügen** zeigt die Module, die mit VereinOS ausgeliefert werden, und die [anderer Anbieter](/hilfe/module-anbieter), jeweils mit Herausgeber, ihren Grenzen, ihrer Datenbank und den Rechten, die sie in VereinOS bekommen. „Braucht Internet“ heißt: Das Modul darf Verbindungen nach außen aufbauen. Nach **Installieren** bestätigst du mit deinem Passkey. Der Supervisor lädt das Modul dann herunter und startet es; das dauert meist ein bis zwei Minuten. Du kannst die Seite währenddessen verlassen. Es läuft immer nur ein Vorgang. Heißt es danach, das Modul ließ sich nicht herunterladen, prüfe die Internetverbindung des Servers. Heißt es, diese Version gebe es (noch) nicht, liegt es nicht an der Verbindung: Versuche es nach dem nächsten Update von VereinOS noch einmal.

## Nach dem Installieren {#nach-dem-installieren}

VereinOS richtet Adresse und Anmeldung des Moduls selbst ein. Sobald der Vorgang fertig ist, erscheint auf der Karte **Öffnen**, ohne Neustart. Steht dort „Anmeldung nicht eingerichtet“, etwa weil das Modul im Terminal installiert wurde, wähle **Einrichten** und bestätige mit deinem Passkey; das Modul startet dafür kurz neu. Öffnet sich die Adresse im Browser nicht, fehlt meist der DNS-Eintrag für die Adressen der Module (`*.` vor deiner Domain).

## Anmeldung einrichten {#anmeldung}

Steht auf der Karte „Anmeldung nicht eingerichtet“, genügt **Einrichten**, siehe [Nach dem Installieren](/hilfe/module#nach-dem-installieren); VereinOS muss dafür nicht neu starten. Das Terminal brauchst du nur für ein Modul ohne eigene Oberfläche, wenn die Adresse von VereinOS eine IP-Adresse ist oder wenn du ohne die Verwaltungsoberfläche arbeitest: `sudo -u vereinos vos-core oidc-client set --manifest modules/<id>/module.json --redirect-uri /callback`. `<id>` ist der Kurzname des Moduls. Gib dem Modul das ausgegebene `client_secret` und starte VereinOS danach neu, siehe [Neu starten](/hilfe/konfiguration#neustart).

## Starten, anhalten und sichern {#starten-anhalten}

Vor dem ersten Auftrag bestätigst du mit deinem Passkey. Fortschritt und Ergebnis zeigt die Seite oben, wie beim Installieren; du kannst sie währenddessen verlassen.
- **Starten / Anhalten:** Auf der Karte steht **Starten**, wenn das Modul angehalten, gestört oder unbekannt ist, sonst **Anhalten**. **Anhalten** fragt vorher nach: Mitglieder erreichen das Modul danach nicht mehr, bis du es wieder startest.
- **Sichern:** legt ein verschlüsseltes Backup des Moduls an, im Backup-Ordner des Servers und mit dessen Aufbewahrung (siehe [Jetzt sichern](/hilfe/backup#jetzt-sichern)). Ein Modul mit SQLite-Datenbank hält der Supervisor dafür kurz an, je nach Datenmenge bis etwa eine Minute; darum fragt die Seite vorher. Ein Modul mit PostgreSQL läuft weiter. Ein Modul ohne eigene Daten hat keinen Knopf **Sichern**. **Alle Module sichern** sichert jedes Modul mit eigenen Daten nacheinander; angehaltene Module mit PostgreSQL überspringt der Supervisor, ihre letzten Backups bleiben.
- **Gesperrt:** Es läuft immer nur ein Auftrag. Solange einer läuft, sind alle Knöpfe gesperrt, auch **Auf … aktualisieren**, und die Karte sagt, warum. Ist ein Update eines Moduls nicht abgeschlossen oder wartet es auf die Wiederherstellung seines Backups, gehen Starten, Sichern und Aktualisieren nicht; Anhalten geht weiter. Das Update beendet die Person, die den Server betreut, im Terminal des Servers; welcher Befehl dafür nötig ist, nennt `vos-supervisor start <id>`.
- **Fehler:** Lässt sich ein Auftrag nicht starten, steht der Grund unter den Knöpfen der Karte, bei **Alle Module sichern** unter diesem Knopf. Scheitert er später, steht es im Ergebnis oben. Heißt es nach dem Sichern, der Schlüssel fehle, siehe [Schlüssel anlegen](/hilfe/backup#schluessel).

## Modul aktualisieren {#aktualisieren}

Bietet der Katalog eine neuere Version an, steht auf der Karte „Version … verfügbar“ und der Knopf **Auf … aktualisieren** (**Aktualisieren** oben lädt nur die Seite neu). Er öffnet einen Vergleich der installierten mit der neuen Version: welche Rechte in VereinOS das Modul neu bekommt oder verliert, ob es künftig ins Internet darf oder nicht mehr, ob sich die Adresse seiner Oberfläche ändert, ob es VereinOS anderes anbietet (eigene Rechte, Benachrichtigungen, Kacheln, Zähler, Exporte) und ob das Programm aus einer anderen Quelle kommt (Name des Images); sonst steht dort „Rechte und Internetzugang bleiben gleich.“ **Zustimmen und aktualisieren** (ohne solche Änderungen **Jetzt aktualisieren**) bestätigst du mit deinem Passkey; die Zustimmung gilt nur für genau die gezeigte Version. Ein Modul mit eigenen Daten sichert der Supervisor vorher verschlüsselt. Dann startet die neue Version, das Modul ist kurz nicht erreichbar, und neue Rechte gelten erst, wenn sie läuft; klappt das nicht, kommt die bisherige Version zurück. Fortschritt und Ergebnis zeigt die Seite oben, jedes Update steht im Prüfprotokoll. Hat sich der Katalog inzwischen geändert oder heißt es, die neue Version ändere anderes, als du zugestimmt hast, öffne den Vergleich noch einmal und prüfe ihn. **Später** schließt den Vergleich, Hinweis und Knopf bleiben. **Jetzt nicht** blendet den Hinweis für diese Version auf diesem Gerät aus; der Knopf steht dann im Menü der Karte (⋮), und eine noch neuere Version zeigt den Hinweis wieder. Braucht die neue Version eine andere Datenbank oder bringt sie eine eigene Oberfläche mit bzw. hat keine mehr, kann ein Update das nicht: Der Vergleich erklärt das und bietet nur **Jetzt nicht** und **Schließen**, die installierte Version läuft weiter. Solche Versionen spielt die Person ein, die den Server betreut.

## Modul entfernen {#entfernen}

Im Menü der Karte (⋮) wählst du **Entfernen**. Mit **Daten behalten** findet das Modul seine Daten wieder, wenn du es später neu installierst. **Daten unwiderruflich löschen** entfernt auch alle Daten des Moduls, darunter Angaben über Mitglieder; dafür tippst du die Modul-ID ein. Sichere die Daten vorher mit **Sichern** auf der Karte, siehe [Starten, anhalten und sichern](/hilfe/module#starten-anhalten). Anmeldung und Adresse des Moduls löscht VereinOS dabei selbst; installierst du es später neu, bekommt es eine neue Adresse. Jeder Vorgang steht im Prüfprotokoll.
