# Kalender

Der **Kalender** sammelt die Termine aller Module und die **Vereinstermine** an einer Stelle. Module melden ihre Termine beim Kern an ([sdk/calendar.md](../sdk/calendar.md)); Vereinstermine (Versammlung, Training, Gespräch) trägt ein, wer das Recht **Termine pflegen** hat, direkt im Kalender. Jedes Konto sieht auf der Seite **Kalender** (`/kalender`) alle Termine, die es sehen darf, heute fällige auch auf dem [Schreibtisch](schreibtisch.md), und auf Wunsch in der eigenen Kalender-App über einen geheimen Abo-Link. Das Vorbild ist Home Assistant (Kalender verschiedener Integrationen in einer Ansicht) und die „geheime iCal-Adresse“ von Nextcloud und Google mit Zurücksetzen.

Nicht enthalten (noch): Zielgruppe Gruppe, Wiederholungen, Einladungen und Zusagen, eigene Termine von Mitgliedern, Erinnerungen und Benachrichtigungen beim Anlegen, CalDAV, Termine per CLI.

## Wer was sieht

Der Kern prüft bei **jedem Lesen** (Liste, Schreibtisch, Abo):

1. Das Konto ist aktiv (nicht gesperrt).
2. Das Konto darf das Modul sehen, wie in der [oberen Leiste](../sdk/topbar.md): ein Recht aus `provides.rights` des Moduls, `admin` alle, ohne `provides.rights` jedes Konto. Das Modul ist als OIDC-Client registriert und hat `core.calendar.write`. Vereinstermine (Quelle `core`) sieht jedes Konto, das kein Gast ist.
3. Die Zielgruppe passt: `account` (genau dieses Konto), `role` (das Konto hat die Rolle **jetzt**) oder `all`.

Bekommt ein Konto später eine Rolle, sieht es deren Termine sofort; verliert es sie, sind sie weg.

## Oberfläche

