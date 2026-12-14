## Runde 1
Status: FERTIG
Commits: 41297fde finanzen: ledger inbox backend: sources, fetch, proposals (F8-i)
Geändert:
- `modules/finanzen/internal/store/migrations/0019_ledger_inbox.sql`: neu. `ledger_sources` und `ledger_inbox` (STRICT, CHECKs nach `vos-ledger.v1`, UNIQUE(source,id,rev), `(state='NEW') = (decided_at IS NULL)`), Trigger: Inhalt unveränderlich, `DELETE` erst nach `retain_until`, Modul/Stichtag der Quelle fest (`connected_by_sub` darf nur geleert werden).
- `internal/store/inbox.go`: neu. `ConnectSource`, `LedgerSources` (mit Zählern und Konflikten), `LedgerSource`, `CutoffDefault`, `StoreInboxPage` (Regeln 1–5, eine Transaktion je Seite mit Cursor, `epoch` und `head`, Cursor-/Epoch-CAS → `ErrInboxMoved`, Restore-Prüfung), `ResetInboxSource`, `InboxSourceFailed`, `MarkInboxNotified`, `InboxEntries`, `PurgeInbox`, kanonisches JSON und Hash (`LedgerEntry.Canonical`, ohne `seq`), eigene Prüfung jedes Eintrags.
- `internal/store/{audit,restore,subjects}.go`: Aktionen und Details `INBOX_*` registriert; `AckRestore` setzt in derselben Transaktion alle Cursor auf 0 (je Quelle `INBOX_SOURCE/RESET`); Export `ledger_sources`, Erase leert `connected_by_sub`.
- `internal/inbox/{client,fetch}.go`: neu. Abholen nur über `/api/v1/module/ledger…` mit Basic des Modul-Clients, ≤ 256 KiB, strikt dekodiert plus `vosconform.ValidateLedger` bzw. `Validate(LedgerSources)`; ein Abholen zur Zeit (`ErrFetchRunning`), Zeitlimits (Seite 10 s, Quellenliste 3 s, manuell keine neue Seite nach 20 s, hart 29 s; täglich 50 Seiten/Quelle, 5 min), 100 ms Pause, 429 einmal nach 1 s, Fehlerzählung, Benachrichtigung `finanzen.inbox` ab dem 3. Fehlschlag (einmal je Störung), gestörte Quelle im Tageslauf einmal je Tag (im Speicher).
- `internal/api/inbox.go`, `server.go`: neue Routen `GET/POST /api/inbox/sources`, `POST /api/inbox/fetch`, `GET /api/inbox`; Fehlercodes `invalid_cutoff`, `no_open_year`, `unknown_source`, `already_connected`, `too_many_sources`, `fetch_running`; Store-Interface und `Config.Inbox` angehängt.
- `internal/api/records.go`, `vos.go`: `ledger_inbox` jetzt erhoben (Zweck „Vorschlag und Herkunftsnachweis einer Buchung“, Frist), neuer Eintrag `ledger_sources_connected_by`, neue TOM; Kommentare zu Export/Erase.
- `internal/daily/daily.go`: `Loop` bekommt den Fetcher; neue Funktion `Inbox` am Ende (erst Abholen, dann `PurgeInbox`); `Store` + `PurgeInbox`.
- `cmd/finanzen/main.go`: Fetcher verdrahtet (nur mit Anmeldung); `main_test.go`: `TestImports` erlaubt `sdk/vosconform`.
- `internal/fakecore/{ledger.go,fakecore.go}`: drei Ledger-Routen (Quellen, Feed, IDs) mit Hängen, Status, Fehler ab Cursor, 429-Zähler, roher Body (ungeprüft, für böswillige Feeds).
- `Dockerfile`, `Dockerfile.inputs`, `Dockerfile.dockerignore`: `sdk/contracts` und `sdk/vosconform` ins Image (ohne `conformtest`), sonst baut das Image mit `ValidateLedger` nicht.
- `module.json`: `core.ledger.read`, Benachrichtigung `finanzen.inbox` („Eingangskorb gestört“), Version 2026.11.52.
- Tests: `store/inbox_test.go` (Regeln tabellengetrieben, Konflikt, Größengrenze, Store-Prüfungen, Anschließen, Fehlschläge, Trigger, Fristlauf mit Uhr, Migration von 0018), `inbox/fetch_test.go` (450 Einträge/3 Seiten, Abbruch auf Seite 3, 18 böswillige/kaputte Seiten, Epoche/`cursor > head`, 502/503/404/401/Hängen, 429, Benachrichtigung genau einmal, `fetch_running`, Zeitgrenzen, Tageslauf, Restore), `api/inbox_test.go` (Quellen mit hängendem Kern ≤ 3,5 s, Anschließen mit allen Fehlern und 403, Abholen/Liste/HTML als Text, Restore, Export/Erase), `daily/inbox_test.go`; `store_test.go` (Schema 30 Tabellen), `approvals_test.go` (`undoApprovals` entfernt auch die neuen Tabellen).
- Doku: `docs/finanzen-verfahren.md` neuer Abschnitt 17 „Eingangskorb“ + Änderungsverzeichnis; `docs/datenschutz/finanzen.md` Zeilen `ledger_inbox`/`ledger_sources_connected_by`, Aktionen im `audit_log`, Absatz „Eingangskorb (F8-i)“; `modules/finanzen/README.md` Stand, Abschnitt „Eingangskorb (F8-i)“ mit Mindest-Kernversion (K-F3), Zustimmung und Satz für den Release-Hinweis.

