# Benachrichtigungen

Kern und Module geben einem Konto Bescheid, dass etwas ansteht: „Varroa-Kontrolle an Stand 3 fällig“, „Neue Einladung“. Eine Benachrichtigung erscheint

- in der **Glocke** der oberen Leiste (Zahl der ungelesenen, ab 100 „99+“), die zur Liste führt,
- im Abschnitt **„Neu“** des [Schreibtischs](schreibtisch.md) (die 20 neuesten ungelesenen),
- in der **Liste** unter `/benachrichtigungen`.

Jedes Konto stellt unter „Profil und Einstellungen“ → „Benachrichtigungen“ (`/einstellungen/benachrichtigungen`) ein, was es von welchem Modul bekommen will. Vorbild sind Home Assistant `persistent_notification` (eine ID ersetzt Doppelte, bei uns der Idempotenz-Schlüssel) und die Notifications-API von Nextcloud (Apps senden über eine Server-API, Glocke, Stummschalten je App).

Dazu kann jedes Konto auf jedem Gerät nach ausdrücklicher Zustimmung **Web-Push** einschalten (siehe [Push](#push)).

Nicht enthalten (eigene Jobs): Push-Einstellungen je Modul oder Art, E-Mail-Hinweis, Live-Aktualisierung der Glocke, Empfänger „Recht“, Senden per CLI, Aufnahme in die DSGVO-Auskunft.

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
| Idempotenz | `(source, key, Empfänger)` 7 Tage |

**Idempotenz:** Derselbe Absender mit demselben `key` an denselben Empfänger (`to`: Konto, Mitglied, `subject` oder Rolle) innerhalb von 7 Tagen legt nichts an; die Antwort ist dieselbe wie beim ersten Mal. Derselbe `key` an einen anderen Empfänger stellt zu: Ob ein Aufruf jemanden erreicht hat, ändert nichts an einem Aufruf an einen anderen Empfänger, so erfährt ein Modul über den Schlüssel nicht, ob ein `subject` erreichbar ist. In `notification_keys` steht je Absender ein SHA-256 (64 Hex-Zeichen) über Schlüssel und Empfänger, weder Schlüssel noch Empfänger im Klartext. Seit dieser Änderung (Dezember 2026) verfallen alte Einträge mit Rohschlüssel nach höchstens 7 Tagen; ein Wiederholungsaufruf über das Update hinweg kann einmal doppelt zustellen. Ein abgelehnter Aufruf (etwa `too_many_recipients`) merkt sich den Schlüssel nicht. Ein Aufruf, der niemanden erreicht (alle Empfänger unbekannt, ohne Sicht auf das Modul, gesperrt oder stummgeschaltet), wird ebenfalls nicht gemerkt; ein erneuter Aufruf mit demselben Schlüssel kann später zustellen, wenn es dann Empfänger gibt. So füllen Aufrufe ohne Empfänger die Tabelle `notification_keys` nicht. Die Antwort an ein Modul ist in jedem Fall `202 {}`.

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

`Send` gibt einen `*notify.ValidationError` mit den ungültigen Feldern zurück, `notify.ErrTooManyRecipients` oder einen Datenbankfehler. Arten des Kerns stehen (noch) nicht in den Einstellungen und lassen sich daher nicht stummschalten. Das gilt bewusst für die Hinweise des [Postfachs](postfach.md) (Quelle `core.inbox`, Art `document`): Ohne Hinweis gilt ein Dokument nicht als zugestellt. Der [Systemzustand](systemzustand.md) meldet sich als `core.system` (Arten `system.backup`, `system.tls`, `system.disk`, `system.module`, `system.update`) an die Rolle `admin`, je Zustand höchstens einmal pro Woche.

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

`vos module validate` prüft: höchstens 50 Arten, jede einmal, Muster wie oben, Name nur auf Deutsch und Englisch (je 1–64 Zeichen, nicht nur Leerzeichen, keine Steuer- oder Formatzeichen wie Richtungswechsel oder Leerzeichen ohne Breite) und `provides.notifications` nur zusammen mit `core.notifications.send`. Ein schon installiertes Modul mit älteren Namen bleibt nutzbar: Der Kern lässt Namen in anderen Sprachen weg und zeigt statt eines ungültigen Namens die Art. Der Kern liest das Manifest bei jedem Aufruf aus der Registrierung (`vos-core oidc-client set`); neue Arten gelten also ohne Neustart. Die Modul-Adresse für Links gilt ab dem nächsten Start des Kerns, wie im Ingress.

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

## Push

In der Oberfläche heißt Push **„Mitteilungen auf diesem Gerät“**; das Fachwort „Push“ steht nur in dieser Dokumentation und in der API. Ein Gerät mit Push meldet sich, wenn eine Benachrichtigung eingeht, auch wenn VereinOS gerade nicht offen ist. Es zeigt **nur den Titel**, nie den Text; Tippen öffnet VereinOS (ein offenes Fenster wird nach vorn geholt und zum Link geführt, sonst öffnet sich der Link). Den Inhalt sieht man erst nach der Anmeldung. Vorbild: Home Assistant Companion bzw. `html5`-Notify (Abo je Gerät, Löschen bei `410`) und die PWA von Stockkarte.

**Bedienung**

- **Hinweis** oben in `/benachrichtigungen`, wenn der Browser Push kann, noch nichts erlaubt oder verboten ist und dieses Gerät kein Abo hat: „Auf diesem Gerät Bescheid bekommen?“ mit „Einschalten“, „Später“ (ausgeblendet bis zur nächsten Anmeldung) und „Jetzt nicht“ (auf diesem Gerät dauerhaft ausgeblendet, `localStorage`). Darunter der Satz, dass es jederzeit unter „Profil und Einstellungen → Benachrichtigungen“ geht; nach „Später“ oder „Jetzt nicht“ bestätigt die App das mit demselben Hinweis (Liveregion, Fokus darauf). Auf iPhone und iPad in Safari (ohne Home-Bildschirm) erscheint der Hinweis ohne „Einschalten“, mit dem Verweis auf die Anleitung in den Einstellungen.
- **Zustimmungsdialog** nach „Einschalten“: Erklärung (nur der Titel erscheint; der Push-Dienst des Browsers – Google, Apple, Microsoft oder Mozilla – leitet Ende-zu-Ende verschlüsselt weiter, teils in den USA, für Apple und Mozilla ohne gleichwertiges Datenschutzniveau und ohne andere Garantien, US-Behörden können auf Gerätekennung und Zeitpunkt zugreifen, und der Klick auf den Hauptknopf ist die Einwilligung dazu, siehe [Datenschutz: Push](datenschutz/push.md); Abmelden jederzeit) mit „Erlauben“ und „Jetzt nicht“. Der Hinweis zum Drittland beschreibt den Knopf „Erlauben“ bzw. „Noch einmal versuchen“ (`aria-describedby`). Erst „Erlauben“ ruft `Notification.requestPermission` auf, direkt im Klick; solange der Browser fragt, sagt der Dialog das. „Jetzt nicht“ im Dialog wirkt wie „Jetzt nicht“ im Hinweis (gemerkt); Escape schließt nur. Sagt der Browser „nein“, erklärt der Dialog, wie man es in den Website-Einstellungen freigibt, und bietet „Noch einmal versuchen“ und „Schließen“ (merkt sich nichts). Andere Fehler unterscheidet er (`PushEnableError` in `lib/push.ts`): Scheitert die Anmeldung beim Push-Dienst des Browsers (`pushManager.subscribe` oder die Registrierung des Service Workers, typisch `AbortError`/`NotAllowedError` durch eine Datenschutz-Einstellung oder einen Blocker), sagt er, dass der Browser keine Anmeldung beim Mitteilungsdienst zulässt, mit einem Link auf die Hilfe [Mitteilungen](hilfe/de/mitteilungen.md#blockiert); in Brave (`navigator.brave.isBrave()`, beim Öffnen des Dialogs bzw. der Geräteseite abgefragt) zusätzlich den Weg über `brave://settings/privacy` → „Google-Dienste für Push-Nachrichten verwenden“. Damit stellt Google die Mitteilungen zu; der Dialog nennt Google schon. Fehlen `PushManager` oder Service Worker erst beim Klick, sagt er, dass der Browser keine Mitteilungen kann (ohne „Noch einmal versuchen“). Fehler des Kerns bleiben „ließen sich nicht einschalten“.
- **Einstellungen** (`/einstellungen/benachrichtigungen`, Abschnitt „Mitteilungen auf diesen Geräten“): die Geräte des Kontos mit Bezeichnung (z. B. „Firefox auf Android“), „Dieses Gerät“ für das eigene, Datum des Einschaltens bzw. der letzten Zustellung und je Gerät „Abmelden“; „Auf diesem Gerät einschalten“ öffnet denselben Dialog. Kann der Browser kein Push, steht dort ein Hinweis statt des Knopfs; auf iPhone und iPad außerhalb der Home-Bildschirm-App die Anleitung (Safari → „Teilen“ → „Zum Home-Bildschirm“). Blockiert der Browser Benachrichtigungen, steht dort, wie man sie freigibt, mit „Noch einmal versuchen“; die App liest die Erlaubnis beim Zurückkehren in den Tab (und bei einer Änderungsmeldung des Browsers) neu, dann erscheint „Auf diesem Gerät einschalten“ wieder. Verschwindet ein fokussierter Knopf (Einschalten, Abmelden), geht der Fokus auf die Überschrift des Abschnitts.
- Beim **Start der App** mit Erlaubnis bestätigt sie das Gerät mit seiner gespeicherten ID (`PUT …/devices/{id}`: `last_seen_at`, ein erneuertes Abo, bei neuem Schlüssel des Kerns ein neues Abo). Ein Gerät legt dabei **nie** neu an, das tut nur der Zustimmungsdialog. Kennt das angemeldete Konto die ID nicht (anderswo abgemeldet, anderes Konto auf dem Gerät angemeldet, nach `core.key`-Tausch gelöscht) oder ist keine ID gespeichert, kündigt die App das Abo im Browser und vergisst die ID: Das Gerät bleibt abgemeldet, bis jemand im Dialog zustimmt. Hat das Gerät einer älteren Fassung des Dialogs zugestimmt (`409 consent_outdated`), behält die App Abo und ID und fragt **erneut** mit demselben Dialog, eigener Überschrift und einem einleitenden Satz; bis zur Zustimmung sendet der Kern nichts an das Gerät, „Jetzt nicht“ meldet es ab (eine Meldung unten am Bildschirm bestätigt das, ebenso „Erlauben“), Schließen fragt beim nächsten Start wieder (Einzelheiten unter [Datenschutz: Push](datenschutz/push.md)). Beim **Abmelden aus VereinOS** löscht die App das Abo dieses Geräts beim Kern und im Browser, bei **„Überall abmelden“** vorher alle Geräte des Kontos (`DELETE …/devices`), damit etwa ein verlorenes Handy nichts mehr anzeigt (Fehler werden jeweils ignoriert). Unabhängig von der App löscht auch der Kern alle Geräte des Kontos, sobald alle Sitzungen enden: nach `POST /api/v1/auth/logout-all` (von jedem Client, auch ohne Web-App) und nach einem Wiederherstellungslink, dem üblichen Weg nach dem Verlust des Handys mit dem Passkey. Scheitert das Löschen, bleiben Abmeldung bzw. Wiederherstellung trotzdem gültig; der Kern schreibt eine Warnung ins Log (ohne Konto-ID), und die Geräte lassen sich in der Geräteliste abmelden. Die App behält ihren eigenen `DELETE …/devices` vor „Überall abmelden“: Er läuft, solange die Sitzung noch gilt, und greift auch, wenn das Löschen im Kern scheitert.

**Was gesendet wird:** `importance: low` erzeugt keinen Push; Stummgeschaltetes kommt wie bisher gar nicht an. Für jede gespeicherte Benachrichtigung legt der Kern **in derselben Transaktion** je Gerät des Kontos einen Eintrag in der Warteschlange an. Der Inhalt ist nur

```json
{"title": "Varroa-Kontrolle", "url": "/benachrichtigungen", "tag": "<ID der Benachrichtigung>"}
```

Der Titel kommt in der Sprache des Geräts, sonst Deutsch, Englisch oder der ersten vorhandenen; `url` ist der Link der Benachrichtigung oder `/benachrichtigungen`. Postfach-Hinweise gehen mit ihrem neutralen Titel „Neues Dokument im Postfach“; der Dokumenttitel steht in ihrem Text und geht nicht mit.

**Versand:** Ein Hintergrundlauf (geweckt nach jedem Senden, sonst alle 30 Sekunden, je Runde höchstens 100, 4 parallel; nach einer vollen Runde sofort die nächste) verschlüsselt nach RFC 8291 (`aes128gcm`, ein Datensatz) und sendet mit VAPID (RFC 8292, ES256, `aud` = Ursprung des Push-Dienstes, `exp` = 12 Stunden, `sub` = `public_url`), `TTL: 86400`, `Urgency: high` für wichtige, sonst `normal`, ohne Weiterleitungen, 10 Sekunden Zeitlimit, höchstens 4 KiB Antwort gelesen.

| Antwort | Folge |
| --- | --- |
| `201`/`202` | erledigt, `last_success_at` des Geräts |
| `404`/`410` | Gerät gelöscht (der Push-Dienst kennt es nicht mehr) |
| `429`, `5xx`, Netzfehler, Token nicht signierbar | neuer Versuch nach 1 Minute, dann doppelt so lang, höchstens 1 Stunde; ein längeres `Retry-After` gilt |
| andere | verworfen |

Nach 24 Stunden wird ein Push verworfen, ebenso ohne Senden, wenn die Benachrichtigung schon gelesen, das Konto gesperrt ist oder das Gerät nicht der aktuellen Fassung des Dialogs zugestimmt hat. Für solche Geräte legt der Kern gar keinen Eintrag an.

**Schutz:** Endpunkte nur mit `https`, Port 443 und einem Host der Push-Dienste der Browser (`fcm.googleapis.com`, `*.push.apple.com`, `updates.push.services.mozilla.com`, `*.notify.windows.com`), geprüft beim Anlegen und beim Senden. Beim Anlegen muss der Host auf öffentliche Adressen auflösen; beim Senden verbindet sich der Kern nur mit öffentlichen Adressen (geprüft nach der Namensauflösung, ohne Proxy). Der private VAPID-Schlüssel liegt nur verschlüsselt in der Datenbank (AES-256-GCM, Schlüssel per HKDF aus `core.key`). Lässt er sich nicht mehr entschlüsseln (`core.key` getauscht), entsteht ein neuer, und **alle Geräte werden gelöscht**; jede Person schaltet Mitteilungen auf ihren Geräten danach neu ein (Dialog).

**Grenzen:** höchstens 10 Geräte je Konto (ein elftes verdrängt das zuerst eingeschaltete, auch wenn es zuletzt gemeldet wurde); derselbe Endpunkt aktualisiert das Gerät, auch wenn ein anderes Konto auf diesem Browser im Dialog zustimmt (das Gerät geht dann auf das neue Konto über, Wartendes des alten wird verworfen); Bezeichnung höchstens 64 Zeichen.

**Sitzungs-API** (Sitzung Pflicht, nur eigener Ursprung, nur eigene Geräte, `Cache-Control: no-store`):

- `GET /api/v1/notifications/push/key` → `{"key": "<öffentlicher VAPID-Schlüssel, base64url>"}`
- `GET /api/v1/notifications/push/devices` → `{"devices": [{"id", "label", "createdAt", "lastSuccessAt"?, "consentAt", "consentCurrent"}]}`, neueste zuerst, nie mit Endpunkt. `consentCurrent` ist `false`, wenn das Gerät einer älteren Fassung des Dialogs zugestimmt hat (dann kein Push).
- `POST /api/v1/notifications/push/devices` mit `{"endpoint", "keys": {"p256dh", "auth"}, "lang", "label", "consentVersion"}` → `200 {"id"}` (nur nach Zustimmung im Dialog; speichert Fassung und Zeitpunkt der Einwilligung). Fehler: `400 invalid` mit `endpoint`, `keys.p256dh`, `keys.auth`, `lang` oder `label: invalid`, und `consentVersion: outdated`, wenn sie fehlt oder nicht die aktuelle Fassung des Kerns ist. Mit `"replaces": "<alter Endpunkt>"` (Service Worker bei `pushsubscriptionchange`) wird nur das Gerät des Kontos mit dem alten Endpunkt aktualisiert, sonst `404`; nichts wird angelegt, leere `label` behält die gespeicherte, Fassung und Zeitpunkt der Einwilligung bleiben (`consentVersion` ist dann nicht nötig); bei veralteter Fassung bleibt auch `last_seen_at`.
- `PUT /api/v1/notifications/push/devices/{id}` mit demselben Körper (ohne `replaces`) → `204`: bestätigt das Gerät (Endpunkt, Schlüssel, Sprache, Bezeichnung, `last_seen_at`; die Einwilligung bleibt). Unbekannte oder fremde ID `404`; ebenso, wenn der Endpunkt inzwischen zu einem anderen Konto gehört. Hat das Gerät einer älteren Fassung zugestimmt, `409 consent_outdated` ohne jede Änderung. Hat das Konto denselben Endpunkt doppelt (etwa nach einer Erneuerung), bleibt nur dieses Gerät.
- `DELETE /api/v1/notifications/push/devices/{id}` → `204`; fremdes oder unbekanntes Gerät `404`.
- `DELETE /api/v1/notifications/push/devices` → `204`: alle Geräte des Kontos („Überall abmelden“).

**Oberfläche:** `web/app/public/sw.js` kennt nur `push`, `notificationclick` und `pushsubscriptionchange`, **keinen `fetch`-Handler und keinen Cache**; Links öffnet er nur mit `http(s)`; Mitteilungen tragen `icon: /icon-192.png` (PNG, weil Android in Mitteilungen kein SVG zeigt; `badge` fehlt bisher). Bei `pushsubscriptionchange` meldet er das neue Abo mit `replaces` und kündigt es bei `404`. `manifest.webmanifest` (Name „VereinOS“, `display: standalone`, `theme_color`, `background_color`, Symbole als SVG und PNG, eines davon `maskable`, siehe `docs/marke/README.md`) liefert der Kern als `application/manifest+json`, `sw.js` mit `no-cache`.

Datenschutz: [Verarbeitungsverzeichnis Push](datenschutz/push.md).

## Technik

- Paket `core/internal/push`: Verschlüsselung (`ece.go`), VAPID (`vapid.go`, signiert mit `core/internal/jws`, das auch die ID-Tokens von OIDC signiert), Geräte (`subscriptions.go`), Warteschlange und Versand (`sender.go`), Sitzungs-API (`http.go`). `notify` übergibt über `notify.Options.Push` (`Enqueue` in der Transaktion, danach `Wake`). Verdrahtung in `core/cmd/vos-core/push_wiring.go`, Job „push devices and queue“ der täglichen Bereinigung (Geräte 180 Tage nicht gemeldet, Warteschlange älter als 24 Stunden). Tabellen `push_vapid_keys`, `push_subscriptions`, `push_queue` (Migration `0025_push.sql`).
- Logs des Versands nennen nur Ergebnis, Status-Code und Host des Push-Dienstes, nie Endpunkt, Konto-ID oder Titel.
- Paket `core/internal/notify`: `Service` (Senden, Liste, Einstellungen, Bereinigung), `Handler` (Sitzungs-API), `ModuleHandler` (Modul-Endpunkt). Es prüft Texte und Links mit den Regeln von `desk.Item` (`desk.ValidText`, `desk.ValidURL`) und Module mit `oidc.Provider.VerifyClient` (SHA-256 des Secrets, Vergleich in konstanter Zeit) und `Subject`.
- Verdrahtung in `core/cmd/vos-core/notify_wiring.go`: Schreibtisch-Quelle `core.notifications` (Abschnitt `new`, die 20 neuesten ungelesenen, `at` = Erstellzeit, Link der Benachrichtigung oder sonst `/benachrichtigungen`), Zähler `notifications` der Leiste (`unread`, `url` = `<public_url>/benachrichtigungen`) und der Job „notifications“ der täglichen Bereinigung.
- Tabellen `notifications`, `notification_keys`, `notification_mutes` (Migration `0020_notifications.sql`). Die ID einer Benachrichtigung ist eine zufällige UUID; die Reihenfolge kommt aus einer internen laufenden Nummer, die nie nach außen geht.
- Logs nur mit Quelle, Art, Grund und Anzahl; nie Titel, Text, Link, `subject` oder Konto-ID. Kein Prüfprotokoll für Senden und Lesen: Es sind persönliche Daten des Kontos, keine Aktion der Administration.

Datenschutz: [Verarbeitungsverzeichnis Benachrichtigungen](datenschutz/benachrichtigungen.md).
