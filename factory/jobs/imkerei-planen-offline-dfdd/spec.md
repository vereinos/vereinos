# Imkerei 2g-ii-d: Durchsichten planen, verschieben und absagen ohne Netz

## Ziel
Am Stand gibt es oft kein Netz (Entscheidung 2026-11-02). Seit c-i öffnet die Imkerin Stand und Volk ohne Netz, aber die Planung fehlt dort: Sie sieht nicht, was „Überfällig“ oder „Heute“ dran ist, und „Planen“, „Verschieben“ und „Absagen“ sind gesperrt. Nach diesem Job zeigen Stand und Volk die offenen Planungen auch ohne Netz. Die drei Befehle warten in der Warteschlange und gehen hinaus, sobald wieder Netz da ist. Ist eine Durchsicht inzwischen erledigt, abgesagt oder gelöscht, erscheint das als Konflikt und wird nicht still überschrieben.

## Umfang
Annahmen (bewusst festgelegt):
- **Planen ist schon idempotent**: Es ist `POST /api/inspections` mit Client-`id` (Wiederholung `200`). **Verschieben und Absagen** setzen absolute Werte, eine Wiederholung ist also harmlos. Es fehlt aber eine Vorbedingung: Heute würde ein spätes `PATCH {status: CANCELLED}` eine inzwischen erledigte Durchsicht absagen, und Verschieben würde sie wieder auf `SCHEDULED` setzen. Deshalb gibt es minimal neu das Feld `ifOpen`. Den allgemeinen Abgleich über `updatedAt` bringt erst c-ii.
- Neuer Schnappschuss `plan:<apiaryId>` mit den offenen Planungen eines Standes, nur `{id, hiveId, date, isAllDay}`. **Keine Notizen** (Datensparsamkeit), offline erscheint also nur Volk und Termin. Erfasst werden höchstens 100 Planungen je Stand, die ältesten zuerst. Für die vorhandenen Schnappschüsse reicht das nicht: Die Runde kennt nur `openInspectionId` ohne Datum, die Völker-Liste kennt keine Termine.
- Die Tagesgrenze ist wie online der lokale Tag des Geräts (`dueBucket`, `today` aus `lib/schedule.ts`). Den Server-Status `OVERDUE` ignoriert die Anzeige. Die Zeitzone im Backend bleibt ein eigener Folgeeintrag.
- Ohne Netz startet „Planen“ beim Tag heute und zeigt den Hinweis „Ohne Netz kein Vorschlag“: Häufigkeit und letzte Durchsicht sind nicht im Schnappschuss. „Häufigkeit ändern“ und „Erfassen“ (die Bearbeiten-Seite) bleiben ohne Netz gesperrt.
- Planungsbefehle bekommen die Gruppe Volk, so wie die Einträge aus 2g-i. Damit bleibt die Reihenfolge „planen, dann absagen“ erhalten.

Backend (`modules/imkerei/internal/api/inspections.go`, `internal/store/inspections.go`; keine Migration):
- `PATCH /api/inspections/{id}` nimmt optional `"ifOpen": true`. Die Rechte prüft der Server zuerst wie heute (`404`/`403`).
- Ist der gespeicherte Status nicht `SCHEDULED` oder `OVERDUE`, gilt: Ändert der Patch `status`, `date` und `isAllDay` nicht, antwortet der Server `200` ohne Schreiben. Das ist der Fall, wenn ein wiederholtes Absagen auf eine schon abgesagte Durchsicht trifft. Sonst antwortet er `409` mit `{"error":"inspection is no longer planned"}`, und es wird nichts gespeichert.
- `ifOpen` in `POST` ist ein `400`.

Oberfläche (`web/imkerei`):
- `lib/save.ts`: neue Arten `plan.create` (derselbe `POST` wie heute), `plan.reschedule` und `plan.cancel` (`PATCH` mit `ifOpen: true`). Die drei kommen in `QUEUE_KINDS`, die IndexedDB-Version bleibt.
- `lib/api.ts`: `openOfApiary(apiaryId, account)` holt `overdue` und `status=SCHEDULED` ohne `endDate`, ohne doppelte Einträge. Bei Schnappschuss-Abrufen sendet es `X-Imkerei-Account` mit.
- `lib/offline.ts`:
  - `savePlans(apiaryId, list)` speichert nur die vier Felder und nur unter `ownStore`.
  - `refreshRounds` lädt die Planungen neben `hives:` mit.
  - `saveApiaries` entfernt auch `plan:` von Ständen, die nicht mehr gelistet sind.
