## Runde 1
Status: FERTIG
Commits:
- ff4fb1c5 test: keep clock and random IDs out of log marker searches
- 65b33cc0 test(web): wait for states instead of fixed flushes, warm up first
- f4ee7c5f finanzen: return focus after the dialog's commit, not on a timer
- a0fd5b24 docs: tests under load, collective job 2 with the patterns found

Geändert:
- `modules/finanzen/internal/inbox/fetch_test.go` – `logOptions`: ohne `time`, `duration_ms` fest 0 (Fall 1)
- `modules/finanzen/internal/api/env_test.go` – dasselbe für den Test-Logger von `api` (deckt `subcash_test.go` und `vos_test.go:194`)
- `modules/finanzen/internal/api/vos_test.go` – Export-Suche ersetzt vorher die zufällige Konto-ID (Fundstelle `vos_test.go:80`)
- `modules/finanzen/internal/daily/daily_test.go` – Logger ohne `time` (sucht „98765“ im JSON-Log mit Nanosekunden)
- `modules/imkerei/internal/api/env_test.go`, `log_test.go` – `duration_ms` fest in `logOptions`, die nachträgliche Regex entfällt
- `core/internal/members/log_test.go` – `captureLogs` ohne `time`; Feldzählung der Zeile „members purge“ 4 → 3
- `core/internal/members/fields_test.go` – Suche nach „4711/0815/1964“ ersetzt vorher die zufällige Mitglieds-ID (stand im Prüfprotokoll)
- `web/spenden/src/test/helpers.tsx` – neues `warmUp(path, prepare, ready)` (Fall 2)
- `web/spenden/src/receipts.test.tsx` – `warmUp` in `beforeAll`; „takes at most 50“: 49 Klicks in einem `act()`, der 50. einzeln, alle Prüfungen bleiben
- `web/app/src/test/render.tsx` – `until`, `eventually`, `need` (mit `performance.now()`) (Fall 3)
- `web/app/src/pages/admin-modules-update.test.tsx` – jedes `open`/`openUpdate`/`tick` und jeder Zugriff nach Klick wartet auf den erwarteten Zustand; `warmUp(PATH)` in `beforeAll`
- `web/app/src/pages/admin-group.test.tsx` – „stops at 20 lines“ startet mit 19 Zeilen aus `ruleGroup`, ein Klick (Fall 4)
- `web/finanzen/src/lib/return-focus.ts` – Fokus per Effekt nach dem Commit statt `setTimeout(0)` (Fall 5, Produktcode)
- `web/finanzen/src/lib/return-focus.test.tsx` (neu), `web/finanzen/src/accounts.test.tsx` – Tests mit angehaltener Uhr
- `modules/finanzen/module.json`, `modules/finanzen/README.md`, `docs/finanzen-verfahren.md` – finanzen 2026.11.73 (vorläufig, wird beim Merge angepasst; keine Migration, keine neue Abhängigkeit)
- `docs/tests-unter-last.md` – Abschnitt „Muster“ und „Sammeljob 2“ mit fünf Fällen, Zahlen und Last (Fall 6)

Prüfungen (Endstand `a0fd5b24`, nacheinander): `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`; Last 3 bis 37). `./scripts/browsercheck --module finanzen` – Exit 0, Summe 100/100 grün, 227 Tests bestanden, Durchgänge Abläufe (164 s) und Vorjahr (332 s) grün, Ordner `.cache/browsercheck/20261202T111341Z` (Last 37 bis 2). Vorher auf `f4ee7c5f` (Code identisch, nur Doku fehlte) ebenfalls Exit 0, 100/100, 227 Tests (`.cache/browsercheck/20261202T102044Z`).

### Je AK: Ursache, Code-Stelle, Beleg

