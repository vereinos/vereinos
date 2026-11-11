# Kachel-Daten senden (`tile.v1`)

Ein Modul sagt dem Kern, was auf seiner Kachel im [Schreibtisch](../docs/schreibtisch.md#kacheln) eines Kontos stehen soll: **eine Zahl**, **eine kurze Liste** oder **den nächsten Termin**. Der Kern speichert die Daten mit einer Ablaufzeit und zeichnet die Kachel selbst. Der Schreibtisch ruft das Modul dafür nie auf: Er bleibt schnell, auch wenn ein Modul langsam oder gerade nicht erreichbar ist, und das Modul erfährt nicht, wann jemand den Schreibtisch öffnet.

Module liefern nur Daten, kein HTML, keine Bilder und keinen Code. Ohne Daten (oder nach Ablauf) zeigt die Kachel wie bisher nur den Modulnamen.

## Voraussetzungen

1. Im Manifest die Berechtigung `core.tiles.write` und die Arten, die das Modul sendet:

   ```json
   "permissions": ["core.tiles.write"],
   "provides": {
     "tiles": { "types": ["count", "event"] }
   }
   ```

   `types` ist nicht leer, jede Art höchstens einmal, nur `count`, `list` und `event`. `provides.tiles` ohne die Berechtigung ist ein Manifestfehler.
2. Die Registrierung als OIDC-Client durch die Administration (`vos-core oidc-client set`, siehe [Anmeldung an Modulen](../docs/module-anmeldung.md)). Ihr Secret ist zugleich der Zugang zu diesem Endpunkt.

## Aufruf

Basis-URL ist `VOS_CORE_URL` (`http://core:8080`), also `http://core:8080/api/v1/module/tiles`: Der [Rückweg](kern-erreichen.md) erreicht den Kern auch mit `egress: false`.

```http
POST /api/v1/module/tiles HTTP/1.1
Host: verein.example
Authorization: Basic base64(client_id:client_secret)
Content-Type: application/json

{
  "to": { "subject": "Cu1Sub_fBVweWLmcTWTKiR5gu2DX4XybRhN5CPHeGrU" },
  "ttl": 86400,
  "tile": {
    "type": "count",
    "title": { "de": "Offene Kontrollen", "en": "Open checks" },
    "count": 3,
    "url": "https://imkerei-k7m2qx9a.verein.example/kontrollen"
  }
}
```

Schema: [contracts/tile.v1.json](contracts/tile.v1.json). Client-ID und Secret werden wie bei `client_secret_basic` (RFC 6749 §2.3.1) form-kodiert. Der Body ist höchstens 16 KiB groß; unbekannte Felder werden abgelehnt.

| Feld | Inhalt |
| --- | --- |
| `to.subject` | das `sub`, das das Modul aus OIDC für das Konto kennt. Ein Aufruf gilt genau einem Konto. |
| `ttl` | Sekunden, bis die Daten ablaufen: 300 bis 604 800 (7 Tage), Standard 86 400 (ein Tag) |
| `tile` | die Daten, oder `null`: dann löscht der Kern die Kachel-Daten des Kontos für dieses Modul |
| `tile.type` | `count`, `list` oder `event`, angemeldet in `provides.tiles.types` |
| `tile.title` | Pflicht, Texte je Sprache, je 1–120 Zeichen, keine Steuerzeichen. Bei `count` die Beschriftung der Zahl, bei `list` die Überschrift der Liste, bei `event` der Name des Termins. |
| `tile.count` | nur und Pflicht bei `count`: ganze Zahl von 0 bis 1 000 000 |
| `tile.rows` | nur und Pflicht bei `list`: 1–5 Zeilen `{"title": {…}, "url": "…"}`; `title` wie oben, `url` freiwillig |
| `tile.at` | nur und Pflicht bei `event`: Beginn des Termins, RFC 3339 mit Zeitzone (`2026-10-26T18:30:00+02:00`). Hat er begonnen, zeigt die Kachel nur den Namen. |
| `tile.url` | freiwillig: ein Pfad des Kerns (`/…`) oder eine Adresse auf dem eigenen Modul-Host. Ohne `url` führt die Kachel zur Adresse des Moduls. Andere Hosts, auch die anderer Module, `javascript:` und protokoll-relative Links werden abgelehnt. Dasselbe gilt für `rows[].url`. |

Je Konto und Modul gibt es **eine** Kachel. Ein neuer Aufruf ersetzt die alten Daten ganz, einen Idempotenz-Schlüssel braucht es nicht. Das Modul schreibt immer unter seiner eigenen ID, ein Feld `source` gibt es nicht. Wer viele Konten versorgt, ruft je Konto einmal auf, am besten dann, wenn sich etwas ändert, und spätestens vor Ablauf von `ttl`.

**Titel bei `count`:** Der Titel beschreibt die Zahl als Etikett, kein Satz und kein Doppelpunkt: „Offene Kontrollen“, „Neue Anmeldungen“, nicht „Es gibt offen:“ oder „Kontrollen, die offen sind“. Die Kachel zeigt die Zahl groß und den Titel darunter; Screenreader lesen „Imkerei: 3 Offene Kontrollen“.

**Zeilen ohne `url` (bei `list`):** Eine Zeile ohne `url` steht als reiner Text da und ist nicht anklickbar. Der Modulname über der Liste führt immer zu `tile.url` bzw. zur Adresse des Moduls. Gib `url` also für jede Zeile an, die eine eigene Seite im Modul hat; lass sie weg, wenn die Zeile nur informiert.

Beispiele für die anderen Arten:

```json
{ "type": "list", "title": { "de": "Stände mit fälliger Kontrolle" },
  "rows": [ { "title": { "de": "Stand 3" }, "url": "https://imkerei-k7m2qx9a.verein.example/staende/3" },
            { "title": { "de": "Stand 5" } } ] }

{ "type": "event", "title": { "de": "Imkertreffen" }, "at": "2026-10-26T18:30:00+02:00" }
```

## Antworten

| Status | Body | Bedeutung |
| --- | --- | --- |
| `202` | `{}` | angenommen. Immer gleich, ob die Daten gespeichert wurden oder nicht (fremdes oder unbekanntes `subject`, gesperrtes Konto, Konto ohne Recht für das Modul). |
| `400` | `{"error":"invalid","fields":{"tile.type":"unknown"}}` | ungültige Felder: `to` (`required`), `to.subject` (`required`, `invalid`), `tile` (`required`, `too_large`: über 8 KiB gespeicherte Daten), `ttl`, `tile.type` (`required`, `invalid`, `unknown`: nicht angemeldet), `tile.title` (`required`, `invalid`), `tile.count`, `tile.rows`, `tile.rows.<n>.title`, `tile.rows.<n>.url`, `tile.at`, `tile.url` |
| `400` | `{"error":"invalid_body"}` | kein JSON, unbekanntes Feld oder mehr als ein JSON-Wert |
| `401` | `{"error":"invalid_client"}` | unbekannter Client, falsches Secret oder keine Basic-Anmeldung; mit `WWW-Authenticate: Basic` |
| `403` | `{"error":"forbidden","rights":["core.tiles.write"]}` | das gespeicherte Manifest hat `core.tiles.write` nicht |
| `413` | `{"error":"too_large"}` | Body über 16 KiB |
| `415` | `{"error":"unsupported_media_type"}` | kein `Content-Type: application/json` |

Bei jedem Fehler wird nichts gespeichert. Wiederholen ist immer sicher.

Nach erfolgreicher Prüfung der Client-Zugangsdaten antwortet der Kern frühestens nach 50 ms. Das ist Absicht: So lässt sich aus der Antwortzeit nicht ablesen, ob es Empfänger gab. Die 50 ms liegen weit unter den üblichen Zeitgrenzen von HTTP-Clients, eine eingestellte Zeitgrenze muss deshalb nicht erhöht werden. Wer viele Aufrufe sendet, schickt sie parallel oder seltener, damit sich die Wartezeit nicht aufsummiert.

### Codes in `fields` und was zu tun ist

| Code | Bedeutung | Was tun |
| --- | --- | --- |
| `required` | Pflichtfeld fehlt (z. B. `to.subject`, `tile.type`, `tile.title`, `tile.count` bei `count`, `tile.rows` bei `list`, `tile.at` bei `event`) | Feld ergänzen. Zum Löschen der Kachel `"tile": null` senden, nicht `tile` weglassen. |
| `invalid` | Wert hat die falsche Form oder liegt außerhalb der Grenzen: `subject` passt nicht, `ttl` nicht zwischen 300 und 604 800, Zahl nicht 0 bis 1 000 000, mehr als 5 oder keine Zeilen, Text leer, über 120 Zeichen oder mit Steuerzeichen, `at` ohne Zeitzone, `url` auf fremden Host, `javascript:` oder `//…`, unbekannter `tile.type`, oder ein Feld, das nicht zur Art gehört (`count` bei `list` usw.) | Wert nach der Feldtabelle oben korrigieren. Ein `invalid` geht nicht durch Wiederholen weg. |
| `unknown` | `tile.type` ist eine bekannte Art, steht aber nicht in `provides.tiles.types` des gespeicherten Manifests | Art im Manifest anmelden und das Manifest neu registrieren lassen, oder eine angemeldete Art senden. |
| `too_large` | `tile` ergibt gespeichert mehr als 8 KiB | Weniger Sprachen oder kürzere Titel senden; meist reichen `de` und `en`. |

Die anderen Antworten: `invalid_body` heißt, den Body als genau ein JSON-Objekt ohne zusätzliche Felder senden. `invalid_client` heißt, `client_id` und Secret prüfen (Administration: `vos-core oidc-client set`). `forbidden` heißt, `core.tiles.write` ins Manifest aufnehmen und neu registrieren lassen. `too_large` (413) heißt, den Body unter 16 KiB halten. `unsupported_media_type` heißt, `Content-Type: application/json` setzen. Erst bei `5xx` oder Netzfehlern später mit Pause wiederholen.

## Wer die Kachel sieht

Der Kern rechnet für jedes aktive Konto das `sub` dieses Moduls aus und vergleicht; gespeichert wird nur die Konto-Kennung, nie das `sub`. Daten bekommt nur ein Konto, das das Modul sehen darf (ein Recht aus `provides.rights`, `admin` hat alle; ohne `provides.rights` alle angemeldeten Konten). Geprüft wird beim Schreiben und noch einmal bei jedem Lesen: Verliert das Konto das Recht oder entfernt die Administration den Client, verschwinden die Daten vom Schreibtisch.

## Datenschutz und Sicherheit

- Kachel-Daten sind personenbezogen („3 offene Kontrollen an deinem Stand“). **Schreib so wenig wie möglich hinein:** eine Zahl und eine knappe Beschriftung reichen fast immer. Keine Namen anderer Personen, keine Gesundheits- oder Finanzangaben.
- Der Kern bewahrt die Daten höchstens bis zum Ablauf von `ttl` auf und löscht sie bei der nächsten täglichen Bereinigung, mit dem Konto sofort. Sie kommen nicht ins Prüfprotokoll und nicht in Logs ([Verarbeitungsverzeichnis](../docs/datenschutz/kacheln.md)).
- Kein Cookie zählt, CORS gibt es nicht; der Aufruf kommt vom Server des Moduls, nie aus dem Browser. Fehlversuche loggt der Kern nur mit der `client_id`.
- Die Oberfläche zeigt alle Texte nur als Text, nie als HTML.

## Später

Empfänger „Rolle“ oder „alle Konten, die das Modul sehen“, Aufrufe für mehrere `subject`s auf einmal, mehrere Kacheln je Modul, weitere Arten (Fortschritt, Ampel), `client_credentials` mit Access-Token.
