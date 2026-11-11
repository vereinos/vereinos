# Zähler der oberen Leiste melden (`counter.v1`)

Ein Modul sagt dem Kern je Konto, **wie viele ungelesene Einträge** es für dieses Konto hat. Der Kern speichert die Zahl mit einer Ablaufzeit und zeigt sie als Abzeichen am Knopf der [oberen Leiste](topbar.md) auf allen Seiten von Kern und Modulen. Die Leiste ruft das Modul dafür nie auf: Sie bleibt schnell, auch wenn ein Modul langsam oder gerade nicht erreichbar ist, und das Modul erfährt nicht, wann jemand eine Seite öffnet.

Zurzeit gibt es einen Schlüssel: `chat`, der Knopf „Chat“. Je Schlüssel darf **ein** registriertes Modul melden.

## Voraussetzungen

1. Im Manifest die Berechtigung `core.counters.write` und die Schlüssel, die das Modul meldet:

   ```json
   "permissions": ["core.counters.write"],
   "provides": {
     "counters": ["chat"]
   }
   ```

   `counters` ist nicht leer, jeder Schlüssel höchstens einmal, nur `chat`. `provides.counters` ohne die Berechtigung ist ein Manifestfehler.
2. Die Registrierung als OIDC-Client durch die Administration (`vos-core oidc-client set` oder die Installation über die Verwaltung, siehe [Anmeldung an Modulen](../docs/module-anmeldung.md)). Ihr Secret ist zugleich der Zugang zu diesem Endpunkt. Hat ein anderer Client denselben Schlüssel schon, lehnt der Kern die Registrierung ab (`oidc-client set` mit Exit-Code 2; die Installation scheitert mit einer Meldung): erst das andere Modul entfernen oder den Schlüssel aus dem Manifest nehmen.

## Aufruf

Basis-URL ist `VOS_CORE_URL` (`http://core:8080`), also `http://core:8080/api/v1/module/counters`: Der [Rückweg](kern-erreichen.md) erreicht den Kern auch mit `egress: false`.

```http
POST /api/v1/module/counters HTTP/1.1
Host: verein.example
Authorization: Basic base64(client_id:client_secret)
Content-Type: application/json

{
  "counter": "chat",
  "counts": [
    { "subject": "Cu1Sub_fBVweWLmcTWTKiR5gu2DX4XybRhN5CPHeGrU", "unread": 3 },
    { "subject": "9kQ2v-7xqz8sYwF0dTnJ4aLb6MhRcP1eGuV5oZiXtKs", "unread": 0 }
  ]
}
```

Schema: [contracts/counter.v1.json](contracts/counter.v1.json). Client-ID und Secret werden wie bei `client_secret_basic` (RFC 6749 §2.3.1) form-kodiert. Der Body ist höchstens 64 KiB groß; unbekannte Felder werden abgelehnt.

| Feld | Inhalt |
| --- | --- |
| `counter` | der Schlüssel, angemeldet in `provides.counters`: `chat` |
| `counts` | 1 bis 500 Einträge, je Konto einer; ein `subject` höchstens einmal je Aufruf |
| `counts[].subject` | das `sub`, das das Modul aus OIDC für das Konto kennt (43 Zeichen base64url) |
| `counts[].unread` | ganze Zahl von 0 bis 1 000 000. `0` löscht die gespeicherte Zahl des Kontos; der Kern speichert nur Zahlen größer 0. |

Je Konto, Modul und Schlüssel gibt es **eine** Zahl. Ein neuer Aufruf ersetzt sie; einen Idempotenz-Schlüssel braucht es nicht. Das Modul schreibt immer unter seiner eigenen ID. Eine gemeldete Zahl gilt **7 Tage**; danach liest der Kern sie als 0 und die tägliche Bereinigung löscht sie. Wer sicher gehen will, meldet also spätestens alle paar Tage alle Konten noch einmal, auch die mit 0 (der Chat tut das einmal am Tag).

**Was melden:** Melde die Zahl, die die Person als „ungelesen“ erwartet, und lass weg, was sie selbst stummgeschaltet hat; Matrix und Element zählen stummgeschaltete Räume ebenfalls nicht zur Gesamtzahl. Melde nur, was sich gegenüber dem zuletzt bestätigten Wert geändert hat, gesammelt alle paar Sekunden, nicht bei jeder Nachricht einzeln: Der Kern antwortet frühestens nach 50 ms (siehe unten), und ein Aufruf trägt bis zu 500 Konten.

## Antworten

