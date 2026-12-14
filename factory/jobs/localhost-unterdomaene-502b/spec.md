# public_url als Unterdomäne von localhost (http://verein.localhost:8300)

## Ziel
Wer VereinOS lokal testet (VM über SSH-Tunnel, `public_url` `http://localhost:8300`), sieht in Modul-Oberflächen unter `<id>.localhost:8300` eine obere Leiste mit „Anmelden“ und ohne App-Raster: `<id>.localhost` und `localhost` sind für den Browser verschiedene Sites, das Sitzungs-Cookie (`SameSite=Strict`) fehlt beim `fetch` an `/api/v1/topbar`. Danach darf `public_url` mit http auch `http://<name>.localhost[:port]` sein; Module liegen dann unter `<id>.<name>.localhost` und gehören zur selben Site wie der Kern – wie später mit echter Domain.

## Umfang
- `core/internal/config/config.go` `ParsePublicURL`: Bei `http` ist neben `localhost` auch `<labels>.localhost` erlaubt (Labels wie `validHostName`, Host kleingeschrieben, abschließender Punkt abgelehnt bzw. wie bisher behandelt). Fehlermeldung und Doc-Kommentar nennen `http://localhost` und `http://<name>.localhost`. Die ACME-Regel (Z. 559, kein `*.localhost` mit `tls "acme"`) bleibt unverändert.
- `core/internal/ingress/hosts.go`: `ModuleURL`/`Hosts` brauchen keine Logikänderung (`<label>.<host>` ergibt `<id>.verein.localhost:8300`); nur Tests ergänzen.
- `core/internal/auth`: keine Logikänderung erwartet. Annahme: Bei `http` bleibt das Cookie `vos_session` (ohne `__Host-`), `Secure`, `HttpOnly`, `SameSite=Strict` – Chromium und Firefox behandeln `*.localhost` als sicheren Kontext. RP-ID ist der Hostname (`verein.localhost`), Origin `http://verein.localhost:8300`. Tests ergänzen.
- `core/internal/topbar`: keine Logikänderung; Test, dass Origin `http://<id>.verein.localhost:8300` bei Kern `http://verein.localhost:8300` CORS mit Credentials bekommt.
- `core/cmd/vos-core/oidc_client.go` `resolveRedirectURIs`: funktioniert per Suffix-Vergleich mit `coreHost`; Tabellenfall ergänzen (Pfad → `http://<id>.verein.localhost:8300/callback`; `http://other.verein.localhost:8300/cb` abgelehnt). `oidc.CheckRedirectURI` erlaubt `*.localhost` bereits.
- `packaging/install.sh` Z. 120: bestehendes `public_url` `http://*.localhost*` wie `http://localhost*` behandeln (Umstieg vom lokalen Test auf `--domain` erlaubt).
- Doku (Deutsch):
  - `docs/konfiguration.md` „Öffentliche Adresse“: zulässig auch `http://<name>.localhost[:port]`; Tabelle Z. 16; Cookie-Absatz; Abschnitt „Site und Sitzungs-Cookie“: unter `http://localhost` ist jedes Modul eine eigene Site (Leiste ohne Anmeldung), mit `http://verein.localhost` nicht. Warnung: Passkeys sind an den Hostnamen gebunden – Wechsel von `localhost` auf `verein.localhost` (oder zur Domain) macht bestehende Passkeys ungültig; vorher Wiederherstellung/zweiten Weg bereithalten bzw. vor der Einrichtung festlegen.
  - `docs/abnahme-debian-vm.md` Z. 87 und `docs/installation.md` Z. 95/388: für die lokale VM empfohlen `sudo vos-core config set public_url http://verein.localhost:8300`, Neustart, Tunnel `ssh -L 8300:localhost:8300 …`, Aufruf `http://verein.localhost:8300/einrichten` (Browser lösen `*.localhost` selbst auf Loopback auf, der Tunnel nimmt den Host-Header mit). Variante mit Port 8301 entsprechend.
  - `docs/ingress.md` Z. 3/55/139: Beispiel `imkerei-k7m2qx9a.verein.localhost` und Hinweis zur gleichen Site.
- Annahme: Standard bleibt `http://localhost:8300` (keine Änderung an Default, Debian-Paket oder Testkern).

