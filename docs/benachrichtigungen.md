# Benachrichtigungen

Kern und Module geben einem Konto Bescheid, dass etwas ansteht: „Varroa-Kontrolle an Stand 3 fällig“, „Neue Einladung“. Eine Benachrichtigung erscheint

- in der **Glocke** der oberen Leiste (Zahl der ungelesenen, ab 100 „99+“), die zur Liste führt,
- im Abschnitt **„Neu“** des [Schreibtischs](schreibtisch.md) (die 20 neuesten ungelesenen),
- in der **Liste** unter `/benachrichtigungen`.

Jedes Konto stellt unter „Profil und Einstellungen“ → „Benachrichtigungen“ (`/einstellungen/benachrichtigungen`) ein, was es von welchem Modul bekommen will. Vorbild sind Home Assistant `persistent_notification` (eine ID ersetzt Doppelte, bei uns der Idempotenz-Schlüssel) und die Notifications-API von Nextcloud (Apps senden über eine Server-API, Glocke, Stummschalten je App).

Nicht enthalten (eigene Jobs): Web-Push, E-Mail-Hinweis, Live-Aktualisierung der Glocke, Empfänger „Recht“, Senden per CLI, Aufnahme in die DSGVO-Auskunft.

## Bedienung

**Liste** (`/benachrichtigungen`): das Neueste zuerst, 20 je Seite, „Mehr laden“ holt die nächsten. Ungelesene haben einen Punkt (für Screenreader „Ungelesen“) und einen fetten Titel, also nicht nur eine andere Farbe. Wichtige (`importance: high`) tragen „Wichtig“. Tippen markiert als gelesen und öffnet den Link: einen Pfad des Kerns in der Oberfläche, die Adresse eines Moduls im selben Tab. Ohne Link markiert Tippen nur als gelesen. „Alle als gelesen markieren“ gilt für alle eigenen Benachrichtigungen. Leerzustand: „Gerade gibt es nichts Neues.“

**Einstellungen** (`/einstellungen/benachrichtigungen`): je Modul ein Schalter („Benachrichtigungen von Imkerei“), darunter je Art ein Schalter. Jeder Schalter speichert sofort; schlägt das Speichern fehl, springt er zurück und ein Hinweis erscheint. Ist ein Modul aus, kommt von ihm gar nichts, und die Schalter der Arten sind gesperrt; die Einstellungen der Arten bleiben erhalten, bis das Modul wieder an ist. Aufgeführt sind die Module, die Benachrichtigungen senden dürfen und die das Konto sehen darf.

Titel und Text erscheinen nur als Text, nie als HTML.

## Empfänger

Die Empfänger stehen **beim Senden** fest; nichts wird vorgemerkt oder nachgeliefert:

- **Konto** (nur Kern): dieses Konto.
- **Mitglied** (nur Kern): sein Konto (`accounts.member_id`).
- **Rolle**: alle nicht gesperrten Konten, die die Rolle in diesem Moment haben. Wer die Rolle später bekommt, sieht ältere Benachrichtigungen nicht.
- **Subject** (nur Module): das Konto, dessen pseudonyme Kennung (`sub` aus [OIDC](module-anmeldung.md)) für dieses Modul passt. Der Kern berechnet sie dazu für jedes aktive Konto neu; gespeichert ist sie nirgends.

Je Konto entsteht genau eine Zeile. Nichts bekommen, ohne Fehler und ohne dass es gespeichert wird: ein Mitglied ohne Konto, ein gesperrtes Konto, ein Konto, das die Quelle oder die Art stummgeschaltet hat, eine unbekannte Rolle. Bei Modulen zusätzlich jedes Konto, das das Modul nicht sehen darf (dieselbe Regel wie im [Modul-Raster](../sdk/topbar.md): ein Recht aus `provides.rights`, `admin` hat alle; ohne `provides.rights` sehen es alle).

## Grenzen

