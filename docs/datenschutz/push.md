# Verarbeitungsverzeichnis: Web-Push (Kern)

**Zweck:** Ein Gerät meldet sich, wenn für das Konto eine Benachrichtigung eingeht, auch wenn VereinOS gerade nicht offen ist. Das Gerät zeigt nur den Titel; den Inhalt sieht die Person erst nach der Anmeldung in VereinOS. Siehe [Benachrichtigungen → Push](../benachrichtigungen.md#push).

**Betroffene:** Personen mit einem Konto in VereinOS, die Push auf einem Gerät eingeschaltet haben.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Gerät (Tabelle `push_subscriptions`): zufällige ID, Konto-Kennung, Push-Endpunkt des Browsers, öffentlicher Schlüssel und Auth-Geheimnis des Browsers, Sprache, Gerätebezeichnung vom Browser (z. B. „Firefox auf Android“, höchstens 64 Zeichen), Zeitpunkte von Einschalten, letzter Meldung der App und letzter Zustellung | Push an genau dieses Gerät senden, verschlüsselt für dieses Gerät; Liste der eigenen Geräte | bis die Person das Gerät abmeldet oder sich aus VereinOS abmeldet; **180 Tage** nach der letzten Meldung der App (tägliche Bereinigung); sofort, wenn der Push-Dienst das Gerät nicht mehr kennt (`404`/`410`); höchstens 10 je Konto, darüber fällt das älteste weg; sofort mit dem Konto (Löschweitergabe); alle, wenn `core.key` ausgetauscht wird |
| Warteschlange (Tabelle `push_queue`): Verweis auf Benachrichtigung und Gerät, Versuche, nächster Versuch, Zeitpunkt | Push zustellen, auch nach einem Neustart oder Ausfall des Push-Dienstes | bis zur Zustellung, höchstens **24 Stunden** (danach verworfen und bereinigt); mit der Benachrichtigung, dem Gerät oder dem Konto |
| VAPID-Schlüssel (Tabelle `push_vapid_keys`) | den Kern gegenüber den Push-Diensten ausweisen | keine Personendaten; nur verschlüsselt gespeichert (Schlüssel aus `core.key`) |

Der Push-Endpunkt ist eine Gerätekennung und damit personenbezogen. Nur das eigene Konto sieht seine Geräte, und zwar ohne Endpunkt. Ein Gerät, auf dem sich ein anderes Konto anmeldet, geht auf dieses über; was für das alte Konto noch wartete, wird verworfen.

**Übermittlung an Dritte:** Der Push geht über den Push-Dienst des Browser-Herstellers: Google (Firebase Cloud Messaging, Chrome, Edge auf Android u. a.), Apple (Safari), Mozilla (Firefox) oder Microsoft (Windows Push Notification Services). Diese Dienste können ihren Sitz oder Server außerhalb der EU haben, insbesondere in den USA (Angemessenheitsbeschluss EU-US Data Privacy Framework, soweit der Anbieter zertifiziert ist). Der Inhalt ist **Ende-zu-Ende verschlüsselt** (RFC 8291): Der Push-Dienst sieht den Endpunkt, Größe und Zeitpunkt der Nachricht, `TTL` und `Urgency` und die IP-Adresse des Servers, **nicht den Titel**. Der Kern sendet nur an die Hosts dieser Dienste.

**Was ein Push enthält:** nur Titel (in der Sprache des Geräts), Link und die zufällige ID der Benachrichtigung, **nie den Text**. Auf dem Sperrbildschirm erscheint daher nur der Titel. Postfach-Hinweise tragen den neutralen Titel „Neues Dokument im Postfach“; der Titel des Dokuments geht nicht mit.

**Nicht** gespeichert oder protokolliert: Logs nennen nur Ergebnis, Status-Code und Host des Push-Dienstes, nie Endpunkt, Konto-ID oder Titel. Ein- und Abschalten kommt nicht ins Prüfprotokoll: Es ist eine persönliche Einstellung des Kontos, keine Aktion der Administration.

**Rechtsgrundlage:** Einwilligung, Art. 6 Abs. 1 lit. a DSGVO, je Gerät. Die App fragt erst nach einer Erklärung (Zustimmungsdialog), erst danach fragt der Browser. Widerruf jederzeit je Gerät unter „Profil und Einstellungen → Benachrichtigungen“ („Abmelden“), durch Abmelden aus VereinOS auf dem Gerät oder in den Einstellungen des Browsers.

**Löschung:** automatisch nach den Fristen oben; mit dem Konto sofort und vollständig (Fremdschlüssel mit `ON DELETE CASCADE`). `secure_delete` der Datenbank überschreibt gelöschte Inhalte.
