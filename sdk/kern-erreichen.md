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
| `POST /api/v1/module/counters` | [Zähler der oberen Leiste](counters.md) |
| `/api/v1/module/calendar/…` | [Termine](calendar.md) |
| `/api/v1/module/inbox/…` | [Postfach](inbox.md) |
| `/api/v1/module/mail/…` | [E-Mail an Mitglieder](mail.md) (nur hier) |
| `GET /api/v1/module/club` | [Vereinsname](#vereinsname), ohne Berechtigung (nur hier) |
| `GET /api/v1/module/members` | [Mitgliederverzeichnis](#mitgliederverzeichnis) (nur hier, nicht über die öffentliche Adresse) |
| `GET /api/v1/module/roles` | [Rollenverzeichnis](#rollenverzeichnis) (nur hier, nicht über die öffentliche Adresse) |
| `GET /api/v1/module/helpers` | [Helferverzeichnis](#helferverzeichnis) (nur hier, nicht über die öffentliche Adresse) |
| `GET /api/v1/module/departments` | [Abteilungen und Beitragsarten](#abteilungen-und-beitragsarten) (nur hier, nicht über die öffentliche Adresse) |
| `GET /api/v1/module/memberships` | [Zugehörigkeiten](#zugehörigkeiten) (nur hier) |
| `GET /api/v1/module/register` | [Mitgliederregister](#mitgliederregister) (nur hier) |
| `POST /api/v1/module/addresses` | [Anschrift](#anschrift) einzelner Mitglieder (nur hier) |
| `GET /api/v1/module/ledger…` | [Buchungsvorschläge](#buchungsvorschläge) anderer Module (nur hier) |

Alles andere ergibt `404` mit `{"error":"not_found"}`: `/oidc/authorize` (dorthin geht der Browser über die öffentliche Adresse), die Verwaltung, die übrige API des Kerns und `/vos/*`.

## Wer fragt

Der Kern erkennt das Modul an der Verbindung, nicht an dem, was es schickt: Jedes Modul hat seinen eigenen Weg zum Kern. An den Modul-APIs und am Token-Endpunkt meldet sich das Modul wie gewohnt mit `client_id` und `client_secret` an (HTTP Basic); die Client-Daten eines anderen Moduls ergeben dort `401 invalid_client`, dessen Access-Token am UserInfo-Endpunkt `401 invalid_token`. Cookies und `X-Forwarded-*` entfernt der Kern, sie zählen nicht.

## Vereinsname

Ein Modul, das den Namen des Vereins zeigen oder drucken will (etwa die Kasse auf ihren Berichten), holt ihn beim Kern, statt ihn in seinen Einstellungen ein zweites Mal pflegen zu lassen:

```
GET http://core:8080/api/v1/module/club
Authorization: Basic <client_id:client_secret>
```

```json
{"name":"TSV Musterstadt e. V."}
```

- **Vertrag** [`vos-club.v1`](contracts/vos-club.v1.json): genau ein Feld `name`, ein String mit 0 bis 100 Zeichen, so wie die Administration ihn gesetzt hat (ohne Leerraum am Rand). Solange der Verein keinen Namen hat, ist er `""`. Weitere Felder gibt es nicht; ein neues käme als `vos-club.v2`.
- **Keine Berechtigung.** Jedes installierte Modul mit gültigem Client bekommt den Namen, ohne Eintrag unter `permissions` und ohne Zustimmung bei der Installation. Der Name ist ohnehin öffentlich: `GET /api/v1/club` ohne Anmeldung, die Anmeldeseite, Einladungs- und Modul-Mails. Farbe, Gäste-Schalter, Anschrift oder Logo gibt die Route **nicht** heraus (eine Anschrift des Vereins führt der Kern nicht).
- **ETag** wie beim [Mitgliederverzeichnis](#mitgliederverzeichnis): starkes `ETag`, `Cache-Control: private, no-cache`, `304` auf `If-None-Match`. Ein Modul hält den Namen höchstens eine Minute im Speicher und fragt danach mit `If-None-Match` neu.
- **Älterer Kern.** Ein Kern vor dieser Route antwortet `404`. Das Modul zeigt dann keinen Namen und läuft ohne Fehler weiter; genauso, wenn der Kern nicht antwortet oder die Antwort nicht zum Vertrag passt. Eine Mindest-Kernversion braucht es dafür nicht.
- **Datenschutz.** Der Name eines Vereins ist eine Organisationsangabe ([Der Verein](../docs/verein.md#vereinsname-für-module)). Ein Modul speichert ihn nicht dauerhaft (nicht in seiner Datenbank) und schreibt ihn nicht ins Log. Der Kern protokolliert einzelne Abrufe nicht und schreibt keinen Eintrag ins Prüfprotokoll; die Ratenbegrenzung des Rückwegs gilt.

**Fehler** (Body `{"error":"…"}`):

| Status | Wann |
| --- | --- |
| `401 invalid_client` | Basic-Auth fehlt, ist falsch oder gehört zu einem anderen Modul (mit `WWW-Authenticate`) |
| `400 invalid_request` | ein Query-Parameter |
| `404 not_found` | nicht über den Rückweg, oder ein älterer Kern |
| `405` | andere Methode als `GET` oder `HEAD` (mit `Allow: GET, HEAD`) |

## Mitgliederverzeichnis

Ein Modul, das Personen auswählen lässt (etwa ein Direktgespräch im Chat oder Halter und Helfer in der Imkerei), kennt sonst nur die Person, die sich gerade anmeldet. Mit der Berechtigung `core.members.read` im Manifest holt es die Liste aller aktiven Konten:

```
GET http://core:8080/api/v1/module/members
Authorization: Basic <client_id:client_secret>
```

```json
{"members":[{"sub":"3q2-…","name":"Erika"},{"sub":"Zk9…","name":"Max"}]}
```

- **`sub`** ist dieselbe pseudonyme Kennung wie im ID-Token des Moduls (je Modul verschieden). Über sie ordnet das Modul Einträge den angemeldeten Personen zu. Zwei Module bekommen für dieselbe Person verschiedene `sub`.
- **`name`** ist der Anzeigename des Kontos (Claim `name`), selbst gewählt und womöglich ein Pseudonym. Weitere Angaben (E-Mail, Anschrift, Mitglieds- oder Konto-ID, Rollen, Rechte) gibt es nicht.
- **Welche Konten:** alle, die sich gerade anmelden können. Gesperrte, ausgetretene und gelöschte Konten fehlen einfach; das Modul erfährt nicht, warum.
- **Reihenfolge:** sortiert nach `sub`. Sie sagt nichts über Name oder Anlagezeit.
- **Vollständig:** Die Antwort enthält immer alle Konten, ohne Seiten, Suche oder `since`. Jeder Query-Parameter ergibt `400 invalid_request`.

**ETag.** Die Antwort trägt ein starkes `ETag` und `Cache-Control: private, no-cache`. Schickt das Modul es beim nächsten Abruf in `If-None-Match` mit, antwortet der Kern mit `304 Not Modified` ohne Body, solange sich nichts geändert hat. Das Modul ruft das Verzeichnis **höchstens alle 5 Minuten** ab oder wenn es gebraucht wird (etwa beim Öffnen einer Auswahl), nicht bei jeder Anfrage.

**Abgleich.** Fehlt ein `sub`, das das Modul kennt, ist das Konto nicht mehr aktiv. Das Modul löscht beim nächsten Abgleich den gespeicherten Namen dazu und zeigt die Person nicht mehr zur Auswahl an. Behalten darf es Namen oder Einträge nur für einen eigenen, dokumentierten Zweck, den es unter `/vos/records` ausweist (etwa Beiträge im Chat, die stehen bleiben). `/vos/erase` gilt weiter. Taucht ein `sub` wieder auf (Konto entsperrt), ist es dieselbe Person.

**Fehler** (Body `{"error":"…"}`):

| Status | Wann |
| --- | --- |
| `401 invalid_client` | Basic-Auth fehlt, ist falsch oder gehört zu einem anderen Modul (mit `WWW-Authenticate`) |
| `403 forbidden` | `core.members.read` steht nicht im Manifest, das der Kern zum Client gespeichert hat |
| `400 invalid_request` | ein Query-Parameter |
| `405` | andere Methode als `GET` oder `HEAD` (mit `Allow: GET, HEAD`) |

Die Berechtigung erteilt die Administration bei der Installation (der Dialog zeigt „Mitglieder lesen“); das Prüfprotokoll hält sie als `oidc.client_set` mit dem Detail `permissions` (alle Kern-Berechtigungen des Moduls, sortiert, mit Komma getrennt) fest. Einzelne Abrufe kommen nicht ins Prüfprotokoll. Datenschutz: [Verarbeitungsverzeichnis Mitgliederverzeichnis](../docs/datenschutz/mitgliederverzeichnis.md).

## Rollenverzeichnis

Ein Modul, das Gruppen an Rollen des Vereins binden will (etwa eine Chat-Gruppe „Alle Trainer“, deren Mitglieder mit der Rolle kommen und gehen), holt mit der Berechtigung `core.roles.read` im Manifest die Rollen und ihre aktiven Inhaber:

```
GET http://core:8080/api/v1/module/roles
Authorization: Basic <client_id:client_secret>
```

```json
{"roles":[{"id":"jugendwart","name":"Jugendwart","members":[]},{"id":"trainer","name":"Trainer","members":["3q2-…","Zk9…"]}]}
```

- **`id`** ist die feste Kennung der Rolle (`^[a-z][a-z0-9-]{1,31}$`), sie ändert sich nie. Daran bindet das Modul.
- **`name`** ist der Anzeigename, den der Verein gewählt hat; er kann sich ändern. Das Modul zeigt ihn an und speichert ihn nicht.
- **`members`** sind die `sub` der Inhaber, dieselben pseudonymen Kennungen wie im ID-Token und im [Mitgliederverzeichnis](#mitgliederverzeichnis), sortiert. Nur aktive Konten: Gesperrte, ausgetretene und gelöschte fehlen, Personen ohne Konto ebenso.
- **Welche Rollen:** alle, die der Verein angelegt hat, sortiert nach `id`, auch ohne Inhaber (dann `"members":[]`). Eingebaute Rollen (`admin`) fehlen: Wer die Installation verwaltet, erfährt kein Modul. Rechte der Rollen gibt es hier nicht.
- **Vollständig:** ohne Seiten, Suche oder `since`. Jeder Query-Parameter ergibt `400 invalid_request`.

**ETag, Häufigkeit und Fehler** wie beim Mitgliederverzeichnis: starkes `ETag`, `Cache-Control: private, no-cache`, `304` auf `If-None-Match`, höchstens alle 5 Minuten oder bei Bedarf; `401 invalid_client`, `403 forbidden` ohne `core.roles.read` im gespeicherten Manifest, `400 invalid_request`, `405` mit `Allow: GET, HEAD`. Ein Modul, das ohne die Berechtigung installiert wurde, bekommt `403` und läuft ohne Rollen weiter.

**Abgleich.** Fehlt ein `sub` in `members`, hat die Person die Rolle nicht mehr (entzogen, Konto gesperrt, ausgetreten oder gelöscht); fehlt eine Rolle ganz, hat der Verein sie gelöscht. Das Modul erfährt nicht, warum. Es speichert höchstens die Rollen-`id` an seinen eigenen Daten, nicht Namen oder Inhaber.

Die Berechtigung erteilt die Administration bei der Installation (der Dialog zeigt „Rollen und ihre Vergabe sehen“); das Prüfprotokoll hält sie wie beim Mitgliederverzeichnis in `oidc.client_set` fest, einzelne Abrufe nicht. Datenschutz: [Verarbeitungsverzeichnis Rollenverzeichnis](../docs/datenschutz/rollenverzeichnis.md).

## Helferverzeichnis

Mitglieder legen im Kern ihre Helfer an (*Konto → Meine Helfer*): andere Mitglieder und Gäste ohne Mitgliedschaft. Ein Modul, in dem Mitglieder mit ihren Helfern zusammenarbeiten (etwa die Imkerei, in der eine Halterin ihren Ehemann Völker durchsehen lässt), holt mit der Berechtigung `core.helpers.read` im Manifest die Paare „Gastgeber – Helfer“:

```
GET http://core:8080/api/v1/module/helpers
Authorization: Basic <client_id:client_secret>
```

```json
{"helpers":[{"host":"3q2-…","sub":"Zk9…","name":"Tom","guest":true},{"host":"3q2-…","sub":"b7Q…","name":"Max","guest":false}]}
```

- **`host`** und **`sub`** sind die pseudonymen Kennungen von Gastgeber und Helfer, dieselben wie im ID-Token des Moduls und im [Mitgliederverzeichnis](#mitgliederverzeichnis) (je Modul verschieden).
- **`name`** ist der Anzeigename des Helfer-Kontos, **`guest`** sagt, ob der Helfer ein Gast ist. Weitere Angaben (Konto- oder Mitglieds-ID, Notiz des Gastgebers, Geräte, Haupt-Gastgeber, seit wann) gibt es nicht.
- **Welche Paare:** nur Beziehungen, bei denen Gastgeber- und Helfer-Konto aktiv sind und der Gastgeber vereinsweit ein Recht des Moduls hat, das nicht in `provides.guest_rights` steht. Gäste stehen nur darin, wenn das Manifest, dem die Administration zugestimmt hat, [Gast-Rechte](pflicht-endpunkte.md#gast-rechte-optional) hat; sonst nur Mitglieder als Helfer. Die eingebaute Rolle `admin` hat jedes Recht jedes Moduls; Beziehungen eines Admins als Gastgeber gehen an jedes Modul mit `core.helpers.read`. Ein Modul ohne `provides.rights` bekommt eine leere Liste.
- **Reihenfolge:** sortiert nach `host`, dann `sub`. **Vollständig:** ohne Seiten, Suche oder `since`; jeder Query-Parameter ergibt `400 invalid_request`.
- Schema: [contracts/vos-helpers.v1.json](contracts/vos-helpers.v1.json); `vosconform.ValidateHelpers` prüft eine Antwort dagegen.

**Regeln für das Modul:**

- **Mehrfacheinträge:** Ein Gast mit mehreren Gastgebern steht einmal je Gastgeber darin. Das Modul zeigt ihn trotzdem nur einmal an und verrät einem Gastgeber nicht, dass der Gast noch andere Gastgeber hat.
- **Freigaben nur im eigenen Paar:** Ein Gastgeber darf nur an `sub` aus Paaren freigeben, in denen er selbst `host` ist (der Aufrufer ist `host`). Ein `sub` aus dem Paar eines anderen Gastgebers bekommt keine Freigabe.
- **Abgleich:** Fehlt ein Paar beim nächsten Abruf, endet die Freigabe des Gastgebers an diesen Helfer, wie beim Mitgliederverzeichnis. Das Modul erfährt nicht, warum (Beziehung beendet, Konto gesperrt, Recht entzogen).
- **Gäste anmelden:** Ein Gast meldet sich am Modul nur mit einem wirksamen Gast-Recht an. Sein ID-Token trägt `vos_guest: true`, `vos_rights` enthält nur seine wirksamen Gast-Rechte; bei Mitgliedern fehlt `vos_guest` ([Anmeldung an Modulen](../docs/module-anmeldung.md#gäste-vos_guest)). Das Modul gibt einem Konto mit `vos_guest` nur über Objektfreigaben aus diesem Verzeichnis Zugriff: auf das, was ein Gastgeber dem `sub` freigegeben hat, sonst auf nichts.

**ETag, Häufigkeit und Fehler** wie beim Mitgliederverzeichnis: starkes `ETag`, `Cache-Control: private, no-cache`, `304` auf `If-None-Match`, höchstens alle 5 Minuten oder bei Bedarf; `401 invalid_client`, `403 forbidden` ohne `core.helpers.read` im gespeicherten Manifest, `400 invalid_request`, `405` mit `Allow: GET, HEAD`.

Die Berechtigung erteilt die Administration bei der Installation (der Dialog zeigt „Helfer der Nutzer sehen: wer mit wem zusammenarbeitet, auch Gäste“ und bei Gast-Rechten einen eigenen Abschnitt „Gäste“); das Prüfprotokoll hält sie in `oidc.client_set` fest, einzelne Abrufe nicht. Datenschutz: [Verarbeitungsverzeichnis Gäste und Helfer](../docs/datenschutz/gaeste.md#helferverzeichnis-für-module).

## Abteilungen und Beitragsarten

Ein Modul, das nach Abteilungen arbeitet (etwa Beiträge je Abteilung und Beitragsart), holt mit der Berechtigung `core.departments.read` im Manifest die Abteilungen des Vereins als Baum und ihre Beitragsarten:

```
GET http://core:8080/api/v1/module/departments
Authorization: Basic <client_id:client_secret>
```

```json
{"departments":[{"id":"7c1…","parent_id":null,"key":"fussball","name":"Fußball"},{"id":"9a4…","parent_id":"7c1…","key":"fussball-jugend","name":"Jugend"}],
 "fee_types":[{"id":"e02…","department_id":"7c1…","key":"erwachsene","name":"Erwachsene"}]}
```

- **`id`** ist stabil; über sie verweisen `parent_id`, `department_id` und die [Zugehörigkeiten](#zugehörigkeiten). `parent_id` ist `null` für eine Abteilung oben im Baum.
- **`key`** ist der kurze, im Verein (bei Beitragsarten: in der Abteilung) eindeutige Schlüssel, **`name`** der Anzeigename. Beträge kennt der Kern nicht, sie gehören ins Modul.
- **Reihenfolge:** beide Listen nach `id` sortiert. **Vollständig:** ohne Seiten; jeder Query-Parameter ergibt `400 invalid_request`.
- Keine personenbezogenen Daten. Schema: [contracts/vos-departments.v1.json](contracts/vos-departments.v1.json).

**ETag, Häufigkeit und Fehler** wie beim [Mitgliederverzeichnis](#mitgliederverzeichnis), mit `403 forbidden` ohne `core.departments.read`. Die Berechtigung erteilt die Administration bei der Installation (der Dialog zeigt „Abteilungen und Beitragsarten lesen (keine Personendaten)“).

## Zugehörigkeiten

> **Pflicht für Module mit dieser Berechtigung:** Löschung und Auskunft auch für Mitglieder ohne Konto, unter ihrem Pseudonym mit `subject_kind=member` ([Pflicht-Endpunkte](pflicht-endpunkte.md#mitglieder-ohne-konto)). Der Kern schickt sie jedem Modul, das `core.memberships.read` oder `core.register.read` je hatte, bis es mit seinen Daten entfernt ist. Zweck, Empfänger und Frist: [Rückweg der Mitgliederdaten](../docs/datenschutz/rueckweg-mitglieder.md).

Mit `core.memberships.read` holt ein Modul, wer wann zu welcher Abteilung gehört, seitenweise:

```
GET http://core:8080/api/v1/module/memberships?department=<id>&cursor=<next>
Authorization: Basic <client_id:client_secret>
```

```json
{"memberships":[{"member":"Qm3…","department_id":"7c1…","fee_type_id":"e02…","started_on":"2020-01-01","ended_on":null}],"next":"UW0z…"}
```

- **`member`** ist das Pseudonym des Mitglieds für dieses Modul (43 Zeichen base64url), dasselbe wie im [Mitgliederregister](#mitgliederregister), für jedes Modul verschieden und nie gleich einem `sub`. Mitglieds- oder Konto-IDs gibt es nicht.
- **`fee_type_id`** ist `null` ohne Beitragsart. **`ended_on`** ist das wirksame Ende: das frühere von Ende der Zugehörigkeit und Austritt des Mitglieds, `null` solange beides offen ist.
- **Welche:** alle Zugehörigkeiten der Mitglieder im Register; ein gelöschtes Mitglied fehlt mit allen seinen Zugehörigkeiten. `department=<id>` filtert genau diese Abteilung (ohne Unterabteilungen); eine unbekannte ID ergibt `404 not_found`.
- **Reihenfolge und Seiten:** sortiert nach `member`, `department_id`, `started_on`; je Seite höchstens 1 000 Einträge. `next` ist der Cursor der nächsten Seite, `null` auf der letzten. Das Modul schickt ihn unverändert als `cursor` mit (und denselben Filter). Ein ungültiger Cursor ergibt `400 invalid_request`.
- Schema: [contracts/vos-memberships.v1.json](contracts/vos-memberships.v1.json).

## Mitgliederregister

> **Pflicht** wie bei den [Zugehörigkeiten](#zugehörigkeiten): Löschung und Auskunft für Mitglieder ohne Konto mit `subject_kind=member`.

Mit `core.register.read` holt ein Modul alle Mitglieder des Vereins, auch die ohne Konto, seitenweise:

```
GET http://core:8080/api/v1/module/register?cursor=<next>
Authorization: Basic <client_id:client_secret>
```

```json
{"members":[{"member":"Qm3…","given_name":"Erika","family_name":"Mustermann","joined_on":"2020-01-01","left_on":null,"member_number":"A-17","sub":"3q2-…"}],"next":null}
```

- **`member`** ist das Pseudonym wie bei den [Zugehörigkeiten](#zugehörigkeiten). **`sub`** ist die Kennung des verknüpften Kontos, dieselbe wie im ID-Token des Moduls, oder `null` für ein Mitglied ohne Konto. Auch ein gesperrtes Konto (etwa nach dem Austritt) hat hier seinen `sub`; das Modul erfährt nicht, ob es gesperrt ist.
- **`left_on`** kann in der Zukunft liegen (Kündigung zu einem Datum), **`member_number`** ist `null` ohne Mitgliedsnummer.
- **Welche:** alle Zeilen des Registers, also aktive Mitglieder und ausgetretene innerhalb der Aufbewahrungsfrist des Kerns. Ein gelöschtes Mitglied fehlt. E-Mail, Telefon, Anschrift und Geburtsdatum gibt es nicht.
- **Reihenfolge und Seiten:** sortiert nach `member`, je Seite höchstens 1 000 Einträge, `next` und `cursor` wie bei den Zugehörigkeiten; ein ungültiger Cursor ergibt `400 invalid_request`.
- Schema: [contracts/vos-register.v1.json](contracts/vos-register.v1.json).

**Für beide gilt:** Die Berechtigung erteilt die Administration bei der Installation; der Dialog zeigt „Abteilungszugehörigkeiten der Mitglieder lesen …“ bzw. „Mitgliederregister lesen: Namen, Ein-/Austritt und Mitgliedsnummer aller Mitglieder“. ETag je Seite und `Cache-Control: private, no-cache` wie beim Mitgliederverzeichnis; `401 invalid_client`, `403 forbidden` ohne die Berechtigung, `400 invalid_request` bei einem anderen Query-Parameter oder einem doppelten, `405` mit `Allow: GET, HEAD`. Einzelne Abrufe kommen nicht ins Prüfprotokoll.

## Anschrift

> **Nur mit eigener Zustimmung:** `core.register.address` geht nur zusammen mit `core.register.read` (sonst lehnt `vos module validate` das Manifest ab: `permissions: core.register.address needs core.register.read`). Das Recht im Manifest reicht nicht: Die Administration setzt im Installations- oder Update-Dialog oder bei „Einrichten“ ein eigenes Häkchen „Ich erlaube diesem Modul, Anschriften von Mitgliedern zu lesen.“ Ohne gespeicherte Zustimmung antwortet der Endpunkt `403`. Wird das Modul umgezogen oder über die CLI eingerichtet, entsteht keine Zustimmung; das Modul fällt dann auf die Eingabe von Hand zurück. Zweck, Empfänger und Frist: [Rückweg der Mitgliederdaten](../docs/datenschutz/rueckweg-mitglieder.md#anschrift-für-belege).

Mit `core.register.address` holt ein Modul die Anschrift **einzelner** Mitglieder, deren Pseudonym es aus dem [Mitgliederregister](#mitgliederregister) kennt, etwa für eine Zuwendungsbestätigung. Eine Liste aller Anschriften gibt es nicht.

```
POST http://core:8080/api/v1/module/addresses
Authorization: Basic <client_id:client_secret>
Content-Type: application/json

{"members": ["Qm3…", "Xy9…"]}
```

```json
{"address_enabled": true,
 "addresses": [
  {"member": "Qm3…", "status": "ok", "address": {"street": "Hauptstr. 1", "postal_code": "09111", "city": "Chemnitz", "country": "DE"}},
  {"member": "Xy9…", "status": "unavailable", "address": null}]}
```

- **Anfrage:** `members` mit 1–100 Pseudonymen dieses Moduls (`^[A-Za-z0-9_-]{43}$`), jedes nur einmal; sonst kein Feld. Body höchstens 8 KiB.
- **Antwort `200`** mit `Cache-Control: no-store`: je Pseudonym ein Eintrag, in der Reihenfolge der Anfrage.
- **`address_enabled`** ist `true`, wenn Straße, PLZ und Ort im Kern alle eingeschaltet sind – eine Angabe über den Verein, nicht über eine Person.
- **`status: "ok"`:** Straße, PLZ und Ort sind eingeschaltet und gefüllt. `street` hat 1–100 Zeichen, `postal_code` 1–10, `city` 1–100; `country` ist ein ISO-3166-1-alpha-2-Code oder `null`, wenn das Feld aus oder leer ist.
- **`status: "unavailable"`** mit `address: null`: ein Feld ist aus oder leer, das Mitglied ist gelöscht, oder das Pseudonym gehört zu keinem Mitglied (auch das eines anderen Moduls). Einen Grund nennt die Antwort bewusst nicht; der Kern löst die Pseudonyme in konstanter Zeit auf.
- **Speichern:** Der Kern speichert nichts. Das Modul darf Anschriften nicht zwischenspeichern, sondern legt sie nur im Beleg ab, und nennt den Zweck unter `/vos/records`.
- **Prüfprotokoll:** Jeder Abruf mit `200` steht als `module.addresses_read` darin (Akteur und Ziel das Modul, Details `requested` und `delivered`), ohne Pseudonyme oder Inhalte.
- Schema: [contracts/vos-address.v1.json](contracts/vos-address.v1.json); neue Felder bekommen `vos-address.v2`.

| Status | Body | Wann |
| --- | --- | --- |
| `400` | `{"error":"invalid_body"}` | kein JSON, unbekanntes Feld, Text nach dem Objekt |
| `400` | `{"error":"invalid","fields":{"members":"required"\|"too_many"\|"invalid"\|"duplicate"}}` | leer, mehr als 100, Muster verletzt, doppelt |
| `401` | `{"error":"invalid_client"}` | Anmeldung fehlt oder ist falsch (mit `WWW-Authenticate`) |
| `403` | `{"error":"forbidden","rights":["core.register.address"]}` | Recht nicht im Manifest **oder** keine Zustimmung gespeichert |
| `404` | `{"error":"not_found"}` | nicht über den Rückweg |
| `405` | – mit `Allow: POST` | andere Methode, auch `GET` und `HEAD` |
| `413` / `415` / `429` | `too_large` / `unsupported_media_type` / `rate_limited` | Body über 8 KiB / nicht JSON / allgemeine Grenze des Rückwegs |

Einen Go-Client im `sdk` gibt es nicht; jedes Modul baut seinen Kern-Client selbst (wie `modules/*/internal/coredir`) und prüft die Antwort in Tests mit `vosconform.Validate("vos-address.v1", …)`.

## Buchungsvorschläge

Mit `core.ledger.read` holt ein Modul (die Kasse) die Buchungsvorschläge der Module mit `provides.ledger` (Beiträge, Spenden, Ehrenamt) ab. Module sprechen nie direkt miteinander: Der Kern prüft die Rechte beider Seiten, ruft die Quelle mit einem eigenen [Aufruf-Token](pflicht-endpunkte.md#das-aufruf-token) auf, prüft die Antwort und reicht sie unverändert weiter. Er speichert dabei nichts. Vertrag der Quelle: [Buchungsvorschläge](pflicht-endpunkte.md#buchungsvorschläge-optional).

```
GET http://core:8080/api/v1/module/ledger
GET http://core:8080/api/v1/module/ledger/{module}?after=<seq>&limit=<1..200>
GET http://core:8080/api/v1/module/ledger/{module}/ids?year=<2000..2100>&after=<seq>&limit=<1..2000>
Authorization: Basic <client_id:client_secret>
```

- **Quellen** (`GET /api/v1/module/ledger`, [vos-ledger-sources.v1](contracts/vos-ledger-sources.v1.json)): jedes installierte Modul mit `provides.ledger` im gespeicherten Manifest, sortiert nach ID, mit Name, Arten (`kind`, `name`, `personal`) und `reachable`. `reachable` ist `false`, solange das Modul nicht aktiv ist oder der Kern es als gestört führt. Der Kern ruft dafür kein Modul auf; die Antwort hat ein `ETag`.
- **Feed** (`…/ledger/{module}`, [vos-ledger.v1](contracts/vos-ledger.v1.json)): Einträge mit `seq > after`, aufsteigend, höchstens `limit`. Vorgaben `after=0`, `limit=200`.
- **IDs eines Jahres** (`…/ledger/{module}/ids`, [vos-ledger-ids.v1](contracts/vos-ledger-ids.v1.json)): `seq`, `id` und `rev` aller Einträge mit `date` im Jahr `year` (Pflicht), seitenweise wie der Feed; eine Seite kürzer als `limit` ist die letzte. Vorgaben `after=0`, `limit=2000`. Für die Abstimmung in der Kassenprüfung.
- **Weiterleitung:** Der Kern schickt der Quelle genau `GET /vos/ledger?after=N&limit=M` bzw. `GET /vos/ledger/ids?year=Y&after=N&limit=M` mit frischem Aufruf-Token (`aud` die Quelle, `vos_path` mit dieser Query), wartet höchstens 8 Sekunden, liest höchstens 256 KiB und prüft die Antwort mit `vosconform.ValidateLedger` bzw. `ValidateLedgerIDs`. Gelingt das, geht der Body Byte für Byte mit `200`, `Content-Type: application/json` und `Cache-Control: no-store` zurück.
- **Epoche:** Ändert sich `epoch`, wurde die Quelle wiederhergestellt; die Kasse beginnt dann wieder bei `after=0` und gleicht über die IDs ab.
- **Prüfprotokoll:** Ein Abruf mit Einträgen und jeder Fehler an der Quelle steht als `module.ledger_read` darin (Akteur das abrufende Modul, Ziel die Quelle, Details nur `endpoint` `feed`/`ids`, `outcome` `ok`/`invalid`/`unavailable` und `count`). Leere Abrufe (regelmäßiges Nachsehen) stehen nicht darin. Logs nennen Module, Status, Dauer und Anzahl, nie die Query oder Inhalte.

| Status | Body | Wann |
| --- | --- | --- |
| `400` | `{"error":"invalid_request"}` | `after` nicht 0…2^53−1, `limit` außerhalb, `year` fehlt oder nicht 2000–2100, unbekannter oder doppelter Parameter |
| `401` | `{"error":"invalid_client"}` | Anmeldung fehlt oder ist falsch (mit `WWW-Authenticate`) |
| `403` | `{"error":"forbidden"}` | `core.ledger.read` nicht im gespeicherten Manifest |
| `404` | `{"error":"not_found"}` | nicht über den Rückweg; unbekanntes Modul oder eines ohne `provides.ledger` |
| `405` | `{"error":"method_not_allowed"}` mit `Allow: GET, HEAD` (Quellen) bzw. `Allow: GET` (Feed, IDs) | andere Methode; `HEAD` auf Feed oder IDs, damit kein Abruf an der Quelle und kein Eintrag im Prüfprotokoll ohne Body entsteht |
| `429` | `{"error":"busy"}` mit `Retry-After: 1` | schon 4 Weiterleitungen gleichzeitig im Kern |
| `502` | `{"error":"invalid_source_response"}` | Quelle antwortet nicht mit `200`, mit mehr als 256 KiB oder gegen den Vertrag |
| `503` | `{"error":"source_unavailable"}` | Quelle nicht aktiv, gestört, zu langsam oder nicht erreichbar |

Die Kasse vertraut den Vorschlägen nicht blind: Ein Mensch bestätigt jede Buchung. Wiederholungen nach `502`/`503` plant sie selbst; der Kern versucht es nicht erneut.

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
