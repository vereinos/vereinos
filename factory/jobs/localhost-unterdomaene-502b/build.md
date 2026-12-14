## Runde 1
Status: FERTIG
Commits: e6326a7 config: allow public_url http://<name>.localhost
Geändert:
- `core/internal/config/config.go`: `ParsePublicURL` lässt bei `http` neben `localhost` auch `<labels>.localhost` zu (Labels über `validHostName`, damit `-x.localhost`, `a..localhost`, `verein.localhost.` abgelehnt); Fehlermeldungen und Doc-Kommentar nennen `http://<name>.localhost`. ACME-Regel unverändert.
- `core/internal/config/config_test.go`: `TestParsePublicURL` um alle Fälle aus AK 1/2 (plus `.localhost`, abschließender Punkt) erweitert; `TestPublicURL` lädt `VOS_PUBLIC_URL=http://verein.localhost:8300`.
- `core/internal/config/tls_test.go`: `tls "acme"` mit `https://verein.localhost` und `http://verein.localhost` abgelehnt, `tls "off"` mit `http://verein.localhost:8300` gültig (AK 3).
- `core/internal/ingress/hosts_test.go`: `ModuleURL`-Fall und neuer `TestHostsLocalhostSubdomain` (Hosts + `HostAllowed`, `<label>.localhost` und `localhost` nicht erlaubt) (AK 4).
- `core/internal/auth/auth_test.go`: `TestSetupLocalhostSubdomain` – RP-ID `verein.localhost`, Cookie `vos_session` Secure/HttpOnly/Strict, `sameOrigin`-Tabelle (AK 5).
- `core/internal/topbar/topbar_test.go`: `TestCORSLocalhostSubdomain` – Modul-Origin gespiegelt mit Credentials, `imkerei-x.localhost` und Kern-Origin ohne CORS (AK 6).
- `core/cmd/vos-core/oidc_client_test.go`: neuer tabellengetriebener `TestResolveRedirectURIs` mit den zwei Fällen aus der Spec plus zwei Kontrollfällen (AK 7).
- `packaging/install.sh`: `http://*.localhost` und `http://*.localhost:*` wie `http://localhost*` behandelt; `packaging/nextsteps_test.go` führt den `--domain`-Block mit Fake-`vos-core` aus (AK 8).
- Doku: `docs/konfiguration.md` (Tabelle, Cookie-Absatz, Zulässig-Liste, neuer Abschnitt „Site und Sitzungs-Cookie“ mit Passkey-Warnung und Verweis auf `vos-core recover`), `docs/abnahme-debian-vm.md` (Empfehlung `verein.localhost`, Variante 8301, manueller Prüfablauf Modul-Leiste = AK 9), `docs/installation.md` (Absatz „Lokaler Test in einer VM“), `docs/ingress.md` (Z. 3/55/139/228), `docs/module-anmeldung.md` (Site-Absatz, damit er nicht widerspricht).
Prüfungen: ./scripts/check – grün (inkl. web nach `pnpm install`, `# skipped 0`)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `docs/installation.md` Z. 388 ist ein datiertes Abnahmeprotokoll (2026-10-26, `public_url` `http://localhost:8301`); historische Befunde habe ich nicht umgeschrieben, die Empfehlung steht stattdessen im neuen Absatz nach Z. 95.
- Keine Logikänderung in ingress, auth, topbar, OIDC – nur Tests, wie in der Spec erwartet; sie liefen ohne Anpassung grün.
- `install.sh` nutzt bewusst `http://*.localhost | http://*.localhost:*` statt `http://*.localhost*`, damit z. B. `http://x.localhost.example` nicht passt (kommt nach der Kern-Validierung ohnehin nicht vor).
- AK 9 (manueller Ablauf in der VM) ist dokumentiert, aber nicht ausgeführt.

