# Chat Teil 3b-i: Benachrichtigungen ohne Text und Stummschalten je Gespräch

## Ziel
Wer gerade nicht im Chat ist, merkt heute nichts von neuen Nachrichten und schaut deshalb weiter in die WhatsApp-Gruppe. Danach kommt eine Benachrichtigung über den Kern (Glocke und, falls eingeschaltet, Web-Push). Sie enthält keinen Nachrichtentext und kommt höchstens einmal je Gespräch und 10 Minuten. Laute Gespräche lassen sich einzeln stummschalten. Der Kern bleibt unverändert. Die Ungelesen-Summe in der oberen Leiste braucht einen neuen Kern-Vertrag und kommt deshalb als eigener Job (Teil 3b-ii, siehe „Später“).

## Umfang
Nur `modules/chat/`, `web/chat/` und die Doku. Nichts unter `core/`, `sdk/` oder `web/topbar`, nichts in `modules/imkerei/`.

- **Manifest** `modules/chat/module.json`: Version `2026.10.3`, Berechtigung `core.notifications.send` dazu, `provides.notifications: [{"kind":"message","name":{"de":"Neue Nachrichten","en":"New messages"}}]`. Damit kann jedes Konto in den Kern-Einstellungen den ganzen Chat abschalten.
- **Migration** `store/migrations/0003_notify.sql`: `members.muted INTEGER NOT NULL DEFAULT 0 CHECK (muted IN (0,1))` und `members.notified_at TEXT` (RFC 3339 UTC, NULL = noch nie benachrichtigt).
- **Wer benachrichtigt wird:** Nach dem Commit von `POST /conversations/{id}/messages` und nur dann (also nicht beim Bearbeiten, Löschen, Beitreten oder bei Erase) bekommen alle Mitglieder außer der Autorin eine Benachrichtigung, wenn
  (a) sie das Gespräch nicht stummgeschaltet haben,
  (b) sie nicht anwesend sind und
  (c) `notified_at` fehlt oder mindestens 10 Minuten zurückliegt.
  Prüfen und Setzen von `notified_at` laufen in **einer** Schreibtransaktion (`UPDATE … RETURNING subject`). So lösen zwei gleichzeitige Nachrichten keine doppelte Benachrichtigung aus.
- **Anwesend** heißt: Der Event-Hub (`internal/events`) hat für die Kennung einen offenen Stream, oder der letzte endete vor höchstens 30 Sekunden. Das deckt den Wechsel des Streams nach 25 Sekunden ab. Der Hub merkt sich das nur im Arbeitsspeicher (Kennung → Zeit). Diese Einträge räumt er nach 30 Sekunden auf, mit `Disconnect` sofort.
- **Oberfläche schließt den Stream im Hintergrund:** Ist der Tab 60 Sekunden lang verborgen, schließt `web/chat/src/lib/chat.ts` die `EventSource`. Wird der Tab wieder sichtbar, öffnet sie einen neuen Stream und lädt Liste und offenen Verlauf neu wie bei `reset`. So unterdrückt ein vergessener Hintergrund-Tab die Benachrichtigungen nicht.
- **Inhalt** (`notification.v1`, Senden an `<VOS_CORE_URL>/api/v1/module/notifications` mit Basic-Auth wie beim Mitgliederverzeichnis):
  - `to.subject`, `kind: "message"`, `importance: "normal"`, **kein `text`**.
  - `title` in Gruppen: de „Neue Nachricht in {Gruppenname}“, en „New message in {name}“.
  - `title` bei Gesprächen zu zweit: de „Neue Direktnachricht“, en „New direct message“, **ohne Namen** (siehe Sicherheit).
  - `url`: `<VOS_MODULE_URL>/c/<id>`.
  - `key`: `n-` plus 128 Bit Zufall als Hex, für jede Benachrichtigung neu und nur bei Wiederholungen derselben erneut verwendet. Der Kern legt Doppelte je Absender und Schlüssel zusammen; der Schlüssel enthält also weder Kennung noch Gesprächs-ID.
- **Neues Paket** `modules/chat/internal/notify` (Absender):
  - Warteschlange mit höchstens 1000 Einträgen; ist sie voll, verwirft es neue Einträge und schreibt die Anzahl ins Log.
  - 4 Arbeiter, denn der Rückweg zum Kern erlaubt 16 Verbindungen und 20 Anfragen je Sekunde.
  - 5 Sekunden Zeitlimit je Aufruf.
  - Bei Netzfehlern, `5xx` und `429` bis zu 3 Wiederholungen mit Pause (1 s, 4 s, 16 s; bei `429` gilt `Retry-After`).
  - Andere `4xx` werden nicht wiederholt. Bei `401` und `403` pausiert das Senden eine Stunde, und das Log meldet das einmal (etwa wenn die Berechtigung noch nicht erteilt ist).
  - Ohne eingerichtete Anmeldung ist der Absender aus. Beim Herunterfahren werden offene Einträge verworfen.