Prüfungen:
- `./scripts/check` auf dem committeten Stand: grün („✓ all checks passed“, Node-Testlauf `# tests 80`, `# pass 80`, `# skipped 0`; Manifest-Prüfung `✓ modules/finanzen/module.json`; Web: ui 91, topbar 191, chat 272, beitraege 534, finanzen 1030, spenden 472, app 2459, imkerei 2274 Tests bestanden). `web/node_modules` fehlte, vorher `pnpm install`.
  Drei frühere Läufe scheiterten nur an fremden Web-Tests mit Zeitüberschreitung unter Last (Load bis ~97 durch parallele Jobs): `web/app/src/pages/admin-modules-update.test.tsx` (zweimal; einzeln 34/34 grün), `web/spenden/src/receipts.test.tsx` (9 × „timed out in 15000ms“), `web/finanzen/src/book.test.tsx` „a split books the sum and takes at most 20 lines“ (Zeitüberschreitung). Der vierte Lauf war vollständig grün.
- `./scripts/browsercheck --module finanzen`: Exit 0, 92/92 grün (23 je Kombination), 191 Tests bestanden, Abläufe und Vorjahr grün, Dauer 366 s (`.cache/browsercheck/20261130T170714Z`).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung/Ergänzung zu Regel 3:** Ein Eintrag vor dem Stichtag kommt wie verlangt als `IGNORED/before_cutoff`; ist er die höchste Revision, werden ältere **`NEW`**-Revisionen derselben `id` zusätzlich `SUPERSEDED/new_rev` (sonst bliebe ein veralteter offener Vorschlag stehen, Doppelzählung). Ältere `IGNORED` bleiben. Test „revision moved before the cutoff“.
- **Regel 5 nur für `NEW`-Storno:** Ein Storno vor dem Stichtag (selbst `IGNORED`) hebt nichts auf; ein Storno auf ein bekanntes X ohne `NEW`- und ohne gebuchte Revision wird selbst `SUPERSEDED/reversed` (wörtlich nach Spec).
- **`decided_at` auch bei `SUPERSEDED`** (Zeitpunkt der Ersetzung), damit `(state='NEW') = (decided_at IS NULL)` als CHECK gilt.
- **Modul-ID ≤ 22 Zeichen beim Anschließen** (`400 invalid`): `audit_log.object_id` hat höchstens 64 Zeichen, `INBOX_CONFLICT` braucht `<quelle>/<uuid>/<rev>` (36 + 4 + 2). Nicht in der Spec; dokumentiert im README.
- **Konflikt-`sub`:** `INBOX_CONFLICT` trägt das `sub` des manuellen Abholens (im Tageslauf ohne), wie `INBOX_FETCHED`. `INBOX_FETCHED` einmal je Quelle und Abholen (auf der ersten Seite mit neuen Zeilen, in deren Transaktion).
- **Kern-Liste fällt aus:** Beim Abholen zählt jede Quelle dann einen Fehlschlag `unavailable`; steht die Quelle nicht mehr in der Kernliste → `missing`. Andere Status als 502/404/429 (z. B. 401/403) gelten als `unavailable`. Ein zweiter Reset innerhalb eines Abholens gilt als `invalid` (Schutz gegen Schleifen).
- **Fehlschlag am harten Zeitlimit:** Der Zähler wird trotzdem geschrieben (ohne Abbruch durch den Kontext), die Benachrichtigung dann erst beim nächsten Fehlschlag gesendet, damit „Jetzt abholen“ sicher nach ≤ 29 s antwortet (unter `WriteTimeout` 30 s).
- **„einmal je Tag“ im Tageslauf** wird im Speicher des Fetchers gemerkt (keine zusätzliche Spalte); nach einem Neustart darf eine gestörte Quelle an dem Tag einmal mehr versucht werden.
- **Schreibende Routen** verlangen `finanzen.lesen` **und** `finanzen.buchen` (`allRights`), damit eine Teilkasse ohne `lesen` auch mit `buchen` `403` bekommt.
- **Image:** `sdk/vosconform` und `sdk/contracts` kommen neu ins Image (nur Standardbibliothek und eingebettete Schemas, keine neue externe Abhängigkeit; Begründung im Commit). `TestImports` entsprechend erweitert.
- **Konflikte mit F4d-v erwartet** in `module.json` (Version, `notifications`), `daily.go` (Loop-Signatur, `Store`), `api/server.go` (Store-Interface/Routen am Ende), README-Stand, Verfahrens- und Datenschutz-Doku (Änderungsverzeichnis, Tabelle). Meine Änderungen sind dort angehängt.

