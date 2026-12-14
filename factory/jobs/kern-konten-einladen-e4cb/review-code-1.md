# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Go-Pakete, Modul-Manifeste; Web-Teil nach `pnpm install` im Ordner `web/` ebenfalls grün: Typecheck, ui 17 + app 211 Tests).

## Befunde
1. [niedrig] `web/app/src/lib/api.ts`, `web/app/src/lib/members.ts` – Der Umbau ist nicht explizit in der Spec verlangt, aber gerechtfertigt: `lib/accounts.ts` braucht dieselbe Fetch-/Timeout-/Abbruch-/Fehlerlogik wie `lib/members.ts`; ohne `apiCall` wären ~40 Zeilen dupliziert worden (Verstoß gegen „Einfachheit“ in die andere Richtung). Der Diff ist eine reine, verlustfreie Extraktion (`call()` in `members.ts` delegiert jetzt nur noch an `apiCall`), alle bisherigen Mitglieder-Tests bleiben unverändert grün, und `apiCall` behandelt zusätzlich `204` (für `DELETE /invites/{id}`), was `members.ts` nicht brauchte und nicht ändert. Kein Scope-Creep im schädlichen Sinn, aber bitte in künftigen Runden solche „Mitzieh“-Refactorings weiter so klein und so gut belegt halten wie hier (Hinweis dazu steht bereits in `build.md`).
2. [niedrig] `core/internal/auth/http_accounts.go:132` – `createInvite` liest die Session über `h.s.session(r)` erneut, obwohl der Authorizer sie für die Rechteprüfung schon einmal gelesen hat (zwei DB-Zugriffe pro Aufruf statt einem). Entspricht dem bestehenden Muster in `factors.go`, ist bei diesem Aufrufvolumen unkritisch; nur zur Kenntnis, keine Änderung nötig.

Ansonsten decken sich Code und Tests sorgfältig mit der Spec:
- Migration 0008 (FK `ON DELETE SET NULL`/`CASCADE`, UNIQUE-Indizes, STRICT, Kommentare) und `TestMigration0008Invitations` prüfen genau die in AK 1 verlangten Fälle (Doppelkonto, Löschung des Mitglieds, kaputte Formen).
- Rechte `core.accounts.read`/`core.accounts.invite` in `CoreRights()`, Autorisierungsreihenfolge (Recht → 415/413/400 → Formular → `requireFresh` → Mitgliedsprüfung) wie in den Hinweisen beschrieben und durch `TestInviteRefusals`, `TestInviteNeedsFreshConfirmation`, `TestAccountsAPIAuthorization` abgedeckt (AK 2, 4, 5).
- Token/Hash-Handling, QR-Code, Protokoll ohne Namen/Token: `TestInviteCreateAndAccept` durchsucht slog- und Audit-Ausgabe explizit nach Token, Hash und Namen (AK 3, 11).
- Ersetzen einer offenen Einladung inkl. `invite.revoke reason=replaced` und stillem Ersatz einer bereits abgelaufenen Einladung: `TestInviteReplacesOpenInvitation` (AK 6).
- Ablauf nach 7 Tagen, Bereinigung inkl. Invitations, `TestPurgeJobs` mit aktivem Mitglied: `TestInviteLifetime`, `TestPurgeJobs` (AK 8).
- Widerruf, unbekannte ID: `TestInviteRevoke` (AK 9).
- Austritt/Löschung zwischen Begin und Finish, parallele Finish-Aufrufe mit genau einem Konto: `TestInviteMemberGoneBeforeFinish`, `TestInviteConcurrentFinishCreatesOneAccount` (AK 10) – die Transaktion mit `RowsAffected`-Check auf `DELETE FROM invitations` macht das Double-Finish-Problem wasserdicht.
- Konto ohne Rolle, 403 auf Mitglieder-/Rollen-/Konten-API: `TestInvitedAccountHasNoRole` über den echten HTTP-Stack (AK 7).
- Annahme-Endpunkte (`/invite/begin`, `/invite/finish`) hängen im bestehenden `auth.NewHandler` und erben damit Rate-Limit, Origin-Prüfung (CSRF über `sameOrigin`/`session()`) und Content-Type-415 – keine eigene, parallele Sicherheitslogik nötig.
- Oberfläche: Fragment-Entfernung (`useFragmentToken`, aus `recover.tsx` ausgelagert wie in der Spec verlangt), „Link ungültig“-Zustand, Willkommenshinweis einmalig über Router-State, drei Zustände im Mitglied, `/konten` mit „forbidden“-Zustand – jeweils mit eigenen Vitest-Dateien belegt; `i18n.test` und `no-fixed-colors.test` laufen mit.
- Docs (`anmeldung.md`, `rollen.md`, `mitglieder.md`) wurden konsistent um Datenarten, Fristen, Rechtekatalog und Löschwirkung ergänzt.

Urteil: OK
