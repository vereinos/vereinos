## Runde 1
Status: FERTIG
Commits: cb8975e Send member invitations by mail, share guest links via mailto
(vorher `git merge main`: Fast-Forward auf a1a64e6, keine Konflikte)

Geändert:
- `core/internal/auth/invitemail.go` (neu): Schnittstelle `InviteMailer` (`InviteMailStatus`, `SendInvite`), `SetInviteMailer`, `MailInvite` (ruft nach dem Commit den Mailer, schreibt `invite.mail` mit `invite` und `result`), Ergebniskonstanten.
- `core/internal/auth/http_accounts.go`: `send_mail`/`lang` im POST, Feld `mail` nur bei `send_mail: true`; neuer `GET …/invites/mail` (Recht `core.accounts.invite`, eigener Fall in `rightFor`, vor der GET→Read-Regel).
- `core/internal/auth/auth.go`: Feld `inviteMailer`.
- `core/internal/invitemail/` (neu): Adapter mit Status/Versand, Nachricht aus i18n (`Message`), Vereinsname auf eine Zeile reduziert, BCP-47-Normalisierung (`de-AT`→`de`, Unbekanntes → Rückfall von `i18n.T`), Token-Bucket 30/Konto/h, 100/h gesamt (nur Mails, die wirklich versucht werden, zählen), Golden-Dateien de/en mit und ohne Vereinsnamen.
- `core/internal/members/fields.go`: `Service.EmailOf` (leer bei Feld aus, ohne Wert, unbekanntem Mitglied).
- `core/cmd/vos-core/main.go`: Verdrahtung `invitemail.New(...)` + `authSvc.SetInviteMailer`.
- `core/internal/i18n/locales/{de,en}.json`: `mail.invite.*`.
- `core/internal/mail/mail.go`: Paketkommentar aktualisiert.
- `core/internal/records/records.go`: Eintrag `mail` – Zweck mit Einladungen, Empfänger „Anbieter des Vereinspostfachs“, Datenkategorien/Frist/Betroffene/Rechtsgrundlage ergänzt.
- `web/app/src/lib/accounts.ts`: `createInvite(memberId, {lang}?)` (45 s Zeitlimit beim Versand), `inviteMailStatus`.
- `web/app/src/components/invite-dialog.tsx`: zwei Schritte – „Mitglied einladen“ mit Schalter „Link per E-Mail senden“ (Standard an), danach Ergebnis + Link/QR/Kopieren; Grund mit Handlungshinweis, Link zur E-Mail-Seite nur mit `core.club.write`.
- `web/app/src/pages/member-edit.tsx`: fragt vor dem Anlegen den Status ab; nur bei `available: true` erscheint der Frageschritt, sonst wird wie bisher sofort angelegt und der Grund angezeigt.
- `web/app/src/components/share-link.tsx`: Knopf „Per E-Mail“ als `mailto:?subject=…&body=…` (`mailtoHref`).
- `web/app/src/locales/{de,en}.json`: neue Texte.
- Tests: `auth/invitemail_test.go`, `invitemail/invitemail_test.go`, `members/emailof_test.go`, `vos-core/invitemail_wiring_test.go`, `records_test.go` (TestMailRecord), `invite-dialog.test.tsx`, `share-link.test.tsx`, `member-access.test.tsx` (4 neue Fälle), Browserablauf `web/e2e/flows/core/einladung.spec.ts`.
- Doku: `docs/e-mail.md` (Abschnitt „Einladungen“, Prüfprotokoll, Oberfläche, „Später“ mit K5-ii), `docs/datenschutz/e-mail.md`, `docs/rollen.md`, `docs/mitglieder.md`, `docs/hilfe/{de,en}/e-mail.md` (#einladungen), `docs/hilfe/{de,en}/gaeste.md`, `docs/browserpruefung.md` (Ablauf `core/einladung`).

Prüfungen:
- `./scripts/check` – grün (`# skipped 0`, app 92 Testdateien grün; keine vitest-Wiederholung nötig).
- `./scripts/browsercheck --core --flow core/einladung` – grün in allen vier Projekten (360 px/Desktop, hell/dunkel), keine CSP-/Konsolen-/axe-Befunde; nur „axe ungeprüft“-Hinweise (Kontrast im Dialog über dem Hintergrund, wie bei anderen Dialogen).
- Volllauf `./scripts/browsercheck --core`: 127/128 grün, `core/einladung` grün. Einziger Befund in `core/backup` (desktop-hell, axe color-contrast an einem Knopf des Backup-Assistenten). Einzeln wiederholt scheitert `core/backup` stattdessen am Schritt „Server übernimmt den Schlüssel nicht“ (Timeout-Hinweis erscheint nicht in 10 s), unterschiedlich je Projekt. Dieser Job ändert nichts an Backup-Seite, UI-Bibliothek oder Backup-Kern (`git diff main` leer dafür); vermutlich zeitabhängig unter der Last paralleler Jobs. Nicht weiter verfolgt.

Abweichungen / Entscheidungen:
- `InviteMailer` hat zusätzlich `InviteMailStatus` für die Vorab-Abfrage, damit `auth` weiterhin keine Adresse und kein Postfach liest. `SendInvite` nimmt `by` als Konto-ID (string).
- Vorab-Abfrage: ein Postfach mit unlesbarem Passwort meldet `not_configured` (die Spec erlaubt dort nur `not_configured`/`no_address`); beim Versand heißt es `password_missing`. Reihenfolge: zuerst Postfach, dann Adresse.
- `invite.mail` trägt neben `result` auch `invite` (ID der Einladung, kein Geheimnis) zur Zuordnung zu `invite.create`.
- Ohne gesetzten Mailer liefert `send_mail` das Ergebnis `not_configured` (und protokolliert es).
- Adresse, die die `members`-Prüfung besteht, aber nicht die strengere von `mail` (z. B. Nicht-ASCII): Ergebnis `recipient_rejected`, nichts verbunden.
- Ratenbegrenzung im Adapter: Mails ohne Adresse/Postfach verbrauchen kein Kontingent.
- Datum im Mailtext: de `TT.MM.JJJJ um HH:MM Uhr`, sonst `JJJJ-MM-TT at HH:MM`, Zeitzone des Servers.
- UI: Der Schalter steht in einem ersten Dialogschritt, weil der Versand beim Anlegen geschieht. Ohne Postfach/Adresse entfällt der Schritt (kein Mehrklick). Serverfehlertexte (`mail.test.error.*`) und Link „Vereinspostfach prüfen/einrichten“ nur für `core.club.write`; andere sehen „Die E-Mail wurde nicht gesendet“ + „Gib den Link unten selbst weiter“.
- Browserablauf `core/einladung` beantwortet Vorab-Abfrage und Anlegen per `page.route` (Einrichtung hat kein Postfach; echte Einladung bräuchte frische Bestätigung und änderte Daten anderer Abläufe).
- Keine Migration, kein `core.mail.send`, keine neue Abhängigkeit.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Versand liegt strikt nach `CreateInvite` (Commit); Test `TestInviteSendMail` prüft über den Pool, dass die Einladung beim Mailer-Aufruf schon sichtbar ist.
- Kein Log/Prüfprotokoll mit Adresse oder Link: `invitemail` loggt nur `code`; Tests mit `slog`-Puffer in `auth` und `invitemail`.
- Header-Injection: `oneLine` im Adapter plus die bestehende Ablehnung in `mail.buildMessage`.
- `rightFor`: `GET …/invites/mail` braucht `core.accounts.invite`, nicht nur Lesen (TestRightForInviteMail, 403-Test).
