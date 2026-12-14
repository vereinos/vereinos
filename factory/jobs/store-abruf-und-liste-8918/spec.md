# Anbieter-Kataloge öfter abrufen, „Jetzt abrufen“ immer, Modulliste sofort neu laden

## Ziel
Beim VM-Test am 2026-12-08 hat der Maintainer ein neues Update eines Anbieters erst nach bis zu einem Tag gesehen. „Jetzt abrufen“ gab es nur nach einem Fehlschlag, und nach „Anbieter hinzufügen“ stand am Reiter „Hinzufügen (0)“, obwohl der Supervisor das Modul schon anbot. Danach holt der Kern die Kataloge stündlich und zusätzlich beim Öffnen der Modulseite. „Jetzt abrufen“ ist immer da, und die Modulliste ist nach jedem Abruf sofort aktuell.

## Umfang
**Kern (`core/internal/modules/publishers.go`, `handler.go`), keine Migration:**
- `fetchEvery = time.Hour`. `fetchCheck` (1 h) und der Zufallsversatz beim Start bleiben. Damit der Abruf nicht nur alle 2 h kommt (die Prüfung läuft knapp vor `last+1h`), gilt ein Katalog in `fetchDue` als fällig, sobald `now >= last + fetchEvery - fetchSlack` mit `fetchSlack = 5 * time.Minute`.
- Neu ist `POST /api/v1/modules/publishers/refresh` (Recht wie `…/{publisher}/fetch`: `h.manage(false, …)`, ohne frische Sitzung, ohne Body). Er nimmt nur Abos aus dem Browser (Zeilen in `module_publishers`), deren letzter Abruf fehlt oder mindestens `refreshAfter = 15 * time.Minute` her ist. Für jedes solche Abo startet er den Abruf über denselben gebündelten Weg wie `fetchFirst`, alle parallel. Auf alle zusammen wartet er höchstens `firstFetchWait` und antwortet `200 {"results": {"<publisher>": "<code>|pending"}}`. Sind keine Abos fällig, antwortet er `{"results": {}}`. Die Prüfung auf 15 min liegt im Kern, nicht nur in der Oberfläche: Mehrere Tabs oder Admins lösen so beim Anbieter keine Abrufserie aus.
- Der Abruf bleibt, wie er ist: nur https, private Ziele bleiben gesperrt, Kennung `VereinOS-Katalog/1`, nur Ergebniscodes in Log und DB.

**Oberfläche (`web/app`):**
- `lib/modules.ts`: `refreshPublishers()` für den neuen Endpunkt.
- Neue Datei `components/use-catalog-refresh.ts` mit dem Hook `useCatalogRefresh(enabled, onChanged)`. Er ruft beim Öffnen der Modulseite einmal `refreshPublishers()` im Hintergrund auf, ohne Ladeanzeige und ohne Fehlermeldung. Ist `results` nicht leer, ruft er danach `onChanged()` auf.
- `pages/admin-modules.tsx` bekommt nur zwei kleine Eingriffe, weil Job `modulseite-versionen-91f9` dieselbe Datei ändert: (a) `useCatalogRefresh(canManage, onCatalogChanged)` mit `onCatalogChanged = () => { void reloadCatalog(); bumpPublishers(); }`, (b) die neue Prop `onCatalogChanged={reloadCatalog}` an `ModulePublishers` sowie ein `key`/Zähler, damit der Reiter „Anbieter“ seine Liste nach dem Abruf beim Öffnen neu lädt. Modulkarten, Reiter-Zahlen und `module-catalog.tsx` bleiben unberührt.
- `components/module-publishers.tsx`:
  - „Jetzt abrufen“ steht bei jedem Anbieter mit `source !== 'server'` und `url` (die Bedingung `lastFetchResult === '' || FAILED` entfällt). Die Sperre `fetching` bündelt Mehrfachklicks wie bisher.
  - Das Ergebnis erscheint im Hinweis `data-fetch-note` als `modules.publishers.result.<code>` („Katalog geholt“, „Nichts Neues“, …) bzw. `fetchPending`.
  - Nach „Jetzt abrufen“ ruft die Komponente `onCatalogChanged()` auf, ebenso nach `onAdded` des Assistenten und bei „Module ansehen“ (`onShowAdd`) vor dem Wechsel des Reiters.
  - Endet der erste Abruf mit `pending`, fragt die Liste nach 20 s noch einmal nach. Das geschieht höchstens dreimal, danach laden Liste und Katalog neu.
- Texte de + en: `intro` und `wizard…address` sagen „etwa stündlich und beim Öffnen dieser Seite“ statt „einmal am Tag“.

**Doku:** `docs/module-anbieten.md` („stündlich und beim Öffnen der Modulseite, höchstens alle 15 min“) bekommt einen neuen Hinweis zur Last: Der Katalog soll eine kleine statische Datei sein, gern hinter einem CDN, mit `Cache-Control: max-age` von höchstens 15 min. `docs/supervisor-schnittstelle.md` (Abschnitt „Abruf durch den Kern“, neuer Endpunkt), `docs/installation.md:262` und `docs/hilfe/{de,en}/module-anbieter.md:27` werden angepasst.

