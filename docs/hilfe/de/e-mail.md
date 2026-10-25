# E-Mail-Postfach

VereinOS kann über ein Postfach senden, das dein Verein schon hat. Einen eigenen Mailserver brauchst du nicht. Du richtest das Postfach unter „Verwaltung → Verein → E-Mail“ ein. Die Zugangsdaten findest du im Kundenmenü deines Anbieters, meist unter „E-Mail“, „Postfach“ oder „SMTP“.

**SMTP** ist das Verfahren, mit dem E-Mails verschickt werden. Der **Server** (auch „Host“ oder „Postausgang“) ist die Adresse des Rechners, über den dein Anbieter E-Mails verschickt, zum Beispiel `smtp.example.org`.

Beim Speichern, beim Entfernen und für die Test-Mail fragt VereinOS noch einmal nach deinem Passkey oder Code. So kann niemand mit einer fremden Sitzung das Passwort an einen anderen Server schicken.

## Verschlüsselung {#verschluesselung}

VereinOS sendet nur verschlüsselt und prüft immer das Zertifikat des Servers.

- **STARTTLS** ist am häufigsten, meist mit Port **587**.
- **TLS** verschlüsselt ab dem ersten Byte, meist mit Port **465**.

Wechselst du die Verschlüsselung, schlägt die Seite den üblichen Port vor. Weicht dein Anbieter ab, trägst du seinen Port ein.

## Anbieter {#anbieter}

- **Postfach beim Webhoster:** Der Server ist meist ein Name wie `smtp.` oder `mail.` plus deine Domain oder ein Name des Hosters. Benutzer ist oft die ganze E-Mail-Adresse.
- **Große Freemail-Anbieter** verlangen oft ein **App-Passwort** statt des normalen Passworts, besonders wenn dort eine Anmeldung in zwei Schritten eingeschaltet ist. Du legst es in den Sicherheitseinstellungen des Kontos an.
- Die **Absenderadresse** sollte zum Postfach gehören. Viele Server lehnen fremde Absender ab.
- Ein eigener Mailserver im Vereinsnetz, der keine Anmeldung verlangt, geht auch: Lass Benutzer und Passwort leer.

Das Passwortfeld bleibt nach dem Speichern leer. „Passwort gesetzt“ zeigt, dass eins gespeichert ist. Lässt du das Feld leer, bleibt es unverändert.

## Test-Mail {#test}

Unter „Test-Mail senden“ gibst du eine Adresse ein, an die VereinOS eine kurze, neutrale Nachricht schickt. Kommt sie an, funktioniert das Postfach. Schau auch im Spam-Ordner nach. Du kannst bis zu fünf Test-Mails pro Stunde senden.

Die Test-Mail nutzt die **gespeicherten** Angaben. Hast du etwas geändert, speichere zuerst. Vor dem ersten Speichern gibt es die Test-Mail noch nicht.

## Wenn es nicht klappt {#fehler}

- **Server nicht erreichbar:** Server oder Port stimmen nicht, oder eine Firewall sperrt den Port.
- **Keine Antwort:** Der Server antwortet nicht rechtzeitig. Prüfe Port und Verschlüsselung.
- **Server nicht sicher geprüft:** Der Servername passt nicht zum Zertifikat des Servers. Nimm genau den Namen, den der Anbieter nennt.
- **Verschlüsselung nicht unterstützt:** Der Server kann kein STARTTLS. Wähle TLS mit Port 465 oder frag den Anbieter.
- **Anmeldung abgelehnt:** Benutzer oder Passwort falsch. Bei Freemail-Anbietern oft: App-Passwort nötig.
- **Passwort nicht lesbar:** Das gespeicherte Passwort lässt sich nicht mehr lesen, etwa nach einer Neuinstallation von VereinOS ohne die alten Schlüssel. Gib es neu ein und speichere.
- **Absender abgelehnt:** Die Absenderadresse gehört nicht zu diesem Postfach.
- **Empfänger abgelehnt:** Die Testadresse ist falsch oder der Server nimmt sie nicht an.
- **Senden hat nicht geklappt:** Ein anderer Fehler. Versuche es später noch einmal. Klappt es weiter nicht, frag deinen Anbieter.