- **API**:
  - `PUT /api/v1/conversations/{id}/mute {"muted": bool}` antwortet `200 {"conversation_id","muted"}`. Es gelten die Regeln für schreibende Aufrufe (Origin, 16 KiB, Rate-Limit); wer nicht Mitglied ist, bekommt `404`.
  - `GET /conversations` liefert je Gespräch zusätzlich `muted`.
  - Neues Ereignis `muted` mit denselben Daten an die eigenen Streams (andere Tabs).
- **Oberfläche** `web/chat`:
  - Im Menü des Verlaufs „Stummschalten“ bzw. „Stummschaltung aufheben“.
  - In der Liste bekommt ein stummgeschaltetes Gespräch ein Glocke-aus-Symbol mit zugänglichem Namen, und sein Ungelesen-Abzeichen wird gedämpft dargestellt (Token, keine feste Farbe).
  - Eine Liveregion bestätigt das Umschalten.
- **Export und Records:**
  - `/vos/export` nennt je Mitgliedschaft `muted` und `notified_at`.
  - `/vos/records` nennt den Kern als Empfänger (Benachrichtigung mit Gruppenname bzw. „Direktnachricht“ und Link, nie Inhalte).
- **Doku:** `modules/chat/README.md` (Abschnitt „Benachrichtigungen“ und Hinweis „Nach dem Update auf 2026.10.3: Entfernen und neu installieren, dabei Benachrichtigungen bestätigen“), `docs/datenschutz/chat.md`, Stand in `docs/konzept-chat.md`.
- **Tests:** `internal/fakecore` bekommt `POST /api/v1/module/notifications`; es zeichnet die Aufrufe auf und kann Statuscodes vorgeben.

## Nicht im Umfang
- Ungelesen-Summe in der oberen Leiste (Teil 3b-ii).
- Jede Änderung am Kern, an `sdk/` und an `web/topbar`.
- Eigener Service Worker oder Push direkt aus dem Chat.
- Benachrichtigungen bei Erwähnungen mit @, Stummschalten auf Zeit („für 8 Stunden“) und E-Mail-Hinweise.

## Akzeptanzkriterien
1. Eine Nachricht von A in einer Gruppe mit B und C (beide ohne Stream) führt im Fake-Kern zu genau 2 Aufrufen: `kind=message`, Titel de/en wie oben, ohne `text`, `url` auf `/c/<id>`, zwei verschiedene `key` ohne Kennung und ohne Gesprächs-ID. A bekommt nichts (Go-Test mit festgelegter Uhr).
2. Eine zweite Nachricht 9:59 Minuten später erzeugt keinen Aufruf, eine dritte 10:00 Minuten nach der ersten wieder einen (Test).
3. Ein Gespräch zu zweit erzeugt den Titel „Neue Direktnachricht“ bzw. „New direct message“. Weder Anzeigename noch Kennung der Autorin stehen im Body (Test).
4. Hat B einen offenen Stream oder hat der letzte vor höchstens 30 Sekunden geendet, bekommt B nichts. Bei 31 Sekunden bekommt B etwas (Test mit Hub und Uhr).
5. Hat B das Gespräch stummgeschaltet, bekommt B nichts, und `notified_at` bleibt unverändert. Nach dem Aufheben der Stummschaltung kommt wieder etwas (Test).
6. 20 gleichzeitige Nachrichten in dasselbe Gespräch erzeugen je Empfänger genau einen Aufruf (Test mit `-race`).
7. Bearbeiten, Löschen, Beitreten, Erase und die Löschfrist erzeugen keine Aufrufe (Test).
8. Antwortet der Fake-Kern `503` und danach `202`, wird mit **demselben** `key` wiederholt. Bei `400` gibt es keine Wiederholung. Bei `403` gibt es eine Stunde lang keine weiteren Aufrufe und genau einen Log-Eintrag (Test).
9. Ist die Warteschlange voll, blockiert `POST …/messages` nicht und antwortet weiter `201` (Test).
10. `PUT /conversations/{id}/mute`: Ein Nicht-Mitglied bekommt `404`, eine fremde `Origin` `403`, ein Body ohne bool `400`. Der Aufruf setzt `muted` in `GET /conversations` und sendet das Ereignis `muted` nur an die eigenen Streams (Test).
11. Logs des Absenders enthalten keine Kennung, keinen Titel, keinen Gruppennamen, keinen `key` und keine URL. Ein Test prüft den Log-Puffer auf diese Werte.
12. Export: Die Mitgliedschaft enthält `muted` und `notified_at`. Nach Erase ist beides weg, wie die übrige Mitgliedschaft (vorhandener byteweiser Test bleibt grün).
13. Oberfläche (vitest):
    - Das Menü schaltet stumm und zurück.
    - Das Symbol in der Liste hat einen zugänglichen Namen.
    - Nach 60 Sekunden verborgenem Tab ist die `EventSource` geschlossen. Beim Sichtbarwerden entsteht eine neue, und die Liste lädt neu.
    - Alle neuen Texte stehen in `de.json` und `en.json`.
14. `vos module validate modules/chat/module.json` und `./scripts/check` sind grün.
15. Von Hand: Chat lokal am Kern mit zwei Konten (README „Lokal ausprobieren“). Eine Nachricht von A an B erscheint in der Glocke von B als „Neue Direktnachricht“; ein Klick öffnet das Gespräch.

