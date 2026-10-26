# Pflicht-Endpunkte der Module (`/vos/*`)

Jedes Modul hat die Pflicht-Endpunkte `/vos/health`, `/vos/export?subject=…`, `/vos/erase?subject=…` und `/vos/records` (siehe [Architektur](../docs/architektur.md)). Sie liefern personenbezogene Daten oder löschen sie und sind nur für den Kern da. Zwei unabhängige Schranken schützen sie:

1. **Pfadsperre:** Der Ingress-Proxy des Kerns beantwortet `/vos` und `/vos/*` von außen mit `404` und fragt das Modul nicht (siehe [Ingress](../docs/ingress.md)).
2. **Aufruf-Token:** Der Kern legt jedem Aufruf ein kurzlebiges, von ihm signiertes Token bei. Das Modul antwortet nur mit gültigem Token, sonst mit `401`.

Das Token ist kein neues Geheimnis: Es ist mit dem Signaturschlüssel der Anmeldung (OIDC) signiert. Das Modul prüft es gegen denselben JWKS wie die ID-Tokens.

## Was das Modul braucht

- den **Aussteller** (`iss`): die Adresse des Kerns, dieselbe wie für die Anmeldung, etwa `https://verein.example` (ohne `/` am Ende), als `VOS_OIDC_ISSUER`,
- dessen **JWKS**: `<VOS_CORE_URL>/oidc/jwks`, also `http://core:8080/oidc/jwks` (`jwks_uri` der Discovery über den [Rückweg](kern-erreichen.md)). Das Modul lädt ihn über den Rückweg, nicht über die öffentliche Adresse: Mit `egress: false` erreicht es nur diesen Weg. Der Aussteller im Token bleibt trotzdem die öffentliche Adresse.
- die eigene **Modul-ID** aus dem Manifest, als `VOS_MODULE_ID`.

## Das Aufruf-Token

Ein kompaktes JWS (RFC 7515) mit ES256, im Header `Authorization: Bearer <token>`. Für jede Anfrage stellt der Kern ein neues aus.

Header:

```json
{"alg": "ES256", "typ": "vos-call+jwt", "kid": "<kid aus dem JWKS>"}
```

Claims:

| Claim | Inhalt |
| --- | --- |
| `iss` | Aussteller, `public_url` des Kerns |
| `aud` | ID des Moduls (ein String, keine Liste) |
| `iat` | Ausstellungszeit, ganze Sekunden seit 1970 |
| `exp` | `iat` + 60 Sekunden |
| `jti` | 16 Byte Zufall, base64url |
| `htm` | HTTP-Methode, etwa `GET` |
| `vos_path` | Pfad samt Query, genau so, wie er gesendet wird, etwa `/vos/export?subject=Xy3…` |

Ein Aufruf-Token hat bewusst kein `sub`, `nonce` und `auth_time`: Es ist kein gültiges ID-Token. Umgekehrt ist ein ID-Token (`typ` `JWT`, ohne `htm` und `vos_path`) kein gültiges Aufruf-Token, obwohl beide mit demselben Schlüssel signiert sind und dasselbe `aud` tragen (explizite Typisierung nach RFC 8725 §3.11).

## Prüfung im Modul