- `lib/plan-local.ts`: `localPlans(apiaryId, now)` setzt den Schnappschuss und die wartenden `plan.*`-Einträge zusammen:
  - `create` fügt eine Planung hinzu, `reschedule` setzt das Datum, `cancel` entfernt sie.
  - Jede Planung trägt `pending` oder `conflict`. Ein Eintrag im Konflikt bleibt sichtbar.
  - Ohne Schnappschuss und ohne Einträge ist das Ergebnis `null`.
- `api/hooks.ts`:
  - `useKeepPlans(apiaryId)` läuft auf der Stand-Seite mit Netz bei `editHives`, wie `useKeepHives`.
  - Nach einem erfolgreichen `plan.*` mit Netz wird `plan:<apiaryId>` neu geschrieben.
- `components/planning.tsx`:
  - Plan-, Verschieben- und Absage-Dialog nutzen `useOfflineReason({queue})` und senden mit `OfflineTarget {hiveId, hiveName, apiaryName}`.
  - Ist das Ergebnis `queued`, schließt der Dialog und meldet „… ohne Netz gespeichert – wird später übertragen“ (`role="status"`).
  - Neue Bausteine `OfflineDue` (Stand: Überfällig/Heute) und `OfflinePlanned` (Volk: Überfällig/Heute/Später) auf Basis von `localPlans`. Volk-Namen kommen aus `hives:<apiaryId>`, archivierte und unbekannte Völker fehlen.
  - Ohne Netz hat eine Zeile kein „Erfassen“ und keinen Link auf `/inspections/:id`.
  - Bei `pending` zeigt die Zeile die Marke „wartet“, bei `conflict` „Konflikt“ mit Link auf `/queue`.
- `pages/apiary-detail.tsx` (offline) zeigt `OfflineDue`. `pages/hive-detail.tsx` zeigt in der schlanken Offline-Ansicht `OfflinePlanned` mit „Planen“.
- `pages/queue.tsx` und Locales:
  - Eigene Bezeichnungen der drei Arten.
  - Grund bei `plan.reschedule`/`plan.cancel`: Status `409` heißt „Durchsicht ist inzwischen erledigt oder abgesagt“, `404` heißt „Durchsicht gibt es nicht mehr“.
  - „Neu erfassen“ führt zum Volk.
- Doku: README (Ohne Netz, Datenarten Browser), `/vos/records` `offline-queue` (Zweck und Kategorien: Planungen mit Termin, ohne Notizen), `docs/browserpruefung.md`.
- Browserprüfung `web/e2e/flows/imkerei/planung-offline.spec.ts`:
  - Mit Netz: Stand mit 2 Völkern anlegen. Für Volk 1 heute planen, für Volk 2 morgen planen. Stand öffnen, dann `vos.offline(true)`.
  - Ohne Netz: Der Stand zeigt Volk 1 unter „Heute“. Volk 1 auf übermorgen verschieben, für Volk 2 absagen. Für Volk 2 neu für heute planen. Der Chip zeigt „3 warten“, der Stand zeigt Volk 2 unter „Heute“ mit „wartet“.
  - Mit Netz: `vos.offline(false)`. Der Chip verschwindet, und die Server-Daten stimmen.
  - Zweiter Ablauf: offline absagen, dieselbe Durchsicht im zweiten Kontext mit Netz erfassen, dann online gehen. `/queue` zeigt „inzwischen erledigt“.

## Nicht im Umfang
- Eine geplante Durchsicht ohne Netz erfassen (Bearbeiten-Seite, c-ii) und Häufigkeit ändern ohne Netz.
- Notizen der Planung offline. Die Vorschlagsberechnung offline.
- Zeitzone des Vereins im Backend (`markOverdue`, `due-today`). Allgemeine Vorbedingung über `updatedAt` (c-ii).
- Kern-Migration, Modul-Migration, neue IndexedDB-Version, Verschlüsselung (Entscheidung 2026-11-02).

## Akzeptanzkriterien
1. Go-Tabellentest `PATCH` mit `ifOpen`:
   - Bei `SCHEDULED`/`OVERDUE` wird geändert.
   - Bei `COMPLETED` geben Verschieben und Absagen `409`, und die Durchsicht bleibt unverändert.
   - Bei `CANCELLED` gibt ein Absagen `200` ohne `updated_at`-Änderung, ein Verschieben gibt `409`.
   - Ein fremdes Volk gibt `404` vor dem `409`.
   - Ohne `ifOpen` ist das Verhalten wie heute. `ifOpen` im `POST` gibt `400`.
