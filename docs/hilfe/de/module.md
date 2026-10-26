# Module

Module erweitern VereinOS, etwa um die Imkerei. Unter **Verwaltung → Module** siehst du, welche Module laufen und wie viel Speicher und Rechenzeit sie brauchen. Mit dem Recht „Module installieren und entfernen“ fügst du dort auch Module hinzu und entfernst sie.

## Supervisor verbinden {#verbinden}

Der **Supervisor** ist das Programm, das die Module auf dem Server startet und anhält. VereinOS fragt ihn über eine Datei auf dem Server, einen sogenannten Socket. Ist er nicht verbunden, zeigt die Seite nur die Module, die für die Anmeldung eingetragen sind, mit dem Zustand „unbekannt“. Zum Verbinden tippst du Befehle im Terminal des Servers (wie das geht: [Eine Einstellung ändern](/hilfe/konfiguration#config-set)). `vos-supervisor` ist hier der Benutzer, unter dem der Supervisor läuft, `vereinos` der von VereinOS. Heißen sie bei dir anders, nimm diese Namen.

```
sudo install -d -m 0750 -o vos-supervisor -g vereinos /run/vereinos-supervisor
sudo -u vos-supervisor vos-supervisor serve --socket /run/vereinos-supervisor/supervisor.sock --socket-group vereinos
```

Der zweite Befehl läuft, bis du ihn beendest. Lass ihn laufen und trage den Socket in einem zweiten Terminal ein:

```
sudo vos-core config set supervisor_socket /run/vereinos-supervisor/supervisor.sock
sudo systemctl restart vereinos
```

Lade die Seite danach neu. Steht dort „Zustand gerade nicht abrufbar“, läuft der Supervisor nicht, oder VereinOS darf den Socket nicht öffnen.

## Was die Zustände bedeuten {#zustaende}

- **läuft:** Das Modul arbeitet normal.
- **startet:** Es wird gerade gestartet. Das dauert meist nur Sekunden.
- **angehalten:** Jemand hat es angehalten, etwa mit `vos-supervisor stop`. Es braucht dann keinen Speicher.
- **gestört:** Es stürzt immer wieder ab, seine Datenbank läuft nicht, oder seine Oberfläche hat mehrmals nicht geantwortet. Die anderen Module laufen weiter.
- **unbekannt:** VereinOS weiß es gerade nicht, etwa weil der Supervisor nicht verbunden ist.

Der Supervisor fragt höchstens alle 10 Sekunden nach. Nach einer Änderung kann es also kurz dauern, bis „Aktualisieren“ den neuen Zustand zeigt.

## Speicher und Rechenzeit {#verbrauch}

Jedes Modul bringt feste Grenzen mit. Der Balken zeigt, wie viel Speicher es gerade belegt, verglichen mit seiner Grenze. Hat das Modul eine eigene Datenbank, zählt sie mit. Die Rechenzeit ist der Anteil an den Prozessorkernen, die das Modul nutzen darf. Ist ein Wert gerade nicht bekannt, steht dort nur die Grenze.

## Anmeldung einrichten {#anmeldung}

Steht bei einem Modul „Anmeldung noch nicht eingerichtet“, können sich Mitglieder dort noch nicht mit ihrem VereinOS-Konto anmelden. Das holst du im Terminal nach:

```
sudo -u vereinos vos-core oidc-client set --manifest modules/<id>/module.json --redirect-uri /callback
```

`<id>` ist der Kurzname des Moduls. Danach VereinOS neu starten, siehe [Neu starten](/hilfe/konfiguration#neustart).

## Modul installieren {#installieren}

**Modul hinzufügen** zeigt die Module, die mit VereinOS ausgeliefert werden, mit ihren Grenzen, ihrer Datenbank und den Rechten, die sie in VereinOS bekommen. „Braucht Internet“ heißt: Das Modul darf Verbindungen nach außen aufbauen. Nach **Installieren** bestätigst du mit deinem Passkey. Der Supervisor lädt das Modul dann herunter und startet es; das dauert meist ein bis zwei Minuten. Du kannst die Seite währenddessen verlassen. Es läuft immer nur ein Vorgang.

## Nach dem Installieren {#nach-dem-installieren}

VereinOS richtet Adresse und Anmeldung des Moduls selbst ein. Sobald der Vorgang fertig ist, erscheint auf der Karte **Öffnen**, ohne Neustart. Steht dort „Anmeldung nicht eingerichtet“, etwa weil das Modul im Terminal installiert wurde, wähle **Einrichten** und bestätige mit deinem Passkey; das Modul startet dafür kurz neu. Öffnet sich die Adresse im Browser nicht, fehlt meist der DNS-Eintrag für die Adressen der Module (`*.` vor deiner Domain).

## Modul entfernen {#entfernen}

Im Menü der Karte (⋮) wählst du **Entfernen**. Mit **Daten behalten** findet das Modul seine Daten wieder, wenn du es später neu installierst. **Daten unwiderruflich löschen** entfernt auch alle Daten des Moduls, darunter Angaben über Mitglieder; dafür tippst du die Modul-ID ein. Eine Sicherung davor gibt es noch nicht. Anmeldung und Adresse bleiben im Kern eingetragen, bis du sie mit `vos-core oidc-client remove <id>` und `vos-core ingress remove <id>` entfernst. Jeder Vorgang steht im Prüfprotokoll.
