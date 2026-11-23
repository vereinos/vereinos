# Verarbeitungsverzeichnis: E-Mails von Modulen (Kern)

**Zweck:** Ein Modul mit dem Recht `core.mail.send` schickt einem einzelnen Mitglied über das Vereinspostfach eine Mitteilung zu einem Vertrags- oder Mitgliedschaftsverhältnis, etwa die Vorabankündigung einer Lastschrift oder eine Zahlungserinnerung des Beitragsmoduls (siehe [E-Mails von Modulen](../e-mail.md#module), [sdk/mail.md](../../sdk/mail.md)). Eintrag `mail_module` im Verarbeitungsverzeichnis des Kerns; den fachlichen Zweck nennen die `/vos/records` des Moduls.

**Betroffene:** Mitglieder, denen ein Modul schreibt.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Nachricht (Tabelle `mail_module_messages`, Migration `0049_mail_delivery.sql`): Kennung, Modul, Art der Mail (`kind`, Migration `0052_mail_module_kind.sql`; eine im Manifest angemeldete Art oder leer), Mitglied, Schlüssel des Moduls (ohne Personenbezug), Sprache, Status (`queued`, `sent`, `failed`, `no_address`), Fehlercode, Zahl der Versuche, frühester neuer Versuch, Anlage- und Endzeitpunkt | Versand steuern, doppelte Aufträge erkennen, dem Modul den Status sagen | 90 Tage ab Anlage, dann löscht der tägliche Aufräumlauf; mit dem Mitglied sofort |
| Betreff und Text | Versand | nur solange die Nachricht wartet; ein `CHECK` erzwingt das Leeren, sobald sie gesendet ist oder endgültig scheitert |
| Einträge im [Prüfprotokoll](pruefprotokoll.md) `mail.module_send`: Modul, Mitglied, Ergebnis, Fehlercode | Nachweis, welches Modul wann wem geschrieben hat | Frist des Prüfprotokolls |

**Keine Adresse an Module:** Das Modul nennt das Mitglied nur über sein Pseudonym (je Modul verschieden, `oidc.MemberPseudonym`) und sieht die Adresse nie. Der Kern liest sie erst unmittelbar vor dem Versand aus dem Mitgliedsfeld E-Mail und speichert sie nicht. Fremde Pseudonyme passen nie; der Kern ist kein Relay für beliebige Adressen. Der Status `no_address` verrät dem Modul nur, ob eine Adresse da ist; das ist hingenommen, weil das Modul ihn für die Briefalternative braucht. Logs nennen nur Modul, Grund und Fehlercode, nie Adresse, Betreff, Text, Pseudonym oder Schlüssel.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft oder Vertrag, etwa Beitragseinzug) und lit. c (Pflicht zur Vorabankündigung einer SEPA-Lastschrift). Die Einwilligung des Vereins zum Recht gibt er bei der Installation des Moduls. **Annahme:** Rundmail-Widersprüche (Art. 21) filtern Modulmails nicht, weil es Einzelmitteilungen zu einem bestehenden Verhältnis sind und keine Rundmails; Modulmails haben deshalb auch keinen Abmeldelink. **Mailarten** (K5-ii-e): Ein Modul meldet unter `provides.mail` im Manifest an, welche Arten von Mails es schickt; der Kern lehnt eine nicht angemeldete Art ab. So sieht der Verein in Auskunft und Verzeichnis, wofür ein Modul schreibt (Art. 5 Abs. 1 lit. b, Art. 30). Art und Name sind keine personenbezogenen Daten. Weil das Manifest und `mail-message.v1` schon ausgeliefert sind, bleibt die Art freiwillig; Mails ohne Art erscheinen als „Mitteilung des Moduls ohne angemeldete Art“. Abbestellung oder Filter je Art kommen später (K5-ii-f).

**Grenzen:** Betreff höchstens 200 Zeichen, Text höchstens 20 000 Zeichen, nur Text; je Modul höchstens 2 000 wartende und 5 000 Nachrichten pro Tag.

**Auskunft:** Die [Auskunft](auskunft.md) eines Mitglieds enthält `core/module_mails.json` mit Modul, Art und Namen der Art (de/en aus dem Manifest, sonst der Schlüssel der Art), Zeitpunkt und Status jeder Nachricht, ohne Betreff, Text oder Schlüssel.

**Verzeichnis:** Der Eintrag `mail_module` nennt je installiertem Modul mit `core.mail.send` die Namen seiner angemeldeten Arten, bei einem Modul ohne Arten „keine angemeldete Art (allgemeine Mitteilungen)“.

**Empfänger:** der Anbieter des Vereinspostfachs (eingetragener SMTP-Server) als Auftragsverarbeiter: je Mail Adresse, Betreff und Text. Das Modul erfährt nur Status und Fehlercode.

**Sicherungen:** Backups enthalten die Daten bis zu 14 Tage länger.
