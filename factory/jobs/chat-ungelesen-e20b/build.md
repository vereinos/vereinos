## Runde 1
Commits: f5daaf7 chat: notify absent members without text, mute per conversation
Geändert:
- `modules/chat/module.json`: Version 2026.10.3, `core.notifications.send`, `provides.notifications` mit Art `message` („Neue Nachrichten“).
- `modules/chat/internal/store/migrations/0003_notify.sql`: `members.muted` (0/1, CHECK) und `members.notified_at` (RFC 3339 oder NULL); 0001/0002 unverändert.
- `modules/chat/internal/store/notify.go`: `SetMuted` (ErrNotFound für Nicht-Mitglieder) und `ClaimNotices` – Prüfen und Setzen von `notified_at` in einer Schreibtransaktion (`UPDATE … RETURNING subject`, Kandidaten über `json_each`), liefert Art und Gruppenname mit.
- `store/conversations.go`, `store/privacy.go`: `muted` in `GET /conversations`; Export je Mitgliedschaft mit `muted` und `notified_at`.
- `modules/chat/internal/events/events.go`: Anwesenheit (`Present`): offener Stream oder Ende des letzten vor ≤ 30 s; nur Kennung → Zeit im Arbeitsspeicher, Aufräumen per Timer nach 30 s, `Disconnect`/`Close` sofort; `Options.Now` für Tests; Ereignistyp `muted`.
- `modules/chat/internal/notify/` (neu): Absender – Warteschlange 1000 (voll: verwerfen, Anzahl höchstens minütlich und bei `Close` ins Log), 4 Arbeiter, 5 s je Aufruf, 3 Wiederholungen mit demselben `key` (1/4/16 s, bei 429 `Retry-After`, max. 60 s), andere 4xx nicht, 401/403 eine Stunde Pause mit genau einem Log-Eintrag; ohne Anmeldung `nil` (aus); `Close` verwirft. Key `n-` + 128 Bit Hex. Logs nur Statuscodes/Anzahlen; Netzfehler werden nicht als Text geloggt (enthielten die Kern-URL).
- `modules/chat/internal/api/notify.go`, `api.go`: nach dem Commit von `POST …/messages` (nur dort) Kandidaten = Mitglieder ohne Autorin und ohne Anwesende → `ClaimNotices` → `Sender.Send` (nicht blockierend); Titel Gruppe/Direkt ohne Namen; `PUT /conversations/{id}/mute` mit Schreib-Regeln und Ereignis `muted` nur an die eigenen Streams.
- `modules/chat/internal/fakecore/fakecore.go`: `POST /api/v1/module/notifications` (Basic-Auth geprüft, Aufrufe aufgezeichnet, `SetNotifyStatus` gibt Statuscodes vor, `HoldNotifications` hält Aufrufe an).
- `modules/chat/internal/vos/vos.go`: Records mit dem Kern als Empfänger, Datenart Anwesenheit, Mitgliedschaft um Stummschaltung/letzte Benachrichtigung ergänzt.
- `modules/chat/cmd/vos-chat/main.go`: Absender verdrahtet (nur mit Anmeldung), `app.close()` schließt Absender vor der Datenbank; Hub bekommt die Uhr.
- `web/chat/src/lib/chat.ts`, `lib/api.ts`: `muted` im Gespräch, `setMuted`, Ereignis `muted`; nach 60 s verborgenem Tab wird die `EventSource` geschlossen (auch bei Start im Hintergrund), beim Sichtbarwerden neuer Stream und Neuladen wie bei `reset`.
- `web/chat/src/components/menu.tsx`: allgemeines `Menu` (⋮), `ListMenu` darauf umgestellt; Fokus nach Auswahl zurück auf den Knopf.
- `components/conversation-view.tsx`: Menü „Optionen zum Gespräch“ mit „Stummschalten“/„Stummschaltung aufheben“, Glocke-aus im Kopf, Liveregion (`role="status"`, sr-only) mit Bestätigung bzw. Fehlertext.
- `components/conversation-list.tsx`: Glocke-aus mit `role="img"` und Namen „Stummgeschaltet“, gedämpftes Abzeichen (`bg-surface-container-highest text-on-surface-variant`), Name dann nicht fett.
- `locales/de.json`, `en.json`: alle neuen Texte.
- Tests: `store/notify_test.go`, `events_test.go` (Presence), `notify/notify_test.go`, `api/notify_test.go`, `main_test.go` (`TestNotices` Ende-zu-Ende), `vos_test.go`, `store_test.go` (Migrationen 3, Upgrade mit alter Mitgliedschaft), `web/chat/src/mute.test.tsx`, `i18n.test.tsx`.
- Doku: `modules/chat/README.md` (Abschnitt „Benachrichtigungen“, Update-Hinweis 2026.10.3, API/Ereignisse/Export/Records, Oberfläche, Lokal ausprobieren, Grenzen), `docs/datenschutz/chat.md`, `docs/konzept-chat.md` (Stand).
Prüfungen: ./scripts/check – grün (gofmt, vet, go test, Manifeste, shellcheck, web typecheck + vitest). Zusätzlich `go test -race -count=3` für api, notify, events, cmd/vos-chat und `-race` für ganz `modules/chat/...` in `golang:1` mit `CGO_ENABLED=1` – grün.
Akzeptanzkriterien:
1. `TestNoticeGroup` (feste Uhr): 2 Aufrufe an b und c, Titel de/en, ohne `text`, `url` `/c/<id>`, Keys `^n-[0-9a-f]{32}$` und verschieden; a bekommt nichts.
2. `TestNoticeGroup`: 9:59 → 0 Aufrufe, 10:00 → wieder; dazu `TestClaimNotices` im Store.
3. `TestNoticeDirect`: „Neue Direktnachricht“/„New direct message“, Body ohne Kennung und Anzeigenamen der Autorin (Verzeichnis mit Namen).
4. `TestNoticePresence` (Hub + Uhr): offener Stream → nichts, 30 s nach Ende → nichts, 31 s → Aufruf; `TestPresence` im Hub.
5. `TestNoticeMuted`: stumm → nichts, `notified_at` unverändert; aufgehoben → wieder.
6. `TestNoticeConcurrent`: 20 gleichzeitige Nachrichten → je Empfänger genau ein Aufruf, mit `-race`.
7. `TestNoNoticeWithoutNewMessage` (Bearbeiten, Löschen, Beitreten, Lesen, Stumm, Gespräch zu zweit, Entfernen) und `TestNotices` in `cmd/vos-chat` (Bearbeiten, Löschen, Gruppe, `/vos/erase`, `retention.Once`).
8. `notify.TestRetries` (503→202 gleicher Key, 429 nach Retry-After, 400/422 einmal, 3 Wiederholungen max.), `TestRefused` (401/403: eine Stunde keine Aufrufe, genau eine Log-Zeile, danach wieder).
9. `TestPostDoesNotWaitForNotices` (Kern hängt, Warteschlange 1) und `notify.TestQueueFull`: `POST` bleibt `201`, Verworfenes im Log gezählt.
10. `TestMute`: 404 Nicht-Mitglied, 403 fremde Origin, 400 ohne bool/`null`/fehlend, 413, 401; `muted` in `GET /conversations`; Ereignis nur an beide Tabs von a, nicht an b.
11. Log-Prüfungen in allen `notify`-Tests (`noLeaks`), `TestPostDoesNotWaitForNotices`, `TestNotices`: keine Kennung, kein Titel, kein Gruppenname, kein Key, keine URL, kein Secret.
12. `vos.TestExportAndErase`: `muted`/`notified_at` im Export, nach Erase `"memberships":[]`; byteweiser Test bleibt grün.
13. `mute.test.tsx`: Menü schaltet stumm und zurück (PUT-Body, Symbol, Liveregion, Fokus), Fehlerfall, Symbol mit Namen und gedämpftes Abzeichen, Ereignis `muted`, 60 s verborgen → geschlossen, sichtbar → neue `EventSource`, Liste und Verlauf neu geladen; unter 60 s bleibt der Stream. `i18n.test.tsx` öffnet die neuen Menüpunkte in de/en ohne fehlende Schlüssel; Schlüsselgleichheit de/en.
14. `vos module validate modules/chat/module.json` und `./scripts/check` grün.
15. Von Hand (Kern lokal mit zwei Konten): **nicht ausgeführt** – Kern auf 8300 und `~/vereinos-daten` waren für diesen Job tabu. Automatisch abgedeckt durch `TestNotices` (ganzes Modul gegen den Fake-Kern: „Neue Direktnachricht“, `url` auf `/c/<id>`); die Schritte stehen im README unter „Lokal ausprobieren“.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Laufzeit:** Das Senden ist asynchron, die Prüf-und-Setz-Transaktion (`ClaimNotices`) läuft aber noch im Request nach dem Commit, damit sie wirklich „nach dem Commit von POST“ und ohne zusätzliche Goroutine/Warteschlange auskommt. Sie läuft immer (auch mit leerer Kandidatenliste), der Rest-Unterschied ist die Zahl der aktualisierten Zeilen (Mikrosekunden). So im Verarbeitungsverzeichnis formuliert. Wer das ganz aus dem Request haben will: Claim in die Arbeiter des Absenders verlagern (dann zählt die 1000er-Warteschlange Nachrichten statt Benachrichtigungen).
- `notified_at` wird auch gesetzt, wenn der Absender gerade pausiert (403) und verwirft; das unterdrückt höchstens 10 Minuten lang eine sowieso nicht zustellbare Benachrichtigung.
- Während einer 401/403-Pause verworfene Einträge zählen nicht in „notifications dropped“ (sonst gäbe es mehr als den einen Log-Eintrag, AC 8); die Pause selbst steht im Log.
- Anwesenheit hängt nur am Stream; ein sichtbarer, aber unbeachteter Tab gilt als anwesend (README „Grenzen“, Restrisiko im Verarbeitungsverzeichnis).
- Die Liveregion ist `sr-only`; sichtbar bestätigt das Glocke-aus-Symbol im Kopf des Verlaufs und in der Liste. Neu ist der Text `history.menu` („Optionen zum Gespräch“) als Name des ⋮-Knopfs im Verlauf, damit er sich vom Listenmenü „Weitere Optionen“ unterscheidet.
- `fakecore` zeichnet Aufrufe ohne gültige Basic-Auth nicht auf (antwortet 401 wie der Kern).
Status: OK

