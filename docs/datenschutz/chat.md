# Verarbeitungsverzeichnis: Chat (Modul)

**Zweck:** Interne Abstimmung im Verein, ohne WhatsApp-Gruppe: Gespräche zu zweit und in Gruppen zwischen Konten des Vereins. Siehe [Konzept](../konzept-chat.md) und [Modul Chat](../../modules/chat/README.md). Stand: Teil 1 (Server ohne Oberfläche).

**Betroffene:** Personen mit einem Konto in VereinOS, die sich mindestens einmal am Chat angemeldet haben.

**Datenarten:** Das Modul kennt Personen nur unter ihrer **pseudonymen Kennung** (`subject`). Der Kern berechnet sie je Modul verschieden (pairwise, siehe [Anmeldung an Modulen](../module-anmeldung.md#angaben-claims)); andere Module und der Kern-Datenbestand nutzen andere Kennungen. Namen, E-Mail-Adressen, Konto- oder Mitglieds-IDs speichert das Modul nicht.

| Daten | Zweck | Frist |
| --- | --- | --- |
| Konto (Tabelle `accounts`): Kennung, Zeitpunkt der ersten und der letzten Anmeldung | wissen, wen man anschreiben oder in eine Gruppe aufnehmen kann | **12 Monate nach der letzten Anmeldung**, sobald das Konto in keinem Gespräch mehr ist (stündliche Bereinigung); sofort mit der Löschung (Art. 17) |
| Gespräch (Tabelle `conversations`): Art (zu zweit, Gruppe), bei Gruppen Name und Beschreibung, Zeitpunkt der Anlage; bei Gesprächen zu zweit die beiden Kennungen als Schlüssel (`direct_key`), damit es je Paar nur eines gibt | Gespräche führen | bis das letzte Mitglied gegangen ist; **12 Monate**, nachdem es angelegt wurde, wenn es keine Nachricht innerhalb der Frist mehr hat; der Schlüssel `direct_key` sofort mit der Löschung einer der beiden Personen |
| Mitgliedschaft (Tabelle `members`): Gespräch, Kennung, Rolle (Leitung, Mitglied), Lesezeiger (bis zu welcher Nachricht gelesen), Zeitpunkt des Beitritts | sehen, wer im Gespräch ist; Ungelesen-Zähler | bis zum Austritt oder Entfernen; mit dem Gespräch; sofort mit der Löschung |
| Nachricht (Tabelle `messages`): Text (höchstens 4 000 Zeichen), Kennung des Autors, Verweis auf die beantwortete Nachricht, Zeitpunkte von Senden, Bearbeiten und Löschen | Abstimmung | **12 Monate nach dem Senden** (stündliche Bereinigung, `VOS_CHAT_RETENTION_DAYS`, 1–3650 Tage); löscht der Autor sie, bleibt nur ein Platzhalter ohne Text; bei der Löschung (Art. 17) werden Text und Autor entfernt |
| Sitzung (Tabelle `sessions`): SHA-256 des Cookie-Werts, Kennung, Beginn, Ende | angemeldet bleiben | **1 Stunde** ab der Anmeldung, nie verlängert; sofort mit der Löschung |
| Begonnene Anmeldung (Tabelle `login_states`): SHA-256 von `state` und der Browser-Bindung, `nonce`, PKCE-Verifier | Anmeldung über den Kern sicher abschließen | **10 Minuten**, nur einmal nutzbar |

Lesebestätigungen für andere gibt es nicht; jede Person sieht nur ihren eigenen Lesezeiger. Wer neu in eine Gruppe kommt, sieht den bisherigen Verlauf (Entscheidung 2026-10-26).

**Herkunft:** die Personen selbst (Nachrichten, Gruppen) und der Kern (Kennung bei der Anmeldung über OpenID Connect).

**Empfänger:** **keine** außerhalb des Vereins. Nachrichten sehen nur die Mitglieder des Gesprächs, solange sie Mitglied sind. Das Modul läuft ohne Internet (`egress: false`) und spricht nur mit dem Kern. Der Kern sieht keine Inhalte.

**Nicht** gespeichert oder protokolliert: Cookie-Werte, `state` und Tokens im Klartext; Logs nennen weder Kennungen noch Nachrichtentexte, Gruppennamen, Tokens, Cookies, das Client-Secret oder Query-Strings (ein Test prüft das über Anmeldung, Senden, Auskunft und Löschung). Abgelehnte Aufruf-Tokens erscheinen im Log nur mit dem Pfad.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach Satzung: Abstimmung im Verein) bzw. lit. f (berechtigtes Interesse an der Abstimmung im Verein), je nach Satzung. Die Teilnahme ist freiwillig: Wer sich nie anmeldet, kommt im Chat nicht vor.

**Auskunft (Art. 15):** `GET /vos/export?subject=…` (nur der Kern, mit Aufruf-Token): Konto (erste und letzte Anmeldung), Mitgliedschaften (Gespräch, Art, Gruppenname, Rolle, Beitritt, Lesezeiger), alle eigenen Nachrichten mit Zeiten und laufende Sitzungen (Beginn und Ende, ohne den Hash des Cookies). Nachrichten anderer gehören nicht dazu.

**Löschung (Art. 17):** `POST /vos/erase?subject=…` in einer Transaktion: Eigene Nachrichten verlieren Text und Autor und bleiben als Platzhalter („Nachricht gelöscht“), Mitgliedschaften enden (verlässt die letzte Leitung eine Gruppe, wird das am längsten anwesende Mitglied Leitung; ein Gespräch ohne Mitglieder verschwindet samt Nachrichten), `direct_key`, Konto und Sitzungen werden gelöscht. Danach schreibt `wal_checkpoint(TRUNCATE)` das WAL zurück und leert es; `secure_delete` überschreibt gelöschte Inhalte in der Datei. Ein Test sucht danach byteweise in Datenbank und WAL nach Kennung und Texten. Alle Sitzungen der Person sind damit sofort ungültig (jede Anfrage schlägt die Sitzung in der Datenbank nach), offene Ereignis-Streams enden. Der Ereignis-Puffer im Arbeitsspeicher (für Wiederverbindungen) wird geleert, ebenso nach dem Bearbeiten oder Löschen einer Nachricht und nach der Löschfrist; ein Test prüft, dass ein Replay danach weder Text noch Kennung liefert. Gleiche Antwort für unbekannte Kennungen und bei Wiederholung.

Abweichung vom Konzept: Dort hieß es, eigene Nachrichten würden durch „Gelöschtes Mitglied“ ersetzt. Der **Text** wird ebenfalls entfernt, weil er Daten der Person ist.

**Verarbeitungsverzeichnis im Kern:** `GET /vos/records` liefert Zweck, Rechtsgrundlage, Datenarten mit Fristen und Empfänger (keine) auf Deutsch und Englisch. Das Format ist ein erster Vorschlag, bis `sdk/` einen Vertrag hat.

**Restrisiken:**

- **Keine Ende-zu-Ende-Verschlüsselung.** Transport über TLS (am Kern), gespeichert im Klartext in der SQLite-Datei des Moduls (Rechte `0600`, Volume nur für das Modul). Wer Root-Zugriff auf den Server hat, kann mitlesen. Für Vertrauliches bleibt das [Postfach](../postfach.md) oder ein persönliches Gespräch.
- **Gesperrtes Konto:** Eine laufende Sitzung bleibt höchstens 1 Stunde gültig; danach scheitert die Anmeldung am Kern.
- **Austritt:** Bis Teil 3 (Abgleich mit dem Kern) bleibt ein ausgetretenes Konto in seinen Gruppen eingetragen, kann sich aber nicht mehr anmelden. Seine Nachrichten bleiben bis zur Frist oder bis zur Löschung über den Kern.
- **Backup:** Das Volume ist noch nicht Teil der Modul-Backups (Folgejob); gelöschte Daten können in älteren Sicherungen des Servers stehen.
