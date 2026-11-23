# Module

Module erweitern VereinOS, etwa um die Imkerei. Unter **Verwaltung → Module** siehst du, welche Module laufen und wie viel Speicher und Rechenzeit sie brauchen. Mit dem Recht „Module installieren und entfernen“ fügst du dort auch Module hinzu, startest, hältst an, sicherst und entfernst sie.

## Supervisor verbinden {#verbinden}

Der **Supervisor** ist das Programm, das die Module auf dem Server startet und anhält. Ist er nicht verbunden, zeigt die Seite nur die Module, die für die Anmeldung eingetragen sind, mit dem Zustand „unbekannt“. Wie du das prüfst und ihn ohne das Debian-Paket von Hand startest, steht unter [Supervisor verbinden](/hilfe/supervisor).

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

## Vorgeschlagene Rollen {#vorgeschlagene-rollen}

Manche Module schlagen Rollen vor, die Imkerei etwa „Imker“ und „Imkerei ansehen“. Sie stehen beim Hinzufügen und beim Aktualisieren unter den Rechten im Abschnitt **Vorgeschlagene Rollen**, jede mit einem Kästchen. Eine neue Rolle ist schon ausgewählt. Gibt es eine Rolle mit dieser Kennung schon, ist die Zeile farbig hervorgehoben und nicht ausgewählt: Die Rolle bekäme zusätzliche Rechte, und das wirkt sofort für alle, die sie haben; die Zeile nennt, für wie viele Personen. Eine Rolle, die schon alle Rechte hat, erscheint nicht. Ist eine Zeile ausgegraut, steht darunter der Grund, meist weil du die Rechte der Rolle nicht alle selbst hast (siehe [Niemand vergibt mehr, als er selbst hat](/hilfe/rollen#ausweitung)). Nimmst du alle Häkchen weg, wird das Modul ohne Rollen installiert. Die gewählten Rollen legt VereinOS erst an, wenn die Installation geklappt hat; **niemand bekommt sie dabei zugewiesen**, das machst du danach bei den Konten. Klappt das Übernehmen nicht, bleibt das Modul trotzdem installiert, und die Seite führt dich zu den Rollen. Hat sich eine Rolle inzwischen geändert, zeigt die Seite die Vorschläge mit dem neuen Stand noch einmal; **Ohne Rollen fortfahren** lässt alles, wie es ist.

## Nach dem Installieren {#nach-dem-installieren}

VereinOS richtet Adresse und Anmeldung des Moduls selbst ein. Sobald der Vorgang fertig ist, erscheint auf der Karte **Öffnen**, ohne Neustart. Steht dort „Anmeldung nicht eingerichtet“, etwa weil das Modul im Terminal installiert wurde, wähle den Knopf **Einrichten** daneben und bestätige mit deinem Passkey; das Modul startet dafür kurz neu. Dieser Knopf richtet nur die Anmeldung ein, nicht die Einstellungen des Moduls (siehe [Einstellungen des Moduls](/hilfe/module#einrichtungs-assistent)). Öffnet sich die Adresse im Browser nicht, fehlt meist der DNS-Eintrag für die Adressen der Module (`*.` vor deiner Domain).

## Einstellungen des Moduls {#einrichtungs-assistent}

Manche Module brauchen vor dem ersten Einsatz ein paar Einstellungen, beim Modul Beiträge zum Beispiel Gläubiger-ID, Vereinskonto und Beitragssätze. Ein solches Modul hat einen **Einrichtungs-Assistenten**. Nach dem Hinzufügen steht unter der Meldung „… ist installiert“ **Einstellungen jetzt vornehmen**, auf dem Schreibtisch erscheint unter „Offene Assistenten“ die Karte „{Modul} einrichten“, und auf der Karte des Moduls hier steht **Einstellungen vornehmen**. Direkt nach dem Hinzufügen kann es ein paar Sekunden dauern, bis das Modul läuft und der Assistent bereitsteht. Knöpfe und Karte sehen nur Personen, die das Modul einrichten dürfen; den Hinweis „Eingerichtet“ sehen alle, die die Modulübersicht sehen.

Im Assistenten kannst du jederzeit **Später** wählen: Die Karte bleibt auf dem Schreibtisch, und es geht dort weiter, wo du aufgehört hast. Auf der Karte des Moduls steht dann **Einstellungen fortsetzen**. **Jetzt nicht** blendet die Karte aus; starten kannst du den Assistenten dann jederzeit hier mit **Einstellungen vornehmen**. Ist alles eingestellt, steht auf der Karte des Moduls „Eingerichtet“. Antwortet das Modul gerade nicht, fehlen Karte und Knopf, bis es wieder läuft.

## Anmeldung einrichten {#anmeldung}

Steht auf der Karte „Anmeldung nicht eingerichtet“, genügt der Knopf **Einrichten** daneben, siehe [Nach dem Installieren](/hilfe/module#nach-dem-installieren); VereinOS muss dafür nicht neu starten. Das Terminal brauchst du nur für ein Modul ohne eigene Oberfläche, wenn die Adresse von VereinOS eine IP-Adresse ist oder wenn du ohne die Verwaltungsoberfläche arbeitest: `sudo -u vereinos vos-core oidc-client set --manifest modules/<id>/module.json --redirect-uri /callback`. `<id>` ist der Kurzname des Moduls. Gib dem Modul das ausgegebene `client_secret` und starte VereinOS danach neu, siehe [Neu starten](/hilfe/konfiguration#neustart).

## Starten, anhalten und sichern {#starten-anhalten}

Vor dem ersten Auftrag bestätigst du mit deinem Passkey. Fortschritt und Ergebnis zeigt die Seite oben, wie beim Installieren; du kannst sie währenddessen verlassen.
- **Starten / Anhalten:** Auf der Karte steht **Starten**, wenn das Modul angehalten, gestört oder unbekannt ist, sonst **Anhalten**. **Anhalten** fragt vorher nach: Mitglieder erreichen das Modul danach nicht mehr, bis du es wieder startest.
- **Sichern:** legt ein verschlüsseltes Backup des Moduls an, im Backup-Ordner des Servers und mit dessen Aufbewahrung (siehe [Jetzt sichern](/hilfe/backup#jetzt-sichern)). Ein Modul mit SQLite-Datenbank hält der Supervisor dafür kurz an, je nach Datenmenge bis etwa eine Minute; darum fragt die Seite vorher. Ein Modul mit PostgreSQL läuft weiter. Ein Modul ohne eigene Daten hat keinen Knopf **Sichern**. **Alle Module sichern** sichert jedes Modul mit eigenen Daten nacheinander; angehaltene Module mit PostgreSQL überspringt der Supervisor, ihre letzten Backups bleiben.
- **Gesperrt:** Es läuft immer nur ein Auftrag. Solange einer läuft, sind alle Knöpfe gesperrt, auch **Auf … aktualisieren**, und die Karte sagt, warum. Ist ein Update eines Moduls nicht abgeschlossen oder wartet es auf die Wiederherstellung seines Backups, gehen Starten, Sichern und Aktualisieren nicht; Anhalten geht weiter. Das Update beendet die Person, die den Server betreut, im Terminal des Servers; welcher Befehl dafür nötig ist, nennt `vos-supervisor start <id>`.
- **Fehler:** Lässt sich ein Auftrag nicht starten, steht der Grund unter den Knöpfen der Karte, bei **Alle Module sichern** unter diesem Knopf. Scheitert er später, steht es im Ergebnis oben. Heißt es nach dem Sichern, der Schlüssel fehle, siehe [Schlüssel anlegen](/hilfe/backup#schluessel).

## Modul aktualisieren {#aktualisieren}

Bietet der Katalog eine neuere Version an, steht auf der Karte „Version … verfügbar“ und der Knopf **Auf … aktualisieren** (**Aktualisieren** oben lädt nur die Seite neu). Er öffnet einen Vergleich der installierten mit der neuen Version: welche Rechte in VereinOS das Modul neu bekommt oder verliert, ob es künftig ins Internet darf oder nicht mehr, ob sich die Adresse seiner Oberfläche ändert, ob es VereinOS anderes anbietet (eigene Rechte, Benachrichtigungen, Kacheln, Zähler, Exporte) und ob das Programm aus einer anderen Quelle kommt (Name des Images); sonst steht dort „Rechte und Internetzugang bleiben gleich.“ **Zustimmen und aktualisieren** (ohne solche Änderungen **Jetzt aktualisieren**) bestätigst du mit deinem Passkey; die Zustimmung gilt nur für genau die gezeigte Version. Ein Modul mit eigenen Daten sichert der Supervisor vorher verschlüsselt. Dann startet die neue Version, das Modul ist kurz nicht erreichbar, und neue Rechte gelten erst, wenn sie läuft; klappt das nicht, kommt die bisherige Version zurück. Fortschritt und Ergebnis zeigt die Seite oben, jedes Update steht im Prüfprotokoll. Hat sich der Katalog inzwischen geändert oder heißt es, die neue Version ändere anderes, als du zugestimmt hast, öffne den Vergleich noch einmal und prüfe ihn. **Später** schließt den Vergleich, Hinweis und Knopf bleiben. **Jetzt nicht** blendet den Hinweis für diese Version auf diesem Gerät aus; der Knopf steht dann im Menü der Karte (⋮), und eine noch neuere Version zeigt den Hinweis wieder. Braucht die neue Version eine andere Datenbank oder bringt sie eine eigene Oberfläche mit bzw. hat keine mehr, kann ein Update das nicht: Der Vergleich erklärt das und bietet nur **Jetzt nicht** und **Schließen**, die installierte Version läuft weiter. Solche Versionen spielt die Person ein, die den Server betreut.

## Modul entfernen {#entfernen}

Im Menü der Karte (⋮) wählst du **Entfernen**. Mit **Daten behalten** findet das Modul seine Daten wieder, wenn du es später neu installierst. **Daten unwiderruflich löschen** entfernt auch alle Daten des Moduls, darunter Angaben über Mitglieder; dafür tippst du die Modul-ID ein. Sichere die Daten vorher mit **Sichern** auf der Karte, siehe [Starten, anhalten und sichern](/hilfe/module#starten-anhalten). Darf das Modul E-Mails senden, sagt der Dialog, dass seine noch wartenden E-Mails nicht mehr rausgehen. Anmeldung und Adresse des Moduls löscht VereinOS dabei selbst; installierst du es später neu, bekommt es eine neue Adresse. Jeder Vorgang steht im Prüfprotokoll.
