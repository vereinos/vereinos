# Imkerei 2c-ii: Sammel-Durchsicht in der Oberfläche, idempotentes `inspect`

## Ziel
Will die Imkerin mehrere Völker eines Stands **ausführlich** durchsehen (volles Formular mit Aktionen wie Fütterung oder Rähmchen, eigene Auswahl und Reihenfolge), fehlt ihr bisher die Oberfläche für die Sammel-Durchsicht des Backends. Danach legt sie am Stand eine Warteschlange an, arbeitet sie mobil Volk für Volk ab, stellt Völker ans Ende und sieht den Fortschritt. Eine unterbrochene Sammel-Durchsicht setzt sie später fort, auch auf einem anderen Gerät. Gespeichert wird über `lib/save.ts` mit Client-UUID, die Wiederholung nimmt der Server nur einmal an. So kann 2g das Speichern in die Offline-Warteschlange legen.

## Umfang
**Abgrenzung (so steht es auch im Hilfetext am Stand):** Die **Runde** ist der schnelle Gang durch alle aktiven Völker mit Kacheln und ohne Formular, und ihr Fortschritt bleibt nur auf dem Gerät. Die **Sammel-Durchsicht** führt durch ausgewählte Völker in eigener Reihenfolge mit dem vollen Durchsicht-Formular und Aktionen. Sie liegt auf dem Server und lässt sich fortsetzen.

**Backend (`modules/imkerei`, keine Migration):**
- `POST /api/batch-inspections/{id}/inspect` wird idempotent wie `POST /api/inspections` in 2c-i. Zuerst prüft der Server die Rechte (`getBatch` mit `RoleEditor`). Danach, **vor** den Prüfungen von Status und `current`, sieht er nach, ob es die `id` schon gibt.
  - Gibt es die `id` schon, ist sie die `inspection_id` eines Eintrags **dieser** Sammel-Durchsicht für `hiveId` und hat `created_by_sub` = Aufrufer: Die Antwort ist `200` mit `{"inspection","next"}`. `inspection` ist der gespeicherte Stand, `next` das heutige `current` (bei `IN_PROGRESS`, sonst `null`). Nichts ändert sich, auch keine Aktionen, Rähmchen oder `completed_at`. Das gilt auch, wenn die Sammel-Durchsicht inzwischen `COMPLETED` ist.
  - In jedem anderen Fall mit vergebener `id` bleibt es bei `409`.
  - Umsetzung über `ErrReplay` in `InspectBatchHive`, die Antwort trägt den Stand aus dem Rollback heraus.
- Folge aus imkerei-sammel-2b4d (Umzug): Steht das Volk eines Eintrags heute an einem anderen Stand als die Sammel-Durchsicht, ist `hive` in der Antwort `null`. Das gilt in Liste, Einzelabruf, `current`, `skip` und `inspect`. `hiveId` und `status` des Eintrags bleiben. In der README steht das als Abweichung von Stockkarte.

**Speicher-Stelle `web/imkerei/src/lib/save.ts`:** Neue Art `batch.inspect` mit dem Bauer `batchInspectCommand(batchId, input)`. Er sendet `POST /api/batch-inspections/{id}/inspect` und setzt `body.id = newId()`, wenn noch keine da ist. `useSubmit` macht dazu auch `['batch-inspections']` ungültig. `save-only.test.ts` erfasst auch `…/inspect`.

**Oberfläche (`src/pages/batch/…`, Vorlage Stockkarte `pages/batch-inspection`, entschlackt):**
- **Am Stand** (`apiary-detail.tsx`), neben „Runde starten“, gibt es den Knopf „Sammel-Durchsicht“ (Outline). Die Bedingungen sind dieselben wie für die Runde: Recht schreiben, Rolle ab `EDITOR`, ein aktives Volk, online. Darunter steht ein Abschnitt **Sammel-Durchsichten** mit den nicht abgeschlossenen (`GET /api/batch-inspections?apiaryId=`): Name, „3 von 5“, „Fortsetzen“ bzw. „Starten“ bei `DRAFT`, „Löschen“ nach Bestätigung. Ohne offene Sammel-Durchsicht fehlt der Abschnitt.
- **Anlegen** `/apiaries/:id/batch/new`:
  - Der Name ist mit „Durchsicht <Datum>“ vorbelegt (1–200 Zeichen).
  - Alle aktiven Völker sind angehakt, in der Reihenfolge der Runde. Mit ↑/↓ (48 px) ändert sie die Reihenfolge, Ziehen gibt es nicht.
  - „Starten“ legt die Sammel-Durchsicht an (`hiveIds` in Listenreihenfolge, also ohne `reorder`), ruft `start` auf und öffnet die Durchsicht. Scheitert `start`, bleibt sie als Entwurf in der Liste.
