# Verarbeitungsverzeichnis: Anmeldung (Kern)

**Zweck:** Zugang zur Verwaltung von VereinOS nur für berechtigte Personen (Sicherheit der Verarbeitung, Art. 32 DSGVO): Konten der Administration, Anmeldung mit Passkey, weitere Faktoren (mehrere Passkeys, Authenticator-App), Bestätigung heikler Änderungen, Wiederherstellung des Zugangs und Sitzungen im Browser.

**Betroffene:** Personen mit einem Konto in VereinOS (zunächst die Administration, die das erste Konto bei der Einrichtung anlegt).

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Kontokennung (zufällige UUID) | Zuordnung von Passkeys, Sitzungen, Rollen und Prüfprotokoll; WebAuthn-Benutzerkennung. Enthält keine Angaben zur Person. | bis zur Löschung des Kontos |
| Anzeigename (selbst gewählt, darf ein Pseudonym sein, 1–64 Zeichen) | Begrüßung in der Oberfläche; Unterscheidung der Passkeys im Passwortmanager der Person | bis zur Löschung des Kontos |
| Passkey: Credential-ID, öffentlicher Schlüssel, Signaturzähler, Transportarten, Backup-Kennzeichen, Zeitpunkte von Anlage und letzter Nutzung | Prüfung der Anmeldung; Erkennen geklonter Authenticatoren | bis zum Entfernen des Passkeys bzw. zur Löschung des Kontos |
| Name eines Passkeys (selbst gewählt, freiwillig, höchstens 64 Zeichen; ein Klarname ist nicht nötig) | mehrere Passkeys unterscheiden | wie der Passkey |
| Authenticator-App (TOTP): gemeinsames Geheimnis (20 Byte, verschlüsselt mit einem aus `core.key` abgeleiteten Schlüssel), zuletzt angenommener Zeitschritt, Zeitpunkte von Einrichtung und letzter Nutzung | Bestätigung heikler Änderungen; zweiter Faktor; Schutz gegen das erneute Verwenden eines Codes | bis zum Entfernen der App bzw. zur Löschung des Kontos (Löschweitergabe) |
| Sitzung: zufällige Sitzungs-ID, SHA-256 des Sitzungstokens, Zeitpunkte von Anmeldung, letzter Anfrage (höchstens minutengenau), letzter Bestätigung und Ablauf | Angemeldet bleiben; Abmelden einzeln oder überall; heikle Änderungen nur kurz nach einer Bestätigung | bis zum Ablauf (2 Stunden ohne Anfrage, spätestens 12 Stunden nach der Anmeldung) oder Widerruf; abgelaufene Sitzungen löscht die tägliche Bereinigung |
| Wiederherstellung: SHA-256 des Tokens aus `vos-core recover`, Konto, Zeitpunkte von Ausstellung und Ablauf | Neuer Passkey für ein Konto ohne Zugang, nur mit lokalem Zugriff auf den Server | höchstens 30 Minuten; beim Einlösen oder durch einen neuen Link gelöscht, abgelaufene löscht die tägliche Bereinigung |
| Zähler falscher Codes je Konto (nur im Arbeitsspeicher) | Sperre nach 5 falschen Codes in 15 Minuten für 15 Minuten | höchstens 15 Minuten nach dem letzten Fehlversuch bzw. bis zum Neustart |
| Einträge im Prüfprotokoll (`auth.setup`, `auth.passkey_add`, `auth.passkey_remove`, `auth.totp_add`, `auth.totp_remove`, `auth.reauth` mit Art der Bestätigung, `auth.reauth_failed` mit Grund, `auth.recover_issued`, `auth.recover_used`, `auth.login`, `auth.login_failed` mit Grund, `auth.logout`, `auth.logout_all`, `auth.session_revoke`, `auth.bootstrap_locked`, `auth.setup_reverted`). Umbenennen eines Passkeys wird nicht protokolliert. | Nachweis von Anmeldungen und Änderungen an den Faktoren, Missbrauchserkennung | Frist des [Prüfprotokolls](pruefprotokoll.md) |

**Nicht** gespeichert werden: Passwörter, E-Mail-Adressen, IP-Adressen, User-Agent, das Sitzungstoken selbst, der Einmal-Code der Einrichtung, WebAuthn-Challenges, das TOTP-Geheimnis im Klartext, TOTP-Codes, der Link bzw. das Token der Wiederherstellung. TOTP-Geheimnis, Codes, `otpauth`-URIs und Tokens erscheinen nie in Logs oder im Prüfprotokoll. Das Geheimnis verlässt den Server genau einmal, in der Antwort beim Einrichten (als QR-Code und Text); danach lässt es sich nicht mehr anzeigen. Der QR-Code entsteht im Kern, ohne externen Dienst. IP-Adressen liegen nur flüchtig im Arbeitsspeicher des Rate-Limiters (ein Zähler je Absenderadresse der Verbindung bzw. je IPv6-/64-Netz), bis dessen Kontingent wieder voll ist (höchstens wenige Minuten), und erscheinen nicht in Logs. Hinter einem Reverse-Proxy ist die Absenderadresse die des Proxys; dann gibt es dort nur einen Zähler für alle, und IP-Adressen der Clients erreichen den Kern gar nicht. Die biometrischen Daten oder die PIN der Benutzerverifikation verlassen das Gerät der Person nie; der Kern sieht nur, dass die Prüfung stattfand.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. f DSGVO (berechtigtes Interesse des Vereins an einer sicheren Verwaltung) und lit. c in Verbindung mit Art. 32 DSGVO (geeignete technische Maßnahmen).