## Runde 2
Status: FERTIG
Commits: a544568 auth: use __Host- cookie names on localhost too
Geändert:
- `core/internal/auth/auth.go`: Sitzungs-Cookie heißt immer `__Host-vos_session` (Felder `secure`/`cookieName` und Schaltung an `u.Scheme == "https"` entfernt, alle zulässigen `public_url` sind sichere Kontexte); neues `singleCookie`: mehr als ein Cookie mit dem Namen gilt als keins → Anfrage abgemeldet.
- `core/internal/auth/external.go`, `http_external.go`: Bind-Cookie immer `__Host-vos_external`, Callback liest es über `singleCookie` (doppelt → keine Bindung → `external_failed`).
- `core/internal/auth/auth_test.go`: `TestSetupHTTPSCookie` → tabellengetriebenes `TestSetupCookie` (https, `http://localhost`, `http://verein.localhost`: Name, Secure, HttpOnly, Strict, Path=/, kein Domain); `TestSetupLocalhostSubdomain` erwartet `__Host-vos_session`; neues `TestSessionCookieDuplicate` (echtes + untergeschobenes in beiden Reihenfolgen, doppelt, Altname `vos_session` → abgemeldet).
- `core/internal/auth/external_test.go`: Fall „two cookies“ in `TestExternalCallbackRejects`; übrige Auth-Tests und `core/cmd/vos-core/wiring_test.go` auf den neuen Namen.
- `docs/konfiguration.md` (Z. 86): Cookie immer `__Host-`, Schutz vor untergeschobenen Cookies, Doppel-Cookie = abgemeldet, Hinweis: nach Update von ≤ 2026.11.2 unter `http://localhost` einmal neu anmelden.
- `docs/ingress.md` (Z. 141, 228): Kern-Cookies auch lokal mit `__Host-`; Entwicklungs-Absatz entsprechend umgeschrieben.
Prüfungen: ./scripts/check – grün (`# skipped 0`); ./scripts/browsercheck --core – grün (80/80, 112 Tests, Kern unter `http://localhost:8300`, d. h. Chromium nimmt `__Host-` mit Secure auf bare `http://localhost` an; Bericht `.cache/browsercheck/20261116T135209Z`).
Review-Punkte:
- Security [mittel] `__Host-` nur bei https: behoben, für alle Modi (auch bare `http://localhost`, im Browser bestätigt) – einfacher als eine Sonderregel nur für `*.localhost`.
- Security „Alternativ, schwächer“ Doppel-Cookie: zusätzlich umgesetzt (Sitzung und Bind-Cookie), mit Tests.
- Code-Review: keine Befunde.
Hinweise für Reviewer:
- Zusätzlich einmal `browsercheck --core` mit dem Kern unter `http://verein.localhost:8300` (Skript nur lokal geändert, nicht committet): 76/80 grün, Einrichtung mit Passkey und alle Kern-Seiten unter `verein.localhost` funktionieren, der Browser schickt `__Host-vos_session`. Rot war nur `core/ki-anwendungen` in allen 4 Projekten: Playwrights `route.fetch` läuft in Node und löst `verein.localhost` nicht auf (`getaddrinfo EAI_AGAIN`) – ein Artefakt des Prüfaufbaus, kein Kernfehler. Deshalb bleibt der Testkern auf `http://localhost:8300`; die Topbar im Modul unter `verein.localhost` bleibt Teil der manuellen VM-Abnahme (AK 9).
- Nur Chromium geprüft (Prüfaufbau hat kein Firefox); Firefox behandelt `localhost`/`*.localhost` ebenfalls als potenziell vertrauenswürdig.
- Mögliche Folge (nicht in diesem Job): Das Imkerei-Modul (`modules/imkerei/internal/session`) wählt sein Cookie-Präfix nach Schema; unter `http://<name>.localhost` ist dessen Sitzung damit weiter für Cookie-Tossing durch andere Module angreifbar (in `docs/ingress.md` allgemein vermerkt).