2. vitest `lib/plan-local`: Schnappschuss plus `create`/`reschedule`/`cancel` in der richtigen Reihenfolge. Ein Konflikt bleibt sichtbar. Ein Schnappschuss älter als 7 Tage ohne Einträge ergibt `null`. Im Schnappschuss stehen nur die vier Felder (kein `notes`).
3. vitest (offline, `fake-indexeddb`): Die Stand-Seite zeigt Überfällig/Heute nach lokalem Tag, auch wenn ein Termin kurz nach lokaler Mitternacht im UTC-Vortag liegt. Ohne Schnappschuss oder ohne `editHives` erscheint kein Abschnitt.
4. vitest: Offline legen Planen, Verschieben und Absagen je genau einen Eintrag der richtigen Art an. Es gibt keinen Request. Verschieben und Absagen haben `ifOpen: true` im Body. Die Ansage erscheint.
5. vitest: Mit Netz und Status `0` landet derselbe Befehl (gleiche `id`, gleiche Datensatz-`id`) in der Warteschlange. Mit Netz und `200` wird `plan:<apiaryId>` aktualisiert.
6. vitest: `/queue` zeigt für `plan.cancel` mit `409` bzw. `404` den jeweiligen Text und auf der Volk-Seite die Marke „Konflikt“.
7. vitest: Offline ist „Erfassen“ und „Häufigkeit ändern“ nicht da bzw. gesperrt. „Planen“ startet beim Tag heute mit dem Hinweis.
8. vitest: `saveApiaries` entfernt `plan:` nicht gelisteter Stände. `savePlans` schreibt nichts ohne `ownStore`.
9. Die i18n-Tests (de, en) sind grün, ebenso `no-fixed-colors` und `save-only.test.ts`.
10. `./scripts/check` ist grün. Die Browserprüfungen `imkerei/planung-offline`, `imkerei/planung`, `imkerei/volk-offline` und `imkerei/offline` sind grün.

## Sicherheit & Datenschutz
- Neue Datenart im Browser: Termine offener Planungen (ID, Volk, Datum, ganztägig). Es gibt keine Notizen, keine Personen und keine Koordinaten.
- Die Fristen gelten wie bisher: Schnappschüsse 7 Tage, Einträge 14 Tage. `clearAll` beim Kontowechsel (Gate 2g-ii-e). README und `/vos/records` werden ergänzt.
- Schnappschüsse entstehen nur unter `ownStore` mit `X-Imkerei-Account`. Das Senden läuft wie bisher mit Kontobindung (`412`).
- Rechte prüft nur der Server, und zwar vor `ifOpen`. So erfährt niemand ohne Zugang den Status einer Durchsicht. Die gespeicherte Rolle steuert nur die Knöpfe.
- Keine IDs in Anzeige, Logs oder Konsole. Modulgrenzen: nur `modules/imkerei`, `web/imkerei`, `web/e2e`, Doku.

## Bedienung
Kein neuer Assistent: Es bleiben die bestehenden Dialoge mit „Abbrechen“. Ohne Netz bleibt der Speichern-Knopf aktiv, mit „Ohne Netz – wird später übertragen“. Ansagen gehen über `role="status"`. Die Marken „wartet“ und „Konflikt“ sind Text, nicht nur Farbe. Die Ziele sind mindestens 48 px groß, es gelten die Material-3-Tokens, und alle Texte gehen über i18n (de, en).

## Vorbild
Stockkarte (Planung, `planning.tsx`). Die lokale Projektion aus Schnappschuss und wartenden Einträgen folgt `lib/batch-local.ts` (2g-ii-b). Die Vorbedingung im Backend folgt dem Muster „Replay ergibt `200`, echter Widerspruch ergibt `409`“ aus 2g-ii-a.

## Später
- c-ii: geplante Durchsicht ohne Netz erfassen. Dazu kommen die Vorbedingung über `updatedAt` und Notizen der Planung offline (Abwägung).
- Vorschlag offline: Häufigkeit und letzte Durchsicht im Schnappschuss `hives:`.
- Zeitzone des Vereins im Backend (bestehender Folgeeintrag).
