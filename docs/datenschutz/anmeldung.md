# Verarbeitungsverzeichnis: Anmeldung (Kern)

**Zweck:** Zugang zur Verwaltung von VereinOS nur für berechtigte Personen (Sicherheit der Verarbeitung, Art. 32 DSGVO): Konten der Administration, Anmeldung mit Passkey und Sitzungen im Browser.

**Betroffene:** Personen mit einem Konto in VereinOS (zunächst die Administration, die das erste Konto bei der Einrichtung anlegt).

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Kontokennung (zufällige UUID) | Zuordnung von Passkeys, Sitzungen, Rollen und Prüfprotokoll; WebAuthn-Benutzerkennung. Enthält keine Angaben zur Person. | bis zur Löschung des Kontos |
| Anzeigename (selbst gewählt, darf ein Pseudonym sein, 1–64 Zeichen) | Begrüßung in der Oberfläche; Unterscheidung der Passkeys im Passwortmanager der Person | bis zur Löschung des Kontos |
| Passkey: Credential-ID, öffentlicher Schlüssel, Signaturzähler, Transportarten, Backup-Kennzeichen, Zeitpunkte von Anlage und letzter Nutzung | Prüfung der Anmeldung; Erkennen geklonter Authenticatoren | bis zur Löschung des Kontos (bzw. des Passkeys, sobald es eine Verwaltung gibt) |
| Sitzung: zufällige Sitzungs-ID, SHA-256 des Sitzungstokens, Zeitpunkte von Anmeldung, letzter Anfrage (höchstens minutengenau) und Ablauf | Angemeldet bleiben; Abmelden einzeln oder überall | bis zum Ablauf (2 Stunden ohne Anfrage, spätestens 12 Stunden nach der Anmeldung) oder Widerruf; abgelaufene Sitzungen löscht die tägliche Bereinigung |
| Einträge im Prüfprotokoll (`auth.setup`, `auth.passkey_add`, `auth.login`, `auth.login_failed` mit Grund, `auth.logout`, `auth.logout_all`, `auth.session_revoke`, `auth.bootstrap_locked`, `auth.setup_reverted`) | Nachweis von Anmeldungen und Missbrauchserkennung | Frist des [Prüfprotokolls](pruefprotokoll.md) |

**Nicht** gespeichert werden: Passwörter, E-Mail-Adressen, IP-Adressen, User-Agent, das Sitzungstoken selbst, der Einmal-Code der Einrichtung, WebAuthn-Challenges. IP-Adressen liegen nur flüchtig im Arbeitsspeicher des Rate-Limiters (ein Zähler je Absenderadresse der Verbindung bzw. je IPv6-/64-Netz), bis dessen Kontingent wieder voll ist (höchstens wenige Minuten), und erscheinen nicht in Logs. Hinter einem Reverse-Proxy ist die Absenderadresse die des Proxys; dann gibt es dort nur einen Zähler für alle, und IP-Adressen der Clients erreichen den Kern gar nicht. Die biometrischen Daten oder die PIN der Benutzerverifikation verlassen das Gerät der Person nie; der Kern sieht nur, dass die Prüfung stattfand.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. f DSGVO (berechtigtes Interesse des Vereins an einer sicheren Verwaltung) und lit. c in Verbindung mit Art. 32 DSGVO (geeignete technische Maßnahmen).

**Empfänger:** keine. Module sehen weder Konten noch Sitzungen oder Cookies; sie erhalten später über OIDC (#6) nur, was die Person freigibt.

**Schutz:**

- Anmeldung nur mit Passkey und Benutzerverifikation (Besitz des Geräts plus PIN, Fingerabdruck oder Gesicht) – das erfüllt den zweiten Faktor für die Administration.
- Passkeys sind an die Adresse von VereinOS gebunden (`public_url`) und damit gegen Phishing geschützt.
- Sitzungs-Cookie `HttpOnly`, `Secure`, `SameSite=Strict`; in der Datenbank nur der Hash des Tokens.
- Schreibende Anfragen nur vom eigenen Ursprung (`Origin`-Prüfung) und nur als JSON.
- Begrenzung der Anmeldeversuche je Absenderadresse der Verbindung und insgesamt; hinter einem Reverse-Proxy gilt das Limit je Adresse für alle Clients zusammen, bis vertrauenswürdige Proxys einstellbar sind (siehe [Konfiguration](../konfiguration.md#öffentliche-adresse)). Der Einmal-Code ist nach 5 Fehlversuchen gesperrt.
- Datenbankdatei nur für den Kern lesbar (0600).

**Einmal-Code der Einrichtung:** Solange es kein Konto gibt, erzeugt der Kern beim Start einen Code (20 Zeichen, etwa 100 Bit Zufall). Er erscheint einmal in der Ausgabe des Kerns (Konsole bzw. Journal), weil das der einzige Weg zum Betreiber ist. Der Kern hält nur einen Hash im Arbeitsspeicher. Der Code gilt 60 Minuten, einmal und bis zu 5 Fehlversuchen. Danach ist er wertlos; die Zeile im Journal enthält dann kein Geheimnis mehr.

**Auskunft (Art. 15):** Konto (Kennung, Anzeigename, Anlagezeitpunkt), Passkeys (ohne Schlüsselmaterial: Anlage, letzte Nutzung) und aktive Sitzungen (`GET /api/v1/auth/sessions`). Die Prüfprotokolleinträge findet `ListBySubject` über die Kontokennung (Akteur `user/<konto-id>`, Ziel `principal/<konto-id>`). Fehlgeschlagene Anmeldungen ohne bekanntes Konto lassen sich keiner Person zuordnen (Akteur `system/auth`).

**Löschung (Art. 17):** Abmelden löscht die Sitzung sofort. Das Löschen eines Kontos (mit Passkeys und Sitzungen) folgt in einem späteren Schritt; es entfernt dann auch die Rollenzuweisungen. Prüfprotokolleinträge bleiben bis zum Ende ihrer Frist (siehe [Prüfprotokoll](pruefprotokoll.md)).

**Technik:** Tabellen `accounts`, `passkeys`, `sessions` in der Kern-Datenbank (Migration `0005_accounts.sql`), Paket `core/internal/auth`, Bibliothek `github.com/go-webauthn/webauthn` für die WebAuthn-Prüfung.
