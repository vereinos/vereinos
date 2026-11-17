# Anmeldung an Modulen (OIDC)

Module führen keine eigenen Konten (siehe [Architektur](architektur.md#4-modul-vertrag)). Wer ein Modul öffnet, meldet sich am Kern an. Das Modul erfährt dann über OpenID Connect, wer angemeldet ist, aber nur so viel, wie es braucht. Der Kern ist dafür ein OpenID-Provider (Issue #6).

## Ablauf

Authorization Code Flow mit PKCE (nur `S256`), wie ihn jede OIDC-Bibliothek kann:

1. Das Modul leitet den Browser auf `GET /oidc/authorize` mit `response_type=code`, `client_id` (= Modul-ID), `redirect_uri`, `scope=openid`, `code_challenge`, `code_challenge_method=S256` sowie optional `state`, `nonce` und `prompt=none`.
2. Der Kern prüft zuerst Client und `redirect_uri` (exakter Vergleich mit der Registrierung). Passt eins davon nicht, antwortet er mit `400` und leitet **nicht** weiter. Weitere Fehler (`unsupported_response_type`, `invalid_scope`, `invalid_request` etwa ohne `code_challenge` oder mit `plain`) gehen als `error=…` mit `state` zurück an das Modul.
3. Ohne Sitzung im Kern geht der Browser auf `/anmelden?weiter=/oidc/authorize?…`. Nach der Anmeldung mit Passkey führt die Oberfläche zurück. Sie folgt `weiter` nur, wenn es mit `/oidc/authorize?` beginnt. Mit `prompt=none` kommt stattdessen `error=login_required`.
4. Mit Sitzung leitet der Kern sofort zurück an die `redirect_uri` mit `code`, `state` und `iss` (RFC 9207). Eine Zustimmungsseite gibt es nicht: Mit der Registrierung durch die Administration hat der Verein zugestimmt. Ein gesperrtes Konto bekommt `error=access_denied`.
5. Das Modul tauscht den Code an `POST /oidc/token` (`grant_type=authorization_code`, `code`, `redirect_uri`, `code_verifier`) ein. Es authentisiert sich mit `client_secret_basic` oder `client_secret_post`. Antwort: `access_token` (10 Minuten), `token_type=Bearer`, `expires_in`, `id_token` (ES256, 5 Minuten). Fehler nach RFC 6749: `invalid_client` (401) bei falschem Secret oder unbekanntem Client; `invalid_grant` (400) bei falschem `code_verifier`, abweichender `redirect_uri`, abgelaufenem, schon eingelöstem oder fremdem Code und bei gesperrtem Konto.
6. `GET` oder `POST /oidc/userinfo` mit `Authorization: Bearer <access_token>` liefert dieselben Angaben wie das ID-Token. Ein abgelaufenes Token oder ein inzwischen gesperrtes oder gelöschtes Konto ergibt `401`.

Discovery: `GET /.well-known/openid-configuration`, Schlüssel: `GET /oidc/jwks`. Issuer ist `public_url` (ohne `/` am Ende). Token, UserInfo und alle anderen Antworten tragen `Cache-Control: no-store`. Für Token und UserInfo zählt kein Cookie.

### Sitzungs-Cookie und gleiche Site

Das Sitzungs-Cookie des Kerns ist `SameSite=Strict`. Der Browser schickt es nur mit, wenn die Navigation zu `/oidc/authorize` von derselben Site kommt (gleiche registrierbare Domain, etwa `verein.example` und `imkerei-k7m2qx9a.verein.example`). Module laufen deshalb hinter dem Ingress des Kerns unter einer Subdomain seiner Adresse, etwa `https://imkerei-k7m2qx9a.verein.example` (siehe [Ingress](ingress.md)). Dann meldet sich niemand doppelt an, und `prompt=none` funktioniert. Lokal mit `http://verein.localhost:8300` (Module unter `http://<adresse>.verein.localhost:8300`) ist es dieselbe Site wie mit echter Domain. Mit `http://localhost:8300` (Module unter `http://<adresse>.localhost:8300`) zählt dagegen jeder `*.localhost`-Host als eigene Site, das Cookie fehlt beim Sprung vom Modul. Die Anmeldeseite erkennt dann die bestehende Sitzung und springt von der Seite des Kerns aus zu `weiter` zurück, jetzt mit Cookie; die Modul-Anmeldung klappt also auch lokal ohne zweite Anmeldung. Kommt der Browser kurz darauf mit demselben `weiter` wieder an (etwa weil er das Cookie gar nicht schickt), springt die Seite nicht erneut, sondern bietet „Weiter zum Modul“ an.

Läuft ein Modul auf einer fremden Domain, fehlt das Cookie ebenfalls beim Sprung vom Modul zum Kern. Der Kern schickt zur Anmeldeseite; diese erkennt die bestehende Sitzung und springt wie lokal von der Seite des Kerns aus mit Cookie zu `weiter` zurück. Die Anmeldung klappt also mit diesem Umweg ohne zweite Anmeldung. `prompt=none` liefert dort weiter `login_required`, weil dabei keine Anmeldeseite dazwischenkommt. Für die Authorize-Endpunkte (`/oidc/authorize` und `/mcp/oauth/authorize`) wirkt eine bestehende Sitzung durch diesen Sprung praktisch wie `SameSite=Lax`: Auch ein Link auf einer fremden Seite kann ihn auslösen. Dort schützt deshalb nicht `Strict`, sondern die feste Liste der Clients mit exakt passender `redirect_uri`, PKCE mit `S256`, der an den Browser gebundene `state` im Modul und bei MCP die Einwilligungsseite. Für alle anderen Anfragen an den Kern bleibt `Strict` wirksam.

### Aktivität der Kern-Sitzung

Ob eine Anfrage die Kern-Sitzung verlängert (letzte Aktivität), entscheidet der Kern nach den Fetch-Metadaten: Es zählen Anfragen der eigenen Seiten des Kerns (`Sec-Fetch-Site: same-origin`), Navigationen der Person selbst (`none`) und Clients ohne Browser wie die CLI. Anfragen, die eine andere Seite auslöst, zählen bei einer normalen Sitzung nicht – auch nicht der Sprung eines Moduls zu `/oidc/authorize`. Ein offenes Modul-Tab hält eine normale Sitzung also nicht am Leben, sie endet nach 2 Stunden ohne Kern-Oberfläche.

Bei einer Geräte-Sitzung („Auf diesem Gerät angemeldet bleiben“) zählt zusätzlich eine Top-Level-Navigation zu `GET /oidc/authorize` von derselben Site: `Sec-Fetch-Mode: navigate`, `Sec-Fetch-Dest: document` und `Sec-Fetch-Site` `same-site` oder `same-origin`. So bleibt angemeldet, wer nur ein Modul vom Startbildschirm nutzt. `fetch`, `<img>`, Frames und fremde Sites zählen weiter nicht. Auch so endet eine Geräte-Sitzung spätestens 180 Tage nach der letzten Bestätigung mit Passkey oder Code. Module selbst ändern nichts: Ihre eigenen Sitzungen bleiben kurz (etwa 1 Stunde) und erneuern sich still mit `prompt=none`, solange die Kern-Sitzung gilt; ein gesperrtes Konto bleibt im Modul so höchstens bis zum Ende dieser Modul-Sitzung angemeldet. Module sehen die Geräte-Sitzung nicht, nur das ID-Token (`auth_time` = Anmeldung der Kern-Sitzung).

### Fehlerseite

Passen Client oder `redirect_uri` nicht (Schritt 2), bekommt ein Browser (`Accept: text/html`) eine kurze Seite auf Deutsch und Englisch: Das Modul sei nicht richtig eingerichtet, die Administration möge informiert werden. Der OAuth-Fehlercode steht darunter. Die Seite hat keine Skripte und keine Styles (CSP `default-src 'self'`). Andere Aufrufer bekommen wie bisher JSON (`{"error":"invalid_client"}` usw.).

## Angaben (Claims)

| Claim | Inhalt |
| --- | --- |
| `sub` | Pseudonyme Kennung, je Modul verschieden (pairwise, OIDC Core §8.1): base64url(HMAC-SHA256(k, client_id ‖ 0x00 ‖ Konto-ID)), k per HKDF aus `core.key` („vereinos oidc pairwise v1“). Für dasselbe Modul immer gleich, auch nach Neustarts. Sie wird nicht gespeichert, weil sie sich jederzeit neu berechnen lässt. |
| `name` | Anzeigename des Kontos (selbst gewählt, darf ein Pseudonym sein) |
| `vos_rights` | Die Rechte aus `provides.rights` des Moduls, die das Konto über seine Rollen hat. `admin` hat alle. Nie Kern-Rechte und nie Rechte anderer Module. Bei einem Gast genau seine wirksamen Gast-Rechte (siehe unten). |
| `locale` | Die Sprache, die die Person an ihrem Konto gewählt hat (BCP 47 aus der festen Liste, z. B. `fr` oder `zh-Hans`). Nur, wenn sie eine gewählt hat. |
| `vos_guest` | `true`, wenn das Konto ein Gast ist (eingeladene Helferin ohne Mitgliedschaft, [Konzept](konzept-gastkonten.md)). Fehlt bei allen anderen Konten. |
| nur im ID-Token: `iss`, `aud` (= Modul-ID), `exp`, `iat`, `auth_time` (Anmeldung der Kern-Sitzung), `nonce` | Prüfung des Tokens durch das Modul |

Keine E-Mail-Adresse: Der Kern speichert keine. Konto- und Mitglieds-ID verlassen den Kern nie.

### Gäste (`vos_guest`)

Ein Gast meldet sich nur an einem Modul an, dessen `provides.guest_rights` die Administration bestätigt hat (gespeichertes Manifest, nicht der Katalog), und nur, solange er dort ein **wirksames Gast-Recht** hat: Das Recht steht in `guest_rights` und `provides.rights` des Moduls, und ein aktiver Gastgeber des Gasts hat vereinsweit ein Recht des Moduls außerhalb von `guest_rights` (`access.GuestRights`, [Konzept](konzept-gastkonten.md) E3). Sonst zeigt `/oidc/authorize` die Fehlerseite `guest_not_allowed` (`403`, keine Weiterleitung, auch bei `prompt=none`). Mit Recht bekommt der Gast einen Code für sein Gast-Konto; `auth_time` ist die Anmeldung seiner Geräte-Sitzung.

Token und UserInfo prüfen bei jedem Abruf neu: `vos_rights` sind genau die wirksamen Gast-Rechte, dazu `vos_guest: true`. Hat der Gast kein wirksames Recht mehr (etwa weil der Gastgeber sein Modulrecht verloren hat), verhält er sich wie ein gesperrtes Konto: `invalid_grant` am Token-Endpunkt, `401` an UserInfo. Kern-Rechte, Rollen oder `admin` bekommt ein Gast nie.

**Regel für Module:** Ein Gast-Recht wirkt nur über Objektfreigaben. Ein Modul gibt einem Konto mit `vos_guest: true` nur Zugriff auf das, was ein Mitglied ihm ausdrücklich freigegeben hat, und prüft dafür `vos_guest` (in Go `Identity.Guest` von `vosauth.VerifyIDToken`; ein `vos_guest`, das kein Wahrheitswert ist, macht das Token ungültig). Listen des Vereins, Mitgliederdaten oder fremde Objekte sieht ein Gast im Modul nicht, auch wenn sein Gast-Recht gleich heißt wie ein Recht für Mitglieder. Tests stellen Gäste mit `vosauthtest.WithGuest` aus.

`locale` fehlt, solange die Person keine Sprache am Konto gewählt hat (Einstellungen, Einrichtungsassistent oder `vos account language`). Wie `name` geht sie ohne eigenen Scope mit. Ein Modul nimmt dann die Sprache des Browsers (`Accept-Language`) und, wenn es diese nicht anbietet, Englisch. Eine gewählte Sprache, die das Modul nicht anbietet, behandelt es genauso. `vosauth.VerifyIDToken` liefert sie als `Identity.Locale`; ein fehlerhafter Wert ergibt `""` und macht das Token nicht ungültig. Module mit der oberen Leiste brauchen `locale` nicht: Die Leiste meldet die Kontosprache selbst (`vos-topbar-language`, siehe [obere Leiste](../sdk/topbar.md)). Die Sprache gilt ab der nächsten Anmeldung am Modul.

## Was ein Modul bekommt

Installiert die Administration ein Modul mit Oberfläche (`ingress`) unter **Verwaltung → Module**, registriert der Kern es selbst als Client (siehe [Supervisor](supervisor-schnittstelle.md#verwaltung-im-kern)). Der Supervisor gibt dem Modul dann:

| Variable | Wert |
| --- | --- |
| `VOS_MODULE_URL` | seine Adresse ohne `/` am Ende, z. B. `https://imkerei-k7m2qx9a.verein.example` |
| `VOS_OIDC_ISSUER` | der Issuer, also `public_url` ohne `/` am Ende; Discovery unter `<Issuer>/.well-known/openid-configuration` |
| `VOS_OIDC_CLIENT_ID` | die Modul-ID |
| `VOS_OIDC_CLIENT_SECRET_FILE` | `/run/secrets/oidc_client_secret`: eine Datei mit dem Secret (43 Zeichen base64url, ohne Zeilenende) |
| `VOS_CORE_URL` | `http://core:8080`: wo das Modul den Kern selbst erreicht (Token, UserInfo, JWKS, Modul-APIs); jedes Modul mit `ingress` hat sie, auch ohne Anmeldung |

Die **Redirect-URI ist fest** `<VOS_MODULE_URL>/callback`; das Modul muss seinen Callback unter `/callback` anbieten. Das Secret liest das Modul beim Start aus der Datei, nie aus der Umgebung. Ein neues Secret (etwa nach „Einrichten“ in der Oberfläche) bekommt das Modul mit einem Neustart seines Containers; der Kern speichert es erst, wenn der Supervisor den Auftrag angenommen hat. Fehlen die Variablen, ist die Anmeldung nicht eingerichtet (Installation auf der Kommandozeile oder ohne Hostnamen in `public_url`).

**Zwei Adressen, ein Issuer:** Der Browser geht über `VOS_OIDC_ISSUER` (öffentlich) zu `/oidc/authorize`. Alles, was das Modul selbst aufruft, geht über `VOS_CORE_URL` und damit über den [Rückweg](ingress.md#rückweg) – auch mit `egress: false`. Die Discovery holt das Modul unter `<VOS_CORE_URL>/.well-known/openid-configuration`: Dort stehen `issuer` und `authorization_endpoint` öffentlich, `token_endpoint`, `userinfo_endpoint` und `jwks_uri` unter `http://core:8080`. Weil der `issuer` dann nicht zur Adresse der Discovery passt, muss das Modul den erwarteten Issuer ausdrücklich angeben, die meisten Bibliotheken können das:

- Go, `github.com/coreos/go-oidc/v3`: `oidc.NewProvider(oidc.InsecureIssuerURLContext(ctx, issuer), coreURL)`. Der Name klingt gefährlich, prüft aber weiter: Das ID-Token muss `iss` = `VOS_OIDC_ISSUER` tragen.
- JavaScript, `oauth4webapi`: `discoveryRequest(new URL(coreURL), …)` und danach `processDiscoveryResponse(new URL(issuer), response)` – das zweite Argument ist der erwartete Issuer.
- Ohne Discovery: Endpunkte fest aus `VOS_CORE_URL` bilden (`/oidc/token`, `/oidc/userinfo`, `/oidc/jwks`) und `iss` gegen `VOS_OIDC_ISSUER` prüfen.

Der Kern erkennt das Modul am Socket, auf dem die Anfrage ankommt: Mit den Client-Daten eines anderen Moduls gibt es über den Rückweg `401 invalid_client`, und der Code bleibt für das richtige Modul gültig. Über die öffentliche Adresse (`/oidc/token` am Kern-Host) ändert sich nichts. Unter Docker Desktop (macOS, Windows) gibt es den Rückweg nur in der Entwicklung über TCP; dort erkennt der Kern das Modul am Port (siehe [Ingress](ingress.md#rückweg)).

## Module von Hand registrieren

Ohne Oberfläche, etwa für ein Modul, das auf der Kommandozeile oder nicht vom Supervisor installiert wurde, registriert die Administration es auf dem Server, als Eigentümer der Datenbank (wie `vos-core recover`):

```sh
sudo -u vereinos vos-core oidc-client set --manifest modules/imkerei/module.json \
  --redirect-uri /callback
vos-core oidc-client list            # ID, Adresse im Browser, Redirect-URIs, letzte Änderung – kein Secret
vos-core oidc-client remove imkerei  # löscht den Client samt offenen Codes, Tokens und Adresse
```

- `set` legt den Client an oder ersetzt ihn. Es erzeugt jedes Mal ein neues Secret und gibt es genau einmal aus, und zwar als einzige Zeile auf stdout. Hinweise (Issuer, `client_id`, bei Modulen mit Oberfläche `module_url`) stehen auf stderr. Das alte Secret gilt danach nicht mehr.
- Dasselbe Secret meldet das Modul auch an der Kern-API für [Benachrichtigungen](../sdk/notifications.md) an (`POST /api/v1/module/notifications` mit HTTP Basic), sofern sein Manifest `core.notifications.send` enthält,, ebenso für [Termine](../sdk/calendar.md) (`PUT`/`DELETE /api/v1/module/calendar/events/{key}`) mit `core.calendar.write` und für das [Postfach](../sdk/inbox.md) (`POST /api/v1/module/inbox/documents`) mit `core.inbox.deliver`. Ein eigenes Geheimnis oder eine Token-Tabelle gibt es dafür nicht; `client_credentials` mit Access-Token folgt, wenn weitere Modul-APIs kommen.
- **Redirect-URI als Pfad:** Hat das Manifest einen Eintrag `ingress`, bekommt das Modul beim ersten `set` seine Adresse `<id>-<zufall>.<kern-host>` (siehe [Ingress](ingress.md)). Gib dann nur den Callback-Pfad an, etwa `--redirect-uri /callback`. Der Kern macht daraus `https://imkerei-k7m2qx9a.verein.example/callback` (lokal `http://imkerei-k7m2qx9a.localhost:8300/callback`) und nennt die Adresse als `module_url`. Weitere `set` behalten die Adresse.
- Eine vollständige Redirect-URI auf einer anderen Subdomain des Kern-Hosts als der Adresse des Moduls (etwa das frühere `https://imkerei.verein.example/callback`) lehnt `set` mit Exit-Code 2 ab und nennt die richtige Adresse. Ein Pfad ohne `ingress` im Manifest ergibt ebenfalls Exit-Code 2.
- Vollständige Redirect-URIs: `https://` ist Pflicht, nur für `localhost`, Subdomains von `localhost`, `127.0.0.1` und `::1` geht auch `http://`. Kein Fragment, keine Zugangsdaten in der Adresse, höchstens 10. `--redirect-uri` lässt sich wiederholen und mischen.
- Die Modul-ID `core` ist reserviert (der Namensraum `core.*` gehört dem Kern), ein Recht darf in `provides.rights` nur einmal vorkommen. `set` prüft außerdem vor dem Speichern, ob der Rechte-Katalog beim nächsten Start das Manifest zusammen mit den übrigen Modulen annimmt (etwa höchstens 128 Zeichen je Recht), und lehnt sonst mit Exit-Code 2 ab.
- Ist ein gespeichertes Manifest ungültig geworden (zum Beispiel ein Client `core` aus der Zeit vor der Reservierung) oder passen seine Rechte nicht in den Katalog, startet der Kern trotzdem. Er lässt die Rechte dieses Moduls weg und warnt im Log. Mit ungültigem Manifest kann das Modul niemanden anmelden (`invalid_client`); `list` markiert es. Abhilfe: `set` mit korrigiertem Manifest oder `remove`.
- Exit-Codes: `0` Erfolg, `1` Datenbankfehler oder unbekannter Client bei `remove`, `2` falscher Aufruf, ungültiges Manifest oder ungültige Redirect-URI, falscher Benutzer, `core.key` fehlt oder ist unbrauchbar.
- `set` und `remove` schreiben ins Prüfprotokoll (Akteur `system/cli`) und brauchen deshalb wie `vos-core recover` die vorhandene `<data_dir>/core.key`; fehlt sie, enden sie mit Exit-Code 2 und legen keine an. `list` kommt ohne sie aus.
- Die Rechte des Moduls (`provides.rights`) nimmt der Kern beim Start in seinen Rechte-Katalog auf. Nach `set` mit neuen Rechten muss `vos-core` neu starten, erst dann lassen sie sich in Rollen vergeben. `set` weist darauf hin. Bei einem Modul, das die Oberfläche installiert, lädt der Kern den Katalog sofort neu; nach dem Entfernen zählen die Rechte nicht mehr (gespeicherte Rechte in Rollen bleiben stehen, ohne Wirkung).

## Technik

- Paket `core/internal/oidc`, nur Go-Standardbibliothek. ES256 (`crypto/ecdsa`, P-256), kompaktes JWS und JWK sind selbst gebaut. Das Paket kennt Anmeldung und Rollen nur über schmale Schnittstellen, die `vos-core` mit `auth` und `roles` verbindet.
- Tabellen `oidc_clients`, `oidc_signing_keys`, `oidc_codes`, `oidc_tokens` (Migration `0013_oidc.sql`).
- Aufruf-Token: Mit demselben Signaturschlüssel signiert der Kern die Aufrufe der Pflicht-Endpunkte `/vos/*` eines Moduls, mit eigenem `typ` (`vos-call+jwt`), ohne `sub` und nur 60 Sekunden gültig. Ein ID-Token ist dort nicht gültig und ein Aufruf-Token kein ID-Token. Prüfregeln und Testvektoren: [Pflicht-Endpunkte](../sdk/pflicht-endpunkte.md).
- Signaturschlüssel: Beim ersten Start erzeugt, `kid` ist der Thumbprint nach RFC 7638. Er liegt nur verschlüsselt in der Datenbank (AES-256-GCM, Schlüssel per HKDF aus `core.key`, wie TOTP). Lässt er sich nicht entschlüsseln, weil `core.key` ersetzt wurde, erzeugt der Kern einen neuen und warnt. Module holen ihn dann neu aus dem JWKS. Rotation folgt später.
- Code: 32 Byte Zufall, 60 Sekunden gültig, nur einmal einlösbar (beim Einlösen gelöscht, auch wenn danach eine Prüfung scheitert). Access-Token: 32 Byte Zufall, 10 Minuten. Beide liegen nur als SHA-256 in der Datenbank. Die tägliche Bereinigung löscht abgelaufene.
- Prüfprotokoll: `oidc.client_set` (Details: Zahl der Redirect-URIs und Rechte, dazu `permissions` mit den Kern-Berechtigungen aus dem Manifest, sortiert und mit Komma getrennt; passt die Liste nicht in 128 Zeichen, geht sie in `permissions_2` … weiter) und `oidc.client_remove` mit Akteur `system/cli` (Kommandozeile), dem Konto (Installieren und Entfernen in der Oberfläche; beim Aufräumen nach einer fehlgeschlagenen Installation das Konto, das sie gestartet hat, mit den Details `job` und `reported_by` = `system`), `oidc.login` beim Ausstellen der Tokens mit Akteur `user/<konto-id>`. Ziel ist jeweils `oidc_client/<modul-id>`. Keine Namen, Codes, Tokens oder Secrets, auch nicht in Logs.

## Nicht enthalten (später)

Refresh-Token, Logout (RP-initiated, Back-Channel), Zustimmungsseite, dynamische Registrierung, Schlüsselrotation, Introspection und Revocation, `max_age`/`acr`, Implicit- und Hybrid-Flow, E-Mail-Claim, Anzeige der Clients in der Oberfläche.
