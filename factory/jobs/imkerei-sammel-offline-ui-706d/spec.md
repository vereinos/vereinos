# Imkerei 2g-ii-b: Sammel-Durchsicht ohne Netz in der Oberfläche

## Ziel
Am Stand gibt es oft kein Netz. Heute sind dann in der Sammel-Durchsicht Anlegen, Starten, „Speichern und weiter“, „Jetzt nicht“ und „Volk auslassen“ gesperrt. Seit 2g-ii-a nimmt das Modul jeden dieser Schritte bei einer Wiederholung nur einmal an. Nach diesem Job legt die Imkerin eine Sammel-Durchsicht auch ohne Netz an und arbeitet sie mit dem vollen Durchsicht-Formular ab. Die Schritte warten in der Warteschlange aus 2g-i, der Fortschritt auf dem Gerät folgt denselben Regeln wie auf dem Server, und sobald wieder Netz da ist, gehen die Schritte in ihrer Reihenfolge hinaus (Entscheidung 2026-11-02).

## Umfang
- **Befehle** (`lib/save.ts`): `SaveKind` und `QUEUE_KINDS` bekommen `batch.create`, `batch.start`, `batch.skip`, `batch.leaveOut` (`batch.inspect` gibt es schon). `SaveCommand.method` bekommt `DELETE`. Dazu die Bauer `batchCreateCommand({id,name,apiaryId,hiveIds})`, `batchStartCommand(batchId)`, `batchSkipCommand(batchId, hiveId)` (Body `{hiveId, actionId}`) und `batchLeaveOutCommand(batchId, hiveId)`. Alle Schreibaufrufe der Sammel-Durchsicht außer Löschen laufen über `useSubmit`/`submit`. `api.ts` verliert `createBatch`/`startBatch`/`skipBatchHive`/`cancelBatchHive`, und `save-only.test.ts` hält das fest. `id` und `actionId` bleiben bei einem neuen Versuch gleich (`Commands` je Scope wie heute).
- **Reihenfolge:** `createdAt` steigt streng: `command()` vergibt mindestens den letzten Wert plus 1 ms. Sonst könnten `create` und `start` aus demselben Klick durch den Vergleich der zufälligen `id` vertauscht werden.
- **Gruppe** (`lib/queue.ts`): `QueueEntry` bekommt `group?: string`. Bei Befehlen einer Sammel-Durchsicht ist das `batch:<batchId>`, auch bei der Absage der geplanten Durchsicht (`inspection.update` nach `inspect`). Ohne `group` gilt wie bisher `hiveId`, damit alte Einträge weiterlaufen. Keine neue DB-Version. `sync.ts` hält über `group ?? hiveId` zurück: Ein Konflikt hält alle späteren Befehle derselben Sammel-Durchsicht an, andere Gruppen laufen weiter. `QueueLabel` bekommt `batchName?`.
- **Wann in die Warteschlange:** wie in 2g-i ohne Netz oder bei Status `0`. Zusätzlich auch **mit Netz**, solange die Gruppe noch Einträge hat (jeder Zustand), damit kein späterer Schritt den wartenden überholt. Danach `syncNow()`. Ohne IndexedDB bleibt alles wie heute (ohne Netz gesperrt).
- **Lokaler Fortschritt** (neu `lib/batch-local.ts`, reine Funktionen):
  - `projectBatch(base, entries, now)` wendet die wartenden Einträge der Gruppe (`waiting`, `sending`, `conflict`) nach `createdAt` auf den Basis-Schnappschuss an, mit den Regeln des Stores (`internal/store/batches.go`):
    - `current` ist der erste `PENDING` nach `order`, dann `id`.
    - `start`: `DRAFT` wird `IN_PROGRESS`, `startedAt` ist das `createdAt` des Befehls.
    - `skip` (nur das aktuelle Volk, nur `IN_PROGRESS`): `order = max+1`, `skippedCount + 1`.
    - `inspect` (nur das aktuelle Volk): Der Eintrag wird `COMPLETED` mit `inspectionId` und `completedAt`.
    - Auslassen: `PENDING` wird `CANCELLED`, ein erledigter Eintrag bleibt erledigt.
    - Ist kein Eintrag mehr `PENDING`, wird die Sammel-Durchsicht `COMPLETED`.
    - `progress` wird gezählt, `elapsedMinutes` ab `startedAt` berechnet, die beiden Schätzungen sind `null`.
    - Ein Befehl, der lokal nicht passt, bleibt ohne Wirkung. Der Server meldet dann den Konflikt.
  - Geht ein Befehl beim Abgleich durch (`200`/`201`), wendet `sync.ts` ihn im selben Schritt auf die Basis an, sonst würde die Anzeige zurückspringen. Ist die Gruppe leer, werden die Abfragen der Sammel-Durchsicht ungültig, und der Stand des Servers ersetzt die Basis.
