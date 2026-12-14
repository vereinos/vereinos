# Build imkerei-behandlungen-ui-d0e7

## Runde 1
Status: FERTIG
Commits: 32b918e Imkerei UI: treatments as actions and own treatment products
Geändert:
- `web/imkerei/src/types/treatments.ts` (neu): `TreatmentProduct`, `TreatmentProductInput`, `TREATMENT_UNITS`, `PHYSICAL_FORMS`, `APPLICATION_METHODS`, Grenzen, `treatmentUnitOf`, `keeperProducts` (Gruppen eigene/Halterin je nach fremdem Stand); `types/index.ts` exportiert sie.
- `types/actions.ts`: `TREATMENT` in `EDITABLE_ACTION_TYPES` (nach `FEEDING`).
- `lib/api.ts`, `api/hooks.ts`: `useTreatmentProducts(apiaryId)`, `useOwnTreatmentProducts()`, `useCreate/Update/DeleteTreatmentProduct`; Schlüssel `['treatment-products', …]`, Invalidierung über das Präfix (beide Listen). Nur Query-Cache, nichts auf dem Gerät.
- `components/treatment-fields.tsx` (neu, Vorlage im Kopf): Felder, Validierung nach Serverregeln, Wartezeit-Hinweis „Wartezeit: N Tage[, bis <Datum>]“, Einheit aus `defaultUnit`, `treatmentDetails` (unverändert → Details von `initial` unverändert; sonst neue Details mit übernommener Milbenzählung; verschwundenes Mittel → „Anderes Mittel“ mit gespeichertem Namen).
- `components/action-form.tsx`: Art Behandlung, neue Props `treatmentProducts`, `treatmentProductsStatus`, `foreign`; ohne Netz bei Art Behandlung Speichern aus mit „Behandlungen nur mit Netz.“ (`aria-describedby`).
- `components/hive-actions.tsx`, `pages/hive-detail.tsx`: Mittel laden, wenn der Dialog offen ist; `foreign = role !== 'OWNER'`.
- `pages/inspection-form.tsx`, `pages/batch/batch-inspect.tsx`: Mittel im Dialog, `foreign` durchgereicht; Speichern ohne Netz aus, solange eine neue/geänderte Behandlung in den Aktionen ist (`hasNewTreatment`).
- `lib/actions.ts`: `sameAction`, `hasNewTreatment`; `actionSummary` hängt „Ch. <Charge>“ an, `pcs` als „Stk.“.
- `pages/treatment-products.tsx` (neu, Muster feed-types): eigene und eingebaute Mittel, Anlegen/Ändern im Modal, Löschen mit Bestätigung, `409` → „Name schon vergeben.“ am Feld; Knöpfe nur mit Schreibrecht, ohne Netz aus.
- `lib/nav.ts`, `app.tsx`: Menüeintrag „Behandlungsmittel“ und Route.
- `locales/de.json`, `en.json`: alle neuen Texte.
- Tests: neu `treatments.test.tsx` (17 Tests, AK 1–8), `lib/actions.test.ts`, `lib/nav.test.ts`, `app-nav.test.tsx`, `i18n.test.tsx` (Namen und fehlende Schlüssel für Behandlungen), `boxes-actions.test.tsx` (Behandlung jetzt bearbeitbar); `test/fake-server.ts` mit `/api/treatment-products`, eingebauten Mitteln und Kopie von Name/Wartezeit.
- `web/e2e/flows/imkerei/behandlungen.spec.ts` (neu) und `grundablauf.spec.ts` (vier Menüeinträge).
- `modules/imkerei/README.md`: Stand, Menü, Weg `/treatment-products`, Absatz „Behandlung“, „Aktionen in der Oberfläche“.

Prüfungen:
- `./scripts/check` – grün (Exit 0), vitest imkerei 32 Dateien / 757+ Tests grün.
- `./scripts/browsercheck` komplett – grün (Exit 0), 57 Tests, Bericht: `/home/[geschwärzt]/vereinos/.worktrees/imkerei-behandlungen-ui-d0e7/.cache/browsercheck/voll-1/report.md`.

Review-Punkte: – (Runde 1)

Abweichungen / Hinweise für Reviewer:
- Rolle für die Gruppen: Der Server liefert mit `apiaryId` eingebaute, eigene (`userId` gesetzt) und am fremden Stand die der Halterin (`userId:null`). Der Dialog bekommt `foreign` (Rolle ≠ `OWNER`) und zeigt am fremden Stand nur die Mittel der Halterin, sonst nur eigene – eigene Mittel des Helfers würde das Modul ablehnen.
- Mittel werden erst geladen, wenn der Aktionsdialog aufgeht (nicht bei jedem Seitenaufruf), damit Volk- und Offline-Seiten keine zusätzlichen Anfragen haben.
- Der Dialog sperrt Behandlungen ohne Netz auch an der Durchsicht; eine neue Behandlung kommt offline also gar nicht erst in die Liste. Die Sperre im Formular greift, wenn die Behandlung mit Netz hinzugefügt wurde und dann das Netz weg ist (Test im Sammel-Durchsicht-Formular).
- Geht eine Durchsicht mit neuer Behandlung *mit* Netz ohne Antwort verloren (Status 0), legt `lib/save.ts` sie wie bisher in die Warteschlange; `queue.ts`/`sync.ts` bleiben laut Spec unverändert.
- Echte Server-Ausgabe rundet ml (2,5 ml → „3 ml“, `ShownTreatmentQuantity`). Unverändert gespeichert gehen die Original-Details zurück; ändert man aber z. B. nur die Charge, wird die angezeigte (gerundete) Menge gesendet. Das entspricht dem Serververhalten bei geänderten Details, ist aber zu beachten. Der E2E-Ablauf nutzt deshalb 25 ml.
- Der 409-Fall ist nur im Unit-Test, nicht im E2E-Ablauf: Chrome loggt die abgelehnte Antwort in die Konsole (Befund „Konsole“), eine Ausnahme in `allow.ts` bräuchte einen Backlog-Folgejob.
- Mobil (Navigation Bar) wird „Behandlungsmittel“ als „Behandlungs…“ gekürzt (Screenshot im Bericht); Spec verlangt den Namen, UI-Review möge entscheiden.
- Stand-Liste hat weiterhin nur den Link „Futtersorten“ im Kopf (Stand-Liste nicht im Umfang).