- **Durchsehen** `/batch-inspections/:id/inspect`:
  - Kopf: Name, „Volk 2 von 5“ (`position`/`total`), Fortschrittsbalken (`completed/total`), dazu „seit x Min., noch etwa y Min.“, wenn die Werte nicht `null` sind. Darunter das aktuelle Volk als Überschrift.
  - Darunter steht das bestehende `InspectionForm` (wird exportiert und bekommt `onDirtyChange`), Datum jetzt, Knopf „Speichern und weiter“. Gesendet wird `batch.inspect`, danach geht es mit `next` weiter. Bei `next === null` kommt die Abschluss-Seite.
  - „Jetzt nicht“ ruft `skip` auf, das Volk geht ans Ende. „Volk auslassen“ (`DELETE …/hives/{hiveId}`) braucht eine Bestätigung. „Später“ führt zurück zum Stand, die Sammel-Durchsicht bleibt `IN_PROGRESS`. Bei ungespeicherten Eingaben fragen alle drei vorher nach (natives `<dialog>`, Fokus auf „Abbrechen“).
  - Abschluss: „Sammel-Durchsicht fertig: n durchgesehen, m ausgelassen, in x Minuten“ und „Zurück zum Stand“.
- **Grenzen aus imkerei-sammel-2b4d:** Die Hinweise kommen aus `GET /api/today/round/{apiaryId}` (`useRound`).
  - „Fällig“ nur bei `status === 'warn'`.
  - Bei `doneInspectionId` steht „Heute schon durchgesehen“ mit Link. Das Formular bleibt nutzbar.
  - Bei `openInspectionId` (offen bis Ende heute) zeigt die Seite das Kästchen „Geplante Durchsicht vom <Datum> damit erledigen“, standardmäßig an. Nach erfolgreichem `inspect` geht dann `inspection.update {status:'CANCELLED'}` über `submit` an diese ID. Später geplante Durchsichten bleiben unberührt.
  - Ist `hive` `null` oder steht das Volk nicht mehr am Stand, zeigt der Eintrag „An anderen Stand umgezogen“. Speichern ist dann aus, „Volk auslassen“ bleibt.
- Fehler wie in 2c-i: `409` „Kennung vergeben – bitte neu erfassen“ (neuer Befehl), `0` „Keine Verbindung – erneut versuchen“ (derselbe Befehl, dieselbe `id`). Dazu kommen `400` vom Server (z. B. „nicht das aktuelle Volk“) mit „Stand neu laden“, das `current` neu abruft.

## Nicht im Umfang
- Offline-Warteschlange und IndexedDB (2g). Ohne Netz sind die Knöpfe aus und nennen den Grund.
- Client-ID und Idempotenz für Anlegen, `start`, `skip` und Auslassen (2g, siehe „Später“).
- Eigene Listen-Seite und Menü-Eintrag für alle Stände. Umbenennen und `reorder` nach dem Anlegen. Fotos, KI, Sprache, Wetter.
- Zeitzone des Vereins für „heute“ (bleibt UTC wie in 2c-i). Kern-Migration und Modul-Migration.

