## Runde 1
Status: FERTIG
Commits: 26f0b4a core: add guest schema, guests.invite right and ModuleVisible · 2b0aed5 core: add guest accounts, guest links and helper relations · 21b0427 core: test the guest allowlist against every registered route · e6b83bb docs: document guests and helpers; tighten guest tests

Geändert:
- `core/internal/store/migrations/0042_guests.sql` (+ `migrate_test.go`): `accounts.kind` (CHECK `guest` ⇒ `member_id IS NULL`, Trigger `accounts_kind_fixed`), `accounts.guest_ended_at`, `helper_relations`, `guest_links` (UNIQUE `account_id` wo gesetzt), `guest_link_issues` (Tageslimit), `club.guests_enabled` (0), Trigger `role_assignments_no_guest`; Spaltenkommentare mit Zweck/Frist, `member_left` = „Gast ohne Beziehung“.
- `core/internal/access`: Recht `core.guests.invite` (nicht explizit, kein Admin-Bereich), `Principal.Guest`, `ModuleVisible` + `ModuleViewer` als einzige Stelle der Sichtbarkeitsregel.
- `topbar`, `tiles`, `counters`, `notify`, `calendar`, `oidc`: nutzen `access.ModuleVisible`; Leiste ohne Zähler für Gäste; OIDC zeigt Gästen die Fehlerseite `guest_not_allowed` (403, kein Redirect, kein Code); je Stelle ein Gast-Test.
- `core/internal/roles`: `Guest`, `HasRightTx`, `SetAfterChange` (Hook in SetRights/ApplyDefinitions/DeleteRole/UnassignAs/RemovePrincipal), `400 principal: guest` vor dem Trigger.
- `core/internal/auth`: Gast-Sperre in `loadSession` (`sessionScope`), `IdentifyGuest`/`GuestIdentifier`/`currentGuest(Setup)` nur für `GuestRoutes`; `restricted()` und `factorless_logins` ohne Gäste; `createDeviceSessionTx` (einziger Aufrufer `AcceptGuestLink`); `guest-link/peek|accept` mit `in_app`; `GET/PATCH /api/v1/me` (`me.go`); `Account.Kind`, `host_count` in der Kontenliste; `Unlock` → `409 guest_without_host`; `deleteErased`, `LockLeftMembers`, `LinkMemberTx`, externe Verknüpfung nur `kind='regular'`; `IssueRecovery` lehnt Gäste ab; Sperre eines Gastgebers widerruft Links (`host_locked`/`host_leaving`) und beendet bei `member_left` die Beziehungen in derselben Transaktion; Gäste dürfen ihren letzten Passkey entfernen; `reauth/begin` ohne Passkey `409 no_passkey` statt 500.
- `core/internal/guests` (neu): Links, Beziehungen, Haupt-Gastgeber, `endRelationTx` (Invariante), Zurücksetzen, Hooks (Austritt, Löschung, Konto-Löschung, Rechteentzug), täglicher Lauf (Reparatur, Gastgeber ausgetreten, Löschung nach 7 Tagen über `auth.DeleteAccountAs`, abgelaufene Links), Benachrichtigungen (i18n de/en, Gerätename), HTTP `/api/v1/me/helpers`, `/api/v1/me/hosts`, Auskunft `core/helpers.json`.
- `core/internal/members`: `SetLeaveTx` (auch beim Import mit Austrittsdatum).
- `core/internal/club`: `guests_enabled` in GET/PUT, `SetGuestsEnabled`, Prüfprotokoll `club.guests`.
- `memberdir`, `roledir`: ohne Gäste. `records.Core`: Eintrag `helpers`. `dataexport`: `Account.Kind`, Abschnitt `helpers`, Texte.
- `core/internal/routes` (neu) + alle Muxe (`http.NewServeMux` → `routes.NewMux`, `server.WithAPI` zeichnet Mounts auf): Grundlage des Tests aus den registrierten Routen.
- `core/cmd/vos-core`: `guests_wiring.go` (Service, Hooks, API, Purge-Job), `main.go` (OIDC-Gäste, Leiste und eigene Auskunft mit `GuestIdentifier`), `recover.go` (Gast: kein Link, Hinweis; Auswahl ohne `--account` überspringt Gäste), `dataexport_wiring.go`.
- i18n: Kern (`guests.notify.*`, `oidc.error.guest_not_allowed`, Auskunft), Web (`roles.right.core_guests_invite`, `CORE_RIGHTS`).
- Doku: `docs/datenschutz/gaeste.md` (neu, Art. 13 inkl. Gerätename, Fristen, Weitergabe, Mindestalter 16), `docs/datenschutz/anmeldung.md` (zweiter Weg `createDeviceSessionTx`, Vermerk zu 931a), `docs/rollen.md`, `docs/mitglieder.md`, `docs/konzept-vereinsstruktur.md` (`core.guests.invite` in der Liste `scopable=false`).