| Status | Body | Bedeutung |
| --- | --- | --- |
| `202` | `{}` | angenommen. Immer gleich, ob und für welche Konten etwas gespeichert wurde (fremdes oder unbekanntes `subject`, gesperrtes Konto, Konto ohne Recht für das Modul). |
| `400` | `{"error":"invalid","fields":{"counts.3.unread":"invalid"}}` | ungültige Felder: `counter` (`required`, `unknown`: nicht in `provides.counters`), `counts` (`required`, `invalid`: keine oder mehr als 500 Einträge), `counts.<n>.subject` (`required`, `invalid`, `duplicate`), `counts.<n>.unread` (`required`, `invalid`) |
| `400` | `{"error":"invalid_body"}` | kein JSON, unbekanntes Feld, falscher Typ oder mehr als ein JSON-Wert |
| `401` | `{"error":"invalid_client"}` | unbekannter Client, falsches Secret oder keine Basic-Anmeldung; mit `WWW-Authenticate: Basic` |
| `403` | `{"error":"forbidden","rights":["core.counters.write"]}` | das gespeicherte Manifest hat `core.counters.write` nicht |
| `413` | `{"error":"too_large"}` | Body über 64 KiB |
| `415` | `{"error":"unsupported_media_type"}` | kein `Content-Type: application/json` |

Bei jedem Fehler wird nichts gespeichert, auch nicht die gültigen Einträge desselben Aufrufs. Wiederholen ist immer sicher.

Nach erfolgreicher Prüfung der Client-Zugangsdaten antwortet der Kern frühestens nach 50 ms. Das ist Absicht: So lässt sich aus der Antwortzeit nicht ablesen, welche Konten es gab oder das Modul sehen dürfen. Die 50 ms liegen weit unter den üblichen Zeitgrenzen von HTTP-Clients.

### Codes in `fields` und was zu tun ist

| Code | Bedeutung | Was tun |
| --- | --- | --- |
| `required` | Pflichtfeld fehlt | Feld ergänzen. Zum Löschen `"unread": 0` senden. |
| `invalid` | Wert hat die falsche Form oder liegt außerhalb der Grenzen: `subject` passt nicht, `unread` nicht 0 bis 1 000 000, keine oder mehr als 500 Einträge | Wert korrigieren. Ein `invalid` geht nicht durch Wiederholen weg. |
| `duplicate` | dasselbe `subject` steht zweimal im Aufruf | Je Konto einen Eintrag senden, den letzten Stand. |
| `unknown` | `counter` steht nicht in `provides.counters` des gespeicherten Manifests | Schlüssel im Manifest anmelden und das Modul neu registrieren lassen. |

Die anderen Antworten: `invalid_body` heißt, den Body als genau ein JSON-Objekt ohne zusätzliche Felder und mit den richtigen Typen senden. `invalid_client` heißt, `client_id` und Secret prüfen. `forbidden` heißt, `core.counters.write` ins Manifest aufnehmen und neu registrieren lassen. `too_large` (413) heißt, weniger Einträge je Aufruf senden. `unsupported_media_type` heißt, `Content-Type: application/json` setzen. Erst bei `5xx`, `429` (mit `Retry-After`) oder Netzfehlern später wiederholen; bei `401` und `403` eine Weile pausieren, der Fehler liegt an der Registrierung.

## Wer den Knopf sieht

Der Kern rechnet für jedes aktive Konto das `sub` dieses Moduls **einmal je Aufruf** aus und vergleicht; gespeichert wird nur die Konto-Kennung, nie das `sub`. Eine Zahl bekommt nur ein Konto, das das Modul sehen darf (ein Recht aus `provides.rights`, `admin` hat alle; ohne `provides.rights` alle angemeldeten Konten). Geprüft wird beim Schreiben und noch einmal bei jedem Lesen.

Der Knopf `chat` erscheint in der Leiste, sobald ein registriertes Modul `chat` meldet darf (Berechtigung und Schlüssel), der Ingress seine Oberfläche ausliefert und das Konto es sehen darf; dann mit der gespeicherten Zahl oder 0, und der Knopf führt zur Adresse des Moduls. Fehlt eines davon, fehlt der Schlüssel in `GET /api/v1/topbar` und die Leiste zeigt keinen Knopf. Gibt es mehrere Module, die das dürften (nur nach einer Änderung von Hand an der Datenbank möglich), nimmt der Kern das zuerst registrierte.

## Datenschutz und Sicherheit

- Der Kern erfährt je Konto **eine Zahl**. Keine Gesprächs-IDs, keine Namen, keine Inhalte und nicht, wer mit wem schreibt. Melde nichts anderes als Zahlen.
- Gespeichert werden Konto-Kennung, Modul-ID, Schlüssel, Zahl (nur größer 0) und Zeiten: höchstens 7 Tage nach der letzten Meldung, mit dem Konto, mit dem Client und bei Meldung 0 sofort. Nichts davon kommt ins Prüfprotokoll oder in Logs ([Verarbeitungsverzeichnis](../docs/datenschutz/zaehler.md)).
- Kein Cookie zählt, CORS gibt es nicht; der Aufruf kommt vom Server des Moduls, nie aus dem Browser. Fehlversuche loggt der Kern nur mit der `client_id`.
- Durch die feste Antwort `202` und die Mindestzeit erfährt das Modul nichts über fremde oder gesperrte Konten.

## Später

Weitere Schlüssel (etwa `inbox` aus Modulen), Live-Aktualisierung der Leiste innerhalb des Moduls, Zähler für Konten aus Modulen ohne Oberfläche.
