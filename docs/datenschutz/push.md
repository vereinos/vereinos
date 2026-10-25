# Verarbeitungsverzeichnis: Web-Push (Kern)

**Zweck:** Ein Gerät meldet sich, wenn für das Konto eine Benachrichtigung eingeht, auch wenn VereinOS gerade nicht offen ist. Das Gerät zeigt nur den Titel; den Inhalt sieht die Person erst nach der Anmeldung in VereinOS. Siehe [Benachrichtigungen → Push](../benachrichtigungen.md#push).

**Betroffene:** Personen mit einem Konto in VereinOS, die Push („Mitteilungen auf diesem Gerät“) auf einem Gerät eingeschaltet haben.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Gerät (Tabelle `push_subscriptions`): zufällige ID, Konto-Kennung, Push-Endpunkt des Browsers, öffentlicher Schlüssel und Auth-Geheimnis des Browsers, Sprache, Gerätebezeichnung vom Browser (z. B. „Firefox auf Android“, höchstens 64 Zeichen), Zeitpunkte von Einschalten, letzter Meldung der App und letzter Zustellung | Push an genau dieses Gerät senden, verschlüsselt für dieses Gerät; Liste der eigenen Geräte | bis die Person das Gerät abmeldet, sich auf dem Gerät aus VereinOS abmeldet oder „Überall abmelden“ wählt (dann alle Geräte des Kontos, auch wenn ein anderer Client `logout-all` aufruft); bis das Konto per Wiederherstellungslink zurückgeholt wird (alle Geräte des Kontos); bis die App beim Start feststellt, dass das angemeldete Konto das Gerät nicht (mehr) hat; **180 Tage** nach der letzten Meldung der App (tägliche Bereinigung); sofort, wenn der Push-Dienst das Gerät nicht mehr kennt (`404`/`410`); höchstens 10 je Konto, darüber fällt das älteste weg; sofort mit dem Konto (Löschweitergabe); alle, wenn `core.key` ausgetauscht wird |
| Warteschlange (Tabelle `push_queue`): Verweis auf Benachrichtigung und Gerät, Versuche, nächster Versuch, Zeitpunkt | Push zustellen, auch nach einem Neustart oder Ausfall des Push-Dienstes | bis zur Zustellung, höchstens **24 Stunden** (danach verworfen und bereinigt); mit der Benachrichtigung, dem Gerät oder dem Konto |
| VAPID-Schlüssel (Tabelle `push_vapid_keys`) | den Kern gegenüber den Push-Diensten ausweisen | keine Personendaten; nur verschlüsselt gespeichert (Schlüssel aus `core.key`) |

Der Push-Endpunkt ist eine Gerätekennung und damit personenbezogen. Nur das eigene Konto sieht seine Geräte, und zwar ohne Endpunkt. Meldet sich auf einem Gerät ein anderes Konto an, bekommt es dort keine Mitteilungen, bevor es selbst im Dialog zustimmt: Die App bestätigt beim Start nur Geräte, die das angemeldete Konto hat, und kündigt sonst das Abo im Browser. Stimmt das neue Konto zu, geht das Gerät auf dieses über; was für das alte Konto noch wartete, wird verworfen.

**Übermittlung an Dritte:** Der Push geht über den Push-Dienst des Browser-Herstellers: Google (Firebase Cloud Messaging, Chrome, Edge auf Android u. a.), Apple (Safari), Mozilla (Firefox) oder Microsoft (Windows Push Notification Services). Diese Dienste können ihren Sitz oder Server außerhalb der EU haben, insbesondere in den USA (Angemessenheitsbeschluss EU-US Data Privacy Framework, soweit der Anbieter zertifiziert ist). Der Inhalt ist **Ende-zu-Ende verschlüsselt** (RFC 8291): Der Push-Dienst sieht den Endpunkt, Größe und Zeitpunkt der Nachricht, `TTL` und `Urgency` und die IP-Adresse des Servers, **nicht den Titel**. Der Kern sendet nur an die Hosts dieser Dienste.

**Was ein Push enthält:** nur Titel (in der Sprache des Geräts), Link und die zufällige ID der Benachrichtigung, **nie den Text**. Auf dem Sperrbildschirm erscheint daher nur der Titel. Postfach-Hinweise tragen den neutralen Titel „Neues Dokument im Postfach“; der Titel des Dokuments geht nicht mit.

**Nicht** gespeichert oder protokolliert: Logs nennen nur Ergebnis, Status-Code und Host des Push-Dienstes, nie Endpunkt, Konto-ID oder Titel. Ein- und Abschalten kommt nicht ins Prüfprotokoll: Es ist eine persönliche Einstellung des Kontos, keine Aktion der Administration.

**Rechtsgrundlage:** Einwilligung, Art. 6 Abs. 1 lit. a DSGVO, je Gerät. Die App fragt erst nach einer Erklärung (Zustimmungsdialog), erst danach fragt der Browser. Widerruf jederzeit je Gerät unter „Profil und Einstellungen → Benachrichtigungen“ („Abmelden“, auch für ein anderes Gerät: es bleibt abgemeldet, die App legt es beim nächsten Start nicht neu an), durch Abmelden aus VereinOS auf dem Gerät, für alle Geräte mit „Überall abmelden“, oder in den Einstellungen des Browsers. Nach einem Wiederherstellungslink löscht der Kern alle Geräte des Kontos von sich aus; wer danach wieder Push möchte, stimmt auf dem Gerät neu zu.

**Auskunft (Art. 15):** Die Person sieht ihre Geräte mit ID, Bezeichnung und den Zeitpunkten von Einschalten und letzter Zustellung unter „Profil und Einstellungen → Benachrichtigungen“ bzw. über `GET /api/v1/notifications/push/devices`. Endpunkt, Sprache, Zeitpunkt der letzten Meldung der App und die Schlüssel des Browsers gibt die API bewusst nicht aus; diese gibt die Administration auf Antrag aus der Datenbank heraus (Tabelle `push_subscriptions`, Spalte `account_id` = Konto-Kennung), dazu wartende Einträge aus `push_queue` (über `subscription_id`).

**Löschung:** automatisch nach den Fristen oben; mit dem Konto sofort und vollständig (Fremdschlüssel mit `ON DELETE CASCADE`). `secure_delete` der Datenbank überschreibt gelöschte Inhalte.
