# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Exit 0; Go-Tests, gofmt, vet, Modul-Manifeste, Typen und vitest der Oberfläche inkl. imkerei 645 Tests, alle grün)

## Befunde
(keine)

Stichproben:
- Backend (`inspections.go`, `store/inspections.go`, `apiaries.go`): `ifOpen` prüft erst die Zugriffsrechte (`getInspection`), dann den Status; `ErrUnchanged` rollt die Transaktion zurück, ohne `updated_at` zu ändern, `ErrNotPlanned` gibt `409` mit dem verlangten Text. `ifOpen` im `POST` scheitert korrekt an `DisallowUnknownFields` → `400`. Tabellentest `inspections_ifopen_test.go` deckt SCHEDULED/OVERDUE/COMPLETED/CANCELLED × Verschieben/Absagen, fremdes Volk (404 vor 409), Viewer (403 vor 409), `ifOpen` im `POST`/`null`/Text (400) – entspricht AC1.
- `lib/plan-local.ts`: `projectPlans` ordnet Schritte nach `createdAt`, behandelt `create`→`reschedule`→`cancel` und Konflikte wie in der Spec beschrieben; `localPlans` liefert `null` ohne Schnappschuss/Einträge oder bei Schnappschuss > 7 Tage ohne Einträge. Tests in `plan-local.test.ts` decken Reihenfolge, Konflikt-Sichtbarkeit, fehlende Notizen und die 7-Tage-Grenze ab (AC2).
- `lib/offline.ts`: `savePlans` schreibt nur unter `ownStore` und nur die vier Felder, höchstens `MAX_PLANS` (älteste zuerst); `saveApiaries` entfernt `plan:`-Schnappschüsse nicht mehr gelisteter Stände (AC8).
- `components/planning.tsx`: Dialoge nutzen `useOfflineReason({queue: true})`, Ansage per `role="status"`, Marken „wartet“/„Konflikt“ als Text (Konflikt zusätzlich als Link auf `/queue`), kein „Erfassen“/Link auf `/inspections/:id` ohne Netz, Plan-Dialog startet ohne Netz bei „heute“ mit Hinweis und ohne Notiz-Feld; „Häufigkeit ändern“ bleibt online-only (AC3–AC7, Bedienungsvorgaben).
- `queue.tsx`/Locales: eigene Texte für `409`/`404` bei `plan.reschedule`/`plan.cancel`, „Neu erfassen“ führt zum Volk (AC6).
- `vos.go`/`vos_test.go`: `/vos/records` nennt die neue Datenart (Planungen, höchstens 100, ohne Notizen).
- Abweichungen aus `build.md` sind nachvollziehbar begründet (Online-Seite ohne Netz weiter aus React-Query-Cache, Notiz-Planung geht nie in die Warteschlange, `plan:`-Nachschreiben nur bei Gelegenheit) und stehen im Einklang mit den Datensparsamkeits- und Stabilitätsvorgaben.

Keine unnötigen Abhängigkeiten, keine Polling-Schleifen über das bestehende Muster (`ROUNDS_EVERY_MS`) hinaus, Fehlerpfade (fremdes Volk, Viewer, Status 0, 409/404) sind getestet. Namen und Kommentare folgen den Konventionen aus `CLAUDE.md` (Englisch, nur „Warum“-Kommentare).

Urteil: OK