| Was | Grenze |
| --- | --- |
| Empfänger-Konten je Aufruf | 2 000; darüber `400 too_many_recipients`, nichts gespeichert |
| Benachrichtigungen je Konto | 500; darüber fallen die ältesten weg |
| Titel | Pflicht, je Sprache 1–120 Zeichen, keine Steuerzeichen |
| Text | freiwillig, je Sprache 1–300 Zeichen, keine Steuerzeichen |
| Sprachen | höchstens 32, Kürzel wie `de`, `en`, `pt-BR` |
| `kind` | `^[a-z0-9][a-z0-9.-]{0,63}$` |
| `importance` | `low`, `normal` (Standard), `high` |
| `url` | freiwillig; Pfad des Kerns (`/…`, nicht `//`, ohne Backslash) oder absolute `http(s)`-URL, höchstens 2 048 Zeichen; bei Modulen nur ein Kern-Pfad oder die eigene Modul-Adresse |
| `key` | Pflicht, 1–128 druckbare ASCII-Zeichen |
| Aufbewahrung | 90 Tage ab Erstellung, gelesen oder nicht |
| Idempotenz | `(source, key)` 7 Tage |

**Idempotenz:** Derselbe Absender mit demselben `key` innerhalb von 7 Tagen legt nichts an; die Antwort ist dieselbe wie beim ersten Mal. Ein abgelehnter Aufruf (etwa `too_many_recipients`) merkt sich den Schlüssel nicht. Ein Aufruf, der niemanden erreicht (alle Empfänger unbekannt, ohne Sicht auf das Modul, gesperrt oder stummgeschaltet), wird ebenfalls nicht gemerkt; ein erneuter Aufruf mit demselben Schlüssel kann später zustellen, wenn es dann Empfänger gibt. So füllen Aufrufe ohne Empfänger die Tabelle `notification_keys` nicht. Die Antwort an ein Modul ist in jedem Fall `202 {}`.

## Senden aus dem Kern

```go
err := notifySvc.Send(ctx, notify.Notification{
	To:     notify.Recipient{MemberID: memberID}, // genau eins: AccountID, MemberID, Role
	Source: "core.members",                       // "core.<name>"
	Kind:   "invite.expiring",
	Title:  map[string]string{"de": "Einladung läuft ab", "en": "Invitation expires"},
	URL:    "/verwaltung/konten",
	Key:    "invite-expiring-" + inviteID,
})
```

`Send` gibt einen `*notify.ValidationError` mit den ungültigen Feldern zurück, `notify.ErrTooManyRecipients` oder einen Datenbankfehler. Arten des Kerns stehen (noch) nicht in den Einstellungen und lassen sich daher nicht stummschalten. Das gilt bewusst für die Hinweise des [Postfachs](postfach.md) (Quelle `core.inbox`, Art `document`): Ohne Hinweis gilt ein Dokument nicht als zugestellt.

## Senden aus einem Modul

`POST /api/v1/module/notifications` mit HTTP Basic (`client_id:client_secret` des OIDC-Clients). Vertrag, Beispiele und Fehler: [sdk/notifications.md](../sdk/notifications.md). Das Modul braucht im Manifest die Berechtigung `core.notifications.send` und meldet seine Arten in `provides.notifications` an:

```json
"permissions": ["core.notifications.send"],
"provides": {
  "rights": ["imkerei.staende.lesen"],
  "notifications": [
    { "kind": "varroa.check", "name": { "de": "Varroa-Kontrolle", "en": "Varroa check" } }
  ]
}
```

`vos module validate` prüft: höchstens 50 Arten, jede einmal, Muster wie oben, Name auf Deutsch und Englisch (je höchstens 64 Zeichen, keine Steuerzeichen), und `provides.notifications` nur zusammen mit `core.notifications.send`. Der Kern liest das Manifest bei jedem Aufruf aus der Registrierung (`vos-core oidc-client set`); neue Arten gelten also ohne Neustart. Die Modul-Adresse für Links gilt ab dem nächsten Start des Kerns, wie im Ingress.

## Sitzungs-API

Alle Aufrufe brauchen eine Sitzung (sonst `401 unauthenticated`), tragen `Cache-Control: no-store` und beantworten keine CORS-Anfragen. Schreiben geht wie überall im Kern nur vom eigenen Ursprung. Jedes Konto sieht und ändert nur seine eigenen Einträge.