Prüfungen: ./scripts/check – grün (Go, Fuzz, Release-Sign-Tests, Manifeste, i18n, shellcheck, Web; `# skipped 0`; vorher `cd web && pnpm install`). Richtigstellung (Runde 2): Nicht jeder Lauf war grün; `web/.../batch.test.tsx` schlug zeitweise fehl. Der Flake stammt nicht aus diesem Job (Datei unverändert) und wird in einem eigenen Job behoben (main 24f1dec „Backlog: stabilize flaky batch test“).

Review-Punkte: – (Runde 1)

Abweichungen / Entscheidungen (begründet):
- **Name ändern:** Es gab keinen Endpunkt für den Anzeigenamen. Neu `PATCH /api/v1/me {display_name}` (alle Konten, `checkDisplayName`, Prüfprotokoll `account.rename` ohne Namen) neben `GET /api/v1/me`.
- **Schalter aus beim Einlösen:** `peek`/`accept`/`POST /me/hosts` antworten `409 guests_disabled` (Spec-Abschnitt „Schalter“), geprüft vor dem Token, also ohne Orakel; die übrigen Fälle der erneuten Prüfung bleiben `401 invalid_token`.
- **Tageslimit:** eigene Tabelle `guest_link_issues` (Gastgeber + Zeitpunkt, 24 h), weil eingelöste/widerrufene Links gelöscht werden und das Prüfprotokoll eine fremde Uhr hat.
- **Grund `host_erased` bei `guest.link_revoke`** ergänzt (Löschung des Gastgebers, auch auf Antrag eines aktiven Mitglieds – kein Austritt).
- **Sperre durch die Administration:** Die Links werden vor dem Entzug der Rollen (eigene Transaktion) mit `host_locked` widerrufen, sonst stünde dort `right_revoked`; in der Sperr-Transaktion läuft der Hook noch einmal.
- **Benachrichtigung „Anmeldelink erzeugt“** geht an die *anderen* Gastgeber (Konzept: „weitere Gastgeber“); Einlösen und neuer Passkey an alle.
- **Passkey entfernen:** Gäste dürfen den letzten Passkey entfernen (ihr Rückweg ist der Link), brauchen dafür aber wie alle eine frische Passkey-Bestätigung (strenger als „keine frische Bestätigung“ im Konzept; ein gestohlenes Cookie soll den Passkey nicht entfernen können).
- **`POST /api/v1/members/self` für Gäste:** über HTTP `401` (die zentrale Sperre greift vorher); `LinkMemberTx` mit `kind='regular'` liefert auf Dienstebene `members.ErrAccountHasMember` (= 409) statt eines CHECK-Fehlers – beides getestet.
- **Routen-Test:** Die POSTs der Anmelde-API sind rate-limitiert (echte Uhr in vos-core); deshalb prüft `auth.TestGuestRoutesSignInAPI` deren registrierte Routen (Limiter aufgehoben) und `TestGuestRoutes` in `cmd/vos-core` alle übrigen Muxe (≥ 100 Fälle). Beide leiten die Fälle aus `routes.Patterns()` ab; Mounts ohne Methode werden mit allen Methoden geprüft und über eine Mux aus `auth.GuestRoutes` aufgelöst.
- **OIDC:** `ModuleVisible` wirkt nur für Gäste; für Mitglieder bleibt die Anmeldung an Modulen unverändert (sonst Verhaltensänderung außerhalb des Umfangs).
- **Kein eigener Rate-Limiter für `POST /me/hosts`:** braucht eine Sitzung, Token 256 Bit.
- **Benachrichtigungstexte** nur de/en (wie die übrigen Kern-Benachrichtigungen).

