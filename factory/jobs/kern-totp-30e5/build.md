## Runde 1
Status: FERTIG
Commits:
- 56b5dd1 core: add TOTP, several passkeys, reauth and vos-core recover
- 2ab972c web: add security page, confirmation dialog and recovery page
- f2be038 docs: describe factors, core.key backup and access recovery
(Vorher `git merge main` = Fast-Forward auf a018bf3 mit #5 Anmeldung, ohne Konflikte.)

Geändert:
- `core/internal/store/migrations/0006_factors.sql` – neu: `totp`, `recovery_tokens` (STRICT, Zweck je Spalte), `passkeys.name` (≤ 64, Default ''), `sessions.verified_at` (bestehende Zeilen = `created_at`).
- `core/internal/auth/totp.go` – RFC 6238 (HMAC-SHA-1, 6 Stellen, 30 s, ±1 Schritt, Vergleich in konstanter Zeit ohne Frühausstieg), `otpauth`-URI mit Aussteller `VereinOS (<host>)`, Sperre je Konto im Speicher (5 Fehler / 15 min → 15 min).
- `core/internal/auth/keys.go` – `LoadKey` legt `<data_dir>/core.key` mit `O_EXCL`/0600 an, `KeyError` bei falscher Größe oder Rechten > 0600 (Unix); HKDF-SHA256 (`vereinos totp v1`) → AES-256-GCM, AAD = Konto-ID.
- `core/internal/auth/factors.go` – `Factors`, Passkey-Liste/Hinzufügen (excludeCredentials, max. 20)/Umbenennen/Entfernen (`canRemove` in der Transaktion), Reauth mit Passkey (allowCredentials = eigene) oder TOTP (atomar `UPDATE … WHERE last_step < ?`), TOTP einrichten/entfernen, QR-Bitfeld via `rsc.io/qr`.
- `core/internal/auth/recover.go` – `ListAccounts`, `IssueRecovery` (Token 32 Byte, nur SHA-256 in der DB, 30 min, ersetzt altes, `auth.recover_issued` als `system/cli`), `RecoverBegin/Finish` (eine Transaktion: Token löschen, Passkey anlegen, alle Sitzungen löschen, frische Sitzung), danach `RecoveredHook`.
- `core/internal/auth/auth.go`, `ceremony.go`, `http.go`, `http_factors.go` – `Options.Key`/`RecoveredHook`, `Session.VerifiedAt` (jede Anmeldung setzt es), neue Fehler und Codes, `PurgeExpired` löscht auch abgelaufene Tokens, `status.account.factors`, neue Endpunkte, JSON-Pflicht auch für PATCH; Ceremonies mit Art/TTL (TOTP 10 min) und `get` für wiederholbares `totp/finish`.
- `core/internal/auth/authtest/authtest.go` – `FixedID`, um einen doppelt registrierten Passkey zu testen.
- `core/cmd/vos-core/main.go` – Unterbefehl `recover`, `core.key` beim Start (KeyError → Exit 2), `RecoveredHook` = Admin vergeben, wenn kein Konto admin hat; `warnNoAdmin` über den Warn-Logger (unabhängig von `log_level`).
- `core/cmd/vos-core/recover.go`, `owner_unix.go`, `owner_windows.go` – CLI mit injizierbarer UID/Uhr: DB muss existieren (legt nichts an), Besitzer-UID = effektive UID sonst Exit 2 mit `sudo -u <besitzer> vos-core recover`, Kontoauswahl/Liste (Exit 1), Link nur auf stdout.
- Tests: `auth/totp_test.go`, `keys_test.go`, `factors_test.go` (AK 2–7, 9, 10), `store/migrate_test.go` (AK 1), `cmd/vos-core/recover_test.go` (AK 5, 8, Admin-Fall aus dem Security-Review, Start-Warnung), angepasst `handler_test.go`, `helpers_test.go`.
- `web/app/src/pages/security.tsx` – `/konto/sicherheit` mit Karten Passkeys und Authenticator-App, Umbenennen/Entfernen/Hinzufügen in `<dialog>`, letzter Passkey deaktiviert mit sichtbarer Begründung, Hinweis „verlorene Passkeys entfernen“, Hinweis nach Wiederherstellung.
- `web/app/src/components/{dialog,qr-code,reauth-dialog,totp-dialog}.tsx` – nativer `<dialog>`/`showModal()` mit Fokus auf Überschrift und zurück zum Auslöser; QR als `<svg role="img">`; `useReauth` öffnet bei 403 `reauth_required` die Bestätigung (Passkey oder Code) und wiederholt die Aktion; TOTP-Dialog in zwei Schritten.
- `web/app/src/pages/recover.tsx` – `/wiederherstellen` (außerhalb des AuthGate), liest das Fragment, entfernt es per `history.replaceState`, bei ungültigem Link der Befehl `vos-core recover`.
- `web/app/src/app.tsx`, `components/settings-menu.tsx` – je eine Route und ein Link „Sicherheit“ im Kontoabschnitt (additiv, klein).
- `web/app/src/lib/auth.ts` – API-Funktionen, PATCH/DELETE, `factors`, neue Fehlerarten.
- `web/ui/src/theme.ts`, `tokens.css` – `--vos-qr-fg/--vos-qr-bg` aus dem hellen Schema (Utilities `fill-qr-fg`, `bg-qr-bg`), auch im Dunkelmodus hell.
- `web/app/src/locales/{de,en}.json` – `auth.security.*`, `auth.recover.*`, neue `auth.error.*`.
- `web/app/src/security.test.tsx`, `i18n.test.tsx`, `test/setup.ts` (jsdom-Polyfill für `showModal`/`close`), `web/ui/src/theme.test.ts`.
- `docs/datenschutz/anmeldung.md`, `docs/konfiguration.md` („core.key und Backup“, „Zugang wiederherstellen“, Exit-Code 2), `docs/rollen.md`.

Prüfungen: `./scripts/check` – grün mit Node 22/pnpm (Go + typecheck + vitest: 17 + 102 Tests) und grün ohne `web/node_modules` („web: übersprungen“). Zusätzlich `go test -race -count=2 ./core/internal/auth/` grün (im Image `golang:1` mit cgo).

Browser-Prüfung (Kern lokal, `VOS_PUBLIC_URL=http://localhost:<port>`, Daten im Scratchpad, Playwright/Chromium mit virtuellem WebAuthn-Authenticator per CDP):
- Einrichtung → Einstellungen → Sicherheit: Fokus auf h1, „Entfernen“ beim einzigen Passkey deaktiviert.
- TOTP: QR-SVG mit jsQR dekodiert → `otpauth://totp/VereinOS%20%28localhost%29:Erika?secret=…&issuer=VereinOS%20%28localhost%29&algorithm=SHA1&digits=6&period=30`, Geheimnis im QR = angezeigter Text (4er-Gruppen); falscher Code per aria-live angesagt, selbst berechneter Code angenommen, `factors.totp=true`. Im Dunkelmodus QR weiß/dunkel und weiter dekodierbar.
- Zweiter Passkey (zweiter virtueller Authenticator) hinzugefügt, umbenannt (Fokus zurück auf Auslöser), Steuerzeichen im Namen → 400 `invalid_chars`; Abmelden und Anmelden mit dem zweiten Passkey.
- Bestätigung veraltet (verified_at in der DB zurückgesetzt): Entfernen öffnet „Bitte bestätigen“, falscher Code angesagt, Code bestätigt, Aktion wiederholt; letzter Passkey: Button deaktiviert, Begründung sichtbar, API 409 `last_passkey`; TOTP entfernen nach Bestätigung mit Passkey.
- 360 px: kein horizontales Scrollen; Escape schließt Dialog, Fokus zurück auf „Einrichten“.
- `vos-core recover` (echtes Binary) → Link nur auf stdout; im frischen Browser: Fragment aus der Adresse entfernt, neuer Passkey, Weiterleitung auf Sicherheit mit Hinweis, alte Sitzung 401, neue Sitzung frisch; derselbe Link erneut → „Dieser Link gilt nicht“ mit Befehl.
- Start-Warnung mit `log_level=error`, wenn `admin` nur einer Kennung ohne Konto gehört; `recover` meldet dann „this account becomes admin“. `core.key` mit 0644 → Exit 2 mit Meldung.

Review-Punkte: – (Runde 1). Aufträge aus dem Security-Review von #5 umgesetzt: `recover` vergibt bei „Konten, aber kein Konto mit admin“ beim Einlösen per `roles.Service.Assign` die Rolle (Test `TestRecoverMakesAdminWhenNoAccountIsAdmin`, Gegenprobe `TestRecoverKeepsRolesWhenAnAdminExists`); Start-Warnung `warnNoAdmin` (Test `TestWarnNoAdmin`, auch bei `log_level=error`).

Offen (Handtest für den Menschen, AK 12): QR-Code einer lokalen Instanz mit Aegis und mit Google oder Microsoft Authenticator scannen, erzeugten Code bestätigen lassen und prüfen, dass die App den Aussteller `VereinOS (localhost)` zeigt. Maschinell geprüft ist nur, dass jsQR den Code liest und die URI stimmt.

Hinweise für Reviewer:
- `GET /passkeys` antwortet `{"passkeys":[…]}` statt eines nackten Arrays – wie `GET /sessions` aus #5 (`{"sessions":[…]}`); die Elemente haben genau die Felder der Spec (`last_used_at` ist `null` bis zur ersten Nutzung).
- Zusätzliche Fehlercodes: 409 `too_many_passkeys`, `passkey_exists`, `totp_exists`, `no_totp` (reauth/totp ohne TOTP), 401 `totp_invalid`/`totp_replay`/`invalid_token`, 429 `totp_locked` mit `Retry-After`. Ein Replay zählt nicht als Fehlversuch für die Sperre; falsche Codes bei `totp/finish` zählen mit (gleicher Zähler je Konto).
- Wann der Admin vergeben wird: beim **Einlösen** (`RecoveredHook` nach der Transaktion), nicht beim Ausstellen, weil erst das Einlösen beweist, dass jemand das Konto übernimmt. Scheitert der Hook, ist der Passkey schon gespeichert, die Antwort ist 500 ohne Cookie; ein neuer Link vergibt die Rolle dann erneut. Zwei gleichzeitige Wiederherstellungen verschiedener Konten ohne Admin könnten beide admin werden – beide hatten lokalen Zugriff.
- Bei der Wiederherstellung gilt das Limit von 20 Passkeys bewusst nicht (Notfallweg); `passkey_exists` falls das Gerät schon einen Passkey des Kontos hat.
- `PATCH` unter `/api/v1/auth` verlangt jetzt wie POST `Content-Type: application/json` (415 sonst).
- `canRemove` zählt nur Passkeys; die Stelle ist für „letzter Faktor“ (#37/#6) vorbereitet.
- Das IP-Rate-Limit aus #5 (Burst 5, dann 1 POST/6 s) gilt für alle neuen POSTs. Im Browser-Skript musste ich zwischen den Abschnitten warten; ein Mensch, der zügig TOTP einrichtet und gleich danach einen Passkey hinzufügt, kann `429` sehen (Meldung „Zu viele Versuche …“ erscheint im offenen Dialog). Nicht geändert, weil das Limit Teil von #5 ist – ggf. Folgeaufgabe, angemeldete Verwaltungs-POSTs anders zu begrenzen.
- Der jsdom-Polyfill für `<dialog>` steht nur in `test/setup.ts`.

## Runde 2
Status: FERTIG
Commits:
- 1285e82 core: reserve TOTP tries so concurrent requests cannot skip the lock
- 17a1e95 web: larger QR code, say how long a confirmation lasts
- 1abd1c2 Merge branch 'main' into factory/kern-totp-30e5
- 2dc2a8e web: use PageHeading on the security page

Geändert:
- `core/internal/auth/totp.go` – `totpLimiter` mit Reservierung: `attempt(id, now)` lehnt unter `l.mu` ab, wenn das Konto gesperrt ist oder `Fehlversuche im Fenster + laufende Versuche ≥ 5`, sonst `inflight++`; `done(id, now, outcome)` bucht um: `totpFailed` zählt (5. sperrt 15 min), `totpSucceeded` vergisst die Fehlversuche, `totpReleased` (Replay, kein TOTP, nicht entschlüsselbar, DB-Fehler, `totp_exists`) gibt nur den Platz frei. `isLocked`/`fail`/`succeed` entfallen.
- `core/internal/auth/factors.go` – `ReauthTOTP` und `TOTPFinish` reservieren vor jeder Prüfung und beenden den Versuch per `defer` auf jedem Rückweg (kein Leck bei frühem `return`). Zähler bleibt je Konto (Schlüssel `AccountID`), gemeinsam für beide Pfade. „TOTP entfernen“ prüft keinen Code (nur `requireFresh`, Bestätigung läuft über `reauth/totp` bzw. Passkey) – damit sind alle Pfade erfasst, die einen Code auswerten.
- `core/internal/auth/totp_test.go` – `TestTOTPLimiter` auf `attempt`/`done` umgestellt; neu `TestTOTPLimiterReservesTries` (20 Reservierungen → genau 5; anderes Konto unberührt; Freigabe gibt Platz frei; 3 Fehler + 2 laufend → 6. abgelehnt; Erfolg setzt zurück).
- `core/internal/auth/factors_test.go` – neu `TestTOTPLockoutConcurrent`: (a) 24 gleichzeitige falsche Codes über 3 Sitzungen desselben Kontos → genau 5 × 401 `totp_invalid`, 19 × 429 `totp_locked`, danach richtiger Code aus jeder Sitzung 429; (b) 5 Runden mit 23 falschen + 1 richtigem Code an wechselnder Position über 2 Sitzungen → richtiger Code 429 nur nach genau 5 ausgewerteten falschen, 200 nur mit ≤ 4 falschen davor (+ ≤ 5 nach dem Zurücksetzen); (c) 24 gleichzeitige `totp/finish` aus 2 Sitzungen → genau 5 ausgewertet; (d) deterministisch: 5 Versuche „in flight“ → richtiger Code 429, nach Freigabe 200, nach 5 Fehlschlägen gesperrt.
- `web/app/src/components/qr-code.tsx` – `size-56` → `size-64` (256 px; `max-w-full` bleibt, passt bei 360 px in den Dialog: 280 px Innenbreite).
- `web/app/src/components/reauth-dialog.tsx`, `locales/{de,en}.json` – Satz `auth.security.reauth.validity` „Die Bestätigung gilt 10 Minuten. Danach fragen wir bei solchen Änderungen wieder nach.“ (= `ReauthWindow`); `security.test.tsx` prüft ihn.
- Merge `main` (#11 Mitgliederliste): Konflikt nur in `web/app/src/app.tsx` – Routen `/mitglieder`, `/mitglieder/neu`, `/mitglieder/:id` aus main und `SECURITY_PATH` dieses Jobs behalten (Imports beider Seiten). `app-shell.tsx`, `navigation.tsx`, `destinations.ts`, Locales automatisch gemergt.
- `web/app/src/pages/security.tsx` – nach dem Merge auf main's `PageHeading` umgestellt (gleiches Verhalten: h1 fokussiert, Titel „Sicherheit – VereinOS“, setzt den Titel beim Verlassen zurück); bestehende Tests decken Fokus und Titel ab.

Prüfungen: `./scripts/check` – grün mit Node 22/pnpm (Go + typecheck + vitest: 17 + 182 Tests nach dem Merge) und grün ohne `node_modules` („web: übersprungen“). `go test -race -count=3 ./core/internal/auth/` (vor dem Merge) und `-count=2` (nach dem Merge) grün im Image `golang:1` mit cgo. Gegenprobe: Mit einer Sperre, die laufende Versuche nicht mitzählt, schlagen (a), (b) und (d) von `TestTOTPLockoutConcurrent` fehl (danach zurückgesetzt).

Review-Punkte:
- Security [mittel] TOTP-Sperre nicht atomar – behoben wie vorgeschlagen (Reservierung unter `l.mu`, Umbuchung nach Ergebnis), für `reauth/totp` und `totp/finish`; Regressionstest mit 24 parallelen Anfragen.
- Security: Sperre je Konto über mehrere Sitzungen – geprüft und getestet (Sitzungen rotieren in (a)–(c)).
- UI [niedrig] QR größer – übernommen (256 px).
- UX [niedrig] Bestätigung „wann“ – übernommen (Satz zur Gültigkeit von 10 Minuten).

Hinweise für Reviewer:
- Ein Versuch, der nur abgelehnt wird, weil 5 andere gerade laufen (Konto noch nicht gesperrt), bekommt ebenfalls 429 `totp_locked` mit `Retry-After: 900`. Das betrifft nur gleichzeitige Anfragen desselben Kontos (Angriff oder Doppelklick in mehreren Tabs); ein eigener Fehlercode dafür schien mir nicht nötig.
- Ein Erfolg setzt den Zähler wie bisher zurück; wer den richtigen Code hat, ist ohnehin durch. Deshalb erlaubt Test (b) bei einem 200 bis zu 9 ausgewertete falsche Codes (≤ 4 davor, ≤ 5 danach).
- Ein nicht entschlüsselbares Geheimnis (fremde `core.key`) zählt wie in Runde 1 nicht als Fehlversuch.
- Geprüft, nicht geändert: Der Einmal-Code der Einrichtung (#5, `bootstrap.go`) prüft und zählt bereits unter einem Mutex, dort gibt es das Problem nicht.

## Runde 3
Status: FERTIG
Commits:
- c501c75 web: neutral code-lock text, show and guard checking state

Geändert:
- `web/app/src/locales/{de,en}.json` – `auth.error.codeLocked` neutral: „Gerade gab es zu viele Versuche mit Codes. Bitte warte 15 Minuten oder bestätige mit deinem Passkey.“ / „There were too many attempts with codes just now. Please wait 15 minutes or confirm with your passkey.“ Neu `auth.security.totp.codeLocked` für die Einrichtung („… Bitte warte 15 Minuten und richte die App dann erneut ein.“), weil dort kein Passkey hilft und die Einrichtung (10 min) beim Warten abläuft. Neu `auth.security.checking` „Wird geprüft …“ / „Checking …“.
- `web/app/src/components/checking.tsx` – neuer Button-Inhalt für den Prüfzustand (Lucide `LoaderCircle`, dreht nur bei `motion-safe`, plus Text).
- `web/app/src/components/reauth-dialog.tsx` – `busy` ist jetzt `'passkey' | 'code' | null`; Schutz gegen Doppelklick über `useRef` (`inFlight`), nicht mehr über den State, der erst nach dem Rendern im Handler ankommt. Der ausgelöste Button zeigt „Wird geprüft …“, beide Buttons `aria-disabled` (kein `disabled`, Fokus bleibt), der jeweils andere zusätzlich `opacity-38`; `aria-live="polite"` (sr-only) sagt „Wird geprüft …“ an.
- `web/app/src/components/totp-dialog.tsx` – derselbe Ref-Schutz und Prüfzustand am „Bestätigen“-Button; `codeLocked` zeigt den Einrichtungstext.
- `web/app/src/security.test.tsx` – zwei neue Tests: (1) Bestätigen-Dialog: zwei Klicks im selben `act` (vor dem nächsten Rendern) → genau 1 `POST reauth/totp`; Button zeigt „Wird geprüft …“, `aria-disabled="true"`, nicht `disabled`, behält den Fokus; Passkey-Button ebenfalls gesperrt; Live-Region polite; weitere Klicks auf beide Buttons senden nichts; Antwort 429 `totp_locked` → neuer Text ohne „falsch“, Button wieder normal, Fokus bleibt. (2) Einrichtung: dasselbe für `totp/finish`, 429 → Einrichtungstext.

Prüfungen: `./scripts/check` – grün mit Node 22/pnpm (Go + typecheck + vitest: 17 + 185 Tests) und grün ohne `node_modules` („web: übersprungen“). Gegenprobe: mit dem alten Schutz `if (busy) return` schlagen beide neuen Tests fehl (danach zurückgesetzt). `node_modules` und `.cache` entfernt, `git status --short --ignored` leer. Kern (Sperrlogik) unverändert.

Review-Punkte:
- UX [mittel] `codeLocked` unterstellt falsche Codes – behoben: neutraler Text mit Handlungsanweisung (de/en); in der Einrichtung eigener Text ohne Passkey-Hinweis.
- UX [niedrig] Doppelklick/Feedback – behoben: Ref-Schutz gegen schnellen Doppelklick, sichtbarer Zustand „Wird geprüft …“ am Button, Ansage per `aria-live="polite"`; `aria-disabled` bleibt bewusst statt `disabled`, damit der Fokus erhalten bleibt (wie `member-form.tsx`).

Hinweise für Reviewer:
- Der Kommentar/Fehlertext von `ErrTOTPLocked` in `core/internal/auth/auth.go` („too many wrong codes“) ist nur intern und wurde wegen der Vorgabe „Kern nicht ändern“ nicht angepasst.
- Die Button-Breite ändert sich während der Prüfung mit dem Text; bei 360 px bleiben die Buttons umbrechend (`flex-wrap`) bzw. `self-start`.
