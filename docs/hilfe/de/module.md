# Module

Module erweitern VereinOS um Funktionen für euren Verein, etwa die Imkerei oder die Vereinskasse. Unter **Verwaltung → Module** siehst du drei Reiter: **Installiert** zeigt eure Module als Karten, **Hinzufügen** den Katalog, **Updates** neue Versionen. Mit dem Recht „Module installieren und entfernen“ fügst du dort Module hinzu, startest, hältst an, sicherst, aktualisierst und entfernst sie. Ändern geht nur am Computer; am Handy kannst du alles lesen.

## Modulverwaltung verbinden {#verbinden}

Die **Modulverwaltung** ist das Programm, das die Module auf dem Server startet und anhält. Ist sie nicht verbunden, zeigt die Seite nur die Module, die für die Anmeldung eingetragen sind, mit „Zustand unbekannt“. Wie die Person, die den Server betreut, das prüft, steht unter [Supervisor verbinden](/hilfe/supervisor).

## Karte und Detailseite {#zustaende}

Jede Karte nennt Name, Zustand und in einem Satz, wofür das Modul da ist. „Nicht von VereinOS“ steht nur bei Modulen, die nicht von VereinOS kommen. Höchstens eine Hinweiszeile sagt, was zu tun ist, das Wichtigste zuerst: gestört, Zustand unbekannt, Anmeldung fehlt, Update verfügbar, Einstellungen offen. Das Symbol mit dem Kreispfeil oben lädt den Stand neu; der Zustand kann nach einer Änderung bis zu 10 Sekunden brauchen.
- **läuft:** Das Modul arbeitet normal. **startet:** Es wird gerade gestartet, meist nur Sekunden.
- **angehalten:** Jemand hat es angehalten. Es braucht dann keinen Speicher.
- **gestört:** Es stürzt immer wieder ab, seine Datenbank läuft nicht, oder seine Oberfläche hat mehrmals nicht geantwortet. Die anderen Module laufen weiter.
- **Zustand unbekannt:** VereinOS weiß es gerade nicht, etwa weil die Modulverwaltung nicht verbunden ist.

Im Menü der Karte (⋮) führt **Details** zur Seite des Moduls: was es in VereinOS darf, welche Rollen es vorschlägt und unter **Pflege** Starten, Anhalten, Sichern und Entfernen.

## Speicher und Rechenzeit {#verbrauch}

Auf der Detailseite stehen unter **Technische Angaben** (zum Aufklappen) Version, Datum, Herausgeber, Datenbank, Internetzugang sowie Speicher und Rechenzeit. Der Balken zeigt den belegten Speicher verglichen mit der festen Grenze des Moduls, eine eigene Datenbank zählt mit. Die Rechenzeit ist der Anteil an den Prozessorkernen, den das Modul nutzen darf.

## Modul hinzufügen {#installieren}

Im Reiter **Hinzufügen** steht jedes Modul aus dem Katalog als Karte, mit Herausgeber und einem Satz zum Zweck; **Details** klappt Grenzen, Datenbank, Internetzugang, Rechte und vorgeschlagene Rollen auf. **Hinzufügen** öffnet einen Assistenten in wenigen Schritten: Zuerst steht, **was das Modul darf**, in Alltagssprache, mit Herausgeber und bei anderen Anbietern einem Warnhinweis (siehe [Module anderer Anbieter](/hilfe/module-anbieter)). Schlägt das Modul Rollen vor, wählst du sie im Schritt **Rollen**. Die **Zusammenfassung** nennt, was hinzukommt; mit **Hinzufügen** bestätigst du mit deinem Passkey. Kennungen von Rechten und Rollen stehen nur unter **Details**. Das Hinzufügen dauert meist ein bis zwei Minuten; der Assistent und danach eine Leiste über den Reitern zeigen, seit wann es läuft. **Schließen** oder die Seite verlassen hält nichts an, auch Neuladen nicht. Dauert es länger als fünf Minuten, sagt die Seite das; du musst nichts tun. Kommt nach einer Viertelstunde noch kein Ergebnis, bitte die Person, die den Server betreut, nachzusehen. Es läuft immer nur ein Vorgang. Klappt es nicht, steht der Grund in Alltagssprache da, technische Einzelheiten unter „Für die Person, die den Server betreut“, und **Nochmal versuchen** öffnet den Assistenten neu. Heißt es, das Modul ließ sich nicht herunterladen, braucht der Server Internet; heißt es, die Version gebe es (noch) nicht, versuche es nach dem nächsten Update von VereinOS.