- **Schnappschüsse** (`lib/offline.ts`, Store `snapshots`):
  - `batch:<id>` enthält nur `{id, name, apiaryId, status, startedAt, createdAt, hives:[{id, hiveId, order, status, inspectionId, completedAt, skippedCount, hive:{id,name,status,apiaryId}}]}`. Gespeichert wird er nach jedem erfolgreichen `useBatches`/`useBatch` für offene Sammel-Durchsichten (`DRAFT`/`IN_PROGRESS`), nur wenn die Gruppe leer ist. Nicht mehr offene oder nicht mehr gelistete fallen weg. Höchstens 50, die neuesten zuerst.
  - `hives:<apiaryId>` enthält `[{id, name, status, apiaryId, inspectionType}]` aus `GET /api/hives?apiaryId=` für dieselben ≤ 20 Stände und im selben 15-Minuten-Takt wie die Runden (`refreshRounds`) sowie beim Öffnen von „Sammel-Durchsicht anlegen“ und der Sammel-Durchsicht mit Netz.
  - Ein offline angelegter Befehl schreibt seine Basis sofort (`DRAFT`, Namen aus der Runde, `order` = Index, lokale Eintrags-`id` = `hiveId`).
- **Hooks ohne Netz bzw. bei wartender Gruppe:** `useBatches(apiaryId)` liefert offline die `batch:*` des Stands. `useBatch` und `useBatchCurrent` liefern `projectBatch(…)`, solange die Gruppe Einträge hat, auch mit Netz. `useHive` liefert in der Sammel-Durchsicht offline ein minimales `Hive` aus `hives:<apiaryId>`. Fehlt es, zeigt der Schritt „Formular ohne Netz nicht verfügbar“, und nur „Jetzt nicht“ und „Volk auslassen“ bleiben.
- **Seiten:**
  - Stand-Seite offline: Neben „Runde starten“ stehen die offenen Sammel-Durchsichten aus dem Schnappschuss (Fortsetzen, Entwurf starten) und „Sammel-Durchsicht“, wenn Runde und `hives:` gespeichert sind.
  - `batch-new`: Anlegen und Starten gehen offline in die Warteschlange.
  - `batch-inspect`: Alle Schritte gehen offline. Die Ansage lautet „<Volk> ohne Netz gespeichert“. „Geplante Durchsicht abschließen“ erscheint offline ohne Datum (neuer Text), wenn die Runde `openInspectionId` kennt.
  - Hat die Gruppe einen Konflikt, zeigt die Seite einen Hinweis mit Link auf `/queue`.
  - Löschen der Sammel-Durchsicht ist aus (mit Grund), solange ihre Gruppe Einträge hat.
- **„Neu laden“ bei 404** (mit Netz, Befund review-ux-1 aus a853): `404` beim Auslassen zeigt dasselbe Alert mit „Stand neu laden“ wie `400` (`notCurrent`).
- **Warteschlange `/queue`:**
  - Neue Arten mit eigenen Texten: „Sammel-Durchsicht anlegen“, „… starten“, „Jetzt nicht“, „Volk auslassen“, „Durchsicht (Sammel-Durchsicht)“. Bei Anlegen und Starten steht statt des Volks der Name der Sammel-Durchsicht.
  - „Verwerfen“ von `batch.create` verwirft alle Einträge der Gruppe und die Basis. Der Dialog nennt die Zahl der weiteren Schritte.
  - „Neu erfassen“ führt bei Befehlen einer Sammel-Durchsicht zur Sammel-Durchsicht.
- **Grenzen/Fristen** wie in 2g-i: 200 Einträge, Einträge 14 Tage, Schnappschüsse 7 Tage. Ausnahme: `batch:<id>` bleibt, solange seine Gruppe Einträge hat. Begründung: Ohne Basis ließe sich der lokale Fortschritt nicht zeigen, und die Einträge enden ohnehin nach 14 Tagen.
- **Doku:** README „Speichern“, „Ohne Netz“, „Sammel-Durchsicht“, Oberflächen-Tabelle, „Datenarten“ (Zeile Browser) und `/vos/records` `offline-queue` (Text um Sammel-Durchsicht und Völker-Liste ergänzen); `docs/browserpruefung.md`.
- **Browserprüfung** `web/e2e/flows/imkerei/sammel-offline.spec.ts`:
  - Mit Netz: Stand mit 3 Völkern öffnen (Runde und Völker gespeichert), dann `vos.offline(true)`.
  - Ohne Netz: Sammel-Durchsicht anlegen und starten, Volk 1 mit dem Formular speichern, Volk 2 „Jetzt nicht“, Volk 3 auslassen, Volk 2 speichern, Abschluss-Seite. Der Chip zeigt „6 warten“.
  - Mit Netz: `vos.offline(false)`. Der Chip verschwindet, die Sammel-Durchsicht ist am Stand nicht mehr offen, Volk 1 und Volk 2 haben eine Durchsicht.

