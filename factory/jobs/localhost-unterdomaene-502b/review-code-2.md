# Code-Review Runde 2
Prüfungen: ./scripts/check – grün

## Befunde
(keine)

Anmerkungen (kein Änderungsbedarf):
- `core/internal/auth/auth.go`: Sitzungs-Cookie heißt jetzt immer `__Host-vos_session`; die alte Fallunterscheidung über `u.Scheme == "https"` (Felder `secure`/`cookieName`) ist entfernt. Das setzt die Empfehlung aus `review-security-1.md` [mittel] genau um: Alle zulässigen `public_url` (https, `localhost`, `<name>.localhost`) sind sichere Kontexte, also akzeptieren Chromium und Firefox das Präfix überall; damit kann eine Modul-Oberfläche unter derselben Eltern-Domain das Kern-Cookie nicht mehr per `document.cookie` unterschieben.
- Neues `singleCookie`: `r.CookiesNamed(name)` statt `r.Cookie(name)`; mehr als ein Cookie mit dem Namen gilt als keins. Das greift unabhängig von der Reihenfolge, in der der Browser die Cookies schickt (von `TestSessionCookieDuplicate` für beide Reihenfolgen und doppeltes Cookie geprüft) – zusätzliche Tiefenverteidigung über die reine `__Host-`-Umstellung hinaus, wie im Sicherheits-Review als „Alternativ, schwächer“ vorgeschlagen.
- `core/internal/auth/external.go`/`http_external.go`: Bind-Cookie analog auf einheitlichen Namen `__Host-vos_external` umgestellt, Callback nutzt `singleCookie`; neuer Testfall „two cookies“ in `TestExternalCallbackRejects` inkl. angepasster Fehlerzähler.
- `go.mod` steht auf `go 1.27`, `http.Request.CookiesNamed` ist seit Go 1.23 in der Standardbibliothek vorhanden – keine neue Abhängigkeit, Standardbibliothek reicht.
- Cookie-Attribute bleiben unverändert `Secure`, `HttpOnly`, `SameSite=Strict`, `Path=/`, kein `Domain`; das ist korrekt, weil nur https oder `*.localhost`-Varianten als `public_url` zulässig sind (von `config.ParsePublicURL` erzwungen) – beide sind sichere Kontexte, `Secure: true` unconditional ist also nicht riskant.
- Testumbau ist konsistent: `TestSetupHTTPSCookie` → tabellengetriebenes `TestSetupCookie` (https, `http://localhost`, `http://verein.localhost`), `TestSetupLocalhostSubdomain` erwartet jetzt `__Host-vos_session`; alle übrigen Stellen in `auth_test.go`/`external_test.go`/`factors_test.go`/`helpers_test.go`/`invite_test.go` sowie `core/cmd/vos-core/wiring_test.go` auf den neuen Namen bzw. die entfernten Felder (`s.cookieName`/`s.secure`) angepasst.
- Doku (`docs/konfiguration.md`, `docs/ingress.md`) konsistent nachgezogen: Cookie-Name immer `__Host-`, Hinweis auf einmalige Neuanmeldung nach dem Update von ≤ 2026.11.2, Restrisiko-Absatz für Module ohne eigenes `__Host-`-Präfix angepasst.
- `browsercheck --core` laut `build.md` grün unter `http://localhost:8300` (Chromium nimmt `__Host-` auf bare HTTP-localhost an) und, außerhalb des Commits, manuell unter `http://verein.localhost:8300` bestätigt (bis auf einen dokumentierten, nicht kernbezogenen Playwright-DNS-Artefakt bei `route.fetch`).
- Keine neuen Abhängigkeiten, keine Ressourcen-/Nebenläufigkeitsrisiken, Änderungsumfang bleibt auf `auth`/zugehörige Tests/Doku beschränkt – passt zur Spec-Annahme „keine Logikänderung in ingress/topbar/oidc“ (dort tatsächlich unverändert).

Urteil: OK
