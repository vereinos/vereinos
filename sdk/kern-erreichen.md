# Den Kern erreichen (`VOS_CORE_URL`)

Ein Modul mit Oberfläche (`ingress`) erreicht den Kern unter

```
VOS_CORE_URL=http://core:8080
```

Die Variable setzt der Supervisor in jedes Modul mit `ingress`, unabhängig von `egress` und davon, ob die Anmeldung eingerichtet ist. Der Weg funktioniert auch mit `egress: false`, also ohne Internet. Ein Modul liest die Adresse aus der Umgebung und baut sie nicht selbst zusammen. Den Namen `core` löst nur Docker im Netz des Moduls auf; der Supervisor schaltet dafür Suchdomänen ab und lässt Namen ohne Punkt nicht nach außen. Ein Modul setzt also keinen eigenen DNS-Server und keine eigenen Suchdomänen und fragt nie einen externen Resolver nach `core` (etwa über DNS-over-HTTPS): Dort könnte ein fremder Rechner antworten und Client-Secret und Codes bekommen.

## Was dort erreichbar ist

| Methode und Pfad | Wofür |
| --- | --- |
| `GET /.well-known/openid-configuration` | Discovery der Anmeldung (siehe unten) |
| `GET /oidc/jwks` | Schlüssel für ID-Tokens und [Aufruf-Tokens](pflicht-endpunkte.md) |
| `POST /oidc/token` | Code einlösen ([Anmeldung](../docs/module-anmeldung.md)) |
| `GET`, `POST /oidc/userinfo` | Angaben zum angemeldeten Konto |
| `POST /api/v1/module/notifications` | [Benachrichtigungen](notifications.md) |
| `POST /api/v1/module/tiles` | [Kachel-Daten](tiles.md) |
| `/api/v1/module/calendar/…` | [Termine](calendar.md) |
| `/api/v1/module/inbox/…` | [Postfach](inbox.md) |

Alles andere ergibt `404` mit `{"error":"not_found"}`: `/oidc/authorize` (dorthin geht der Browser über die öffentliche Adresse), die Verwaltung, die übrige API des Kerns und `/vos/*`.

## Wer fragt

Der Kern erkennt das Modul an der Verbindung, nicht an dem, was es schickt: Jedes Modul hat seinen eigenen Weg zum Kern. An den Modul-APIs und am Token-Endpunkt meldet sich das Modul wie gewohnt mit `client_id` und `client_secret` an (HTTP Basic); die Client-Daten eines anderen Moduls ergeben dort `401 invalid_client`, dessen Access-Token am UserInfo-Endpunkt `401 invalid_token`. Cookies und `X-Forwarded-*` entfernt der Kern, sie zählen nicht.

## Anmeldung mit Discovery

Unter `<VOS_CORE_URL>/.well-known/openid-configuration` stehen:

- `issuer` und `authorization_endpoint`: öffentlich, etwa `https://verein.example` und `https://verein.example/oidc/authorize`. Dorthin schickt das Modul den Browser, und `iss` im ID-Token ist dieser Issuer (`VOS_OIDC_ISSUER`).
- `token_endpoint`, `userinfo_endpoint`, `jwks_uri`: unter `http://core:8080`. Diese ruft das Modul selbst auf.

Weil der `issuer` nicht zur Adresse der Discovery passt, gibt das Modul den erwarteten Issuer ausdrücklich an. Beispiele stehen in [Anmeldung an Modulen](../docs/module-anmeldung.md#was-ein-modul-bekommt) (go-oidc mit `InsecureIssuerURLContext`, oauth4webapi mit `expectedIssuer`).

## Grenzen

- **Anfragen:** höchstens 20 je Sekunde (kurzzeitig 100), sonst `429` mit `Retry-After: 1`; höchstens 16 Verbindungen zugleich, also nicht mehr als 16 offene Verbindungen im eigenen Verbindungspool. Body höchstens 12 MiB, jede Route hat ihre eigene, oft engere Grenze. Nur HTTP/1.1, ohne TLS: Der Weg verlässt den Server nicht.
- **Kern nicht da:** Läuft der Kern gerade nicht oder hat er das Modul noch nicht übernommen (etwa kurz nach einem Neustart des Servers), schließt sich die Verbindung ohne Antwort. Das Modul versucht es später erneut, mit Pause.
- **Nur mit `ingress`:** Module ohne Oberfläche haben den Weg noch nicht.
- **Docker Desktop** (macOS, Windows): Unix-Sockets gehen dort nicht über die Grenze der VM. Für die Entwicklung schaltet der Betreiber das Relay über TCP ein (`dev_relay_ports`, siehe [Supervisor](../docs/supervisor.md#module-mit-oberfläche-relay-über-tcp)); für das Modul ändert sich nichts, es bleibt bei `http://core:8080`.
- **Ältere Installation:** Ein Modul, das vor dieser Version installiert wurde, bekommt `VOS_CORE_URL` erst nach Entfernen und erneuter Installation.

Wie der Weg technisch aussieht (Relay, Socket je Modul, Ordnerrechte), beschreiben [Ingress, „Rückweg“](../docs/ingress.md#rückweg) und [Supervisor, „Relay“](../docs/supervisor.md#relay).
