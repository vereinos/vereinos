# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff `PATCH /api/inspections/{id}` mit `ifOpen`: `UpdateInspection` prüft zuerst `getInspection(..., RoleEditor)`, erst danach greift `change` mit `ErrUnchanged`/`ErrNotPlanned`. Ein fremdes Volk ergibt `404`, ein Viewer `403`, beides vor `409`. Die Tests `TestInspectionIfOpenAccess` laufen lokal grün. Den Status erfährt nur, wer Bearbeitungsrechte hat.
- 200/409-Logik: `ErrUnchanged` rollt die Transaktion zurück (kein `updated_at`), die Antwort ist die gespeicherte Durchsicht, die der Aufrufer ohnehin lesen darf. `409` antwortet mit einem festen Text ohne Interna. Ein `hiveId`-Wechsel auf ein fremdes Volk bei nicht mehr geplanter Durchsicht schreibt nichts und verrät nichts über das Zielvolk.
- Eingaben: `ifOpen` ist ein typisiertes `opt[bool]` (`null`/Text → `400`). `POST` kennt das Feld nicht (`DisallowUnknownFields` → `400`). Pfad-IDs sind im Client mit `encodeURIComponent` gesetzt, die Abfrage-Parameter mit `id()`.
- Schnappschuss `plan:<apiaryId>`: `savePlans` übernimmt nur `id`, `hiveId`, `date`, `isAllDay`, höchstens 100, und nur unter `ownStore`. Abruf über `openOfApiary` mit `X-Imkerei-Account`, Schreiben mit `keepAs(account, …)`. Die Frist ist 7 Tage (allgemeines `pruneExpired`), `clearAll` leert alle Stores beim Kontowechsel, `saveApiaries` räumt `plan:` nicht gelisteter Stände ab.
- Planungsnotizen: Ohne Netz kein Notizfeld (`notes = network ? … : ''`). Eine Planung mit Notiz bekommt kein `OfflineTarget` und kommt so nie in die Warteschlange. `plan.reschedule`/`plan.cancel` tragen keine Notizen.
- Warteschlange: Die drei neuen Arten laufen über die vorhandene Sync mit Kontobindung (`412`). Die Rechte prüft nur der Server, die gespeicherte Rolle steuert nur die Knöpfe.
- `/vos/records` `offline-queue`: Zweck und Kategorien (de/en) nennen Planungen ohne Notizen und höchstens 100. Die Frist ist unverändert. Der Test `TestVosRecords` ist grün.
- Logs/Konsole: Es gibt keine neuen Log- oder Konsolenausgaben mit IDs oder personenbezogenen Daten.
- Modulgrenzen und Lieferkette: Geändert ist nur `modules/imkerei`, `web/imkerei`, `web/e2e` und Doku. Es gibt keine neuen Abhängigkeiten (`keepPreviousData` kommt aus dem vorhandenen `@tanstack/react-query`).
- Hinweis ohne Befund: Ein `PATCH` mit `ifOpen`, der auf einer abgesagten Durchsicht nur `notes` ändert, antwortet `200`, ohne zu schreiben. Das ist dokumentiert, die Oberfläche sendet so etwas nicht, und es gibt keine Sicherheitsfolge.
Urteil: OK