Die Seite **Kalender** steht in der Navigation des Mitgliederbereichs (Symbol Kalender). Der Umschalter **Woche**/**Monat** wählt die Ansicht. Die Woche zeigt eine Agenda, einspaltig nach Tagen; ein mehrtägiger Termin steht an jedem seiner Tage. „Vorherige Woche“, „Heute“ und „Nächste Woche“ blättern. Der Monat zeigt ein Raster ganzer Wochen ab Montag (28 bis 42 Tage, in **einem** Aufruf geladen); jeder Tag ist ein Knopf, darunter stehen die Termine des gewählten Tages (Vorbild: Monatsraster und Tagesliste von Nextcloud Calendar und Google Kalender). Auf schmalen Bildschirmen zeigt das Raster je Termin einen Punkt, ab 600 px bis zu drei Titel. „Vorheriger Monat“, „Heute“ und „Nächster Monat“ blättern. Filter-Chips je Quelle („Verein“ und je Modul; „Alle“ hebt den Filter auf). Ein Link „Hilfe zum Kalender“ führt zur [Hilfe-Seite](hilfe/de/kalender.md).

- `?ansicht=monat` zeigt den Monat, ohne den Parameter die Woche.
- `?quelle=<modul-id>` setzt den Filter (`core` für Vereinstermine). Module verlinken so auf „ihre“ Termine im Kalender.
- `?datum=YYYY-MM-DD` zeigt die Woche bzw. den Monat dieses Tages und wählt im Monat den Tag; der Schreibtisch verlinkt Termine ohne eigenen Link so.
- Leerzustand: „In dieser Woche steht nichts an.“ bzw. „In diesem Monat steht nichts an.“, mit dem Recht darunter „Termin anlegen“. Ist ein Filter gewählt, steht dort „In dieser Woche gibt es von „<Modul>“ keine Termine.“ mit dem Knopf „Alle anzeigen“.
- Der gewählte Chip zeigt ein Häkchen (nicht nur eine andere Farbe); Terminlinks sind mindestens 48 px hoch, Links auf andere Seiten tragen `rel="noopener noreferrer"`.

### Vereinstermine pflegen

Mit dem Recht `core.calendar.manage` („Termine pflegen“) steht oben der Knopf **Termin anlegen**, und bei jedem Vereinstermin (`editable`) **Ändern** und **Löschen**. Anlegen und Ändern öffnen einen Dialog: Titel (Deutsch, Englisch freiwillig), Beschreibung, Ort, **Ganztägig** mit erstem und letztem Tag oder Beginn und Ende, und **Wer sieht den Termin?**: alle Mitglieder mit Konto, wer eine Rolle hat (Auswahl aus den Rollen, braucht `core.roles.read`) oder eine Person (Auswahl aus den aktiven Konten ohne Gäste, braucht `core.accounts.read`); ohne das jeweilige Recht ist die Wahl sichtbar, aber gesperrt, mit dem Hinweis auf das Recht. Fehler des Kerns stehen am Feld. Löschen fragt vorher nach. Nach dem Schließen geht der Fokus zurück auf den auslösenden Knopf, nach dem Löschen auf „Termin anlegen“; eine Statusmeldung sagt, was geschehen ist. Ohne das Recht gibt es die Knöpfe nicht. Kein Assistent: Es ist ein einzelner Dialog.

**Warum im Kern und kein Modul:** Der Kalender ist ein Kern-Dienst (Entscheidung 2026-10-24); Speicher, Zielgruppen, Abo, Export und Auskunft gibt es dort schon. Ein Modul „Termine“ bräuchte Container, Datenbank, OIDC-Client und Pflicht-Endpunkte, nur um dieselben Zeilen noch einmal zu speichern. Vorbild im eigenen Haus ist das Postfach (Module stellen zu, der Vorstand kann selbst zustellen); für Zielgruppen nach Rolle hitobito (Anlässe je Gruppe/Rolle). Fachliche Termine melden weiter die Module.

### Kalender-Abo

Die Karte „Kalender-Abo“ auf derselben Seite erzeugt einen geheimen Link für Kalender-Apps (iCal). Der Link erscheint **nur einmal**, mit „Kopieren“; danach zeigt die Karte nur noch, seit wann das Abo besteht. „Neu erzeugen“ macht einen neuen Link, der alte ist sofort tot; „Abo beenden“ widerruft ihn. Beides fragt vorher nach. Einen Link zu erzeugen braucht eine frische Bestätigung mit Passkey oder Code (wie beim Vergeben von Rollen); die Karte fragt danach, wenn der Kern sie verlangt. Nach dem Erzeugen steht der Fokus im Link-Feld und eine Statusmeldung sagt „Dein Abo-Link ist erzeugt.“; nach „Abo beenden“ steht er auf „Abo-Link erzeugen“. Unter dem Link steht, wo man ihn einträgt („Kalender abonnieren“ bzw. „Kalender per Link hinzufügen“ in der Kalender-App). Hinweis auf der Karte: „Mit diesem Link zeigt deine Kalender-App deine Vereinstermine. Wer den Link hat, sieht sie auch. Gib ihn nicht weiter.“

## API

Alle Aufrufe unter `/api/v1/calendar` außer dem Abruf des Abos brauchen eine Sitzung (`401 unauthenticated`), tragen `Cache-Control: no-store` und keine CORS-Header; Schreiben geht nur vom eigenen Ursprung.

### `GET /api/v1/calendar?from=YYYY-MM-DD&to=YYYY-MM-DD&source=<modul-id>&tz=<IANA>`

Die Termine der Tage `from` (einschließlich) bis `to` (ausschließlich) in der Zone `tz`, aufsteigend nach Beginn (ganztägige zuerst), höchstens 1 000 (`more: true`, wenn es mehr gibt). Fehlen `from`/`to`, gilt die Woche ab heute. Der Zeitraum ist höchstens 92 Tage. `tz` fehlt oder ist unbekannt: **Europe/Berlin** (Standard des Vereins). `source` beschränkt auf ein Modul.

```json
{
  "events": [
    {
      "id": "6f1c…", "source": "imkerei",
      "title": {"de": "Honig schleudern", "en": "Honey extraction"},
      "location": "Lehrbienenstand", "url": "https://imkerei-k7m2qx9a.verein.example/termine/12",
      "allDay": false, "start": "2026-11-01T09:00:00Z", "end": "2026-11-01T12:00:00Z"
    },
    {"id": "…", "source": "brett", "title": {"de": "Flohmarkt"}, "allDay": true, "startDate": "2026-11-07", "endDate": "2026-11-08"}
  ],
  "sources": [{"id": "brett", "name": {"de": "Aushang", "en": "Notice board"}}, {"id": "imkerei", "name": {"de": "Imkertermine", "en": "Beekeeping dates"}}],
  "more": false,
  "tz": "Europe/Berlin"
}
```

`sources` sind die Quellen, deren Termine das Konto sehen darf, für die Filter: zuerst `core` („Verein“/„Club“, nicht für Gäste), dann die Module mit dem Namen aus `provides.calendar` (sonst dem Modulnamen). Ein Vereinstermin trägt `"editable": true`, wenn das Konto `core.calendar.manage` hat, ein Termin für eine Person nur mit `core.accounts.read` dazu (sonst antworten `GET`, `PUT` und `DELETE` auf `…/events/{id}` ohnehin `404`); `core.accounts.read` fragt der Kern höchstens einmal je Anfrage und nur, wenn ein solcher Termin in der Liste steht. Die Zielgruppe selbst steht nie in der Liste. Ein Vereinstermin hat nie `url`. Fehler: `400 invalid` mit `fields` (`from`, `to`: `invalid`, `before_from`, `too_long`; `source`: `invalid`).

### Vereinstermine: `POST /api/v1/calendar/events`, `GET | PUT | DELETE /api/v1/calendar/events/{id}`

Braucht `core.calendar.manage` (sonst `403 forbidden` mit `rights`), geprüft vor dem Lesen des Inhalts; Schreiben nur vom eigenen Ursprung. Der Inhalt ist wie [`calendar-event.v1`](../sdk/calendar.md), aber `to` ist `{"account": "<konto-id>"}`, `{"role": "<rolle>"}` oder `{"all": true}`, und `url` muss fehlen oder leer sein (höchstens 16 KiB, keine unbekannten Felder).

```json
{"to": {"role": "vorstand"}, "title": {"de": "Vorstandssitzung"}, "location": "Vereinsheim",
 "start": "2026-11-05T19:00:00+01:00", "end": "2026-11-05T21:00:00+01:00"}
```

- `POST` legt einen Termin an: `201 {"id"}`. Der Kern erzeugt einen zufälligen Schlüssel (`key`), Quelle ist `core`.
- `GET …/{id}` liefert den Termin wie in der Liste, zusätzlich `"to"` und `"editable": true`.
- `PUT …/{id}` ersetzt ihn ganz, die ID bleibt: `200 {"id"}`.
- `DELETE …/{id}`: `204`.

Eine ID eines Modultermins, eine unbekannte oder kaputte ID: `404 not_found`, ohne Änderung. Die Zielgruppe `account` braucht zusätzlich `core.accounts.read` (sonst `403` mit `rights: ["core.accounts.read"]`), damit „Termine pflegen“ keine Kontenliste öffnet; das Konto muss aktiv und kein Gast sein. Ein bestehender Termin für eine Person ist ohne `core.accounts.read` für `GET`, `PUT` und `DELETE` nicht vorhanden (`404 not_found`), damit weder Konto-ID noch Inhalt sichtbar werden und er nicht für alle umgestellt werden kann. Die Zielgruppe `role` muss eine bestehende Rolle sein. Sonst `400 invalid` mit `fields.to = unknown`. Alle anderen Prüfungen und Codes sind die des Modul-Endpunkts (`title`, `text`, `location`, `start`/`end`/`startDate`/`endDate` mit `required`, `invalid`, `before_start`, `too_long`, `too_late`, `not_allowed`; `to`, `to.role`, `to.account`, `to.all`; `url = invalid`). Der Verein hält wie jedes Modul höchstens 5 000 Termine (`409 too_many`). Jede Änderung schreibt `calendar.event.create|update|delete` ins [Prüfprotokoll](datenschutz/pruefprotokoll.md) – mit Termin-ID und Art der Zielgruppe, ohne Titel, Text, Ort und Konto-ID – in derselben Transaktion. Keine Migration: `source`, `audience`, `account_id` und `role_id` reichen.

### `GET | POST | DELETE /api/v1/calendar/feed`

- `GET` → `{"active": true, "createdAt": "2026-10-25T08:00:00Z"}` bzw. `{"active": false}`. Nie der Link.
- `POST` erzeugt einen neuen Link (ein älterer ist sofort ungültig) und liefert ihn **einmalig**: `{"active": true, "createdAt": "…", "url": "https://verein.example/api/v1/calendar/ics/<token>"}`. Braucht eine frische Bestätigung (Anmeldung oder Bestätigung mit Passkey oder Code aus den letzten 10 Minuten, wie die Rollen-API), sonst `403 reauth_required` und nichts ändert sich. Grund: Der Link liest die Termine, solange er lebt, auch nach Abmelden oder Passwortwechsel; wer eine Sitzung kurz übernimmt, soll sich so keinen dauerhaften Zugang verschaffen. `GET` und `DELETE` brauchen keine Bestätigung.
- `DELETE` widerruft den Link, `204`.

### `GET /api/v1/calendar/ics/<token>`

Ohne Sitzung: Das Token ist der Schlüssel (32 Zufallsbytes, base64url). Antwort `text/calendar` (iCalendar 2.0, RFC 5545) mit den Terminen von 30 Tagen zurück bis 365 Tage voraus, höchstens 1 000. Je Termin `UID` = `<termin-id>@<host>`, `DTSTAMP` (letzte Änderung), `DTSTART`/`DTEND` in UTC bzw. als `VALUE=DATE`, `SUMMARY`, wenn vorhanden `DESCRIPTION`, `LOCATION`, `URL`. Texte auf Deutsch, mit `?lang=en` auf Englisch (fehlt eine Sprache, die andere). Zeilen mit CRLF, gefaltet bei 75 Oktetten, Texte maskiert.

Derselbe Schreiber (`ics.go`) liefert auch den einmaligen Download der Vereinstermine als `.ics` im [Export](export.md) – dort nur Termine für alle, ohne Zeitfenster und ohne Abo-Link.

Unbekanntes, widerrufenes oder kaputtes Token, gesperrtes oder gelöschtes Konto: dasselbe `404`. Höchstens 60 Abrufe je Minute und Client-Adresse und 6 je Minute und gültigem Token, sonst `429` mit `Retry-After`. Kalender-Apps rufen weit seltener ab. Die Begrenzung je Token zählt erst, wenn das Token bekannt ist: Jeder Rateversuch ist ein neues Token, eine eigene Begrenzung dafür bremst das Raten nicht (das tut die je Adresse), ließe aber zufällige Tokens den Speicher der Begrenzung füllen und alle Abos sperren.

## Export

Die Termine für alle lassen sich als Jahresplan herunterladen (XLSX, CSV, JSON, iCalendar), im Assistenten unter **Verwaltung → Export** oder mit `vos export calendar`; Rollen- und persönliche Termine bleiben dabei draußen. Siehe [Export](export.md).

## Schreibtisch

Die Quelle `core.calendar` füllt den Abschnitt **Heute**: Termine, die heute (in der Zeitzone des Browsers) stattfinden, höchstens 20. `at` ist der Beginn, ganztägige Termine haben keins. Der Link ist der des Termins, sonst `/kalender?datum=<heute>`. Siehe [Schreibtisch](schreibtisch.md#corecalendar).

## Daten und Datenschutz

Tabellen `calendar_events` und `calendar_feeds` (Migration `0021_calendar.sql`). Zweck, Fristen und Empfänger: [Verarbeitungsverzeichnis: Kalender](datenschutz/kalender.md). Die tägliche Bereinigung des Kerns löscht Termine 90 Tage nach ihrem Ende und Termine von Modulen ohne OIDC-Client; Vereinstermine (`core`) haben keinen OIDC-Client und bleiben bis zu ihrer Frist. Vereinstermine erscheinen ohne Sonderweg im Abo, auf dem Schreibtisch, in `my_events`, im Export (nur für alle) und in der Auskunft (nur für das Konto allein). Feed-Aktionen kommen nicht ins Prüfprotokoll (persönliche Einstellung, wie die Kacheln des Schreibtischs).

Technisch: Paket `core/internal/calendar`, Verdrahtung in `core/cmd/vos-core/calendar_wiring.go`.
