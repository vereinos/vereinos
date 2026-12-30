# Pflicht-Endpunkte der Module (`/vos/*`)

Jedes Modul hat die Pflicht-Endpunkte `/vos/health`, `/vos/export?subject=…`, `/vos/erase?subject=…` und `/vos/records` (siehe [Architektur](../docs/architektur.md), Formen unter [Formen der Antworten](#formen-der-antworten)). Sie liefern personenbezogene Daten oder löschen sie und sind nur für den Kern da. Zwei unabhängige Schranken schützen sie:

1. **Pfadsperre:** Der Ingress-Proxy des Kerns beantwortet `/vos` und `/vos/*` von außen mit `404` und fragt das Modul nicht (siehe [Ingress](../docs/ingress.md)).
2. **Aufruf-Token:** Der Kern legt jedem Aufruf ein kurzlebiges, von ihm signiertes Token bei. Das Modul antwortet nur mit gültigem Token, sonst mit `401`.

Das Token ist kein neues Geheimnis: Es ist mit dem Signaturschlüssel der Anmeldung (OIDC) signiert. Das Modul prüft es gegen denselben JWKS wie die ID-Tokens.

Wie ein fertiges Modul über einen eigenen, signierten Katalog zu den Vereinen kommt, steht in [Module anbieten](../docs/module-anbieten.md).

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
| `vos_body_sha256` | nur bei Aufrufen mit Inhalt: SHA-256 der gesendeten Bytes, base64url ohne Auffüllung (43 Zeichen) |

Ein Aufruf-Token hat bewusst kein `sub`, `nonce` und `auth_time`: Es ist kein gültiges ID-Token. Umgekehrt ist ein ID-Token (`typ` `JWT`, ohne `htm` und `vos_path`) kein gültiges Aufruf-Token, obwohl beide mit demselben Schlüssel signiert sind und dasselbe `aud` tragen (explizite Typisierung nach RFC 8725 §3.11).

## Prüfung im Modul

Das Modul prüft in dieser Reihenfolge, **vor** jedem Datenzugriff. Scheitert ein Schritt, lehnt es ab (siehe [Ablehnung](#ablehnung)).

Go-Module schreiben diese Prüfung nicht selbst, sondern nutzen das Paket [`sdk/vosauth`](vosauth) (`vereinos.org/vereinos/sdk/vosauth`): `CallGuard` bzw. `VerifyCall` setzen die Schritte 1 bis 6 um, `Reject` die Ablehnung. `CallGuard` nimmt den Aussteller fest (`Issuer`) oder je Anfrage (`IssuerFrom`, etwa `*vosauth.Issuer` aus dem Discovery-Dokument); genau eines von beiden muss gesetzt sein, sonst und bei einem Fehler von `IssuerFrom` lehnt er alles ab. `Refused` wird vor jeder Ablehnung mit der Anfrage aufgerufen, etwa für eine Logzeile mit dem Pfad (nie Query, Token oder Grund). Schlüssel, JWKS und Tokens für Tests liefert `sdk/vosauth/vosauthtest`; es gelangt nie in ein Programm oder einen Image-Build-Kontext (`packaging/vosauthtest_test.go` im Wurzelmodul prüft `go list -deps` aller Programme und jede `modules/*/Dockerfile.dockerignore`). Es läuft gegen die [Testvektoren](#testvektoren) und enthält auch die Prüfung des ID-Tokens und den Code-Flow der Anmeldung.

Das SDK ist ein eigenes Go-Modul, `vereinos.org/vereinos/sdk` (`sdk/go.mod`), ohne Abhängigkeiten außer der Standardbibliothek; den Kern und seine Abhängigkeiten ziehst du damit nicht mit. Das SDK hat eigene Tags `sdk/v1.JJJJMM.N`, der erste ist `sdk/v1.202612.0`. Ein Modul außerhalb dieses Repositorys bezieht es mit `go get vereinos.org/vereinos/sdk@v1.202612.0`; `@main` oder `@<commit>` (eine Pseudo-Version im `go.mod`) nur, wenn du noch nicht veröffentlichte Änderungen brauchst. Die Release-Tags `vYYYY.M.N` des Kerns sind keine gültigen Go-Modulversionen (Hauptversion 2026 bräuchte `/v2026` im Pfad) und gelten nicht für das SDK.

1. **Token und Header:** Genau ein Header `Authorization` mit dem Schema `Bearer` (Groß- und Kleinschreibung des Schemas egal), ein Leerzeichen, dann das Token, höchstens 4096 Zeichen. Das Token hat drei Teile in base64url ohne Auffüllung. Im Header ist `alg` genau `ES256`, `typ` genau `vos-call+jwt`, `kid` ein nicht leerer String. Ein Header mit `crit` wird abgelehnt, alle anderen Header-Parameter (etwa `jwk`, `jku`, `x5u`) werden nicht beachtet.
2. **Schlüssel:** Nur aus dem JWKS des konfigurierten Ausstellers, nie aus dem Token. Der JWKS darf zwischengespeichert werden. Bei einem unbekannten `kid` lädt das Modul ihn höchstens einmal je 60 Sekunden neu; bleibt der `kid` unbekannt, lehnt es ab.
3. **Signatur und Claims:** Die Signatur ist R ‖ S mit je 32 Byte (RFC 7518 §3.4) und passt zum Schlüssel. Alle Claims der Tabelle außer `vos_body_sha256` sind vorhanden: `iss`, `aud`, `jti`, `htm`, `vos_path` als String, `iat` und `exp` als ganze Zahl, und zwar schon im JSON-Text: ohne Bruchteil und ohne Exponent (`1793016000`, nicht `1793016000.0` oder `1.79301606e9`). `JSON.parse` macht aus `1.0` und `1e3` Ganzzahlen; eine Umsetzung in JavaScript muss deshalb den Rohtext des Payloads prüfen, die Go-Referenz lehnt beides ab. `iss` ist genau der konfigurierte Aussteller, `aud` genau die eigene Modul-ID (`VOS_MODULE_ID`), `jti` nicht leer. Claim-Namen zählen genau, nicht ohne Rücksicht auf Groß- und Kleinschreibung.
4. **Zeit:** zuerst `0 ≤ iat` und `exp ≤ 2^53 − 1` (9007199254740991): So kann `exp − iat` nicht überlaufen, und jeder zulässige Wert ist auch in JavaScript exakt (`Number.isSafeInteger`), eine Umsetzung in TypeScript entscheidet also genau wie die Go-Referenz. Dann `0 < exp − iat ≤ 300` Sekunden. Gültig, wenn `iat ≤ jetzt + 30 s` und `jetzt < exp + 30 s` (30 Sekunden für abweichende Uhren).
5. **Bindung an die Anfrage:** `htm` ist genau die Methode der Anfrage, `vos_path` genau das rohe Request-Target, Byte für Byte, so wie es in der Anfragezeile steht: nicht dekodiert, nicht normalisiert, mit Query. Eine andere Query, eine andere Kodierung (`/vos/%65xport`) oder eine fehlende Query sind ein anderer Pfad.
6. **Inhalt:** Erst jetzt liest das Modul den Inhalt der Anfrage. Hat das Token den Claim `vos_body_sha256`, ist er ein String mit genau 43 Zeichen base64url, der 32 Byte ergibt; das Modul liest höchstens 4 MiB, und deren SHA-256 ist genau dieser Wert. Weiter arbeitet es nur mit den geprüften Bytes. Ein falscher Wert, ein anderer oder unvollständiger Inhalt und mehr als 4 MiB führen zur üblichen Ablehnung mit `401`. **Fehlt der Claim, gilt die Anfrage als leer:** Einen mitgeschickten Inhalt liest das Modul nicht. `CallGuard` und `VerifyCall` geben dem Handler dann einen leeren `Body`, sonst genau die geprüften Bytes. Der Kern sendet den Inhalt unkomprimiert als `application/json`.
7. **Optional, Wiederholung:** Das Modul merkt sich `jti` bis `exp` + 30 Sekunden und lehnt ein zweites Token mit demselben `jti` ab. `/vos/erase` muss ohnehin idempotent sein; eine Wiederholung innerhalb der Gültigkeit richtet dort keinen Schaden an.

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

- `jwks.json`: JWKS mit drei öffentlichen Schlüsseln (der private Teil ist nirgends gespeichert). `k-raw` signiert nur die Fälle, deren `iat` oder `exp` mit Bruchteil oder Exponent geschrieben ist.
- `cases.json`: `issuer` und `module_id` für alle Fälle, dann je Fall `name`, `method`, `target` (rohes Request-Target), `authorization` (Werte des Headers `Authorization`, `null` heißt: kein Header), `now` (das feste „jetzt“ in Sekunden seit 1970) und `valid` (erwartetes Ergebnis).
- `body-jwks.json` und `body-cases.json`: dasselbe für Aufrufe mit Inhalt (Schritt 6). Je Fall zusätzlich `body` (gesendeter Inhalt in base64), `body_repeat` (so oft hintereinander, fehlt es, einmal) und `handler_body` (ob der Handler den Inhalt liest oder nichts). Wer keinen Aufruf mit Inhalt anbietet, braucht sie nicht zu bestehen, darf dann aber auch nie einen Inhalt lesen.

Abgelehnte Fälle unterscheiden sich nicht im Grund; eine Umsetzung muss nur `valid` treffen. Die Vektoren erzeugt `go test ./core/internal/modcall -update` mit frischen Schlüsseln neu; `-add` hängt nur fehlende Fälle mit Zahlen im Rohtext samt neuem Schlüssel `k-raw` an und lässt alle übrigen Schlüssel und Fälle unverändert; `-update-body` erzeugt nur die beiden Dateien für Aufrufe mit Inhalt neu. Der normale Testlauf prüft sie gegen die Go-Referenz.

## Go-Referenz

`Verify` im Kern-Paket `core/internal/modcall` setzt die Schritte 1 bis 6 um, `Reject` die Ablehnung. Module importieren nichts aus `core/internal`; das Paket ist Vorlage und Maßstab für die Prüfung in anderen Sprachen (eine TypeScript-Referenz im SDK folgt). Für Module in Go ist `sdk/vosauth` die importierbare Umsetzung.

## Formen der Antworten

Export, Löschung, Verarbeitungsverzeichnis und ihre Fehler haben feste, versionierte Formen als JSON Schema 2020-12 in [`contracts/`](contracts). So kann der Kern Auskunft (Art. 15), Löschung mit Protokoll (Art. 17) und das Verarbeitungsverzeichnis (Art. 30) bei allen Modulen gleich einsammeln. `/vos/health` bleibt, wie es ist: nur `GET` ist erlaubt, andere Methoden ergeben `405 method_not_allowed`.

| Aufruf | Antwort `200` | Schema |
| --- | --- | --- |
| `GET /vos/export?subject=…` | `{"contract":"vos-export.v1","module":"<id>","data":{…},"files":[…]}` | [`vos-export.v1.json`](contracts/vos-export.v1.json) |
| `GET /vos/export/files/{id}?subject=…` | Inhalt einer Datei aus `files` (nur, wenn das Modul `files` liefert) | – |
| `POST /vos/erase?subject=…` (ohne Body) | `{"contract":"vos-erase.v1","module":"<id>","status":"erased","retained":[…]}` | [`vos-erase.v1.json`](contracts/vos-erase.v1.json) |
| `GET /vos/records` (empfohlen) | `{"contract":"vos-records.v2","module":"<id>","toms":[…],"records":[…]}` | [`vos-records.v2.json`](contracts/vos-records.v2.json) |
| `GET /vos/records` (älter, weiter gültig) | `{"contract":"vos-records.v1","module":"<id>","records":[…]}` | [`vos-records.v1.json`](contracts/vos-records.v1.json) |
| `GET /vos/club-export/{kind}?subject=…&columns=a,b[&cursor=…]` (optional, nur mit `provides.exports`) | `{"contract":"vos-club-export.v1","module":"<id>","kind":"<kind>","total":…,"rows":[[…]],"next":…}` | [`vos-club-export.v1.json`](contracts/vos-club-export.v1.json) |
| `GET /vos/mcp-tool/{name}?subject=…&input=…` (optional, nur mit `provides.tools`) | `{"contract":"vos-mcp-tool.v1","module":"<id>","tool":"<name>","result":{…},"is_error":false}` | [`vos-mcp-tool.v1.json`](contracts/vos-mcp-tool.v1.json) |
| `GET /vos/setup` (optional, nur mit `provides.setup`, ohne `subject`) | `{"contract":"vos-setup.v1","module":"<id>","state":"open","steps":{"done":1,"total":3}}` | [`vos-setup.v1.json`](contracts/vos-setup.v1.json) |
| `POST /vos/import/{kind}/check?subject=…` (optional, nur mit `provides.imports`, Inhalt [`vos-import-rows.v1`](contracts/vos-import-rows.v1.json)) | `{"contract":"vos-import-check.v1","module":"<id>","kind":"<kind>","new":…,"existing":[…],"failed":…,"errors":[…],"state":…}` | [`vos-import-check.v1.json`](contracts/vos-import-check.v1.json) |
| `POST /vos/import/{kind}/save?subject=…` (optional, wie oben) | `{"contract":"vos-import-save.v1","module":"<id>","kind":"<kind>","status":"saved","created":…,"existing":…}` | [`vos-import-save.v1.json`](contracts/vos-import-save.v1.json) |
| jeder Fehler (außer `401`) | `{"error":"<code>"}` | [`vos-error.v1.json`](contracts/vos-error.v1.json) |

`module` ist die ID aus dem Manifest. Die Hüllen lassen keine weiteren Felder zu, außer dem optionalen `subject_kind` bei Export und Löschung (siehe [Mitglieder ohne Konto](#mitglieder-ohne-konto)).

- **Export:** `data` ist ein Objekt in der Form des Moduls (Schlüssel in camelCase oder snake_case), der Kern prüft den Inhalt nicht. Ein unbekanntes Subject bekommt dieselbe Form mit leerem Gerüst (leere Listen, `null`). `files` ist optional: je Datei `id` (`^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,63}$`, also nie `.` oder `..`), `name`, `type`, `size` (Byte) und `sha256` (hex, klein); den Inhalt liefert `GET /vos/export/files/{id}?subject=…`, eine fremde oder unbekannte ID ergibt `404 not_found`. Der Kern setzt `id` nur escapt als Pfadsegment ein und nimmt `name` nie ungeprüft als Dateipfad oder ZIP-Eintrag: `name` ist der Anzeigename, den die Person vergeben hat, und darf `/`, `\` oder `..` enthalten. Der Export enthält keine Kennungen anderer Personen.
- **Löschung:** synchron und idempotent. `200` kommt erst, wenn gelöscht ist; ein zweiter Aufruf liefert byteweise dieselbe Antwort, ein unbekanntes Subject ebenso. `retained` (Pflicht, sonst leer) nennt die IDs aus `/vos/records`, deren Daten zum Subject wegen einer gesetzlichen Pflicht bleiben (Art. 17 Abs. 3 DSGVO), ohne Inhalte oder Mengen. Danach liefert der Export nur noch die Daten dieser Einträge. Scheitert die Löschung, antwortet das Modul `500 internal`, und der Kern darf wiederholen.
- **Verarbeitungsverzeichnis:** je Verarbeitung ein Eintrag mit `id` (`^[a-z0-9][a-z0-9_.-]{0,63}$`, eindeutig), `storage` (Tabelle der Datenbank, `memory`, `browser` oder `external`), `purpose`, `data_categories`, `data_subjects`, `legal_basis`, `retention`, `recipients` als Texte `{"de":…,"en":…}` (beide nicht leer) und `retention_days`: feste Frist in Tagen (`0` für weniger als einen Tag) oder `null`, wenn das Ende von einem Ereignis abhängt (`retention` sagt, von welchem). Das Modul antwortet in `vos-records.v1` oder `vos-records.v2`; der Kern liest `contract` und prüft gegen das passende Schema. Neue Module nehmen v2, nur damit sind die Pflichtangaben nach Art. 30 Abs. 1 lit. d, e und g vollständig:

| Feld (v2) | Pflicht | Inhalt |
| --- | --- | --- |
| `toms` (oben) | ja, 0–50 | Maßnahmen des Moduls zusätzlich zu denen des Kerns (lit. g), je ein Text `{"de","en"}`; `[]` heißt: Es gelten nur die Maßnahmen des Kerns. |
| `recipient_categories` (je Eintrag) | ja, höchstens 5, ohne Doppelte | Kategorien der Empfänger (lit. d): `internal` (berechtigte Personen im Verein), `core` (Kern von VereinOS), `processor` (Auftragsverarbeiter), `third_party` (Dritte in eigener Verantwortung), `authority` (Behörden); `[]` heißt: keine Empfänger. `recipients` bleibt die Beschreibung in Worten. |
| `third_country_transfers` (je Eintrag) | ja, 0–20 | Übermittlungen in Länder außerhalb von EU/EWR (lit. e), je `{"country","recipient","safeguard","details"}`: `country` als ISO 3166-1 alpha-2 (`^[A-Z]{2}$`), `recipient` und `details` als Texte, `safeguard` eine der Garantien `adequacy` (Angemessenheitsbeschluss, Art. 45), `scc` (Standardvertragsklauseln, Art. 46 Abs. 2 lit. c), `bcr` (verbindliche interne Datenschutzvorschriften, Art. 47) oder `derogation` (Ausnahme, Art. 49); `[]` heißt: keine Übermittlung. |

Die Angaben sind Selbstauskünfte des Moduls für seine Standard-Einstellungen. Hängt eine Übermittlung von einer Einstellung des Vereins ab (etwa einem eigenen Kachel-Host), sagt `details` das.

### Namen der Rechte (optional)

Die Rechte unter `provides.rights` vergibt der Verein im [Rollen-Editor](../docs/rollen.md#in-der-oberfläche) des Kerns. Damit dort keine Kennung wie `imkerei.staende.lesen` steht, gibt das Modul jedem Recht unter `provides.right_names` einen Namen in `de` und `en` (je 1–64 Zeichen, nicht nur Leerzeichen, ohne Steuer- und Formatzeichen wie Richtungswechsel oder Leerzeichen ohne Breite, keine weitere Sprache; dieselbe Regel gilt für den Modulnamen `name` in jeder Sprache). Der Name sagt in Worten von Ehrenamtlichen, was das Recht erlaubt. Ein Recht ohne Namen ist erlaubt; der Editor zeigt dann die Kennung. `vos module validate` prüft auch, dass jeder Schlüssel in `provides.rights` steht und kein Formatzeichen vorkommt – das kann das Schema nicht. Der Kern gibt die Namen als Text aus, nie als HTML, und zeigt die Kennung des Rechts und des Moduls immer mit an, damit ein Modul sein Recht nicht wie ein Kern-Recht beschriften kann. Das Feld ändert nur das Manifest; ein neues Image braucht es nicht. Ein Modul, das vor dieser Regel installiert wurde und gegen sie verstößt, läuft weiter, zeigt im Editor aber nur Kennungen; ein Update mit gültigen Namen behebt das.

```json
"provides": {
  "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben"],
  "right_names": {
    "imkerei.staende.lesen": { "de": "Stände und Völker ansehen", "en": "View apiaries and hives" },
    "imkerei.staende.schreiben": { "de": "Stände, Völker und Durchsichten pflegen", "en": "Manage apiaries, hives and inspections" }
  }
}
```

### Voraussetzungen der Rechte (optional)

Manche Rechte ergeben nur zusammen mit einem anderen Sinn: Wer Stände pflegen darf, muss sie auch sehen. Unter `provides.right_requires` nennt das Modul je Recht die Rechte, die eine Rolle dafür zusätzlich haben muss. Der [Rollen-Editor](../docs/rollen.md#in-der-oberfläche) wählt sie beim Ankreuzen mit aus und fragt nach, bevor er eine Voraussetzung abwählt; der Kern lehnt eine Rolle ab, der dadurch **neu** eine Voraussetzung fehlen würde (`400 missing_requirement`, [Rollen](../docs/rollen.md#rechtemodell)). Eine Voraussetzung verleiht nichts: Die Rolle wirkt genau mit den Rechten, die sie hat.

- Schlüssel und Werte stehen in den eigenen `provides.rights`; Kern-Rechte oder Rechte anderer Module sind nicht erlaubt.
- Je Recht 1–8 Voraussetzungen, ohne das Recht selbst und ohne Doppelte; die Voraussetzungen dürfen keinen Kreis bilden (a → b → a).
- Jede vorgeschlagene Rolle unter `role_hints` muss die Voraussetzungen ihrer Rechte selbst enthalten.

`vos module validate` prüft das alles; das Schema kennt nur die Form. Ein Modul, das vor dieser Regel installiert wurde und gegen sie verstößt, läuft weiter: Der Kern lässt das Feld dann als Ganzes weg und warnt im Log mit `provides.right_requires` (`manifest.ParseInstalled`). Das Feld ändert nur das Manifest; ein neues Image braucht es nicht.

```json
"provides": {
  "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.nachweise.drucken"],
  "right_requires": {
    "imkerei.staende.schreiben": ["imkerei.staende.lesen"],
    "imkerei.nachweise.drucken": ["imkerei.staende.lesen"]
  }
}
```

### Vorgeschlagene Rollen (optional)

Damit der Verein nicht selbst herausfinden muss, welche Rolle welche Rechte des Moduls braucht, schlägt das Modul unter `provides.role_hints` bis zu 10 Rollen vor. Wer das Modul unter *Verwaltung → Module* hinzufügt oder aktualisiert, sieht sie im Zustimmungsdialog und wählt aus; erst nach erfolgreicher Installation legt der Kern die gewählten Rollen an oder ergänzt bestehende ([Rollen](../docs/rollen.md#vorgeschlagene-rollen-aus-modulen)). Zuweisen tut er nie. Heißt ein Vorschlag wie eine [Funktionsvorlage](../docs/rollen.md#funktionsvorlagen) des Kerns (`vorstand`, `kassenwart`, `abteilungskassierer`, `kassenpruefer` …), ergänzt er diese Vorlage um seine Rechte.

- `role`: Kennung der Rolle, 2–32 Zeichen aus Kleinbuchstaben, Ziffern und `-`, beginnend mit einem Buchstaben; nicht `admin` (eingebaut) und nicht `rights`; jede Rolle einmal. Gibt es im Verein schon eine Rolle mit dieser Kennung, wird sie um die fehlenden Rechte **ergänzt** (die Oberfläche wählt das vor, sofern die Person alle Rechte selbst hat, hebt es hervor und nennt, für wie viele Personen es sofort wirkt; abwählen geht).
- `name`: Name in `de` und `en`, Regeln wie bei `right_names` (1–64 Zeichen, nicht nur Leerzeichen, ohne Steuer- und Formatzeichen).
- `rights`: 1–32 Rechte, jedes einmal, nur aus `provides.rights` des Moduls. Kern-Rechte (`core.*`) oder Rechte anderer Module lehnt `vos module validate` ab; ein Vorschlag schafft nie neue Rechte. Mit `right_requires` muss der Vorschlag die Voraussetzungen seiner Rechte enthalten.

```json
"provides": {
  "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.nachweise.drucken"],
  "role_hints": [
    { "role": "imker", "name": { "de": "Imker", "en": "Beekeeper" },
      "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.nachweise.drucken"] },
    { "role": "imkerei-lesen", "name": { "de": "Imkerei ansehen", "en": "View beekeeping" },
      "rights": ["imkerei.staende.lesen"] }
  ]
}
```

Ein installiertes Manifest, dessen Vorschläge eine Regel verletzen, bleibt gültig; der Kern lässt nur die Vorschläge weg und warnt (`provides.role_hints`). Rollen aus Vorschlägen bleiben beim Entfernen des Moduls bestehen. Der Name der Rolle erscheint als Text, nie als HTML, die Kennung immer daneben. Weil sie die Bau-Eingabe ändern, erhöhen neue oder geänderte Vorschläge die Modulversion (CONTRIBUTING, „Wann die Modulversion steigt“).

### Gast-Rechte (optional)

Ein Mitglied kann Helfer einladen, auch Menschen ohne Mitgliedschaft (Gäste, [Konzept](../docs/konzept-gastkonten.md)). Damit ein Gast im Modul mitarbeiten kann, nennt das Modul unter `provides.guest_rights` die Rechte, die ein Gastgeber seinen Gästen geben darf:

- 1–8 Rechte, jedes einmal, nur aus `provides.rights`. Mindestens ein Recht aus `provides.rights` bleibt draußen: Nur wer ein solches Recht vereinsweit hat, kann im Modul Gastgeber sein.
- **Nur Rechte, die ohne Objektfreigabe eines Mitglieds keinen Zugriff geben.** Ein Gast-Recht erlaubt höchstens, an dem mitzuarbeiten, was ein Gastgeber dem Gast ausdrücklich freigibt (etwa `imkerei.helfen`: Völker sehen, die ein Halter freigegeben hat). Ein Recht wie „alle Stände lesen“ gehört nie hinein.
- Die Administration bestätigt die Gast-Rechte im Zustimmungsdialog bei der Installation; neue oder erweiterte Gast-Rechte ändern `provides` und brauchen beim Update ihre Zustimmung. Bis dahin gelten die zuletzt bestätigten.
- Gäste stehen nur dann im [Helferverzeichnis](kern-erreichen.md#helferverzeichnis), wenn das Modul bestätigte Gast-Rechte hat. Ein Gast meldet sich nur an, solange er ein wirksames Gast-Recht hat (ein Gastgeber hat ein Recht des Moduls außerhalb von `guest_rights`); sein ID-Token trägt dann `vos_guest: true` und als `vos_rights` nur diese Gast-Rechte ([Anmeldung an Modulen](../docs/module-anmeldung.md#gäste-vos_guest)). Das Modul gibt ihm nur über Objektfreigaben eines Mitglieds Zugriff.

```json
"provides": {
  "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.helfen"],
  "guest_rights": ["imkerei.helfen"]
}
```

Ein installiertes Manifest mit ungültigen Gast-Rechten bleibt gültig; der Kern behandelt das Modul dann wie eines ohne Gast-Rechte und warnt (`provides.guest_rights`). `sdk/vosconform` prüft die Regeln, die sich am Manifest allein prüfen lassen (`vosconform.CheckGuestRights`).

### Moduldaten für den Export-Assistenten (optional)

Ein Modul kann Datenarten für den [Export-Assistenten](../docs/export.md#moduldaten) anbieten, etwa die Völkerliste der Imkerei. Es meldet sie im Manifest unter `provides.exports` an (1–10 Arten): je Art `kind` (`^[a-z][a-z0-9_]{0,31}$`, eindeutig), `name` mit `de` und `en` (je 1–60 Zeichen), `right` (ein Recht aus `provides.rights`; der Kern verlangt es für den Download), `columns` (1–40, je `key` wie `kind`, `name` mit `de` und `en`, `personal`: `true`, wenn die Spalte personenbezogen ist) und `preselected` (mindestens eine Spalte aus `columns`; Spalten mit `personal` sollen nicht vorausgewählt sein). `vos module validate` prüft auch, dass `right` in `provides.rights` steht und Schlüssel eindeutig sind – das kann das Schema nicht.

```json
"provides": {
  "rights": ["imkerei.staende.lesen"],
  "exports": [{
    "kind": "hives",
    "name": { "de": "Völkerliste", "en": "Hive list" },
    "right": "imkerei.staende.lesen",
    "columns": [
      { "key": "apiary", "name": { "de": "Stand", "en": "Apiary" } },
      { "key": "name", "name": { "de": "Name", "en": "Name" } },
      { "key": "notes", "name": { "de": "Notizen", "en": "Notes" }, "personal": true }
    ],
    "preselected": ["apiary", "name"]
  }]
}
```

Der Kern holt die Zeilen mit `GET /vos/club-export/{kind}?subject=…&columns=a,b[&cursor=…]`, Seite für Seite mit je eigenem Aufruf-Token:

- `subject` ist das paarweise Subject des **exportierenden** Kontos für dieses Modul. Das Modul liefert nur, was dieses Konto in seiner Oberfläche sehen darf, und nur die verlangten Spalten in der verlangten Reihenfolge. Ein unbekanntes Subject bekommt `total` 0, leere `rows` und `next` `null`.
- `columns` sind Schlüssel aus dem Manifest, mit Komma getrennt; eine unbekannte oder doppelte Spalte ergibt `400 {"error":"invalid"}`, eine unbekannte Art `404 not_found`, eine andere Methode `405`. Die Prüfung des Tokens kommt wie immer zuerst (`401`).
- Antwort `200`: `total` (Zeilen des ganzen Exports, ganze Zahl ≥ 0), `rows` (höchstens 1000 je Seite; jede Zeile ein Array mit genau so vielen Zellen wie Spalten verlangt), `next` (Cursor der nächsten Seite, `^[A-Za-z0-9_.~-]{1,256}$`, auf der letzten Seite `null`). Eine Zelle ist ein String (höchstens 4096 Zeichen), eine Zahl, `true`/`false` oder `null`, nie ein Objekt oder Array. Höchstens 4 MiB je Seite.
- Der Kern prüft jede Seite (`vosconform.ValidateClubExport`: Vertrag, `module`, `kind`, Zellen je Zeile). `total` der ersten Seite muss höchstens 100 000 sein, mindestens so groß wie ihre Zeilen und ohne `next` gleich ihnen, sonst gilt das Modul als nicht verfügbar. Danach bricht der Kern ab, sobald es insgesamt mehr Zeilen als dieses `total` werden, nach 200 Seiten oder bei einem Cursor, der zum zweiten Mal kommt. Jede Seite hat 30 Sekunden, der ganze Download höchstens 10 Minuten.

Der Endpunkt ist kein Weg für die Auskunft: Die Daten einer Person liefert weiter `/vos/export`.

### Werkzeuge für KI-Anwendungen (optional)

Ein Modul kann lesende Werkzeuge für KI-Anwendungen anbieten, die eine Person über das [MCP-Gateway](../docs/mcp.md#werkzeuge-der-module) mit ihrem Konto verbunden hat. Es meldet sie im Manifest unter `provides.tools` an (1–10 Werkzeuge). **Alle Werkzeuge der Module lesen nur**; ein Feld für Schreibzugriff gibt es nicht.

- `name`: `^[a-z][a-z0-9]*(_[a-z0-9]+)*$`, 1–30 Zeichen, eindeutig (also kein `__` und kein `_` am Rand). Nach außen heißt das Werkzeug `<modul-id>__<name>`, z. B. `imkerei__count_hives`: höchstens 64 Zeichen aus `[a-z0-9_-]`, eindeutig, weil Modul-IDs kein `_` enthalten.
- `title` und `description` mit `de` und `en` (je 1–60 bzw. 1–1024 Zeichen, keine Steuerzeichen). Die KI-Anwendung sieht die englischen Texte, die Zustimmungsseite den Titel in der Sprache der Oberfläche. Beides erreicht das Sprachmodell: Es beschreibt nur, was das Werkzeug liefert, und enthält keine Anweisungen.
- `right`: ein Recht aus `provides.rights`; nur Konten mit diesem Recht sehen und nutzen das Werkzeug.
- `personal`: `true`, wenn das Ergebnis personenbezogene Daten enthält; die Zustimmungsseite weist darauf hin.
- `input`: eingeschränktes JSON Schema, höchstens 4 KiB als JSON: `"type": "object"`, `"additionalProperties": false`, `properties` (0–8, Namen wie Spalten `^[a-z][a-z0-9_]{0,31}$`) und `required` (nur Namen aus `properties`). Jede Eigenschaft hat `type` (`string`, `integer` oder `boolean`) und `description` (1–200 Zeichen); ein String braucht `maxLength` (1–200) und kann `enum` (1–20 Werte) **oder** `"format": "date"` (`JJJJ-MM-TT`) haben, eine ganze Zahl `minimum` und `maximum` (höchstens ±2^53 − 1). Sonst nichts: kein `$ref`, keine Verschachtelung, keine Arrays.

```json
"provides": {
  "rights": ["imkerei.staende.lesen"],
  "tools": [{
    "name": "count_hives",
    "title": { "de": "Völker zählen", "en": "Count hives" },
    "description": { "de": "Zahl der Völker je Status auf den eigenen und geteilten Ständen.", "en": "Number of hives by status on own and shared apiaries." },
    "right": "imkerei.staende.lesen",
    "personal": false,
    "input": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "status": { "type": "string", "description": "Only hives with this status.", "maxLength": 20, "enum": ["active", "dissolved"] }
      }
    }
  }]
}
```

`vos module validate` prüft auch, dass `right` in `provides.rights` steht, Namen eindeutig sind, `required` nur Eigenschaften nennt und das Schema höchstens 4 KiB hat – das kann das Schema nicht.

Der Kern ruft das Werkzeug mit `GET /vos/mcp-tool/{name}?subject=…&input=…` auf, mit eigenem Aufruf-Token je Aufruf:

- `name` ist der Name aus dem Manifest, ohne Modul-ID. **GET statt POST**, weil der Kern keinen Rumpf sendet und das Aufruf-Token über `vos_path` den ganzen Pfad samt Query bindet – damit auch die Eingabe.
- `input` ist die Eingabe als JSON-Objekt (kanonisch: Schlüssel sortiert, ohne Leerraum), base64url ohne Padding; höchstens 1 KiB JSON, damit das Token unter 4096 Zeichen bleibt. Ohne Argumente kommt `{}` (`e30`). Der Kern hat die Eingabe schon gegen `input` geprüft; das Modul prüft trotzdem selbst.
- `subject` ist das paarweise Subject des **aufrufenden** Kontos für dieses Modul. Das Modul liefert nur, was dieses Konto in seiner Oberfläche sehen darf, und **ändert nichts**. Ein unbekanntes Subject bekommt ein leeres Ergebnis (`is_error` `false`), keinen Fehler. Das Modul erfährt nicht, dass es ein Aufruf einer KI-Anwendung ist, und sieht weder deren Token noch Namen.
- Antwort `200`: `result` ist ein JSON-Objekt; die Anwendung bekommt es als `structuredContent` und als JSON-Text. `is_error` `true` heißt ein fachlicher Fehler (etwa „Stand nicht gefunden“), `result` ist dann genau `{"message": "…"}` mit 1–500 Zeichen. Höchstens 64 KiB.
- Fehler: kaputtes `input` (kein base64url, kein JSON-Objekt) oder eine Eingabe, die nicht zum Schema passt, `400 {"error":"invalid"}`; ein unbekanntes Werkzeug `404 not_found`; eine andere Methode `405`; die Prüfung des Tokens kommt wie immer zuerst (`401`).
- Der Kern prüft jede Antwort (`vosconform.ValidateMCPTool`: Vertrag, `module`, `tool`, Objekt, Meldung, Größe) und wartet höchstens 8 Sekunden. Ist das Modul nicht erreichbar, zu langsam oder die Antwort ungültig, bekommt die Anwendung nur „module unavailable“.

### Einrichtungs-Assistent (optional)

Ein Modul, das erst nach ein paar Einstellungen nutzbar ist (Beiträge: Gläubiger-ID, Vereinskonto, Sätze), führt die Verwaltung mit einem Einrichtungs-Assistenten dorthin. Es meldet ihn im Manifest unter `provides.setup` an:

```json
"provides": {
  "rights": ["beitraege.lesen", "beitraege.verwalten"],
  "setup": { "path": "/einrichten", "right": "beitraege.verwalten" }
}
```

- `path`: Pfad des Assistenten unter der Adresse des Moduls, beginnt mit `/`, höchstens 128 Zeichen aus Buchstaben, Ziffern, `/`, `_` und `-`, ohne `//` und `..` (also auch ohne Query und Fragment).
- `right`: ein Recht aus `provides.rights`. Nur Konten mit diesem Recht sehen Karte und Knopf; dasselbe Recht schützt im Modul die Seiten des Assistenten.