**AK 1 – Ziffern-Marker im Log.** Ursache belegt: Die Uhr steht im Log (JSON-`time` mit Nanosekunden, `duration_ms`).
- Gegenprobe Zeit (nicht committet, Handler setzt `r.Time = …05.947110000`): alt `go test -count=1 -run TestFetchStorageNotified ./modules/finanzen/internal/inbox` → `fetch_test.go:454: log holds "4711"`, FAIL; neu → ok.
- Gegenprobe Dauer (nicht committet, Handler setzt `duration_ms` = 4711): alt `-run 'TestLogs$|TestSubCashLogs' ./modules/finanzen/internal/api` → `subcash_test.go:630: log holds "4711"`, `vos_test.go:196: log holds "4711"`, FAIL; neu → ok.
- Durchsicht der Fundstellen (`git grep -n '"4711"' -- '*_test.go'` plus andere Ziffern-Marker): zusätzlich gefunden und behoben zwei zufällige UUIDs im durchsuchten Text – Konto-ID im Export (`vos_test.go:80`) und Mitglieds-ID im Prüfprotokoll (`members/fields_test.go`, `TestOptionalFieldsNotLogged`); in 32 Hex-Zeichen steht „4711“ mit etwa 0,04 %. Behoben durch Ersetzen genau der vorher geprüften ID. `finanzen/internal/daily` (sucht „98765“ im JSON-Log mit Nanosekunden) ebenfalls ohne `time`. Unverändert, weil weder Zeit noch Dauer noch zufällige ID: `core/internal/mcp/tools_test.go:427` (nur Werkzeugname, Modul, Ergebnis), Inbox-Logs (Dump aller Inbox-Tests: nur Quelle, Zähler, Fehlercode, `err` mit festen Texten, `duration_ms: 0`). `core/internal/members` mit TextHandler: die Zeit (RFC 3339, Millisekunden, Doppelpunkte) konnte die 4-stelligen Marker dort praktisch nicht enthalten; der Logger ist trotzdem jetzt ohne Zeit. Kein Marker entfernt.
- Läufe (Fremdlast, Last 4 bis 58): `go test -count=50 -timeout 90m ./modules/finanzen/internal/inbox ./core/internal/members ./modules/finanzen/internal/api` → alle `ok` (744 s, 1167 s, 2183 s); `go test -count=50 -timeout 60m ./modules/imkerei/internal/api` → `ok` (1808 s); `./modules/finanzen/internal/daily -count=50` → `ok`. **Abweichung:** Der wörtliche AK-Befehl ohne `-timeout` bricht hier mit `panic: test timed out after 10m0s` ab (Paket-Binary-Limit von `go test`; 50 × ganzes `finanzen/internal/api` dauert über 35 min), ohne roten Test. Ich habe nur das Limit des Paket-Laufs angehoben, kein Test-Zeitlimit. Die Marker-Tests allein (`-run 'TestLogs$|TestSubCashLogs|TestAccountExportErase|TestRoles$'` bzw. `TestLogsHoldNoPersonalData`) laufen `-count=50` auch mit Standardlimit grün.

**AK 2 – `receipts.test.tsx`.** Ursache: für den Kaltstart belegt (erster Test 159–170 ms vs. 100–113 ms mit `warmUp`), für „takes at most 50“ belegt (1117–1165 ms, 50 Klicks mit je 6 `flush()`-Runden und Neuzeichnen von 52 Zeilen); dass genau das die 9 Abbrüche auslöste, ist vermutet (Muster `admin-mail`). Datei hat 23 Tests (nicht 25). Nachher: „takes at most 50“ 724–820 ms (rund 12 ms je Klick fürs Neuzeichnen der 52 Zeilen in jsdom, unauffällig), alle anderen unter 200 ms. `LOAD=8 scripts/flaky-repeat spenden src/receipts.test.tsx 20` → 20/20 grün (Last 17 bis 43). Zwei `cd web && pnpm test` gleichzeitig → beide Exit 0, alle Pakete grün inkl. spenden 22 Dateien/472 Tests (Last 35 bis 88).

