# Verarbeitungsverzeichnis: Postfach mit Zustellnachweis (Kern)

**Zweck:** Rechtlich wichtige Dokumente des Vereins (Einladung zur Mitgliederversammlung, Beitragsbescheid, Kündigungsbestätigung) an Mitglieder zustellen und nachweisen, was wann wem zugestellt wurde. Siehe [Postfach](../postfach.md).

**Betroffene:** Mitglieder des Vereins, mit und ohne Konto.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Dokument (Tabelle `inbox_documents` und Datei `<data_dir>/inbox/<sha256>.pdf`): zufällige ID, SHA-256, Größe, Absender (Modul-ID), Art, Titel je Sprache, Dateiname, Tage bis zur Druckliste, Zeitpunkt, Frist, Prüfwert; der **Inhalt des PDFs** | zustellen, Inhalt nachweisen | bis **31.12. des Zustelljahres + 3 Jahre** (Standard) bzw. + bis zu 10 Jahre, wenn das Modul es für steuerlich oder handelsrechtlich aufzubewahrende Dokumente wählt; dann tägliche Bereinigung |
| Zustellung (Tabelle `inbox_deliveries`): zufällige ID, Dokument, Mitglieds-ID, Weg (`digital`/`print`) und Grund, Zeitpunkte zugestellt, Hinweis versandt, geöffnet, auf der Druckliste, per Post | nachweisen, wem auf welchem Weg zugestellt wurde; Druckliste | wie das Dokument, **auch nach Löschung des Mitglieds** |
| Ereignisse (Tabelle `inbox_events`): Art, Zeitpunkt, Dokument, Zustellung, Mitglieds-ID, kurze Details (Weg, Grund, wer eine Einwilligung erfasst hat), Prüfwerte | manipulationssicherer Nachweis | Ereignisse einer Zustellung wie das Dokument; Einwilligungs-Ereignisse 31.12. des Jahres + 10 Jahre (so lange kann eine Zustellung darauf beruhen); Bereinigungs-Ereignisse (nur Zahlen) bleiben |
| Einwilligung (Tabelle `inbox_consents`): Mitglieds-ID, seit wann, erfasst durch `self` oder `admin` | Weg der Zustellung festlegen | bis zum Widerruf, **spätestens mit dem Mitglied** |
| Stand des Assistenten (Tabelle `inbox_prompts`): Konto, `later`/`dismissed`, Zeitpunkt | Erinnerung auf dem Schreibtisch oder keine | bis das Konto ihn ändert, mit dem Konto |
| Idempotenz (Tabelle `inbox_keys`): Modul, Schlüssel, Dokument, Hash | doppelte Zustellung verhindern | wie das Dokument |
| Outbox (Tabelle `inbox_outbox`): Zustellung, Versuche, nächster Versuch | Hinweis auch nach Absturz genau einmal senden | bis der Hinweis versandt ist |

Die Druckliste und das Zustellprotokoll des Vorstands zeigen dazu Vor- und Nachnamen aus dem [Mitgliederverzeichnis](../mitglieder.md); das Postfach speichert keine Namen und **keine Anschriften**.

**Herkunft:** Module mit dem Recht `core.inbox.deliver`, die die Administration als OIDC-Client registriert hat, und der Vorstand mit `core.inbox.manage` in der Verwaltung (Quelle `core.board`, gleiche Fristen, keine neue Datenart). Weg und Zeitpunkte bestimmt der Kern. Die Einwilligung gibt das Mitglied im Portal oder der Vorstand vom Papierformular.

**Empfänger:**

