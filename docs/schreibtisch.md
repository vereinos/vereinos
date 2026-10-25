# Schreibtisch

Der **Schreibtisch** ist die Startseite der Oberfläche (`/`), im Bereich für alle Mitglieder; die Verwaltung hat unter `/verwaltung` eine eigene Startseite (siehe [Rollen](rollen.md#in-der-oberfläche)). Er zeigt auf einen Blick, was für das angemeldete Konto ansteht. Die Inhalte kommen aus **Quellen**, die sich im Kern registrieren. Der Schreibtisch selbst kennt weder Termine noch Nachrichten; spätere Funktionen (Benachrichtigungen, Postfach, Kalender, Kachel-Daten) müssen sich nur noch als Quelle anmelden.

Das Bedienmuster stammt von Home Assistant (Dashboard mit Karten, je Benutzer ausblenden und ordnen). Technisch arbeitet die Registry wie die Zähler der [oberen Leiste](../sdk/topbar.md) (`core/internal/topbar`).

## Abschnitte

Mobil steht alles in einer Spalte, ab der Fenstergröße `medium` (600 px) in zwei. Die Reihenfolge:

| Abschnitt | Inhalt | Leerzustand |
|-----------|--------|-------------|
| Hinweise | Handlungsbedarf der Administration (`GET /api/v1/accounts/notices`), wie bisher | nicht da |
| Zweiter Faktor | Erinnerung „Später“ aus dem Hinweis zum zweiten Faktor, wie bisher | nicht da |
| Offene Assistenten (`wizards`) | je Assistent eine Karte mit „Weiter“; der Einrichtungsassistent des Vereins hat zusätzlich „Jetzt nicht“ | nicht da |
| Heute (`today`) | Termine und Aufgaben von heute, nach Uhrzeit aufsteigend | ohne Quelle „Diese Ansicht kommt bald …“, mit Quelle „Heute steht nichts an.“ |
| Neu (`new`) | Benachrichtigungen und Postfach, das Neueste zuerst | ohne Quelle „kommt bald“, mit Quelle „Gerade steht nichts an.“ |
| Kacheln (`tiles`) | je Modul, das das Konto sehen darf, eine Kachel | „Noch keine Module …“ mit Link zur Hilfe |
| Zustand des Kerns | Version aus `/vos/health`, klein am Ende | – |

Fällt eine Quelle aus, steht im Abschnitt ein ruhiger Hinweis („Ein Teil der Inhalte fehlt gerade.“); die übrigen Inhalte erscheinen normal. Der Schreibtisch ist kein Assistent und hat deshalb selbst kein „Später“ oder „Jetzt nicht“. Abschnitte lassen sich (noch) nicht ausblenden.

### Kacheln

Solange Module keine eigenen Kachel-Daten liefern, ist eine Kachel ein Modul, das das Konto sehen darf, mit Name und Adresse aus `GET /api/v1/topbar`. Die Modulliste wird nicht dupliziert. Die Kachel-ID ist die Modul-ID. Liefert eine Quelle im Abschnitt `tiles` einen Eintrag mit derselben ID, ergänzt die Oberfläche die Kachel um `count` und `text`.

„Kacheln anpassen“ öffnet einen Dialog: Jede Zeile hat einen Schalter „Anzeigen“ und die Schaltflächen „Nach oben“ und „Nach unten“ (WCAG 2.5.7, Ziehen ist nicht nötig). „Speichern“ legt die Liste im Kern ab, sie gilt also auf allen Geräten; „Abbrechen“ und Escape verwerfen die Änderungen. Nur Modul-Kacheln lassen sich ausblenden und verschieben, die Abschnitte des Kerns nicht, damit zum Beispiel ein mit „Später“ zurückgestellter Assistent nicht verloren geht. Neue Module ohne gespeicherte Stelle erscheinen sichtbar am Ende, in der Reihenfolge der Leiste. Gespeicherte IDs von entfernten Modulen werden ignoriert und fallen beim nächsten Speichern weg.

## API

Beide Aufrufe brauchen eine Sitzung (sonst `401 unauthenticated`), tragen `Cache-Control: no-store` und beantworten keine CORS-Anfragen. Schreiben geht wie überall im Kern nur vom eigenen Ursprung.

### `GET /api/v1/desk?tz=<IANA-Zone>`

`tz` ist die Zeitzone des Browsers (`Intl.DateTimeFormat().resolvedOptions().timeZone`), damit „heute“ der Tag des Kontos ist. Fehlt sie oder ist sie unbekannt, gilt UTC. Zeiten in der Antwort stehen in dieser Zone.

```json
{
  "sections": {
    "today": [],
    "new": [],
    "tiles": [],
    "wizards": [
      {
        "source": "core.setup", "id": "setup",
        "title": {"key": "setup.title"}, "text": {"key": "setup.textDomain"},
        "url": "/verwaltung/verein/einrichten", "step": {"done": 2, "total": 4}
      }
    ]
  },
  "active": ["wizards"],
  "unavailable": [],
  "unavailableSections": [],
  "tiles": [{"id": "imkerei", "hidden": false}]
}
```

- `active`: die Abschnitte, für die mindestens eine Quelle registriert ist. Davon hängt der Leerzustand ab.
- `unavailable`: die Schlüssel der Quellen, die diesmal ausgefallen sind; `unavailableSections` die zugehörigen Abschnitte, damit die Oberfläche den Hinweis in den richtigen Abschnitt setzt.
- `tiles`: die gespeicherten Kachel-Einstellungen des Kontos in ihrer Reihenfolge.
- Jeder Eintrag trägt `source`, den Schlüssel seiner Quelle.

### `PUT /api/v1/desk/tiles`

Body `{"tiles": [{"id": "imkerei", "hidden": true}, …]}`. Ersetzt die ganze Liste des eigenen Kontos in einer Transaktion; die Stelle ergibt sich aus der Reihenfolge. Antwort `200` mit der gespeicherten Liste.

Fehler: `400 {"error": "invalid", "fields": {…}}` mit `tiles`: `required` (Liste fehlt), `too_many` (mehr als 200 Einträge) oder `too_large` (Body über 16 KiB), `tiles.<n>.id`: `required`, `invalid` (nicht `^[a-z0-9][a-z0-9.-]{0,63}$`) oder `duplicate`. Unbekannte Felder oder kein JSON: `400 invalid_body`; anderer `Content-Type` als JSON: `415`. Bei jedem Fehler bleibt der alte Stand unverändert.

## Quellen

Eine Quelle ist vorerst Go-Code im Kern (`core/internal/desk`). Eine Kern-API, über die Module Quellen anmelden, folgt später.

```go
type Source interface {
	Key() string // "core.<name>" or a module ID, unique
	Section() Section
	Items(ctx context.Context, req Request) ([]Item, error)
}
```

Registriert wird beim Start (`(*desk.Handler).Register`); die Verdrahtung der Kern-Quellen liegt in `core/cmd/vos-core/desk_wiring.go`, damit `desk` weder `club` noch `roles` importiert. Ein doppelter Schlüssel, ein unbekannter Abschnitt, ein ungültiger Schlüssel oder `nil` ist ein Programmierfehler: `Register` löst eine Panik aus.

### Regeln für Quellen

- **Rechte selbst prüfen:** `Items` liefert nur, was das Konto sehen darf. Der Schreibtisch gibt Einträge nur weiter und speichert keine.
- **Zeitlimit:** Alle Quellen laufen parallel, jede höchstens 500 ms (`SourceTimeout`). `Items` muss `ctx` beachten. Ist eine Quelle zu spät, liefert sie einen Fehler oder gerät sie in Panik, steht ihr Schlüssel in `unavailable`; die anderen liefern normal.
- **Einträge:** `id` eindeutig je Quelle (`^[a-z0-9][a-z0-9.-]{0,63}$`), `title` höchstens 120 und `text` höchstens 300 Zeichen je Sprache, ohne Steuerzeichen. `url` ist ein Kern-Pfad (`/…`, nicht `//`, ohne Backslash) oder eine absolute `http(s)`-URL ohne Benutzerangabe; `javascript:` und protokoll-relative Links werden verworfen. `count` und `step` nicht negativ, `step` nur bei Assistenten und höchstens `total`.
- **Texte:** entweder `byLang` (`{"de": "…", "en": "…"}`) oder `key`, ein i18n-Schlüssel der Oberfläche unter `desk.text.<key>`. Schlüssel dürfen nur Quellen, deren Schlüssel mit `core.` beginnt; Module liefern ihre Texte selbst. Die Oberfläche zeigt Texte nur als Text, nie als HTML.
- **Höchstens 20 Einträge** je Quelle; weitere fallen weg.
- **Sortierung:** Heute nach `at` aufsteigend, Neu nach `at` absteigend (Einträge ohne `at` jeweils am Ende), Assistenten und Kacheln in der Reihenfolge der Registrierung.
- **Logs:** Ungültige Einträge verwirft der Kern und schreibt nur Quelle, Grund und Anzahl ins Log, nie den Inhalt. Auch Fehler einer Quelle erscheinen nur mit ihrem Schlüssel.

### `core.setup`

Die erste Quelle (Abschnitt Assistenten): Ein Eintrag erscheint, wenn der [Einrichtungsassistent](verein.md) `open` oder `later` ist **und** das Konto `core.club.write` hat. URL `/verwaltung/verein/einrichten`, `step` = `{done: wizard_step, total: 4}`, Text je nach Schritt `setup.text`, `setup.textDomain` (Schritt 3, Domain) oder `setup.textSecurity` (Schritt 4, Sicherheit). „Weiter“ öffnet den Assistenten dort, wo er stehen geblieben ist. „Jetzt nicht“ setzt ihn über `PUT /api/v1/club/wizard` auf `dismissed` und sagt, wo er wieder zu finden ist (Verwaltung → Verein).

### `core.notifications`

Die [Benachrichtigungen](benachrichtigungen.md) des Kontos (Abschnitt Neu): die 20 neuesten ungelesenen, `at` ist der Eingang, Titel und Text kommen als `byLang`. Der Link ist der der Benachrichtigung, ohne Link die Liste `/benachrichtigungen`. Gelesen wird eine Benachrichtigung erst in der Liste; der Schreibtisch markiert nichts. Seit es diese Quelle gibt, ist `new` immer in `active`.

### `core.calendar`

Die Termine des [Kalenders](kalender.md) (Abschnitt Heute): was heute in der Zeitzone aus `?tz=` stattfindet und das Konto sehen darf, höchstens 20, nach Beginn. `at` ist der Beginn, ganztägige Termine haben kein `at` und stehen deshalb am Ende. Titel und Text kommen als `byLang`. Der Link ist der des Termins, ohne Link der Tag im Kalender (`/kalender?datum=YYYY-MM-DD`). Seit es diese Quelle gibt, ist `today` immer in `active`.

## Daten und Datenschutz

Tabelle `desk_tiles` (Migration `0019_desk_tiles.sql`): Konto-UUID, Kachel-ID (Modul-ID), Stelle und Ausblende-Kennzeichen, Primärschlüssel Konto + Kachel. Zweck ist allein die Anzeige der Startseite. Die Zeilen werden mit dem Konto gelöscht (`ON DELETE CASCADE`), eine weitere Frist gibt es nicht. Das Ändern ist eine persönliche Einstellung und kommt deshalb nicht ins Prüfprotokoll. Einträge der Quellen speichert der Kern nicht. Siehe [Verarbeitungsverzeichnis: Anmeldung](datenschutz/anmeldung.md).
