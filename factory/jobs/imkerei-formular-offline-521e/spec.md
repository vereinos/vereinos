# Imkerei 2g-ii-c-i: Durchsicht mit vollem Formular und Schnellkontrolle am Volk ohne Netz

## Ziel
Am Stand gibt es oft kein Netz (Entscheidung 2026-11-02). Heute gehen ohne Netz nur die Runde und die Sammel-Durchsicht. Die Seite eines Volks, „Durchsicht anlegen“ mit dem vollen Formular und die Schnellkontrolle am Volk laden nicht oder sind gesperrt. Nach diesem Job öffnet die Imkerin ein Volk auch ohne Netz, legt dort eine Durchsicht mit dem vollen Formular an (mit Aktionen) oder macht eine Schnellkontrolle. Beides wartet in der Warteschlange aus 2g-i und geht hinaus, sobald wieder Netz da ist. Bearbeiten bestehender Durchsichten folgt in c-ii.

## Umfang
Annahmen (bewusst festgelegt):
- **Keine neuen Datenarten.** Das Formular braucht vom Volk nur `id`, `name`, `status`, `apiaryId` und `inspectionType`. Genau das hält `hives:<apiaryId>` schon (2g-ii-b). Zargen und Rähmchenmaße braucht es nicht: Die Aktion „Rähmchen“ ändert die Brutzargen auf dem Server. Behandlungen sind nicht Teil des Formulars (eigene Seite mit Lager und Charge), also gibt es hier nichts wegzulassen.
- **Eigene Futtersorten** kommen offline nicht (wie in der Sammel-Durchsicht): Die Fütterung zeigt den heutigen Hinweis „konnten nicht geladen werden“, die eingebauten Sorten und „Andere“ (Freitext) gehen. Ein Schnappschuss der Sorten-Namen kommt in c-ii.
- Eine offline angelegte Durchsicht hat noch keine Detailseite. Nach dem Speichern geht es deshalb zur Volk-Seite, nicht zu `/inspections/<id>`.
- Status „Geplant“ im Formular bleibt wählbar: Das ist derselbe `POST` mit derselben `id`, also kein eigenes Planen (2g-ii-d).

Bauen (nur `web/imkerei` und Doku):
- `lib/offline.ts`: `offlineHiveById(id, now)` sucht das Volk in allen frischen `hives:*` (höchstens 20) und gibt dasselbe minimale `Hive` wie `offlineHive` zurück, mit dem nur im Client vorhandenen Feld `offlineAt` (Zeit des Schnappschusses, in `types`). `isOfflineData` erkennt es.
- `api/hooks.ts`: `useFormHive(id, apiaryId?)` greift ohne `apiaryId` auf `offlineHiveById` zurück (Schlüssel bleibt `keys.formHive`). So landet nie ein minimales Volk unter `keys.hive`, das Bearbeiten, Zargen oder Ableger lesen.
- `pages/apiary-detail.tsx`:
  - Offline zeigt die Stand-Seite unter den Knöpfen die Völker aus `hives:<apiaryId>` (Name, Status-Badge, Link auf `/hives/:id`). Das gilt nur bei `editHives(role)` und `a.offline.hives`.
  - Mit Netz ruft die Seite bei `editHives(role)` `useKeepHives(a.id)` auf, damit der Schnappschuss frisch ist, wenn man den Stand vorher geöffnet hat.
- `pages/hive-detail.tsx` nutzt `useFormHive(id)`. Hat das Volk `offlineAt`, zeigt die Seite eine eigene schlanke Ansicht:
  - Brotkrumen (Stand, Volk), Status-Badge und `SnapshotHint`.
  - Bei `editHives(role)` die Knöpfe „Durchsicht anlegen“ und „Schnellkontrolle“.
  - Die Zahl der wartenden Einträge dieses Volks (`hiveId`) mit Link auf `/queue`.
  - Der Hinweis „Weitere Angaben zum Volk gibt es nur mit Netz“.
  - Bewertung, Zargen, Durchsichten, Aktionen, Planung, Abstammung, Ableger, Bearbeiten und Archivieren fehlen.
- Schnellkontrolle am Volk: `QuickCheckButton` bekommt auf der Volk-Seite immer `apiaryName` (offline aus dem Schnappschuss). Damit wartet sie ohne Netz oder bei Status `0` in der Warteschlange. Die Seite sagt dann „Schnellkontrolle für <Volk> ohne Netz gespeichert“ (`aria-live`, Text wie in der Runde).
- `pages/inspection-form.tsx`, `InspectionCreatePage`:
  - Die Seite nutzt `useFormHive(hiveId)` und `InspectionForm` mit `queue`.
  - `save.send` bekommt das Ziel `{hiveId, hiveName, apiaryName}` (ohne `group`, wie in der Runde: Gruppe ist das Volk).
  - Ist das Ergebnis `queued`, geht es zu `/hives/:id` mit Router-State, und die Seite meldet „Durchsicht für <Volk> ohne Netz gespeichert – wird später übertragen“ (`role="status"`). Sonst geht es wie heute zur Detailseite.
  - Die `id` bleibt bei einem neuen Versuch gleich (`Commands`).
- `InspectionEditPage` bleibt ohne Netz gesperrt wie heute (c-ii).
- Doku:
  - README: Oberflächen-Tabelle (Volk, Durchsicht anlegen) und „Ohne Netz“ („`GET /api/hives/{id}` liefert … auf der Volk-Seite und im Formular aus `hives:*`“). Dazu die Datenarten-Zeile Browser und der Text von `offline-queue` in `/vos/records`: Durchsicht am Volk mit Aktionen.
  - `docs/browserpruefung.md`.