## Runde 2
Commits: 6bbc120 chat: show mute errors, keep history when a sleeping tab wakes
Geändert:
- `web/chat/src/components/conversation-view.tsx`: Scheitert Stummschalten/Aufheben, erscheint unter dem Kopf eine sichtbare Meldung (`role="alert"`, `text-error`, wie Composer und „Neues Gespräch“, Text `errors.generic`). Die sr-only-Liveregion bleibt dann leer, damit nichts doppelt vorgelesen wird. Ein erfolgreicher neuer Versuch oder ein anderes Gespräch blendet die Meldung aus.
- `web/chat/src/lib/chat.ts`: Beim Sichtbarwerden nach ≥ 60 s ruft die Oberfläche statt `reload()` jetzt `wake()` auf. Die Liste lädt wie bisher neu. Der offene Verlauf (aus der Route) wird aber nicht geleert, sondern ab seiner ältesten geladenen Nachricht mit `?after=` seitenweise nachgeladen und an Ort und Stelle ersetzt. So kommen auch Bearbeitungen und Löschungen von dazwischen an, und die Nachrichten bleiben samt DOM und Scrollposition stehen. Nachrichten, die der neue Stream währenddessen schon gebracht hat, bleiben erhalten. Grenze: höchstens eine Seite mehr als geladen. Fehlt mehr, ist der Verlauf leer oder schlägt das Nachladen fehl, lädt die Oberfläche die neueste Seite wie bei `reset`. Bei `404` wird das Gespräch vergessen. Andere zwischengespeicherte Verläufe werden verworfen und laden beim Öffnen neu, wie bisher. Das Ereignis `reset` lädt unverändert alles neu.
- `web/chat/src/lib/api.ts`: `messagesAfter(id, after)`. Der Server kann `after` schon.
- `web/chat/src/mute.test.tsx`: Der Fehlerfall prüft eine sichtbare `role="alert"` ohne `sr-only` und eine leere Liveregion. Ein neuer Versuch entfernt die Meldung. Neu ist „catches the open history up in place …“: 60 Nachrichten mit `loadOlder`, nach oben gescrollt, 60 s verborgen. Beim Sichtbarwerden bleiben die Nachrichten während des Ladens stehen, ohne Ladehinweis. Danach gibt es `after=0` und `after=50`, dasselbe `log`-Element, die bearbeitete Nachricht 3 und die neue 61, und `scrollTop` bleibt unverändert. Ebenfalls neu ist „loads the newest page instead when far too much was missed“ (Rückfall). Beide Tests scheitern mit dem alten `reload()`, das habe ich gegengeprüft.
- `docs/datenschutz/chat.md`: Die Aussage zur Antwortzeit ist eingeschränkt („kaum“), und unter „Grenzen“ steht das Restrisiko „Benachrichtigungen über die Antwortzeit“.
- `modules/chat/README.md`: Das Verhalten nach dem Hintergrund-Tab ist beschrieben (Nachladen statt Ersetzen), und der Hinweis auf den Restunterschied der Antwortzeit ist ergänzt.
- `modules/chat/internal/store/privacy.go`: Der Kommentar zu `Export` ist neu umbrochen.
Prüfungen: ./scripts/check – grün (gofmt, vet, go test, Manifeste, shellcheck, web typecheck + vitest, chat 145 Tests). Der Go-Code ist bis auf einen Kommentar unverändert, deshalb gab es keinen neuen `-race`-Lauf.
Review-Punkte:
1. UX [mittel] Fehler beim Stummschalten nur in der sr-only-Liveregion: behoben (sichtbare `role="alert"`, vitest).
2. UX [niedrig] Scrollposition nach Hintergrund-Tab: behoben, der Verlauf wird nachgeladen statt ersetzt (vitest mit Scrollposition und Rückfall).
3. Security [niedrig] `ClaimNotices` im Request: Ich habe das Restrisiko dokumentiert, statt den Claim in die Arbeiter zu verlagern. Begründung: Das ist die einfachere korrekte Variante. Der Unterschied liegt bei Mikrosekunden, ist nur bei der ersten Nachricht je Gespräch und 10 Minuten messbar und geht im Netzrauschen unter. Der Security-Review stuft ihn selbst als praktisch nicht ausnutzbar ein (Urteil OK). Eine Verlagerung hätte dagegen Folgen gehabt. `notify` müsste den Store kennen oder einen Rückruf bekommen. Die Warteschlange zählte dann Nachrichten statt Benachrichtigungen, mit anderer Verwurf-Semantik bei 403-Pause und Voll-Lauf, die AC 8/9 und ihre Tests festlegen. Der Claim liefe außerdem nicht mehr in garantierter Reihenfolge zum Commit. Die Zusicherung „asynchron senden, POST wartet nie auf den Kern“ gilt weiterhin.
4. Code [niedrig] Kommentarumbruch `privacy.go:66`: behoben.
5. UI [niedrig] Pfeiltasten im `Menu` (nicht verlangt, nur Hinweis für später): nicht umgesetzt, denn beide Menüs haben weiterhin nur einen Eintrag.
Hinweise für Reviewer:
- Das Nachladen betrifft nur den Verlauf, dessen Route offen ist (`/c/<id>`). Die Zahl der Anfragen ist auf ⌈geladen/50⌉+1 begrenzt, typischerweise 1–2.
- Ein `message.updated`, das genau während des Nachladens eintrifft, kann von der Server-Antwort überschrieben werden, sofern die Antwort vor der Änderung erzeugt wurde. Das gleiche Fenster gab es vorher beim kompletten Neuladen. Neue Nachrichten aus dem Stream gehen dabei nicht verloren.
- Die sichtbare Fehlermeldung nutzt den vorhandenen Text `errors.generic`. Es gibt keine neuen i18n-Schlüssel.
Status: OK