## Nicht im Umfang
- Volles Formular am Volk ohne Netz (2g-ii-c) und Planen (2g-ii-d).
- Warnung beim Abmelden (2g-ii-e).
- Löschen, `PATCH` und `reorder` einer Sammel-Durchsicht ohne Netz.
- Eigene Futtersorten ohne Netz (die Fütterung zeigt den heutigen Hinweis „konnten nicht geladen werden“).
- Background Sync, Verschlüsselung (Entscheidung 2026-11-02), Änderungen im Modul-Backend, Kern-Migration.

## Akzeptanzkriterien
1. vitest, tabellengetrieben: `projectBatch` gibt dieselbe Reihenfolge, `current`, `skippedCount`, Status und Abschluss wie die Fälle in `store/batches_test.go`. Darunter: skip, inspect, Auslassen, letztes Volk, skip eines nicht aktuellen Volks ohne Wirkung, Auslassen eines erledigten Volks.
2. Ohne Netz legen Anlegen, start, Speichern, „Jetzt nicht“ und Auslassen je einen Befehl mit Gruppe `batch:<id>` und streng steigendem `createdAt` in IndexedDB. Die Seite zeigt den lokalen Fortschritt und am Ende „fertig“ (`fake-indexeddb`).
3. Mit Netz und wartenden Einträgen der Gruppe geht ein neuer Schritt in die Warteschlange, nicht direkt an den Server (Test: kein Request vor dem Abgleich, Reihenfolge der Requests stimmt).
4. Abgleich: `409`/`400`/`404` bei einem Befehl der Gruppe ergibt einen Konflikt. Alle späteren Befehle derselben Sammel-Durchsicht werden nicht gesendet, die anderer Gruppen und Völker schon. Alte Einträge ohne `group` verhalten sich wie in 2g-i.
5. Bei einem verlorenen Erfolg (Status `0` nach Annahme) schickt die Wiederholung dieselbe `id`/`actionId`, und der Fake-Server zählt jeden Schritt einmal.
6. Nach erfolgreichem Senden springt die Anzeige nicht zurück. Ist die Gruppe leer, kommt der Stand vom Server.
7. „Geplante Durchsicht abschließen“ ohne Netz legt nach `batch.inspect` ein `inspection.update` in dieselbe Gruppe.
8. „Verwerfen“ von `batch.create` entfernt alle Einträge der Gruppe und `batch:<id>`. „Verwerfen“ eines anderen Schritts entfernt nur ihn.
9. Mit Netz zeigt `404` beim Auslassen „Stand neu laden“, und der Knopf lädt `current` neu.
10. Schnappschüsse `batch:` und `hives:` enthalten nur die genannten Felder (Test über die gespeicherten Objekte). `prune` lässt `batch:<id>` mit wartender Gruppe stehen.
11. `save-only.test.ts`: Kein Schreibaufruf der Sammel-Durchsicht außer `DELETE` der ganzen Sammel-Durchsicht umgeht `lib/save.ts`. Neue Texte in `de.json` und `en.json`.
12. `./scripts/check` ist grün, die Browserprüfungen `imkerei/sammel-offline`, `imkerei/offline` und `imkerei/am-stand` sind grün.

## Sicherheit & Datenschutz
- Neu im Browser: Name der Sammel-Durchsicht (Freitext, bis 200 Zeichen), Völker-Namen, Status und Durchsicht-Art der Völker, Befehle der Sammel-Durchsicht (Beobachtungen und Notizen wie bei `batch.inspect`). Zweck und Fristen sind wie in 2g-i. Das Löschen bei Kontowechsel deckt alle Stores ab (`clearAll`). README und `/vos/records` werden ergänzt.
- Keine Koordinaten, kein Ort. Keine `id`/`actionId` in der Anzeige, in der Konsole oder in Meldungen.
- Rechte prüft nur der Server. Der Abgleich schickt wie bisher `X-Imkerei-Account` (`412` hält an). Ein Rechteentzug zeigt sich als Konflikt.
- Modulgrenzen: nur `web/imkerei` und die Doku, kein Kern, kein Backend.

## Bedienung
Der Assistent behält „Später“ (oben) und „Jetzt nicht“ je Volk. Ohne Netz sind die Knöpfe aktiv, und `useOfflineReason` nennt keinen Sperrgrund mehr, sondern den Hinweis „Ohne Netz – wird später übertragen“. Ansagen über `aria-live`, Ziele ≥ 48 px, Material-3-Tokens, alle Texte über i18n (de, en).

## Vorbild
Stockkarte (`BatchInspection`, Ablauf je Volk). Die Projektion „Basis plus wartende Befehle“ ist das übliche Muster lokaler Outboxen (optimistische Anzeige). Wir übernehmen nur die Store-Regeln und keinen Sync-Code.

## Später
- 2g-ii-c: volles Durchsicht-Formular und Schnellkontrolle am Volk ohne Netz. 2g-ii-d: Planen ohne Netz. 2g-ii-e: Warnung beim Abmelden bzw. Kontowechsel.
- Eigene Futtersorten als Schnappschuss. Löschen einer Sammel-Durchsicht ohne Netz.