`vos module validate` prüft beides. Ein installiertes Manifest mit ungültigem `setup` bleibt gültig, der Kern lässt nur den Assistenten weg (Warnung mit `provides.setup`).

Den Stand des Assistenten speichert **das Modul** in seiner Datenbank, für den ganzen Verein (nicht je Person), und meldet ihn auf `GET /vos/setup`, ohne `subject`, mit Aufruf-Token wie immer:

| `state` | Bedeutung | Kern zeigt |
| --- | --- | --- |
| `open` | noch nicht eingerichtet | Karte „{Modul} einrichten“ unter „Offene Assistenten“, in der Modulübersicht „Einstellungen vornehmen“ |
| `later` | „Später“ gewählt | Karte bleibt, in der Modulübersicht „Einstellungen fortsetzen“ |
| `dismissed` | „Jetzt nicht“ gewählt | keine Karte, in der Modulübersicht „Einstellungen vornehmen“ |
| `done` | eingerichtet | Hinweis „Eingerichtet“ in der Modulübersicht |

- `steps` ist optional: `{"done": n, "total": m}` mit `1 ≤ m ≤ 20` und `0 ≤ n ≤ m`; die Karte zeigt „n von m Schritten erledigt“.
- **Keine Texte, keine URL:** Die Antwort lässt keine weiteren Felder zu (höchstens 4 KiB). Den Titel der Karte baut der Kern aus seinen Texten und dem Modulnamen im Manifest, die Adresse aus der Adresse des Moduls und `path`. So schleust kein Modul Texte oder ein fremdes Ziel ein.
- Eine andere Methode ergibt `405 {"error":"method_not_allowed"}` mit `Allow: GET`; die Prüfung des Tokens kommt wie immer zuerst (`401`).
- Der Kern fragt beim Start, nach einem erfolgreichen Hinzufügen oder Update und im Hintergrund, wenn sein Stand älter als 60 Sekunden ist; je Modul läuft höchstens ein Abruf, mit 8 Sekunden Zeitlimit. Schreibtisch und Modulübersicht lesen nur diesen Stand und warten nie auf das Modul. Antwortet das Modul nicht, falsch oder ist es gestört, gilt der Stand als unbekannt: keine Karte, kein Knopf.

