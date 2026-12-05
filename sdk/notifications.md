# Benachrichtigungen senden (`notification.v1`)

Ein Modul gibt Konten Bescheid, dass etwas ansteht. Die Benachrichtigung erscheint in der Glocke der [oberen Leiste](topbar.md), auf dem Schreibtisch und in der Liste des Kerns. Was die Konten damit tun, steht in [docs/benachrichtigungen.md](../docs/benachrichtigungen.md).

## Voraussetzungen

1. Im Manifest die Berechtigung `core.notifications.send` und die Arten, die das Modul sendet:

   ```json
   "permissions": ["core.notifications.send"],
   "provides": {
     "notifications": [
       { "kind": "varroa.check", "name": { "de": "Varroa-Kontrolle", "en": "Varroa check" } }
     ]
   }
   ```

   Höchstens 50 Arten, jede einmal, `kind` nach `^[a-z0-9][a-z0-9.-]{0,63}$`, Name auf Deutsch und Englisch. Die Namen sieht jedes Konto in seinen Einstellungen, dort schaltet es Arten ab.
2. Die Registrierung als OIDC-Client durch die Administration (`vos-core oidc-client set`, siehe [Anmeldung an Modulen](../docs/module-anmeldung.md)). Ihr Secret ist zugleich der Zugang zu diesem Endpunkt; ein weiteres Geheimnis gibt es nicht. Ändert sich das Manifest, muss die Administration `set` erneut aufrufen, das ergibt auch ein neues Secret.

## Aufruf

Basis-URL ist `VOS_CORE_URL` (`http://core:8080`), also `http://core:8080/api/v1/module/notifications`: Der [Rückweg](kern-erreichen.md) erreicht den Kern auch mit `egress: false`.

```http
POST /api/v1/module/notifications HTTP/1.1
Host: verein.example
Authorization: Basic base64(client_id:client_secret)
Content-Type: application/json

{
  "to": { "subject": "Cu1Sub_fBVweWLmcTWTKiR5gu2DX4XybRhN5CPHeGrU" },
  "kind": "varroa.check",
  "importance": "high",
  "title": { "de": "Varroa kontrollieren", "en": "Check for varroa" },
  "text": { "de": "Stand 3, letzte Kontrolle vor 21 Tagen" },
  "url": "https://imkerei-k7m2qx9a.verein.example/staende/3",
  "key": "varroa-stand-3-2026-10-25"
}
```

Schema: [contracts/notification.v1.json](contracts/notification.v1.json). Client-ID und Secret werden wie bei `client_secret_basic` (RFC 6749 §2.3.1) form-kodiert, bevor sie in Base64 gehen; bei den Zeichen, die `oidc-client set` erzeugt, ändert das nichts.

| Feld | Inhalt |
| --- | --- |
| `to` | genau eins: `{"subject": "<sub>"}` (das `sub`, das das Modul aus OIDC für das Konto kennt) oder `{"role": "<rollen-schlüssel>"}` (etwa `vorstand`) |
| `kind` | eine angemeldete Art aus `provides.notifications` |
| `importance` | `low`, `normal` (Standard) oder `high` |
| `title` | Pflicht, Texte je Sprache, je 1–120 Zeichen, keine Steuerzeichen |
| `text` | freiwillig, je Sprache 1–300 Zeichen |
| `url` | freiwillig: ein Pfad des Kerns (`/…`) oder eine Adresse auf dem eigenen Modul-Host (`https://<id>-<zufall>.<kern-host>/…`); andere Hosts, `javascript:` und protokoll-relative Links werden abgelehnt |
| `key` | Pflicht, 1–128 druckbare ASCII-Zeichen. Derselbe `key` an denselben Empfänger (dasselbe `to`) innerhalb von 7 Tagen legt nichts an; derselbe `key` an einen anderen Empfänger stellt zu. Ein Aufruf, der niemanden erreicht, wird nicht gemerkt; ein erneuter Aufruf mit demselben `key` kann später zustellen, wenn es dann Empfänger gibt. **Keine Personendaten** in den Schlüssel: keine Namen, keine E-Mail, kein `subject`. Gut ist etwas wie `varroa-stand-3-2026-10-25`. |

