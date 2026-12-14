## Runde 1
Status: FERTIG
Commits:
- c3280a6 imkerei: plan, reschedule and cancel inspections offline
- f624cad e2e: volk-offline looks for the inspection list by its exact name

Geändert:
- `modules/imkerei/internal/api/inspections.go`: `inspectionPatch` (eingebettetes `inspectionInput` + `ifOpen`) nur für `PATCH`; `POST` kennt das Feld nicht und antwortet wegen `DisallowUnknownFields` `400`. Mit `ifOpen` liefert die Änderungsfunktion bei nicht mehr geplanter Durchsicht `store.ErrUnchanged` (Status, Datum, ganztägig unverändert) oder `store.ErrNotPlanned`.
- `modules/imkerei/internal/store/inspections.go`: `ErrNotPlanned`, `ErrUnchanged` (Transaktion zurückgerollt, gespeicherte Durchsicht kommt zurück, `updated_at` bleibt), `IsPlanned`. Rechte prüft `getInspection` vorher wie bisher.
- `modules/imkerei/internal/api/apiaries.go`: `ErrNotPlanned` → `409 {"error":"inspection is no longer planned"}`.
- `modules/imkerei/internal/api/inspections_ifopen_test.go` (neu): Tabellentest für SCHEDULED/OVERDUE/COMPLETED/CANCELLED × Verschieben/Absagen/Datum, ohne `ifOpen`, `ifOpen:false`; Zugriff (fremd `404`, Viewer `403` vor `409`), `ifOpen` im `POST`/`null`/Text → `400`.
- `modules/imkerei/internal/api/vos.go`, `vos_test.go`: `offline-queue` nennt Planungen (Zweck, Kategorien: Volk, Termin, Status, ohne Notizen; Schnappschuss höchstens 100).
- `web/imkerei/src/lib/save.ts`: `plan.create`/`plan.reschedule`/`plan.cancel` (`PATCH` mit `ifOpen: true`, Verschieben setzt `status: SCHEDULED`).
- `web/imkerei/src/lib/queue.ts`: die drei Arten in `QUEUE_KINDS` (IndexedDB-Version bleibt 1).
- `web/imkerei/src/lib/api.ts`: `openOfApiary(apiaryId, account)` (overdue + SCHEDULED ohne `endDate`, ohne Dubletten, mit `X-Imkerei-Account`).
- `web/imkerei/src/lib/offline.ts`: `savePlans` (vier Felder, ≤ 100 älteste, nur `ownStore`), `refreshRounds` lädt `plan:` mit, `saveApiaries` räumt `plan:` ab.
- `web/imkerei/src/lib/plan-local.ts` (neu): `projectPlans` (rein) und `localPlans`.
- `web/imkerei/src/api/hooks.ts`: `useKeepPlans`, `keepPlans`, `useLocalPlans` (Schlüssel enthält den Queue-Zustand, `keepPreviousData`), `OfflineTarget.apiaryId`; nach gelungenem `plan.*` mit Netz wird `plan:<apiaryId>` neu geschrieben.
- `web/imkerei/src/components/planning.tsx`: Dialoge mit Warteschlange und Ansage (`role="status"`), `OfflineDue`, `OfflinePlanned`, Marken „wartet“/„Konflikt“ (Link `/queue`), ohne Netz kein „Erfassen“ und kein Link auf `/inspections/:id`, „Häufigkeit ändern“ bleibt aus, Planen ohne Netz ab heute mit Hinweis; `409` beim Verschieben/Absagen mit eigenem Text.
- `web/imkerei/src/pages/apiary-detail.tsx`, `hive-detail.tsx`, `queue.tsx`, Locales de/en: Einbindung, Arten, Gründe `409`/`404`.
- Tests: `lib/plan-local.test.ts`, `plan-offline.test.tsx` (neu), `planning.test.tsx` angepasst (`ifOpen` im Body; Offline-Test auf neues Verhalten), `test/fake-server.ts` kann `ifOpen`.
- `web/e2e/flows/imkerei/planung-offline.spec.ts` (neu, zwei Abläufe), `volk-offline.spec.ts` (Überschrift exakt, siehe unten).
- Doku: `modules/imkerei/README.md` (Ohne Netz, Planen, Durchsichten/Ändern, `/queue`, Datenarten Browser), `docs/browserpruefung.md`.

