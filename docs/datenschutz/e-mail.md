# Verarbeitungsverzeichnis: Vereinspostfach (Kern)

Einrichtung des E-Mail-Postfachs, über das der Kern sendet (siehe [E-Mail](../e-mail.md)).

- **Daten:** Host, Port und Verschlüsselung des SMTP-Servers; Benutzername und Passwort beim Server; Absenderadresse und Absendername. Personenbezug ist möglich, wenn Benutzername oder Absenderadresse eine Person nennen (z. B. `vorstand.mueller@…`).
- **Betroffene:** die Person, deren Postfach oder Name eingetragen ist (meist ein Vorstandsmitglied); eingeladene Mitglieder, deren Adresse für die Einladungs-Mail gelesen wird.
- **Zweck:** Versand von Nachrichten des Vereins über das eigene Postfach: Einladungslinks an die beim Mitglied hinterlegte Adresse ([Einladungen](../e-mail.md#einladungen)) und die Test-Mail.
- **Einladungs-Mail:** Der Kern liest die Adresse aus dem Mitgliedsfeld E-Mail (gespeichert mit dem Zweck „Einladungen und Mitteilungen“) und gibt sie mit Vereinsname, Einladungslink und Ablaufdatum an den SMTP-Server. Nur an diese Adresse, nie an eine frei eingegebene. Die Mail geht im Hintergrund raus (K5-ii-c): Bis dahin liegen Link und Mitglieds-ID nur im Arbeitsspeicher, nie in der Datenbank oder im Log; nach dem Ende ist der Link weg, und nur das Ergebnis bleibt 24 Stunden im Speicher. Gespeichert wird nichts außer dem Eintrag `invite.mail` im Prüfprotokoll (Endergebnis, keine Adresse, kein Betreff, kein Link). Nach einem Absturz fehlt dieser Eintrag.
- **Rechtsgrundlage:** Art. 6 Abs. 1 lit. f DSGVO (berechtigtes Interesse des Vereins, Mitglieder über sein Postfach zu erreichen); die eingetragene Person handelt meist für den Verein. Einladungen: Art. 6 Abs. 1 lit. b und f DSGVO (Zugang des Mitglieds zu seinem Verein).
- **Frist:** bis die Einrichtung gelöscht wird (`DELETE /api/v1/mail`, „Einrichtung entfernen“) oder die Installation endet. Löschen entfernt die Zeile samt Passwort sofort und vollständig.
- **Passwort:** nur verschlüsselt gespeichert (AES-GCM, Schlüssel aus `core.key`), nie in Antworten, Logs, Fehlermeldungen oder dem Prüfprotokoll.
- **Test-Empfängeradresse:** wird nur für die eine Sitzung mit dem Server verwendet, weder gespeichert noch geloggt noch protokolliert.
- **Empfänger der Daten:** der Anbieter des Vereinspostfachs, also der eingetragene SMTP-Server (Benutzername, Passwort, Absender, Test-Empfänger, bei Einladungen Adresse des Mitglieds und Nachricht). Die Verbindung ist immer verschlüsselt, das Zertifikat wird geprüft.
- **Wer was geändert hat,** steht im [Prüfprotokoll](pruefprotokoll.md) (`mail.update` nur mit Feldnamen, `mail.delete`, `mail.test` und `invite.mail` nur mit Ergebnis-Code) und folgt dessen Zweck und Frist.
- **Zugriff:** nur Konten mit `core.club.write`, Änderungen und Test-Mail nur mit frisch bestätigter Sitzung. Module erhalten diese Daten nicht.
- **Auskunft (Art. 15):** Der Kern führt kein Versandprotokoll mit Inhalten oder Adressen; `invite.mail` vermerkt nur, dass einem Mitglied eine Einladung zugestellt werden sollte, und mit welchem Ergebnis. Die [DSGVO-Auskunft](auskunft.md) enthält deshalb keine Datei dazu und sagt das ausdrücklich; Änderungen an der Einrichtung stehen in ihrem Prüfprotokoll-Teil.
- **Rate-Limit:** zählt Test-Mails und Einladungs-Mails je Konto-ID nur im Speicher, bis der Zähler wieder voll ist (höchstens eine Stunde).
