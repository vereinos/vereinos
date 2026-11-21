# Verarbeitungsverzeichnis: Rundmail (Kern)

**Zweck:** Mitteilungen des Vereins an die Mitglieder einer Abteilung (samt Unterabteilungen) oder einer Gruppe über das Vereinspostfach, je Mitglied eine eigene E-Mail (siehe [Rundmail](../e-mail.md#rundmail)), Pflichtmitteilungen nach der Satzung an alle aktiven Mitglieder (siehe [Pflichtmitteilung](../e-mail.md#pflichtmitteilung)) und der Widerspruch eines Mitglieds gegen Rundmails (Art. 21 DSGVO). Eintrag `mail_broadcast` im Verarbeitungsverzeichnis des Kerns.

**Betroffene:** Mitglieder der gewählten Abteilung oder Gruppe, bei einer Pflichtmitteilung alle aktiven Mitglieder; die sendende Person (Kennung ihres Kontos am Lauf).

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Lauf (Tabelle `mail_broadcasts`, Migrationen `0047_mail_broadcast.sql` und `0049_mail_delivery.sql`): Kennung, Konto der sendenden Person, Ziel (Abteilung, Gruppe oder ganzer Verein), ob Pflichtmitteilung, Sprache, Status, Zähler (Empfänger, gesendet, fehlgeschlagen, ausgelassen wegen Widerspruch oder fehlender Adresse), Anlage- und Endzeitpunkt | Versand steuern, nachweisen, wie viele Mails rausgingen | 1 Jahr, dann löscht der tägliche Aufräumlauf |
| Betreff und Text am Lauf | Versand | nur bis zum Ende des Laufs (fertig, abgebrochen oder wegen Fehlern beendet); ein `CHECK` in der Tabelle erzwingt das Leeren |
| Warteschlange (`mail_broadcast_recipients`): Kennung des Laufs und des Mitglieds, nach einem vorübergehenden Fehler Zahl der Versuche und frühester neuer Versuch, keine Adresse | wer noch eine Mail bekommt | bis die Mail endgültig versucht ist (nach vorübergehenden Fehlern höchstens 5 Versuche in etwa 81 Minuten); beim Ende ist sie leer; mit dem Mitglied gelöscht |
| Widerspruch (`mail_objections`): Mitglied, Zeitpunkt, Weg (`link` über den Abmeldelink, `admin` durch den Vorstand, `self` durch das Mitglied unter Meine Daten) | keine Rundmails mehr an das Mitglied | solange das Mitglied gespeichert ist; mit ihm gelöscht |
| Einträge im [Prüfprotokoll](pruefprotokoll.md) `mail.broadcast`, `mail.broadcast_done`, `mail.broadcast_cancel`, `mail.objection`, `mail.objection_withdrawn`: Kennungen, Ziel, Zahlen, Pflichtmitteilung ja/nein, Weg | Nachweis, wer wann an wen geschrieben hat | Frist des Prüfprotokolls |

**Adressen:** Der Kern speichert für die Rundmail keine Adresse. Er liest sie unmittelbar vor jeder Mail aus dem Mitgliedsfeld E-Mail und gibt sie mit Betreff und Text an das Vereinspostfach weiter. Logs nennen nur Fehlercodes, nie Adresse, Betreff, Text oder Token; der Pfad mit dem Token des Abmeldelinks wird nicht geloggt.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. f DSGVO (berechtigtes Interesse an der Organisation des Vereins), soweit die Mitteilung nicht schon zur Mitgliedschaft nach Satzung gehört (lit. b). Der Widerspruch gilt für jede Rundmail außer **Pflichtmitteilungen nach der Satzung** (etwa die Einladung zur Mitgliederversammlung): Sie stützen sich auf Art. 6 Abs. 1 lit. b (Mitgliedschaft), deshalb gilt Art. 21 für sie nicht und sie gehen auch an Mitglieder mit Widerspruch, ohne Abmeldelink; ihr Fuß sagt das. Missbrauch verhindern das Recht `core.mail.broadcast` vereinsweit (eine Abteilungsleitung kann keine Pflichtmitteilung senden), die frische Bestätigung und das Prüfprotokoll mit `mandatory`. Den Widerspruch speichert der Verein nach Art. 6 Abs. 1 lit. c (Art. 21 Abs. 3), damit er beachtet wird.

**Widerspruch:** Jede Rundmail endet mit einem persönlichen Link. Das Token darin (`base64url(Mitglieds-ID ‖ HMAC-SHA256)`, Schlüssel aus `core.key` abgeleitet) läuft nicht ab, damit alte Mails gültig bleiben; es kann nur einen Widerspruch setzen, nie zurücknehmen und nie etwas lesen. Die Seite fragt nach, bevor sie etwas ändert; Mailprogramme können über `List-Unsubscribe` mit einem Klick abbestellen (RFC 8058). Antworten verraten nie, ob ein Token gültig ist oder das Mitglied existiert. Unter *Konto → Meine Daten* setzt und nimmt das Mitglied den Widerspruch selbst zurück; zurücknehmen kann ihn **nur das Mitglied selbst**. Am Mitglied sieht, wer es lesen darf (im eigenen Geltungsbereich), nur lesend „Hat Rundmails widersprochen seit …“.

**Geltungsbereich und kleine Ziele:** Wer `core.mail.broadcast` nur für eine Abteilung hat, schreibt nur an Abteilungen im Bereich und sieht nur Zahlen, nie Namen oder Adressen. In sehr kleinen Abteilungen kann eine Zahl (etwa „1 ohne Adresse“ oder „1 abbestellt“) Rückschlüsse auf einzelne Personen erlauben. Das ist hingenommen: Die Zahl ist nötig, damit die sendende Person weiß, wen sie anders erreichen muss.

**Besondere Kategorien (Art. 9 DSGVO):** Der Name einer Abteilung oder Gruppe kann darauf hindeuten (z. B. „Rehasport“). Er steht im Fuß der Mail an das Mitglied selbst; das Prüfprotokoll nennt nur Kennungen.

**Auskunft:** Die [Auskunft](auskunft.md) eines Mitglieds enthält einen Widerspruch in `core/mail_objection.json`. Ein Versandprotokoll je Person gibt es nicht.

**Empfänger:** der Anbieter des Vereinspostfachs (eingetragener SMTP-Server) als Auftragsverarbeiter: je Mail Adresse, Betreff und Text. Module sehen nichts davon.

**Sicherungen:** Backups enthalten die Daten bis zu 14 Tage länger.
