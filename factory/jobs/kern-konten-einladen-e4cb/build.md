## Runde 1
Status: FERTIG
Commits: b79e8f9 core: invite further accounts for members (#41)
Geändert:
- `core/internal/store/migrations/0008_invitations.sql` – `accounts.member_id` (FK auf `members`, `ON DELETE SET NULL`, UNIQUE-Index `accounts_member`) und Tabelle `invitations` (UUID, `token_hash` 32 Byte UNIQUE, `member_id` NOT NULL UNIQUE mit `ON DELETE CASCADE`, Zeiten, Index auf `expires_at`); Kommentar ersetzt „No link to a member“ aus 0005.
- `core/internal/store/migrate_test.go` – `TestMigration0008Invitations` (AK 1: 0007 → 0008 mit Konto, `member_id` NULL, zweites Konto mit derselben `member_id` scheitert, Mitglied löschen → `member_id` NULL und Einladung weg, CHECKs).
- `core/internal/access/access.go` (+Test) – Rechte `core.accounts.read`, `core.accounts.invite`, beide in `CoreRights()`.
- `core/internal/roles/catalog_test.go`, `http_test.go` – Katalog enthält die neuen Rechte (AK 2), Anzahl im Rechte-Endpunkt angepasst.
- `core/internal/auth/invite.go` – `InviteTTL`, `InvitePath`, `Accounts`, `ListInvites` (nur gültige), `CreateInvite` (Form prüfen → `requireFresh` → in einer Transaktion Mitglied/Austritt/Konto prüfen, offene Einladung ersetzen mit `invite.revoke reason=replaced`, `invite.create`; Link `<public_url>/einladung#<token>` + `qrCode`), `RevokeInvite`, `InviteBegin`/`InviteFinish` (Zeremonie `kindInvite` mit Token-Hash; Finish in einer Transaktion: Einladung löschen mit RowsAffected = 1, Mitglied vorhanden und nicht ausgetreten, Konto mit `member_id`, Passkey, Sitzung, `account.create` + `auth.passkey_add`). Liest von `members` nur `id` und `left_on`.
- `core/internal/auth/http_accounts.go` – `NewAccountsHandler(s, authz)` unter `/api/v1/accounts`: zuerst Recht (GET/HEAD `read`, sonst `invite`), dann 415/413/400, `no-store`; 201/204/404/409/403 `reauth_required` wie in der Spec.
- `core/internal/auth/http.go`, `http_factors.go` – `POST /api/v1/auth/invite/begin|finish` im bestehenden Handler (Rate-Limit, Origin, nur JSON).
- `core/internal/auth/auth.go`, `recover.go`, `ceremony.go` – `Account.MemberID`, gemeinsames `scanAccount`; `PurgeExpired` löscht abgelaufene Einladungen; `ErrInvalidToken` gilt für Wiederherstellung und Einladung.
- `core/internal/auth/invite_test.go`, `helpers_test.go` – Tests zu AK 3–11 (Details unten); `send` erlaubt Anfragen an einen zweiten Handler.
- `core/cmd/vos-core/main.go` – Konten-API mit `WithAPI` eingehängt, Purge-Job heißt „sessions, recovery tokens and invitations“.
- `core/cmd/vos-core/handler_test.go` – alle `/api/v1/accounts`-Pfade ohne Sitzung 401 (AK 2), `TestPurgeJobs` mit abgelaufener Einladung eines aktiven Mitglieds (AK 8).
- `core/cmd/vos-core/wiring_test.go` – `TestInvitedAccountHasNoRole` über den echten Handler mit Rollen (AK 7: `RolesOf` leer, 403 auf Mitglieder-, Rollen- und Konten-API; nach Rollenvergabe Zugriff).
- `web/app/src/lib/api.ts` – gemeinsames `apiCall` (aus `members.ts` herausgelöst, kann jetzt 204); `lib/members.ts` nutzt es.
- `web/app/src/lib/accounts.ts` – Konten-API; `lib/auth.ts` – `acceptInvite`; `lib/fragment-token.ts` – Fragment-Hook aus `recover.tsx`, von beiden Seiten genutzt.
- `web/app/src/pages/invite.tsx` – `/einladung` außerhalb von `AuthGate`: Anzeigename (Pflicht, Hinweis Pseudonym), „Mit Passkey annehmen“, Abbrechen, „Passkeys nicht unterstützt“, „Link ungültig“, angemeldet → „Erst abmelden“.
- `web/app/src/pages/security.tsx` – Zustand `invited`: Willkommenshinweis einmalig (Router-Zustand wird danach entfernt).
- `web/app/src/pages/accounts.tsx` – `/konten` (Eintrag in `DESTINATIONS`): Konten und offene Einladungen, Namen nur mit `core.members.read`, Widerrufen, Zustand „forbidden“.
- `web/app/src/pages/member-edit.tsx` – Abschnitt „Zugang zur Verwaltung“ (nur bei erlaubtem `GET /accounts`): kein Zugang / eingeladen / Konto, Hinweis bei Ausgetretenen, `reauth_required` über `useReauth`.
- `web/app/src/components/invite-dialog.tsx` – Link schreibgeschützt + „Link kopieren“, `QRCode`, Ablauf über die Locale, Hinweis „nur jetzt“.
- `web/app/src/locales/de.json`, `en.json` – alle neuen Texte; Tests `pages/invite.test.tsx`, `pages/member-access.test.tsx`, `pages/accounts.test.tsx`, Erweiterung `i18n.test.tsx`.
- `docs/datenschutz/anmeldung.md`, `docs/rollen.md`, `docs/mitglieder.md` – Datenarten, Aktionen, Betroffene, Ablauf; Rechtekatalog mit Empfehlung; Wirkung der Löschung.

Prüfungen: ./scripts/check – grün (Go alle Pakete, Manifeste, Web: Typecheck, ui 17 + app 211 Tests). Ohne neue Abhängigkeiten in `go.mod`/`package.json`.

Akzeptanzkriterien → Tests:
1. `TestMigration0008Invitations`
2. `TestNewCatalogCoreOnly`/`WithImkerei`, `TestNewHandlerDeniesRequestsWithoutSession` (10 neue Pfade), `TestAccountsAPIAuthorization` (401/403/404, `no-store`, fremder Origin), `TestInvitedAccountHasNoRole`
3. `TestInviteCreateAndAccept` (Link, QR, nur SHA-256 in der DB, Token/Namen weder im slog-Output noch im Prüfprotokoll)
4. `TestInviteNeedsFreshConfirmation` (Uhr +11 min → 403, keine Zeile, kein Eintrag)
5. `TestInviteRefusals` (required/invalid/unknown_member, member_left, has_account, 415/413/400; keine Einträge; Austritt in der Zukunft ist erlaubt)
6. `TestInviteReplacesOpenInvitation` (alter Link 401, Reihenfolge create → revoke replaced → create; abgelaufene Einladung wird ohne Eintrag ersetzt)
7. `TestInviteCreateAndAccept`, `TestInvitedAccountHasNoRole`
8. `TestInviteLifetime` (7 Tage + 1 s → 401 bei begin und finish, Liste leer, Purge), `TestPurgeJobs`
9. `TestInviteRevoke`
10. `TestInviteMemberGoneBeforeFinish` (ausgetreten und gelöscht), `TestInviteConcurrentFinishCreatesOneAccount` (4 parallele finish → genau ein 200)
11. Einträge in `TestInviteCreateAndAccept`, `…Replaces…`, `…Revoke`
12. Vitest wie oben; `i18n.test` und `no-fixed-colors.test` grün
13. `./scripts/check` grün

Browser-Prüfung (Kern mit `CGO_ENABLED=0` gebaut, UI per `pnpm build` eingebettet, `VOS_ADDR=127.0.0.1:8391`, `VOS_PUBLIC_URL=http://localhost:8391`, `VOS_DATA_DIR` im Scratchpad; Playwright-core + Chromium 1243 mit virtuellen CTAP2-Authenticatoren per CDP, je Person ein eigener Kontext):
- Einrichtung → Mitglied anlegen → Mitgliedsseite „Kein Zugang zur Verwaltung.“ → „Einladen“ (Sitzung frisch nach Einrichtung) → Dialog mit Link `http://localhost:8391/einladung#…`, QR-Code, „Gültig bis 29.10.2026, 15:34.“ → „Fertig“ → „Eingeladen. Der Link gilt bis …“ mit „Neuen Link erzeugen“/„Widerrufen“.
- Ausgetretenes Mitglied: kein „Einladen“, Hinweis sichtbar.
- Zweiter Browser (360 px): Link geöffnet, Fragment aus der Adresse entfernt, kein waagerechter Überlauf; leerer Name → Fehler; „Kassenwart“ + Passkey → `/konto/sicherheit` mit Willkommenshinweis, nach Reload weg; Status angemeldet als Kassenwart, Cookie HttpOnly/SameSite=Strict; `GET /api/v1/members` 403, `/konten` zeigt „Keine Berechtigung“.
- Derselbe Link in einem dritten Browser → „Dieser Einladungslink gilt nicht (mehr)“. Angemeldete Person öffnet Link → „Erst abmelden“.
- Admin: Mitgliedsseite „Hat ein Konto: Kassenwart“; `/konten` (hell und dunkel) mit „Mit keinem Mitglied verknüpft“ und „Mitglied: Kasse, Klaus“; weitere Einladung über `/konten` widerrufen → „Einladung widerrufen.“, Prüfprotokoll in der DB: `invite.create`, `account.create` (Details `invite`, `member`), `auth.passkey_add`, `invite.revoke` – ohne Namen oder Token. Dialog bei 360 px ohne Überlauf. Server-Log ohne Token.
- Danach Prozess beendet, Scratchpad-Daten, `node_modules`, `core/internal/webui/static` (außer `.gitkeep`) und `.cache` entfernt.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Reihenfolge bei `POST /invites`: Recht → 415/413/400 (Body) → Form von `member_id` (`required`/`invalid`) → frische Bestätigung (403) → Mitglied (`unknown_member`/`member_left`/`has_account`). Ein Unberechtigter erfährt so nichts über Mitglieder; ein Berechtigter mit veralteter Sitzung bestätigt erst und erfährt dann den Grund.
- `InviteBegin` prüft das Token vor dem Anzeigenamen, damit ein ungültiger Link sofort als solcher erkannt wird; Austritt, Konto und Ablauf ergeben dort wie in `finish` immer `401 invalid_token`.
- Widerruf und Liste betrachten nur gültige Einladungen; abgelaufene sind `404` und gehen mit der Bereinigung. Eine abgelaufene Einladung desselben Mitglieds wird beim Neuerzeugen ohne `invite.revoke` gelöscht (wie die Bereinigung, die auch nicht protokolliert).
- `invite.revoke` beim manuellen Widerruf hat keinen `reason`, beim Ersetzen `reason=replaced`.
- Konten- und Einladungslisten sind nach `created_at, rowid` sortiert, damit Konten derselben Sekunde in Anlagereihenfolge stehen.
- Der Willkommenshinweis nach der Annahme wird beim Anzeigen aus dem Router-Zustand entfernt („einmalig“); beim bestehenden `recovered`-Hinweis habe ich das Verhalten nicht geändert.
- `lib/api.ts` ist aus `lib/members.ts` herausgelöst, damit Mitglieder- und Konten-API dieselbe Fehler-, Zeitlimit- und Abbruchbehandlung haben; Verhalten der Mitglieder-API unverändert (alle bisherigen Tests grün).
- Neuer Navigationseintrag „Konten“ ist für alle sichtbar (wie „Mitglieder“); ohne Recht zeigt die Seite „forbidden“.
- `Link kopieren` nutzt `navigator.clipboard` (nur über https/localhost); bei Fehlern erscheint ein Hinweis, das Feld ist markierbar.
