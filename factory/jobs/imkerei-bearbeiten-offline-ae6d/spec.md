# Imkerei 2g-ii-c-ii-a: bestehende Durchsicht ohne Netz ansehen und bearbeiten, Konflikte sichtbar

## Ziel
Am Stand gibt es oft kein Netz. Seit c-i und d legt die Imkerin dort Durchsichten an und plant sie, aber eine schon gespeicherte Durchsicht kann sie ohne Netz weder öffnen noch korrigieren. Nach diesem Job öffnet und bearbeitet sie die letzten Durchsichten eines Volks ohne Netz (mit Notizen, Aktionen und eigenen Futtersorten, Entscheidung 2026-11-03 Variante A). Hat inzwischen jemand anderes dieselbe Durchsicht geändert, überschreibt der Abgleich nichts still: `/queue` zeigt den Konflikt mit der Wahl „Server-Stand übernehmen“ oder „Meine Änderung anwenden“.

## Umfang
Annahmen (bewusst festgelegt):
- **Vorbedingung über `updatedAt`, keine Version-Spalte:** `updated_at` hat Millisekunden, also ist keine Migration nötig. `markOverdue` setzt `updated_at` nicht. Das ist richtig so, denn es ist keine Änderung durch einen Menschen.
- **Wiederholung ist kein Konflikt** (Muster aus 2g-ii-a/d): Passt `ifUpdatedAt` nicht, ergibt der Patch aber genau den gespeicherten Stand, antwortet der Server `200` ohne Schreiben. So verursacht eine verlorene Antwort keinen Schein-Konflikt.
- **Anzahl und Frist:** Gespeichert werden je Volk die **3 neuesten** abgeschlossenen Durchsichten (`COMPLETED`) der letzten 90 Tage, höchstens 300 je Stand. Begründung: Korrigiert wird fast immer die letzte Durchsicht. Bei einem Takt von 7 bis 14 Tagen in der Saison decken 3 Stück die letzten Wochen ab, und es bleibt wenig Notiz-Text. Die Frist ist **7 Tage** wie bei allen Schnappschüssen (`SNAPSHOT_MAX_AGE_MS`), Einträge bleiben 14 Tage. Kürzer ginge nicht, weil der Schnappschuss eine Woche ohne Netz tragen soll.
- Der Schnappschuss enthält keine Verfasser-Namen (`createdByUserName` der Durchsicht und der Aktionen fallen weg).
- Ein erneutes Bearbeiten ohne Netz **ersetzt** den wartenden `inspection.update` derselben Durchsicht, statt einen zweiten PATCH anzulegen. Ein zweiter PATCH mit derselben Basis würde sonst an der eigenen ersten Änderung scheitern.

Backend (`modules/imkerei/internal/api/inspections.go`, `store/inspections.go`, `store/actions.go`; keine Migration):
- `inspectionJSON` (Liste und Detail) bekommt `updatedAt`. Die Antwort auf `PATCH` bekommt ebenfalls `updatedAt`.
- `PATCH /api/inspections/{id}` nimmt optional `"ifUpdatedAt": "<Zeit>"`. Die Rechte werden zuerst geprüft (`404`/`403`). Ist die Zeit ungültig, antwortet der Server `400`. Weicht sie vom gespeicherten Wert ab, gibt es zwei Fälle:
  - Der Patch ändert nichts (Felder, Beobachtungen, Bewertung, Aktionen nach `sameAction`): `200` ohne Schreiben.
  - Sonst: `409 {"error":"inspection has changed"}`, und es wird nichts gespeichert.
  - Die Felder `ifUpdatedAt` und `ifOpen` lassen sich kombinieren. `ifUpdatedAt` im `POST` ist ein `400`.
- `PUT`/`DELETE /api/actions/{id}` für eine Aktion mit `inspection_id` setzen auch `inspections.updated_at`. Sonst bliebe eine Änderung über die Aktionsliste unsichtbar.

Oberfläche (`web/imkerei`):
- `lib/save.ts`: `updateInspectionCommand(id, input, ifUpdatedAt)`. Die Bearbeiten-Seite sendet `ifUpdatedAt` immer, auch mit Netz. Mit Netz zeigt ein `409` den vorhandenen Text `error.conflict`.
- `lib/offline.ts`:
  - `inspKey(apiaryId)` = `insp:<apiaryId>`, `saveInspections` (Regeln wie oben, nur unter `ownStore`, ohne Verfasser).
  - `feedKey(apiaryId)` = `feed:<apiaryId>` mit der Liste `UserFeedType` einschließlich der archivierten. Archivierte braucht es, damit alte Fütterungen lesbar bleiben.
  - Beide entstehen in `refreshRounds` und in `useKeepHives`, nur bei `editHives`, mit `X-Imkerei-Account`. `saveApiaries` entfernt sie bei Ständen, die nicht mehr gelistet sind.
