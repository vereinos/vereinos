# Imkerei 2g-ii-c-ii-b-ii: geplante Durchsicht ohne Netz erfassen, Planungsnotizen offline, `plan:` nach dem Abgleich

## Ziel
Am Stand sieht die Imkerin ohne Netz ihre offenen Planungen (2g-ii-d), kann sie aber nicht „Erfassen“, und Notizen einer Planung gibt es auf dem Gerät nicht. Nach diesem Job erfasst sie eine geplante Durchsicht ohne Netz im gewohnten Formular (mit der Planungsnotiz vorbelegt) und plant auch ohne Netz mit Notiz. Ist die Planung inzwischen erledigt, abgesagt oder anderswo geändert, wird nichts still überschrieben oder verworfen: `/queue` zeigt den Konflikt, „Neu erfassen“ rettet die Eingabe.

## Umfang
Annahmen (bewusst festgelegt):
- **Neue Art `plan.record`** = `PATCH /api/inspections/{id}` mit vollem Formular-Inhalt, `ifOpen: true` und, wenn bekannt, `ifUpdatedAt`. Eigene Art statt `inspection.update`, damit `isEdit` und „Meine Änderung anwenden“ unberührt bleiben. Gruppe = Volk (wie `plan.*`), also nach eigenem `plan.create`/`plan.reschedule`.
- **`ifUpdatedAt`** kommt aus `plan:`. Es entfällt (nur `ifOpen`), wenn für die Planung noch ein eigener `plan.create` oder `plan.reschedule` wartet – sonst scheiterte sie an der eigenen Änderung.
- **Erfassen ohne Netz nur**, wenn (a) die Planung in `plan:` mit `updatedAt` liegt und weder Beobachtungen noch Aktionen hat (sonst fehlten sie im Formular und würden ersetzt), oder (b) sie aus einem eigenen wartenden `plan.create` stammt. Alte `plan:` ohne `updatedAt` zählen nicht. Steht ein `plan.*`/`plan.record` der Planung im Konflikt, ist Erfassen gesperrt (Link `/queue`).
- `plan:` behält Felder `{id, hiveId, date, isAllDay, notes, updatedAt, extra}` (`extra` = hat Beobachtungen/Aktionen), weiter höchstens 100 je Stand, 7 Tage. Keine IndexedDB-Version, keine Migration.
- Die neue Datenart (Planungsnotizen in `plan:`, `plan.create` und `plan.record`) wird im bestehenden Eintrag `offline-queue` von `/vos/records` ergänzt (gleicher Speicherort, gleiche Fristen), kein zweiter Eintrag.

Backend (`modules/imkerei/internal/api/inspections.go`, keine Migration):
- `inspectionPatch.change`: Ist bei `ifOpen` die Durchsicht nicht mehr geplant, gilt der Patch nur dann als Wiederholung (`200` ohne Schreiben), wenn `store.SameInspection(was, dst)`; sonst `409 inspection is no longer planned`. Heute reicht gleicher Status/Datum – eine anderswo mit gleichem Datum erledigte Durchsicht würde die Offline-Erfassung still schlucken. Bestehende Fälle (Absagen wiederholt → `200`) bleiben gleich.

Oberfläche (`web/imkerei`):
- `lib/save.ts`: `planRecordCommand(id, input, ifUpdatedAt?)`, Art in `QUEUE_KINDS`. `PlanDialog` (`components/planning.tsx`) sendet Notizen auch ohne Netz über die Warteschlange (`withNotes` immer, Kommentar „no notes of plans on the device“ entfällt).
- `lib/offline.ts` `savePlans`: Felder wie oben. `lib/plan-local.ts`: Notizen aus `plan.create`/`reschedule` übernehmen; `plan.record` mit Status `SCHEDULED`/`OVERDUE` setzt Datum/Notiz, sonst entfernt es die Planung (bei Konflikt bleibt sie mit Marke).
- `lib/insp-local.ts`: `localInspection(id)` findet auch Planungen (aus `plan:` bzw. wartendem `plan.create`) mit darübergelegtem `plan.record`; Ergebnis trägt `planned: true` und, wenn erlaubt, `recordable: true`. `localInspections(hiveId)` listet erfasste (`COMPLETED`) wartende `plan.record` mit.
- `lib/queue.ts`: `replaceOrAdd` ersetzt auch den `body` eines wartenden `plan.record` derselben Durchsicht (Vorbedingungen bleiben); Konflikt → `'conflict'`.
- `lib/sync.ts` / `insp-local`: nach erfolgreichem `plan.*`/`plan.record` sofort `plan:` nachziehen (`followPlan`, wie `followUpdate`, `updatedAt` aus der Antwort). Nach dem Lauf `keepPlans(apiaryId)` je betroffenem Stand, nur mit Netz, unter `ownStore` und nur bei `editHives` laut gespeicherter Rolle (wie `useKeepable`).
- `components/planning.tsx` `PlanRow`: „Erfassen“ ohne Netz bei `recordable` (Link `/inspections/:id/edit`), sonst wie bisher.
- `pages/inspection-form.tsx` **nur `InspectionEditPage`**: bei `planned` offline über `save.send(..., planRecordCommand, …)` mit Ziel `{hiveId, hiveName, apiaryName}`, Gruppe Volk; erneutes Speichern über `replaceOrAdd`. `InspectionForm` selbst bleibt unverändert (Behandlungen: paralleler Job).
- `pages/queue.tsx`: Bezeichnung für `plan.record`; `409` „Die Planung wurde inzwischen erledigt, abgesagt oder geändert“, `404` wie `plan.*`; „Neu erfassen“ wie bei `inspection.create` (vorbelegtes Formular mit `{from}`, neue Kennung, alter Eintrag wird verworfen).
- i18n (de, en); Doku: README „Ohne Netz“ und Datenarten, `/vos/records` (`vos.go`, `vos_test.go`), `docs/browserpruefung.md`.
- Browserprüfung `web/e2e/flows/imkerei/planung-offline.spec.ts`, neuer Ablauf 3: mit Netz Planung mit Notiz anlegen, Stand öffnen, offline; Volk → „Erfassen“ (Notiz vorbelegt), Status erledigt, speichern; offline neu planen mit Notiz; online: Server hat die erledigte Durchsicht und die neue Planung mit Notiz, Stand zeigt sie ohne Neuladen. Ablauf 4: offline erfassen, im zweiten Kontext dieselbe Planung erledigen, online → `/queue` zeigt Konflikt, „Neu erfassen“ legt eine zweite Durchsicht an.

