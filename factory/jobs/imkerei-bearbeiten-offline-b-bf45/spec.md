# Imkerei 2g-ii-c-ii-b-i: wartende eigene neue Durchsichten ansehen und bearbeiten, „Neu erfassen“ zum Formular

## Ziel
Am Stand legt die Imkerin ohne Netz Durchsichten an (Formular oder Runde). Bis zur Übertragung sieht sie davon nur „1 wartet“. Einen Tippfehler kann sie nicht korrigieren, und eine abgelehnte Durchsicht muss sie in `/queue` von Hand neu eintippen. Nach diesem Job öffnet und bearbeitet sie ihre noch wartenden neuen Durchsichten auf dem Gerät. „Neu erfassen“ führt bei einer abgelehnten neuen Durchsicht ins vorbelegte Formular.

## Umfang
Annahmen (bewusst festgelegt):
- **Nur `inspection.create`** (aus dem Formular `/hives/:hiveId/inspections/create` und aus der Runde). Schritte einer Sammel-Durchsicht (`batch.inspect`) bleiben außen vor, weil ihr Fortschritt auf dem Gerät von der Basis `batch:` abhängt.
- **Bearbeiten ersetzt den `body` des wartenden Eintrags**, statt einen `PATCH` dahinter zu reihen. `id`, `hiveId`, `createdAt`, Gruppe und Platz in der Reihenfolge bleiben erhalten. So geht genau ein `POST` mit dem letzten Stand hinaus, und die Idempotenz über die Kennung bleibt gewahrt.
- **Keine neue Datenart:** Der Inhalt liegt schon heute im wartenden Eintrag (14 Tage, `clearAll` beim Kontowechsel). Es gibt keinen neuen Schnappschuss, keine Backend-Änderung und keine Migration.
- Eine wartende neue Durchsicht wird auch **mit Netz** vom Gerät gezeigt, solange ihr Eintrag wartet: Der Server kennt sie noch nicht (`404`).

Oberfläche (`web/imkerei`):
- `lib/queue.ts`: Neue Funktion `replaceCreate(id, body, label)` unter `withSyncLock`. Gesucht wird der Eintrag `inspection.create` mit `body.id === id`.
  - `waiting`: `body` wird ersetzt durch `{...neu, id, hiveId}`, Ergebnis `'replaced'`.
  - `conflict`: nichts ändern, Ergebnis `'conflict'`.
  - Eintrag nicht mehr da (inzwischen übertragen oder verworfen): Ergebnis `'gone'`.
- `lib/insp-local.ts`:
  - `createdInspection(entry)` baut eine `LocalInspection` aus dem `body`: `score` fehlt, Aktionen bekommen die IDs `${id}-${i}`, `createdByUserName: null`, `offlineAt = entry.createdAt`, `pending`/`conflict` nach Zustand, dazu neu `unsent: true`.
  - `localInspection(id)` prüft zuerst die wartenden `inspection.create`, danach `insp:`.
  - `localInspections(hiveId)` nimmt sie dazu, sortiert wie bisher.
- `api/hooks.ts` `useInspection`: Liegt für `id` ein `inspection.create` in der Warteschlange, kommt die Durchsicht ohne Request aus `localInspection`, auch mit Netz. Die Schlüssel ändern sich mit dem Zustand des Eintrags (wie `editState`). Ist der Eintrag übertragen, lädt die Seite vom Server.
- `pages/inspection-detail.tsx`: Bei `unsent` steht statt `SnapshotHint` der Text „Noch nicht übertragen – nur auf diesem Gerät gespeichert.“ mit der Marke „wartet“ bzw. „Konflikt“ (Link `/queue`). „Bearbeiten“ gibt es bei `editHives`. „Löschen“ und Verfasser fehlen. Verwerfen geht weiter über `/queue`.
- `pages/inspection-form.tsx` `InspectionEditPage`:
  - Bei `unsent` speichert sie über `replaceCreate`, nie über einen `PATCH`, auch nicht mit Netz. Danach stößt sie `syncNow({added:true})` an.
  - `'replaced'` führt zur Detailseite mit „Änderung ohne Netz gespeichert – wird später übertragen“ (vorhandener Text).
  - `'conflict'` sperrt die Seite wie bei c-ii-a (Link `/queue`).
  - `'gone'` meldet „Die Durchsicht wurde inzwischen übertragen. Bitte öffne sie neu und speichere noch einmal.“, lädt die Durchsicht neu und behält die Eingabe nicht.
- `pages/hive-detail.tsx`: „Letzte Durchsichten“ (Offline-Ansicht und `lost`) zeigt wartende neue Durchsichten mit Link und Marke, über `localInspections`.
- `pages/queue.tsx` „Neu erfassen“ bei `inspection.create` im Zustand `conflict`:
  - Navigiert zu `/hives/:hiveId/inspections/create` mit Router-State `{ from: entry.id }`.
  - `InspectionCreatePage` liest den Eintrag und belegt das Formular mit Datum, Notizen, Beobachtungen, Wetter und Aktionen vor. Gesendet wird ein **neuer** Befehl mit neuer Kennung.
  - Nach Erfolg (gesendet oder `queued`) wird der alte Eintrag verworfen (`discard`). Ist er nicht mehr da, bleibt das Formular leer.
  - Bei allen anderen Arten bleiben die Ziele wie bisher. Der Knopf bleibt ohne Netz gesperrt.
