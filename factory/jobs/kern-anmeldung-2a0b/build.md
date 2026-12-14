## Runde 1
Status: FERTIG (nur Schritt 1 der Spec; Schritt 2 folgt als Sonderauftrag nach dem Merge von #4)
Commits:
- 9da2b1d core: add passkey sign-in, sessions and first-admin setup
- a32b951 web: add setup and sign-in pages with passkeys

**Wichtig – Migrationsnummer:** Die Migration liegt in diesem Branch als `core/internal/store/migrations/0004_accounts.sql`, weil 0004 (roles, #4) hier noch fehlt und die Migrationen lückenlos sein müssen. Beim Merge nach #4 wird die Datei **unverändert** in `0005_accounts.sql` umbenannt (reservierte Nummer 0005). `docs/datenschutz/anmeldung.md` nennt bereits den endgültigen Namen `0005_accounts.sql`.

Geändert:
- `core/internal/store/migrations/0004_accounts.sql` – Tabellen `accounts`, `passkeys`, `sessions` (STRICT, Zweck-Kommentar je Spalte, CASCADE auf Konto).
- `core/internal/store/migrate_test.go` – neuer Test: jede eingebettete Migration läuft auch auf einer DB mit jedem älteren Stand (leer, 0001 … 0003), inkl. `foreign_key_check`.
- `core/internal/auth/auth.go` – Service, `New`, `Options`, `Identify`, Sitzungen (Hash, Leerlauf/absolut, last_seen höchstens 1×/min), `PurgeExpired`, Logout/LogoutAll/RevokeSession, Origin-Prüfung, Cookie.
- `core/internal/auth/passkey.go` – Setup- und Login-Zeremonien mit go-webauthn, Hook mit Rücknahme, Prüfprotokoll.
- `core/internal/auth/bootstrap.go` – Einmal-Code (20 Zeichen Base32 = 100 Bit, gruppiert, nur SHA-256 im Speicher, 60 min, 5 Fehlversuche, verbrauchbar).
- `core/internal/auth/ceremony.go` – In-Memory-Zeremonien (128 Bit ID, 5 min, max. 1000, einmal verwendbar).
- `core/internal/auth/ratelimit.go` – Token-Bucket je Adresse (10/min, Burst 5) + global (60/min, Burst 30), max. 10 000 Einträge, Aufräumen.
- `core/internal/auth/http.go` – Endpunkte unter `/api/v1/auth`, JSON überall, `no-store`, 415/403/429/413.
- `core/internal/auth/authtest/authtest.go` – virtueller Authenticator (ES256, Attestation none, fxamacker/cbor).
- `core/internal/auth/*_test.go` – Tests zu allen Akzeptanzkriterien 2–10 (s. u.).
- `core/internal/config/config.go`, `config_test.go` – `public_url`/`VOS_PUBLIC_URL`, `ParsePublicURL` (https mit Hostname oder http://localhost, keine IP, kein Pfad, Standardport normalisiert).
- `core/cmd/vos-core/main.go`, `handler_test.go`, `main_test.go` – `audit.New` + `auth.New`, Mount `/api/v1/auth`, `purgeLoop` mit Jobs (Mitglieder, Sitzungen, Prüfprotokoll), Setup-Code-Logger unabhängig von `log_level`, Exit-Code-2-Test per Kindprozess; Mitglieder-API bleibt `DenyAll`.
- `go.mod`, `go.sum` – go-webauthn v0.18.2 + transitive Module (Lizenzen in der Commit-Nachricht).
- `docs/konfiguration.md` – `public_url`, Regeln, Fehlermeldung, Erste Einrichtung; `docs/datenschutz/anmeldung.md` – Verarbeitungsverzeichnis; `CONTRIBUTING.md` – `VOS_PUBLIC_URL=http://localhost:5173` für `pnpm dev`, `/api`-Proxy.
- `web/app/src/lib/auth.ts`, `lib/auth-context.tsx` – API-Aufrufe, native `parse…OptionsFromJSON`/`toJSON()`, Fehlerzuordnung, Status-Kontext.
- `web/app/src/components/auth-gate.tsx`, `auth-layout.tsx`, `text-field.tsx`, `app.tsx` – Wächter über `GET /status` (Laden/Fehler mit Retry, Weiterleitung), Layout ohne Navigation mit Fokus auf h1, M3-Textfeld.
- `web/app/src/pages/setup.tsx`, `pages/sign-in.tsx` – `/einrichten`, `/anmelden`, aria-live-Fehler, Abbrechen einer offenen Passkey-Abfrage.
- `web/app/src/components/settings-menu.tsx` – Abschnitt „Konto“: Abmelden, Überall abmelden.
- `web/app/src/locales/de.json`, `en.json` – Schlüssel `auth.*`.
- `web/app/src/auth.test.tsx`, `test/webauthn.ts`, `test/render.tsx`, `app.test.tsx`, `home.test.tsx`, `i18n.test.tsx` – neue Tests, bestehende Tests an den Wächter angepasst (fetch-Router).
- `web/app/vite.config.ts` – Proxy um `/api` ergänzt.

Prüfungen:
- `./scripts/check` mit Node 22/pnpm: grün (Go alles ok; web/ui 16, web/app 79 Tests; Typecheck ok).
- `./scripts/check` ohne Node (PATH ohne pnpm): grün, Web-Schritt übersprungen.
- `pnpm -C web install --frozen-lockfile`, `pnpm -C web build`: ok; danach Build-Ergebnis, `web/**/node_modules` und `.cache/` entfernt, `git status --ignored` sauber.
- Browser (eingebauter Browser, Kern lokal gebaut, `VOS_ADDR=127.0.0.1:18300`, `VOS_PUBLIC_URL=http://localhost:18300`, Daten im Scratchpad, Prozess danach beendet und Daten gelöscht):
  - Start ohne Konto: genau eine WARN-Zeile mit `url=…/einrichten code=…`; `/irgendwo` → `/einrichten`, Fokus auf h1, Titel „VereinOS einrichten – VereinOS“.
  - Leeres Formular → Feldfehler mit `aria-invalid`/`aria-describedby`, Sammelhinweis im aria-live-Bereich.
  - Falscher Code → 401, Hinweis + Feldfehler; Code in Kleinbuchstaben mit Leerzeichen wird akzeptiert.
  - Echte Server-Optionen von `setup/begin` und `login/begin` lassen sich im Browser mit `PublicKeyCredential.parseCreationOptionsFromJSON`/`parseRequestOptionsFromJSON` parsen (rp.id localhost, residentKey/UV required, attestation none, user.id 36 Byte); POST mit `text/plain` → 415.
  - Passkey-Abfrage im Browser-Panel öffnet keinen Dialog (kein Authenticator) – „Abbrechen“ beendet sie, Hinweis wird angesagt, Fokus zurück auf der Hauptschaltfläche.
  - Mit Konto (direkt in die Test-DB eingefügt): kein Code im Log, `/einrichten` → `/anmelden`, Fokus auf h1; Englisch + Dunkel geprüft; 375 px ohne horizontales Scrollen, Fokusring sichtbar.
  - Ein echter Passkey-Durchlauf war ohne Authenticator nicht möglich (laut Auftrag nicht nötig); abgedeckt durch die Go-Tests mit `authtest`.

Akzeptanzkriterien (Schritt 1) → Tests:
1. `./scripts/check` grün; `TestEmbeddedMigrationsUpgradeFromEveryVersion` (leer und ab 0001–0003; ab 0004 nach dem Merge automatisch mit).
2. `TestSetupCodeOnlyWithoutAccount` (genau ein Code, `setup_required`, Neustart mit Konto: kein Code, `/setup/*` 409).
3. `TestSetup` (Konto+Passkey, Cookie-Attribute inkl. Max-Age, `Identify`, `auth.setup` + `auth.passkey_add`, nur Hash in DB), `TestSetupHTTPSCookie` (`__Host-vos_session`).
4. `TestSetupCodeRejected` (falsch/leer/abgelaufen/verbraucht → 401), `TestSetupCodeExpiresWhileCeremonyOpen`, `TestSetupCodeLocksAfterFiveFailures` (`auth.bootstrap_locked`), `TestSetupConcurrentFinishCreatesOneAccount` (5 Durchläufe).
5. `TestLogin` (neue Sitzung, `sign_count`, `last_used_at`, `auth.login`), `TestLoginFailures` (unbekannte Credential-ID, fremdes User-Handle, falsche Signatur, ohne UV, fremder Origin, fremde RP-ID, wiederverwendete/abgelaufene/falsche Zeremonie, kaputte Antwort, rückläufiger Zähler → 401 + `auth.login_failed` mit `reason`).
6. `TestIdentify` (tabellengetrieben mit fester Uhr), `TestIdentifyWritesLastSeenAtMostOncePerMinute`, `TestIdentifyDatabaseError`; Hash-Prüfung in `TestSetup`.
7. `TestLogout`, `TestSessions` (fremde Sitzung → 404).
8. `TestHTTPGuards` (415, 403 bei fremdem Origin/`null`/`Sec-Fetch-Site: same-site`), `TestIdentify` (unsichere Methode fremd → `ErrUnauthenticated`).
9. `TestRateLimitThroughHandler` (11. POST → 429, `Retry-After: 6`), `TestRateLimiter*`, `TestClientKey`.
10. `TestPurgeExpired`, `TestPurgeLoop`, `TestPurgeJobs` (Mitglieder, Sitzungen, Prüfprotokoll).
11. `TestParsePublicURL`, `TestPublicURL`, `TestMainRejectsBadPublicURL` (Exit-Code 2 + Meldung für `http://[geschwärzt]:8300` und `ftp://…`).
12. vitest `auth.test.tsx` (Weiterleitungen, Setup mit gemocktem `navigator.credentials`, Abbruch, aria-live, Abmelden → `/anmelden`), `i18n.test.tsx` (de/en ohne fehlende Schlüssel inkl. neuer Seiten), bestehende Farb-/Fokustests.
13. Schritt 2 – nicht Teil dieser Runde.

Review-Punkte: – (Runde 1)

Abweichungen / Auslegungen (bitte prüfen):
- **Rate-Limit 10/min + Burst 5 vs. Kriterium 9:** Beides gleichzeitig wörtlich geht nicht (mit Burst 5 wird schon der 6. schnelle POST abgelehnt). Umgesetzt sind die Zahlen aus dem Umfang (10/min, Burst 5); der Test prüft: POST 1–5 ok, 6–11 → 429 mit `Retry-After`, also auch der 11. Bei gleichmäßig 10/min wird nie abgelehnt. Globaler Burst ist in der Spec offen → 30.
- **IPv6 je /64** statt je Einzeladresse (sonst umgeht ein einzelner Anschluss das Limit trivial). Bei voller Tabelle (10 000) wird neuen Adressen abgelehnt (fail closed).
- **Zusätzliche Spalte `passkeys.backup_eligible`:** go-webauthn verlangt beim Login, dass das BE-Flag gleich bleibt wie bei der Registrierung; ohne gespeichertes Flag würden synchronisierte Passkeys (BE=1) nie anmelden können.
- **Zusätzliche Aktion `auth.setup_reverted`** (Akteur `system/auth`, Ziel `principal/<id>`, `reason=first_account_hook`) in derselben Transaktion wie das Löschen nach fehlgeschlagenem Hook – sonst stünden `auth.setup`/`auth.passkey_add` für ein Konto im Protokoll, das es nicht gibt.
- **`Options.Logger`** zusätzlich zu `PublicURL/FirstAccountHook/Now`: Ziel der Code-Zeile (Tests, und `main` übergibt einen Logger, der Warnungen unabhängig von `log_level` ausgibt – bei `log_level=error` wäre der Code sonst nie sichtbar). Format dieser einen Zeile ist daher slog-Text (`level=WARN … code=…`).
- **`/setup/*` antwortet 409 vor allen anderen Prüfungen**, sobald ein Konto existiert (auch `setup/finish` mit unbekannter Zeremonie). Ein verbrauchter Code ohne Konto (nur nach manuellem Löschen denkbar) ergibt 401.
- **Login-Fehler nach außen einheitlich** `401 login_failed` (keine Unterscheidung unbekannte Credential vs. falsche Signatur), Grund nur im Prüfprotokoll. Setup-Fehler: `invalid_code`, `ceremony_expired`, `verification_failed` (401).
- **Rückläufiger Signaturzähler** (Clone-Warnung) → Login abgelehnt (`reason=sign_count`); synchronisierte Passkeys melden 0 und sind nicht betroffen.
- **Unbekannte Pfade/Methoden unter `/api/v1/auth`** → `404 not_found` als JSON (Catch-all statt Text-405 von ServeMux).
- **UI zusätzlich:** Schaltfläche „Abbrechen“ während einer offenen Passkey-Abfrage (im Browser-Test hing die Abfrage ohne Authenticator bis zum 5-min-Timeout); Hauptschaltfläche wird währenddessen nur `aria-disabled`, nicht `disabled`, damit der Tastaturfokus erhalten bleibt.
- Entwicklung mit Vite: Kern mit `VOS_PUBLIC_URL=http://localhost:5173` starten (dokumentiert); Oberfläche immer über `localhost`, nicht `127.0.0.1` öffnen.

Hinweise für Reviewer:
- Sicherheitskern: `auth.go` (`session`, `sameOrigin`, `hashToken`, Cookie), `passkey.go` (Reihenfolge Konto-Check → Zeremonie → Code; Transaktion mit `COUNT(*)` unter `BEGIN IMMEDIATE` gegen doppelte Einrichtung; Rücknahme bei Hook-Fehler mit `context.WithoutCancel`), `http.go` (Reihenfolge Rate-Limit → Origin → Content-Type).
- Einzige Log-Zeile mit Geheimnis: Setup-Code in `New`. Sonst keine Tokens/Codes/Challenges/IPs in Logs oder Prüfprotokoll.
- Schritt 2 (Sonderauftrag nach Merge von #4): Datei auf `0005_accounts.sql` umbenennen, `roles`-Verdrahtung in `main.go`, `var _ access.Identifier = (*auth.Service)(nil)`; der lokale Interface-Check steht in `auth_test.go`.

## Runde 2 (Schritt 2: Verdrahtung)
Status: FERTIG
Commits:
- 0737311 Merge branch 'main' into factory/kern-anmeldung-2a0b (ohne Konflikte; enthält die Umbenennung `0004_accounts.sql` → `0005_accounts.sql`, Inhalt unverändert, damit kein Commit doppelte 0004 hat)
- 5d930bc core: authorize member and role API by signed-in roles
- e7c0e70 web: announce the cancel button of a pending passkey prompt

Geändert:
- `core/internal/store/migrations/0005_accounts.sql` – umbenannt (git mv, Inhalt gleich); Migrationen 0001–0005 lückenlos, im echten Start geprüft (`migration applied version=1…5`). `TestEmbeddedMigrationsUpgradeFromEveryVersion` läuft jetzt auch ab Stand 0004. Weitere Verweise auf `0004_accounts` gab es nicht (`docs/datenschutz/anmeldung.md` nannte schon 0005).
- `core/cmd/vos-core/main.go` – neu `newCore` (Mitglieder, Prüfprotokoll, `roles.NewCatalog()` nur Kern-Rechte, `roles.New`, `auth.New` mit `FirstAccountHook` → `rolesSvc.Assign(ctx, id, roles.AdminRole)`), `newHandler(c)` mit `roles.NewAuthorizer(c.auth, c.roles)` für Mitglieder- und Rollen-API, Rollen-API unter `roles.Prefix` eingehängt; `var _ access.Identifier = (*auth.Service)(nil)`. `DenyAll` wird nicht mehr genutzt.
- `core/internal/auth/auth_test.go` – lokales `identifier`-Interface aus Schritt 1 entfernt.
- `core/cmd/vos-core/handler_test.go` – Test „ohne Sitzung 401, nichts verrät Daten“ auf alle Rollen-Endpunkte erweitert; Helfer `newTestCore` statt `newAuth`.
- `core/cmd/vos-core/wiring_test.go` (neu) – Integrationstests über den echten `newHandler` mit `authtest`-Authenticator: `TestSignedInAdminUsesMemberAndRoleAPI` (401 auf `/api/v1/members` und `/api/v1/roles` vorher; Ersteinrichtung → `HasRight(id, MembersWrite)`, `role.assign` admin von `system/roles` über `ListBySubject`; Mitglied anlegen 201 / lesen 200; Rollen auflisten, anlegen, zuweisen; admin an anderes Konto, eigene Rollen entzogen → 403 `forbidden` auf Mitglieder und Rollen; Abmelden → Cookie gelöscht, wieder 401), `TestForeignOriginIsRejected` (fremder `Origin` bzw. `Sec-Fetch-Site: cross-site` bei POST: Mitglieder/Rollen 401, `logout-all` 403, nichts angelegt, Sitzung bleibt), `TestSetupWithoutAdminRoleLeavesNoAccount` (AK 13: `Assign` scheitert → 500, keine Zeilen in accounts/passkeys/sessions/role_assignments, `setup_required` bleibt; danach klappt die Einrichtung mit demselben Code und das Konto ist admin).
- `docs/konfiguration.md` – Kasten „Einschränkung hinter einem Reverse-Proxy“ (alle Clients teilen sich ein Limit, `X-Forwarded-For` bewusst nicht ausgewertet, Abhilfe kommt mit vertrauenswürdigen Proxys; bis dahin Proxy nur aus bekannten Netzen oder eigenes Limit am Proxy); unter „Erste Einrichtung“: erstes Konto wird admin, Rücknahme bei Fehler, Empfehlung „Einrichtung abschließen, bevor VereinOS öffentlich erreichbar ist“ (Sperren des Codes mit 5 Versuchen).
- `docs/datenschutz/anmeldung.md` – „je Adresse“ präzisiert: Absenderadresse der Verbindung; hinter einem Proxy ein Zähler für alle, Client-IPs erreichen den Kern dann gar nicht.
- `docs/rollen.md`, `docs/mitglieder.md` – Hinweise „noch nicht verdrahtet“/„noch gesperrt“ durch den jetzigen Stand ersetzt (401 ohne Sitzung, 403 ohne Recht, erstes Konto admin).
- `web/app/src/pages/setup.tsx`, `pages/sign-in.tsx`, `locales/de.json`, `locales/en.json`, `auth.test.tsx` – die `aria-live="polite"`-Statuszeile (jetzt `aria-atomic`) sagt beim Start der Passkey-Abfrage auch die neue Schaltfläche an: „… Mit „Abbrechen“ neben der Schaltfläche kannst du die Abfrage beenden.“ (en entsprechend); Test prüft den Text in der Live-Region.

Prüfungen:
- `./scripts/check` mit Node 22 (`pnpm -C web install --frozen-lockfile`): grün (Go alle Pakete inkl. `roles`; web/ui 16, web/app 79 Tests; Typecheck ok).
- `./scripts/check` ohne Node/pnpm im PATH: grün, Web-Schritt übersprungen.
- Browser (Playwright-Core aus vorhandener Installation + Chromium 1243, virtueller WebAuthn-Authenticator per CDP; Kern mit `CGO_ENABLED=0` gebaut, UI per `pnpm -C web build` eingebettet; `VOS_ADDR=127.0.0.1:<freier Port>`, `VOS_PUBLIC_URL=http://localhost:<Port>`, `VOS_DATA_DIR` im Scratchpad):
  - `/` → `/einrichten`; `GET /api/v1/members` vor der Einrichtung 401.
  - Einrichtung über die Oberfläche (Code + Anzeigename + „Passkey erstellen“) → `/`; Cookie `vos_session` HttpOnly, Secure, SameSite=Strict.
  - per `fetch` aus der Seite: `GET /api/v1/members` 200, `POST /api/v1/members` (Testmitglied) 201, `GET /api/v1/roles` 200, Liste enthält 1 Mitglied.
  - `POST /api/v1/auth/logout` 200 → `GET /api/v1/members` und `/api/v1/roles` 401.
  - erneute Anmeldung über `/anmelden` mit demselben virtuellen Passkey → 200; `logout-all` → danach 401.
  - Prozess beendet, Daten, Log und Binary im Scratchpad gelöscht.

Review-Punkte (Runde 1, alle Urteil OK, nur niedrige Befunde):
- Security 1 (Rate-Limit hinter Proxy): behoben in `docs/konfiguration.md` und `docs/datenschutz/anmeldung.md`; Backlog-Eintrag „vertrauenswürdige Reverse-Proxys“ steht laut Auftrag bereits im Hauptcheckout (nicht in diesem Branch angefasst).
- Security 2 (Protokoll-Flut durch `auth.login_failed`): nicht in diesem Job, laut Review als Folgejob vertretbar – bitte im Backlog ergänzen, falls noch nicht geschehen.
- Security 3 (Sperren des Einmal-Codes): behoben, Empfehlung in `docs/konfiguration.md` (Erste Einrichtung).
- UI 1 (Erscheinen von „Abbrechen“ ansagen): behoben (Statuszeile mit `aria-live="polite"` + `aria-atomic` nennt die Schaltfläche).
- UI 2, UX 1–3: reine Beobachtungen ohne Änderungswunsch, nicht übernommen.

Hinweise für Reviewer:
- **Beobachtung im Browser:** Einrichtung, Abmelden, Anmelden (begin+finish) und „Überall abmelden“ innerhalb einer Minute sind 6 POST an `/api/v1/auth` von einer Adresse – der 6. bekam 429 (Burst 5), nach `Retry-After` ging es. Das ist spezifiziert (alle POST unter `/api/v1/auth`), zeigt aber, dass Abmelden am selben Limit hängt wie Anmeldeversuche; zusammen mit Security-Befund 1 könnte ein Folgejob Abmelden/Sitzungsverwaltung vom Login-Limit ausnehmen (die Routen brauchen ohnehin eine gültige Sitzung).
- `core/internal/access/access.go` bleibt laut Spec unverändert; sein Paketkommentar („Until both are wired, vos-core uses DenyAll“) ist damit veraltet und `DenyAll` hat keinen Nutzer mehr außer Tests – Kandidat für eine kleine Aufräumänderung außerhalb dieses Jobs.
- AK 13 „Assign schlägt fehl (Fake)“ ist ohne Testschalter im Produktionscode umgesetzt: Der Test legt in der Test-DB einen Trigger an, der `INSERT INTO role_assignments` abbricht, und läuft so durch die echte Verdrahtung aus `newCore`.
- Reihenfolge in `newCore`: `roles` vor `auth`, weil der Hook `rolesSvc` braucht; der Authorizer entsteht erst in `newHandler`.
