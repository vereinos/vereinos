# Sammeljob Imkerei: Offline-Folgen

## Ziel
Aus sieben Offline-Jobs der Imkerei sind kleine Folgen offen geblieben: zwei Stellen schließen geplante Durchsichten ohne Vorbedingung ab (dabei kann eine anderswo erledigte Durchsicht überschrieben werden), Schnappschüsse bleiben liegen, Texte sind schwer verständlich, und es fehlen Tests. Danach überschreibt die Imkerei beim Abgleich nichts mehr still, räumt das Gerät sauberer auf und sagt bei Konflikten, was zu tun ist.

## Umfang
1. **Runde mit `ifOpen`** (`web/imkerei/src/pages/round/round-page.tsx`): Schließt `finishHive` die geplante Durchsicht `openInspectionId` ab und hat die Runde dieses Volk noch nicht gespeichert (`saved[hive.id]` leer), geht `ifOpen: true` mit. Ein zweites Speichern desselben Volks (eigene Durchsicht) bleibt ohne Vorbedingung.
2. **Sammel-Durchsicht sagt die Planung mit `ifOpen` ab** (`pages/batch/batch-inspect.tsx` `onSaved`): `planCancelCommand` (Art `plan.cancel`) statt `updateInspectionCommand`, weiter in der Gruppe `batch:<id>`. Ein `409` darauf heißt „schon erledigt/abgesagt“: in `lib/sync.ts` zählt ein `plan.cancel` der Gruppe `batch:…` mit `409` als erledigt (hält die restlichen Schritte nicht auf), mit Netz zeigt die Seite dafür keinen Fehler.
3. **`ifUpdatedAt` nach eigener Verschiebung nachziehen** (`lib/sync.ts`): Geht ein `plan.reschedule` durch und hat die Antwort `updatedAt`, bekommen später erfasste, wartende `plan.record` derselben Planung ohne `ifUpdatedAt` diesen Wert (ein `updateCommand` je Eintrag, unter dem laufenden Lock).
4. **`initQueue` normalisiert** (`lib/queue.ts`): `attempts` nicht endlich oder < 0 → 0; `nextTryAt` nicht endlich oder > jetzt + 10 min (Uhr zurückgestellt) → 0. `MAX_WAIT_MS` dafür aus `sync.ts` exportieren oder in `queue.ts` definieren.
5. **Verwaiste Sammel-Schnappschüsse** (`lib/offline.ts` `saveApiaries`): `batch:<id>` eines nicht mehr gelisteten Stands (`data.apiaryId`) wird gelöscht, sofern seine Gruppe leer ist; eine volle Gruppe bleibt bis zum nächsten `saveApiaries` nach dem Abgleich.
6. **Texte** (`locales/de.json`, `en.json`): `inspection.offline.notRecordable` kürzer, ohne Technik („Diese Planung hat Beobachtungen oder Aktionen, die nicht auf dem Gerät sind. Erfasse sie, sobald wieder Netz da ist.“); `queue.reason.planClosed` und `queue.reason.planChanged` bekommen einen Handlungshinweis (Planung am Volk prüfen, dann „Neu erfassen“ oder „Verwerfen“). Ein `409` aus Punkt 1 zeigt `planClosed` (Zuordnung in `pages/queue.tsx`: `inspection.update` mit `ifOpen`).
7. **Backend aufräumen** (`modules/imkerei/internal/store/batches.go`): In `CreateBatch` die Prüfung auf doppelte Völker vor `createReplay` (doppelte `hiveIds` bei Wiederholung → `BatchError`/400, nicht `ErrIDTaken`/409); in `batchReplay` die doppelte Volk-Prüfung (`ours` prüft das Volk schon) auf eine reduzieren. Keine Migration.
8. **Fehlende Tests**: `PATCH` mit `ifOpen` nur mit `notes` auf abgesagter Durchsicht → `409`, nichts geschrieben (Zeile in `api/inspections_ifopen_test.go`); Store- und API-Test für Punkt 7; Browserprüfung `web/e2e/flows/imkerei/sammel-offline.spec.ts`: nach „Netz an“ ist `offline.banner` ohne Neuladen verschwunden.

## Nicht im Umfang
Behandlungen, Lager, Mengen-Anzeige (paralleler Job `sammel-imkerei-behandlung-87fa`); neue Endpunkte; Migrationen; Änderungen am Reihenfolge-Modell des Abgleichs.