- i18n (de, en) für die neuen Texte.
- Doku: README „Ohne Netz“ und Zeile `/queue` sowie `docs/browserpruefung.md`.
- Browserprüfung: `web/e2e/flows/imkerei/bearbeiten-offline.spec.ts`, Ablauf 3.
  - Ohne Netz eine Durchsicht anlegen (Notiz A). Am Volk unter „Letzte Durchsichten“ öffnen („Noch nicht übertragen“), bearbeiten (Notiz B) und speichern. Der Chip zeigt „1 wartet“.
  - Mit Netz hat der Server genau eine Durchsicht mit Notiz B.

## Nicht im Umfang
- Durchsicht ohne Netz löschen (weder bestehende noch wartende; Verwerfen bleibt in `/queue`).
- Geplante Durchsicht ohne Netz erfassen, Planungsnotizen offline, `plan:` nach dem Abgleich neu schreiben.
- `batch.inspect`, Schnellkontrollen, `inspection.update` der Runde ansehen oder bearbeiten.
- Backend, Migrationen, neue IndexedDB-Version, Verschlüsselung (Entscheidung 2026-11-02).
- Stand-Seite und Stand-Formular (paralleler Job imkerei-karte-2269).

## Akzeptanzkriterien
1. vitest `replaceCreate`: `waiting` ersetzt den `body` und behält `id`, `hiveId`, `createdAt` und Gruppe. Die Zahl der Einträge bleibt gleich. `conflict` ändert nichts, ein fehlender Eintrag gibt `'gone'`. Die Funktion läuft unter `withSyncLock`.
2. vitest `insp-local`: `localInspection` findet eine wartende neue Durchsicht (ohne `insp:`) mit Notiz, Aktionen und `unsent`, ohne `score` und Verfasser. `localInspections` listet sie mit den Durchsichten aus `insp:`. Ein `batch.inspect` erscheint nicht.
3. vitest (offline, `fake-indexeddb`): Volk-Seite → wartende Durchsicht → Detail zeigt „Noch nicht übertragen“ ohne „Löschen“ → „Bearbeiten“ → Speichern. Danach gibt es genau einen Eintrag `inspection.create` mit dem neuen Inhalt und derselben Kennung, und es wurde kein Request gesendet. Ohne `editHives` gibt es kein „Bearbeiten“.
4. vitest mit Netz: Solange der Eintrag wartet, sendet die Detailseite kein `GET /api/inspections/{id}`. Speichern sendet keinen `PATCH`. Im Fall `'gone'` erscheint der Hinweis und die Seite lädt vom Server.
5. vitest `/queue`: „Neu erfassen“ bei einem `inspection.create` mit `409` öffnet das vorbelegte Formular. Speichern sendet einen `POST` mit neuer Kennung und entfernt den alten Eintrag. Andere Arten führen weiter zum Volk bzw. zur Sammel-Durchsicht.
6. i18n-Tests (de, en), `no-fixed-colors` und `save-only.test.ts` sind grün.
7. `./scripts/check` ist grün. Die Browserprüfungen `imkerei/bearbeiten-offline` (mit Ablauf 3), `volk-offline`, `offline` und `grundablauf` sind grün.

## Sicherheit & Datenschutz
- Es kommt keine neue Datenart dazu. Die Notizen der wartenden Durchsicht lagen schon im Eintrag. Es gelten die Fristen 14 Tage, `clearAll` beim Kontowechsel und das Gate aus 2g-ii-e. `/vos/records` bleibt unverändert.
- Bearbeiten nur bei `editHives` der Rolle am Stand (`offlineApiary`). Der Server prüft beim Abgleich wie bisher (`X-Imkerei-Account`, Rechte). Ein `403`/`404` landet als Konflikt in `/queue`.
- Es wird nichts still überschrieben: Ersetzt wird nur ein Eintrag im Zustand `waiting` unter dem Sync-Lock, also nie ein Eintrag, der gerade gesendet wird.
- Keine Notizen oder IDs in Logs, Konsole oder Fehlertexten. Die ID steht nur in Pfad und Router-State.
- Modulgrenzen: nur `web/imkerei`, `web/e2e`, `modules/imkerei/README.md`, `docs/`.

## Bedienung
Es gibt keinen neuen Assistenten, daher entfallen „Später“ und „Jetzt nicht“. Ansagen gehen über `role="status"`. Die Marken sind Text, nicht nur Farbe. Ziele sind mindestens 48 px groß, es gelten die Material-3-Tokens, und alle Texte gehen über i18n (de, en).

## Vorbild
- Muster aus c-ii-a: `replaceOrAdd` und `localInspection`.
- Outbox-Muster: Ein noch nicht gesendeter Befehl wird ersetzt, nicht ergänzt (wie Entwürfe in Mail-Clients).

## Später
- **c-ii-b-ii:** Geplante Durchsicht ohne Netz erfassen (`/inspections/:id/edit` auf einer `SCHEDULED`/`OVERDUE` aus `plan:`, mit `ifOpen`). Dazu Planungsnotizen in `plan:` und im Plan-Dialog ohne Netz (Datenart in `/vos/records`) sowie `plan:` nach dem Abgleich neu schreiben.
- **c-ii-b-iii:** Durchsicht ohne Netz löschen (neue Art `inspection.delete`, Wiederholung bzw. `404` als Erfolg, Konflikt bei wartender Änderung).
- Wartende `batch.inspect` ansehen und bearbeiten; „Neu erfassen“ ohne Netz.
