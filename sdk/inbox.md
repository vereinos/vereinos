# Dokumente zustellen (`inbox-document.v1`)

Ein Modul legt ein PDF, das der Verein nachweisbar zustellen muss – eine Einladung zur Mitgliederversammlung, einen Beitragsbescheid, eine Kündigungsbestätigung –, ins [Postfach](../docs/postfach.md) der Mitglieder. Der Kern entscheidet je Mitglied, ob digital oder per Post zugestellt wird, schickt den Hinweis, zählt das Öffnen und führt den Nachweis. Das Modul erfährt davon nichts: Es bekommt nur die ID seines Dokuments.

## Voraussetzungen

1. Im Manifest die Berechtigung `core.inbox.deliver`:

   ```json
   "permissions": ["core.inbox.deliver"]
   ```

2. Die Registrierung als OIDC-Client (`vos-core oidc-client set`, siehe [Anmeldung an Modulen](../docs/module-anmeldung.md)). Ihr Secret ist zugleich der Zugang zu diesem Endpunkt, wie bei den [Benachrichtigungen](notifications.md).

## Zustellen

Basis-URL ist `VOS_CORE_URL` (`http://core:8080`), also `http://core:8080/api/v1/module/inbox/documents`: Der [Rückweg](kern-erreichen.md) erreicht den Kern auch mit `egress: false`.

`multipart/form-data` mit zwei Teilen in dieser Reihenfolge: `meta` (JSON) und `file` (das PDF).

```http
POST /api/v1/module/inbox/documents HTTP/1.1
Host: verein.example
Authorization: Basic base64(client_id:client_secret)
Content-Type: multipart/form-data; boundary=x

--x
Content-Disposition: form-data; name="meta"
Content-Type: application/json

{
  "to": { "members": "active" },
  "kind": "invitation",
  "title": { "de": "Einladung zur Mitgliederversammlung 2027", "en": "Invitation to the general meeting 2027" },
  "filename": "Einladung MV 2027.pdf",
  "key": "mv-2027",
  "retain_years": 3,
  "print_after_days": 7
}
--x
Content-Disposition: form-data; name="file"; filename="einladung.pdf"
Content-Type: application/pdf

%PDF-1.7 …
--x--
```

Schema von `meta`: [contracts/inbox-document.v1.json](contracts/inbox-document.v1.json).

- **`to`**: genau eins von `{"subject": "<sub>"}` (das Pseudonym aus der Anmeldung; zugestellt wird an das Mitglied dieses Kontos) oder `{"members": "active"}` (alle aktiven Mitglieder, auch die ohne Konto). An Mitglieder ohne Konto einzeln zustellen geht noch nicht; dafür fehlt eine Mitglieder-API für Module.
- **`kind`** wie `^[a-z0-9][a-z0-9.-]{0,63}$`, z. B. `invitation`, `fee-notice`. **`title`** je Sprache höchstens 120 Zeichen (Deutsch und Englisch empfohlen). **`filename`** höchstens 100 Zeichen, ohne Steuerzeichen und Pfadtrenner.
- **`key`** Pflicht, 1–128 druckbare ASCII-Zeichen, **ohne Personendaten** (nimm eigene IDs wie `mv-2027` oder `bescheid-4711`). Gleicher Schlüssel mit gleicher Datei liefert dieselbe ID und legt nichts neu an; mit anderer Datei kommt `409`. Ein Schlüssel gilt, solange das Dokument aufbewahrt wird.
- **`retain_years`** 3–10, Standard 3: volle Kalenderjahre nach dem Zustelljahr, die der Nachweis bleibt. Mehr als 3 nur für Dokumente, die steuerlich oder handelsrechtlich aufzubewahren sind (§ 147 AO, § 257 HGB). Das Postfach ist der Zustellnachweis, nicht das Archiv des Moduls.
- **`print_after_days`** 0–30, Standard 7: Bleibt ein digital zugestelltes Dokument so lange ungeöffnet, kommt es zusätzlich auf die Druckliste. Bei Fristen (Einladung zur Mitgliederversammlung) entsprechend früher zustellen.
- **`file`**: nur PDF (beginnt mit `%PDF-`), höchstens 10 MiB.

Antwort **`202 {"id": "<uuid>"}`**, ohne Zahlen über Empfänger, Wege oder Öffnungen – auch wenn ein `subject` niemanden trifft.

## Antworten

| Status | Body | Bedeutung |
| --- | --- | --- |
| `202` | `{"id":"<uuid>"}` | angenommen. Ohne Zahlen über Empfänger, Wege oder Öffnungen, auch wenn ein `subject` niemanden trifft. |
| `400` | `{"error":"invalid","fields":{"to":"required"}}` | ungültige Felder, z. B. `{"to": "required"}`, `{"to.members": "invalid"}`, `{"key": "invalid"}`, `{"retain_years": "invalid"}` |
| `400` | `{"error":"invalid_body"}` | kein Multipart, `meta` fehlt oder steht nicht zuerst (dann mit `"fields":{"meta":"required"}`), kein JSON, unbekannte Felder, `file` fehlt |
| `400` | `{"error":"not_pdf"}` | die Datei beginnt nicht mit `%PDF-` |
| `401` | `{"error":"invalid_client"}` | Client-ID oder Secret falsch; mit `WWW-Authenticate: Basic` |
| `403` | `{"error":"forbidden","rights":["core.inbox.deliver"]}` | Manifest ohne `core.inbox.deliver` |
| `405` | `{"error":"method_not_allowed"}` | anderes Verfahren als `POST` |
| `409` | `{"error":"key_conflict"}` | der Schlüssel gehört schon zu einer anderen Datei |
| `413` | `{"error":"too_large"}` | Datei über 10 MiB oder `meta` über 8 KiB |
| `415` | `{"error":"unsupported_media_type"}` | `Content-Type` nicht `multipart/form-data` |
| `507` | `{"error":"quota_exceeded"}` | alle PDFs zusammen über `inbox_quota_mb`; die Administration muss das Kontingent erhöhen |

Gründe in `fields`: `required`, `invalid`. Nach einem Fehler bleibt keine Datei liegen. Bei `500` oder einem Netzfehler einfach mit demselben `key` wiederholen.

Nach erfolgreicher Prüfung der Client-Zugangsdaten antwortet der Kern frühestens nach 50 ms. Das ist Absicht: So lässt sich aus der Antwortzeit nicht ablesen, ob es Empfänger gab. Die 50 ms liegen weit unter den üblichen Zeitgrenzen von HTTP-Clients, eine eingestellte Zeitgrenze muss deshalb nicht erhöht werden. Wer viele Aufrufe sendet, schickt sie parallel oder seltener, damit sich die Wartezeit nicht aufsummiert.

## Reservierte Quelle `core.board`

Dokumente, die der Vorstand in der Verwaltung zustellt, haben die Quelle `core.board` („Vom Vorstand“). Sie ist keine Modul-ID (Modul-IDs haben keinen Punkt), darum kann kein Modul unter ihr zustellen. Ihre Schlüssel (`key`) liegen in einem eigenen Namensraum: Derselbe `key` eines Moduls trifft nie ein Dokument des Vorstands und umgekehrt.

## Was das Modul nicht erfährt

Wer das Dokument bekommen hat, auf welchem Weg, ob es geöffnet oder per Post verschickt wurde: Das sieht nur der Vorstand im Kern. Ein Modul kann Dokumente weder lesen noch zurückziehen.