## Runde 2
Status: FERTIG
Commits: 0aade81d finanzen: inbox never blocks a source silently on a refused page
(`git merge main` vorher: bereits aktuell, Stand f30f6780.)
Geändert:
- `modules/finanzen/internal/store/inbox.go`: `valid(latest)` lehnt Einträge mit einem Tag nach `latestEntryDate(today)` (31.12. des Folgejahres) ab; `StoreInboxPage` und `ResetInboxSource` lehnen `head > 2^53-1` mit `ErrInvalid` ab (vorher CHECK von `ledger_sources`).
- `modules/finanzen/internal/inbox/fetch.go`: neue Funktion `refused` – jeder Fehler des Stores beim Speichern einer Seite **und** beim Reset zählt als Fehlschlag `invalid` (`failures`, `last_error`, Benachrichtigung ab 3), ausgenommen `ErrInboxMoved`, `ErrRestoreUnconfirmed` und Kontextende (dann `more`). Eine leere Seite bei `cursor < head` zählt als `invalid` (Prüfung nach dem Reset-Zweig, vor dem Speichern). Bricht das eigene harte Limit eine Seite ab (`ctx.Err() != nil`), gilt das als `more`, nicht als Fehlschlag.
- `modules/finanzen/internal/inbox/client.go`: Kommentar zu `page`: Frist ist `min(PageTimeout, Restzeit von ctx)`.
- `modules/finanzen/internal/store/inbox_test.go`: neuer Tabellentest `TestInboxFeedBounds`.
- `modules/finanzen/internal/inbox/fetch_test.go`: `TestFetchStoreRefused`, `TestFetchStoreErrors`, drei neue Fälle in `TestFetchHostile`; `TestFetchManualLimits` angepasst.
- `docs/finanzen-verfahren.md` Abschnitt 17: Obergrenze des Tags, Abbruch am harten Limit ist kein Fehlschlag, die Kasse lehnt Seite ab bzw. leere Seite unter `head` zählt als „ungültig“.