- `lib/insp-local.ts`: `localInspection(id, now)` legt den neuesten wartenden `inspection.update` über den Schnappschuss. Das Ergebnis trägt `offlineAt` und `pending` bzw. `conflict`. Ohne Schnappschuss ist es `null`. `localInspections(hiveId, now)` liefert die Liste je Volk.
- Ersetzen in der Warteschlange: `replaceOrAdd` in `lib/queue.ts`, unter `withSyncLock`.
  - Wartet schon ein `inspection.update` derselben Durchsicht mit Zustand `waiting`, wird nur sein `body` ersetzt. Die alte `ifUpdatedAt` bleibt.
  - Steht er im Zustand `conflict`, ist die Bearbeiten-Seite gesperrt, mit Link auf `/queue`.
- Nach einem erfolgreichen `inspection.update` (mit Netz oder beim Abgleich) wird die Durchsicht in `insp:` mit dem neuen `updatedAt` nachgezogen.
- `api/hooks.ts`:
  - `useInspection` greift ohne Netz oder bei Status `0` auf `localInspection` zurück, unter einem eigenen Schlüssel (wie `keys.formHive`).
  - `useFeedTypes` greift ohne Netz auf `feed:` zurück.
- Seiten:
  - `pages/hive-detail.tsx` (schlanke Offline-Ansicht): neuer Abschnitt „Letzte Durchsichten“ aus `localInspections`, mit Links.
  - `pages/inspection-detail.tsx` offline: Inhalt mit `SnapshotHint` und den Marken „wartet“/„Konflikt“, „Bearbeiten“ bei `editHives`. „Löschen“ und Verfasser fehlen.
  - `InspectionEditPage` offline: Volk über `useFormHive`, Rolle und Stand-Name über `offlineApiary`. Mit `queue` und dem Ziel `{hiveId, hiveName, apiaryName}`. Ist das Ergebnis `queued`, geht es zur Detailseite und die Seite meldet „Änderung ohne Netz gespeichert – wird später übertragen“.
- `pages/queue.tsx` bei `inspection.update`:
  - Bei `409` erscheint „Die Durchsicht wurde inzwischen anderswo geändert“, bei `404` „gibt es nicht mehr“.
  - „Server-Stand übernehmen“ verwirft den Eintrag und lädt `insp:` neu.
  - „Meine Änderung anwenden“ geht nur mit Netz. Ein `GET` holt den aktuellen Stand. Ein Dialog nennt die Felder, in denen sich die eigene Änderung vom Server-Stand unterscheidet (nur Bezeichnungen: Datum, Notizen, Beobachtungen, Wetter, Aktionen). Bestätigen setzt `ifUpdatedAt` auf den aktuellen Wert und ruft `sendAgain`.
- `lib/sync.ts`: Fehler aus `factory/backlog.md` beheben. `syncNow({force:true})` während eines laufenden Laufs merkt einen weiteren Lauf vor, und zwar **mit** `force`. Das ist klein und nötig für „Meine Änderung anwenden“.
- Doku:
  - README: „Ohne Netz“ und die Datenarten im Browser.
  - `/vos/records` `offline-queue` in `api/vos.go` und `vos_test.go`: Zweck „bestehende Durchsichten ansehen und bearbeiten“. Kategorien: die letzten 3 Durchsichten je Volk aus 90 Tagen mit Notizen, Beobachtungen und Aktionen, ohne Verfasser, sowie eigene Futtersorten. Der Satz „ohne … Notizen“ bei den Schnappschüssen wird angepasst.
  - `docs/browserpruefung.md`.
- Browserprüfung `web/e2e/flows/imkerei/bearbeiten-offline.spec.ts`:
  - Ablauf 1: Mit Netz ein Volk mit Durchsicht (Notiz, Fütterung mit eigener Futtersorte) anlegen und den Stand öffnen. Dann `vos.offline(true)`. Ohne Netz Volk, Durchsicht und „Bearbeiten“ öffnen, Notiz ändern und speichern (Ansage, Chip „1 wartet“). Ein zweites Mal ändern, der Chip zeigt weiterhin „1 wartet“. Mit Netz zeigt der Server die zweite Notiz, die Futtersorte ist unverändert.
  - Ablauf 2: Offline ändern, im zweiten Kontext mit Netz dieselbe Durchsicht ändern, dann online gehen. `/queue` zeigt den Konflikt. „Meine Änderung anwenden“ führt dazu, dass der Server die eigene Notiz zeigt.

## Nicht im Umfang
- Noch wartende **eigene neue** Durchsichten (`inspection.create`) ansehen oder bearbeiten.
- Geplante Durchsicht ohne Netz erfassen, Planungsnotizen offline.
- Durchsicht ohne Netz löschen, Aktionen über `/api/actions` ohne Netz.
- Kern-Migration, Modul-Migration, neue IndexedDB-Version, Verschlüsselung (Entscheidung 2026-11-02).