**Empfänger:** keine. Module sehen weder Konten noch Sitzungen oder Cookies; sie erhalten später über OIDC (#6) nur, was die Person freigibt.

**Schutz:**

- Anmeldung nur mit Passkey und Benutzerverifikation (Besitz des Geräts plus PIN, Fingerabdruck oder Gesicht) – das erfüllt den zweiten Faktor für die Administration. Ein Konto kann bis zu 20 Passkeys haben; den letzten kann es nicht entfernen, damit es sich nicht aussperrt.
- Eine Authenticator-App (TOTP nach RFC 6238: SHA-1, 6 Ziffern, 30 Sekunden, ±1 Zeitschritt) dient als zweiter Faktor und zur Bestätigung, ist aber **kein** eigener Anmeldeweg (sechs Ziffern allein wären für die Administration zu schwach). Jeder Code gilt nur einmal; nach 5 falschen Codes in 15 Minuten sind 15 Minuten lang alle Codes des Kontos gesperrt, zusätzlich zur Begrenzung je Absenderadresse.
- Heikle Änderungen (Passkey hinzufügen oder entfernen, Authenticator-App einrichten oder entfernen) gehen nur innerhalb von 10 Minuten nach einer Anmeldung oder Bestätigung mit Passkey oder Code.
- Jedes Konto verwaltet nur die eigenen Faktoren; fremde Kennungen gelten als nicht vorhanden (`404`). Module sehen keine Faktoren.
- Wiederherstellung nur mit lokalem Zugriff auf den Server als Dienstbenutzer (`vos-core recover`, siehe [Konfiguration](../konfiguration.md#zugang-wiederherstellen)); sie beendet alle bisherigen Sitzungen des Kontos und wird protokolliert. Die Oberfläche weist danach darauf hin, verlorene Passkeys zu entfernen.
- Das TOTP-Geheimnis ist in der Datenbank verschlüsselt (AES-256-GCM, Schlüssel per HKDF aus `<data_dir>/core.key`, Rechte 0600). Das schützt Kopien der Datenbank, nicht den laufenden Server: Wer Server und Datenverzeichnis übernimmt, hat auch den Schlüssel.
- Passkeys sind an die Adresse von VereinOS gebunden (`public_url`) und damit gegen Phishing geschützt.
- Sitzungs-Cookie `HttpOnly`, `Secure`, `SameSite=Strict`; in der Datenbank nur der Hash des Tokens.
- Schreibende Anfragen nur vom eigenen Ursprung (`Origin`-Prüfung) und nur als JSON.
- Begrenzung der Anmeldeversuche je Absenderadresse der Verbindung und insgesamt; hinter einem Reverse-Proxy gilt das Limit je Adresse für alle Clients zusammen, bis vertrauenswürdige Proxys einstellbar sind (siehe [Konfiguration](../konfiguration.md#öffentliche-adresse)). Der Einmal-Code ist nach 5 Fehlversuchen gesperrt.
- Datenbankdatei nur für den Kern lesbar (0600).

**Einmal-Code der Einrichtung:** Solange es kein Konto gibt, erzeugt der Kern beim Start einen Code (20 Zeichen, etwa 100 Bit Zufall). Er erscheint einmal in der Ausgabe des Kerns (Konsole bzw. Journal), weil das der einzige Weg zum Betreiber ist. Der Kern hält nur einen Hash im Arbeitsspeicher. Der Code gilt 60 Minuten, einmal und bis zu 5 Fehlversuchen. Danach ist er wertlos; die Zeile im Journal enthält dann kein Geheimnis mehr.

**Auskunft (Art. 15):** Konto (Kennung, Anzeigename, Anlagezeitpunkt), Passkeys (ohne Schlüsselmaterial: Name, Anlage, letzte Nutzung, synchronisiert; `GET /api/v1/auth/passkeys`), ob eine Authenticator-App eingerichtet ist (`GET /api/v1/auth/status`, ohne das Geheimnis) und aktive Sitzungen (`GET /api/v1/auth/sessions`). Die Prüfprotokolleinträge findet `ListBySubject` über die Kontokennung (Akteur `user/<konto-id>`, Ziel `principal/<konto-id>`). Fehlgeschlagene Anmeldungen ohne bekanntes Konto lassen sich keiner Person zuordnen (Akteur `system/auth`).

**Löschung (Art. 17):** Abmelden löscht die Sitzung sofort. Passkeys (außer dem letzten) und die Authenticator-App lassen sich unter *Einstellungen → Konto → Sicherheit* selbst entfernen. Das Löschen eines Kontos (mit Passkeys und Sitzungen) folgt in einem späteren Schritt; es entfernt dann auch die Rollenzuweisungen. Prüfprotokolleinträge bleiben bis zum Ende ihrer Frist (siehe [Prüfprotokoll](pruefprotokoll.md)).

**Technik:** Tabellen `accounts`, `passkeys`, `sessions` (Migration `0005_accounts.sql`) sowie `totp`, `recovery_tokens` und die Spalten `passkeys.name`, `sessions.verified_at` (Migration `0006_factors.sql`) in der Kern-Datenbank, Paket `core/internal/auth`, Bibliotheken `github.com/go-webauthn/webauthn` für die WebAuthn-Prüfung und `rsc.io/qr` für den QR-Code; TOTP selbst nur mit der Go-Standardbibliothek.
