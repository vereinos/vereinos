## Runde 1
Status: FERTIG
Commits:
- 82bba01 imkerei: view and edit recent inspections offline
- d4fe649 e2e: volk-offline finds the feed types of the apiary on the device

Geändert:
- `modules/imkerei/internal/store/inspections.go` – `ErrChanged`, `SameInspection` (Felder, Status, Bewertung, Beobachtungen ohne Reihenfolge, Aktionen nach `sameAction`) für die Wiederholung ohne Schein-Konflikt.
- `modules/imkerei/internal/store/actions.go` – `touchInspection`: `PUT`/`DELETE /api/actions/{id}` einer Aktion mit `inspection_id` setzen `inspections.updated_at`.
- `modules/imkerei/internal/api/inspections.go` – `updatedAt` in Liste/Detail und in der `PATCH`-Antwort; `ifUpdatedAt` im `PATCH` (Rechte zuerst, ungültig/`null` → `400`, abweichend → `200` ohne Schreiben oder `409`), kombinierbar mit `ifOpen`; im `POST` `400` (strenges Dekodieren).
- `modules/imkerei/internal/api/apiaries.go` – `ErrChanged` → `409 "inspection has changed"`.
- `modules/imkerei/internal/api/vos.go`, `vos_test.go` – `/vos/records` `offline-queue`: Zweck und Kategorien (3 Durchsichten je Volk aus 90 Tagen, höchstens 300 je Stand, mit Notizen, ohne Verfasser; eigene Futtersorten).
- `modules/imkerei/internal/api/inspections_ifupdated_test.go` (neu), `inspections_test.go`, `testdata/inspection-{get,list}.json` – Tabellentests AK 1/2, Goldens mit `updatedAt`.
- `web/imkerei/src/lib/insp-local.ts` (neu) – `inspKey`, `storedOnly`, `applyUpdate`, `localInspection(s)`, `followUpdate`, `changedFields`.
- `web/imkerei/src/lib/offline.ts` – `saveInspections`, `saveFeedTypes`, `offlineFeedTypes`, `refreshInspection`; `refreshRounds` mit Loader-Objekt; `saveApiaries` räumt `insp:`/`feed:` auf.
- `web/imkerei/src/lib/queue.ts` – `replaceOrAdd` unter `withSyncLock`.
- `web/imkerei/src/lib/save.ts` – `updateInspectionCommand(id, input, ifUpdatedAt)`, `isEdit`.
- `web/imkerei/src/lib/sync.ts` – Backlog-Fehler behoben (`force` während eines Laufs merkt einen erzwungenen Folgelauf vor); `followUpdate` nach Erfolg; `sendOver` für „Meine Änderung anwenden“.
- `web/imkerei/src/lib/api.ts`, `types/index.ts` – `completedOfApiary`, Konto-Header für `inspection`/`feedTypes`; `Inspection.updatedAt/temperature/weatherConditions/offlineAt`.
- `web/imkerei/src/api/hooks.ts` – `useInspection` mit eigenem Schlüssel `['inspections', id, 'local', <Zustand der Änderungen>]` und Gerät vor Cache bei Status 0 (ohne Netz `staleTime` 0); `useLocalInspections`, `useTakeServer`; `useFeedTypes` mit `feed:`; `useKeepHives`/`useApiaries` schreiben `insp:`/`feed:`; `queued` nutzt `replaceOrAdd` für Änderungen.
- Seiten: `inspection-form.tsx` (Bearbeiten mit `useFormHive`, `queue`, Gruppe `edit:<id>`, Sperre bei Konflikt, `409` → `error.conflict`), `inspection-detail.tsx` (Offline-Ansicht, Ansage), `hive-detail.tsx` („Letzte Durchsichten“ offline; dazu Rückfall der Liste einer schon geladenen Volk-Seite, s. u.), `queue.tsx` (Gründe, beide Knöpfe, Dialog), `components/badges.tsx` (`EditMark`).
- `locales/de.json`, `en.json` – neue Texte; Offline-Banner nennt „geänderte Durchsichten“.
- Tests: `edit-offline.test.tsx` (neu, AK 3–8 und Online-409), `feed-types-archive.test.tsx` (zählt nur noch Abrufe ohne Konto-Header, weil jetzt auch `feed:` lädt), `test/fake-server.ts` (`updatedAt`, `ifUpdatedAt`).
- E2E: `web/e2e/flows/imkerei/bearbeiten-offline.spec.ts` (neu, zwei Abläufe), `volk-offline.spec.ts` (Futtersorten kommen jetzt aus `feed:`, der Hinweis „konnten nicht geladen werden“ entfällt).
- Doku: `modules/imkerei/README.md` (PATCH `ifUpdatedAt`, Ohne Netz, Datenarten), `docs/browserpruefung.md`.

