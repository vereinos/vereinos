# Imkerei 2c-i: Stand-Modus, Schnellkontrolle und eine Speicher-Stelle mit Client-UUID

## Ziel
Am Stand arbeitet die Imkerin mit Handschuhen am Handy und will Volk für Volk kurz festhalten, was sie sieht, ohne das lange Formular der Durchsicht. Danach geht sie mit „Runde starten“ den Stand durch (vorbelegt aus der letzten Durchsicht) und hält Beobachtungen im Vorbeigehen als Schnellkontrolle fest. Alles Speichern von Durchsichten und Schnellkontrollen läuft über eine Stelle mit im Browser vergebener UUID, die der Server bei Wiederholung idempotent annimmt. So kann 2g sie ohne Umbau in die Offline-Warteschlange legen.

## Umfang
Der Feature-Text wird geteilt. Dieser Job macht 2c-i, die Sammel-Durchsicht ist 2c-ii (siehe „Später“).

**Backend (`modules/imkerei`, keine Migration, `id` ist schon `TEXT PRIMARY KEY`):**
- `POST /api/inspections`: Schickt der Client eine `id`, die es schon gibt, und gehört die Durchsicht demselben `hiveId` und hat sie `created_by_sub` = Aufrufer, antwortet der Server mit `200` und `{"id","hiveId","status","date"}` des gespeicherten Stands. Er ändert nichts, legt keine Aktionen und keine Rähmchen-Änderung noch einmal an. Sonst bleibt es bei `409`. Die Rechteprüfung (`writableHive`) läuft wie heute vorher. Das gilt in `store.createInspectionTx` (z. B. Fehler `ErrReplay` oder Rückgabe-Flag). `InspectBatchHive` behält bei vergebener ID vorerst `409` (2c-ii).
- `POST /api/quick-checks`: neues optionales Feld `id` (UUID, kleingeschrieben gespeichert, keine UUID ergibt `400`). Es gelten dieselben Regeln: Wiederholung durch dieselbe Person mit demselben `hiveId`/`apiaryId` ergibt `200` mit der gespeicherten Schnellkontrolle, sonst `409`. Ohne `id` vergibt der Server sie wie heute.
- Tabellengetriebene Tests in `internal/api/inspections_test.go` und `quickchecks_test.go`. README: Abschnitte „Durchsichten“, „Schnellkontrolle“, API-Tabelle, „Stand“ und Oberfläche.

**Speicher-Stelle (`web/imkerei/src/lib/save.ts`):**
- `newId()`: `crypto.randomUUID()`, ohne sicheren Kontext UUID v4 aus `crypto.getRandomValues`.
- `SaveCommand` ist ein reines JSON-Objekt `{ id, kind: 'inspection.create' | 'inspection.update' | 'quickCheck.create', method, path, body, createdAt }` und damit für 2g ohne Umbau speicherbar. Bauer: `createInspectionCommand(input)` (setzt `body.id = newId()`, wenn keine da ist), `updateInspectionCommand(id, patch)`, `createQuickCheckCommand(input)` (setzt `body.id`).
- `submit(cmd)` sendet über den bestehenden `request` aus `lib/api.ts`. `200` und `201` sind Erfolg. Fehler kommen wie bisher als `ApiError` (`0` = kein Netz), damit 2g genau dort einhaken kann.
- Hooks `useSubmit()` in `api/hooks.ts` machen danach `['inspections']`, `['hives']`, `['actions']`, `['round', apiaryId]` und `['quick-checks']` ungültig.
- **Wiederholen benutzt denselben Befehl** (dieselbe `id`). Ein neuer Befehl entsteht nur bei einer neuen Eingabe.
- Umgestellt werden alle `POST`/`PATCH /api/inspections` der Oberfläche: Formular anlegen/bearbeiten, Planen, Verschieben, Absagen. `api.createInspection`/`updateInspection` fallen weg.

**Stand-Modus (`/apiaries/:id/round`, `src/pages/round/…`, Vorlage Stockkarte `pages/round`):**
- Daten aus `GET /api/today/round/{apiaryId}`, Schlüssel `['round', apiaryId]`. Kopf: Stand, Fortschritt „2 von 5“, Volk-Name, ‹ › zum Blättern. Ohne aktive Völker: „Keine aktiven Völker an diesem Stand“.
- Je Volk Kacheln: „Königin gesehen“ (ja/nein), „Stifte“ und „Schwarmzellen“ (je offen → ja → nein), „Sanft“. Dazu Stepper für Brut- und Futterrähmchen (0–30, je ±1). Vorbelegung wie `initialDraft` von Stockkarte: Sanftmut und Rähmchen aus `last`, mit dem Hinweis „Vorbelegt aus der Durchsicht vom <Datum>“.
- Umrechnung wie `toObservations` von Stockkarte, ohne `broodPattern`, Fotos, KI, Sprache und Wetter: `queenSeen`, `eggsFrames`, `swarmCells`/`queenCells`, `cappedBroodFrames`, `honeyFrames` und `additionalObservations` mit `calm` oder `defensive`.
- „Speichern und weiter“ wählt so:
  - Gibt es eine in dieser Runde gespeicherte ID oder eine `openInspectionId`, geht ein `inspection.update` mit `{date: jetzt, isAllDay: false, status: 'COMPLETED', observations}` raus.
  - Sonst geht ein `inspection.create` mit Client-UUID raus.
  - Danach springt die Runde zum nächsten offenen Volk (`nextOpenIndex`).
