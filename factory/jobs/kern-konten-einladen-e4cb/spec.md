# Kern: weitere Konten einladen (#41)

## Ziel
Bisher hat VereinOS genau ein Konto, das bei der Ersteinrichtung entsteht; Kassenwart oder Schriftführerin kommen nicht hinein. Danach erzeugt die Administration für ein Mitglied einen Einladungslink (einmalig, 7 Tage gültig). Wer den Link annimmt, bekommt ein Konto mit Passkey, ist danach angemeldet und hat noch keine Rolle. Rollen vergibt die Administration anschließend über die Rollen-API.

## Umfang
- **Migration `0008_invitations.sql`** (Konventionen aus `store/doc.go`: nur hinzufügen, STRICT, Zeiten als RFC 3339 in UTC, Kommentar mit Zweck je Spalte):
  - `accounts.member_id TEXT REFERENCES members (id) ON DELETE SET NULL`, dazu `CREATE UNIQUE INDEX accounts_member ON accounts (member_id)`: höchstens ein Konto je Mitglied. Bestehende Konten behalten `NULL`.
  - Tabelle `invitations`: `id` (UUIDv4), `token_hash` (BLOB, 32 Byte, UNIQUE), `member_id` (NOT NULL, UNIQUE, `REFERENCES members ON DELETE CASCADE`), `created_at`, `expires_at`; Index auf `expires_at`. Den Einladenden speichern wir nicht, er steht im Prüfprotokoll.
- **Entscheidung: Konto mit Mitglied verknüpfen (ja).** Für Rollen ist das eine Sicherheitsfrage: Die Administration muss wissen, *wem* sie „kassenwart“ gibt. Ein selbst gewählter Anzeigename, womöglich ein Pseudonym, reicht dafür nicht (Leitplanke 2 vor 5). Gespeichert wird nur die ID, keine Kopie von Namen. Wird das Mitglied gelöscht (Löschfrist oder Art. 17), setzt der Fremdschlüssel `member_id` auf `NULL` und löscht offene Einladungen. Was mit dem Konto beim Austritt passiert, regelt der spätere Job zum Löschen von Konten. Den Kommentar „No link to a member“ in 0005 ersetzt der Kommentar in 0008.
- **Rechte** in `core/internal/access`: `core.accounts.read` (Konten und offene Einladungen lesen) und `core.accounts.invite` (Einladungen erzeugen und widerrufen); beide auch in `CoreRights()`. Die Rolle `admin` hat sie implizit. Eine Einladung vergibt keine Rolle, deshalb gibt es keine Rechteausweitung. Getrennt von einem späteren Löschrecht, weil Löschen jemandem den Zugang nimmt.
- **Paket `core/internal/auth`** (ihm gehören die Konto-Tabellen). Neue Dateien `invite.go` und `http_accounts.go`. `InviteTTL = 7 * 24h`, Pfad `InvitePath = "/einladung"`. Token und Hash wie bei `IssueRecovery` (32 Byte aus crypto/rand, gespeichert nur SHA-256), Link `<public_url>/einladung#<base64url>`, dazu ein QR-Code mit dem vorhandenen `qrCode()`. Wie `roles` liest auth von `members` nur `id` und `left_on` und importiert `members` nicht.
- **Verwaltungs-API** `auth.NewAccountsHandler(s, authz)`, eingehängt unter `/api/v1/accounts` mit `WithAPI` in `core/cmd/vos-core`. Muster wie die Mitglieder-API: zuerst das Recht (GET: `core.accounts.read`, sonst `core.accounts.invite`), dann 415, 413 und 400 sowie `no-store`.
  - `GET /api/v1/accounts` → `{"accounts":[{id, display_name, created_at, member_id|null}]}`
  - `GET /api/v1/accounts/invites` → `{"invites":[{id, member_id, created_at, expires_at}]}`, nur gültige Einladungen
  - `POST /api/v1/accounts/invites {"member_id"}` → `201 {id, member_id, created_at, expires_at, link, qr}`. Braucht eine frische Bestätigung (`requireFresh`, sonst `403 reauth_required`), weil der Link einen dauerhaften Zugang schafft. Eine offene Einladung desselben Mitglieds wird ersetzt. Fehler: `400 invalid` mit `fields.member_id` = `required`/`invalid`/`unknown_member`, `409 member_left`, `409 has_account`.
  - `DELETE /api/v1/accounts/invites/{id}` → `204`, unbekannt → `404`