Hinweise für Reviewer:
- Zentrale Sperre: `auth.loadSession` (`sessionScope`), alle anderen Wege (Identify, CurrentSession, CheckSession, Terminal, `current`/`currentSetup`) laufen mit `regularOnly`. Freigabeliste `auth.GuestRoutes` + Tests `auth/guests_test.go`, `cmd/vos-core/guests_wiring_test.go`.
- Invariante: `guests.endRelationTx`/`lockEndedTx`; alle Wege in `guests/lifecycle_test.go` (Tabelle). Reihenfolge Haupt-Gastgeber = `(created_at, id)` sekundengenau; in Tests wird die Uhr zwischen Beziehungen weitergestellt.
- Erneute Prüfung in der Transaktion: `guests.findLinkTx` (+ `mayHost` mit `roles.HasRightTx`).
- `routes.Mux` ersetzt mechanisch `http.NewServeMux` in 28 Dateien (nur Registrierung wird mitgeschrieben).
- Nicht im Umfang (Job 2+): `/gast`-Seite, `GET /api/v1/auth/status` meldet Gäste als nicht angemeldet (nicht auf der Liste; die Oberfläche nutzt `GET /api/v1/me`).

## Runde 2
Status: FERTIG
Commits: 2564238 Merge branch 'main' into factory/gastkonten-1-2f3c; b5bdf51 auth: keep no passkey of a session ended during finish
Geändert:
- core/internal/auth/factors.go – `AddPasskeyFinish` prüft in der Einfüge-Transaktion `SELECT 1 FROM sessions WHERE id = ? AND account_id = ?` (für alle Konten) und bricht sonst mit `ErrSessionEnded` ohne Passkey ab.
- core/internal/auth/http.go – `fail` bildet `ErrSessionEnded` auf `401 unauthenticated` ab (sonst wäre es 500).
- core/internal/auth/factors_test.go – `TestAddPasskeyFinishSessionEnded` (regulär und Gast): Begin über HTTP, dann Sitzungen löschen wie beim Zurücksetzen, dann Finish → `ErrSessionEnded`, Zahl der Passkeys unverändert.
- core/internal/records/records.go – Verzeichnis „helpers“, Empfänger (de/en): weitere Gastgeber sehen den Namen des Haupt-Gastgebers und erhalten Hinweise mit dem Namen des Gastgebers, der einen Anmeldelink erzeugt hat.
- docs/datenschutz/gaeste.md – Abschnitt „Weitergabe“ entsprechend ergänzt.
- docs/mitglieder.md – Absatz „Helfer und Gäste“ sinngemäß ergänzt.
Prüfungen: ./scripts/check – grün im ersten Lauf (`# skipped 0`, „all checks passed“); kein erneuter Flake von batch.test.tsx.
Review-Punkte:
- review-security-1 Nr. 1 (Passkey nach Zurücksetzen): behoben.
- review-security-1 Nr. 2 (Verzeichnis/Art.-13-Text/mitglieder.md): behoben.
- build.md Runde 1, Aussage zu ./scripts/check: richtiggestellt (externer Flake, eigener Job).
Hinweise für Reviewer: Die Sitzungsprüfung gilt für alle Konten, nicht nur für Gäste. Der Test ruft den Dienst direkt mit der vorher gelesenen Sitzung auf, weil der Handler eine gelöschte Sitzung schon vorher mit 401 abweist; das Rennen liegt zwischen Handler-Prüfung und Transaktion.