Prüfungen (auf dem committeten Stand 0aade81d):
- `./scripts/check` – grün: „✓ all checks passed“, Node `# tests 80`, `# pass 80`, `# skipped 0`; Web: ui 91, topbar 191, chat 272, beitraege 534, finanzen 1030, spenden 472, app 2459, imkerei 2274 bestanden. Erster Lauf, kein fremder Test gescheitert.
- `./scripts/browsercheck --module finanzen` – Exit 0, 92/92 grün (23 je Kombination), 191 Tests bestanden, Abläufe und Vorjahr grün, 377 s (`.cache/browsercheck/20261130T173315Z`).

Review-Punkte:
- Security 1 (mittel) (a) behoben: Ein Tag ist höchstens der 31.12. des Folgejahres (bezogen auf heute in Europe/Berlin). Das passt zu den echten Feeds: spenden datiert nach Eingangs- bzw. Tagessummen-Tag (nie in der Zukunft), beitraege nach Zahl- bzw. Einzugstag (ein Einzug liegt höchstens Wochen voraus). Die Frist reicht damit bis höchstens Jahr + 11, also nie über 9999. Zur Untergrenze: Ein sehr frühes Datum macht keine Probleme. `0000-01-01` und `0001-01-01` bestehen `time.Parse` und SQLite `date()`, kommen als `IGNORED/before_cutoff` an (Frist 1 Jahr nach heute), und eine spätere Revision ersetzt sie mit `retain_until = 0010-12-31` (getestet). Deshalb gibt es bewusst keine Untergrenze: Sie würde einen harmlosen Eintrag in eine gestörte Quelle verwandeln.
- Security 1 (b) behoben: `refused` wie oben. Ein Fehler beim Reset zählt ebenso (vorher nur `more`).
- Security 1 (c) behoben: `TestFetchStoreRefused` nimmt einen fakecore-Rohbody mit `9995-06-01`. Erwartet wird `Error = invalid`, `failures = 1`, `last_error = invalid`, `cursor = 0`, nach drei Abholungen genau eine Benachrichtigung, und nach behobener Quelle ein weiteres Abholen (`Stored 3`, `failures 0`, `cursor 3`, keine Zeile von 9995). `TestFetchStoreErrors` deckt mit einem Store-Wrapper ab: allgemeiner Fehler und `ErrInvalid` beim Speichern sowie Fehler beim Reset ergeben `invalid` und `failures 1`. `ErrInboxMoved`, `ErrRestoreUnconfirmed` (Seite und Reset) ergeben `more` und `failures 0`. Danach läuft das Abholen jeweils weiter. `TestFetchHostile` hat neue Fälle für „date far ahead“, „date after next year“ und „empty page below head“. `TestInboxFeedBounds` spricht jeden CHECK an, den ein Feed erreicht, jeweils an der Grenze: id, rev, kind (Länge/Muster), date (Jahr 0, Jahr 1, 31.12. des Folgejahres, danach, 9995, 9999), direction, amount (1, höchster, darüber, negativ), account_hint, area_hint, category_hint (64/65), text (140 Zeichen zu 4 Byte, 140 × U+2028, 141, leer, kein UTF-8), count, bank_ref (größtes, Feld 36, leer), reverses, doc_ref (32/33), `retain_until` über `supersededUntil` sowie `head`/`cursor` von `ledger_sources` (2^53-1 und darüber, Seite und Reset). `conflict_payload` deckt weiter `TestInboxCanonicalBound` ab. Gefunden und behoben wurde dabei nur `head > 2^53-1` am Store (das Schema begrenzt ihn schon, deshalb war es vom Feed aus nicht erreichbar). Sonst passt keine Prüfung schlechter als ein CHECK. Kein CHECK der Migration 0019 ist falsch, sie bleibt unverändert.
- Code 1 (niedrig, Zeitlimit) behoben: `context.WithTimeout` in `page` nimmt schon das Minimum aus `PageTimeout` und der Restzeit. Neu ist, dass ein Seitenfehler bei abgelaufenem Fetch-Kontext als `more` zählt und nicht als Fehlschlag. Ein wirklich hängender Quelle fällt weiter auf, weil die erste Seite immer die volle Seitenfrist hat (Test „hangs“ in `TestFetchErrors`). Für den Abbruch am harten Limit ist `TestFetchManualLimits` angepasst und erwartet jetzt `more`, `failures 0`.
- Code 2 (niedrig, Regel 5 mit gebuchter rev 1 und `NEW` rev 2) als **Vormerkung für F8-ii**: Ist rev 1 von X `BOOKED` und rev 2 `NEW`, bleiben Storno und rev 2 beide `NEW`. F8-ii muss diesen Randfall beim Storno-Vorschlag auflösen, also rev 2 mit dem Storno zusammen anzeigen bzw. ersetzen. In den Backlog-Text von F8-ii aufnehmen.
- Code 3 (niedrig, leere Seite unter `head`) behoben: zählt als `invalid`. Für echte Feeds ist das unbedenklich: spenden und beitraege melden `head = max(seq)` der vorhandenen Zeilen, eine leere Seite mit `after < head` kommt dort nicht vor.
- Code 4 (niedrig): nach Review vertretbar, keine Änderung.

