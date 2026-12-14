# Imkerei W3: Erinnerungen als Aufgaben

## Ziel
Haken einer Durchsicht wie „Braucht Honigraum“ oder „Futter knapp“ werden heute nur gespeichert, und das Ende einer Wartezeit erscheint nur als Hinweis in der Übersicht. Daraus wird nichts, das man erledigt. Danach entstehen aus diesen Haken, aus dem Ende einer Wartezeit und nach einer abgeschlossenen Ernte **Aufgaben** je Volk. Halterin und Helfer sehen sie auf „Heute“ und in der Übersicht, haken sie ab oder verschieben sie, und wer es will, bekommt am Fälligkeitstag eine Kern-Benachrichtigung.

## Umfang
- **Migration 0021** (`modules/imkerei/internal/store/migrations/0021_tasks.sql`): Tabelle `tasks` (id, hive_id → hives ON DELETE CASCADE, apiary_id, kind, source, source_id, due_date als Kalendertag, status `OPEN|DONE|DISMISSED`, closed_at, notified_on, created_at). Es gibt **keinen Verfasser und kein „erledigt von“**. Ein Index stellt sicher, dass es je Volk und Art nur eine offene Aufgabe gibt. Dazu Tabelle `task_settings(sub PRIMARY KEY, notify BOOLEAN NOT NULL DEFAULT 0)`.
- **Arten** (`kind`): `ADD_SUPER` (aus `needs_super`, `honey_bound`, `overcrowded`), `TREAT` (aus `requires_treatment`), `FEED` (aus `low_stores`), `CHECK_QUEEN` (aus `queen_issues`), `WINTER_PREP` (aus `prepare_for_winter`), `WITHDRAWAL_END`, `REMOVE_SUPERS`, `PLAN_FEEDING`, `PLAN_TREATMENT`. **Quellen** (`source`): `inspection`, `treatment`, `harvest`, `manual`. Die Werte sind offen angelegt: W1 (Varroa) kann später `TREAT` mit der Quelle `varroa` über dieselbe Store-Funktion anlegen, `EnsureTask(ctx, tx, hive, kind, source, sourceID, due)`. Diese Funktion legt nichts an, wenn schon eine offene Aufgabe derselben Art besteht.
- **Store** `internal/store/tasks.go`:
  - Eine Durchsicht wird als `COMPLETED` gespeichert (Formular, Runde, Sammel-Durchsicht, Schnellkontrolle mit Haken): Für jeden gesetzten Haken entsteht eine Aufgabe, fällig am Tag der Durchsicht. Ein späteres Bearbeiten der Durchsicht schließt bestehende Aufgaben nicht.
  - Eine Behandlung mit Wartezeit wird angelegt: Es entsteht eine `WITHDRAWAL_END`-Aufgabe, fällig an `withdrawalEnd` (Kalendertage in `Store.Location()`). Wird die Behandlung geändert, geht das Datum der offenen Aufgabe mit; wird sie gelöscht, wird die offene Aufgabe gelöscht.
  - Abfrage nach Stand bzw. `all`, mit denselben Zugriffsregeln wie bei den geplanten Durchsichten.
- **API** (`internal/api/tasks.go`):
  - `GET /api/tasks?apiaryId=<id>|all&status=open` liefert die offenen Aufgaben, fällige und überfällige zuerst.
  - `PATCH /api/tasks/{id}` mit `{status}` (`DONE`, `DISMISSED`, zurück auf `OPEN`) oder `{dueDate}` (verschieben, höchstens 365 Tage in die Zukunft).
  - `POST /api/tasks` mit `{hiveId, kind, dueDate, source: "harvest", sourceId}` nur für `REMOVE_SUPERS`, `PLAN_FEEDING` und `PLAN_TREATMENT`.
  - `GET` und `PUT /api/tasks/settings` mit `{notify}` gelten für das eigene Konto.
