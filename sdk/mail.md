# E-Mail an Mitglieder senden (`mail-message.v1`)

Ein Modul schickt einem einzelnen Mitglied eine E-Mail über das Postfach des Vereins, etwa die Vorabankündigung einer Lastschrift oder eine Zahlungserinnerung. Das Modul nennt das Mitglied nur über sein **Pseudonym** und sieht die Adresse nie; es erfährt nur den Status. Wie der Kern versendet (Drosselung, Wiederholung): [docs/e-mail.md](../docs/e-mail.md#module). Datenschutz: [Modulmail](../docs/datenschutz/modulmail.md).

## Voraussetzungen

1. Im Manifest die Berechtigung `core.mail.send`:

   ```json
   "permissions": ["core.register.read", "core.mail.send"]
   ```

   Die Pseudonyme der Mitglieder bekommt das Modul aus dem [Mitgliederregister](kern-erreichen.md#mitgliederregister) (`core.register.read`) oder den [Zugehörigkeiten](kern-erreichen.md#zugehörigkeiten).
2. Die Registrierung als OIDC-Client (`vos-core oidc-client set`, siehe [Anmeldung an Modulen](../docs/module-anmeldung.md)). Ihr Secret ist zugleich der Zugang, wie bei den [Benachrichtigungen](notifications.md).
3. Ein eingerichtetes Postfach des Vereins. Ohne es endet jede Nachricht als `failed` mit `not_configured`.

## Aufruf

Nur über den [Rückweg](kern-erreichen.md) (`VOS_CORE_URL`, `http://core:8080`); über die öffentliche Adresse antwortet der Kern `404`.

```http
POST /api/v1/module/mail HTTP/1.1
Authorization: Basic base64(client_id:client_secret)
Content-Type: application/json

{
  "to": { "member": "q3Hc0Zp4H1o8bH0VbW1nq5k2XGwVt8eGqT0cRgk3F8Y" },
  "subject": { "de": "Vorabankündigung Ihrer Lastschrift", "en": "Pre-notification of your direct debit" },
  "text": { "de": "Wir buchen am 1. Dezember 48,00 € ab.", "en": "We collect EUR 48.00 on 1 December." },
  "key": "sepa-2026-12/rechnung-4711"
}
```

- `to.member`: Pseudonym des Mitglieds bei diesem Modul (43 Zeichen base64url). Ein Pseudonym, das zu keinem Mitglied gehört (auch eines anderen Moduls), ergibt `400` mit `fields.to = unknown`.
- `subject`, `text`: je Sprache `de` und/oder `en`, beide mit denselben Sprachen. Der Kern sendet in der Sprache des Kontos des Mitglieds, wenn es sie gibt, sonst Deutsch, sonst die vorhandene.
- `key`: 1–128 druckbare ASCII-Zeichen, ohne Personenbezug. Derselbe `key` desselben Moduls liefert innerhalb von 90 Tagen dieselbe `id` und legt nichts neu an – so darf das Modul nach einem Abbruch einfach wiederholen.

Der Kern hängt einen Fuß an („Gesendet vom Modul <Name> für <Verein>.“, Name aus dem Manifest) und setzt **keinen** Abmeldelink: Modulmails sind Einzelmitteilungen zu einem Vertrags- oder Mitgliedschaftsverhältnis. Rundmail-Widersprüche gelten für sie nicht. Schreib also nur, was zu diesem Verhältnis gehört, keine Werbung oder Rundschreiben.

## Antworten

| Status | Body | Bedeutung |
|--------|------|-----------|
| `202` | `{"id": "<uuid>"}` | angenommen (oder derselbe `key` schon da) |
| `400` | `{"error": "invalid", "fields": {...}}` | Feld ungültig: `to` (`invalid`, `unknown`), `subject`/`text` (`required`, `invalid`, `invalid_chars`, `too_long`), `key` (`required`, `invalid`) |
| `400` | `{"error": "invalid_body"}` | kein gültiges JSON oder unbekanntes Feld |
| `401` | `{"error": "invalid_client"}` | ohne oder mit falscher Basic-Anmeldung |
| `403` | `{"error": "forbidden", "rights": ["core.mail.send"]}` | Manifest ohne `core.mail.send` |
| `404` | `{"error": "not_found"}` | nicht über den Rückweg |
| `413` | `{"error": "too_large"}` | Body über 64 KiB |
| `415` | `{"error": "unsupported_media_type"}` | nicht `application/json` |
| `429` | `{"error": "rate_limited", "fields": {"limit": "open" \| "per_day"}}` | mehr als 2 000 wartende oder 5 000 Nachrichten in 24 Stunden |

In keinem Fehlerfall speichert der Kern etwas.

## Status

```http
GET /api/v1/module/mail/{id} HTTP/1.1
Authorization: Basic base64(client_id:client_secret)
```

Antwort `200` nach [`mail-status.v1`](contracts/mail-status.v1.json): `{"status": "queued" | "sent" | "failed" | "no_address", "code": null | "<code>"}`. Nur für eigene Nachrichten; eine fremde oder unbekannte `id` ist `404`. Der Status bleibt 90 Tage.

- `queued`: wartet, auch nach einem vorübergehenden Fehler (der Kern versucht es nach 1, 5, 15 und 60 Minuten erneut; scheitert auch der fünfte Versuch, wird daraus `failed`).
- `sent`: der Server des Vereinspostfachs hat die Mail angenommen. Ob sie ankommt, weiß der Kern nicht.
- `failed`: endgültig gescheitert; `code` sagt warum (`recipient_rejected`, `timeout`, `unreachable`, `auth_failed`, `not_configured`, `module_removed` – das Modul wurde entfernt oder hat `core.mail.send` nicht mehr –, `failed` …).
- `no_address`: Das Mitglied hat keine Adresse, oder der Verein hat das Feld E-Mail ausgeschaltet. Das Modul kann dann einen Brief vorschlagen.

## Grenzen und Datenschutz

- Betreff höchstens 200 Zeichen in einer Zeile, Text höchstens 20 000 Zeichen, nur Text (Zeilenumbrüche und Tabulatoren erlaubt). Kein HTML, keine Anhänge.
- Der Kern versendet im Takt, den der Verein für sein Postfach eingestellt hat, gemeinsam mit den Rundmails. Rechne mit Minuten, bei vielen Nachrichten mit Stunden.
- Betreff und Text löscht der Kern, sobald die Nachricht erledigt ist; die Adresse speichert er nie. Das Modul nennt den Zweck in seinen [`/vos/records`](pflicht-endpunkte.md).
- Ein gelöschtes Mitglied nimmt seine Nachrichten mit; danach ist die `id` `404`.