**Hülle in der Oberfläche:** `web/ui` liefert `SetupWizard` (`@vereinos/ui/components/setup-wizard`): Titel, „Schritt n von m“ als Text, Inhalt des Schritts, Zurück/Weiter/Fertig, immer „Später“ und „Jetzt nicht“ und ein Hinweis, wo der Assistent wiederzufinden ist (`hint`, Pflicht). Die Texte kommen als `labels` aus der i18n des Moduls; `busy` sperrt alle Knöpfe, nach einem Schrittwechsel liegt der Fokus auf der Überschrift.

```tsx
<SetupWizard
  title={t('setup.title')}
  step={step}
  steps={3}
  labels={{ step: (n, m) => t('setup.step', { n, m }), back: t('setup.back'), next: t('setup.next'),
            finish: t('setup.finish'), later: t('setup.later'), notNow: t('setup.notNow') }}
  hint={t('setup.hint')} // „Jederzeit fortsetzen unter Verwaltung → Module.“
  busy={saving}
  onBack={back} onNext={next} onFinish={finish}
  onLater={() => save('later')} onNotNow={() => save('dismissed')}
>
  {content}
</SetupWizard>
```

„Später“ speichert `later` (die Karte bleibt), „Jetzt nicht“ `dismissed` (keine Karte; in der Modulübersicht „Einstellungen vornehmen“), „Fertig“ `done`.