Hinweise für Reviewer:
- Die Obergrenze hängt am Tag des Abholens. Ein Eintrag, der heute abgelehnt wird (z. B. 2028-01-01 am 30.11.2026), stört die Quelle, bis die Quelle ihn korrigiert oder das Jahr wechselt. Das ist gewollt, weil der Feed dann sichtbar als „ungültig“ gemeldet wird.
- `refused` zählt auch vorübergehende Store-Fehler (z. B. SQLITE_BUSY) als `invalid`. Eine Benachrichtigung braucht drei in Folge, ein Erfolg setzt zurück.
- Migration, Rechte, Manifest und Version 2026.11.52 sind unverändert.

## Merge mit main
Status: FERTIG
Commit: 23ad68a5 Merge branch 'main' into factory/finanzen-f8-eingangskorb-9c67 (main mit F4d-v, 2026.11.51)
Konflikte (8 Dateien), aufgelöst unter Erhalt beider Seiten:
- `modules/finanzen/internal/daily/daily.go`: Importe `approvalnotice` und `inbox`; `Loop(ctx, st, n, ap *approvalnotice.Notice, in InboxFetcher, log, tick)` ruft `Run(…, ap, log)` und danach `Inbox(…)`.
- `modules/finanzen/cmd/finanzen/main.go`: `daily.Loop(ctx, st, notifier, approvals, inboxFetcher, log, tick.C)`, nil-Schutz für den Fetcher bleibt.
- `modules/finanzen/internal/api/server.go`: `Config` mit `ModuleURL`, `Approvals` (F4d-v) und `Inbox` (F8-i).
- `modules/finanzen/internal/api/env_test.go`: Testumgebung setzt `ModuleURL` und `Inbox`.
- `modules/finanzen/internal/fakecore/fakecore.go`: Felder `notifyHold`, `dedup`, `keys` (F4d-v) und `ledger`/`ledgerOnce` (F8-i).
- `modules/finanzen/module.json`: Version 2026.11.52; `notifications` mit `finanzen.approval` und `finanzen.inbox`; `core.ledger.read` unverändert.
- `modules/finanzen/README.md`: Stand 2026.11.52 mit F8-i, danach F4d-v-Eintrag aus main; Kasten „Nach dem Update auf 2026.11.51“ ohne Konflikt übernommen.
- `docs/finanzen-verfahren.md`: Änderungsverzeichnis mit Zeile 2026.11.51 (F4d-v) vor 2026.11.52 (F8-i); Abschnitte beider ohne Konflikt übernommen.
`notify.Notification.URL` aus F4d-v ohne Konflikt übernommen, kein zweites Feld. Tests mit Version, Benachrichtigungsarten oder Manifest liefen ohne Anpassung grün.
Prüfungen auf dem committeten Stand: `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`); `./scripts/browsercheck --module finanzen` – Exit 0 (191 Tests, Abläufe und Vorjahr grün, .cache/browsercheck/20261201T072404Z).
