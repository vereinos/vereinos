# Kern: Anmeldung mit Passkeys, serverseitige Sitzungen, Erst-Einrichtung des ersten Admins (#5, Teil 1)

## Ziel
Bisher lehnt vos-core jede Anfrage an die Mitglieder-API ab (`access.DenyAll`), weil es keine Anmeldung gibt. Nach diesem Job richtet der Betreiber beim ersten Start mit einem Einmal-Code ein Admin-Konto mit Passkey ein. Danach meldet sich der Admin im Browser an und kann zusammen mit #4 (Rollen) die Mitglieder-API nutzen. Sitzungen laufen ab und lassen sich einzeln oder alle auf einmal widerrufen.

## Umfang
**Schritt 1 – kompiliert und testet ohne #4**
- Migration `core/internal/store/migrations/0005_accounts.sql` (STRICT, jede Spalte mit Zweck-Kommentar wie 0002). Tabellen:
  - `accounts(id UUIDv4, display_name 1–64, created_at)`
  - `passkeys(credential_id BLOB PK, account_id FK ON DELETE CASCADE, public_key, sign_count, transports, created_at, last_used_at)`
  - `sessions(id UUIDv4, token_hash BLOB UNIQUE, account_id FK CASCADE, created_at, last_seen_at, expires_at)`
  - Keine optionale Verknüpfung zu einem Mitglied.
- Paket `core/internal/auth`:
  - `New(st *store.Store, log *audit.Log, opts Options) (*Service, error)`. `Options{PublicURL, FirstAccountHook func(ctx, accountID string) error, Now}`.
  - `func (s *Service) Identify(r *http.Request) (access.Principal, error)`, wortgleich mit `access.Identifier` aus #4. Prüft das Sitzungs-Cookie, Leerlauf- und Gesamtablauf und bei unsicheren Methoden den `Origin` (siehe Sicherheit). Setzt `Principal.ID` = Konto-ID. Ohne gültige Sitzung kommt `access.ErrUnauthenticated`, bei DB-Fehlern ein eingepackter Fehler.
  - `PurgeExpired(ctx) (int, error)` löscht abgelaufene Sitzungen.
  - `NewHandler(s) http.Handler` unter `Prefix = "/api/v1/auth"`.
- **Endpunkte** (alle Antworten JSON, `Cache-Control: no-store`; POST nur mit `Content-Type: application/json` und Body ≤ 16 KiB):
  - `GET /status` → `{setup_required, authenticated, account?:{id,display_name}, expires_at?}`, immer 200
  - `POST /setup/begin {code, display_name}` → WebAuthn-Erstellungsoptionen + `ceremony`; `POST /setup/finish {ceremony, credential}` legt Konto und Passkey in einer Transaktion an. Danach `FirstAccountHook`; schlägt der Hook fehl, wird das Konto wieder gelöscht und die Antwort ist 500. Anschließend wird die Sitzung gesetzt.
  - `POST /login/begin` → Anfrageoptionen + `ceremony`; `POST /login/finish {ceremony, credential}` → setzt die Sitzung
  - `POST /logout` (aktuelle Sitzung), `POST /logout-all` (alle Sitzungen des Kontos), `GET /sessions` (eigene Sitzungen: id, created_at, last_seen_at, current), `DELETE /sessions/{id}` (nur eigene)
- **Passkeys** über `github.com/go-webauthn/webauthn` (neue Abhängigkeit, Version festnageln):
  - Discoverable Credentials (`residentKey: required`), `userVerification: required`, Attestation `none`. Damit gibt es keinen Benutzernamen und keine Konten-Aufzählung.
  - WebAuthn-`user.id` = zufällige Kontokennung (keine personenbezogenen Daten).
  - Zeremonie-Zustand liegt im Speicher: ID mit 128 Bit, Gültigkeit 5 min, höchstens 1000 offene Zeremonien, einmal verwendbar.
