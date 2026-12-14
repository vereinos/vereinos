## Runde 1
Status: FERTIG
Commits: e5a0997 imkerei: open a hive and add an inspection without network
Geändert:
- `web/imkerei/src/lib/offline.ts` – `offlineHiveById` (sucht in allen frischen `hives:*`), `offlineHives` (Liste eines Stands), gemeinsames `minimalHive`; auch `offlineHive` (Sammel-Durchsicht) trägt jetzt `offlineAt`, damit ein dort gecachtes minimales Volk auf der Volk-Seite nie als volles Volk erscheint.
- `web/imkerei/src/types/index.ts` – `Hive.offlineAt?` (nur Client).
- `web/imkerei/src/api/hooks.ts` – `useFormHive(id, apiaryId?)` fällt ohne `apiaryId` auf `offlineHiveById` zurück, `staleTime: fresh(10s)` (Schnappschuss sofort veraltet → lädt bei Netz neu); `useOfflineHives`; `useReplaceBoxes` macht zusätzlich `keys.formHive` ungültig (die Volk-Seite liest jetzt diesen Schlüssel).
- `web/imkerei/src/pages/hive-detail.tsx` – liest `useFormHive(id)`; mit `offlineAt` schlanke Ansicht (Brotkrumen, Status, `SnapshotHint`, „Durchsicht erfassen“/„Schnellkontrolle“ bei `editHives`, Link „n Einträge dieses Volks warten auf Übertragung“ → `/queue`, Hinweis „nur mit Netz“). Ansagen in `<p role="status">` (beide Ansichten): Durchsicht über Router-State (danach mit `replace` gelöscht, damit Zurück/Neuladen sie nicht wiederholt), Schnellkontrolle über `onSaved(queued)`. `QuickCheckButton` bekommt immer `apiaryName`.
- `web/imkerei/src/pages/inspection-form.tsx` – `InspectionCreatePage` mit `useFormHive`, `InspectionForm queue`, Ziel `{hiveId, hiveName, apiaryName}`; `queued` → `/hives/:id` mit State, sonst `/inspections/:id`. `InspectionEditPage` unverändert.
- `web/imkerei/src/pages/apiary-detail.tsx` – offline Völker-Liste aus `hives:<apiaryId>` (nur `editHives` und `a.offline.hives`), online `useKeepHives` bei `editHives`.
- `web/imkerei/src/locales/{de,en}.json` – `hive.offline.*`; `offline.banner` nennt jetzt auch Durchsicht und Schnellkontrolle am Volk.
- `web/imkerei/src/hive-offline.test.tsx` – neue Tests zu AK 1–8.
- `web/imkerei/src/flows.test.tsx` – „gleiche id nach verlorener Antwort“ nutzt jetzt `503`, weil Status `0` laut AK 4 in die Warteschlange geht (dieser Fall steht im neuen Test).
- `web/imkerei/src/test/helpers.tsx` – `renderApp(...).go(path)` navigiert in der App mit demselben Query-Cache (für AK 7).
- `web/e2e/flows/imkerei/volk-offline.spec.ts` – neue Browserprüfung.
- `modules/imkerei/README.md`, `docs/browserpruefung.md` – Doku; `modules/imkerei/internal/api/vos.go` – nur Texte von `offline-queue` in `/vos/records` (Zweck, Kategorien: Durchsicht am Volk mit Aktionen), keine Logik.
Prüfungen:
- `./scripts/check` – grün, Exit 0 (vitest imkerei 24 Dateien / 621 Tests grün).
- `./scripts/browsercheck --flow imkerei/volk-offline` – Exit 0, 4 Projekte grün, 0 Befunde (`WT/.cache/browsercheck/volk1/report.md`).
- `./scripts/browsercheck` komplett – Exit 0, 29/29 Playwright-Tests grün (u. a. volk-offline, offline, sammel-offline, am-stand je 4 Projekte), 0 Befunde; Bericht `WT/.cache/browsercheck/full1/report.md` (die Tabelle dort listet nur am-stand, grundablauf und offline – Verhalten des Berichts, nicht dieses Jobs; die Playwright-Ausgabe zeigt alle grün). Hinweise (kein Fehler): axe ungeprüft 13, Ziele < 48 px mobil 23.
- Umgebung: docker-Shim mit `DOCKER_BUILDKIT=0` nur im Scratchpad vorn im `PATH` (wie sdk-modul-menue-65b6). Testcontainer nicht angefasst, kein Prune, kein Push.
- Kein sporadisch roter Test beobachtet.
Review-Punkte: – (Runde 1)
Abweichungen / Hinweise für Reviewer:
- `isOfflineData` gibt es im Code nicht; dieselbe Aufgabe hat `fromStore` in `api/hooks.ts`, das `offlineAt` schon erkennt – nichts zu ändern.
- „höchstens 20“: `offlineHiveById` begrenzt die Suche nicht künstlich (Schlüsselreihenfolge ist alphabetisch, eine Grenze würde willkürlich Völker verlieren). Die Zahl der `hives:*` ist durch die Stand-Liste begrenzt (`saveApiaries` löscht nicht mehr gelistete); `refreshRounds` schreibt höchstens 20, `useKeepHives` (Stand-Seite, Sammel-Durchsicht) ergänzt geöffnete Stände.
- Knopf heißt wie online „Durchsicht erfassen“ (`inspection.create`), nicht „Durchsicht anlegen“ wie in der Spec.
- Ansage Schnellkontrolle: „Schnellkontrolle für <Volk> ohne Netz gespeichert – wird später übertragen.“ (eigener Schlüssel `hive.offline.quickCheckQueued`, im Wortlaut der Spec und parallel zur Durchsicht-Ansage) statt des Runden-Texts „Ohne Netz gespeichert: Schnellkontrolle …“.
- Die Volk-Seite liest online jetzt `['hives', id, 'form']` statt `['hives', id]`. Alle Invalidierungen über `['hives']` erreichen ihn; `useReplaceBoxes` (setzt `keys.hive` direkt) macht ihn zusätzlich ungültig. `removeQueries(keys.hive(id))` trifft ihn per Präfix mit.
- Mit Netz und Status `0` wechselt „Durchsicht erfassen“ zur Volk-Seite statt eine Fehlermeldung zu zeigen (AK 4); ohne IndexedDB bleibt es beim alten Verhalten (`useSubmit`).
- In der Browserprüfung lädt der Ablauf die Stand-Seite online neu, damit die Volk-Seite ohne Netz wirklich aus dem Schnappschuss kommt (sonst läge das online geladene volle Volk noch im Cache).