Prüfungen:
- `./scripts/check` – grün (Exit 0), zuletzt nach dem zweiten Commit. Keine sporadisch roten Tests beobachtet.
- vitest imkerei: 27 Dateien, 669 Tests grün (davon 21 in `edit-offline.test.tsx`).
- `./scripts/browsercheck --flow imkerei/bearbeiten-offline` – grün (`.cache/browsercheck/edit3/report.md`), `--flow imkerei/volk-offline` grün (`volk1`).
- `./scripts/browsercheck` komplett – Exit 0, 45 Tests grün (alle 9 Abläufe × Projekte, inkl. `bearbeiten-offline`, `volk-offline`, `planung-offline`, `offline`, `grundablauf`): `WT/.cache/browsercheck/full2/report.md`.
- Umgebung: docker-Shim mit `DOCKER_BUILDKIT=0` nur im Scratchpad vorn im `PATH` (wie sdk-modul-menue-65b6). Testcontainer `vos-test-core`/`vos-test-imkerei` nicht angefasst, kein Prune, kein Push.

Review-Punkte: – (Runde 1)

Abweichungen und Hinweise für Reviewer:
- **409-Körper:** wie bei `ifOpen` im gemeinsamen Fehlerformat `{"statusCode":409,"message":"inspection has changed","error":"Conflict"}` statt wörtlich `{"error":"inspection has changed"}`; README nennt es wie bei `ifOpen`.
- **Gruppe `edit:<id>`:** Änderungen einer Durchsicht bilden eine eigene Gruppe. So geht eine neue Änderung mit Netz in die Schlange (und ersetzt dort), solange eine Änderung derselben Durchsicht wartet, und ein Konflikt hält nur Änderungen dieser Durchsicht auf, nicht andere Einträge des Volks.
- **`replaceOrAdd` merged den Body:** `{...alt, ...neu, ifUpdatedAt: alt}`. Ohne das ginge z. B. eine Aktions-Änderung der ersten Bearbeitung verloren, wenn die zweite nur die Notiz ändert (das Formular sendet `actions` nur, wenn sich die Aktionen geändert haben). Ersetzt werden nur Einträge mit `ifUpdatedAt` (`isEdit`), nicht das Abschließen einer geplanten Durchsicht durch die Runde.
- **Weiterer Bereich „Status“** im Dialog „Meine Änderung anwenden“ (neben Datum, Notizen, Beobachtungen, Wetter, Aktionen), weil das Formular auch den Status sendet.
- **Schon geladene Volk-Seite ohne Netz:** War die Volk-Seite vorher mit Netz geladen, zeigt die App weiter deren Stand (bestehendes Verhalten); die Liste „Durchsichten“ zeigt bei Status 0 jetzt die Durchsichten des Geräts mit „Ohne Netz nur die letzten Durchsichten auf diesem Gerät.“ statt der Fehlermeldung. Das fand erst die Browserprüfung (Ablauf 1 besucht das Volk vorher online); vitest deckt es ab.
- **Schon geladene Durchsicht ohne Netz:** `useInspection` liest ohne Netz bei jedem Besuch neu (`staleTime` 0), damit wartende Änderungen und die Offline-Ansicht (ohne „Löschen“) erscheinen statt des Caches.
- **`markOverdue`** setzt `updated_at` weiterhin nicht (Test vorhanden).
- **Bewertung:** Die Projektion verwirft `score`, sobald eine Änderung Beobachtungen setzt (der Server rechnet neu); nach dem Abgleich bleibt sie im Schnappschuss weg, bis er neu geschrieben wird.
- **Browserprüfung, Konflikt-Ablauf:** Wie in dfdd laufen Offline-Änderung, `409` und „Meine Änderung anwenden“ im zweiten, nicht überwachten Kontext (Chrome meldet abgelehnte Antworten in der Konsole). Deshalb bekommt der Dialog „Meine Änderung anwenden“ dort kein `vos.check`; vitest prüft ihn. Vor dem Check der Volk-Seite in Ablauf 1 scrollt der Ablauf nach oben, weil sonst die fixierte Leiste nach dem Klick die Brotkrumen überdeckt (axe `target-size`, ein Artefakt der Scroll-Position, nicht der Seite).
- „Server-Stand übernehmen“ verwirft ohne Rückfrage (die Bezeichnung sagt, was passiert); ohne Netz wird nur verworfen, `insp:` bleibt beim letzten Server-Stand.