Prüfungen:
- `./scripts/check` – grün (Exit 0), zweimal; keine sporadisch roten Tests beobachtet.
- vitest imkerei: 26 Dateien, 645 Tests grün (inkl. i18n, `no-fixed-colors`, `save-only`).
- `./scripts/browsercheck` komplett – grün (Exit 0, 37 passed, alle 7 Imkerei-Abläufe × 4 Projekte + sdk/nav + Selbsttest). Bericht: `/home/[geschwärzt]/vereinos/.worktrees/imkerei-planen-offline-dfdd/.cache/browsercheck/20261103T090612Z/report.md`. Einzellauf `planung-offline`: `.cache/browsercheck/20261103T090304Z/report.md` (grün). Ein vorheriger Volllauf (`20261103T090423Z`) war rot in `imkerei/volk-offline`, behoben mit f624cad.
- Umgebung: docker-Shim mit `DOCKER_BUILDKIT=0` nur im Scratchpad vorn im `PATH` (wie sdk-modul-menue-65b6). Testcontainer `vos-test-core`/`vos-test-imkerei` nicht angefasst, kein Prune, kein Push.

Review-Punkte: – (Runde 1)

Abweichungen / Entscheidungen:
- **Netz fällt bei offener Seite weg:** Eine mit Netz geladene Stand- oder Volk-Seite bleibt ohne Netz in der Online-Ansicht (React Query hält die Daten). Damit „wartet“ und der lokale Stand trotzdem sichtbar werden (so verlangt es auch der Browser-Ablauf), zeigen `DueInspections` und `PlannedInspections` ohne Netz und ab `EDITOR` die Planungen aus `localPlans`, sofern ein Schnappschuss oder Einträge da sind; sonst wie bisher die Serverdaten.
- **Notizen:** Ohne Netz hat „Durchsicht planen“ kein Notiz-Feld. Eine Planung mit Notiz bekommt kein `OfflineTarget`, geht also nie in die Warteschlange (mit Netz und Status `0` kommt „Keine Verbindung“), damit keine Planungsnotiz auf dem Gerät landet.
- **`ifOpen` mit anderen Feldern:** Wie in der Spec zählt nur `status`/`date`/`isAllDay`; ein `PATCH` mit `ifOpen` auf eine abgesagte Durchsicht, der nur z. B. `notes` ändert, ergibt `200` ohne Schreiben (die Oberfläche schickt so etwas nie).
- **Konflikt-Projektion:** Abgelehntes Absagen lässt die Planung sichtbar (Konflikt); abgelehntes Verschieben zeigt das gewünschte Datum mit „Konflikt“; abgelehnte Zeilen haben keine Knöpfe Verschieben/Absagen mehr.
- **`plan:` nach dem Abgleich:** Die Sync-Schleife schreibt `plan:<apiaryId>` nach einem übertragenen Eintrag nicht nach (sie kennt den Stand nicht); neu geschrieben wird beim Öffnen der Stand-Seite mit Netz, im 15-Minuten-Takt von `GET /api/apiaries` und nach jeder direkt gelungenen Planung. Fällt das Netz direkt nach einem Abgleich wieder weg, kann die Offline-Ansicht bis dahin den alten Stand zeigen.
- **Banner-Text** (`offline.banner`, de/en) nennt jetzt auch geplante Durchsichten.
- **volk-offline.spec.ts:** Die Prüfung „keine Durchsicht-Liste“ suchte die Überschrift „Durchsichten“ ohne `exact` und traf jetzt „Geplante Durchsichten“ (neu, gewollt); jetzt `exact: true`.
- **Konflikt-Ablauf im Browser:** Das Absagen ohne Netz und der spätere `409` laufen in einem zweiten, nicht überwachten Browser-Kontext (Chrome meldet abgelehnte Antworten in der Konsole); erfasst wird im überwachten Kontext.

Hinweise für Reviewer:
- `useLocalPlans` hängt am Queue-Zustand im Query-Schlüssel und nutzt `keepPreviousData`: sonst hängt sich beim Einreihen die Liste kurz aus, der Dialog wird abgebaut und `mutate`-`onSuccess` (Ansage) feuert nicht.
- `localPlans` ordnet Einträge über `hiveId` den Völkern aus `hives:<apiaryId>` und dem Schnappschuss zu (kein `apiaryId` im Queue-Eintrag).
- Browsercheck-Hinweise (keine Befunde): gestreckte Volk-Karten-Links < 48 px und „axe ungeprüft“ in Dialogen, wie in bestehenden Abläufen.
