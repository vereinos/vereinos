# Finanzen F3b: Teilkassen (Backend)

## Ziel
Abteilungskassierer und Festkassen sollen nur „ihre“ Kasse führen: darauf buchen und deren Kassenbuch sehen, aber nicht die Konten und Jahreszahlen des ganzen Vereins. Danach gibt es das Recht `finanzen.teilkasse`, das ohne `finanzen.lesen` wirkt, eine Zuordnung Konto ↔ Kern-Rolle im Modul und eine zentrale Routentabelle, die jede Route ausdrücklich freigibt, filtert oder sperrt. Neue Routen, etwa aus F3a, sind ohne eigenen Eintrag gesperrt.

## Umfang
- **Annahme Zuordnung:** Rechte von Modulen haben im Kern keinen Geltungsbereich (docs/rollen.md, „Rollen mit Geltungsbereich“: nur `core.*`-Rechte sind *scopable*). Die Module `beitraege` und `imkerei` lesen keine Geltungsbereiche. Nach E5 liegt die Zuordnung deshalb im Modul: **Konto ↔ Rolle des Kerns** (Rollen-`id`). Inhaber kommen aus dem Rollenverzeichnis (`GET /api/v1/module/roles`, `core.roles.read` ist schon im Manifest). Damit speichert das Modul keine Personen und braucht keine neue Kern-Berechtigung. Teilkasse = `sess.Has("finanzen.teilkasse")` und `sub` steht in `members` einer Rolle, die dem Konto zugeordnet ist.
- **Manifest** `modules/finanzen/module.json`: Version `2026.11.13`, Recht `finanzen.teilkasse` mit `right_names` (de „Nur zugeordnete Kassen führen“, en „Keep assigned cash boxes only“), ohne `right_requires`, `role_hints` + `abteilungskassierer` (`["finanzen.teilkasse"]`), Benachrichtigungsart `finanzen.scope`.
- **Migration `0007_sub_cash.sql`** (0006 gehört F3a): `sub_cash_roles(account_id REFERENCES accounts, role_id TEXT CHECK Format ^[a-z][a-z0-9-]{1,31}$, PRIMARY KEY(account_id, role_id))`, höchstens 8 Rollen je Konto. Audit-Aktion `SCOPE_CHANGED` (Details `UPDATED`), nur IDs.
- **Routentabelle** `internal/api/server.go`: `route` bekommt das Feld `partial partialAccess` mit `partialDeny` als **Nullwert**, außerdem `partialAllow` und `partialFiltered`. Ablauf in `s.api`: Hat die Sitzung das Recht der Route → wie heute (vereinsweit). Sonst bei `finanzen.teilkasse` und `partial != partialDeny` → Aufruf mit Bereich. Sonst `403 forbidden`. Gefilterte Handler bekommen den Bereich als Wert (`scope`, Menge von Konto-IDs). Ein fehlender Bereich heißt immer „nichts“, nie „alles“.
- **Bereich ermitteln** (`internal/coredir` + `internal/api/scope.go`): Rollenverzeichnis mit `If-None-Match`, Antwort höchstens 60 s zwischengespeichert, nur `role_id → subs` im Speicher. Kern nicht erreichbar oder `403` → `503 core_unavailable` auf gefilterten Routen, nie veraltete Daten älter als 60 s. Eine im Kern gelöschte Rolle wirkt nicht.
- **Einrichten** (Recht `finanzen.einrichten`, `partialDeny`): `GET /api/sub-cash` → `{"assignments":[{"account_id","role_ids":[…]}]}`; `PUT /api/accounts/{id}/sub-cash` `{"role_ids":[…]}` ersetzt die Liste. Jede Rolle wird per `RoleKnown` geprüft (`422 unknown_role`); unbekanntes Konto → `404`. Dann `SCOPE_CHANGED` und nach dem Commit nach bestem Bemühen eine Benachrichtigung `finanzen.scope` an `notify_role` (Text ohne Namen, nur Kontoname). Ein Fehler wird ohne Werte geloggt und bricht nichts ab.
- **Entscheidung je bestehender Route** (T = Sitzung nur mit `finanzen.teilkasse`):

