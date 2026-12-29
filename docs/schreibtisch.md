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

Eine Kachel ist ein Modul, das das Konto sehen darf, mit Name und Adresse aus `GET /api/v1/topbar`. Die Modulliste wird nicht dupliziert. Die Kachel-ID ist die Modul-ID. Liefert eine Quelle im Abschnitt `tiles` einen Eintrag mit derselben ID, zeichnet die Oberfläche die Kachel mit seinen Daten.

Module schicken diese Daten selbst, je Konto und mit Ablaufzeit (`POST /api/v1/module/tiles`, siehe [sdk/tiles.md](../sdk/tiles.md)); der Kern speichert sie, und die Quelle `core.tiles` liest sie nur aus der eigenen Datenbank. Der Schreibtisch ruft also kein Modul auf: Er hängt nicht an dessen Laufzeit, und das Modul erfährt nicht, wann jemand ihn öffnet. Es gibt drei Arten (`kind`), Module liefern kein HTML und keine Bilder:

| Art | Darstellung |
|-----|-------------|
| `count` | Modulname, darunter groß die Zahl (`text-display-small`) und ihre Beschriftung. Der zugängliche Name ist ein Satz wie „Imkerei: 3 Offene Kontrollen“, die Zahl steht also immer auch als Text da. |
| `list` | Der Modulname als Link, darunter die Überschrift und bis zu 5 Zeilen, jede mit eigenem Link oder als reiner Text. Es gibt keine Links in Links. |
| `event` | Modulname, „Nächster Termin“, der Name des Termins und ein `<time datetime>` mit „Heute, 18:30“, „Morgen, 18:30“, dem Wochentag innerhalb einer Woche oder sonst dem Datum, über `Intl` in der Zone des Browsers. Hat der Termin begonnen, liefert die Quelle nichts mehr. |