- **Sitzungen:** Token mit 32 Byte aus `crypto/rand`. In der DB liegt nur SHA-256(Token). Leerlaufablauf 2 h, absoluter Ablauf 12 h (Konstanten). `last_seen_at` wird höchstens einmal pro Minute geschrieben. Cookie: `HttpOnly; Secure; SameSite=Strict; Path=/`, ohne Domain. Bei https heißt es `__Host-vos_session`, bei http://localhost `vos_session`.
- **Bootstrap:** Nur solange kein Konto existiert, erzeugt der Kern beim Start einen Einmal-Code (20 Zeichen Base32, gruppiert, ~100 Bit). Der Code wird einmal per `slog.Warn` auf die Konsole bzw. ins Journal geschrieben. Im Speicher liegt nur sein Hash. Er gilt 60 min und ist nach erfolgreicher Einrichtung verbraucht. Abgelaufen bedeutet: Neustart erzeugt einen neuen Code. Ab 5 Fehlversuchen ist der Code ungültig.
- **Rate-Limit** (`ratelimit.go`, Standardbibliothek): Token-Bucket je `RemoteAddr`-Host für alle POST unter `/api/v1/auth` (10/min, Burst 5) plus globales Limit (60/min). Antwort 429 mit `Retry-After`. Höchstens 10 000 Einträge, veraltete Einträge werden aufgeräumt.
- **Konfiguration:** neu `public_url` / `VOS_PUBLIC_URL`, Standard `http://localhost:8300`. Daraus kommen WebAuthn-Origin, RP-ID (Hostname) und der Cookie-Name. Zulässig ist nur `https://…` oder `http://localhost[:port]`, sonst Startfehler. IP-Adressen sind nicht zulässig (WebAuthn erlaubt keine IP als RP-ID). Doku in `docs/konfiguration.md`.
- **Prüfprotokoll** (`audit.AppendTx` in derselben Transaktion wie die Änderung, sonst `Append`): `auth.setup`, `auth.passkey_add`, `auth.login`, `auth.login_failed` (Detail `reason`), `auth.logout`, `auth.logout_all`, `auth.session_revoke`, `auth.bootstrap_locked`.
  - Schema wie in #4: Akteur `user/<konto-id>`, Ziel immer `principal/<konto-id>`, damit `ListBySubject` die Einträge für eine Auskunft nach Art. 15 findet.
  - Ohne bekanntes Konto (fehlgeschlagener Login, Bootstrap): Akteur `system/auth`, kein Ziel.
  - Keine IP-Adressen, keine Tokens.
- **main.go:**
  - `audit.New` und `auth.New` aufrufen und `server.WithAPI(auth.Prefix, …)` einhängen.
  - `purgeLoop` räumt zusätzlich abgelaufene Sitzungen und `audit.Log.Purge` auf.
  - Die Mitglieder-API bleibt in Schritt 1 auf `DenyAll`.
- **Oberfläche** `web/app`:
  - `lib/auth.ts` nutzt die native API `PublicKeyCredential.parseCreationOptionsFromJSON`/`parseRequestOptionsFromJSON`/`toJSON()`. Keine neue npm-Abhängigkeit.
  - Seiten `pages/sign-in.tsx` (Route `/anmelden`) und `pages/setup.tsx` (Route `/einrichten`).
  - Wächter in `app.tsx` über `GET /status`. Abmelden und „Überall abmelden“ im Einstellungsmenü.
  - Vite-Proxy um `/api` ergänzen.
- **Doku:** `docs/datenschutz/anmeldung.md` (Verarbeitungsverzeichnis wie `pruefprotokoll.md`).
- Testhelfer: virtueller Authenticator (ES256, Attestation `none`) in `auth/authtest`. Er nutzt das ohnehin transitiv vorhandene `fxamacker/cbor` und braucht keine weitere Abhängigkeit.

**Schritt 2 – nach Merge von #4** (Migration 0004 wird vorher gemergt; `main` in den Branch holen)
- `main.go`:
  - `roles.NewCatalog()` ohne Manifeste (nur Kern-Rechte über `access.CoreRights()`; Manifeste lädt später der Supervisor), dann `rolesSvc := roles.New(st, auditLog, cat)`.
  - `access.DenyAll{}` durch `roles.NewAuthorizer(authSvc, rolesSvc)` ersetzen.
  - `FirstAccountHook` = `rolesSvc.Assign(ctx, id, "admin")` (Systemaufruf, im Protokoll als `system/roles`).
  - Rollen-API über `server.WithAPI(roles.Prefix, roles.NewHandler(rolesSvc, authorizer))` einhängen.
  - Compile-Prüfung `var _ access.Identifier = (*auth.Service)(nil)`.
- `access.go` und `roles` bleiben unverändert. Konto-IDs (UUID) erfüllen das Principal-Muster `^[A-Za-z0-9._-]{1,64}$` aus #4.
- Ist #4 bei Abschluss von Schritt 1 nicht in `main`, endet der Job nach Schritt 1 und Schritt 2 wird ein eigener Folgejob.