## Akzeptanzkriterien
1. Go: Zweimal `inspect` mit derselben `id` ergibt `201`, dann `200` mit gleicher `inspection`. Danach gibt es genau eine Durchsicht, die Aktionen nur einmal, die Rähmchen nur einmal geändert, und `completed_at` des Eintrags ist unverändert.
2. Go: Die Wiederholung nach dem letzten Volk (Sammel-Durchsicht `COMPLETED`) ergibt `200` mit `next: null`, nicht `400`.
3. Go: Dieselbe `id` mit einer anderen Person, einem anderen Volk, einer anderen Sammel-Durchsicht oder einer `id` aus `POST /api/inspections` ergibt `409`. Ein `VIEWER` bekommt `403` bzw. ein Fremder `404`, auch bei Wiederholung.
4. Go (`TestMoveHiveLeavesBatches` erweitert): Nach dem Umzug ist `hive` des Eintrags in der alten Sammel-Durchsicht `null`, `hiveId` bleibt.
5. vitest `save.test.ts`: `batchInspectCommand` ist JSON-stabil, vergibt eine UUID v4 und behält eine vorhandene. `save-only.test.ts` schlägt bei `POST …/inspect` außerhalb von `save.ts` an.
6. vitest `batch.test.tsx` (`test/fake-server.ts`):
   - Anlegen sendet `hiveIds` in der gewählten Reihenfolge, danach `start`.
   - „Speichern und weiter“ sendet die Client-UUID und zeigt `next`. Ein erneuter Versuch nach `ApiError(0)` sendet dieselbe `id`.
   - „Jetzt nicht“ ruft `skip` auf und fragt nur bei Änderungen nach.
   - Bei `warn` steht „Fällig“, bei `openInspectionId` ohne `warn` kein „Fällig“, aber das Kästchen, und danach geht `PATCH` mit `CANCELLED` an diese ID. Ist das Kästchen aus, gibt es kein `PATCH`.
   - `hive: null` sperrt Speichern.
   - Die Abschluss-Seite zeigt die Zahlen.
7. vitest: Der Knopf und der Abschnitt am Stand erscheinen nur ab `EDITOR` und mit aktivem Volk.
8. Browser `web/e2e/flows/imkerei/am-stand.spec.ts` erweitert:
   - Am selben Stand „Sammel-Durchsicht“ öffnen, Volk 2 nach oben schieben, „Starten“.
   - Volk 2: „Jetzt nicht“, dann ist Volk 1 dran. Volk 1 speichern, dann Volk 2 speichern.
   - Die Abschluss-Seite zeigt „2 durchgesehen“. Am Stand steht keine offene Sammel-Durchsicht mehr.
   - Dazu `vos.check` für die Seiten Anlegen, Durchsehen und Abschluss. `grundablauf` und `planung` bleiben grün.
9. `./scripts/check` ist grün. README („Sammel-Durchsicht“, „Oberfläche“, „Speichern“, Endpunkt-Tabelle `200`) ist nachgezogen, der Backlog-Folgeeintrag zum Umzug ist angepasst.

## Sicherheit & Datenschutz
- Die Rechte bleiben unverändert und werden vor dem Vergleich bei Wiederholung geprüft. Eine fremde `id` ergibt nur `409`, nicht den Inhalt. Die Antwort zeigt nur den eigenen Eintrag.
- `hive: null` nach dem Umzug verhindert, dass Name und Status eines Volks an einem fremden Stand durchsickern.
- Es gibt keine neue Datenart und keine Änderung an `/vos/records`, `/vos/export` und `/vos/erase`. Die Löschfristen bleiben. Im Browser wird nichts dauerhaft gespeichert. Notizen kommen nie in Logs.
- Modulgrenzen: nur die Modul-API, kein Kern-Paket.

## Bedienung
Ein Assistent, mobil zuerst: Je Volk gibt es „Speichern und weiter“, „Jetzt nicht“ (ans Ende) und „Volk auslassen“, im Kopf „Später“ (verlassen, fortsetzbar). Ziele sind mindestens 48 px groß, nur Tokens aus `web/ui`. Fortschritt und „<Volk> gespeichert“ werden über `aria-live` angesagt, der Fokus geht beim Volkswechsel auf den Volk-Namen. Alle Texte stehen in `locales/de.json` und `en.json`, auch der Abgrenzungstext am Stand.

## Vorbild
Stockkarte `pages/batch-inspection` (Liste, Detail, `batch-inspection-page.tsx`): übernommen werden Kopf mit Fortschritt, das volle Formular je Volk und „Überspringen“. Eigene Detail-Seite, Karten-Statistik und Toasts fallen weg. Die Idempotenz folgt 2c-i (Client-Schlüssel über den Primärschlüssel).

## Später
- 2g: Client-`id` für `POST /api/batch-inspections` und Idempotenz von `start`/`skip`/Auslassen, damit auch sie in die Warteschlange können.
- Liste aller Sammel-Durchsichten (abgeschlossene, alle Stände), Umbenennen, Reihenfolge nach dem Start ändern.
- Die Verknüpfung „geplante Durchsicht erledigt durch“ im Backend statt Absagen.