**Ursache „Hinzufügen (0)“, Befund aus dem Code:** Gecacht wird nirgends. Der Handler setzt `Cache-Control: no-store`, der Supervisor liest die Kataloge bei jedem `GET /v1/catalog` neu (`readCatalog`), und `web/app/public/sw.js` hat keinen Fetch-Handler. Die Oberfläche lädt den Katalog aber nur einmal beim Mount (`catalogAsked` in `admin-modules.tsx`). `ModulePublishers` kann `reloadCatalog` nicht erreichen, und „Module ansehen“ wechselt nur den Reiter. Daher kommt die (0) in derselben Sitzung. Dass sie auch nach F5 blieb, lässt sich aus dem Code nicht sicher erklären. Am wahrscheinlichsten war der erste Abruf beim F5 noch nicht fertig: Der Assistent meldet nach 20 s `pending`, `fetchOne` wartet hinter `fetchMu` auf einen gerade laufenden geplanten Abruf, und erst danach importiert der Supervisor. Das Nachfragen bei `pending` und das Neuladen nach jedem Abruf decken beide Fälle ab.

## Nicht im Umfang
- Bedingte Anfragen (`If-None-Match`/`If-Modified-Since`): Dafür müsste der Kern ETags speichern, das bräuchte eine Migration.
- Push oder Webhook vom Anbieter, Abrufzeiten je Anbieter einstellbar.
- Versionen auf den Karten und die Zahl am Reiter „Updates“ (Job `modulseite-versionen-91f9`).
- Anbieter, die auf dem Server eingetragen sind (`source: server`): Sie werden weiterhin nicht vom Kern abgerufen.

## Akzeptanzkriterien
1. Go-Test (tabellengetrieben, `fetchDue`): Mit `fetchEvery` = 1 h und Prüfung alle `fetchCheck` wird ein Abo bei `last+55 min` abgerufen, bei `last+50 min` nicht, und ein Abo ohne `last_fetch_at` sofort.
2. Go-Test: `POST …/publishers/refresh` ruft nur Browser-Abos ab, deren letzter Abruf fehlt oder ≥ 15 min her ist. Zwei gleichzeitige Aufrufe lösen je Abo genau einen Abruf aus (Zähler im Fake-Fetcher). Die Antwort nennt je Abo Code oder `pending`. Ohne das Recht zum Verwalten von Modulen kommt `403`, ohne Supervisor dieselbe Antwort wie bei `…/{publisher}/fetch`.
3. Go-Test: Der Refresh nutzt denselben Fetcher. Eine `http://`-Adresse oder ein privates Ziel ergibt weiterhin `unreachable`, und im Log stehen nur Kurzname und Code.
4. Vitest `module-publishers`: „Jetzt abrufen“ ist bei `lastFetchResult` `ok`, `unchanged`, `''` und `unreachable` sichtbar, bei `source: 'server'` nicht. Nach dem Klick steht „Nichts Neues“ bzw. „Katalog geholt“ im Status. Ein zweiter Klick während des Abrufs schickt keine zweite Anfrage.
5. Vitest: Nach „Jetzt abrufen“, nach `onAdded` und bei „Module ansehen“ wird `onCatalogChanged` aufgerufen. In `admin-modules` führt das zu einem neuen `GET /api/v1/modules/catalog`, und der Reiter zeigt „Hinzufügen (1)“ statt „(0)“.
6. Vitest: Beim Öffnen der Modulseite geht genau ein `POST …/publishers/refresh` raus, und die Seite rendert, ohne auf ihn zu warten. Bei nicht leeren `results` folgt ein neuer Katalogabruf, bei leeren `results` oder einem Fehler keiner und auch keine Fehlermeldung.
7. In `de.json`/`en.json`, `docs/module-anbieten.md`, `docs/hilfe/*/module-anbieter.md`, `docs/installation.md` und `docs/supervisor-schnittstelle.md` steht nichts mehr von „einmal am Tag“ bzw. „once a day“ für Kataloge (grep). `module-anbieten.md` enthält den Hinweis zu Dateigröße und `Cache-Control`.
8. `./scripts/check` ist grün. `./scripts/browsercheck --core` meldet auf dem Reiter „Anbieter“ keine neuen Befunde (axe, 360 px, hell/dunkel).

## Sicherheit & Datenschutz
- Recht: wie beim bestehenden „Jetzt abrufen“ (Module verwalten). Der Refresh liest nur bereits abonnierte Adressen und braucht deshalb keine frische Bestätigung.
- Abrufe gehen nur vom Kern aus: https, höchstens 3 Weiterleitungen, private, Loopback- und Link-Local-Ziele bleiben gesperrt.
- Der Anbieter sieht jetzt bis zu stündlich die IP des Servers, beim Öffnen der Seite höchstens alle 15 min je Abo. Die Hilfe und `module-anbieten.md` nennen das. Neue gespeicherte Daten oder Löschfristen gibt es nicht. Das Verarbeitungsverzeichnis wird geprüft und, falls es dort „täglich“ heißt, angepasst.
- Inhalte des Katalogs kommen weiter nie ins Log. Module sind nicht betroffen (keine SDK-Änderung).

## Bedienung
Es gibt keinen neuen Assistenten. Der Abruf beim Öffnen läuft still im Hintergrund. „Jetzt abrufen“ ist ein Ghost-Button mit `role="status"`-Hinweis. Alle Texte laufen über i18n (de + en).

## Vorbild
Home Assistant (Add-on-Store): ein stets sichtbares „Nach Updates suchen“ neben dem periodischen Abruf durch den Supervisor. Das übernehmen wir als „Jetzt abrufen“ plus stündlichen Abruf.

## Später
- ETag/`If-None-Match` im Arbeitsspeicher des Kerns, um Anbieter weiter zu entlasten.
- Den VereinOS-eigenen Katalog ebenso beim Öffnen der Seite prüfen.