- **Benachrichtigung** (`internal/tasknotify`, Muster wie `modules/chat/internal/notify`): Ein täglicher Lauf am Ticker in `cmd/imkerei/main.go` prüft je Halterin mit `notify=true` und je Stand, ob es heute fällige, noch nicht gemeldete Aufgaben gibt. Ist das so, sendet er **eine** Benachrichtigung `POST /api/v1/module/notifications` an die Halterin (`to.subject`):
  - `kind` ist `task.due`, `importance` ist `normal`.
  - Titel neutral: „Aufgaben in der Imkerei“. Der Text nennt die Anzahl und den Standnamen.
  - `url` führt auf „Heute“, `key` ist `tasks-<apiaryId>-<YYYY-MM-DD>`.
  - Danach wird `notified_on` gesetzt. Fehler werden ohne Personendaten geloggt, der nächste Lauf versucht es erneut.
- **Manifest:** `permissions` bekommt `core.notifications.send`, `provides.notifications` die Art `task.due` (de „Fällige Aufgaben“, en „Tasks due“). Version wird `2026.11.18` (endgültig beim Merge). Der imkerei-Eintrag in `packaging/module-images.json` wird entfernt. Hinweis in `modules/imkerei/README.md`: Nach dem Update muss die Administration `vos-core oidc-client set` erneut aufrufen.
- **Oberfläche** (`web/imkerei`):
  - Komponente `TaskList`: je Aufgabe Volk, Art, Fälligkeit, Knopf „Erledigt“ und Menü mit „Verschieben…“ (Datum; Kurzwahl morgen, in 1 Woche) und „Nicht nötig“. Steht in `helper-home.tsx` je Standkarte unter „Fällig“ und in `overview.tsx` als Abschnitt „Aufgaben“.
  - Nach „Ernte abschließen“ fragt ein Assistent nach den Folgeschritten (siehe Bedienung).
  - Ein Schalter in den Einstellungen des Moduls: „Fällige Aufgaben als Benachrichtigung“.
- **Doku:** `docs/datenschutz/imkerei.md` (neue Datenart), `docs/hilfe/de|en` (Abschnitt Aufgaben), Verarbeitungsverzeichnis: Kern als Empfänger von `task.due`.

## Nicht im Umfang
Aufgaben ohne Netz anlegen, abhaken oder verschieben (offline zeigt „Heute“ den Hinweis „Aufgaben nur mit Netz“). Zargen automatisch umbauen. Freie Aufgaben ohne Quelle. Wiederkehrende Aufgaben. Benachrichtigungen an Helfer. Kalender-Einträge. Die Varroa-Quelle selbst (W1).

## Akzeptanzkriterien
1. Eine abgeschlossene Durchsicht mit den Haken `needs_super` und `low_stores` legt genau eine `ADD_SUPER`- und eine `FEED`-Aufgabe an, fällig am Tag der Durchsicht. Eine zweite Durchsicht mit denselben Haken legt keine weitere offene Aufgabe an. Eine geplante (`SCHEDULED`) Durchsicht legt nichts an. Das ist ein Store-Test, tabellengetrieben über alle sieben Haken.
2. Eine Behandlung mit 30 Tagen Wartezeit legt eine `WITHDRAWAL_END`-Aufgabe am richtigen Kalendertag an, auch über die Zeitumstellung. Ändern des Datums verschiebt sie, Löschen entfernt sie. Behandlungen ohne Wartezeit legen nichts an.
3. `GET /api/tasks?apiaryId=all` liefert der Halterin und einem Helfer (EDITOR) die Aufgaben ihrer Stände. Fremde Stände liefern `404`. Ein VIEWER kann lesen, aber `PATCH` gibt `403`. Das gilt ebenso für einen Gast mit `imkerei.helfen` am freigegebenen Stand.
4. `PATCH` mit `DONE`, `DISMISSED`, `OPEN` und mit `dueDate` wirkt wie erwartet. Ungültige Daten, Daten mehr als 365 Tage voraus oder unbekannte Status geben `400`. `POST` mit einer Art außerhalb der drei Ernte-Folgeschritte gibt `400`.
5. Nach dem Abschluss einer Ernte bietet der Assistent die Folgeschritte für die Völker der Ernte an. „Übernehmen“ legt die gewählten Aufgaben an. „Später“ und „Jetzt nicht“ legen nichts an. Ein vitest-Test deckt das ab.
6. „Heute“ und die Übersicht zeigen offene Aufgaben mit „Überfällig“-Kennzeichen. Abhaken und Verschieben aktualisieren die Liste ohne Neuladen. vitest-Tests decken das ab.
7. Mit `notify=true` sendet der tägliche Lauf je Stand und Tag genau eine Benachrichtigung an den Fake-Kern, mit den Feldern wie oben. Ein zweiter Lauf am selben Tag sendet nichts. Mit `notify=false` (Standard) sendet er nie etwas. Titel, Text und `key` enthalten weder `sub` noch Personennamen.
8. `/vos/export` enthält die Aufgaben und Einstellungen des Kontos. `/vos/erase` löscht sie. `/vos/records` beschreibt die neue Datenart. Geschlossene Aufgaben sind 90 Tage nach `closed_at` gelöscht (Test mit fester Uhr).
9. `./scripts/check` ist grün, i18n de und en sind vollständig (i18ncheck). `./scripts/browsercheck` für `imkerei` (Heute, Übersicht, Ernte-Assistent; 360 px und Desktop, hell und dunkel, axe) gibt Exit 0.

