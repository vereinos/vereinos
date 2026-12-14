# Imkerei 2g-i: Runde und Schnellkontrolle ohne Netz

## Ziel
Am Bienenstand gibt es oft kein Netz: Heute sind „Speichern und weiter“ in der Runde und die Schnellkontrolle dann gesperrt, und nach einem Netzfehler mit geänderter Eingabe droht eine doppelte Durchsicht. Danach startet die App auch ohne Netz, zeigt die Runde der zuletzt geladenen Stände, legt Durchsichten und Schnellkontrollen in einer Warteschlange im Browser ab und überträgt sie automatisch mit derselben Kennung, sobald wieder Netz da ist. Konflikte bleiben sichtbar, bis die Imkerin entscheidet.

## Umfang
- **Warteschlange** `web/imkerei/src/lib/queue.ts`: IndexedDB `imkerei-offline` (Version 1) mit den Stores `meta` (`account`, `rights`, Zeitstempel), `commands` (der `SaveCommand` unverändert plus `{state: 'waiting'|'sending'|'conflict', status?, label: {hiveName, apiaryName}, attempts, nextTryAt}`) und `snapshots`. Nur die Arten `inspection.create`, `inspection.update` und `quickCheck.create`; `batch.inspect` bleibt online-only (2g-ii). Höchstens 200 Einträge; danach sagt die Oberfläche „Warteschlange voll – bitte erst übertragen“.
- **Speicher-Stelle** (`useSubmit` in `api/hooks.ts`, `lib/save.ts` bleibt die einzige Schreibstelle, `save-only.test.ts` hält das weiter fest): Ohne Netz (`navigator.onLine === false`) oder bei Status `0` wandert der Befehl mit seiner `id` in die Warteschlange und gilt für die Oberfläche als „Ohne Netz gespeichert“; die Runde geht zum nächsten Volk. Damit wird ein Befehl nach einem Netzfehler nie mit neuer `id` neu gebaut (löst Folge aus imkerei-am-stand-94f0).
- **Abgleich** (`lib/sync.ts`): beim Start, bei `online`, bei `visibilitychange` sichtbar und alle 30 s, solange Einträge warten und Netz da ist. Streng nacheinander nach `createdAt` (ein `PATCH` auf eine offline angelegte Durchsicht kommt so nach ihrem `POST`), nur in einem Tab (`navigator.locks.request('imkerei-sync')`, ohne Web Locks ohne Sperre – Wiederholungen sind idempotent). Antworten: `200`/`201` → Eintrag löschen, danach `invalidateSaved`; `0`, `5xx`, `429` → stehen lassen, Wartezeit 30 s bis 10 min verdoppelnd; `401` → Abgleich anhalten, ohne eigene Umleitung und ohne Löschen (die normale Anmeldung übernimmt); `400`, `403`, `404`, `409`, `413` → `conflict` mit Status, die folgenden Einträge desselben Volks warten mit (Reihenfolge), andere Völker laufen weiter.
- **Konto-Bindung:** `GET /api/me` liefert zusätzlich `account` = Base64url der ersten 16 Byte von SHA-256(`"imkerei-offline\x00" + sub`) (`modules/imkerei/internal/api/apiaries.go`, Test). Der Browser speichert nur diesen Wert, nie `sub`. Weicht er beim nächsten erfolgreichen `/api/me` ab, löscht die App die ganze Datenbank, bevor sie Daten zeigt.
- **Stammdaten offline** (`snapshots`): Bei erfolgreichem `GET /api/apiaries` je Stand nur `{id, name, role}` (keine Koordinaten, kein Ort); für Stände mit Rolle ab `EDITOR` und Recht `imkerei.staende.schreiben` die Antwort von `GET /api/today/round/{id}` (höchstens 20 Stände, höchstens alle 15 min, außerdem bei jedem Öffnen der Runde). Ohne Netz liefern `useApiaries`, `useRound` und `useMe` (Name, Rechte aus `meta`) aus dem Schnappschuss; Stand-Liste und Stand-Seite zeigen dann nur Name und „Runde starten“ mit dem Hinweis „Ohne Netz – Stand vom <Zeit>“. Ist der Schnappschuss nicht vom heutigen Kalendertag des Geräts, gilt `doneInspectionId` als `null`.
- **App ohne Netz:** Der vorhandene Service Worker (`public/sw.js`) bleibt bei „nur die App-Hülle“; er cacht weiter keine API-Antwort. Leiste (`topbar.v1.js`) und Menü (`nav.v1.js`) des Kerns fehlen offline; die App rendert ohne sie (Brotkrumen bleiben) und lädt die Skripte nach, sobald `/api/me` online gelingt.
- **Anzeige** (`components/queue-status.tsx`, Seite `/queue` „Warteschlange“, kein Menü-Eintrag): Chip unter der Leiste „n warten auf Übertragung“ / „Wird gesendet …“ / „n Konflikte“ (`aria-live="polite"`), Link zur Seite. Die Seite listet je Eintrag Art, Volk, Stand, Erfassungszeit, Zustand und Grund (i18n je Status: z. B. 403 „Keine Berechtigung mehr für diesen Stand“, 404 „Volk oder Durchsicht gibt es nicht mehr“, 409 „Kennung schon vergeben“), Knöpfe „Jetzt senden“, „Verwerfen“ (Bestätigungsdialog) und bei Konflikten „Neu erfassen“ (zum Volk, online). Keine Kennungen (`id`) in der Anzeige.
- Schnellkontrolle in der Runde ist offline erfassbar; ihre Liste früherer Kontrollen zeigt offline „Ohne Netz nicht verfügbar“.
- **Datenschutz-Doku:** README „Speichern“, „Datenarten“ (Zeile Browser) und `/vos/records` (`internal/api/vos.go`, neuer Eintrag `offline-queue`, Speicher Browser) ergänzen; `docs/browserpruefung.md` anpassen.
- **Browserprüfung** `web/e2e/flows/imkerei/offline.spec.ts`: Stand online öffnen, `context.setOffline(true)`, in der Runde ein Volk speichern und eine Schnellkontrolle erfassen, Chip „2 warten“, `setOffline(false)`, Chip verschwindet, Durchsicht und Schnellkontrolle stehen am Volk. Neuladen ohne Netz über den Service Worker zusätzlich prüfen, wenn das im Runner verlässlich geht; sonst bleibt der Punkt in `browserpruefung.md` ungeprüft mit Begründung in `build.md`.