## Akzeptanzkriterien
1. Runde: Abschluss einer geplanten Durchsicht sendet `PATCH` mit `ifOpen: true`; zweites Speichern desselben Volks ohne `ifOpen` (`round.test.tsx`). Ist die Planung anderswo erledigt, steht der Eintrag als Konflikt mit Text `planClosed` in `/queue`.
2. Sammel-Durchsicht: nach `inspect` mit Haken geht `PATCH /api/inspections/<plan>` mit `{status: 'CANCELLED', ifOpen: true}`, Art `plan.cancel`, Gruppe `batch:<id>` (`batch.test.tsx`, `batch-offline.test.tsx` angepasst).
3. Abgleich: `409` auf diesen `plan.cancel` entfernt den Eintrag, der folgende Schritt derselben Sammel-Durchsicht geht noch im selben Lauf (Test in `batch-offline.test.tsx` oder neuem `lib/sync.test.ts`); ein `409` auf `plan.cancel` außerhalb einer Sammel-Durchsicht bleibt Konflikt.
4. Wartendes `plan.reschedule` + späteres `plan.record` ohne `ifUpdatedAt`: nach dem Abgleich trug der `PATCH` des `plan.record` das `updatedAt` aus der Antwort der Verschiebung (`plan-offline.test.tsx` oder `record-offline.test.tsx`).
5. `initQueue` mit `attempts: NaN` und `nextTryAt: jetzt + 1 Tag` → danach `attempts 0`, `nextTryAt 0`; gültige Werte bleiben unverändert (Test).
6. `saveApiaries` ohne Stand A löscht `batch:<x>` von A bei leerer Gruppe und behält es, solange ein Eintrag der Gruppe wartet (`offline.test.tsx`).
7. Texte de/en geändert; `i18n.test.tsx` grün (beide Sprachen, gleiche Schlüssel).
8. Go: `CreateBatch` mit bestehender ID und doppelten Völkern → `BatchError`; API-Wiederholung mit doppelten `hiveIds` → 400; alle bestehenden Replay-Tests grün.
9. Neue Tabellenzeile „notes on cancelled“ in `TestInspectionIfOpen` → 409, `updated_at` und `notes` unverändert.
10. `./scripts/browsercheck --flow imkerei/sammel-offline` grün mit der neuen Prüfung auf den Offline-Hinweis.

## Sicherheit & Datenschutz
Keine neuen Daten auf dem Gerät; Punkt 5 löscht zusätzlich Daten, deren Freigabe entzogen ist. Vorbedingungen verhindern stilles Überschreiben fremder Änderungen (Entscheidung 2026-11-03). Konflikt-Texte nennen Namen, keine IDs. Rechteprüfung im Modul unverändert (Zugriff vor `ifOpen`).

## Bedienung
Nur Texte über i18n (de + en); keine neuen Dialoge.

## Schon erledigt
- Client-IDs/Idempotenz für Anlegen, Start, „Jetzt nicht“, Auslassen der Sammel-Durchsicht: `web/imkerei/src/lib/save.ts:176-193`, `modules/imkerei/internal/api/batches.go:353-357`.
- Geänderte Eingabe nach Netzfehler bekommt keine neue ID mehr: Netzfehler legt denselben Befehl in die Warteschlange, `web/imkerei/src/api/hooks.ts:886-889`.
- Client-IDs nie für andere sichtbar: `pages/queue.tsx:1-5` (nur Namen), `lib/queue.ts:40` (`QueueLabel`), fremde Einträge nur als Anzahl (`components/foreign-entries.tsx`).
- `queue.discardGroupText` ist zweisätzig: `locales/de.json:1089-1090`.
- Schnappschuss `plan:` nach dem Abgleich: `lib/plan-local.ts:129-153` (`followPlan`), `lib/sync.ts:141,166-168` (`keepPlans`).
- Geplante Durchsicht ohne Netz erfassen: `lib/save.ts:152` (`plan.record`), `pages/inspection-form.tsx:745`.
- `PATCH` mit `ifOpen` nur mit Notiz auf abgesagter Durchsicht: jetzt 409, weil `SameInspection` Notizen vergleicht (`api/inspections.go:642-647`, `store/inspections.go:58`); nur der Test fehlt (Punkt 8).
- Doppelte `hiveIds` lehnt die API schon vor dem Store mit 400 ab (`api/batches.go:216-228`); offen bleibt nur die Store-Reihenfolge (Punkt 7).
- Chip nicht auf `/queue`: `components/queue-status.tsx:15,25`.
- Konflikt-Zustand mit Screenshot in der Browserprüfung: `docs/browserpruefung.md:162,165,166` (Abläufe `planung-offline`, `bearbeiten-offline`, `loeschen-offline` prüfen `/queue` im Konflikt).

## Bleibt im Backlog
- Geplante Durchsicht „erledigt durch“ verknüpfen statt absagen – braucht Datenmodell/Migration und Entscheidung zur Anzeige.
- Kontrollkästchen 20×20 px – das Label ist 48 px hoch (WCAG 2.5.8 erfüllt), Größe gilt modulweit, Gestaltungsfrage.
- „Heute“ im Stand-Modus als UTC-Tag – eigener Folgejob Zeitzone im Backend.
- Schnellkontroll-Dialog auf dem Handy lang – braucht Gestaltungsentscheidung.
- axe `color-contrast` in `planung` – nur beobachten, einmaliger Befund.
- Fenster zwischen `groupWaits` und `enqueue`/`submit` – theoretisch, Lösung bräuchte Lock um den Netzaufruf.
- „Meine Änderung anwenden“ für `plan.record` – würde eine anderswo abgeschlossene Durchsicht überschreiben, „Neu erfassen“ deckt es ab; braucht Entscheidung.
- Planungen mit Beobachtungen/Aktionen ohne Netz erfassen; Planungsnotizen ohne Netz bearbeiten – größere Features.
- Vorschlag für den nächsten Termin ohne Netz (Häufigkeit, letzte Durchsicht im Schnappschuss `hives:`) – Feature.
- Abgleich bei vorübergehendem Fehler nicht ganz anhalten – bewusst „streng nacheinander“, Änderung des Modells.
