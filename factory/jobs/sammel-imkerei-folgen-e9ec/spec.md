# Sammeljob Imkerei: Folgen aus Aktionen, Ableger, Navigation und Freigaben

## Ziel
Aus sechs Imkerei-Jobs sind kleine Folgepunkte offen: Randfälle bei Ableger und leerem POST, unnötige Abfragen, eine Völkerliste ohne Server-Filter und ein paar Lesbarkeitsmängel. Dieser Job behebt alle Punkte, die keine Entscheidung brauchen, und sichert sie mit Tests ab. Danach bleiben im Backlog nur echte Features und offene Entscheidungen.

## Umfang
Backend `modules/imkerei/internal/…`, Oberfläche `web/imkerei/src/…`. Keine Migration.

1. **Ableger zurücknehmen zählt Änderungen an der Tochter** (`store/split.go`, `UndoSplit`, Abfrage ab Z. 317). Als eigene Einträge zählen außerdem: (a) die Tochter wurde selbst geändert (`hives.updated_at > hives.created_at`, z. B. Name oder Notizen) und (b) Einträge in `batch_inspection_hives` der Tochter mit `status <> 'PENDING'` oder `skipped_count > 0`. Unberührte PENDING-Einträge zählen nicht, die legt eine Sammel-Durchsicht für alle Völker an. Annahme: `SplitHive` legt die Tochter mit `updated_at = created_at` an. Der Builder prüft das, auch nach `recomputeStatus`. Zargen ändern `hives.updated_at` nicht und zählen weiter nicht. Doku-Kommentar und Text `split.conflictText` (de+en) passen sich an („… Sammel-Durchsichten oder Änderungen am Volk“).
2. **Kein überflüssiges Update bei PATCH mit gleicher Aktionsliste** (`store/inspections.go`, `UpdateInspection`). `UPDATE actions SET hive_id, date …` und `syncConsumption` der behaltenen Behandlungen laufen nur, wenn sich Volk oder Datum geändert haben. Zusätzlich wird der Zeilenumbruch im Doku-Kommentar von `UpdateInspection` geglättet („Only the difference of their frames …“, „A new HiveID needs the same role …“).
3. **Fütterung aus der GET-Ausgabe bleibt beim PATCH erhalten.** Zuerst kommt ein API-Test: Eine Durchsicht hat Fütterungen in `ml` (unter 1 L, Ausgabe in ml), in `ml` über 1 L (Ausgabe umgerechnet in `L`) und in `kg` (mit `amountG`/`sugarG`). Deren `details` werden wörtlich aus `GET /api/inspections/{id}` zurück per PATCH geschickt, dabei bleiben IDs und Ersteller gleich. Schlägt der Test fehl, wird `sameFeeding` (`store/feeding.go:185`) korrigiert: abgeleitete Felder und die umgerechnete Anzeige-Menge zählen nicht. Besteht er, genügt der Test als Beleg.
4. **`apiNoBody` erkennt leere chunked POSTs** (`api/server.go:412`). Hat ein Request kein `Content-Type` und `ContentLength == -1`, wird ein Byte gelesen. Bei `io.EOF` gilt der Body als leer (`r.Body = http.NoBody`), sonst wird er wieder zusammengesetzt (`io.MultiReader`) und braucht JSON (415). Das gilt nur für `noBody`-Routen.
5. **`parentHiveId`/`parentHive` ohne Doppelzeiger** (`api/hives.go:50`). Statt `**T` kommt ein kleiner Typ mit „fehlt / null / Wert“ (z. B. `opt[T]` mit `MarshalJSON` und `IsZero`, Feld-Tag `omitzero`, ab Go 1.24 verfügbar, das Modul hat 1.27). Die JSON-Ausgabe bleibt Byte für Byte gleich: in der Liste fehlen die Felder, beim einzelnen Volk stehen dort `null` oder der Wert.
6. **Völkerliste `/hives` mit Server-Filter.** `GET /api/hives` bekommt den Parameter `includeArchived=true|false`. Er gilt nur mit `includeInactive=true` und ist sonst ohne Wirkung. Der Standard ist `true`, damit bestehende Aufrufe (Stockkarte-kompatibel) gleich bleiben. Ein anderer Wert als true/false ergibt 400. `store.HiveFilter` bekommt dafür `ExcludeArchived` (SQL `h.status <> 'ARCHIVED'`). In der Oberfläche kommt `api.currentHives()` hinzu (`/api/hives?includeInactive=true&includeArchived=false`), dazu der Hook `useCurrentHives` mit dem Schlüssel `['hives','current']`, der wie bisher über das Präfix `hives` ungültig wird. `HiveListPage` nutzt ihn. Die Startseite (`overview.tsx`) bleibt bei `useAllHives`. Der Fake-Server der Tests kann den Parameter.
7. **Keine gleichnamigen Gruppen „Stand“ auf `/hives`** (`pages/hive-list.tsx`, `groupHives`). Völker unbekannter Stände kommen zusammen in eine Gruppe am Ende, mit dem neuen Text `hive.otherApiaries` (de „Weitere Völker“, en „Other hives“).
8. **`app-nav.tsx`:** `loaded` im zweiten `useEffect` ist nötig, weil `<vos-nav>` erst nach dem Laden existiert und `ref.current` vorher `null` ist. Die Abhängigkeit bleibt, ein einzeiliger Kommentar erklärt sie.
9. **`clearAll` ohne `refreshQueue()` unter der Sperre** (`lib/queue.ts:586`). Beide Aufrufer (`bindAccount`, `discardForeign` in `lib/offline.ts`) rufen `refreshQueue()` ohnehin nach der Sperre auf. Weitere Aufrufer prüft der Builder; wer nach `clearAll` den neuen Zustand braucht, ruft `refreshQueue()` selbst.