## Sicherheit & Datenschutz
- **Was der Kern erfährt:**
  - Gruppenname, Gesprächs-Link und Zeitpunkt, für 90 Tage, wie in `sdk/notifications.md` dokumentiert.
  - Bei Gesprächen zu zweit keinen Namen. Wer mit wem schreibt, wäre sonst als Titel im Kern gespeichert und ginge über die Push-Dienste von Google, Apple oder Mozilla, unter Umständen außerhalb der EU.
  - Nie Nachrichtentexte oder Dateinamen.
- **Laufzeit verrät nichts:** Die Benachrichtigungen werden nach dem Commit asynchron gesendet. Die Antwortzeit von `POST …/messages` hängt also weder von Anwesenheit noch von Stummschaltung anderer ab. Der Kern antwortet immer `202`; das Modul erfährt keine Zustellung.
- **Datenarten:**
  - `muted` und `notified_at` sind personenbezogen und werden mit der Mitgliedschaft gelöscht (Verlassen, Erase, Löschfrist leerer Gespräche).
  - Die Anwesenheit liegt nur im Arbeitsspeicher, höchstens 30 Sekunden lang.
- **Geheimnis:** Das Client-Secret bleibt serverseitig. Die Oberfläche ruft den Kern dafür nie auf.
- **Rechte:** Nur Mitglieder eines Gesprächs schalten es für sich selbst stumm. Empfänger sind nur aktuelle Mitglieder. Für Konten ohne Sicht auf das Modul verwirft der Kern die Benachrichtigung selbst.

## Bedienung
Es gibt keinen Assistenten: Stummschalten ist ein einzelner Menüpunkt. Die Texte kommen über i18n (de und en):
- Menüpunkte „Stummschalten“ und „Stummschaltung aufheben“.
- Liveregion „Keine Hinweise mehr zu diesem Gespräch“ bzw. „Hinweise zu diesem Gespräch sind wieder an“.
- Name des Symbols „Stummgeschaltet“.

Push auf dem Gerät schaltet die Person weiter im Kern ein (`/benachrichtigungen`, dort mit „Später“ und „Jetzt nicht“).

## Vorbild
- Zulip und Slack: keine Benachrichtigung, solange man aktiv ist, und eine Bündelung je Gespräch.
- Matrix/Element: Raum stummschalten (Ungelesenes bleibt sichtbar, aber gedämpft).
- Benachrichtigungen im Kern nach Nextcloud: Arten und Stummschalten je App, hier die Art `message`.

## Später
- **Teil 3b-ii: Ungelesen-Summe in der Leiste.** Der Kern-Vertrag folgt dem Muster der Kacheln: Das Modul meldet, der Kern speichert, und die Leiste liest lokal. Kein Aufruf vom Kern ans Modul, also auch keine Information an das Modul, wann jemand eine Seite öffnet, und kein Polling.
  - **Endpunkt:** `POST /api/v1/module/counters` mit Basic-Auth, Berechtigung `core.counters.write` und `provides.counters: ["chat"]`. Nur der Schlüssel `chat` ist erlaubt, und nur ein Modul je Schlüssel; das prüft `oidc-client set`.
  - **Body:** `{"counter":"chat","counts":[{"subject":"…","unread":0..1000000}]}` mit bis zu 500 Einträgen je Aufruf.
  - **Antwort und Zuordnung:** immer `202 {}` mit 50-ms-Untergrenze (`pace`). Der Kern ordnet über das paarweise `sub` zu. Fremde oder unbekannte Kennungen verwirft er stumm, ebenso Konten ohne Sicht auf das Modul; die Sicht prüft er auch beim Lesen.
  - **Speicher und Frist:** Der Kern speichert nur die Konto-ID und die Zahl, mit einer Frist von 7 Tagen. Beim Entfernen des Clients oder des Kontos löscht er die Daten.
  - **Leiste:** Ein `topbar.Counter` für `chat` liest das aus SQLite, `url` ist die Modul-Adresse.
  - **Was sich ändert:** im Kern ein neues Paket nach dem Vorbild von `core/internal/tiles`, eine Migration, die Prüfung von `provides.counters` im Manifest, die Verdrahtung in `vos-core`, `sdk/counters.md`, `sdk/contracts/counter.v1.json`, `sdk/module.schema.json` und die Tabelle in `sdk/kern-erreichen.md`. `web/topbar` bleibt voraussichtlich unverändert, denn den Schlüssel `chat` kennt `topbar.v1` schon.
  - **Im Chat:** Das Modul meldet zusammengefasst höchstens alle 5 Sekunden je Konto und nur bei Änderung, ohne stummgeschaltete Gespräche.
- In der Chat-Oberfläche ein Hinweis „Mitteilungen auf diesem Gerät einschalten“ mit Link in den Kern („Später“ und „Jetzt nicht“).
- Stummschalten auf Zeit und Benachrichtigung bei Erwähnung trotz Stummschaltung.