| Route | T | Verhalten mit Bereich |
|---|---|---|
| `GET /api/me` | ja | zusätzlich `sub_cash: {"account_ids":[…]}`; nur mit dem Recht, fehlt bei Kernfehler (fail-closed, Antwort bleibt 200) |
| `GET /api/years`, `GET /api/categories`, `GET /api/cost-centers` | ja | unverändert (keine Beträge, nötig zum Buchen) |
| `GET /api/accounts` | gefiltert | nur Konten im Bereich |
| `GET /api/entries` | gefiltert | `account_id` außerhalb → `403` |
| `GET /api/entries/{id}` | gefiltert | Konto außerhalb → `404 not_found` |
| `POST /api/entries` | gefiltert | `account_id` und bei `TRANSFER` auch `to_account_id` im Bereich, sonst `403`; mit `draft_id` muss auch der Entwurf im Bereich liegen |
| `POST /api/entries/{id}/reverse` | gefiltert | Konto der Buchung (bei Umbuchung beide) im Bereich, sonst `404` |
| `GET/POST /api/drafts`, `GET/PUT/DELETE /api/drafts/{id}` | gefiltert | Liste nur im Bereich; fremder Entwurf → `404`; `account_id` außerhalb → `403` |
| `GET /api/restore` | gefiltert | `next_numbers` nur für Konten im Bereich |
| `GET /api/years/{year}/chain`, `…/overview`, `…/overview.csv`, `…/overview.html`, `…/report` | nein | `403` (ganzes Jahr, F1d/F1d-ii) |
| `GET /api/settings`, `GET /api/departments`, `GET/PUT /api/setup`, alle `POST/PUT/PATCH` auf settings, years, accounts, opening, categories, template, cost-centers, `POST /api/restore/ack`, neue Sub-Cash-Routen | nein | `403` |

- `/login`, `/callback`, `/logout`, `/vos/*` liegen außerhalb der Tabelle und bleiben unverändert. Restore-Sperre, Jahresabschluss und Kassenstand gelten für Teilkassen genauso (Prüfung im Store).
- Doku: `modules/finanzen/README.md` (Rechte, Routen, Tabelle), `docs/datenschutz/finanzen.md`, `/vos/records` (Datenart „Teilkassen-Zuordnung“: Konto ↔ Rollen-ID, keine Person, Frist bis Aufhebung).

## Nicht im Umfang
Oberfläche (F3c), Zählung/Tageslosung (F3a), Freigaben/Vier-Augen bei Teilkassen-Storno, Abgabe einer Teilkasse an ein fremdes Konto, Geltungsbereich für Modul-Rechte im Kern, Zuordnung zu einzelnen Personen (`sub`).