## Nicht im Umfang
- Änderung des Standards von `public_url`, Migration bestehender Installationen, Umschreiben gespeicherter Passkeys.
- Umstellung des Testkerns/`scripts/browsercheck` auf `*.localhost`-Kern (viele fest verdrahtete Hosts wie `tiles-test2345.localhost:8399`).
- `vos`-CLI (`core/cmd/vos/client.go` `loopback`) für `http://*.localhost`.
- Einrichtungsschritt „Domain“ in der Oberfläche.

## Akzeptanzkriterien
1. `TestParsePublicURL` (tabellengetrieben) akzeptiert und normalisiert: `http://verein.localhost:8300` → `http://verein.localhost:8300`; `http://Verein.LOCALHOST` → `http://verein.localhost`; `http://a.b.localhost:80` → `http://a.b.localhost`; `http://localhost:8300` wie bisher.
2. Derselbe Test lehnt ab: `http://verein.example`, `http://localhost.example`, `http://xlocalhost`, `http://-x.localhost`, `http://a..localhost`, `http://127.0.0.1:8300`, `http://verein.localhost/pfad`.
3. Konfigurations-Validierung: `tls "acme"` mit `https://verein.localhost` und mit `http://verein.localhost` wird weiterhin abgelehnt (bestehender Test um Fall erweitert); Start mit `VOS_PUBLIC_URL=http://verein.localhost:8300` und `tls "off"` scheitert nicht an der Validierung (`TestMainRejectsBadPublicURL`/Config-Test).
4. `ingress.TestModuleURL`: `("http://verein.localhost:8300", "imkerei-k7m2qx9a")` → `http://imkerei-k7m2qx9a.verein.localhost:8300/`; `Hosts` liefert `verein.localhost` und `imkerei-k7m2qx9a.verein.localhost`.
5. Auth-Test: `auth.New` mit `http://verein.localhost:8300` setzt Cookie-Name `vos_session`, `Secure`, `SameSite=Strict`; `sameOrigin` akzeptiert `Origin: http://verein.localhost:8300` und lehnt `http://localhost:8300` sowie `http://imkerei-x.verein.localhost:8300` für schreibende Anfragen ab (Tabelle). Registrierung mit `authtest`-Authenticator nutzt RP-ID `verein.localhost`.
6. Topbar-Test: Origin `http://imkerei-x.verein.localhost:8300` bekommt `Access-Control-Allow-Origin` exakt gespiegelt und `Allow-Credentials: true`; `http://imkerei-x.localhost:8300` nicht.
7. `resolveRedirectURIs`-Tabelle mit den zwei Fällen aus „Umfang“.
8. `install.sh --domain verein.example` bricht bei vorhandenem `public_url` `http://verein.localhost:8300` nicht mit „public_url is already …“ ab (Shell-Test oder dokumentierter Ablauf).
9. Manueller Ablauf (in `docs/abnahme-debian-vm.md` festgehalten): VM, `public_url` `http://verein.localhost:8300`, Tunnel, Einrichtung mit Passkey, Imkerei installieren, Modul öffnen → Leiste zeigt Konto und App-Raster.
10. `./scripts/check` grün.

## Sicherheit & Datenschutz
- `*.localhost` löst nach RFC 6761 §6.3 nur auf Loopback auf; http bleibt auf den eigenen Rechner beschränkt, keine Klartext-Übertragung über das Netz (Tunnel ist SSH-verschlüsselt). Andere http-Hosts bleiben verboten.
- Cookie bleibt `Secure`/`HttpOnly`/`SameSite=Strict`; CSRF-Prüfung unverändert exakter Origin-Vergleich; Topbar-CORS spiegelt nur bekannte Modul-Origins.
- Passkeys sind an die RP-ID gebunden: Adresswechsel macht sie unbrauchbar – Doku warnt ausdrücklich. Keine neuen personenbezogenen Daten, keine Logs mit Personendaten.

## Vorbild
Home Assistant Ingress / Sandstorm (siehe `docs/ingress.md`): Modul-Hosts als Unterdomäne der Kern-Adresse; hier nur auf die lokale Pseudo-TLD `localhost` übertragen.

## Später
- Testkern und `scripts/browsercheck` auf `http://verein-test.localhost:8399` umstellen, damit die Leiste mit Sitzung im Modul automatisch geprüft wird.
- `vos`-CLI: `http://*.localhost` als Loopback zulassen.
- Warnung beim Start/in der Verwaltung, wenn die RP-ID gespeicherter Passkeys nicht zum aktuellen `public_url` passt.