- **Grenzen aus imkerei-sammel-2b4d:** Das Abzeichen „Fällig“ hängt nur an `status === 'warn'` (offen vor jetzt). Abgeschlossen wird aber `openInspectionId`, also auch eine später heute geplante Durchsicht ohne `warn`. Mit `doneInspectionId` gilt das Volk als erledigt: „Heute schon durchgesehen“ mit Link zur Durchsicht, keine zweite Durchsicht.
- Annahme: „heute“ ist der UTC-Tag des Servers wie in der README. Die Abweichung zwischen 00:00 und 02:00 Ortszeit bleibt bekannt (Folgejob Zeitzone).
- **„Jetzt nicht“** überspringt das Volk ohne Speichern. **„Später“** verlässt die Runde zum Stand. Ungespeicherte Änderungen am aktuellen Volk fragen vorher nach (native `<dialog>`, Fokus auf „Abbrechen“). Schon gespeicherte Völker bleiben gespeichert.
- Am Ende kommt „Runde fertig: n von m Völkern in x Minuten“ mit „Zurück zum Stand“.
- Einstieg: Knopf „Runde starten“ am Stand (`/apiaries/:id`), nur mit `imkerei.staende.schreiben`, Rolle ab `EDITOR` und mindestens einem aktiven Volk. Kein neuer Menü-Eintrag: `activeItem` liefert für den Weg schon „Stände“.

**Schnellkontrolle (`src/components/quick-check.tsx`, Vorlage `quick-check-dialog.tsx`, ohne Fotos):**
- Natives `<dialog>` mit Merkmalen als Umschalt-Chips (`ADDITIONAL_OBSERVATIONS` + `REMINDER_OBSERVATIONS`, `aria-pressed`) und Notiz (bis 2000). „Speichern“ ist erst mit einem Tag oder nicht leerer Notiz aktiv. Gesendet wird `quickCheck.create` mit `hiveId`, `apiaryId`, `date` jetzt und `id`.
- Einstiege: in der Runde je Volk „Schnellkontrolle“, am Volk im Kopf (ab `EDITOR`, nicht archiviert).
- Am Volk neuer Abschnitt **Schnellkontrollen** (`GET /api/quick-checks?hiveId=`, die neuesten 10) mit Datum, Verfasser, Tags und Notiz. Löschen gibt es nach Bestätigung ab `EDITOR` (`DELETE`, `204`).

**Für alle Oberflächen:** Alle Texte de + en über i18n, Ziele mindestens 48 px, nur Tokens aus `web/ui`. Ohne Netz sind Speichern und „Runde starten“ wie bisher aus und nennen den Grund (Offline-Speichern kommt in 2g). Fehler: `403` „Keine Berechtigung“, `404` „Nicht gefunden“, `409` „Diese Kennung ist schon vergeben – bitte neu erfassen“ (dann neuer Befehl), `0` „Keine Verbindung – erneut versuchen“ mit demselben Befehl.

## Nicht im Umfang
- Sammel-Durchsicht in der Oberfläche und Idempotenz von `…/inspect` (2c-ii).
- Offline-Warteschlange und IndexedDB (2g).
- Seite „Heute“ und Menü-Eintrag dafür.
- Fotos, KI, Sprache, Wetter, Brutbild, Waben-Analyse, Schnellkontrolle für den ganzen Stand ohne Volk.
- Zeitzone des Vereins im Backend.
- Keine Kern-Migration, keine Modul-Migration.

