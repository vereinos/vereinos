# Kern K5-i: Einladung per E-Mail, Gast-Link per E-Mail-Programm

## Ziel
Wer Mitglieder einlädt (`core.accounts.invite`), muss den Einladungslink heute kopieren und selbst verschicken, auch wenn E-Mail-Adresse und Vereinspostfach schon eingerichtet sind. Danach geht die Einladung mit einem Klick über das Vereinspostfach an die hinterlegte Adresse. Gastgeber können ihren Gast-Link zusätzlich über ihr eigenes E-Mail-Programm teilen. Die Rundmail an Gruppen/Abteilungen folgt als K5-ii (siehe „Später“).

## Umfang
- **Kern, `core/internal/auth`:** `POST /api/v1/accounts/invites` nimmt zusätzlich `"send_mail": true` und `"lang"` (BCP-47-Code wie `?lang=` der Test-Mail; unbekannt → Rückfall von `i18n.T`). Die Einladung entsteht wie heute (Rechte, frische Sitzung, Gruppen-Rollen-Prüfung unverändert); erst nach dem Commit wird versendet. Die Antwort `201` trägt neben `link`/`qr` das Feld `"mail"`: `sent`, `no_address`, `not_configured`, `password_missing`, `rate_limited` oder ein Fehlercode aus `mail.SendError` (`unreachable`, `timeout`, …). Scheitert der Versand, bleibt die Einladung gültig und der Link wird wie bisher angezeigt (Rückfallweg Kopieren/QR).
- **Verdrahtung ohne neue Paketabhängigkeit:** `auth` bekommt eine Schnittstelle `InviteMailer` (`SendInvite(ctx, by, memberID, link, expiresAt, lang) string`), gesetzt in `vos-core` wie `SetGroupRoleCheck`. Die Umsetzung liegt in `vos-core`/kleinem Adapter: liest die Adresse über eine neue Funktion `members.EmailOf(ctx, memberID)` (liefert leer, wenn das Feld `email` ausgeschaltet oder nicht gesetzt ist) und sendet über `mail.Sender`. `auth` liest weiterhin keine Spalten von `members` außer `id`/`left_on`.
- **Vorab-Abfrage für die Oberfläche:** `GET /api/v1/accounts/invites/mail?member_id=<id>` (Recht `core.accounts.invite`) → `{"available": bool, "reason": "not_configured"|"no_address"|null}`; **ohne** die Adresse selbst.
- **Mailtext** über `core/internal/i18n/locales/{de,en}.json`: Betreff „Einladung zu <Verein>“ (ohne Vereinsnamen: „Einladung zu VereinOS“), Text mit Vereinsname, Link (`<public_url>/einladung#<token>`), Ablaufdatum, Hinweis „Wenn du das nicht erwartest, ignoriere diese Nachricht.“ Nur Text, ein Empfänger (vorhandenes `mail.Message`). Kein Name der einladenden Person, keine weiteren Mitgliedsdaten.
- **Ratenbegrenzung** im Speicher (wie `ratelimit.go`): höchstens 30 Einladungs-Mails pro Stunde je Konto und 100 insgesamt; darüber `mail: "rate_limited"`, die Einladung entsteht trotzdem.
- **Prüfprotokoll:** neue Aktion `invite.mail`, Ziel `member/<id>`, Detail `result` (Wert aus `"mail"`), nie Adresse, Betreff oder Link. Das ist das Versandprotokoll; es folgt Zweck und Frist des Prüfprotokolls.
- **Oberfläche `web/app`:** `invite-dialog.tsx` zeigt bei `available: true` den Schalter „Link per E-Mail senden“ (Standard an) und danach das Ergebnis als Text (gesendet / Grund mit Handlungshinweis, z. B. „E-Mail-Adresse am Mitglied eintragen“ bzw. „Vereinspostfach einrichten“ nur für `core.club.write`). Link, QR und Kopieren bleiben immer sichtbar.
- **Gast-Link:** `share-link.tsx` bekommt einen Knopf „Per E-Mail“ als `mailto:?subject=…&body=…` (öffnet das E-Mail-Programm des Gastgebers mit Text aus `helpers.share.text.*` und Link). Der Kern versendet nichts und erfährt keine Adresse – im Einklang mit der bindenden Entscheidung 2026-11-16 (`docs/konzept-gastkonten.md`, E2: kein Kontaktweg für Gäste, Versand beim Mitglied).
- **Doku:** `docs/e-mail.md` (Abschnitt „Einladungen“, „Später“ anpassen), `docs/rollen.md`/`docs/mitglieder.md` (Einladung), Hilfe `docs/hilfe/{de,en}/e-mail.md` und `gaeste.md`, Verarbeitungsverzeichnis: Eintrag `mail` in `core/internal/records/records.go` und `docs/datenschutz/e-mail.md` (Zweck jetzt auch Einladungen; Empfängerkategorie: Anbieter des Vereinspostfachs).
- **Migration:** keine. Reservierte 0048 wird zurückgegeben.
- **Recht `core.mail.send`:** wird hier **nicht** angelegt. Es gehört zu einer Modul-Schnittstelle für Mails (Rückweg-API, Vorlagen, Abmeldung), die erst mit K5-ii bzw. B7 sinnvoll ist.