## Sicherheit & Datenschutz
- **Rechte:** Lesen wie bei den geplanten Durchsichten. Schreiben nur für OWNER und EDITOR, also `imkerei.staende.schreiben` bzw. `imkerei.helfen` am freigegebenen Stand. Kein neues Recht.
- **Personenbezug:** Aufgaben hängen am Stand der Halterin und sind damit deren Daten, wie Durchsichten. Sie enthalten keinen Verfasser und keinen Freitext. Zweck: Erinnerung an Arbeiten am Volk.
- **Fristen:** Offene Aufgaben bestehen, solange das Volk besteht (CASCADE). Geschlossene werden 90 Tage nach dem Schließen gelöscht (Job im bestehenden Lösch-Ticker).
- **Benachrichtigungen:** nur nach ausdrücklichem Einschalten im Modul (Standard aus). Die Benachrichtigung erscheint in der Glocke, der Kern bewahrt sie 90 Tage auf. Push gibt es nur auf Geräten, die im Kern-Dialog eingewilligt haben, und Push zeigt nur den neutralen Titel. Die Art lässt sich in den Kern-Einstellungen abschalten.
- **Modulgrenzen:** Das Modul spricht mit dem Kern nur über `notification.v1`. Das Client-Secret bleibt auf dem Server. Logs enthalten keine `sub`, keine Namen und keine Standnamen.

## Bedienung
- **Ernte-Assistent** (Dialog nach „Abschließen“), Titel „Wie geht es weiter?“. Drei Kästchen, alle vorausgewählt, je mit Datum: „Honigräume abnehmen“ (heute), „Auffütterung planen“ (heute + 3 Tage), „Sommerbehandlung planen“ (heute + 7 Tage). Knöpfe „Übernehmen“, „Später“ (Dialog zu, beim nächsten Öffnen dieser Ernte erneut angeboten, `sessionStorage`) und „Jetzt nicht“ (für diese Ernte nicht mehr).
- **Aufgabenzeile:** Die Art steht als Text, nicht nur als Symbol. Knöpfe haben `aria-label` mit dem Volksnamen. Nach dem Abhaken kommt eine Meldung mit „Rückgängig“.
- **Einstellung:** Schalter mit dem Satz „Push auf dem Handy schaltest du in VereinOS unter Benachrichtigungen ein.“ und Link auf `/einstellungen/benachrichtigungen`.
- Alle Texte über i18n (de und en), Farben nur über Material-3-Tokens.

## Vorbild
Stockkarte: Die Haken `reminder_*` der Durchsicht übernehmen wir unverändert als Quelle. Home Assistant To-do (`todo`-Entität): Status offen/erledigt, Fälligkeitsdatum, Verschieben durch Ändern des Datums. Wir übernehmen das schlanke Modell ohne Unteraufgaben.

## Später
- Aufgaben ohne Netz (Warteschlange und Kopie im Browser wie bei den geplanten Durchsichten).
- Benachrichtigungen auch an Helfer (Einwilligung je Helfer).
- „Honigräume abnehmen“ erledigt baut die Zargen im Box-Konfigurator um.
- Quelle `varroa` aus W1.
- Offene Aufgaben schließen, wenn eine spätere Durchsicht den Haken nicht mehr setzt.
- Freie Aufgaben.
- Zeitzone vom Kern (Backlog „Später aus imkerei-zeitzone-6290“).
- Kalender-Export der Aufgaben.