Hinweis zur Parallelarbeit: `hive-detail.tsx` und die Stand-Seite (Job imkerei-diagramme-18b3) werden nicht angefasst. Neue Hooks in `api/hooks.ts` kommen direkt hinter `useAllHives`.

## Nicht im Umfang
Blättern oder harte Obergrenze für `GET /api/hives`, neue Felder in der API, Änderungen an `overview.tsx`, `hive-detail.tsx` und am Lageplan.

## Akzeptanzkriterien
1. Go-Test (`split_test.go`): Ein Ableger ohne weitere Änderungen lässt sich als EDITOR ohne `force` zurücknehmen (200, wie bisher). Nach Umbenennen der Tochter kommt ohne `force` 409 (`errSplitRecords`). Dasselbe gilt, wenn die Tochter in einer Sammel-Durchsicht übersprungen (`skip`) oder ausgelassen wurde. Ist die Tochter in einer Sammel-Durchsicht nur PENDING, kommt 200.
2. Go-Test: PATCH mit gleicher Aktionsliste und gleichem Datum führt kein `UPDATE actions` aus. Nachweis z. B. über unverändertes `actions.updated_at` oder einen Zähler im Test. Bei neuem Datum folgen Aktionen und Verbrauch der Behandlung weiter dem Datum (bestehende Tests bleiben grün).
3. Go-Test aus Umfang 3: Die drei Fütterungen aus GET kommen nach PATCH mit denselben IDs, demselben Ersteller und denselben `amountG`/`sugarG` zurück.
4. Go-Test (`api_test.go` o. ä.): `POST /api/batch-inspections/{id}/start` mit `Transfer-Encoding: chunked`, leerem Body und ohne Content-Type ergibt 200. Chunked mit Body `x` und ohne Content-Type ergibt 415. Chunked mit JSON-Body und `application/json` verhält sich wie bisher.
5. Go-Test: `GET /api/hives/{id}` liefert `"parentHiveId":null,"parentHive":null` für ein Volk ohne Mutter und die Werte für eine Tochter. In `GET /api/hives` fehlen beide Schlüssel. Bestehende Tests bleiben grün, im Code steht kein `**` mehr.
6. Go-Test: `includeInactive=true&includeArchived=false` liefert DEAD/SOLD/INACTIVE ohne ARCHIVED. Ohne `includeArchived` kommen alle wie bisher, `includeArchived=x` ergibt 400. Vitest: `/hives` ruft `includeArchived=false` auf, ein archiviertes Volk wird nicht geladen.
7. Vitest (`hive-list.test.tsx`): Zwei Völker an zwei unbekannten Ständen erscheinen in genau einer Gruppe „Weitere Völker“ am Ende. Auf Englisch heißt sie „Other hives“.
8. Vitest: Nach `discardForeign` und nach `bindAccount` mit leerem fremden Speicher zeigt `queueState()` den geleerten Zustand. `foreign-entries.test.tsx` bleibt grün.
9. Neue und geänderte Texte stehen in `locales/de.json` und `locales/en.json`, `i18n.test.tsx` ist grün.

