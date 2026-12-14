# Build: store-abruf-und-liste-8918

## Runde 1
Status: FERTIG
Commits: 7840b0a6 Fetch publisher catalogs hourly and when the modules page opens
Geändert:
- `core/internal/modules/publishers.go`: `fetchEvery = 1h`, `fetchSlack = 5 min` in `fetchDue`, `refreshAfter = 15 min`, neuer Handler `refreshPublishers` (startet fällige Abos parallel über `fetchFirst`, wartet gemeinsam höchstens `firstFetchWait`, Antwort `{"results": {...}}`).
- `core/internal/modules/handler.go`: Route `POST …/publishers/refresh` mit `h.manage(false, …)`; Feld `refreshed` (Startzeit je Abo, unter `callsMu`).
- `core/internal/modules/publishers_test.go`: `TestFetchDue` (tabellengetrieben: nie, 50, 54:59, 55 min, 1 h, 1 Tag), `TestFetchSchedule` auf stündlich umgestellt, `TestRefreshPublishers` (403, 503 wie `/fetch`, zwei gleichzeitige Aufrufe → je Abo ein Abruf, 15-min-Grenze, `pending`), `TestRefreshRefused` (http:// und [geschwärzt] → `unreachable`, kein Request, Log nur Kurzname und Code).
- `core/internal/records/records.go`: Verarbeitungsverzeichnis sagte „einmal täglich“, jetzt stündlich, beim Öffnen der Modulseite, höchstens alle 15 min.
- `web/app/src/lib/publishers.ts`: `refreshPublishers()` mit Prüfung der Antwort.
- `web/app/src/components/use-catalog-refresh.ts`: neuer Hook `useCatalogRefresh(enabled, onChanged)`, einmal je Seitenaufruf (auch unter StrictMode), still.
- `web/app/src/pages/admin-modules.tsx`: nur die zwei Eingriffe aus der Spec (Hook + `onCatalogChanged`/`round` an `ModulePublishers`).
- `web/app/src/components/module-publishers.tsx`: „Jetzt abrufen“ bei jedem Abo mit URL, Ergebnis im `data-fetch-note`, `onCatalogChanged` nach Abruf, `onAdded` und „Module ansehen“; Nachfragen bei `pending` alle 20 s, höchstens 3×, danach Katalog neu; Prop `round` lädt die Liste neu.
- `web/app/src/locales/{de,en}.json`: `intro`, `wizard.explain.address` („etwa stündlich und beim Öffnen dieser Seite“), `wizard.first.unreachable` („morgen“ → „in etwa einer Stunde“).
- `web/app/src/test/render.tsx`: `calls()` lässt den Hintergrund-Refresh weg (`BACKGROUND_CALLS`), `allCalls()` zeigt alles – sonst hätten ~15 bestehende Tests, die „keine Änderungsaufrufe“ prüfen, angepasst werden müssen.
- `web/app/src/pages/admin-modules-publishers.test.tsx`: Tests zu Akzeptanz 4–6 und zum Nachfragen bei `pending` (Fake-Timer); alter Test „Jetzt abrufen verschwindet nach ok“ umgedreht.
- `web/e2e/flows/core/*.spec.ts` (10 Abläufe mit gespieltem Supervisor): Route für `…/publishers/refresh` mit `{"results":{}}`, sonst meldete die Browserprüfung den 503 des Testkerns (ohne Supervisor) als HTTP- und Konsolenbefund.
- Doku: `docs/module-anbieten.md` (Takt, neuer Absatz „Last“ mit kleiner statischer Datei, CDN, `Cache-Control: max-age` ≤ 15 min), `docs/supervisor-schnittstelle.md` (neuer Endpunkt, Abruf durch den Kern), `docs/installation.md`, `docs/hilfe/{de,en}/module-anbieter.md`.
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core` – grün (172/172, alle 43 Abläufe, 4 Projekte; erster Lauf nur `core/modul-anbieter` war rot wegen des ungerouteten Refresh, behoben).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung: `refreshPublishers()` liegt in `lib/publishers.ts` statt `lib/modules.ts`, weil dort alle Anbieter-Aufrufe (`fetchPublisherNow`, `addPublisher`, …) und `FETCH_RESULTS` liegen.
- Doppelabruf-Schutz: `refreshed` zählt einen vom Refresh gestarteten Abruf schon beim Start als letzten. Ohne das gäbe es ein Rennen: Aufruf B liest die Abos, bevor A's Abruf das Ergebnis speichert, und startet nach dessen Ende einen zweiten. Auch wenn der Supervisor nicht antwortet (Code „“, DB bleibt alt), wird der Anbieter so höchstens alle 15 min gefragt.
- `fetchDue` (stündlich) geht weiter über `fetchOne`, nicht über `refreshed` – wie bisher; `fetchMu` serialisiert ohnehin.
- `round` statt `key` an `ModulePublishers`: ein `key`-Wechsel würde einen gerade offenen Assistenten (inkl. Eingaben) beim Eintreffen des Refresh-Ergebnisses schließen.
- Die Migration `0054_module_publishers.sql` erwähnt im Kommentar noch „once a day“; angewendete Migrationen bleiben unverändert (keine Migration laut Auftrag).
- Kein `go test -race` lokal (kein Go auf dem Rechner, Docker-Image alpine ohne cgo).

## Runde 2
Status: FERTIG
Commits: d0ed425f Follow pending catalog fetches on the page, not in the tab; dc8d4c0f Merge branch 'main' into factory/store-abruf-und-liste-8918 (bringt modulseite-versionen-91f9, ohne Konflikte)
Geändert:
- `web/app/src/components/use-catalog-refresh.ts`: Das Nachfragen bei `pending` liegt jetzt hier, auf Seitenebene (`watch(publisher, since)`, alle 20 s, höchstens 3×, mehrere Abos gleichzeitig). Ergebnis als `outcomes` (`FetchResult` oder `late`), danach `onChanged` (Katalog + Liste neu). Der Abruf beim Öffnen beobachtet `pending`-Abos ebenfalls; `since` kommt aus einem `GET …/publishers` direkt danach.
- `web/app/src/components/module-publishers.tsx`: `waiting`-Zustand und Effekt entfernt; neue Props `onPending`/`settled`. Der Hinweis „holt noch“ ist als `pending` markiert und wird durch das Ergebnis ersetzt, bei `late` durch einen neutralen Text. Bei `ok` steht jetzt der Verweis auf die Reiter. Nach dem Hinzufügen mit `pending` steht derselbe Hinweis auch am neuen Abo.
- `web/app/src/pages/admin-modules.tsx`: reicht `watch`/`outcomes` des Hooks an `ModulePublishers` weiter.
- `web/app/src/locales/{de,en}.json`: neu `fetchLate` und `fetchedOk`. In `intro` und `wizard.explain.address` steht jetzt die 15-Minuten-Grenze.
- `core/internal/modules/publishers.go`: `fetchFirst`/`fetchOne` mit `fresh`. Nur der Refresh übergibt `refreshAfter`: Hat inzwischen ein anderer Abruf (stündlich) unter `fetchMu` ein Ergebnis gespeichert, das jünger als 15 min ist, kommt dieses zurück, und der Anbieter wird nicht erneut gefragt (`fetchedSince`). `removePublisher` löscht den Eintrag in `h.refreshed` (code 4).
- `core/internal/modules/publishers_test.go`: `TestFetchOneFresh` (tabellengetrieben: gerade eben, 14 min, genau 15 min, nie, `fresh` = 0 bei „Jetzt abrufen“); vorhandene Aufrufe um `, 0` ergänzt.
- `web/app/src/pages/admin-modules-publishers.test.tsx`: neuer Fall „Hinzufügen mit `pending` → Module ansehen → nach 20 s neuer Katalogabruf, Reiter zeigt (1)“ und „Abruf beim Öffnen meldet `pending` → Nachfrage, still“. Der Fall mit drei Nachfragen prüft jetzt auch den `late`-Text. Der Fall „endet und zeigt Ergebnis“ zählt den zusätzlichen Listenabruf, der Fall nach „Jetzt abrufen“ prüft den neuen `ok`-Text.
- `web/e2e/flows/core/modul-anbieter.spec.ts`: Schritt „Jetzt abrufen“ bei bienenhof → Statushinweis `fetchedOk`, Liste zeigt `ok`, Screenshot/axe „Jetzt abrufen“.
- Doku: `docs/supervisor-schnittstelle.md:194` und `docs/architektur.md` (Z. 5 und 156) sagten noch „täglich“, jetzt „etwa stündlich und beim Öffnen der Modulseite“. `docs/hilfe/en/module-anbieter.md:27` sprachlich korrigiert.
Prüfungen: ./scripts/check nicht voll gelaufen (Auftrag: Rechner ausgelastet). Gezielt grün nach dem Merge: `gofmt -l core` leer, `go test` `core/internal/modules` und `core/internal/records`, i18ncheck, `tsc --noEmit` (web/app, web/e2e), vitest `src/pages/admin-modules*` + `src/components` (30 Dateien, 577 Tests). `./scripts/browsercheck --core --flow core/modul-anbieter` und `--flow core/module-update` grün (je 4/4).
Review-Punkte:
- code 1 [mittel]: behoben (Nachfragen im Hook auf Seitenebene, vitest-Fall wie beschrieben).
- code 2: behoben (supervisor-schnittstelle.md und zwei weitere Stellen in architektur.md).
- code 3: behoben (gemeinsamer Mechanismus `watch`).
- code 4: behoben (`removePublisher` räumt `refreshed` auf).
- ui 1 / ux 1: behoben (`fetchLate`: „Der Abruf dauert länger. Das Ergebnis steht beim nächsten Öffnen dieser Seite unter ‚Letzter Abruf‘.“).
- ui 2: behoben (Browserablauf mit Schritt und Screenshot).
- ux 2: behoben (`fetchedOk` verweist auf „Hinzufügen“ und „Updates“). `result.ok` bleibt kurz, weil es auch in „Letzter Abruf“ steht.
- ux 3: behoben (intro: „…, wenn der letzte Abruf mindestens 15 Minuten her ist“, address: „…, höchstens alle 15 Minuten“).
- ux 4: behoben.
- security 1: behoben (`fetchedSince` nach `fetchMu`, nur beim Refresh).
- security 2: wie im Review empfohlen nicht geändert (keine Mindestpause für „Jetzt abrufen“).
Hinweise für Reviewer:
- Ein `pending`-Abruf beim Öffnen der Seite bleibt still: kein Hinweis an der Liste, nur Katalog und Liste werden neu geladen, sobald das Ergebnis da ist.
- Startet `watch` neu, solange noch ein Timer läuft, beginnen die 20 s für alle beobachteten Abos von vorn. Das ist unkritisch, weil höchstens drei Nachfragen je Abo kommen.
- `fresh` wirkt erst, sobald `fetchMu` gehalten wird. Schließt sich „Jetzt abrufen“ einem laufenden Refresh-Abruf desselben Abos an (Bündelung in `fetchFirst`), kann es dessen gerade gespeichertes Ergebnis bekommen, ohne dass ein eigener Abruf läuft. Dieses Ergebnis ist dann höchstens Sekunden alt.