### `GET /api/v1/notifications?before=<id>&limit=<1..50>`

`limit` Standard 20. `before` ist die ID des letzten Eintrags der vorigen Seite.

```json
{
  "items": [
    {
      "id": "3f0c…", "source": "imkerei", "sourceName": {"de": "Imkerei", "en": "Beekeeping"},
      "kind": "varroa.check", "importance": "high",
      "title": {"de": "Varroa kontrollieren", "en": "Check for varroa"}, "text": {"de": "Stand 3"},
      "url": "https://imkerei-k7m2qx9a.verein.example/staende/3",
      "createdAt": "2026-10-25T08:00:00Z", "read": false
    }
  ],
  "more": true
}
```

`sourceName` fehlt bei Quellen des Kerns (die Oberfläche zeigt dann „Verein“), `text` und `url` fehlen, wenn es keine gibt. Fehler: `400 {"error":"invalid","fields":{…}}` mit `limit: invalid`, `before: invalid` (zu lang) oder `before: unknown` (keine eigene Benachrichtigung).

### `POST /api/v1/notifications/{id}/read` und `POST /api/v1/notifications/read-all`

Antwort `204`. Eine fremde oder unbekannte ID: `404 not_found`. Nochmals lesen ändert nichts.

### `GET` und `PUT /api/v1/notifications/settings`

```json
{
  "sources": [
    {
      "source": "imkerei", "name": {"de": "Imkerei", "en": "Beekeeping"}, "muted": false,
      "kinds": [{"kind": "varroa.check", "name": {"de": "Varroa-Kontrolle", "en": "Varroa check"}, "muted": true}]
    }
  ]
}
```

`PUT` nimmt dieselbe Form (Namen werden ignoriert) und ersetzt für jede genannte Quelle, was das Konto von ihr stummgeschaltet hat: die Quelle selbst bei `muted: true`, die Arten mit `muted: true`. Nicht genannte Arten einer genannten Quelle sind danach nicht mehr stummgeschaltet; nicht genannte Quellen bleiben, wie sie sind. Antwort `200` mit dem neuen Stand. Fehler (es ändert sich nichts): `400 invalid` mit `sources: required` oder `too_large` (Body über 16 KiB), `sources.<n>.source: required | unknown | duplicate` (`unknown` auch für ein Modul, das das Konto nicht sehen darf), `sources.<n>.kinds.<m>.kind: required | unknown | duplicate`; `400 invalid_body` bei unbekannten Feldern oder kaputtem JSON; `415` ohne JSON.

## Technik

- Paket `core/internal/notify`: `Service` (Senden, Liste, Einstellungen, Bereinigung), `Handler` (Sitzungs-API), `ModuleHandler` (Modul-Endpunkt). Es prüft Texte und Links mit den Regeln von `desk.Item` (`desk.ValidText`, `desk.ValidURL`) und Module mit `oidc.Provider.VerifyClient` (SHA-256 des Secrets, Vergleich in konstanter Zeit) und `Subject`.
- Verdrahtung in `core/cmd/vos-core/notify_wiring.go`: Schreibtisch-Quelle `core.notifications` (Abschnitt `new`, die 20 neuesten ungelesenen, `at` = Erstellzeit, Link der Benachrichtigung oder sonst `/benachrichtigungen`), Zähler `notifications` der Leiste (`unread`, `url` = `<public_url>/benachrichtigungen`) und der Job „notifications“ der täglichen Bereinigung.
- Tabellen `notifications`, `notification_keys`, `notification_mutes` (Migration `0020_notifications.sql`). Die ID einer Benachrichtigung ist eine zufällige UUID; die Reihenfolge kommt aus einer internen laufenden Nummer, die nie nach außen geht.
- Logs nur mit Quelle, Art, Grund und Anzahl; nie Titel, Text, Link, `subject` oder Konto-ID. Kein Prüfprotokoll für Senden und Lesen: Es sind persönliche Daten des Kontos, keine Aktion der Administration.

Datenschutz: [Verarbeitungsverzeichnis Benachrichtigungen](datenschutz/benachrichtigungen.md).
