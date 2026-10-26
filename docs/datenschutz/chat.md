# Verarbeitungsverzeichnis: Chat (Modul)

**Zweck:** Interne Abstimmung im Verein, ohne WhatsApp-Gruppe: Gespräche zu zweit und in Gruppen zwischen Konten des Vereins. Siehe [Konzept](../konzept-chat.md) und [Modul Chat](../../modules/chat/README.md). Stand: Teil 2a (Oberfläche, Anzeigenamen aus dem Mitgliederverzeichnis des Kerns).

**Betroffene:** Personen mit einem Konto in VereinOS, die sich mindestens einmal am Chat angemeldet haben oder die jemand in ein Gespräch geholt hat; für die Anzeigenamen alle aktiven Konten des Vereins.

**Datenarten:** Das Modul kennt Personen unter ihrer **pseudonymen Kennung** (`subject`). Der Kern berechnet sie je Modul verschieden (pairwise, siehe [Anmeldung an Modulen](../module-anmeldung.md#angaben-claims)); andere Module und der Kern-Datenbestand nutzen andere Kennungen. Namen, E-Mail-Adressen, Konto- oder Mitglieds-IDs **speichert** das Modul nicht; die Anzeigenamen hält es nur im Arbeitsspeicher (siehe unten).

| Daten | Zweck | Frist |
| --- | --- | --- |
| Konto (Tabelle `accounts`): Kennung, Zeitpunkt der ersten und der letzten Anmeldung; bei Personen, die jemand in ein Gespräch geholt hat, bevor sie den Chat geöffnet haben, beide Male dieser Zeitpunkt | wissen, wen man anschreiben oder in eine Gruppe aufnehmen kann; Mitgliedschaften brauchen die Zeile | **12 Monate nach der letzten Anmeldung** (oder nach dem Hinzufügen), sobald das Konto in keinem Gespräch mehr ist (stündliche Bereinigung); sofort mit der Löschung (Art. 17) |
| Anzeigenamen aktiver Konten (Kennung → Name) aus dem [Mitgliederverzeichnis](mitgliederverzeichnis.md) des Kerns | Namen im Chat zeigen; Gesprächspartner auswählen | **nur im Arbeitsspeicher**, nie in Datenbank, Logs oder Web Storage. Server: höchstens 15 Minuten ohne erfolgreichen Abgleich mit dem Kern, dann verworfen; ein Abgleich ersetzt die Liste ganz (ausgetretene oder gesperrte Konten fallen heraus). Browser: solange der Tab offen ist, beim Abmelden verworfen |
| Gespräch (Tabelle `conversations`): Art (zu zweit, Gruppe), bei Gruppen Name und Beschreibung, Zeitpunkt der Anlage; bei Gesprächen zu zweit die beiden Kennungen als Schlüssel (`direct_key`), damit es je Paar nur eines gibt | Gespräche führen | bis das letzte Mitglied gegangen ist; **12 Monate**, nachdem es angelegt wurde, wenn es keine Nachricht innerhalb der Frist mehr hat; der Schlüssel `direct_key` sofort mit der Löschung einer der beiden Personen |
| Mitgliedschaft (Tabelle `members`): Gespräch, Kennung, Rolle (Leitung, Mitglied), Lesezeiger (bis zu welcher Nachricht gelesen), Zeitpunkt des Beitritts | sehen, wer im Gespräch ist; Ungelesen-Zähler | bis zum Austritt oder Entfernen; mit dem Gespräch; sofort mit der Löschung |
| Nachricht (Tabelle `messages`): Text (höchstens 4 000 Zeichen), Kennung des Autors, Verweis auf die beantwortete Nachricht, Zeitpunkte von Senden, Bearbeiten und Löschen | Abstimmung | **12 Monate nach dem Senden** (stündliche Bereinigung, `VOS_CHAT_RETENTION_DAYS`, 1–3650 Tage); löscht der Autor sie, bleibt nur ein Platzhalter ohne Text; bei der Löschung (Art. 17) werden Text und Autor entfernt |
| Sitzung (Tabelle `sessions`): SHA-256 des Cookie-Werts, Kennung, Beginn, Ende | angemeldet bleiben | **1 Stunde** ab der Anmeldung, nie verlängert; sofort mit der Löschung |
| Begonnene Anmeldung (Tabelle `login_states`): SHA-256 von `state` und der Browser-Bindung, `nonce`, PKCE-Verifier | Anmeldung über den Kern sicher abschließen | **10 Minuten**, nur einmal nutzbar |

Lesebestätigungen für andere gibt es nicht; jede Person sieht nur ihren eigenen Lesezeiger. Wer neu in eine Gruppe kommt, sieht den bisherigen Verlauf (Entscheidung 2026-10-26).

**Herkunft:** die Personen selbst (Nachrichten, Gruppen) und der Kern (Kennung bei der Anmeldung über OpenID Connect; Kennungen und Anzeigenamen aktiver Konten aus dem Mitgliederverzeichnis, `GET /api/v1/module/members` mit der Berechtigung `core.members.read`, höchstens alle 5 Minuten, bei einer unbekannten Kennung höchstens alle 30 Sekunden).

**Sichtbarkeit der Namen (bewusst in Kauf genommen):** Jedes angemeldete Konto sieht die Anzeigenamen aller aktiven Konten des Vereins (`GET /api/v1/people`), weil man mit jedem ein Gespräch zu zweit beginnen kann (Entscheidung 2026-10-26). Der Anzeigename ist selbst gewählt und kann ein Pseudonym sein; weitere Angaben (E-Mail, Rollen, Mitgliedsdaten) liefert der Kern nicht.

**Browser:** Die Oberfläche hält Gespräche, Nachrichten und Namen nur im Arbeitsspeicher des Tabs, ohne Service Worker und ohne Offline-Speicher. Web Storage enthält nur: in `localStorage` die Markierung `chat.signedOut` nach dem Abmelden (ohne Inhalt) und in `sessionStorage` des Tabs während der stillen Erneuerung der Sitzung Route und Entwurf des offenen Gesprächs (nach der Rückkehr sofort gelöscht) sowie die Zeit des letzten Erneuerungsversuchs (Schleifenschutz, nach 2 Minuten gelöscht).

**Empfänger:** **keine** außerhalb des Vereins. Nachrichten sehen nur die Mitglieder des Gesprächs, solange sie Mitglied sind. Das Modul läuft ohne Internet (`egress: false`) und spricht nur mit dem Kern. Der Kern sieht keine Inhalte.

**Nicht** gespeichert oder protokolliert: Cookie-Werte, `state` und Tokens im Klartext; Logs nennen weder Kennungen noch Nachrichtentexte, Gruppennamen, Anzeigenamen, Tokens, Cookies, das Client-Secret oder Query-Strings (Tests prüfen das über Anmeldung, Senden, Verzeichnis, Abmelden, Auskunft und Löschung). Abgelehnte Aufruf-Tokens erscheinen im Log nur mit dem Pfad.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach Satzung: Abstimmung im Verein) bzw. lit. f (berechtigtes Interesse an der Abstimmung im Verein), je nach Satzung. Die Teilnahme ist freiwillig: Wer den Chat nie öffnet, erscheint dort nur mit dem Anzeigenamen in der Auswahl und, wenn jemand ein Gespräch beginnt, mit Kennung und Mitgliedschaft; Nachrichten an die Person liegen bereit, bis sie den Chat öffnet oder die Frist abläuft.

**Auskunft (Art. 15):** `GET /vos/export?subject=…` (nur der Kern, mit Aufruf-Token): Konto (erste und letzte Anmeldung), Mitgliedschaften (Gespräch, Art, Gruppenname, Rolle, Beitritt, Lesezeiger), alle eigenen Nachrichten mit Zeiten und laufende Sitzungen (Beginn und Ende, ohne den Hash des Cookies). Nachrichten anderer gehören nicht dazu.

**Löschung (Art. 17):** `POST /vos/erase?subject=…` in einer Transaktion: Eigene Nachrichten verlieren Text und Autor und bleiben als Platzhalter („Nachricht gelöscht“), Mitgliedschaften enden (verlässt die letzte Leitung eine Gruppe, wird das am längsten anwesende Mitglied Leitung; ein Gespräch ohne Mitglieder verschwindet samt Nachrichten), `direct_key`, Konto und Sitzungen werden gelöscht. Danach schreibt `wal_checkpoint(TRUNCATE)` das WAL zurück und leert es; `secure_delete` überschreibt gelöschte Inhalte in der Datei. Ein Test sucht danach byteweise in Datenbank und WAL nach Kennung und Texten. Alle Sitzungen der Person sind damit sofort ungültig (jede Anfrage schlägt die Sitzung in der Datenbank nach), offene Ereignis-Streams enden. Der Ereignis-Puffer im Arbeitsspeicher (für Wiederverbindungen) wird geleert, ebenso nach dem Bearbeiten oder Löschen einer Nachricht und nach der Löschfrist; ein Test prüft, dass ein Replay danach weder Text noch Kennung liefert. Gleiche Antwort für unbekannte Kennungen und bei Wiederholung.

Abweichung vom Konzept: Dort hieß es, eigene Nachrichten würden durch „Gelöschtes Mitglied“ ersetzt. Der **Text** wird ebenfalls entfernt, weil er Daten der Person ist.

**Verarbeitungsverzeichnis im Kern:** `GET /vos/records` liefert Zweck, Rechtsgrundlage, Datenarten mit Fristen (darunter die Anzeigenamen, nur im Arbeitsspeicher) und Empfänger (keine) auf Deutsch und Englisch. Das Format ist ein erster Vorschlag, bis `sdk/` einen Vertrag hat.

**Restrisiken:**

- **Keine Ende-zu-Ende-Verschlüsselung.** Transport über TLS (am Kern), gespeichert im Klartext in der SQLite-Datei des Moduls (Rechte `0600`, Volume nur für das Modul). Wer Root-Zugriff auf den Server hat, kann mitlesen. Für Vertrauliches bleibt das [Postfach](../postfach.md) oder ein persönliches Gespräch.
- **Gesperrtes Konto:** Eine laufende Sitzung bleibt höchstens 1 Stunde gültig; danach scheitert die Anmeldung am Kern.
- **Austritt:** Bis Teil 3 (Abgleich mit dem Kern) bleibt ein ausgetretenes Konto in seinen Gruppen eingetragen, kann sich aber nicht mehr anmelden. Seine Nachrichten bleiben bis zur Frist oder bis zur Löschung über den Kern.
- **Backup:** Das Volume ist noch nicht Teil der Modul-Backups (Folgejob); gelöschte Daten können in älteren Sicherungen des Servers stehen.