## Nicht im Umfang
- Durchsicht ohne Netz löschen (c-ii-b-iii). Karte, Stand-Liste, Behandlungs-Teile des Formulars (parallele Jobs).
- „Meine Änderung anwenden“ für `plan.record`; Vorschlag/Häufigkeit offline; Abschluss geplanter Durchsichten in der Runde (`openInspectionId`) mit `ifOpen`.
- Kern- und Modul-Migration (0012 bleibt ungenutzt), Verschlüsselung (Entscheidung 2026-11-02).

## Akzeptanzkriterien
1. Go-Tabellentest `PATCH` mit `ifOpen`: anderswo mit gleichem Datum, aber anderem Inhalt erledigt → `409`, nichts gespeichert; eigene Wiederholung (gleicher Inhalt) → `200` ohne neues `updatedAt`; Absagen wiederholt → `200`; mit `ifOpen`+`ifUpdatedAt` und geänderter Planung → `409`; fremdes Volk → `404` vor `409`.
2. vitest `savePlans`/`plan-local`: `notes`, `updatedAt`, `extra` gespeichert, nichts ohne `ownStore`; Notiz aus wartendem `plan.create`; `plan.record` erledigt entfernt die Planung, im Konflikt bleibt sie.
3. vitest `localInspection`: Planung mit `updatedAt` ohne `extra` → `recordable`; ohne `updatedAt`, mit `extra` oder mit Konflikt → nicht; eigener wartender `plan.create` → `recordable`.
4. vitest (offline, `fake-indexeddb`): „Erfassen“ → Formular mit Notiz → Speichern legt genau einen `plan.record` mit `ifOpen: true` und `ifUpdatedAt` an, kein Request; bei wartendem eigenem `plan.reschedule` ohne `ifUpdatedAt`; zweites Speichern ersetzt den `body`.
5. vitest: `PlanDialog` offline mit Notiz legt `plan.create` mit `notes` an; `OfflinePlanned` zeigt die Notiz.
6. vitest `sync`: nach erfolgreichem `plan.create`/`plan.record` ist `plan:` nachgezogen und `keepPlans` für den Stand aufgerufen; ohne `editHives` oder fremdes Konto nicht.
7. vitest `/queue`: `plan.record` mit `409`/`404` zeigt Text; „Neu erfassen“ öffnet vorbelegtes Formular, sendet neue Kennung, verwirft den alten Eintrag.
8. i18n-Tests, `no-fixed-colors`, `save-only.test.ts`, `vos_test.go` grün; `./scripts/check` grün; Browserprüfungen `imkerei/planung-offline` (mit Ablauf 3 und 4), `planung`, `bearbeiten-offline`, `volk-offline`, `offline` grün.

## Sicherheit & Datenschutz
- Neue Datenart im Browser: Notizen offener Planungen (Freitext, kann Personen nennen) in `plan:` und wartenden Befehlen. Freigegeben durch Entscheidung 2026-11-03 (Variante A). Nur bei `editHives`, unter `ownStore`/`X-Imkerei-Account`; 7 Tage (Schnappschuss) bzw. 14 Tage (Befehl), `clearAll` beim Kontowechsel. README und `/vos/records` nennen sie.
- Rechte prüft der Server vor `ifOpen`/`ifUpdatedAt`. Kein stilles Überschreiben/Schlucken: Wiederholung nur bei gleichem Inhalt. Restrisiko: Wartet ein eigenes `plan.reschedule`, geht `plan.record` nur mit `ifOpen` (eine Notiz-Änderung anderswo im selben Zeitfenster würde ersetzt) – im README genannt.
- Keine Notizen oder IDs in Logs/Konsole/Fehlertexten. Modulgrenzen: `modules/imkerei`, `web/imkerei`, `web/e2e`, Doku.

## Bedienung
Kein neuer Assistent. Ohne Netz bleibt „Speichern“ aktiv mit „Ohne Netz – wird später übertragen“; Ansagen über `role="status"`; Marken als Text; Ziele ≥ 48 px; Material-3-Tokens; alle Texte über i18n (de, en).

## Vorbild
Outbox-Muster aus c-ii-a/b-i (`replaceOrAdd`, `followUpdate`); Vorbedingung wie HTTP `If-Unmodified-Since` als Body-Feld mit `409`.

## Später
- „Meine Änderung anwenden“ für `plan.record`; `ifUpdatedAt` nach eigenem `plan.reschedule` im Abgleich nachziehen statt weglassen.
- Abschluss geplanter Durchsichten in der Runde und Sammel-Durchsicht mit `ifOpen`/Inhaltsvergleich.
- Planungen mit Beobachtungen/Aktionen offline erfassen.