## Akzeptanzkriterien
1. Go-Tabellentest `PATCH` mit `ifUpdatedAt`:
   - Bei passender Zeit wird geändert, und `updatedAt` ist neu.
   - Bei abweichender Zeit und echter Änderung kommt `409`, und die Durchsicht samt Aktionen bleibt unverändert.
   - Wird dieselbe Anfrage nach Erfolg wiederholt, kommt `200` ohne neues `updatedAt`.
   - Ein fremdes Volk gibt `404` vor dem `409`. Eine ungültige Zeit und `ifUpdatedAt` im `POST` geben `400`. Ohne das Feld ist das Verhalten wie heute.
2. Go-Test: Ein `PUT` und ein `DELETE` einer Aktion einer Durchsicht ändern deren `updatedAt`. Ein danach gesendeter PATCH mit alter Basis gibt `409`. `markOverdue` ändert `updatedAt` nicht.
3. vitest `saveInspections`: höchstens 3 je Volk, nur `COMPLETED`, keine `createdByUserName`, nichts ohne `ownStore`. Nach 7 Tagen ergibt `localInspection` `null`. `saveApiaries` räumt `insp:`/`feed:` auf.
4. vitest (offline, `fake-indexeddb`): Volk-Seite listet die letzten Durchsichten. Die Detailseite zeigt Notiz und Aktionen ohne „Löschen“. Ohne `editHives` gibt es kein „Bearbeiten“.
5. vitest: Offline legt Bearbeiten genau einen `inspection.update` mit `ifUpdatedAt` der Basis an, ohne Request. Ein zweites Bearbeiten ersetzt dessen `body` und behält `ifUpdatedAt`. Ist der Eintrag im Konflikt, ist Bearbeiten gesperrt.
6. vitest: Die Fütterung zeigt offline die eigenen Futtersorten aus `feed:` (auch eine archivierte in einer bestehenden Aktion).
7. vitest `/queue`: `409` zeigt Text und beide Knöpfe. „Server-Stand übernehmen“ entfernt den Eintrag. „Meine Änderung anwenden“ zeigt die abweichenden Felder und sendet mit dem neuen `ifUpdatedAt`. Ohne Netz ist der Knopf gesperrt.
8. vitest `sync`: `syncNow({force:true})` während eines Laufs startet danach einen Lauf, der Wartezeiten übergeht.
9. i18n-Tests (de, en), `no-fixed-colors`, `save-only.test.ts` und `vos_test.go` sind grün.
10. `./scripts/check` ist grün. Die Browserprüfungen `imkerei/bearbeiten-offline`, `volk-offline`, `planung-offline`, `offline` und `grundablauf` sind grün.

## Sicherheit & Datenschutz
- **Neue Datenart im Browser:** Inhalte der letzten 3 Durchsichten je Volk mit Notizen. Notizen sind Freitext und können Personen nennen. Freigegeben ist das durch die Entscheidung des Maintainers 2026-11-03 (Gerätesperre, geringes Risiko).
- Die Daten werden klein gehalten: 90 Tage, nur `COMPLETED`, keine Verfasser, keine Koordinaten, nur bei `editHives`, nur unter `ownStore` mit `X-Imkerei-Account`.
- Es gelten die bisherigen Fristen und Regeln: 7 Tage, `clearAll` beim Kontowechsel, Gate aus 2g-ii-e. README und `/vos/records` werden angepasst.
- Rechte prüft der Server, und zwar vor `ifUpdatedAt`. Wer keinen Zugang hat, erfährt also nicht, ob sich eine Durchsicht geändert hat. Kein stilles Überschreiben: Ein Überschreiben gibt es nur nach ausdrücklichem „Meine Änderung anwenden“ auf dem aktuellen Stand.
- Keine Notizen oder IDs in Logs oder Konsole. Fehlertexte nennen Felder, keine Werte.
- Modulgrenzen: nur `modules/imkerei`, `web/imkerei`, `web/e2e`, Doku.

## Bedienung
Es gibt keinen neuen Assistenten, daher entfallen „Später“ und „Jetzt nicht“. Der Dialog „Meine Änderung anwenden“ hat „Anwenden“ und „Abbrechen“. Ohne Netz bleibt „Speichern“ aktiv, mit „Ohne Netz – wird später übertragen“. Ansagen gehen über `role="status"`. Die Marken sind Text, nicht nur Farbe. Ziele sind mindestens 48 px groß, es gelten die Material-3-Tokens, und alle Texte gehen über i18n (de, en).

## Vorbild
- Stockkarte: Bearbeiten-Formular unverändert.
- Die Vorbedingung entspricht HTTP `If-Unmodified-Since` bzw. ETag/`412`, hier als Body-Feld und `409` wie `ifOpen`.
- Die lokale Projektion folgt `lib/plan-local.ts`.

## Später
- **c-ii-b:**
  - Wartende eigene neue Durchsichten ansehen und bearbeiten (Body des `inspection.create` ersetzen).
  - Geplante Durchsicht ohne Netz erfassen, mit Notizen der Planung im Schnappschuss `plan:`.
  - „Neu erfassen“ in `/queue` führt zum Formular.
- Durchsicht ohne Netz löschen.
- `plan:` nach dem Abgleich neu schreiben (Folgeeintrag aus dfdd).