**AK 3 – `admin-modules-update.test.tsx`.** Ursache belegt per Gegenprobe (nicht committet): jede Antwort des Stubs 15 ms verzögert → alte Fassung 0/34 grün, neue 34/34. `flush()` ohne Makrotask (nur `Promise.resolve()`, „weniger Runden“) → alte und neue Fassung grün (Stubs antworten sofort; erst ein langsamer Server zeigt die Lücke). Keine Abfrage von Knopf/Dialog/Anfragen mehr direkt nach fester `flush()`-Zahl: `flush` wird in der Datei nicht mehr importiert. Ausnahme bewusst: ein gesperrter Knopf und der verweigerte Absenden-Knopf werden direkt nach ihrem `click()` (in `act`) geprüft, weil der Dialog bzw. die Anfrage sonst in demselben Klick entstünde; beim Absenden-Knopf belegt die spätere Prüfung „genau ein Body mit `address_consent`“ zusätzlich, dass nichts rausging. `LOAD=8 SHUFFLE=1 scripts/flaky-repeat app src/pages/admin-modules-update.test.tsx 20` → 20/20 grün (Last 22 bis 70).

**AK 4 – `admin-group.test.tsx` „stops at 20 lines“.** Ursache belegt für die Laufzeit (19 Klicks, Editor quadratisch neu). Ein Klick auf „Zeile hinzufügen“; im Leerlauf vorher 240–317 ms, nachher 113–121 ms (je 3 Läufe, Last 4). Renderzeit je Zeile unauffällig (etwa 7 ms je Klick samt `flush`) → keine Backlog-Zeile. `LOAD=8 scripts/flaky-repeat app src/pages/admin-group.test.tsx 20` → 20/20 grün (Last 21 bis 22).

**AK 5 – Fokus nach „Anfangsbestand“.** Ursache: Wettlauf `setTimeout(0)` gegen den Commit von React, im Test belegt; das konkrete Ereignis im Browser ist nicht nachgestellt. Code: `web/finanzen/src/lib/return-focus.ts`. `restore` merkt den Wunsch und zeichnet die Komponente neu (eigener Zähler-State), ein Effekt erfüllt ihn nach dem Commit (Effekte der Kinder, z. B. `ConfirmDialog.close()`, laufen vorher). Rückfall bleibt; ohne Rückfall `#main h1`, damit der Fokus nie auf `body` fällt. Zusätzlich: Verschwindet der Knopf erst mit einem späteren Neuzeichnen, während er den Fokus hat (Liste lädt nach `await refresh()` neu, z. B. „Ablehnen“ beim Wiederöffnen), oder die ganze Komponente, bekommt ihn der Rückfall bzw. die Seitenüberschrift – das deckten vorher die 4 Fokus-Tests in `closing.test.tsx` über den Timer ab; meine erste Effekt-Fassung ließ sie scheitern, die jetzige besteht sie.
- Alle 13 Aufrufer geprüft (accounts, categories, setup ×2, four-eyes-card, year-card, reserves, carry-correction, audit ×2, closing ×2, budget, approvals): jeder ruft `restore` zusammen mit oder nach der Zustandsänderung, die den Dialog schließt (kein Aufruf vor einer späteren Schließung), und jeder Dialog steht in der Komponente, die den Hook nutzt. Weitere Fokus-Effekte (`Message focus`, `rejected` in closing, `removed` in carry-correction) fallen nie mit `restore` zusammen.
- Neuer Test `accounts.test.tsx` „after saving the focus is back on the button without any timer, never while a dialog stands“: Konto E3, `vi.useFakeTimers()` für setTimeout/Interval/Immediate ohne Vorrücken, Warten nur über Mikrotasks, alle `focus()`-Aufrufe aufgezeichnet. Gegenprobe mit alter `return-focus.ts` (aus `git show HEAD`): `pnpm exec vitest run src/accounts.test.tsx -t 'without any timer'` → FAIL `AssertionError: expected <body><div>…(1)</div></body> to be <button data-slot="button" …(2)></button>`; neu → grün. `src/lib/return-focus.test.tsx` (8 Tests: Knopf, Rückfall, Seitenüberschrift, `restore` ohne weitere Zustandsänderung, späteres Verschwinden mit/ohne Rückfall, Verschwinden der Komponente, Ende der Beobachtung) → alt 4/4 der ersten Fassung rot, neu 8/8 grün.
- `web/finanzen` gesamt 45 Dateien, 1389 Tests grün; `./scripts/browsercheck --module finanzen` Exit 0 (siehe Prüfungen); `--flow finanzen/einrichtung` dreimal hintereinander je 4/4 grün (`.cache/browsercheck/20261202T103226Z`, `…103256Z`, `…103320Z`, Last 16 bis 49).