## Runde 3
Status: FERTIG
Commits: fd9e1e9 chat: reset mute error when switching conversations
Geändert:
- `web/chat/src/components/conversation-view.tsx` – `muteFailed` und `announce` werden im bestehenden `useEffect(…, [id])` zurückgesetzt; die Ansicht bleibt im breiten Layout gemountet, `key={id}` am Aufrufer wäre unnötig grob (Scroll-Refs, Composer-Entwurf).
- `web/chat/src/mute.test.tsx` – neuer Test: Fehler in Gespräch 1, Wechsel zu 2, zurück zu 1 → keine Meldung, Liveregion leer. Ohne den Fix schlägt er fehl (geprüft).
- `docs/datenschutz/chat.md` – Restrisiko Antwortzeit präzisiert: „je Mitglied höchstens bei einer Nachricht alle 10 Minuten“ (Sperre `notified_at` gilt je Mitglied). `modules/chat/README.md` enthielt die ungenaue Formulierung nicht, daher unverändert.
Prüfungen: ./scripts/check – grün
Review-Punkte:
- Code 1 [mittel] (`muteFailed` bleibt beim Wechsel der `id`): behoben.
- Code 2 [niedrig] (Test A → B → A fehlt): behoben.
- Security 1 [niedrig] (Formulierung „je Gespräch und 10 Minuten“): behoben.
- UX Runde 2: Urteil OK, kein Punkt verlangt.
Hinweise für Reviewer: Der Test wechselt über die Links der Liste (Standardbreite = breites Layout), also genau den Fall ohne Neu-Mount.

Status: OK