## Nicht im Umfang
Sammel-Durchsicht offline und idempotentes Anlegen/`start`/`skip`/Auslassen (2g-ii); volles Durchsicht-Formular, Planen, Aktionen, Zargen, Ableger offline; Stand-Detail mit Völkerliste offline; Hintergrund-Sync im Service Worker (Background Sync API); Verschlüsselung im Browser (siehe unten); Kern-Änderungen.

## Akzeptanzkriterien
1. Ohne Netz speichert „Speichern und weiter“ in der Runde: der Befehl liegt in IndexedDB, die Runde springt weiter, „Ohne Netz gespeichert“ wird angesagt (Test mit `fake-indexeddb`).
2. Ein Netzfehler (Status 0) bei Netz-an legt denselben Befehl mit derselben `id` ab; nach Wiederkehr wird genau dieser gesendet (Test: zwei Versuche, gleiche `id`).
3. Abgleich sendet nach `createdAt`, löscht bei 200/201, setzt bei 403/404/409/400 `conflict` und hält spätere Einträge desselben Volks zurück, andere nicht (tabellengetriebener Test).
4. Bei `401` bleibt die Warteschlange erhalten; `signIn()`/`clearLocalDrafts()` löschen sie nicht (Test).
5. `/api/me` mit anderem `account` als in `meta` löscht Warteschlange und Schnappschüsse vor der ersten Anzeige (Test); Go-Test: `account` ist stabil je `sub`, enthält `sub` nicht und unterscheidet zwei `sub`.
6. Einträge älter als 14 Tage (ab `createdAt`) und Schnappschüsse älter als 7 Tage werden beim Start und vor jedem Abgleich gelöscht (Test mit fester Uhr).
7. Schnappschüsse enthalten keine Koordinaten, keinen Ort, keine Notizen (Test über die gespeicherten Objekte).
8. Ohne Netz startet die App aus dem Cache, zeigt die Stand-Liste aus dem Schnappschuss und öffnet die Runde, auch wenn `topbar.v1.js`/`nav.v1.js` nicht laden (Komponententest; Browserprüfung soweit machbar).
9. Seite `/queue`: „Verwerfen“ nach Bestätigung entfernt den Eintrag; keine `id` im DOM (Test).
10. Ohne IndexedDB (Öffnen scheitert) verhält sich die App wie heute: offline gesperrt mit Grund (Test).
11. `sw.test.ts` zeigt weiter: keine `/api`-Antwort im Cache. `./scripts/check` grün; Browserprüfung `imkerei/offline` grün.