**AK 6 – Doku.** `docs/tests-unter-last.md`: neuer Abschnitt „Muster“ (deterministische Test-Logger, `warmUp`, `until`/`eventually`, Fixtur statt vieler Klicks, Fokus per Effekt statt Timer) und „Sammeljob 2“ mit fünf Fällen je Vorher/Ursache/Behebung/Nachher plus „Messwerte Go“, jeweils mit Befehl und Last.

Fremdlast: Während aller Messungen liefen zwei weitere Fabrik-Builds mit Browserprüfung (u. a. `finanzen-f8-ii-d-quelle-trennen-3441`); meine Lastläufe liefen nacheinander, nur die Gesamt-Go-Läufe überschnitten sich kurz mit einem `-run`-Lauf. Unter meiner Last ist kein fremder Test gebrochen.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `return-focus.ts`: Der Effekt läuft ohne Abhängigkeitsliste (nach jedem Render der Komponente) und beobachtet den gewährten Knopf, bis der Fokus weiterzieht oder `remember` neu setzt; ein Cleanup beim Unmount gibt den Fokus an die Seitenüberschrift, wenn er mit der Komponente verloren ging. Bitte prüfen, ob das für Seiten ohne `#main h1` (gibt es in finanzen nicht) passt.
- Default-Rückfall `#main h1` ist eine kleine Verhaltensänderung: Wo vorher ohne `fallback` der Fokus auf `body` fiel (z. B. Knopf „Rollen zuordnen“ nach „Festkasse öffnen“, der beim Öffnen des Dialogs verschwindet), landet er jetzt auf der Seitenüberschrift.
- `admin-modules-update`: `open({ catalog: false })` nur für das Konto ohne `core.modules.manage` – dort wird der Katalog nie gelesen, die Karte ist der geladene Zustand.
- AK 1: Abweichung beim Paket-Timeout siehe oben.

## Merge mit main
`git merge main` (7264f647, Finanzen 2026.11.73 F3a-v, Migration 0030) → Merge-Commit `63e1a038`. Konflikte gelöst: `docs/finanzen-verfahren.md` (Änderungsverzeichnis: Zeilen von main .71–.73 behalten, unsere Zeile danach als **2026.11.75**, 2026-12-04), `modules/finanzen/README.md` (Stand-Zeile von main mit F3a-v, unser Eintrag „Fokus nach Dialogen“ vorn, Version **2026.11.75**). `modules/finanzen/module.json` mergte ohne Konflikt mit .73 auf beiden Seiten → von Hand auf `2026.11.75` (.74 ist für den anderen Job reserviert). `docs/tests-unter-last.md`: „Nummer wird beim Merge angepasst“ → 2026.11.75. main fügt keine neuen `restore`-Aufrufer hinzu.

## Runde 2
Status: FERTIG
Commits:
- 63e1a038 Merge branch 'main' into factory/wacklige-tests-2-1ae6
- cad9bd8e finanzen: return focus also after the part is gone, stop on user moves
- bb543910 e2e: wait out Retry-After of the 429, restore the cutoff on failure
- dc0f1980 docs: tests under load, round 2 of collective job 2
- 8589b023 e2e: read the reconciliation only once the section is done

