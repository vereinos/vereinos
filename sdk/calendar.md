# Termine melden (`calendar-event.v1`)

Ein Modul meldet seine Termine beim Kern an. Sie erscheinen im [Kalender](../docs/kalender.md) des Kerns (Seite `/kalender`, filterbar je Modul), heute fällige auf dem Schreibtisch und im iCal-Abo der Konten. Das Modul zeigt seine eigenen Termine weiterhin selbst; eine API zum Lesen gibt es nicht.

## Voraussetzungen

1. Im Manifest die Berechtigung `core.calendar.write` und, empfohlen, der Name des Filters:

   ```json
   "permissions": ["core.calendar.write"],
   "provides": {
     "calendar": { "name": { "de": "Imkertermine", "en": "Beekeeping dates" } }
   }
   ```

   Der Name (Deutsch und Englisch, höchstens 60 Zeichen) beschriftet den Filter-Chip. Ohne `provides.calendar` steht dort der Modulname. `provides.calendar` ohne die Berechtigung lehnt die Manifest-Prüfung ab.
2. Die Registrierung als OIDC-Client (`vos-core oidc-client set`, siehe [Anmeldung an Modulen](../docs/module-anmeldung.md)). Ihr Secret ist zugleich der Zugang zu diesem Endpunkt, genau wie bei den [Benachrichtigungen](notifications.md).

## Anlegen oder ersetzen

Basis-URL ist `VOS_CORE_URL` (`http://core:8080`), also `http://core:8080/api/v1/module/calendar/events/{key}`: Der [Rückweg](kern-erreichen.md) erreicht den Kern auch mit `egress: false`.

```http
PUT /api/v1/module/calendar/events/schleudern-2026-11-01 HTTP/1.1
Host: verein.example
Authorization: Basic base64(client_id:client_secret)
Content-Type: application/json

{
  "to": { "role": "imker" },
  "title": { "de": "Honig schleudern", "en": "Honey extraction" },
  "text": { "de": "Bitte Gläser mitbringen" },
  "location": "Lehrbienenstand",
  "url": "https://imkerei-k7m2qx9a.verein.example/termine/12",
  "start": "2026-11-01T10:00:00+01:00",
  "end": "2026-11-01T13:00:00+01:00"
}
```

Schema: [contracts/calendar-event.v1.json](contracts/calendar-event.v1.json).

- **Schlüssel** im Pfad: `^[A-Za-z0-9._-]{1,128}$`, eindeutig je Modul. Ein zweites `PUT` mit demselben Schlüssel ersetzt den Termin ganz (dieselbe ID, im iCal dieselbe `UID`, also keine Dublette). Der Schlüssel darf **keine Personendaten** enthalten (keine Namen, E-Mails, Mitgliedsnummern); nimm eigene IDs wie `termin-12`.
- **`to`**: genau eins von `{"subject": "<sub>"}` (das Pseudonym aus der Anmeldung), `{"role": "<rolle>"}` oder `{"all": true}`. Wer den Termin sieht, prüft der Kern **beim Lesen**: Konto aktiv, darf das Modul sehen (ein Recht aus `provides.rights`, ohne `provides.rights` alle) und gehört zur Zielgruppe (die Rolle zählt, wie sie jetzt vergeben ist). Ein `subject`, das niemanden trifft, speichert nichts und nimmt eine ältere Fassung unter dem Schlüssel weg.
- **Zeit**: `start` und `end` als RFC 3339 **mit Offset** (`Z` oder `+01:00`), `end` nach `start`. Oder ganztägig: `"allDay": true` mit `startDate` und `endDate` (`YYYY-MM-DD`, **Ende exklusiv** wie in RFC 5545; ein Tag am 1.11. ist `2026-11-01` bis `2026-11-02`). Höchstens 31 Tage lang, Start höchstens 2 Jahre in der Zukunft. Wiederholungen gibt es noch nicht: Melde jeden Termin einzeln.
- **`title`** Pflicht, `text` optional, je Sprache höchstens 120 bzw. 300 Zeichen, ohne Steuerzeichen. **`location`** höchstens 200 Zeichen. **`url`** wie bei Benachrichtigungen: ein Pfad des Kerns oder die eigene Moduladresse.

Antwort immer **`200 {}`**, gleich ob die Zielgruppe jemanden trifft: das Modul erfährt keine Empfänger.

## Absagen

```http
DELETE /api/v1/module/calendar/events/schleudern-2026-11-01 HTTP/1.1
Authorization: Basic base64(client_id:client_secret)
```

Löscht den Termin. Immer **`204`**, auch für einen unbekannten Schlüssel. Ein Modul löscht und ersetzt nur seine eigenen Termine, auch wenn ein anderes Modul denselben Schlüssel verwendet.

## Antworten

| Status | Body | Bedeutung |
| --- | --- | --- |
| `200` | `{}` | angelegt oder ersetzt (`PUT`). Immer gleich, ob die Zielgruppe jemanden trifft. |
| `204` | – | abgesagt (`DELETE`), auch für einen unbekannten Schlüssel |
| `400` | `{"error":"invalid","fields":{"end":"before_start"}}` | ungültige Felder, z. B. `{"end": "before_start"}`, `{"start": "too_late"}`, `{"endDate": "too_long"}`, `{"key": "invalid"}`, `{"to": "invalid"}` |
| `400` | `{"error":"invalid_body"}` | kein JSON oder unbekannte Felder |
| `401` | `{"error":"invalid_client"}` | Client-ID oder Secret falsch; mit `WWW-Authenticate: Basic` |
| `403` | `{"error":"forbidden","rights":["core.calendar.write"]}` | Manifest ohne `core.calendar.write` |
| `405` | `{"error":"method_not_allowed"}` | anderes Verfahren als `PUT`/`DELETE` |
| `409` | `{"error":"too_many"}` | das Modul hat schon 5 000 Termine (das gilt auch, wenn `to.subject` niemanden erreicht: Der Kern antwortet dann genauso); Ersetzen und Entfernen bestehender Schlüssel gehen weiter |
| `413` | `{"error":"too_large"}` | Body über 16 KiB |
| `415` | `{"error":"unsupported_media_type"}` | `Content-Type` nicht `application/json` |

Gründe in `fields`: `required`, `invalid`, `not_allowed` (z. B. `start` bei `allDay`), `before_start`, `too_long`, `too_late`.

Nach erfolgreicher Prüfung der Client-Zugangsdaten antwortet der Kern frühestens nach 50 ms. Das ist Absicht: So lässt sich aus der Antwortzeit nicht ablesen, ob es Empfänger gab. Die 50 ms liegen weit unter den üblichen Zeitgrenzen von HTTP-Clients, eine eingestellte Zeitgrenze muss deshalb nicht erhöht werden. Wer viele Aufrufe sendet, schickt sie parallel oder seltener, damit sich die Wartezeit nicht aufsummiert.

## Aufbewahrung

Der Kern löscht Termine 90 Tage nach ihrem Ende, Termine eines Kontos mit dem Konto und alle Termine eines Moduls, dessen OIDC-Client entfernt wurde, bei der nächsten täglichen Bereinigung. Termine sind kein Speicher: Das Modul bleibt die Quelle und meldet geänderte Termine erneut.