**Kachel „Für mich“ (`core.selfservice`):** Melden ausgelieferte Module Seiten für alle Mitglieder an (`provides.self_service`, [Pflicht-Endpunkte](../sdk/pflicht-endpunkte.md#selbstbedienung-optional)), zeigt der Schreibtisch eine Kachel „Für mich“/„For me“ in der Darstellung `list`: der Name ohne eigenen Link und ohne Überschrift, darunter je Seite eine Zeile mit Link, höchstens 5. Die Seiten kommen aus derselben Antwort `GET /api/v1/topbar` (`selfService`) wie die Modulkacheln; eine eigene Quelle im Kern gibt es nicht. Die Kachel sieht also nur ein Konto mit Mitglied, das kein Gast ist. Sie lässt sich wie eine Modulkachel ausblenden und verschieben, gespeichert unter der ID `core.selfservice`. Neu erscheint sie sichtbar am Ende. Ohne Seiten fehlt sie, eine gespeicherte ID wird dann ignoriert. Ist sie die einzige Kachel, erscheint der Leerzustand „Noch keine Module …“ nicht.

Ohne Daten, nach Ablauf oder wenn die Daten nicht zu ihrer Art passen, zeigt die Kachel wie bisher nur den Modulnamen. Einträge ohne `kind` (andere Quellen) ergänzen die Kachel wie bisher um `count` und `text`. Die Kachel führt zu `url` des Eintrags; schickt das Modul keinen Link, ist das die Adresse des Moduls.

„Kacheln anpassen“ öffnet einen Dialog: Jede Zeile hat einen Schalter „Anzeigen“ und die Schaltflächen „Nach oben“ und „Nach unten“ (WCAG 2.5.7, Ziehen ist nicht nötig). „Speichern“ legt die Liste im Kern ab, sie gilt also auf allen Geräten; „Abbrechen“ und Escape verwerfen die Änderungen. Nur Modul-Kacheln und „Für mich“ lassen sich ausblenden und verschieben, die Abschnitte des Kerns nicht, damit zum Beispiel ein mit „Später“ zurückgestellter Assistent nicht verloren geht. Neue Module ohne gespeicherte Stelle erscheinen sichtbar am Ende, in der Reihenfolge der Leiste. Gespeicherte IDs von entfernten Modulen werden ignoriert und fallen beim nächsten Speichern weg.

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
- **Kachel-Daten:** `kind` (`count`, `list`, `event`) und `rows` (`[{title, url?}]`) nur im Abschnitt `tiles`. `count` braucht `count`, `event` braucht `at`, `list` braucht 1–5 `rows`; `rows` gibt es nur bei `list`. Jede Zeile hat einen `title` nach den Regeln oben und optional eine `url` nach den Regeln oben.
- **Texte:** entweder `byLang` (`{"de": "…", "en": "…"}`) oder `key`, ein i18n-Schlüssel der Oberfläche unter `desk.text.<key>`. Schlüssel dürfen nur Quellen, deren Schlüssel mit `core.` beginnt; Module liefern ihre Texte selbst. Die Oberfläche zeigt Texte nur als Text, nie als HTML.
- **Höchstens 20 Einträge** je Quelle; weitere fallen weg.
- **Sortierung:** Heute nach `at` aufsteigend, Neu nach `at` absteigend (Einträge ohne `at` jeweils am Ende), Assistenten und Kacheln in der Reihenfolge der Registrierung.
- **Logs:** Ungültige Einträge verwirft der Kern und schreibt nur Quelle, Grund und Anzahl ins Log, nie den Inhalt. Auch Fehler einer Quelle erscheinen nur mit ihrem Schlüssel.

### `core.setup`

Die erste Quelle (Abschnitt Assistenten): Ein Eintrag erscheint, wenn der [Einrichtungsassistent](verein.md) `open` oder `later` ist **und** das Konto `core.club.write` hat. URL `/verwaltung/verein/einrichten`, `step` = `{done: wizard_step, total: 4}`, Text je nach Schritt `setup.text`, `setup.textDomain` (Schritt 3, Domain) oder `setup.textSecurity` (Schritt 4, Sicherheit). „Weiter“ öffnet den Assistenten dort, wo er stehen geblieben ist. „Jetzt nicht“ setzt ihn über `PUT /api/v1/club/wizard` auf `dismissed` und sagt, wo er wieder zu finden ist (Verwaltung → Verein).

### `core.notifications`

Die [Benachrichtigungen](benachrichtigungen.md) des Kontos (Abschnitt Neu): die 20 neuesten ungelesenen, `at` ist der Eingang, Titel und Text kommen als `byLang`. Der Link ist der der Benachrichtigung, ohne Link die Liste `/benachrichtigungen`. Gelesen wird eine Benachrichtigung erst in der Liste; der Schreibtisch markiert nichts. Seit es diese Quelle gibt, ist `new` immer in `active`.

### `core.erasure`

Nicht abgeschlossene [Löschungen](datenschutz/loeschung.md) (Abschnitt Neu), nur für Konten mit `core.accounts.manage`, höchstens zwei Einträge: `stuck`, sobald ein Teil einer Löschung seit mehr als einer Stunde offen ist und sein Modul (oder der Kern) mindestens einmal gescheitert ist, und `waiting`, sobald ein Teil seit mehr als einer Stunde auf ein entferntes Modul ohne Route wartet. Titel und Text kommen als `byLang` (Deutsch und Englisch) mit der Zahl der Löschungen (auch als `count`) und den betroffenen Modul-IDs, höchstens sechs und höchstens 72 Zeichen, der Teil im Kern heißt „Kern“. `stuck` rät, unter Module nachzusehen, ob die Module laufen, und einen bleibenden Fehler dem Anbieter des Moduls zu melden; `waiting` rät, das Modul wieder zu installieren. Keine Namen, keine Konto-IDs. Link `/verwaltung/module`, kein `at`. Ein Eintrag verschwindet, sobald die Teile erledigt sind.

### `core.inbox`

Die ungeöffneten Dokumente im [Postfach](postfach.md) des Mitglieds (Abschnitt Neu): höchstens 20, das Neueste zuerst, `at` ist die Zustellung, der Titel kommt als `byLang`, der Text ist der Schlüssel `inbox.unopened` („Neues Dokument im Postfach“). Der Link öffnet das Dokument im Postfach (`/postfach/<id>`). Geöffnet ist ein Dokument erst nach dem vollständigen Herunterladen; der Schreibtisch markiert nichts.

### `core.inbox-consent`

Die Erinnerung an die Einwilligung in die digitale Zustellung (Abschnitt Assistenten): ein Eintrag, wenn das Konto zu einem aktiven Mitglied ohne Einwilligung gehört und im Assistenten des Postfachs „Später“ gewählt hat. URL `/postfach`, Titel und Text `inboxConsent.title` und `inboxConsent.text`. „Jetzt nicht“ setzt ihn über `PUT /api/v1/inbox/consent` mit `{"prompt": "dismissed"}` ab und sagt, wo er wieder zu finden ist (Menü → „Digitale Zustellung“).

### `core.export`

Der gespeicherte Stand des [Export-Assistenten](export.md) (Abschnitt Assistenten): ein Eintrag, wenn das Konto im Assistenten „Später“ gewählt hat, der Stand jünger als 90 Tage ist **und** das Konto die Rechte der gespeicherten Datenart hat (Mitgliederliste `core.members.read`, Rollen `core.roles.read`, Rollenzuordnungen beide). URL `/verwaltung/export`, Titel und Text `export.title` und `export.text`, `step` = `{done: Schritt, total: 3}`. „Weiter“ öffnet Schritt und Auswahl wieder. „Jetzt nicht“ löscht den Stand über `DELETE /api/v1/club-export/wizard` und sagt, wo der Export zu finden ist (Verwaltung → Export). Nach einem Download ist der Stand ebenfalls gelöscht. Datenschutz: [Export](datenschutz/export.md).

### `core.import`

Der gespeicherte Stand des [Import-Assistenten](import.md) (Abschnitt Assistenten): ein Eintrag, wenn das Konto im Assistenten „Später“ gewählt hat, der Stand jünger als 90 Tage ist **und** das Konto `core.members.write` hat. URL `/verwaltung/import?liste=mitglieder`, Titel und Text `import.title` („Import fortsetzen“) und `import.text`, `step` = `{done: Schritt, total: 3}`. „Weiter“ öffnet den ersten Schritt mit Trennzeichen und Zuordnung; die Datei wird nicht gespeichert und muss noch einmal gewählt werden. „Jetzt nicht“ löscht den Stand über `DELETE /api/v1/club-import/wizard` und sagt, wo der Import zu finden ist (Verwaltung → Import). Nach einem Import ist der Stand ebenfalls gelöscht. Datenschutz: [Import](datenschutz/import.md).

Dazu je [Liste eines Moduls](import.md#import-in-module), die das Konto mit „Später“ verlassen hat, eine eigene Karte, solange es das Recht der Liste hat und der Stand jünger als 90 Tage ist: Titel und Text als `byLang` mit dem Namen der Liste, `id` = `list-` und ein kurzer Hash aus Modul und Liste, URL `/verwaltung/import?liste=…&modul=…`, `step` = `{done: Schritt, total: 4}`. „Jetzt nicht“ löscht nur den Stand dieser Liste (`DELETE /api/v1/club-import/lists/{module}/{kind}/wizard`). Die Quelle fragt den Supervisor nicht. Stände anderer Konten verwendet sie nicht.

### `core.modsetup`

Die [Einrichtungs-Assistenten der Module](../sdk/pflicht-endpunkte.md#einrichtungs-assistent-optional) (Abschnitt Assistenten): je installiertem Modul mit gültigem `provides.setup` eine Karte, solange das Modul den Stand `open` oder `later` meldet **und** das Konto `provides.setup.right` hat. Titel als `byLang` aus den Texten des Kerns („{Modul} einrichten“, Modulname aus dem installierten Manifest), kein Text, URL = Adresse des Moduls + `provides.setup.path`, `step` aus `steps` des Moduls. Die Quelle liest nur einen Cache im Kern (`core/internal/modsetup`) und wartet nie auf ein Modul; der Kern frischt ihn beim Start, nach Hinzufügen oder Update und nach 60 Sekunden im Hintergrund auf. Die Karte hat nur „Weiter“: „Später“ und „Jetzt nicht“ wählt man im Assistenten des Moduls, das den Stand speichert (`dismissed`: keine Karte mehr; in der Modulübersicht „Einstellungen vornehmen“). Ein Modul ohne gültige Antwort (Fehler, Zeitüberschreitung, gestört) bekommt keine Karte.

### `core.calendar`

Die Termine des [Kalenders](kalender.md) (Abschnitt Heute): was heute in der Zeitzone aus `?tz=` stattfindet und das Konto sehen darf, höchstens 20, nach Beginn. `at` ist der Beginn, ganztägige Termine haben kein `at` und stehen deshalb am Ende. Titel und Text kommen als `byLang`. Der Link ist der des Termins, ohne Link der Tag im Kalender (`/kalender?datum=YYYY-MM-DD`). Seit es diese Quelle gibt, ist `today` immer in `active`.

### `core.tiles`

Die [Kachel-Daten](#kacheln) der Module (Abschnitt Kacheln), aus der Tabelle `module_tiles`: je Modul mit gültigen, nicht abgelaufenen Daten ein Eintrag mit `id` = Modul-ID, `kind`, `title` als `byLang` und je nach Art `count`, `rows` oder `at`. Sie liefert nur Module, deren Client mit `core.tiles.write` und der gespeicherten Art noch registriert ist und die das Konto sehen darf (Rechte aus `provides.rights`, geprüft bei jedem Lesen). Die Reihenfolge ist die der Registrierung; es gelten die 20 Einträge je Quelle (mehr Module mit Daten je Konto sind nicht zu erwarten). Seit es diese Quelle gibt, ist `tiles` immer in `active`.

## Daten und Datenschutz

Tabelle `desk_tiles` (Migration `0019_desk_tiles.sql`): Konto-UUID, Kachel-ID (Modul-ID oder `core.selfservice`), Stelle und Ausblende-Kennzeichen, Primärschlüssel Konto + Kachel. Zweck ist allein die Anzeige der Startseite. Die Zeilen werden mit dem Konto gelöscht (`ON DELETE CASCADE`), eine weitere Frist gibt es nicht. Das Ändern ist eine persönliche Einstellung und kommt deshalb nicht ins Prüfprotokoll. Siehe [Verarbeitungsverzeichnis: Anmeldung](datenschutz/anmeldung.md).

Tabelle `module_tiles` (Migration `0022_tiles.sql`): die Kachel-Daten der Module, je Konto und Modul eine Zeile mit Art, Inhalt (JSON, höchstens 8 KiB), letztem Aufruf und Ablaufzeit, Primärschlüssel Konto + Modul, Index auf der Ablaufzeit. Das `sub`, mit dem das Modul das Konto adressiert, wird nicht gespeichert. Zweck ist die Anzeige auf dem eigenen Schreibtisch. Gelesen wird nur, was noch nicht abgelaufen ist; die tägliche Bereinigung (`purgeJobs`) löscht abgelaufene Zeilen, das Konto nimmt seine Zeilen sofort mit (`ON DELETE CASCADE`). Nicht im Prüfprotokoll, nicht in Logs; Auskunft über `GET /api/v1/desk` und vollständig in der [DSGVO-Auskunft](datenschutz/auskunft.md). Siehe [Verarbeitungsverzeichnis: Kachel-Daten](datenschutz/kacheln.md).

Andere Einträge der Quellen (Assistenten, Benachrichtigungen) speichert der Schreibtisch nicht; sie gehören den Quellen.