Geändert:
- `web/finanzen/src/lib/return-focus.ts` – `mounted`-Ref (StrictMode-fest, im Effekt gesetzt, im Cleanup gelöscht): `restore` nach dem Abbau gibt einen verlorenen Fokus sofort an den Knopf (falls noch im DOM), sonst an `fallback` bzw. `#main h1`; hat ein anderes Element den Fokus, bleibt er. Die Beobachtung des gewährten Knopfs endet bei `focusin` auf einem anderen Element oder `pointerdown` außerhalb (Listener am Dokument, Capture, entfernt bei `remember`, neuem Wunsch, Verfall und Abbau). Ein beim Abbau noch offener Wunsch wird im Cleanup wie ein gewährter behandelt. Kommentar sagt nur noch, was der Code hält.
- `web/finanzen/src/lib/return-focus.test.tsx` – 7 neue Tests (15 insgesamt): restore nach dem Abbau mit/ohne Rückfall, kein Fokusdiebstahl nach dem Abbau, Klick auf Text bzw. Fokus auf anderem Element und dann ins Leere, Klick auf den Knopf selbst behält die Beobachtung, Listener werden beim Abbau entfernt. `focused()` nennt `body` jetzt ausdrücklich (vorher war das `textContent` von `body`, also der ganze Seitentext, der „Seite“ enthalten konnte – so liefen die neuen Abbau-Tests mit der alten Fassung zuerst fälschlich grün).
- `web/finanzen/src/test/fake-server.ts` – `delay(method, path, ms)`: passende Antworten kommen ms später (echter Timer), alle übrigen weiter in Mikrotasks.
- `web/finanzen/src/budget.test.tsx` – „after a discard over a slow network …“ (Planliste 30 ms verzögert, Fokus auf `h1` „Haushaltsplan 2026“).
- `web/finanzen/src/closing.test.tsx` – „confirming over a slow network …“ (`/api/accounts` 60 ms verzögert, Wiederöffnen bestätigen ohne angehaltenes Neuladen, Fokus auf die Seitenüberschrift).
- `web/e2e/src/retry-after.ts` (neu) + `retry-after.test.ts` (neu, in `package.json` `unit` aufgenommen) – `restOf`: Wartezeit aus `Retry-After` ab Eintreffen der Antwort; ohne gültigen Header ein Fehler statt einer Schätzung.
- `web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts` – `watchReconciliation` merkt sich die letzte Antwort (vor `page.goto` angemeldet); `reconciledOnPage(page, year, last)` wartet, bis der Abschnitt nicht mehr `aria-busy` ist, liest erst dann Urteil/Fehler, wartet den Rest des letzten 429 ab und fragt über `reconcileAgain` (Klick, Antwort abwarten, `aria-busy=false`) erneut, ohne feste Rundenzahl, solange der Test Zeit hat; anderer Status als 429 → Abbruch mit Status. Die `pageFetch`-Schleife vor dem Festhalten nutzt ebenfalls `restOf` statt `?? '5'`.
- `web/e2e/flows/finanzen/pruefung.spec.ts` – `reconcileNow`: dieselbe Wartezeit aus der 429-Antwort ab Eintreffen, keine Rundengrenze.
- `web/e2e/flows/finanzen/eingangskorb.spec.ts` – `ehrenamtCutoff` + `restoringCutoff`: die beiden Stichtagsänderungen laufen in `try/finally`; bei einem Abbruch setzt `finally` (noch unter der Sperre `finanzen-inbox`) den Stichtag über die API auf den Wert davor; ein Fehler dabei wird geloggt, ersetzt nie den ursprünglichen.
- `modules/finanzen/README.md`, `docs/finanzen-verfahren.md` – Eintrag 2026.11.75 beschreibt auch den Fall „Teil schon abgebaut“ und das Ende der Beobachtung.
- `docs/tests-unter-last.md` – Muster ergänzt (Wunsch nach Abbau sofort, `FakeServer.delay`; `Retry-After` aus der Antwort; Aufräumen im `finally`); Fall 5 mit Abschnitt „Runde 2“ und korrigierter Aufruferliste; zwei neue Abschnitte für die E2E-Fälle.

