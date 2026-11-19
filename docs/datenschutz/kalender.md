# Verarbeitungsverzeichnis: Kalender (Kern)

**Zweck:** Termine aus den Modulen und Termine, die der Verein selbst einträgt (Vereinstermine), an einer Stelle zeigen: auf der Seite Kalender, auf dem Schreibtisch und, wenn das Konto es will, in seiner Kalender-App. Siehe [Kalender](../kalender.md).

**Betroffene:** Personen mit einem Konto in VereinOS.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Termin (Tabelle `calendar_events`): zufällige ID, Modul-ID bzw. `core` für Vereinstermine, Schlüssel des Moduls bzw. zufälliger Schlüssel des Kerns, Titel und Text je Sprache, Ort, Link, Beginn und Ende bzw. Tage, Zielgruppe (`account` mit Konto-Kennung, `role` mit Rollen-ID oder `all`), Zeitpunkt der letzten Änderung | Termine zeigen | **90 Tage nach Ende** (tägliche Bereinigung); Termine mit Zielgruppe `account` **sofort mit dem Konto** (Löschweitergabe); alle Termine eines Moduls, dessen OIDC-Client entfernt wurde, bei der nächsten Bereinigung; vorher, wenn das Modul den Termin absagt |
| Abo-Link (Tabelle `calendar_feeds`): Konto-Kennung, SHA-256 des Tokens, Zeitpunkt der Erzeugung | Kalender-App des Kontos mit seinen Terminen versorgen | bis das Konto ihn widerruft oder neu erzeugt, oder mit dem Konto |

Termine mit Zielgruppe `account` sind personenbezogen (sie sagen etwas über eine bestimmte Person: „Dein Gespräch mit dem Vorstand“). Termine für eine Rolle oder alle sagen etwas über das Vereinsleben und werden personenbezogen, sobald sie einem Konto gezeigt werden. Module sollen nur schreiben, was für den Termin nötig ist; Schlüssel dürfen keine Personendaten enthalten ([sdk/calendar.md](../../sdk/calendar.md)).

**Herkunft:** Module, die die Administration als OIDC-Client registriert hat und deren Manifest `core.calendar.write` enthält. Ein Modul schreibt und löscht nur Termine unter seiner eigenen ID. Vereinstermine: **Verwaltung des Vereins** – Personen mit dem Recht `core.calendar.manage` („Termine pflegen“) tragen sie direkt im Kalender ein; eine Person als Zielgruppe wählen geht nur zusätzlich mit `core.accounts.read`. Der Schlüssel eines Vereinstermins ist zufällig und enthält keine Personendaten. Module können Vereinstermine weder lesen noch ändern (`core` ist keine gültige Modul-ID).

**Empfänger:**

- Das Konto selbst, wenn es den Termin sehen darf (Prüfung bei jedem Lesen: Konto aktiv, darf das Modul sehen, gehört zur Zielgruppe).
- **Wer den Abo-Link kennt.** Der Link ist ein Geheimnis wie ein Passwort: Die Kalender-App des Kontos ruft ihn ab, oft auch ihr Cloud-Dienst (z. B. Google oder Apple synchronisieren abonnierte Kalender über eigene Server), und jeder, an den der Link weitergegeben wird, sieht dieselben Termine – ohne Anmeldung. Deshalb ist der Link widerrufbar („Abo beenden“, „Neu erzeugen“), und die Oberfläche sagt: „Wer den Link hat, sieht sie auch. Gib ihn nicht weiter.“ Der Abruf zeigt keine Namen, E-Mail-Adressen, Konto- oder Mitglieds-IDs; die `UID` ist die zufällige Termin-ID.
- **KI-Anwendungen, die das Konto selbst verbindet** (Werkzeug `my_events` des [MCP-Gateways](mcp.md)): dieselben Termine, die das Konto im Kalender sieht, für höchstens 31 Tage auf einmal und höchstens 100 Termine, mit Modul, Titel, Ort und Zeit; **ohne** Text, Link, Termin-ID und Zielgruppe. Die Anwendung und ihr Anbieter sind Dritte in eigener Verantwortung, möglicherweise in einem Drittland; die Person veranlasst den Abruf wie beim Abo-Link und kann die Verbindung jederzeit trennen.
- **Personen mit `core.calendar.manage`** lesen Vereinstermine samt Zielgruppe (bei `account` die Konto-Kennung), um sie zu ändern oder zu löschen. Termine von Modulen lesen sie darüber nicht.
- Module erfahren nichts über Empfänger: Die Antwort ist immer `200 {}` bzw. `204`, gleich ob eine Rolle oder ein Pseudonym jemanden trifft. Sie lesen keine Termine anderer Module und keine über den Kern.

**Nicht** gespeichert oder protokolliert: das Token im Klartext (nur SHA-256; es erscheint einmal in der Antwort von `POST`, nie in Logs, Fehlertexten oder im Prüfprotokoll); wann und von wo ein Abo abgerufen wird (kein „zuletzt abgerufen“); Pseudonyme (`sub`), mit denen Module Konten ansprechen – der Kern berechnet sie bei jedem Aufruf neu. Die Zähler der Abruf-Begrenzung (je Hash eines gültigen Tokens und je Client-Adresse) leben nur im Speicher und nur, bis sie wieder voll sind. Logs nennen Modul, Grund und Anzahl, nie Token, Titel, Text, `subject` oder Konto-ID. Abo-Aktionen kommen nicht ins Prüfprotokoll: persönliche Einstellung des Kontos, keine Aktion der Administration. Jede Änderung eines Vereinstermins dagegen schon (`calendar.event.create|update|delete`, [Prüfprotokoll](pruefprotokoll.md)): wer, welche Termin-ID und welche Art von Zielgruppe, ohne Titel, Text, Ort und Konto-ID. Die [DSGVO-Auskunft](auskunft.md) enthält die Termine für das Konto allein und ob ein Abo-Link besteht (`core/calendar.json`, ohne Prüfwert des Tokens); Termine für Rollen oder alle sind keine Daten über die Person und fehlen dort. Die Person sieht ihre Termine außerdem jederzeit selbst im Kalender.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft: Information über Vereinstermine) bzw. lit. f (berechtigtes Interesse an einer funktionierenden Vereinsorganisation). Das Abo ist freiwillig und jederzeit widerrufbar.

**Löschung:** automatisch nach den Fristen oben; mit dem Konto sofort und vollständig (Fremdschlüssel mit `ON DELETE CASCADE`). `secure_delete` der Datenbank überschreibt gelöschte Inhalte.