## Sicherheit & Datenschutz
- Speicherung im Browser ist freigegeben (Entscheidung 2026-10-30). Inhalt: Befehle (Beobachtungen, Datum, bei der Schnellkontrolle Notiz-Freitext, kann Personen nennen), Volk- und Standname, `account`-Hash, Rechte. Zweck: Übertragung nach Netzausfall; Löschung nach Übertragung, beim Verwerfen, bei Kontowechsel, nach 14 Tagen (Schnappschüsse 7 Tage). Eintrag in README und `/vos/records`.
- **Verschlüsselung – Entscheidung: keine eigene.** Ein Schlüssel nur im Speicher ist nach Neuladen ohne Netz weg (genau der Fall, für den die Warteschlange da ist); ein Schlüssel vom Server ist offline nicht erreichbar; ein nicht exportierbarer `CryptoKey` in derselben IndexedDB schützt nicht gegen Code im Ursprung und liegt beim Kopieren des Profils mit dabei. Schutz kommt aus Ursprungs-Trennung (Modul-Subdomain), Geräteverschlüsselung, kurzen Fristen und knappem Inhalt.
- Kennungen der Warteschlange erscheinen nie in der Oberfläche, Logs oder Fehlermeldungen (Folge aus 94f0). Nichts aus der Warteschlange in `console`.
- Rechte prüft weiter nur der Server; offline gespeicherte Rechte steuern nur die Anzeige. Ein Rechteentzug zeigt sich beim Abgleich als Konflikt.
- **Restrisiko** (in README): Nach Abmelden im Kern bleiben Warteschlange und Schnappschüsse auf dem Gerät, bis dort das Modul mit einem anderen Konto geöffnet wird oder die Frist abläuft; wer das Gerät offline öffnet, sieht sie. Einen Abmelden-Knopf im Modul gibt es nicht (sdk/topbar.md). Bei Kontowechsel gehen unübertragene Einträge der vorigen Person verloren. `/vos/erase` erreicht den Browser nicht.

## Bedienung
Kein neuer Assistent; die Runde behält „Später“ und „Jetzt nicht“. Alle Texte (Chip, Seite, Gründe, Hinweise) über i18n in `de` und `en`, Material-3-Tokens, Ziele ≥ 48 px, Zustände per `aria-live`.

## Vorbild
Stockkarte (PWA, Runde); Muster „Outbox“ mit Idempotenz-Schlüssel wie bei Offline-First-Apps – wir übernehmen nur Reihenfolge, Wiederholung mit gleicher Kennung und sichtbare Konflikte, keinen Sync-Framework-Code.

## Später
- 2g-ii: Sammel-Durchsicht offline – `batch.inspect` in die Warteschlange, Anlegen/`start`/`skip`/Auslassen mit Client-ID idempotent (Backend), Schnappschuss der Sammel-Durchsicht.
- Volles Durchsicht-Formular und Stand-Detail mit Völkern offline; Abmelden im Modul, das die Warteschlange vorher leert oder warnt; Background Sync im Service Worker.
