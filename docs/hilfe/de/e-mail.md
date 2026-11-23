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

## Wie schnell VereinOS sendet {#drosselung}

Unter **Erweitert** stellst du ein, wie viele E-Mails VereinOS höchstens pro Minute (1 bis 60, Standard 20) und pro Stunde (0 heißt: keine Grenze) über dein Postfach schickt. Das gilt für Rundmails und für E-Mails von Modulen zusammen. Viele Anbieter begrenzen, wie viel ein Postfach verschicken darf: bei Webhostern oft 100 bis 500 E-Mails pro Stunde, bei Freemail-Anbietern oft nur einige hundert pro Tag. Schau in den Bedingungen deines Anbieters nach und stell die Stundengrenze etwas darunter ein. Dann dauert eine große Rundmail länger, aber dein Postfach wird nicht gesperrt. Die **Vorlage** über den Zahlenfeldern füllt beide Werte für eine Art von Anbieter (pro Minute/pro Stunde, 0 heißt keine Grenze): Eigener Mailserver (Relay) 60/0, Microsoft 365/Exchange Online 30/0, Webhoster-Postfach 10/250, Freemail (GMX, web.de, Gmail, Outlook.com) 5/20, also etwa 480 pro Tag. Gespeichert wird wie sonst mit **Speichern**. Die Werte sind Stand 2026; Anbieter ändern ihre Grenzen, prüf sie deshalb beim eigenen Anbieter. Passen die Zahlen zu keiner Vorlage, zeigt das Feld **Eigene Werte**.

Ist der Server kurz gestört oder bremst er (etwa „zu viele Verbindungen“), versucht VereinOS die E-Mail später noch einmal: nach 1, 5, 15 und 60 Minuten. Klappt es auch beim fünften Versuch nicht, gilt die E-Mail als nicht zugestellt. Ist der ganze Server gestört, pausiert VereinOS jedes Mal höchstens 5 Minuten lang den gesamten Versand. Ist nur ein Postfach voll oder bremst nur ein Empfänger, wartet nur diese E-Mail, die anderen gehen weiter raus. Lehnt der Server eine Adresse endgültig ab, gibt es keinen neuen Versuch.

## Test-Mail {#test}

Unter „Test-Mail senden“ gibst du eine Adresse ein, an die VereinOS eine kurze, neutrale Nachricht schickt. Kommt sie an, funktioniert das Postfach. Schau auch im Spam-Ordner nach. Du kannst bis zu fünf Test-Mails pro Stunde senden.

Die Test-Mail nutzt die **gespeicherten** Angaben. Hast du etwas geändert, speichere zuerst. Vor dem ersten Speichern gibt es die Test-Mail noch nicht.

## Einladungen per E-Mail {#einladungen}

Ist das Postfach eingerichtet und beim Mitglied eine E-Mail-Adresse hinterlegt, fragt der Dialog **Einladen** (Mitglied bearbeiten → Zugang zur Verwaltung) mit dem Schalter **Link per E-Mail senden**, ob VereinOS den Einladungslink gleich an diese Adresse schickt. Der Schalter ist an. Die E-Mail geht im Hintergrund raus: Der Dialog zeigt zuerst **Wird im Hintergrund gesendet** und danach, ob sie gegangen ist; hakt der Mailserver kurz, versucht VereinOS es erneut (wie bei Rundmails) und nennt die Uhrzeit des nächsten Versuchs. Ist die Uhrzeit schon vorbei oder unbekannt, heißt es „in Kürze“. Nach zwei Minuten hört der Dialog auf nachzufragen, der Versand läuft weiter und das Ergebnis steht im Prüfprotokoll; Link und QR-Code gelten trotzdem. Du kannst den Dialog jederzeit schließen. Link und QR-Code zeigt er immer. Ging keine E-Mail, gilt die Einladung trotzdem: Gib den Link selbst weiter. Widerrufst du die Einladung oder legst einen neuen Link an, bevor die E-Mail raus ist, geht sie nicht mehr raus. Wird VereinOS in der Zeit neu gestartet, geht sie ebenfalls nicht raus, denn der Link liegt aus Sicherheitsgründen nur im Arbeitsspeicher; leg dann einen neuen Link an.

VereinOS schickt Einladungen nur an die Adresse, die beim Mitglied steht, nie an eine andere. Die E-Mail nennt den Verein, den Link und bis wann er gilt, aber nicht, wer eingeladen hat. Einladungen zählen bei **Wie schnell VereinOS sendet** mit. Pro Stunde gehen höchstens 30 Einladungen je Konto und 100 insgesamt per E-Mail; ist die Grenze erreicht, sagt der Dialog, in wie vielen Minuten es wieder geht. Fehlt die Adresse, gibt es zwei Gründe: Beim Mitglied ist keine eingetragen (trag sie am Mitglied ein), oder das Feld E-Mail ist für den Verein ausgeschaltet (die Verwaltung schaltet es unter den Angaben zu Mitgliedern ein). **Kündige die Einladung vorher an,** etwa im Training, in der Gruppe oder per Telefon. Eine unerwartete E-Mail mit einem Link wirkt sonst schnell wie Phishing, und manche löschen sie ungelesen.

## Rundmail {#rundmail}

Wie du den Mitgliedern einer Abteilung oder Gruppe schreibst, steht unter [Rundmail](/hilfe/rundmail), auch die Pflichtmitteilung an alle Mitglieder. Module wie die Beitragsverwaltung können einzelnen Mitgliedern über euer Postfach schreiben, etwa um eine Lastschrift anzukündigen. Dafür braucht das Modul die Berechtigung **E-Mails senden**, die du bei der Installation siehst. Das Modul sieht die Adressen nie; VereinOS setzt sie erst beim Versand ein und schreibt unter jede E-Mail, von welchem Modul sie kommt. Solche E-Mails sind Einzelmitteilungen und gehen auch an Mitglieder, die Rundmails abbestellt haben. Entfernst du ein Modul, das E-Mails senden darf, gehen seine noch wartenden E-Mails nicht mehr raus; der Dialog zum Entfernen weist darauf hin.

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