## Nicht im Umfang
Rundmail an Gruppen/Abteilungen (K5-ii), `core.mail.send` und Mail-API für Module, Warteschlange/Wiederholung, HTML-Mails, Versand erneut ohne neue Einladung, Mail an Gäste über den Kern, CLI `vos accounts invite --mail`, Abmeldelink (Einladungen sind einzelne, angeforderte Nachrichten, keine Werbung oder Rundmail).

## Akzeptanzkriterien
1. Test (`auth`): `send_mail: true` mit gesetzter Adresse und Fake-`InviteMailer` → `201`, `mail: "sent"`, Mailer genau einmal **nach** dem Commit aufgerufen mit Link und Ablaufdatum der neuen Einladung.
2. Test: ohne `send_mail` oder mit `false` wird der Mailer nie aufgerufen, Antwort ohne bzw. mit unverändertem Verhalten (bestehende Tests grün).
3. Test (Adapter): Feld `email` ausgeschaltet oder leer → `no_address`, kein SMTP-Aufruf; Postfach nicht eingerichtet → `not_configured`; `mail.SendError{Code:"timeout"}` → `timeout`, Einladung bleibt in `GET /api/v1/accounts/invites`.
4. Test: alle bestehenden Ablehnungen (`member_left`, `has_account`, `reauth_required`, verbotene Gruppenrolle, ohne Recht) senden keine Mail.
5. Test: 31. Einladungs-Mail binnen einer Stunde vom selben Konto → `rate_limited`, Einladung trotzdem angelegt; globales Limit 100 ebenso (Uhr injiziert).
6. Golden-Test der Nachricht (de, en): Betreff/Text aus i18n, enthält Link mit `#`-Token und Datum, keine anderen Mitgliedsdaten; Vereinsname mit Zeilenumbruch kann keine Kopfzeile einschleusen.
7. Test Prüfprotokoll: genau ein `invite.mail` mit `result`; Detail und Logausgabe (`slog`-Handler im Test) enthalten weder Adresse noch Token.
8. Test: `GET /api/v1/accounts/invites/mail` liefert `available`/`reason` korrekt, `403` ohne `core.accounts.invite`, Antwort enthält keine Adresse.
9. vitest `invite-dialog`: Schalter nur bei `available: true`; nach `sent` Erfolgstext, bei Fehler Grund plus weiter sichtbarer Link/QR; alle Texte über i18n (de, en; `scripts/i18ncheck` grün).
10. vitest `share-link`: Knopf „Per E-Mail“ erzeugt `mailto:` mit kodiertem Betreff/Text und Link, ohne Empfänger; kein Kern-Aufruf.
11. `./scripts/browsercheck --core`: Einladungsdialog mit Schalter bei 360 px und Desktop, hell/dunkel, ohne axe-/CSP-Befund.
12. `./scripts/check` grün; Verarbeitungsverzeichnis (`/api/v1/records`) nennt beim Eintrag `mail` Einladungen als Zweck und den Postfach-Anbieter als Empfänger.

## Sicherheit & Datenschutz
- Rechtsgrundlage: Die Adresse ist am Mitglied mit Zweck „Einladungen und Mitteilungen“ gespeichert (`member_email`, Art. 6 Abs. 1 lit. b/f); versendet wird nur an diese, nie an eine frei eingegebene Adresse – der Kern taugt so nicht als Spam-Relay.
- Kein neues Recht: Wer einladen darf (`core.accounts.invite`, frische Sitzung), darf die Einladung auch zustellen lassen. Die Vorab-Abfrage verrät nur „Adresse vorhanden ja/nein“.
- Der Link ist ein Zugangsgeheimnis (7 Tage, einmalig): nie in Log, Prüfprotokoll oder Fehlermeldung; Fragment-Token wie bisher. Versand nur verschlüsselt (bestehende `mail`-Regeln).
- Gespeichert wird nichts Neues außer `invite.mail` im Prüfprotokoll (ohne Inhalte, Frist des Prüfprotokolls).
- Gast-Links: keine Verarbeitung im Kern; die Adresse bleibt im Mailprogramm des Gastgebers.

## Bedienung
Kein eigener Assistent nötig (Schalter im bestehenden Dialog). Fehlt Postfach oder Adresse, nennt der Dialog den nächsten Schritt mit Link zur Seite (nur bei passendem Recht), sonst nur „Link selbst weitergeben“. Texte de + en über i18n, Material-3-Tokens.

## Vorbild
hitobito: Einladung/Passwortlink per Mail über das konfigurierte SMTP-Relay, Versand nach dem Speichern, Link bleibt in der Oberfläche sichtbar.

## Später
- **K5-ii Rundmail an Gruppen/Abteilungen:** Empfänger aus Gruppe/Abteilung im Geltungsbereich (Teil 4-i), nur Mitglieder mit Adresse und ohne Widerspruch, Einzelversand je Empfänger (kein offenes `To`/`Cc`), Widerspruch/Abmeldelink je Mitglied (Art. 21) als Kern-Feld, Versandlauf mit Zählern ohne Inhalte und Adressen, Warteschlange mit Drosselung, eigenes Recht (z. B. `core.mail.broadcast`), Vorschau und Bestätigung. Braucht eine Migration (dann neue Nummer reservieren).
- `core.mail.send` für Module mit Rückweg-API (Voraussetzung für B7).
- „Einladung erneut senden“, CLI `vos accounts invite --mail`.