Prüfungen (nacheinander auf dem committeten Endstand `8589b023`):
- `./scripts/check` – grün („✓ all checks passed“, `# fail 0`, `# skipped 0`; Last 4 bis 35). Vorher auf `dc0f1980` ebenfalls grün (Last 12 bis 59).
- `./scripts/browsercheck --module finanzen` – **Exit 0**, Summe **104/104 grün**, **235 Tests** bestanden, Durchgänge Abläufe (181 s) und Vorjahr (413 s) grün, Ordner `.cache/browsercheck/20261204T101819Z` (Last 35 bis 4).
- Vorheriger Lauf auf `dc0f1980`: `.cache/browsercheck/20261204T100330Z`, Exit 1, 103/104, 234 bestanden, 1 gescheitert: `finanzen-vorjahr/pruefung` desktop-hell nach „Abstimmung 2024 zu alt zum Festhalten“: `Error: the reconciliation failed: 200`. **Das betraf Punkt 3 dieses Jobs** und war ein Fehler meiner ersten Fassung: Direkt nach „Erneut abgleichen“ (Aufrufer mit 5-s-Pause) las `reconciledOnPage` noch den Stand vor dem Klick (Urteil sichtbar, dann während des Neuladens weg) und hielt das für einen Fehler. Die alte Fassung hatte denselben Wettlauf durch „5 s warten, nochmal klicken“ verdeckt. Behoben in `8589b023` (`reconcileAgain` + Warten auf `aria-busy=false`), danach der grüne Lauf oben.
- Gegenproben (nicht committet, `return-focus.ts` aus Runde 1 eingesetzt): `src/lib/return-focus.test.tsx` 5 von 15 rot (beide „restore after the part is gone … lost focus“, beide „after a press on text / the focus on another element …“, „leaves no listener behind“); `budget.test.tsx`/`closing.test.tsx` -t "slow network": beide rot (`condition not met within 5000 ms`, Fokus auf `body`), mit der neuen Fassung grün. `web/finanzen` gesamt 48 Dateien, 1551 Tests grün.

Review-Punkte:
- Code 1 / UI 1 [hoch] restore nach dem Abbau – behoben (Mounted-Ref, sofortiger Rückfall bei verlorenem Fokus; Hook-Tests und zwei Seitentests mit verzögertem Neuladen, Gegenprobe rot). Alle Aufrufer geprüft: nach `await refresh()` rufen `restore` budget (`send`), closing (`Reopen.run`), approvals und reserves; four-eyes-card und year-card im Erfolgsrückruf einer Mutation; die übrigen (accounts, categories, setup ×2, carry-correction, audit ×2, closing `OpenYear`) vor dem Neuladen. Der Hook deckt jetzt jeden dieser Wege selbst ab.
- Code 2 [mittel] / UI 2 [niedrig] Fokus-Diebstahl – behoben (`focusin`/`pointerdown` außerhalb verwerfen `granted`, Listener im Cleanup entfernt; Tests für Klick ins Leere und Fokus woanders, dann späteres Verschwinden → Fokus bleibt auf `body`). Kommentar und Doku sagen jetzt „bevor die Person woanders hin geklickt oder den Fokus bewegt hat“. Nicht `blur` am Knopf, wie Code-Review empfahl (Chrome löst es beim Entfernen aus).
- Code 3 [niedrig] `warmUp` in `admin-modules-update` ohne Routen – nicht übernommen: betrifft keinen Text/Doku/toten Code, sondern Testlogik; die Tests warten bereits auf Zustände, der Reviewer verlangt keine Änderung („bei Gelegenheit“).
- UI 3 [niedrig] Seitenüberschrift mit `outline-none` – laut Review keine Änderung nötig (bestehendes Muster).
- Security – OK, keine Punkte.
- Orchestrator 3 (Retry-After) – umgesetzt wie oben; keine feste Rundenzahl mehr, kein Zeitlimit angehoben. Ursache am Code: Server sendet `Retry-After: 5` sowohl bei laufender Abstimmung (eine zur Zeit) als auch bei der Ruhezeit des Kontos; die vier Vorjahr-Projekte sind alle Ina und teilen sich die Ruhezeit.
- Orchestrator 4 (Stichtag) – Aufräumen per `finally` umgesetzt. Ursache der drei Zeitüberschreitungen am Code belegt: `Store.ChangeCutoff` holt nichts ab (eine Transaktion ohne Netz); der Dialog `inbox-cutoff.tsx` sendet bei gleichem Tag keine Anfrage („gleicher Tag“), also wartete `waitForResponse` auf eine Anfrage, die nie ging, weil ein vorher abgebrochenes Projekt den 31.12. hinterlassen hatte. Warum dieses erste Projekt abbrach, ist ohne den (gelöschten) Bericht nicht belegbar; so in `docs/tests-unter-last.md` notiert. Kein Zeitlimit, kein `retry`, kein `route.fetch`.