- Browserprüfung `web/e2e/flows/imkerei/volk-offline.spec.ts`:
  - Mit Netz: einen Stand mit 2 Völkern öffnen, dann `vos.offline(true)`.
  - Ohne Netz: Stand-Seite, Volk 1 öffnen, „Durchsicht anlegen“ mit Notiz und einer Fütterung (eingebaute Sorte) speichern. Die Volk-Seite zeigt die Ansage. Danach Schnellkontrolle an Volk 1. Der Chip zeigt „2 warten“.
  - Mit Netz: `vos.offline(false)`. Der Chip verschwindet, und Volk 1 zeigt die Durchsicht mit der Fütterung und die Schnellkontrolle.

## Nicht im Umfang
- Bearbeiten einer bestehenden Durchsicht ohne Netz und ihre Konflikte (c-ii).
- Schnappschuss der eigenen Futtersorten (c-ii).
- Planen ohne Netz (2g-ii-d), Behandlungen und Lager ohne Netz.
- Änderungen im Modul-Backend, Kern-Migration, neue IndexedDB-Version und Verschlüsselung (Entscheidung 2026-11-02).

## Akzeptanzkriterien
1. vitest: `offlineHiveById` findet ein Volk aus einem beliebigen `hives:*`. Es gibt `null` bei unbekanntem Volk oder Schnappschuss älter als 7 Tage. Das Ergebnis hat nur die fünf Felder plus leere Bewertung und `offlineAt`.
2. vitest (`fake-indexeddb`, offline): Volk-Seite aus dem Schnappschuss mit Name, Status, beiden Knöpfen und Hinweis, aber ohne Durchsicht-Liste, Zargen und Bearbeiten. Ohne `editHives` gibt es keine Knöpfe. Für ein unbekanntes Volk erscheint die Fehleransicht.
3. vitest: Offline legt „Durchsicht anlegen“ genau einen `inspection.create` mit `hiveId`, Aktionen im Body und Label `{hiveName, apiaryName}` in die Warteschlange. Es gibt keinen Request. Die Seite landet auf `/hives/:id` mit der Ansage.
4. vitest: Mit Netz und Status `0` landet derselbe Befehl (gleiche `id`) in der Warteschlange. Mit Netz und `201` geht es wie heute zur Detailseite.
5. vitest: Die Schnellkontrolle auf der Volk-Seite legt offline einen `quickCheck.create` an und sagt das an.
6. vitest: Offline zeigt die Fütterung den Hinweis zu eigenen Futtersorten, und eine eingebaute Sorte lässt sich speichern.
7. vitest: Ein minimales Volk steht nie unter `keys.hive` (Bearbeiten-Seite offline zeigt weiterhin die Fehleransicht, nicht ein leeres Formular).
8. vitest: Offline listet die Stand-Seite die Völker aus `hives:<apiaryId>` mit Links. Ohne Schnappschuss oder ohne `editHives` erscheint keine Liste.
9. Neue Texte in `de.json` und `en.json` (i18n-Test grün), `no-fixed-colors` grün, `save-only.test.ts` grün.
10. `./scripts/check` ist grün. Die Browserprüfungen `imkerei/volk-offline`, `imkerei/offline`, `imkerei/sammel-offline` und `imkerei/am-stand` sind grün.

## Sicherheit & Datenschutz
- Es gibt keine neue Datenart im Browser. Neu ist nur, dass Befehle `inspection.create` auch aus dem vollen Formular kommen, mit Notizen und Aktionen (Futtermenge, Rähmchen, Pflege, Statuswechsel, Notiz). Das ist derselbe Inhalt wie bei `batch.inspect`. Zweck, Fristen (Einträge 14 Tage, Schnappschüsse 7 Tage) und das Löschen bei Kontowechsel (`clearAll`, Gate aus 2g-ii-e) bleiben unverändert. README und `/vos/records` werden ergänzt.
- Schnappschüsse schreibt `useKeepHives` nur unter `ownStore` und mit `X-Imkerei-Account` (wie 2g-ii-e). Es gibt keine Koordinaten, keinen Ort und keine Notizen im Schnappschuss.
- Rechte prüft nur der Server. Die Rolle aus dem Schnappschuss steuert nur die Knöpfe. Ein Rechteentzug zeigt sich beim Abgleich als Konflikt.
- Keine `id` in der Anzeige oder in der Konsole. Modulgrenzen: nur `web/imkerei` und Doku.

## Bedienung
Kein neuer Assistent. Ohne Netz bleibt „Speichern“ aktiv, und `useOfflineReason({queue})` zeigt „Ohne Netz – wird später übertragen“. „Abbrechen“ führt zur Volk-Seite. Ansagen gehen über `role="status"`/`aria-live`, die Ziele sind mindestens 48 px groß, es gelten die Material-3-Tokens, und alle Texte gehen über i18n (de, en).

## Vorbild
Stockkarte (`create-inspection.tsx`, Formular unverändert). Die Volk-Seite ohne Netz folgt dem eigenen Muster der Stand-Seite aus 2g-i: Name, Hinweis „Stand vom …“, nur die Schritte, die offline gehen.

## Später
- **c-ii:** Bearbeiten einer Durchsicht ohne Netz. Dafür braucht es einen Schnappschuss der Durchsicht, also Notizen im Browser, und das muss abgewogen werden. Konflikte erkennen braucht eine Vorbedingung im Backend: `PATCH` mit dem `updatedAt` der Basis, und der Server antwortet `409`, wenn sich die Durchsicht inzwischen geändert hat. In `/queue` steht dann „Inzwischen geändert“ mit „Neu erfassen“.
- c-ii: Schnappschuss der Namen und Formen der eigenen Futtersorten.
- „Neu erfassen“ in `/queue` könnte bei Durchsichten aus dem vollen Formular zum Formular statt zur Runde führen.