## Akzeptanzkriterien
1. `vos module validate` ist für das Manifest grün: Version `2026.11.13`, `finanzen.teilkasse` ohne `right_requires`, Rollenvorschlag und Benachrichtigungsart vorhanden.
2. Migration 0007 läuft auf einer Datenbank mit 0005 und (getrennt getestet) mit 0006. Mehr als 8 Rollen je Konto ergeben `409 too_many_roles`, eine ungültige Rollen-ID ergibt `400`.
3. Tabellentest über **alle** Einträge von `routes()` mit einer Sitzung nur mit `finanzen.teilkasse` und leerem Bereich: Jede `partialDeny`-Route antwortet `403`, keine Route liefert Daten eines Kontos.
4. Ein Test vergleicht die Menge der Routen mit `partial != partialDeny` mit der Liste aus dieser Spec. Eine neu hinzugefügte Route ohne Feld ist gesperrt (Test mit einer Probe-Route), ohne dass der Vergleichstest angepasst werden muss.
5. Teilkasse mit Konto K1 (über Rolle R): `GET /api/accounts` liefert nur K1; `GET /api/entries?account_id=K2` → `403`; `GET /api/entries/{id auf K2}` → `404`.
6. Buchen auf K1 → `201`; auf K2 → `403`; Umbuchung K1→K2 → `403`, K1→K3 mit K3 im Bereich → `201`; Storno einer K2-Buchung → `404`; bei offener Restore-Sperre → `409 restore_unconfirmed`.
7. Entwürfe: Liste zeigt nur K1-Entwürfe; `GET/PUT/DELETE` eines K2-Entwurfs → `404`; Anlegen mit `account_id` K2 → `403`; `draft_id` eines K2-Entwurfs bei `POST /api/entries` → `404`.
8. „Teilkasse Jahresübersicht“: `overview`, `overview.csv`, `overview.html`, `report` und `chain` → `403`, auch wenn alle Konten im Bereich liegen.
9. Fail-closed: Rollenverzeichnis nicht erreichbar oder `403` → gefilterte Routen `503 core_unavailable`, `/api/me` ohne `sub_cash`. Wird `sub` aus R entfernt, ist K1 nach höchstens 60 s nicht mehr sichtbar (Test mit Uhr).
10. Sitzung mit `finanzen.lesen` + `finanzen.teilkasse`: Lesen vereinsweit wie heute, Buchen nur im Bereich. Sitzung mit `finanzen.buchen`: unverändert, das Rollenverzeichnis wird nicht abgefragt.
11. `PUT /api/accounts/{id}/sub-cash` prüft jede Rolle beim Kern (`422 unknown_role`, `503` bei Kernfehler), schreibt `SCOPE_CHANGED` ohne Namen und schickt `finanzen.scope` an `notify_role`. Schlägt die Benachrichtigung fehl, bleibt die Zuordnung gespeichert.
12. `./scripts/check` ist grün. README, `docs/datenschutz/finanzen.md` und `/vos/records` nennen die Datenart. Kein Log enthält `sub`, Rollen-Inhaber, Beträge oder Texte.

## Sicherheit & Datenschutz
- Fail-closed an drei Stellen: Nullwert der Routentabelle, leerer oder fehlender Bereich, Kernfehler. Vereinsweite Rechte haben immer Vorrang. Ohne `finanzen.teilkasse` in der Sitzung wird nie ein Bereich berechnet.
- Fremde Objekte über ihre ID antworten wie „gibt es nicht“ (`404`). Fremde Konto-IDs in Query oder Body ergeben `403` (Konzept 6).
- Gespeichert werden nur Konto-ID ↔ Rollen-ID, keine Personen. `/vos/export` und `/vos/erase` ändern sich deshalb nicht (Abweichung von Konzept 7 mit dieser Begründung, im README vermerkt). Rollen-Inhaber liegen nur im Speicher (≤ 60 s), nie in der Datenbank oder im Log. Die Rechte selbst kommen weiter nur aus dem ID-Token.

## Vorbild
hitobito: Rechte gelten je Gruppe/Ebene, Zugriff ergibt sich aus Rolle plus Ebene. Übernommen: Der Geltungsbereich hängt an der Rolle, nicht an einzelnen Personen.

## Später
F3c Oberfläche (Zuordnung im Einrichten, Teilkassen-Ansicht); Abgabe an die Hauptkasse mit Freigabe; Zählung für Teilkassen, sobald F3a gemergt ist (deren Routen jeweils ausdrücklich in die Tabelle aufnehmen); Prüfseite F4b zeigt `SCOPE_CHANGED`; Konzept 7 an die Rollen-Zuordnung anpassen.

## Nachtrag Orchestrator (Maintainer 2026-11-26)

- Zuordnung Konto ↔ Rolle des Kerns ist freigegeben (keine Zuordnung je Person).
- Storno auf eigenen Konten ist für Teilkassen erlaubt.
- F3a wird zuerst gemergt; der Build beginnt danach mit `git merge main`. Die fünf Zähl-Routen von F3a (`/api/accounts/{id}/count`, `/counts`, `/counts/{count}`, `/counts/{count}/report`) werden für Teilkassen freigegeben und über `{id}` gefiltert.
