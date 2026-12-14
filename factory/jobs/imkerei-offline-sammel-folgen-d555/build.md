## Runde 1
Status: FERTIG
Commits: 567bc6d imkerei: small offline follow-ups (role gate, texts, queue)
Geändert:
- `web/imkerei/src/api/hooks.ts` – neue private Hook `useKeepable(id)` (lädt den Stand über `useApiary`, gibt die Id nur zurück, wenn die Antwort vom Modul kommt (kein `offline`) und `editHives(role)` gilt); `useKeepHives` und `useKeepPlans` nutzen sie, schreiben also selbst nie `hives:`/`insp:`/`feed:`/`plan:` ohne Schreibrecht. Hilfsfunktion `entriesOwner(wrongAccount)` ersetzt den doppelten Ternary in `editState` und `useQueuedCreate`.
- `web/imkerei/src/pages/apiary-detail.tsx` – eigene Rollenprüfung vor `useKeepHives/useKeepPlans` entfällt (liegt jetzt in der Hook).
- `modules/imkerei/internal/api/vos.go`, `vos_test.go` – offline-queue-Kategorien: „und der offenen Sammel-Durchsichten“ / „and the open batch inspections“; statt „die eigenen Futtersorten“ jetzt „die Futtersorten je Stand (am eigenen Stand die eigenen, am fremden die der Halterin oder des Halters; auch archivierte)“ bzw. en entsprechend; Test prüft beide Wortlaute.
- `web/imkerei/src/pages/queue.tsx` – `<p role="status">` in `EditConflict` zeigt „Aktueller Stand wird geladen …“ während `load()`.
- `web/imkerei/src/components/queue-status.tsx` – Chip nicht auf `/queue` (Live-Region bleibt).
- `web/imkerei/src/pages/inspection-form.tsx` – gesperrte Bearbeiten-Seite: zusätzlich „Zurück zur Durchsicht“ (`/inspections/<id>`), bei `foreign` + neuer, noch nicht übertragener Durchsicht „Zurück zum Volk“ (die Durchsicht gehört dann zu einem anderen Konto und ist für dieses nicht da).
- `web/imkerei/src/locales/de.json`, `en.json` – `queue.loadingCurrent`, `inspection.offline.backToInspection/backToHive`, `queue.discardGroupText_*` in zwei Sätzen.
- `web/imkerei/src/test/helpers.tsx` – Kommentar zum Ternary in `go` (zwei Überladungen von `navigate`).
- Tests: `batch-offline.test.tsx` (VIEWER über Direktlink auf `/apiaries/a1/batch/new` und `/batch-inspections/b1/inspect` → keine `hives|insp|plan|feed:`-Schnappschüsse; EDITOR → `feed:a1`, `hives:a1`, `insp:a1`; ohne Fix schlägt der VIEWER-Test fehl, geprüft), neuer Gruppentext; `edit-offline.test.tsx` (Ladehinweis mit zurückgehaltener Antwort, Link „Zurück zur Durchsicht“); `unsent-offline.test.tsx` (Link bei lockedNew führt zur Durchsicht, bei foreign zum Volk); `offline.test.tsx` (kein Chip auf /queue).
- `web/e2e/flows/imkerei/offline.spec.ts` – auf /queue wird jetzt „kein Chip“ geprüft statt „Chip verschwindet nach Netz“ (sonst wäre die Prüfung trivial wahr); Ende über `queue.empty`.

Je Punkt der Spec:
1. Rolle in `useKeepHives` – umgesetzt (siehe hooks.ts), auch `useKeepPlans`; vitest VIEWER/EDITOR.
2. `/vos/records` – umgesetzt, de/en, Test.
3. `/queue` – Ladehinweis, kein Chip auf /queue, Gruppentext in zwei Sätzen; Tests.
4. Gesperrte Bearbeiten-Seite – Link zurück; Tests.
5. `entriesOwner` + Kommentar in `go` – umgesetzt.
6. Texte – geprüft, nicht geändert: `inspection.prefilled` („Vorbelegt mit der Durchsicht, die nicht angenommen wurde. Nach dem Speichern verschwindet sie aus der Warteschlange.“) ist kurz und passt zum bestehenden „Vorbelegt aus der Durchsicht vom …“ (`round`); die Marke „wartet“ ist dieselbe wie bei Planungen und im Chip („1 wartet auf Übertragung“) – eine Änderung nur an einer Stelle wäre uneinheitlich, nicht klar besser.

Prüfungen: ./scripts/check – grün (Exit 0); ./scripts/browsercheck --flow imkerei/offline – grün (vor und nach Anpassung der Spec-Datei), --flow imkerei/bearbeiten-offline – grün (nur Hinweise: Ziele < 48 px mobil).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `useKeepable` ruft `useApiary` auf; in `batch-new`/`batch-inspect`/`apiary-detail` ist die Abfrage ohnehin geladen (gleicher Query-Key), also kein zusätzlicher Request.
- `hooks.ts` importiert jetzt `usePermissions` aus `lib/permissions.ts`, das selbst `useMe` aus `hooks.ts` importiert: Zyklus nur zur Laufzeit von Funktionen, kein Modul-Top-Level-Zugriff.
- `round:`-Schnappschüsse stehen nicht in der Spec und wurden nicht angefasst.
- Stand-Seite: nur die zwei Zeilen `keep` in `apiary-detail.tsx` (für Punkt 1 nötig, sonst doppelte Prüfung); Stand-Formular unberührt.
