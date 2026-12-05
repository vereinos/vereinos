# Verarbeitungsverzeichnis: Benachrichtigungen (Kern)

**Zweck:** Hinweis an ein Konto, dass etwas ansteht (eine fällige Kontrolle, eine neue Einladung), in der Glocke, auf dem Schreibtisch und in der Liste der Oberfläche. Siehe [Benachrichtigungen](../benachrichtigungen.md).

**Betroffene:** Personen mit einem Konto in VereinOS.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Benachrichtigung (Tabelle `notifications`): zufällige ID, Konto-Kennung, Quelle (`core.<name>` oder Modul-ID), Art, Wichtigkeit, Titel und Text je Sprache, Link, Zeitpunkte von Eingang und Lesen | Hinweis an das Konto; „gelesen“, damit die Glocke nur Neues zählt | **90 Tage ab Eingang**, gelesen oder nicht (tägliche Bereinigung); je Konto höchstens 500, darüber fallen die ältesten weg; sofort mit dem Konto (Löschweitergabe) |
| Stummschaltung (Tabelle `notification_mutes`): Konto-Kennung, Quelle, Art oder `*` für die ganze Quelle | nur bekommen, was das Konto will | bis das Konto sie aufhebt oder gelöscht wird; Stummschaltungen eines entfernten Moduls bleiben bis dahin stehen, wirken aber nicht |
| Idempotenz-Schlüssel (Tabelle `notification_keys`): Quelle, SHA-256 über Schlüssel und Empfänger (Konto, Mitglied, `subject` oder Rolle), Zeitpunkt | dieselbe Benachrichtigung nicht doppelt anlegen, wenn ein Absender wiederholt | 7 Tage (tägliche Bereinigung). Der Schlüssel selbst enthält keine Personendaten: Modulen ist das in [sdk/notifications.md](../../sdk/notifications.md) untersagt, der Kern verwendet Kennungen wie `invite-expiring-<id>`. Der Hash bezieht den Empfänger ein, damit ein Schlüssel je Empfänger gilt; er ist ein Pseudonym, das sich ohne Schlüssel und Empfänger-Kennung nicht zuordnen lässt, und erscheint nicht in der Auskunft. |

Titel und Text sind personenbezogen, sobald sie einem Konto zugeordnet sind, und können Angaben über das Vereinsleben der Person enthalten („Dein Beitrag ist fällig“). Absender sollen nur schreiben, was für den Hinweis nötig ist.

**Herkunft:** Der Kern selbst und Module, die die Administration als OIDC-Client registriert hat und deren Manifest `core.notifications.send` enthält. Ein Modul sendet nur unter seiner eigenen ID, nur angemeldete Arten, nur an Konten, die es sehen darf, und nur Links auf sich selbst oder den Kern.

**Empfänger:** nur das Konto selbst. Module erhalten auf einen Aufruf immer dieselbe Antwort `202 {}`: keine Konto- oder Mitglieds-IDs, keine Zahl der Empfänger, nicht, wer stummgeschaltet hat. Die Pseudonyme (`sub`), mit denen Module Konten adressieren, berechnet der Kern bei jedem Aufruf neu und speichert sie nicht. Über die obere Leiste kann ein Modul im Browser des Kontos die Zahl der ungelesenen Benachrichtigungen lesen (wie die anderen Zähler, siehe [obere Leiste](../../sdk/topbar.md#datenschutz-und-sicherheit)), nicht ihren Inhalt.

**Nicht** gespeichert oder protokolliert: Zustellversuche an Konten, die nichts bekommen (Mitglied ohne Konto, gesperrt, stummgeschaltet, ohne Rechte für das Modul); Pseudonyme; das Secret des Moduls im Klartext (nur sein SHA-256, siehe [Anmeldung an Modulen](anmeldung.md)). Logs nennen nur Quelle, Art, Grund und Anzahl, nie Titel, Text, Link, `subject` oder Konto-ID; Fehlversuche am Modul-Endpunkt nur mit der `client_id`. Senden und Lesen kommen nicht ins Prüfprotokoll: Es sind persönliche Daten des Kontos, keine Aktion der Administration. Alle Benachrichtigungen und Stummschaltungen des Kontos stehen in der [DSGVO-Auskunft](auskunft.md) (`core/notifications.json`); die Idempotenz-Schlüssel nicht: Sie liegen nur als Hash aus Schlüssel und Empfänger vor, höchstens 7 Tage, und lassen sich ohne Schlüssel und Empfänger-Kennung keinem Konto zuordnen. Die Person sieht sie außerdem jederzeit selbst in der Liste.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft: Information über Vereinsangelegenheiten) bzw. lit. f (berechtigtes Interesse des Vereins an einer funktionierenden Verwaltung). Die Person kann jede Quelle und Art abschalten.

**Löschung:** automatisch nach den Fristen oben; mit dem Konto sofort und vollständig (Fremdschlüssel mit `ON DELETE CASCADE`). `secure_delete` der Datenbank überschreibt gelöschte Inhalte.