### Buchungsvorschläge (optional)

Ein Nebenbuch (Beiträge, Spenden, Ehrenamt) liefert der Kasse Buchungsvorschläge, ohne mit ihr zu sprechen: Die Kasse holt sie über den Kern ab ([Kern erreichen](kern-erreichen.md#buchungsvorschläge)), der Kern ruft dafür zwei Endpunkte der Quelle auf. Das Modul meldet seine Arten im Manifest an; ein Kern-Recht braucht es dafür nicht:

```json
"provides": {
  "ledger": {
    "kinds": [
      { "kind": "fees.collection", "name": { "de": "Beitragseinzug", "en": "Fee collection" }, "personal": false },
      { "kind": "fees.return", "name": { "de": "Rücklastschrift", "en": "Returned debit" }, "personal": true }
    ]
  }
}
```

- `kinds`: 1–10 Arten, jede einmal; `kind` bis 64 Zeichen aus Teilen mit Kleinbuchstaben, Ziffern und `-`, getrennt durch Punkte, jeder Teil beginnt mit einem Buchstaben. `name` in `de` und `en` wie bei den Namen der Rechte (ohne Steuer- und Formatzeichen). `personal` ist Pflicht: `true`, wenn ein Eintrag der Art ein Einzelposten einer Person ist (etwa eine Rücklastschrift), `false` für Summen. `vos module validate` prüft das; `provides` ändert sich bei einem Update nur mit Zustimmung.

```
GET /vos/ledger?after=<seq>&limit=<1..200>
GET /vos/ledger/ids?year=<2000..2100>&after=<seq>&limit=<1..2000>
```

- **Feed** ([vos-ledger.v1](contracts/vos-ledger.v1.json)): `epoch` (zufällig beim Anlegen des Feeds, neu nach einer bestätigten Wiederherstellung), `head` (höchste `seq`) und die Einträge mit `seq > after`, aufsteigend, höchstens `limit`. Ein Eintrag ändert sich nie: Korrekturen sind eine neue `rev` derselben `id` oder ein Eintrag mit `reverses`. `after ≥ head` ergibt eine leere Liste.
- **Ohne direkte Identifikatoren:** keine Namen, IBAN, Mitgliedsnummern, Mandatsreferenzen oder freien Texte. `text` kommt aus festen Vorlagen der Quelle (1–140 Zeichen, ohne Steuer- und Formatzeichen), `date` ist ein echtes Datum, `bank_ref` nennt nur SEPA-Kennungen der Sammelbuchung und `voscamt.LineKey`.
- **IDs eines Jahres** ([vos-ledger-ids.v1](contracts/vos-ledger-ids.v1.json)): `seq`, `id` und `rev` aller Einträge mit `date` in `year` und `seq > after`, aufsteigend, höchstens `limit`; eine Seite kürzer als `limit` ist die letzte. Gleiche `epoch` wie der Feed.
- Höchstens 256 KiB je Antwort, binnen 8 Sekunden. Nur `GET` (sonst `405` mit `Allow: GET`), falsche Parameter (`after` keine Zahl ab 0, `limit` außerhalb, `year` fehlt oder außerhalb) `400 {"error":"invalid"}`; das Token wird wie immer zuerst geprüft.
- Die Einzelposten sind pseudonyme personenbezogene Daten: Zweck und Frist nennt das Modul unter `/vos/records`.

### Selbstbedienung (optional)

Manche Module haben eine Seite für jedes Mitglied, auch ohne Recht im Modul, etwa „Meine Spenden“ der Spenden. Damit Mitglieder sie finden, meldet das Modul **genau eine** solche Seite im Manifest unter `provides.self_service` an:

```json
"provides": {
  "rights": ["spenden.lesen", "spenden.erfassen"],
  "self_service": { "path": "/mine", "name": { "de": "Meine Spenden", "en": "My donations" } }
}
```

- `path`: Pfad der Seite unter der Adresse des Moduls, wie bei `provides.setup`: beginnt mit `/`, höchstens 128 Zeichen aus Buchstaben, Ziffern, `/`, `_` und `-`, ohne `//` und `..`, also ohne Schema, Host, Punkt, Query und Fragment.
- `name`: Name der Seite in `de` und `en`, je 1–40 Zeichen, ohne Steuer- und Formatzeichen.
- Ein Objekt, keine Liste: höchstens eine Seite je Modul. `vos module validate` prüft das Feld. Ein installiertes Manifest mit ungültigem `self_service` bleibt gültig, der Kern lässt nur die Seite weg (Warnung mit `provides.self_service`).

**Was das Feld tut:** Der Kern zeigt jedem Konto mit Mitglied, das kein Gast ist, einen Link auf die Seite: in der [Leiste](topbar.md) im Raster unter „Für mich“ und auf dem Schreibtisch in der Kachel „Für mich“ (`core.selfservice`, [Schreibtisch](../docs/schreibtisch.md#kacheln)). Das gilt nur, solange der Kern die Oberfläche des Moduls ausliefert. Den Link setzt der Kern selbst aus der Adresse des Moduls und `path` zusammen; die Leiste prüft ihn noch einmal.

**Was es nicht tut:** Es gewährt kein Recht, kein Token und keine Daten. Das Modul erscheint dadurch nicht unter den Apps, und der Kern sagt dem Modul nicht, wer den Link sieht. Gäste und Konten ohne Mitglied (auch die Verwaltung) sehen den Link nicht.

**Die Seite prüft selbst:** Wer die Seite öffnet, meldet sich wie sonst über OIDC an. Das Modul ordnet das `sub` der Sitzung über die Verzeichnisse des Kerns einem Mitglied zu (etwa das Register mit `core.register.read`, [Kern erreichen](kern-erreichen.md)) und zeigt nur dessen Daten. Ohne zugeordnetes Mitglied (auch bei einem Gast, Claim `vos_guest`) zeigt es nichts Persönliches. Welche Daten es gibt, entscheidet allein das Modul; der Status des Mitglieds spielt für den Link keine Rolle.

**Zustimmung:** `provides` ändert sich bei einem Update nur mit Zustimmung. Eine neue oder geänderte Seite macht das Modul für alle Mitglieder sichtbar, deshalb sieht die Verwaltung das vorher im Vergleich („… Seiten für alle Mitglieder“).

**Mindest-Kernversion:** das erste Release mit K-S1, also das erste nach 2026.11.14. Ein älterer Kern oder Supervisor lehnt ein Manifest mit `self_service` ab (`provides` kennt dort das Feld nicht): Installation und Update scheitern dann sauber, die alte Version läuft weiter. Ein Manifest-Feld für die Mindest-Kernversion gibt es noch nicht; das Modul nennt sie in README, Hilfe und Release-Hinweis.

### Import von Listen (optional)

Ein Modul kann Listen anbieten, die der Verein aus einer Tabelle übernimmt (CSV, Excel, LibreOffice). Lesen der Datei, Zuordnen der Spalten, Suche nach Mitgliedern und Rückfragen macht der Import-Dienst des Kerns; das Modul prüft nur Zeilen und legt sie an. Es meldet seine Listen unter `provides.imports` an, nur mit `"contract": 3`:

```json
"contract": 3,
"provides": {
  "rights": ["hunde.lesen", "hunde.pflegen"],
  "imports": [{
    "kind": "dogs",
    "name": { "de": "Hunde", "en": "Dogs" },
    "right": "hunde.pflegen",
    "fields": [
      { "key": "chip", "name": { "de": "Chipnummer", "en": "Chip number" }, "description": { "de": "Die 15 Ziffern aus dem Heimtierausweis.", "en": "The 15 digits in the pet passport." }, "type": "text", "required": true, "max_length": 15, "headers": ["Chip", "Chip-Nr."] },
      { "key": "born", "name": { "de": "Wurftag", "en": "Date of birth" }, "type": "date" },
      { "key": "handler", "name": { "de": "Hundeführer", "en": "Handler" }, "type": "member", "required": true, "headers": ["Hundeführer"], "number_headers": ["Mitgliedsnummer"] }
    ],
    "unique": ["chip"]
  }]
}
```

| Feld | Inhalt |
| --- | --- |
| `kind`, `key` | Kennung der Liste (höchstens 10 je Modul) und des Feldes (1–30 je Liste): `^[a-z][a-z0-9_]{0,31}$`, eindeutig |
| `name` | bei Liste und Feld, `de` und `en` mit je 1–60 Zeichen. Zwei Listen des Moduls heißen in keiner Sprache gleich. Aus den Namen der Felder entsteht die Vorlage für die Tabelle; darum darf ein Feldname, egal in welcher Sprache, weder Name noch Spaltenname (`headers`, `number_headers`) eines anderen Felds der Liste sein. Die eigenen `headers` dürfen ihn wiederholen, die eigenen `number_headers` nicht. Groß- und Kleinschreibung und Leerzeichen am Rand zählen nicht. |
| `description` (optional) | bei Liste und Feld, `de` und `en` mit je 1–200 Zeichen, ohne Zeilenumbruch. Beim Feld ist es ein kurzer Hilfetext für die Person, die importiert: was hineingehört und wo es steht. |
| `right` | das Recht aus `provides.rights`, das ein Import dieser Liste braucht |
| `after` (optional) | Listen dieses Moduls, die vorher importiert werden sollen, ohne Kreis |
| `type` | `text`, `date` oder `member` |
| `required` (optional) | Die Datei muss die Spalte haben und jede Zeile dort einen Wert. |
| `max_length` (optional, nur `text`) | 1–1000 Zeichen, sonst 200 |
| `headers` (optional) | höchstens 10 übliche Spaltennamen mit je höchstens 100 Zeichen, jeder nur einmal je Liste, Groß- und Kleinschreibung egal. Bei `member` sind es die Spaltennamen des Namens. |
| `number_headers` (optional, nur `member`) | übliche Spaltennamen der Mitgliedsnummer, dieselben Grenzen |
| `unique` | 1–3 Pflichtfelder, die zusammen einen Eintrag eindeutig machen |

**Keine Liste für Einsätze und keine für Daten einer gesuchten Person.** Solche Daten kommen nie aus einer Tabelle in ein Modul. Bei Modulen anderer Anbieter kann der Kern das nicht prüfen; die Verantwortung liegt beim Anbieter und beim Verein.

Der Kern ruft zwei Adressen auf, beide mit dem paarweisen Subject des importierenden Kontos und einem Inhalt, den das Token schützt ([Prüfung im Modul](#prüfung-im-modul), Schritt 6):

```
POST /vos/import/{kind}/check?subject=…   prüft, speichert nichts
POST /vos/import/{kind}/save?subject=…    legt alle Zeilen an oder keine
```

**Anfrage** (`vos-import-rows.v1`, höchstens 4 MiB):

```json
{ "contract": "vos-import-rows.v1", "kind": "dogs", "rights": ["hunde.pflegen"],
  "columns": ["chip", "born", "handler"],
  "rows": [{ "row": 2, "cells": ["276098100000001", "2022-05-01", "<pseudonym>"] }],
  "state": "<nur bei save>" }
```

- `rights`: die Rechte des Kontos an diesem Modul in diesem Augenblick. `columns`: die zugeordneten Felder, zugleich die Reihenfolge der Zellen. `row`: Nummer der Zeile in der Datei, jede nur einmal; 1–5000 Zeilen.
- Eine Zelle ist Text oder `null` (leer). `date` kommt immer als `YYYY-MM-DD`, `member` als [Pseudonym des Mitglieds](#mitglieder-ohne-konto) bei diesem Modul, dasselbe wie bei `subject_kind=member`.
- `check` enthält unter Umständen nur die Zeilen, an denen der Kern nichts zu beanstanden hat; `save` immer alle.

**Antwort auf `check`** (`vos-import-check.v1`, höchstens 1 MiB):

```json
{ "contract": "vos-import-check.v1", "module": "hunde", "kind": "dogs",
  "new": 40, "existing": [7, 9], "failed": 1,
  "errors": [{ "row": 12, "column": "chip", "message": { "de": "Die Chipnummer braucht 15 Ziffern. Bitte in der Tabelle ergänzen.", "en": "The chip number needs 15 digits. Please complete it in the table." } }],
  "state": null }
```

- Jede Zeile zählt genau einmal: `new` + Länge von `existing` + `failed` = Zahl der Zeilen. `errors` nennt höchstens 500 Fehler, `column` ist `null`, wenn der Fehler die ganze Zeile betrifft. Eine Zeile darf mehrere Fehler haben und zählt in `failed` einmal.
- `message` hat 1–200 Zeichen je Sprache, ohne Steuer- und Formatzeichen, und nennt **nie das Pseudonym** eines Mitglieds. Sie sagt in Alltagssprache, was in der Tabelle zu ändern ist, mit dem `name` des Felds statt seinem `key`; lesen werden sie Menschen aus Kasse und Vorstand.
- `state` (`^[A-Za-z0-9_-]{16,128}$`) ist ein Fingerabdruck über die Zeilen und den Stand des Moduls, den nur das Modul versteht. Er ist genau dann `null`, wenn `failed` größer als 0 ist: Mit Fehlern gibt es kein Speichern.

**Antwort auf `save`** (`vos-import-save.v1`, höchstens 64 KiB): `{"contract":"vos-import-save.v1","module":"hunde","kind":"dogs","status":"saved","created":40,"existing":2}`. Bei `saved` ergeben `created` und `existing` zusammen alle Zeilen. Passt `state` nicht mehr, ist die Antwort `"status":"changed"` mit zweimal 0, und nichts ist gespeichert. Findet `save` einen Zeilenfehler, ist die Antwort ebenfalls `changed`; die Fehler zeigt das nächste `check`.

**Pflichten des Moduls:**

1. **Nur anlegen, nie ändern.** Ob es einen Eintrag schon gibt, entscheiden allein die Felder aus `unique`. Weichen andere Zellen ab, bleibt der Eintrag trotzdem, wie er ist.
2. Kommt dasselbe eindeutige Merkmal in einer Anfrage zweimal vor, ist das ein Fehler der späteren Zeile.
3. `save` prüft Recht, Zeilen und `state` **noch einmal in derselben Transaktion**, in der es speichert. Ein eindeutiger Index der Datenbank sichert das Merkmal zusätzlich.
4. Nach 30 Sekunden bricht das Modul ab und rollt zurück. Der Kern wartet 35 Sekunden, auch auf die Header.
5. Ein Inhalt mit falschem Wert in einer Zelle (leeres Pflichtfeld, unmögliches Datum, zu lang) ist ein Fehler der Zeile, kein `400`. `400` gilt für eine Anfrage, die den Vertrag nicht einhält.
6. Weder Zeilen noch Subject, `state` oder Meldungen gehören in ein Log.

**Unklarer Ausgang:** Bricht die Verbindung nach dem Senden von `save` ab, weiß der Kern nicht, ob gespeichert wurde. Er wiederholt den Aufruf nie von selbst, sondern lässt neu prüfen: Sind die Zeilen da, stehen sie alle in `existing`, sonst alle in `new`. Das geht nur auf, wenn das Modul alle Zeilen in einer Transaktion speichert.

**Zustimmung:** Eine Liste mit einem Feld `type: member` ruft der Kern erst auf, wenn die Verwaltung für genau diese Liste zugestimmt hat. Ändert ein Update Name oder Recht der Liste oder Schlüssel, Name oder Art eines Felds, braucht es eine neue Zustimmung; Hilfetexte, `headers` und Grenzen dürft ihr ohne sie ändern.

**Löschung während `save`:** Solange der Kern auf `save` wartet, ruft er `/vos/erase` des Moduls nicht auf, bei unklarem Ausgang bis 40 Sekunden nach dem Beginn. Ein Modul, das nach 30 Sekunden abbricht (Pflicht 4), speichert deshalb nie ein schon gelöschtes Mitglied.

Im Kern liegen die Aufrufe in `core/internal/modcall` (`ImportCheck`, `ImportSave`); nur der Import-Dienst ruft sie ([Import in Module](../docs/import.md#import-in-module)). Seine Oberfläche steht unter Verwaltung → Import.

### Mitglieder ohne Konto

Ein Modul mit `core.memberships.read`, `core.register.read` oder einer [Import-Liste](#import-von-listen-optional) mit einem Feld `type: member` kennt Mitglieder auch ohne Konto, unter ihrem Pseudonym für dieses Modul ([Kern erreichen](kern-erreichen.md#zugehörigkeiten)). Für sie ruft der Kern Export, Dateien und Löschung mit einem zweiten Parameter auf:

```
GET  /vos/export?subject=<pseudonym>&subject_kind=member
GET  /vos/export/files/{id}?subject=<pseudonym>&subject_kind=member
POST /vos/erase?subject=<pseudonym>&subject_kind=member
```

- **Vorgabe:** Fehlt `subject_kind`, ist `subject` das paarweise Subject eines Kontos (`account`), wie bei jedem Modul. Für Konten schickt der Kern den Parameter nie; die Aufrufe sind dieselben wie ohne Mitglieder.
- **Unbekannter Wert:** Ein anderer Wert als `account` oder `member`, oder `subject_kind` mehrfach, ergibt `400 {"error":"invalid"}`.
- **Rückmeldung:** Die Antwort auf einen Aufruf mit `subject_kind=member` enthält `"subject_kind":"member"` in der Hülle (`vos-export.v1`, `vos-erase.v1`). Fehlt es, wertet der Kern die Löschung als `invalid_response` und wiederholt sie, die Auskunft zeigt den Teil mit dem Status `error` (Code `subject_kind`). So meldet kein Modul „gelöscht“, das das Pseudonym als Subject eines Kontos gedeutet und darum nichts gefunden hat. Bei einem Konto darf die Antwort `"subject_kind":"account"` enthalten oder es weglassen.
- **Welche Module:** Der Kern merkt sich jedes Modul, das eine der beiden Berechtigungen oder eine Import-Liste mit Mitgliedsfeld je im Manifest hatte, bis es mit seinen Daten entfernt ist (`remove --purge`). Es bekommt die Löschung jedes Mitglieds, auch nachdem die Berechtigung entzogen, die Liste weggefallen oder das Modul ohne `--purge` entfernt wurde. Ein Mitglied mit Konto wird zweimal gelöscht: das Konto mit seinem `sub`, das Mitglied mit seinem Pseudonym.
- Ein Modul ohne diese Berechtigungen und ohne solche Liste bekommt nie `subject_kind=member` und muss den Parameter nicht kennen.

### Methoden, Subject und Fehler

Die Prüfung des Tokens kommt immer zuerst: Ohne gültiges Token gibt es die [Ablehnung](#ablehnung) mit `401`, auch für falsche Methoden und unbekannte Pfade. Mit gültigem Token:

| Fall | Antwort |
| --- | --- |
| andere Methode als oben | `405 {"error":"method_not_allowed"}` mit `Allow` |
| unbekannter Pfad unter `/vos/` | `404 {"error":"not_found"}` |
| `subject` fehlt, ist leer, länger als 256 Zeichen oder mehrfach da (nicht bei `/vos/setup`, das kein `subject` hat) | `400 {"error":"subject_required"}` |
| `subject_kind` weder `account` noch `member` oder mehrfach da | `400 {"error":"invalid"}` |
| `/vos/club-export/{kind}`: Spalte unbekannt oder doppelt | `400 {"error":"invalid"}` |
| `/vos/mcp-tool/{name}`: `input` kaputt oder passt nicht zum Schema | `400 {"error":"invalid"}` |
| `/vos/import/{kind}/…`: `rights` ohne das Recht der Liste | `403 {"error":"forbidden"}` |
| `/vos/import/{kind}/…`: unbekannte Liste | `404 {"error":"not_found"}` |
| `/vos/import/{kind}/…`: Inhalt fehlt oder passt nicht zum Schema, andere Liste als im Pfad, Spalte unbekannt oder doppelt, Pflichtfeld nicht in `columns`, Zeilennummer doppelt, `state` bei `check` oder keiner bei `save` | `400 {"error":"invalid"}` |
| unbekanntes oder unmöglich geformtes Subject | `200` mit derselben Form wie bei einem bekannten (kein Rückschluss auf die Existenz) |
| Fehler im Modul | `500 {"error":"internal"}` |
| Modul vorübergehend nicht bereit | `503 {"error":"unavailable"}` |

Fehler tragen nur den Code: nie das Subject, Inhalte oder einen Grund in Worten.

### Header, Zeiten, Größen

- Jede JSON-Antwort hat `Content-Type: application/json`, `Cache-Control: no-store` und `X-Content-Type-Options: nosniff`; Dateien aus `files` ebenfalls `no-store` und `nosniff`.
- Das Modul antwortet binnen 30 Sekunden (`modcall.TotalTimeout`), die Header kommen binnen 15 Sekunden. Ausnahme [Import](#import-von-listen-optional): Das Modul bricht nach 30 Sekunden ab, der Kern wartet 35 Sekunden (`modcall.ImportTimeout`), auch auf die Header.
- Höchstens 32 MiB Export-JSON, 1 MiB Verarbeitungsverzeichnis, 64 KiB Antwort der Löschung; beim Import 4 MiB Anfrage, 1 MiB Antwort der Prüfung und 64 KiB Antwort des Speicherns. Der Kern setzt Zeiten und Größen beim Einsammeln durch.

### Versionen

`contract` ist Pflicht. Eine inkompatible Änderung bekommt ein neues Schema `…v2` daneben, `v1` bleibt gültig. Neue Felder kommen nur in `data`, nie in die Hüllen; einzige Ausnahme ist das optionale `subject_kind` von `vos-export.v1` und `vos-erase.v1`, das ältere Antworten nicht ungültig macht. So kam `vos-records.v2` neben `vos-records.v1`: alle Felder von v1 und dazu `toms`, `recipient_categories` und `third_country_transfers`.

### Konformitätsprüfung

Das Go-Paket `sdk/vosconform` (nur Standardbibliothek, von Modulen importierbar) prüft ein Modul gegen diese Regeln, wie die Paketprüfung von YunoHost alle Pakete mit demselben Lauf prüft:

- `vosconform.Validate(contract, body)` prüft eine Antwort gegen das eingebettete Schema (die von den Verträgen genutzte Teilmenge von JSON Schema; ein Schema mit anderen Schlüsselwörtern lehnt es ab, statt es ungeprüft durchzulassen) und bei `vos-records` die Eindeutigkeit der IDs. Fehler nennen Stelle und Regel, nie Werte. Die Konstanten `vosconform.Records` und `vosconform.RecordsV2` nennen die beiden Verträge des Verzeichnisses; `vosconform.RecordsContract(body)` liest `contract` einer Antwort von `/vos/records` und gibt `vos-records.v1` oder `vos-records.v2` zurück, für alles andere einen Fehler.
- `vosconform.ValidateClubExport(body, module, kind, columns)` prüft eine Seite von `/vos/club-export/{kind}`: höchstens 4 MiB, Schema `vos-club-export.v1`, `module` und `kind` wie verlangt und `columns` Zellen je Zeile.
- `vosconform.ValidateMCPTool(body, module, tool)` prüft eine Antwort von `/vos/mcp-tool/{name}`: höchstens 64 KiB, Schema `vos-mcp-tool.v1`, `module` und `tool` wie verlangt und bei `is_error` nur eine Meldung von 1–500 Zeichen.
- `vosconform.ValidateSetup(body, module)` prüft eine Antwort von `/vos/setup`: höchstens 4 KiB, Schema `vos-setup.v1` (Konstante `vosconform.Setup`), `module` wie verlangt und `steps.done` höchstens `steps.total`.
- `vosconform.ValidateLedger(body, module, kinds, after, limit)` prüft eine Seite von `/vos/ledger`: höchstens 256 KiB (`vosconform.MaxLedgerAnswer`), Schema `vos-ledger.v1` (Konstante `vosconform.Ledger`), `module` wie verlangt, höchstens `limit` Einträge, `seq` streng steigend mit `after < seq ≤ head`, `kind` aus `kinds`, `text` ohne Steuer- und Formatzeichen, `date` ein echtes Datum, `reverses` nicht der Eintrag selbst und jedes Paar `(id, rev)` einmal. `vosconform.ValidateLedgerIDs(body, module, year, after, limit)` prüft eine Seite von `/vos/ledger/ids` ebenso (`year` wie verlangt, ohne `head`, `kind`, `text` und `date`). Die Grenzen stehen in `MaxLedgerPage` (200) und `MaxLedgerIDsPage` (2000).
- `vosconform.ValidateImportRequest(body, kind, save)` prüft eine Anfrage an `/vos/import/{kind}/…`: höchstens 4 MiB, Schema `vos-import-rows.v1`, `kind` wie im Pfad, `state` genau bei `save`, jede Spalte und Zeilennummer einmal, eine Zelle je Spalte. Ein Modul nutzt sie direkt in seinem Handler; `vosconform.ParseImportList(manifest, kind)` und `ImportList.CheckColumns` prüfen dazu die Spalten gegen das eigene Manifest. `ValidateImportCheck` und `ValidateImportSave` prüfen die Antworten gegen die Anfrage, so wie es der Kern tut.
- `conformtest.Run(t, call, opts)` aus dem Unterpaket `sdk/vosconform/conformtest` führt in einem Go-Test alle Prüfungen aus: Formen von Verzeichnis, Export und Löschung, gleiche Form für ein unbekanntes Subject, Fehler bei falschem Subject, falscher Methode und unbekanntem Pfad, zweifache Löschung mit gleicher Antwort, Export danach nur mit den Daten der `retained`-Einträge und die Dateien aus `files`. Das Verzeichnis prüft es gegen den Vertrag, den die Antwort nennt; mit `RequireRecordsV2: true` fällt ein Modul mit `vos-records.v1` durch. `call` schickt die Anfrage mit einem gültigen Aufruf-Token (signiert mit dem Test-Helfer des Moduls); `opts` nennt die Modul-ID, ein Subject mit Testdaten (es wird gelöscht), eines ohne und, falls etwas bleiben muss, die erwarteten `retained`-IDs mit den Schlüsseln in `data`, die danach noch Daten haben dürfen. Mit `Raw` (schickt Methode und Ziel mit genau dem übergebenen `Authorization`-Header, leer: keiner) prüft es vorher `GET /vos/health`, `/vos/records`, `/vos/export?subject=…` und `POST /vos/erase?subject=…` ohne Token und mit einem gefälschten: jeweils `401`, `WWW-Authenticate: Bearer` und genau `vosauth.RejectBody`; danach hat der Export des Subjects noch Daten, die abgelehnte Löschung hat also nichts gelöscht. Nennt `opts` dazu `Issuer` und `Kid` des Test-Kerns, unterscheidet sich das gefälschte Token nur in der Signatur. Ein Modul, das Mitglieder ohne Konto kennt, setzt `MemberSubject` (Pseudonym mit Testdaten, es wird gelöscht) und `UnknownMemberSubject` (eines ohne): Dann laufen Export, Dateien, gleiche Form, zweifache Löschung und Export danach auch mit `subject_kind=member`, jede Antwort muss `"subject_kind":"member"` zurückmelden, und ein unbekannter oder doppelter `subject_kind` muss `400 invalid` ergeben. Ein Modul, das den Parameter übergeht, fällt durch: Es findet unter dem Pseudonym keine Daten und meldet nichts zurück. Ohne die beiden Optionen läuft alles wie bisher; die Antworten für Konten dürfen dann nur nie `"subject_kind":"member"` enthalten. Es liegt in einem eigenen Paket, weil es `testing` braucht: So bindet der Kern, der mit `vosconform.Validate` Antworten prüft, `testing` nicht in sein Programm ein.

```go
conformtest.Run(t, call, conformtest.Options{
	ModuleID: "imkerei", Subject: anna, UnknownSubject: "never-seen",
	Retained:         []string{"medicine_record_holds"},
	RetainedData:     map[string][]string{"medicine_record_holds": {"heldMedicineRecords"}},
	RequireRecordsV2: true,
	Raw:              raw, // ohne oder mit gefälschtem Token
	Issuer:           issuer,
	Kid:              key.Kid,
})
```

Imkerei und Chat bestehen den Lauf in ihren Tests, beide mit `vos-records.v2` und `Raw`.

Module mit `provides.exports` rufen je Art zusätzlich `conformtest.ClubExport(t, call, conformtest.ClubExportOptions{ModuleID, Kind, Columns, Subject, UnknownSubject, Raw})` auf: alle Seiten des Subjects mit allen Spalten bis `next` `null` (Zahl der Zeilen = `total`, kein Cursor zweimal, höchstens 200 Seiten), dieselben Zeilen mit umgekehrter Spaltenfolge und mit einer Spalte, keine Zeilen für das unbekannte Subject, `400 invalid` für eine unbekannte und eine doppelte Spalte, `404 not_found` für eine unbekannte Art, `400 subject_required` ohne Subject, `405` für `POST` und mit `Raw` `401` ohne Token. Der Lauf ändert keine Daten. Die Imkerei besteht ihn mit der Völkerliste (`TestVosClubExportConformance`).

Module mit `provides.tools` rufen je Werkzeug `conformtest.MCPTool(t, call, conformtest.MCPToolOptions{ModuleID, Tool, Input, Subject, UnknownSubject, Raw})` auf: eine gültige Antwort für das Subject mit `Input`, eine gültige Antwort ohne `is_error` für das unbekannte Subject, `400 invalid` für `input` ohne base64url, ohne JSON und ohne Objekt, `404 not_found` für ein unbekanntes Werkzeug, `400 subject_required` ohne Subject, `405` für `POST` und mit `Raw` `401` ohne Token. `conformtest.MCPToolTarget(name, subject, input)` baut das Ziel so, wie der Kern es schickt. Der Lauf ändert keine Daten.

Module mit `provides.setup` rufen `conformtest.Setup(t, call, conformtest.SetupOptions{ModuleID, Raw})` auf: eine gültige Antwort auf `GET /vos/setup`, `405` für `POST` und mit `Raw` `401` ohne und mit gefälschtem Token (mit `Issuer`, `Kid` und `Now` wie bei `Options`). Der Lauf ändert nichts.

Module mit `provides.ledger` rufen `conformtest.Ledger(t, call, conformtest.LedgerOptions{ModuleID, Kinds, Year, Raw, Issuer, Kid, Now})` auf: den Feed mit kleinem `limit` seitenweise bis `head` unter einer `epoch`, jede Seite mit `ValidateLedger`, `after=head` leer, die IDs von `Year` seitenweise bis zur kürzeren Seite mit genau den `(id, rev)` der Feed-Einträge dieses Jahres, `405` für `POST`, `400 invalid` für falsche Parameter und mit `Raw` `401` ohne und mit gefälschtem Token. `Year` muss mindestens einen Eintrag haben. `conformtest.LedgerTarget(after, limit)` und `conformtest.LedgerIDsTarget(year, after, limit)` bauen die Ziele so, wie der Kern sie schickt. Der Lauf ändert nichts.

Module mit `provides.imports` rufen je Liste `conformtest.Import(t, call, conformtest.ImportOptions{Manifest, Kind, Subject, Rights, NewRow, InvalidRow, Count, Stored, Raw})` auf. `call` nimmt zusätzlich Kontext und Inhalt; das Token dafür macht `vosauthtest.Key.CallTokenBody`. Weil der Lauf Aufrufe abbricht, muss das Modul hinter einem echten Server laufen (`httptest.NewServer`) und `call` bei abgelaufenem Kontext `nil` zurückgeben. `NewRow` liefert jedes Mal eine neue gültige Zeile, `InvalidRow` ist eine, die das Modul ablehnen muss, `Count` zählt die Einträge, `Stored` gibt den gespeicherten Eintrag zu einer Zeile als Text (daran erkennt der Lauf eine unerlaubte Änderung), und `Raw` schickt einen Inhalt mit einem Token für einen anderen Inhalt oder ohne den Claim. Geprüft wird:

- `check` speichert nichts, `save` legt genau die neuen Zeilen an, vorhandene Einträge bleiben unverändert; eine ungültige Zeile, ein doppeltes Merkmal oder ein alter `state` speichern nichts,
- `403` ohne das Recht der Liste, die Fehler der Tabelle oben, und kein Speichern ohne oder mit falsch geschütztem Inhalt,
- keine Antwort nennt das Subject oder ein Pseudonym,
- der unklare Ausgang: Der Lauf verwirft eine Antwort von `save`, bricht andere zu verschiedenen Zeiten ab und schickt eine zweimal zugleich. Danach sind alle Zeilen da oder keine, und nach erneutem Prüfen und Speichern jede genau einmal.

Die angelegten Zeilen bleiben im Test-Modul. Den Abbruch nach 30 Sekunden prüft der Lauf nicht.

## Ausprobieren

`vos-core module-health <id>` ruft `GET /vos/health` des Moduls mit einem Aufruf-Token auf und zeigt Statuscode und Dauer (siehe [Kommandozeile](../docs/cli.md#server-befehl-modul-prüfen)). Antwortet das Modul mit `401`, passen meist Uhrzeit, Aussteller oder JWKS nicht.

## Schlüssel

Der Signaturschlüssel ist der der Anmeldung. Wird `core.key` ersetzt, erzeugt der Kern beim Start einen neuen Schlüssel mit neuem `kid`; Module laden den JWKS dann nach (Schritt 2). Tokens laufen nach 60 Sekunden ab, gespeichert wird keines.

Einen eigenen Schlüssel für verschlüsselte Felder (etwa IBANs) bekommt ein Modul mit `"data_key": true` vom Kern, abgeleitet aus `core.key`; dazu die Markierung, ob seine Daten zurückgespielt wurden. Vertrag: [Datenschlüssel und Restore-Markierung](datenschluessel.md).