## Akzeptanzkriterien
1. Go: Zwei gleiche `POST /api/inspections` mit derselben `id`, Person und `hiveId` ergeben `201`, dann `200` mit gleicher Antwort. Es gibt danach genau eine Durchsicht und die Aktionen nur einmal. Die Rähmchen der Brutzarge ändern sich nur einmal.
2. Go: Dieselbe `id` durch eine andere Person (Helfer) oder für ein anderes Volk ergibt `409`. Ein `VIEWER` bekommt `403`/`404` wie bisher, auch bei Wiederholung.
3. Go: `POST /api/quick-checks` mit `id` ergibt `201`, die Wiederholung `200` (eine Zeile). Keine UUID ergibt `400`, die `id` einer anderen Person `409`. Ohne `id` verhält sich der Endpunkt unverändert.
4. vitest `lib/save.test.ts`: Befehle sind `JSON.parse(JSON.stringify(cmd))`-stabil. `createInspectionCommand` vergibt eine UUID v4 und behält eine vorhandene. `newId()` funktioniert ohne `randomUUID`. Ein Wiederholen nach `ApiError(0)` sendet dieselbe `id`.
5. vitest (Quelltext-Test wie `no-fixed-colors.test.ts`): Außer `lib/save.ts` ruft keine Datei `POST`/`PATCH` auf `/api/inspections` oder `POST` auf `/api/quick-checks` auf.
6. vitest Runde (`round.test.tsx`, gemockte Antworten):
   - Vorbelegung aus `last` stimmt.
   - Mit `openInspectionId` (Status `ok`) geht `PATCH` an diese ID und kein `POST`.
   - Ohne offene Durchsicht geht `POST` mit Client-UUID; ein zweites Speichern desselben Volks geht als `PATCH` an dieselbe UUID.
   - `warn` zeigt „Fällig“, `doneInspectionId` zeigt „Heute schon durchgesehen“ ohne Speichern-Knopf.
   - „Jetzt nicht“ speichert nichts, „Später“ fragt nur bei Änderungen.
7. vitest Schnellkontrolle: „Speichern“ ist ohne Tag und Notiz (nur Leerzeichen) aus. Der Body enthält `id`, `hiveId`, `apiaryId`, `tags`, `note` getrimmt-leer weggelassen.
8. vitest: Formular, Planen, Verschieben und Absagen senden über `submit`. Ein neues Formular schickt eine `id`. Die bestehenden Tests bleiben grün.
9. Browser `web/e2e/flows/imkerei/am-stand.spec.ts`:
   - Stand mit zwei Völkern anlegen, bei Volk 1 eine Durchsicht für heute planen.
   - „Runde starten“. Volk 1: Kacheln und Stepper setzen, „Speichern und weiter“. Volk 2: „Schnellkontrolle“ mit Tag und Notiz, dann „Jetzt nicht“.
   - Die Abschluss-Seite zeigt „1 von 2“. Am Volk 1 ist die geplante Durchsicht jetzt abgeschlossen (keine zweite). Am Volk 2 steht die Schnellkontrolle.
   - `grundablauf` und `planung` bleiben grün.
10. `./scripts/check` ist grün, die README ist nachgezogen.

## Sicherheit & Datenschutz
- Rechte unverändert: Die Wiederholung prüft Rolle und Recht vor dem Vergleich. Eine fremde `id` verrät nur `409`, nicht den Inhalt. Die Antwort bei Wiederholung zeigt nur, was die Person ohnehin lesen darf (eigener Eintrag).
- Die Client-UUID ist zufällig und nicht personenbezogen. Es gibt keine neue Datenart, keine Änderung an `/vos/records`, Löschfristen wie bisher (Verfasser-Kennung, Notizen der Schnellkontrolle).
- In 2c-i wird nichts im Browser gespeichert (kein `localStorage`, kein IndexedDB). Notizen und Tags kommen nie in Logs, auch nicht bei `409`.
- Modulgrenzen: nur Modul-API, kein Kern-Paket.

## Bedienung
Die Runde ist ein Assistent: Je Volk gibt es „Speichern und weiter“, „Jetzt nicht“ (Volk überspringen) und im Kopf „Später“ (Runde verlassen). Große Kacheln (mindestens 76 px hoch) und Stepper-Knöpfe (mindestens 48 px) sind für Handschuhe gedacht. Fortschritt und gespeicherter Name werden über `aria-live` angesagt, der Fokus geht beim Volkswechsel auf den Volk-Namen. Der Dialog der Schnellkontrolle hat „Abbrechen“, Escape schließt ihn. Alle Texte stehen in `locales/de.json` und `en.json`.

## Vorbild
Stockkarte `apps/frontend/src/pages/round` (`round-state.ts`, `round-controls.tsx`) und `hive-detail-page/quick-check-dialog.tsx`, entschlackt. Übernommen werden Zustandslogik, Kacheln, Stepper und Umrechnung. Die Idempotenz über eine Client-ID folgt dem üblichen Muster „PUT/POST mit Client-Schlüssel“ (wie Stripe-Idempotency-Keys), hier ohne eigene Tabelle über den Primärschlüssel.

## Später
- **2c-ii Sammel-Durchsicht:** Liste und Anlegen (Völker wählen und ordnen), Start, `current` mit Position und Fortschritt, Überspringen, Volk abbrechen, `…/inspect` über `submit`. Dazu im Backend die Idempotenz von `inspect` (Wiederholung mit derselben Durchsicht-ID → `200` mit `next`) und eine optionale Client-`id` für `POST /api/batch-inspections`. Den Ablauf `am-stand.spec.ts` erweitern.
- 2g: `submit` legt Befehle bei `ApiError(0)` in eine IndexedDB-Warteschlange.
- Seite „Heute“ mit Menü-Eintrag, Schnellkontrolle am Stand ohne Volk, Notiz in der Runde.