Das Modul sendet immer unter seiner eigenen ID: die Quelle kommt aus der Anmeldung, ein Feld `source` gibt es nicht.

## Antworten

| Status | Body | Bedeutung |
| --- | --- | --- |
| `202` | `{}` | angenommen. Immer gleich, ob die Benachrichtigung zehn Konten erreicht hat oder keins (stummgeschaltet, gesperrt, keine Rechte für das Modul, fremdes `subject`, unbekannte Rolle, Wiederholung desselben `key`). Das Modul erfährt weder Zustellzahlen noch Konto- oder Mitglieds-IDs. |
| `400` | `{"error":"invalid","fields":{"kind":"unknown"}}` | ungültige Felder: `to` (`required`, `invalid`), `to.subject`, `to.role`, `kind` (`required`, `invalid`, `unknown`), `importance`, `title` (`required`, `invalid`), `text`, `url`, `key` (`required`, `invalid`) |
| `400` | `{"error":"invalid_body"}` | kein JSON, unbekanntes Feld oder mehr als ein JSON-Wert |
| `400` | `{"error":"too_many_recipients"}` | die Rolle hat mehr als 2 000 Konten, die das Modul sehen dürfen; nichts gespeichert |
| `401` | `{"error":"invalid_client"}` | unbekannter Client, falsches Secret oder keine Basic-Anmeldung; mit `WWW-Authenticate: Basic` |
| `403` | `{"error":"forbidden","rights":["core.notifications.send"]}` | das gespeicherte Manifest hat `core.notifications.send` nicht |
| `413` | `{"error":"too_large"}` | Body über 16 KiB |
| `415` | `{"error":"unsupported_media_type"}` | kein `Content-Type: application/json` |

Bei jedem Fehler wird nichts gespeichert. Wiederholen nach `5xx` oder Zeitüberschreitung ist mit demselben `key` sicher.

Nach erfolgreicher Prüfung der Client-Zugangsdaten antwortet der Kern frühestens nach 50 ms. Das ist Absicht: So lässt sich aus der Antwortzeit nicht ablesen, ob es Empfänger gab. Die 50 ms liegen weit unter den üblichen Zeitgrenzen von HTTP-Clients, eine eingestellte Zeitgrenze muss deshalb nicht erhöht werden. Wer viele Aufrufe sendet, schickt sie parallel oder seltener, damit sich die Wartezeit nicht aufsummiert.

## Empfänger

- **subject:** Der Kern rechnet für jedes aktive Konto das `sub` dieses Moduls aus und vergleicht. Ein `sub`, das ein anderes Modul kennt, passt nie: Die Kennungen sind je Modul verschieden.
- **role:** alle nicht gesperrten Konten mit der Rolle zum Zeitpunkt des Aufrufs.
- In beiden Fällen bekommen nur Konten etwas, die das Modul sehen dürfen (ein Recht aus `provides.rights`, `admin` hat alle; ohne `provides.rights` alle angemeldeten Konten).

## Sicherheit

- Kein Cookie zählt, CORS gibt es nicht; der Aufruf kommt vom Server des Moduls, nie aus dem Browser. Das Secret gehört nie in die Oberfläche des Moduls.
- Fehlversuche loggt der Kern nur mit der `client_id`.
- Inhalte sind personenbezogen: Der Kern bewahrt sie 90 Tage auf. Schreib nur in Titel und Text, was das Konto für den Hinweis braucht.

## Später

`client_credentials` mit Access-Token, sobald es weitere Modul-APIs gibt; Empfänger „Recht“ (etwa `imkerei.staende.schreiben`); Web-Push und E-Mail-Hinweis.