## Sicherheit & Datenschutz
Punkt 1 verschärft eine Rechteprüfung: Ein EDITOR kann fremde Arbeit an der Tochter nicht mehr ohne `force` löschen, mit `force` darf es weiter nur der OWNER. Punkt 4 ändert keine Prüfung, Origin, Sitzung, Konto (412) und Rechte laufen vorher. `MaxBody` gilt auch für das gelesene Byte. Punkt 6 liefert weniger Daten aus und keine zusätzlichen. Keine neuen personenbezogenen Daten, keine Logs mit Inhalten, keine Migration.

## Bedienung
Nur Texte: `hive.otherApiaries` (neu) und `split.conflictText` (angepasst), jeweils de+en. Kein Assistent betroffen.

## Schon erledigt
- Sammel-Durchsicht nach Umzug: `hive` ist `null`, wenn das Volk an einem anderen Stand steht (`modules/imkerei/internal/api/batches.go:71`, Test `api/batches_test.go:471`).
- `warn`/offene Durchsicht mit verschiedenen Grenzen: in 2c-i/2c-ii in der Oberfläche beachtet (Backlog-Zeile 253, Stand 2026-11-02).
- „Heute“ ins Menü: Die Seite ist die Startseite „Übersicht“ (2b-iii-b erledigt mit 2f-i), Menüeintrag `web/imkerei/src/lib/nav.ts:15`, Route `app.tsx:75`.
- Entzogener Stand in der Warteschlange: 403/404 führen zu `conflict`, nicht zu endlosen Wiederholungen (`lib/sync.ts:49-54`), Grund „Keine Berechtigung mehr für diesen Stand“ (`locales/de.json:1160`).

## Bleibt im Backlog
- `revertFrames` stellt die Verteilung auf die Zargen wieder her: Dafür müssten die Rähmchen je Zarge gespeichert werden (Migration), Stockkarte macht es auch nicht. Ob das gewollt ist, muss entschieden werden.
- Löschmarken fremder Einträge in `project` (`lib/insp-local.ts:151`) ausblenden: Der bestehende Test `delete-offline.test.tsx:455` verlangt die Anzeige samt „Nicht löschen“. Ob sie bleiben soll, ist eine Entscheidung zur Anzeige.
- Spec-Kriterium 2 von imkerei-kontobindung-6fe4 angleichen: `factory/jobs` ist nicht versioniert, im Worktree gibt es nichts zu ändern.
- Link „Futtersorten“ im Kopf von `/apiaries` entfernen: hängt an „sobald das Menü sich bewährt hat“ (Urteil des Maintainers).
- Menü ohne Netz: mit Etappe 2g klären (Kern-Skript nicht im Cache, Architekturfrage).
- Name der Halterin/des Halters beim Helfer: neues Feld aus dem Mitgliederverzeichnis, also ein Feature mit Datenschutzabwägung.
- Offline-Einträge eines entzogenen Stands vorab abgleichen (Hinweis vor dem Senden): Feature. Der Grundfall ist erledigt, siehe oben.
- Verlassen eines Stands in der Browserprüfung: Der Testkern kennt nur eine angemeldete Person, dafür muss erst die Testumgebung erweitert werden.
- Blättern oder Obergrenze für `GET /api/hives`: bräuchte eine Entscheidung zur Oberfläche (Nachladen). Der Filter aus Punkt 6 genügt vorerst.

## Vorbild
Stockkarte (`split.service.ts`, Undo mit `force`), die Parametersemantik von `includeInactive` bleibt kompatibel.
