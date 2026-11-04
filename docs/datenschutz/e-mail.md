# Verarbeitungsverzeichnis: Vereinspostfach (Kern)

Einrichtung des E-Mail-Postfachs, über das der Kern sendet (siehe [E-Mail](../e-mail.md)).

- **Daten:** Host, Port und Verschlüsselung des SMTP-Servers; Benutzername und Passwort beim Server; Absenderadresse und Absendername. Personenbezug ist möglich, wenn Benutzername oder Absenderadresse eine Person nennen (z. B. `vorstand.mueller@…`).
- **Betroffene:** die Person, deren Postfach oder Name eingetragen ist (meist ein Vorstandsmitglied).
- **Zweck:** Versand von Hinweisen des Vereins über das eigene Postfach. Heute nur die Test-Mail.
- **Rechtsgrundlage:** Art. 6 Abs. 1 lit. f DSGVO (berechtigtes Interesse des Vereins, Mitglieder über sein Postfach zu erreichen); die eingetragene Person handelt meist für den Verein.
- **Frist:** bis die Einrichtung gelöscht wird (`DELETE /api/v1/mail`, „Einrichtung entfernen“) oder die Installation endet. Löschen entfernt die Zeile samt Passwort sofort und vollständig.
- **Passwort:** nur verschlüsselt gespeichert (AES-GCM, Schlüssel aus `core.key`), nie in Antworten, Logs, Fehlermeldungen oder dem Prüfprotokoll.
- **Test-Empfängeradresse:** wird nur für die eine Sitzung mit dem Server verwendet, weder gespeichert noch geloggt noch protokolliert.
- **Empfänger der Daten:** der eingetragene SMTP-Server (Benutzername, Passwort, Absender, Test-Empfänger). Die Verbindung ist immer verschlüsselt, das Zertifikat wird geprüft.
- **Wer was geändert hat,** steht im [Prüfprotokoll](pruefprotokoll.md) (`mail.update` nur mit Feldnamen, `mail.delete`, `mail.test` nur mit Ergebnis-Code) und folgt dessen Zweck und Frist.
- **Zugriff:** nur Konten mit `core.club.write`, Änderungen und Test-Mail nur mit frisch bestätigter Sitzung. Module erhalten diese Daten nicht.
- **Auskunft (Art. 15):** Der Kern führt kein Versandprotokoll je Person. Die [DSGVO-Auskunft](auskunft.md) enthält deshalb keine Datei dazu und sagt das ausdrücklich; Änderungen an der Einrichtung stehen in ihrem Prüfprotokoll-Teil.
- **Rate-Limit:** zählt Test-Mails je Konto-ID nur im Speicher, bis der Zähler wieder voll ist (höchstens eine Stunde).