- **Annahme** im bestehenden Auth-Handler, also mit Rate-Limit, Origin-Prüfung und nur JSON: `POST /api/v1/auth/invite/begin {token, display_name}` → `Begin` (neue Konto-ID, Zeremonie `kindInvite` mit dem Token-Hash), `POST /api/v1/auth/invite/finish {ceremony, credential}` → Cookie und `signedInJSON`. Bei `finish` läuft alles in einer Transaktion: Einladung löschen (`RowsAffected` = 1, sonst `ErrInvalidToken`), prüfen, ob das Mitglied noch existiert und nicht ausgetreten ist, Konto mit `member_id` anlegen, Passkey speichern, Sitzung ausstellen, protokollieren. Ein ungültiger, abgelaufener, benutzter oder widerrufener Link ergibt immer `401 invalid_token`.
- **Bereinigung:** `PurgeExpired` löscht auch abgelaufene Einladungen; der Name des Purge-Jobs wird angepasst.
- **Oberfläche** (`web/app`): `lib/accounts.ts` (API), `pages/invite.tsx` (Route `/einladung` außerhalb von `AuthGate` wie `recover.tsx`; der Fragment-Hook wird nach `lib/` ausgelagert und von beiden genutzt), `pages/accounts.tsx` (`/konten`, Eintrag in `DESTINATIONS`), Abschnitt „Zugang zur Verwaltung“ in `member-edit.tsx`, `components/invite-dialog.tsx`, Texte in `locales/de.json` und `en.json`.
- **Doku:** `docs/datenschutz/anmeldung.md` (Datenarten Einladung und Mitglieds-Verknüpfung, neue Aktionen, Betroffene), `docs/rollen.md` (Rechtekatalog), `docs/mitglieder.md` (Wirkung der Löschung auf Konto und Einladung).