Das Modul prüft in dieser Reihenfolge, **vor** jedem Datenzugriff. Scheitert ein Schritt, lehnt es ab (siehe [Ablehnung](#ablehnung)).

1. **Token und Header:** Genau ein Header `Authorization` mit dem Schema `Bearer` (Groß- und Kleinschreibung des Schemas egal), ein Leerzeichen, dann das Token, höchstens 4096 Zeichen. Das Token hat drei Teile in base64url ohne Auffüllung. Im Header ist `alg` genau `ES256`, `typ` genau `vos-call+jwt`, `kid` ein nicht leerer String. Ein Header mit `crit` wird abgelehnt, alle anderen Header-Parameter (etwa `jwk`, `jku`, `x5u`) werden nicht beachtet.
2. **Schlüssel:** Nur aus dem JWKS des konfigurierten Ausstellers, nie aus dem Token. Der JWKS darf zwischengespeichert werden. Bei einem unbekannten `kid` lädt das Modul ihn höchstens einmal je 60 Sekunden neu; bleibt der `kid` unbekannt, lehnt es ab.
3. **Signatur und Claims:** Die Signatur ist R ‖ S mit je 32 Byte (RFC 7518 §3.4) und passt zum Schlüssel. Alle Claims der Tabelle sind vorhanden: `iss`, `aud`, `jti`, `htm`, `vos_path` als String, `iat` und `exp` als ganze Zahl. `iss` ist genau der konfigurierte Aussteller, `aud` genau die eigene Modul-ID (`VOS_MODULE_ID`), `jti` nicht leer. Claim-Namen zählen genau, nicht ohne Rücksicht auf Groß- und Kleinschreibung.
4. **Zeit:** zuerst `0 ≤ iat` und `exp ≤ 2^53 − 1` (9007199254740991): So kann `exp − iat` nicht überlaufen, und jeder zulässige Wert ist auch in JavaScript exakt (`Number.isSafeInteger`), eine Umsetzung in TypeScript entscheidet also genau wie die Go-Referenz. Dann `0 < exp − iat ≤ 300` Sekunden. Gültig, wenn `iat ≤ jetzt + 30 s` und `jetzt < exp + 30 s` (30 Sekunden für abweichende Uhren).
5. **Bindung an die Anfrage:** `htm` ist genau die Methode der Anfrage, `vos_path` genau das rohe Request-Target, Byte für Byte, so wie es in der Anfragezeile steht: nicht dekodiert, nicht normalisiert, mit Query. Eine andere Query, eine andere Kodierung (`/vos/%65xport`) oder eine fehlende Query sind ein anderer Pfad.
6. **Optional, Wiederholung:** Das Modul merkt sich `jti` bis `exp` + 30 Sekunden und lehnt ein zweites Token mit demselben `jti` ab. `/vos/erase` muss ohnehin idempotent sein; eine Wiederholung innerhalb der Gültigkeit richtet dort keinen Schaden an.

### Ablehnung

Jeder Fehler ergibt dieselbe Antwort, unabhängig vom Grund und davon, ob es den `subject` gibt:

```
HTTP/1.1 401 Unauthorized
WWW-Authenticate: Bearer
Cache-Control: no-store
Content-Type: text/plain; charset=utf-8

unauthorized
```

Das Modul loggt nie das Token und nie den `subject`. In ein Log darf höchstens „Aufruf-Token abgelehnt“ mit dem Pfad ohne Query.

## Testvektoren

[`testdata/vos-call/`](testdata/vos-call) enthält Fälle, die jede Umsetzung der Prüfung bestehen muss:

- `jwks.json`: JWKS mit zwei öffentlichen Schlüsseln (der private Teil ist nirgends gespeichert).
- `cases.json`: `issuer` und `module_id` für alle Fälle, dann je Fall `name`, `method`, `target` (rohes Request-Target), `authorization` (Werte des Headers `Authorization`, `null` heißt: kein Header), `now` (das feste „jetzt“ in Sekunden seit 1970) und `valid` (erwartetes Ergebnis).

Abgelehnte Fälle unterscheiden sich nicht im Grund; eine Umsetzung muss nur `valid` treffen. Die Vektoren erzeugt `go test ./core/internal/modcall -update` mit frischen Schlüsseln neu; der normale Testlauf prüft sie gegen die Go-Referenz.

## Go-Referenz

`Verify` im Kern-Paket `core/internal/modcall` setzt die Schritte 1 bis 5 um, `Reject` die Ablehnung. Module importieren nichts aus `core/internal`; das Paket ist Vorlage und Maßstab für die Prüfung in anderen Sprachen (eine TypeScript-Referenz im SDK folgt).

## Ausprobieren

`vos-core module-health <id>` ruft `GET /vos/health` des Moduls mit einem Aufruf-Token auf und zeigt Statuscode und Dauer (siehe [Kommandozeile](../docs/cli.md#server-befehl-modul-prüfen)). Antwortet das Modul mit `401`, passen meist Uhrzeit, Aussteller oder JWKS nicht.

## Schlüssel

Der Signaturschlüssel ist der der Anmeldung. Wird `core.key` ersetzt, erzeugt der Kern beim Start einen neuen Schlüssel mit neuem `kid`; Module laden den JWKS dann nach (Schritt 2). Tokens laufen nach 60 Sekunden ab, gespeichert wird keines.