- Das Mitglied selbst über sein Konto (nur eigene Dokumente; ein fremdes Dokument bekommt `404`, ohne Hinweis, dass es existiert).
- Der Vorstand mit `core.inbox.manage`: Druckliste mit Namen, Zustellprotokoll, PDF. Jeder Abruf eines PDFs durch den Vorstand steht im [Prüfprotokoll](pruefprotokoll.md) (`inbox.document_read`), ebenso Postversand und Einwilligung vom Papierformular.
- Der Hinweis geht als [Benachrichtigung](benachrichtigungen.md) an das Konto des Mitglieds (Titel des Dokuments als Text).
- **Module** erfahren nur die ID des eigenen Dokuments: weder Empfänger noch Wege, Zahlen oder Öffnungen.

**Nicht** gespeichert oder protokolliert: Anschriften (der Kern kennt keine); Pseudonyme (`sub`), mit denen Module Konten ansprechen – der Kern berechnet sie bei jedem Aufruf neu; Abrufe, die nicht vollständig waren. Logs enthalten nur Zahlen und Modul-IDs, bei einem beschädigten PDF die Dokument-ID oder den SHA-256 der Datei – nie Titel, Namen oder Mitglieds-IDs.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft: Zustellung der Vereinsdokumente) und lit. c bzw. f (Nachweis der Zustellung; gesetzliche Aufbewahrung bei steuerlich relevanten Dokumenten). Die Einwilligung in die digitale Zustellung ist **keine Einwilligung im Sinne der DSGVO**: Sie legt fest, auf welchem Weg zugestellt wird. Ohne sie kommt Post.

**Löschung:**

- **Bis Fristende bleibt alles stehen** (Art. 17 Abs. 3 lit. b und e DSGVO: rechtliche Verpflichtung, Verteidigung von Rechtsansprüchen). Auch die Löschung eines Mitglieds nach seiner Frist lässt Zustellungen und Ereignisse stehen; nur die Einwilligung geht mit (Hook an der Löschung, in derselben Transaktion). Eine Löschung auf Antrag vor Fristende gibt es nicht.
- Danach löscht die tägliche Bereinigung Dokument, Zustellungen, Ereignisse, Schlüssel und – wenn kein anderes Dokument denselben Inhalt hat – die Datei. `secure_delete` überschreibt gelöschte Inhalte in der Datenbank, ein Checkpoint leert das WAL. In der Kette bleibt ein Bereinigungseintrag mit Anzahl und Nummern der gelöschten Ereignisse.
- Datenbank-Trigger verhindern Änderungen an Dokumenten und Ereignissen und jedes Löschen vor der Frist.

**Auskunft (Art. 15):** Die [DSGVO-Auskunft](auskunft.md) enthält alle Zustellungen an das Mitglied mit ihren Schritten, die Einwilligung mit ihren Ereignissen, die Wahl im Assistenten und die PDFs (`core/inbox.json`, `core/inbox/files/`), auch für ein Mitglied ohne Konto. Das Lesen für die Auskunft setzt kein „geöffnet“ und schreibt kein Ereignis. Ausgetretene sehen ihr Postfach nicht mehr, weil ihr Konto gesperrt ist; die Administration fordert die Auskunft für sie auf der Mitgliedsseite an.

**Sicherung:** Das Verzeichnis `<data_dir>/inbox` gehört zur Sicherung wie `core.db`; ohne die Dateien meldet `vos-core inbox verify` `file_missing`. `vos-core backup create` nimmt genau die PDFs mit, die die Datenbank nennt (siehe [Verarbeitungsverzeichnis Backup](backup.md)).

**Beschädigte Dateien:** Passt eine gespeicherte PDF-Datei bei einer erneuten Zustellung desselben Inhalts nicht mehr zu ihrem Hash, verschiebt der Kern sie nach `<data_dir>/inbox/damaged/` (nur für den Dienstbenutzer lesbar) und legt die richtige Datei neu an. Diese Dateien können personenbezogene Inhalte enthalten. Die Bereinigung löscht sie nicht automatisch, damit die Spur erhalten bleibt; der Vorstand prüft sie und löscht sie nach der Klärung von Hand, spätestens zum Fristende des Dokuments (siehe [Was tun bei Bruch?](../postfach.md#was-tun-bei-bruch)).