Manche Module, etwa „Spenden“ für Zuwendungsbestätigungen, möchten die Anschrift einzelner Mitglieder lesen: Straße, PLZ, Ort und Land. Dafür steht beim Hinzufügen, beim Aktualisieren und bei **Einrichten** ein eigenes Häkchen; erst dann geht der Knopf. Kein Modul bekommt eine Liste aller Anschriften, und jeder Abruf steht mit Anzahl im Prüfprotokoll. Fehlt die Zustimmung (etwa nach einem Umzug des Servers), läuft das Modul ohne Anschriften weiter; du gibst sie beim nächsten **Einrichten** oder Update. Liefert ein Modul der Vereinskasse Buchungsvorschläge, nennt der Abschnitt **Buchungsvorschläge für die Kasse** jede Art; „Personenbezogen“ heißt: ohne Namen, aber Beträge einzelner Vorgänge lassen sich ablesen.

## Vorgeschlagene Rollen {#vorgeschlagene-rollen}

Manche Module schlagen Rollen vor, die Imkerei etwa „Imker“ und „Imkerei ansehen“. Sie stehen beim Hinzufügen und Aktualisieren unter **Vorgeschlagene Rollen**, jede mit einem Kästchen. Eine neue Rolle ist schon ausgewählt. Gibt es die Rolle schon, ist die Zeile hervorgehoben und nicht ausgewählt: Sie bekäme zusätzliche Rechte, sofort für alle, die sie haben. Ist eine Zeile ausgegraut, steht darunter der Grund, meist weil du die Rechte nicht alle selbst hast (siehe [Niemand vergibt mehr, als er selbst hat](/hilfe/rollen#ausweitung)). Die Rollen legt VereinOS erst an, wenn das Hinzufügen geklappt hat; **niemand bekommt sie dabei zugewiesen**. Klappt das Übernehmen nicht, bleibt das Modul installiert, und die Seite führt dich zu den Rollen.

## Nach dem Hinzufügen {#nach-dem-installieren}

VereinOS richtet Adresse und Anmeldung des Moduls selbst ein. Zum Schluss steht „… ist bereit.“ mit den **nächsten Schritten**, je mit Haken, sobald erledigt: **Einstellungen vornehmen** (nur wenn das Modul welche hat), **Rollen an Personen vergeben** (nur mit übernommenen Rollen; sie hat anfangs niemand, du vergibst sie unter **Konten** oder bindest sie an eine Gruppe) und **Öffnen**. **Später** hält die Schritte auf der Karte fest: „Nächste Schritte (1 von 3 erledigt)“ öffnet sie wieder, und sind alle erledigt, verschwindet der Hinweis. **Jetzt nicht** blendet ihn aus; die Seite des Moduls zeigt die Schritte weiter. Beides merkt sich nur dieser Browser. Das neue Modul steht bis zum Neuladen oben unter **Installiert**. Steht auf der Karte „Anmeldung nicht eingerichtet“, wähle **Einrichten** und bestätige mit deinem Passkey; das Modul startet dafür kurz neu. Öffnet sich die Adresse nicht, fehlt meist der DNS-Eintrag für die Adressen der Module (`*.` vor deiner Domain).

## Für mich {#fuer-mich}

Manche Module haben eine Seite für jedes Mitglied, etwa „Meine Spenden“. Mitglieder finden sie unter **Apps → Für mich** und in der Kachel **Für mich**, auch ohne Recht im Modul; die Seite zeigt nur die eigenen Daten. Gäste und Konten ohne Mitglied sehen sie nicht. Bringt ein Update eine solche Seite neu mit, braucht es deine Zustimmung, denn dann sehen alle Mitglieder, dass das Modul installiert ist.

## Einstellungen des Moduls {#einrichtungs-assistent}

Manche Module brauchen vor dem ersten Einsatz Einstellungen, Beiträge zum Beispiel Gläubiger-ID, Vereinskonto und Beitragssätze. Dann steht auf der Karte „Noch nicht fertig eingerichtet“ und der Knopf **Einstellungen**, auf dem Schreibtisch unter „Offene Assistenten“ die Karte „{Modul} einrichten“. Im Assistenten kannst du jederzeit **Später** wählen und dort weitermachen; **Jetzt nicht** blendet die Schreibtisch-Karte aus. Direkt nach dem Hinzufügen kann es ein paar Sekunden dauern, bis der Assistent bereitsteht.

## Anmeldung einrichten {#anmeldung}

Steht auf der Karte „Anmeldung nicht eingerichtet“, genügt **Einrichten**, siehe [Nach dem Hinzufügen](/hilfe/module#nach-dem-installieren). Das Terminal braucht die Person, die den Server betreut, nur für ein Modul ohne eigene Oberfläche oder wenn VereinOS unter einer IP-Adresse läuft: `sudo -u vereinos vos-core oidc-client set --manifest modules/<id>/module.json --redirect-uri /callback`, danach das ausgegebene `client_secret` an das Modul geben und [neu starten](/hilfe/konfiguration#neustart).

## Starten, anhalten und sichern {#starten-anhalten}

Diese Aktionen stehen im Menü der Karte (⋮) und auf der Detailseite unter **Pflege**; du bestätigst mit deinem Passkey. **Anhalten** fragt vorher: Mitglieder erreichen das Modul danach nicht, bis du es wieder startest. **Sichern** legt ein verschlüsseltes Backup des Moduls an (siehe [Jetzt sichern](/hilfe/backup#jetzt-sichern)); manche Module sind dabei kurz nicht erreichbar, je nach Datenmenge bis etwa eine Minute; dann fragt die Seite vorher. Ein Modul ohne eigene Daten hat kein **Sichern**. **Alle Module sichern** steht unter **Verwaltung → Backup** (siehe [Jetzt sichern](/hilfe/backup#jetzt-sichern)); das Menü ⋮ oben auf der Modulseite führt dorthin. Es läuft immer nur ein Vorgang; solange einer läuft, sind die Aktionen gesperrt, und ein kurzer Satz sagt, warum. Ist ein Update nicht abgeschlossen oder wartet ein Modul auf die Wiederherstellung seines Backups, gehen Starten, Sichern und Aktualisieren nicht, Anhalten schon; das beendet die Person, die den Server betreut. Lässt sich ein Vorgang nicht starten, steht der Grund auf der Karte bzw. unter den Knöpfen; scheitert er später, steht es oben. Fehlt der Schlüssel für Sicherungen, siehe [Schlüssel anlegen](/hilfe/backup#schluessel).

## Modul aktualisieren {#aktualisieren}

Gibt es eine neuere Version, zählt der Reiter **Updates** sie, und auf der Karte steht „Version … verfügbar“ mit **Zum Update**. **Ansehen** bzw. **Zum Update** öffnet den Vergleich: welche Rechte das Modul neu bekommt oder verliert, ob es ins Internet darf, ob sich seine Adresse ändert, ob es VereinOS anderes anbietet (Rechte, Benachrichtigungen, Kacheln, Zähler, Exporte, Seiten für alle Mitglieder, Buchungsvorschläge) und ob das Programm aus einer anderen Quelle kommt. **Zustimmen und aktualisieren** (ohne solche Änderungen **Jetzt aktualisieren**) bestätigst du mit deinem Passkey; die Zustimmung gilt nur für diese Version. Ein Modul mit eigenen Daten wird vorher gesichert; klappt das Update nicht, kommt die bisherige Version zurück. Dauert es länger als fünf Minuten, sagt die Seite das; kommt nach einer Viertelstunde noch kein Ergebnis, bitte die Person, die den Server betreut, nachzusehen. **Später** schließt den Vergleich. **Jetzt nicht** stellt das Update auf diesem Gerät zurück: Es steht dann im Reiter **Updates** unter „Zurückgestellt“, und eine noch neuere Version zeigt den Hinweis wieder. Braucht die neue Version eine andere Datenbank oder ändert sie, ob es eine Oberfläche gibt, erklärt der Vergleich das; solche Versionen spielt die Person ein, die den Server betreut.

## Modul entfernen {#entfernen}

Im Menü der Karte (⋮) oder auf der Detailseite wählst du **Entfernen**. Mit **Daten behalten** findet das Modul seine Daten wieder, wenn du es später neu hinzufügst. **Daten unwiderruflich löschen** entfernt auch alle Daten des Moduls, darunter Angaben über Mitglieder; dafür tippst du die Modul-ID ein. Sichere vorher mit **Sichern**, siehe [Starten, anhalten und sichern](/hilfe/module#starten-anhalten). Darf das Modul E-Mails senden, gehen seine noch wartenden E-Mails nicht mehr raus. Anmeldung und Adresse löscht VereinOS selbst. Jeder Vorgang steht im Prüfprotokoll.