Hinweise für Reviewer:
- `restore` nach dem Abbau fokussiert auch den gemerkten Knopf, falls er (ungewöhnlich) noch im DOM steht und der Fokus verloren ist; sonst `fallback?.()` (nach dem Abbau meist `null`, weil Refs geleert sind) bzw. `#main h1`.
- `restoringCutoff` hilft nicht, wenn der ganze Test in sein Zeitlimit läuft (Seite vor `finally` geschlossen) – in der Doku so gesagt.
- Die E2E-Schleifen sind nur noch durch das Test-Zeitlimit begrenzt; ein dauerhaft belegter Server endet als „Test timeout“ in `waitForTimeout` innerhalb von `reconciledOnPage`/`reconcileNow`.
- Version finanzen **2026.11.75** (README, Verfahrensdoku, module.json); setzt voraus, dass .74 vorher gemergt wird.

## Merge mit main (2)
`git merge main` (922df986, Finanzen 2026.11.74 „Prüfhinweis“) → Merge-Commit `7217bdc2`. Konflikte gelöst:
- `modules/finanzen/module.json` – unsere Version **2026.11.75** behalten.
- `modules/finanzen/README.md` – unsere Stand-Zeile (.75 „Fokus nach Dialogen“) behalten; der Abschnitt „Zur Durchsicht auf der Prüfseite (2026.11.74)“ von main kam ohne Konflikt mit.
- `docs/finanzen-verfahren.md` – beide Zeilen des Änderungsverzeichnisses, .74 (main) vor .75 (unsere).
- Ohne Konflikt gemergt und durchgesehen: `web/e2e/flows/finanzen{,-vorjahr}/pruefung.spec.ts` (Abschnitt `hints`, neuer Test „Zur Durchsicht Y-1“), `web/finanzen/src/test/fake-server.ts` (`hints`).

Niedrige Punkte aus `review-code-2.md`, im Merge-Commit mit erledigt:
- Punkt 2 – `web/finanzen/src/test/setup-ui.ts`: Kommentar nennt nur noch den Timer von `focusFirstError`.
- Punkt 3 – `docs/tests-unter-last.md`: (a) „13 Aufrufer“ → „14 Aufrufer (Hook-Instanzen)“; (b) Fall 5 „Nachher“ um den Endstand `8589b023` ergänzt (48 Dateien, 1551 Tests; browsercheck 104/104, 235 Tests); (c) beide E2E-Abschnitte mit „Nachher“ (Befehl, Lauf auf `8589b023`, Last); beim Stichtag ausdrücklich: Aufräumpfad nur am Code geprüft.
- Punkte 1 und 4 (Testlogik, keine Texte/Doku) – nicht geändert, laut Auftrag.

Prüfungen (nacheinander auf `7217bdc2`, sauberer Arbeitsbaum, parallel lief ein weiterer Build):
- `./scripts/check` – grün („✓ all checks passed“, `# fail 0`, `# skipped 0`; finanzen 1559 Tests; Last 17 bis 45). Kein wackliger Test aufgetreten, keine Wiederholung nötig.
- `./scripts/browsercheck --module finanzen` – **Exit 0**, Summe **104/104 grün** (je Projekt 26/26), **239 Tests** bestanden, Durchgänge Abläufe (215 s) und Vorjahr (396 s) grün, Ordner `.cache/browsercheck/20261204T103931Z` (Last 39 bis 27). Kein roter Ablauf, keine Wiederholung nötig.
