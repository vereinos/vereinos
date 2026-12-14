# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- **Zugriff `/api/users/feed-types`:** alle vier Routen laufen über `s.api` (`api/server.go:299`): Session-Pflicht, Recht `lesen` bei GET, `schreiben` sonst, Same-Origin-Prüfung bei schreibenden Methoden. `PUT`/`DELETE` laden die Sorte nur mit `id = ? AND owner_sub = ?` (`store/feeding.go` `ownFeedType`) – fremde Sorten ergeben `ErrNotFound` → 404, kein IDOR; `UpdateFeedType` setzt `ID`/`OwnerSub` nach `change` erneut fest.
- **Sicht am fremden Stand:** `FeedTypes` mit `apiaryId`/`x-apiary-id` geht durch `apiaryScope` (nur UUID oder `all`, sonst 404) und `keeperFor(…, RoleEditor)` (`store/access.go`) über `accessCTE`: unerreichbar → 404, Rolle unter `EDITOR` → leere Liste, ab `EDITOR` nur die Sorten der Halterin. `feedTypeJSON` hat kein `userId`/`owner_sub`; `TestRoleMatrix` (vier Rollen) und `TestFeedTypeSharing` decken Liste, Anlegen, PUT/DELETE der Halterin und VIEWER `[]` ab.
- **`feedTypeId` an Fütterungen:** API lässt nur eingebaute IDs oder UUID (kleingeschrieben) durch; `resolveFeeding` prüft die UUID in derselben Transaktion gegen `owner_sub` der Halterin des Volks (`hiveOwner`), sonst `ErrUnknownFeedType` → 400 ohne Werte. Eigene Sorten eines Helfers sind damit nicht in fremde Stockkarten einschleusbar. Vor `resolveDetails` steht in `CreateAction` `writableHive(RoleEditor)`, in `UpdateAction` wird `a.HiveID = old.HiveID` gesetzt (`store/actions.go:613`), ein Umlenken auf ein anderes Volk per PUT ist nicht möglich. Label-Abgleich nur gegen nicht archivierte Sorten der Halterin.
- **Behandlungsmittel:** `TreatmentProducts` nutzt denselben `keeperFor(RoleEditor)`; VIEWER bekommt nur eingebaute und eigene; Test angepasst (12 Mittel). `/vos/records` nennt für `treatment_products` jetzt „Helfer mit Rolle EDITOR … ohne Kennung“.
- **Eingaben:** `label` getrimmt, 1–80 Runen; `form` aus `FeedForms`; `density` `null` oder `(0, 2]` (NaN-sicher über `!(d > 0)`); `sugarContent` 0–100; `archived` bei POST abgelehnt. DB-Schema `STRICT` mit gleichen CHECKs und `UNIQUE (owner_sub, label)` als zweite Schranke. Body-Limit `MaxBytesReader` (`api/server.go:348`), `DisallowUnknownFields`, Server-Timeouts in `cmd/imkerei/main.go`. Alle SQL-Aufrufe parametrisiert; `deleteFeedTypes` baut nur mit festen Teilstrings (`SELECT ?` bzw. `WHERE owner_sub = ?`).
- **Fehlertexte:** nennen Felder und Konstanten (`form must be one of …`), nie Werte; 409 ohne Label.
- **Logs:** Middleware loggt nur `r.Pattern`; `TestLogsHoldNoPersonalData` prüft Marker `Geheimsirup`, `SCHLEIM`, `1.987`, `71.23` in gültigen und abgelehnten Aufrufen sowie beide neuen Routen.
- **DSGVO:** `/vos/export` liefert `feedTypes` (eigene Sorten, Golden `vos-export.json`); `/vos/erase` löscht sie in der Transaktion vor den Mitgliedschaften; `/vos/records` enthält `user_feed_types` mit Zweck, Rechtsgrundlage, Löschfrist, Empfänger, und `feeding_actions` beschreibt die Kopie. `TestNoNamesInDatabase` verlangt die Tabelle `user_feed_types`. Kopien in Fütterungen enden mit Aktion/Volk/Stand/Erase der Halterin wie spezifiziert.
- **Modulgrenzen / Lieferkette:** keine Kern-Importe (`TestImports` grün), keine neue Abhängigkeit, `module.json` unverändert, kein Netz-/Docker-Zugriff.
- **Tests:** `go test ./modules/imkerei/...` grün.

Urteil: OK