## Nicht im Umfang
TOTP, Passwort-Login, E-Mail, mehrere Passkeys je Konto bzw. Passkey-Verwaltung, weitere Konten anlegen, Konto löschen, Verknüpfung Konto ↔ Mitglied, OIDC (#6), Vertrauen auf `X-Forwarded-For`, CLI-Befehle. Außerdem keine Änderungen an `access.go` und am Paket `roles`.

## Akzeptanzkriterien
1. `./scripts/check` ist grün. Die Migration 0005 läuft auf einer leeren DB und auf einer DB mit Stand 0003 bzw. 0004.
2. Leere DB: Der Start loggt genau einen Einmal-Code. `GET /api/v1/auth/status` liefert `setup_required:true`. Gibt es ein Konto, wird kein Code erzeugt und `/setup/*` antwortet 409.
3. Test mit virtuellem Authenticator: setup/begin mit gültigem Code, dann setup/finish. Ergebnis: Konto und Passkey sind angelegt, das Cookie hat `HttpOnly`, `Secure` und `SameSite=Strict`, `Identify` liefert die Konto-ID, und die Einträge `auth.setup` und `auth.passkey_add` stehen im Prüfprotokoll.
4. Falscher, abgelaufener (Uhr per `Now`) oder verbrauchter Code ergibt 401. Nach 5 Fehlversuchen ist auch der richtige Code ungültig (`auth.bootstrap_locked`). Zwei gleichzeitige setup/finish ergeben genau ein Konto.
5. Bei login/begin + finish entsteht eine neue Sitzung, `sign_count` und `last_used_at` werden aktualisiert. Eine unbekannte Credential-ID, eine falsche Signatur, eine wiederverwendete oder abgelaufene Zeremonie oder ein fremder Origin/RP-ID ergeben 401 und `auth.login_failed`.
6. `Identify`: Kein Cookie, ein unbekanntes Token, Leerlauf > 2 h oder Alter > 12 h ergeben `ErrUnauthenticated` (tabellengetriebener Test mit fester Uhr). In der DB steht nur der Hash, nie das Token.
7. Nach `POST /logout` ist dieses Token ungültig, andere Sitzungen bleiben gültig. `logout-all` macht alle Sitzungen ungültig. `DELETE /sessions/{id}` auf eine fremde Sitzung ergibt 404.
8. POST ohne `application/json` ergibt 415. Eine unsichere Methode mit fremdem `Origin` ergibt 403 bei `/api/v1/auth` und `ErrUnauthenticated` in `Identify`.
9. Der 11. POST innerhalb einer Minute von derselben Adresse ergibt 429 mit `Retry-After`.
10. `PurgeExpired` löscht nur abgelaufene Sitzungen. `purgeLoop` ruft die Bereinigung von Sitzungen und Prüfprotokoll auf.
11. `VOS_PUBLIC_URL=http://[geschwärzt]:8300` oder `ftp://…` führt zu Exit-Code 2 mit klarer Meldung.
12. vitest: Ohne Konto leitet die App auf `/einrichten` weiter, ohne Sitzung auf `/anmelden`. Der Setup-Ablauf mit gemocktem `navigator.credentials` funktioniert. Abmelden führt zurück zu `/anmelden`. Fehler werden per `aria-live` angesagt. Alle Texte sind in de und en vorhanden, es gibt keine festen Farben (bestehende Tests).
13. Schritt 2: Der Handler-Test in `core/cmd/vos-core` meldet an. Danach liefern `GET /api/v1/members` und `GET /api/v1/roles` 200, ohne Sitzung 401. Das erste Konto hat die Rolle `admin` (`HasRight(id, access.MembersWrite)` ist true). Schlägt `Assign` fehl (Fake), gibt es danach kein Konto und der Code bleibt gültig.

## Sicherheit & Datenschutz
- **CSRF**, drei Ebenen:
  - `SameSite=Strict`.
  - JSON-Pflicht: Formulare können kein `application/json` senden, und es gibt keine CORS-Header, also scheitert der Preflight.
  - `Origin`-Prüfung gegen `public_url` bei POST/PATCH/PUT/DELETE. Fehlt `Origin`, entscheidet `Sec-Fetch-Site: same-origin`; fehlen beide, wird nicht-Browser-Verkehr zugelassen (CLI später mit Token).
- **Passkey mit Benutzerverifikation** erfüllt „zweiter Faktor für Admins“: Besitz + PIN/Biometrie.
- **Datenarten:**
  - Anzeigename: vom Admin selbst gewählt, darf ein Pseudonym sein.
  - Öffentlicher Schlüssel.
  - Sitzungszeitpunkte.
  - Keine IP-Adressen und kein User-Agent in der DB oder im Log. IPs stehen nur flüchtig im Rate-Limiter-Speicher.
- **Fristen:**
  - Sitzungen werden bei Ablauf oder Widerruf gelöscht, spätestens beim täglichen Aufräumen.
  - Konten und Passkeys bleiben bis zur Löschung des Kontos (Löschung kommt später).
  - Der Bootstrap-Code wird nie gespeichert.
- **Geheimnisse:** Tokens, Codes und Challenges erscheinen nie in Logs. Einzige Ausnahme ist die eine Bootstrap-Zeile, die abläuft und nur einmal gültig ist. Die DB-Datei hat Rechte 0600 (wie bisher).
- **Modulgrenzen:** Module sehen weder `auth` noch die Sitzungs-Cookies. Für Module ist später OIDC (#6) zuständig.

## Bedienung
- `/einrichten`: Code-Feld (`autocomplete="one-time-code"`), Anzeigename und die Schaltfläche „Passkey erstellen“, mit einer kurzen Erklärung, was ein Passkey ist.
  - **Ausnahme von „Später“/„Jetzt nicht“:** Ohne diesen Schritt gibt es keinen Zugang. Ein Aufschieben würde die Instanz unbenutzbar lassen.
  - Die Regel gilt für den Einrichtungsassistenten #10.
- `/anmelden`: eine Schaltfläche „Mit Passkey anmelden“.
  - Wird die Passkey-Abfrage abgebrochen, erscheint ein verständlicher Hinweis und die Schaltfläche bleibt nutzbar.
  - Unterstützt der Browser die nötige WebAuthn-API nicht, erscheint ein Hinweis.
- Material-3-Tokens aus `web/ui`. Alle Texte als i18n-Schlüssel `auth.*` (de + en). Fokus wechselt auf die Seitenüberschrift. Alles ist per Tastatur bedienbar (WCAG 2.2 AA).

## Vorbild
- **Stockkarte** (Better Auth + Passkeys): RP-ID und Origin aus einer konfigurierten öffentlichen URL. Lehre aus Stockkarte: Secure-Cookies über http gehen still verloren. Deshalb erlauben wir http nur für localhost und lehnen alles andere beim Start ab.
- **Forgejo/Gitea und Authelia** nutzen `go-webauthn/webauthn`.

**Begründung der Abhängigkeit:**
- WebAuthn-Prüfung ist sicherheitskritisch: CBOR/COSE, clientDataJSON, rpIdHash, Flags, Zähler.
- Die Bibliothek ist der de-facto-Standard in Go, BSD-3-lizenziert und aktiv gepflegt (v0.18.x, 2026).
- Transitiv kommen hinzu: fxamacker/cbor, go-webauthn/x, golang-jwt/jwt/v5, google/go-tpm, go-viper/mapstructure, tinylib/msgp, x448/float16, golang.org/x/crypto. Die Lizenzen aller neuen Module werden im Commit aufgeführt (für die SBOM in #30).

**Verworfene Alternativen:**
- Eigene Implementierung mit der Standardbibliothek (nur ES256, Attestation none): weniger Abhängigkeiten, aber eigener Krypto-Prüfcode, den wir pflegen müssten.
- `egregors/passkey`: nur ein Wrapper um dieselbe Bibliothek.
- Externer Identity-Provider (Keycloak, Authentik): widerspricht „Kern ist OIDC-Provider“ und dem Ressourcenbudget.

## Später
- TOTP (RFC 6238, Standardbibliothek) als Rückfall-Anmeldung, Wiederherstellung und Step-up für das Web-Terminal (#21). Bis dahin gilt: Geht der einzige Passkey verloren, kommt der Admin nicht mehr hinein. Synchronisierte Passkeys verringern das Risiko.
- Wiederherstellung per Server-Befehl (`vos-core recover`).
- Mehrere Passkeys je Konto, Verwaltung und Umbenennung, Sitzungsliste in der Oberfläche, Conditional UI (Autofill).
- Weitere Konten bzw. Einladungen, Konto ↔ Mitglied.
- Konto löschen (Art. 17): ruft in derselben Operation `rolesSvc.RemovePrincipal(ctx, by, id)` auf. Den letzten Admin kann man nicht löschen (409 `last_admin` aus #4).
- Anmeldung für Mitglieder (Passwort/E-Mail), vertrauenswürdige Proxys für das Rate-Limit, Sitzungsdauern konfigurierbar machen.