## Nicht im Umfang
Konten löschen oder sperren (eigener Job; Trigger `accounts_no_delete_with_roles` bleibt unberührt). Rollen in der Oberfläche zuweisen. E-Mail-Versand. Einladungen ohne Mitglied (z. B. externe Kassenprüfer). Erstes Konto nachträglich verknüpfen. Assistent für den zweiten Faktor und Anmeldezähler (#37). CLI-Befehl.

## Akzeptanzkriterien
1. Migration 0008 läuft auf einer Datenbank mit 0007. Bestehende Konten haben `member_id = NULL`. Ein zweites Konto mit derselben `member_id` scheitert am UNIQUE-Index. Wird das Mitglied gelöscht, steht `member_id` auf `NULL` und die Einladung ist weg (Store-Test).
2. `roles.NewCatalog` enthält beide neuen Rechte. Ohne Sitzung antworten alle `/api/v1/accounts`-Pfade mit `401` (Erweiterung von `TestNewHandlerDeniesRequestsWithoutSession`), ein Konto ohne Rolle bekommt `403`.
3. `POST …/invites` liefert `201` mit einem Link der Form `<public_url>/einladung#…` und einem QR-Code. In der Datenbank steht nur der SHA-256. Das Token erscheint weder im slog-Output noch im Prüfprotokoll (Test durchsucht beide).
4. Ohne frische Bestätigung (Uhr +11 min) → `403 reauth_required`, keine Zeile, kein Protokolleintrag.
5. Unbekanntes Mitglied → `400 unknown_member`, ausgetreten → `409 member_left`, mit Konto → `409 has_account`; jeweils ohne Protokolleintrag.
6. Eine zweite Einladung für dasselbe Mitglied macht den ersten Link ungültig (`401 invalid_token` bei `begin`). Protokoll: `invite.revoke` mit `reason=replaced`, dann `invite.create`.
7. Annahme mit `authtest`: Es entsteht ein Konto mit `member_id`, Passkey und Sitzungs-Cookie, die Einladung ist gelöscht. Derselbe Link noch einmal → `401 invalid_token`. `RolesOf` des neuen Kontos ist leer, und es bekommt auf `/api/v1/members` `403`.
8. Nach 7 Tagen + 1 s → `401` bei `begin` und `finish`. `TestPurgeJobs` belegt, dass abgelaufene Einladungen gelöscht werden.
9. Widerruf → `204`, der Link ist ungültig, Protokoll `invite.revoke`. Unbekannte ID → `404`.
10. Ist das Mitglied zwischen Erzeugen und `finish` ausgetreten → `401 invalid_token`, es entsteht kein Konto. Zwei parallele `finish` mit demselben Token → genau ein Konto.
11. Prüfprotokoll: `invite.create` und `invite.revoke` (Akteur `user/<admin>`, Ziel `member/<id>`, Detail `invite=<id>`). `account.create` (Akteur `user/<neu>`, Ziel `principal/<neu>`, Details `invite`, `member`) und `auth.passkey_add`. Nirgends Anzeigenamen, Mitgliedsnamen oder Token.
12. Vitest: Die Einladungsseite entfernt das Fragment aus der Adresse, zeigt bei `401` den Zustand „Link ungültig“ und führt nach Erfolg zur Sicherheitsseite mit Hinweis. Der Abschnitt im Mitglied zeigt drei Zustände (kein Zugang, eingeladen, Konto). Die Kontenseite listet Konten und Einladungen und kann widerrufen. `i18n.test` und `no-fixed-colors.test` sind grün.
13. `./scripts/check` ist grün, `go.mod` und `package.json` sind ohne neue Abhängigkeiten.

## Sicherheit & Datenschutz
- `core.accounts.invite` legt fest, **welchem Mitglied** ein Konto gehört. Wer es missbraucht, kann ein Konto für eine fremde Person anlegen und selbst annehmen. Das ist heute ohne Rollen folgenlos, wird später aber über OIDC für Module relevant. Darum braucht das Erzeugen eine frische Bestätigung und wird protokolliert. `docs/rollen.md` empfiehlt das Recht nur für die Administration.
- Gespeichert wird nur der Hash des Tokens. Das Token steht im Fragment (kein Server-Log, kein Referer) und wird nur einmal ausgeliefert. Gültig ist es 7 Tage, einmal und widerrufbar; abgelaufene löscht die tägliche Bereinigung. Annahme-Endpunkte mit Rate-Limit; 256 Bit Zufall machen Raten aussichtslos.
- Neue Datenarten im Verarbeitungsverzeichnis: Verknüpfung Konto ↔ Mitglied (Zweck: Rollen der richtigen Person geben; Frist: bis zur Löschung von Konto oder Mitglied) und Einladung (Zweck: Kontoanlage; Frist: Annahme, Widerruf oder 7 Tage).
- Der zweite Faktor ist mit dem Passkey erfüllt (Architektur Abschnitt 3). Modulgrenzen bleiben: Module sehen weder Konten noch Einladungen. Keine IDs in Fehlertexten, keine Namen in Logs.

## Bedienung
- **Mitglied bearbeiten → „Zugang zur Verwaltung“** (nur sichtbar, wenn `GET /accounts` erlaubt ist): „Einladen“ bzw. „Neuen Link erzeugen“ und „Widerrufen“ mit Ablaufdatum, oder „Hat ein Konto: <Anzeigename>“. Bei ausgetretenen Mitgliedern ist „Einladen“ ausgeblendet und ein Hinweis erklärt den Grund. `reauth_required` öffnet den vorhandenen `reauth-dialog`.
- **Einladungsdialog:** Link in einem schreibgeschützten Feld mit „Link kopieren“, QR-Code (`QRCode`), Ablaufdatum über die Locale. Hinweis: „Der Link wird nur jetzt angezeigt. Gib ihn nur der Person selbst.“
- **`/konten`:** Liste der Konten (Anzeigename, verknüpftes Mitglied falls `core.members.read`, angelegt am) und offener Einladungen (Mitglied, gültig bis, „Widerrufen“). Bei fehlendem Recht der Zustand „forbidden“ wie bei Mitgliedern.
- **`/einladung`:** Anzeigename (Pflicht, 1–64), Hinweis, dass ein Pseudonym erlaubt ist, Knopf „Mit Passkey annehmen“, Abbrechen während der Abfrage, Hinweis „Passkeys nicht unterstützt“. Wer schon angemeldet ist, sieht „Erst abmelden“ mit einem Knopf dafür. Nach Erfolg zeigt die Sicherheitsseite einmalig (Zustand `invited`) einen Willkommenshinweis: Als Ersatz einen zweiten Passkey oder eine Authenticator-App einrichten.
- Kein „Später“/„Jetzt nicht“: Die Annahme ist wie die Einrichtung kein aufschiebbarer Assistent (Schließen genügt, der Link gilt weiter). Der Erinnerungsassistent für den zweiten Faktor kommt mit #37. Alle Texte über i18n (de und en), nur Material-3-Tokens aus `web/ui`.

## Vorbild
Eigene Wiederherstellung (`recover.go`, `recover.tsx`): Token-Erzeugung, Hash, Ablauf, Einmaligkeit in der Transaktion, Fragment entfernen. hitobito: Ein Zugang hängt an einer Person, die Rollen folgen getrennt.

## Später
Konto löschen oder sperren, auch beim Austritt (mit `RemovePrincipal`); Rollen auf `/konten` zuweisen; Einladung ohne Mitglied; erstes Konto verknüpfen; Kontodaten in der Art.-15-Auskunft des Mitglieds; E-Mail-Versand der Einladung; `vos` CLI `account invite`.
