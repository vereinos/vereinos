# Kern: Mitglieder-Änderungen ins Prüfprotokoll

## Ziel
Die Mitglieder-API verwirft heute den angemeldeten Principal und schreibt nichts ins Prüfprotokoll (Security-Review von #5, Issue #39). Vorstand und Datenschutz können daher nicht nachweisen, wer wann ein Mitglied angelegt, geändert, ausgetragen oder gelöscht hat (DSGVO Art. 5 Abs. 2, Art. 32). Danach erzeugt jede Änderung am Mitgliederbestand atomar genau einen Eintrag mit Akteur und Ziel. Das muss erledigt sein, bevor weitere Konten Schreibrechte bekommen.

## Umfang
- `core/internal/members/members.go`
  - `New(st *store.Store, log *audit.Log, retentionYears int)`: Ist `log` nil, gibt es einen Fehler.
  - `Create(ctx, by audit.Actor, nm)`, `Update(ctx, by, id, c)`, `Leave(ctx, by, id, leftOn)`: Der Akteur wird wie bei `roles.checkActor` geprüft (bekannter Typ, ID nicht leer). Ein ungültiger Akteur ist kein `ValidationError`, ergibt also HTTP 500.
  - Der Eintrag wird mit `audit.AppendTx` in **derselben Transaktion** wie die Änderung geschrieben, Muster wie bei `roles.record`. Schlägt das Protokoll fehl, wird alles zurückgerollt und der Fehler mit `%w` weitergegeben. Es gibt also keine Änderung ohne Eintrag (fail closed; Sicherheit geht hier vor Verfügbarkeit). Hinweis aus `audit/doc.go`: „Use AppendTx …“.
  - Exportierte Konstanten: `TargetType = "member"`, `ActionCreate = "member.create"`, `ActionUpdate = "member.update"`, `ActionLeave = "member.leave"`, `ActionErase = "member.erase"`, `systemActor = audit.Actor{Type: system, ID: "members"}`.
  - Einträge, Ziel immer `member/<id>`:
    - `member.create`: keine Details.
    - `member.update`: `fields` = sortierte, kommagetrennte Namen der Felder, die sich **tatsächlich** geändert haben (z. B. `family_name,joined_on`). Ändert sich kein Wert, wird weder geschrieben noch protokolliert, und `updated_at` bleibt gleich. So verhält sich heute schon ein leerer `Changes`.
    - `member.leave`: keine Details. Wird ein schon gesetztes Austrittsdatum ersetzt, `replaced=true`.
  - `PurgeExpired`: In der Lösch-Transaktion werden erst die IDs ausgewählt, dann gelöscht. Je gelöschtem Mitglied entsteht ein Eintrag `member.erase` mit Akteur `system/members`, Ziel `member/<id>` und `reason=retention` (Nachweis der Löschung, siehe `audit/doc.go`). Bei 0 Löschungen gibt es keinen Eintrag. Das slog-Protokoll nennt weiterhin nur die Anzahl.
- `core/internal/members/http.go`: `ServeHTTP` legt den Principal aus `Authorize` in den Request-Kontext (wie in `roles/http.go`, `principalKey` + `actor(r)`). `create`, `update` und `leave` geben `audit.Actor{Type: user, ID: p.ID}` an den Service weiter.
- `core/cmd/vos-core/main.go`: `newCore` legt `audit.New` vor `members.New` an und übergibt den Log. `purgeJobs` bleibt in der Signatur gleich. `handler_test.go` (`TestPurgeJobs`) wird angepasst und prüft einen `member.erase`-Eintrag.
- Tests (tabellengetrieben) in `members_test.go`, `http_test.go` und `log_test.go`. Für Testhilfen `storetest` bzw. `audit.New` verwenden.
- Doku: `docs/mitglieder.md` (Abschnitt „Prüfprotokoll“, „Prüfprotokoll-Einträge“ aus „Noch nicht enthalten“ streichen) und `docs/datenschutz/pruefprotokoll.md` (Aktionen des Mitgliederbereichs auflisten).
- **Keine Migration.** Tabelle `audit_log` und Trigger (0003) reichen aus, reservierte 0008 bleibt frei.

## Nicht im Umfang
- Lesezugriffe (GET/List) protokollieren
- API oder Oberfläche zum Lesen des Prüfprotokolls
- Ereignisse `member.created` usw. auf dem Bus
- Löschung auf Antrag (Art. 17)
- `core/internal/access` (auch nicht der Kommentar an `Principal`), `core/internal/roles` (Job kern-rollen-konten-46e3, Migration 0007), `core/internal/auth`, `webui` und `access.DenyAll` (Job kern-aufraeumen-3634)

## Akzeptanzkriterien
1. `POST /api/v1/members` mit Principal `p1` schreibt genau einen Eintrag: `user/p1`, `member.create`, Ziel `member/<neue id>`, keine Details.
2. `PATCH` mit `family_name` und `joined_on` (beide geändert) und unverändertem `given_name` schreibt `member.update` mit `fields=family_name,joined_on`. Ein PATCH ohne echte Wertänderung schreibt keinen Eintrag und lässt `updated_at` unverändert.
3. Ein erster `POST …/{id}/leave` schreibt `member.leave` ohne Details, ein zweiter schreibt `member.leave` mit `replaced=true`.
4. Validierungsfehler (400), unbekannte ID (404), 401 und 403 schreiben keinen Eintrag.
5. Atomarität: Scheitert `AppendTx`, schlagen Create, Update und Leave fehl. Getestet wird das mit einem ungültigen Akteur (ID mit mehr als 64 Zeichen, sodass erst `audit` ablehnt, oder mit geschlossenem Store). Die Tabelle `members` ist danach unverändert, die API antwortet 500 `internal`. Ein Principal mit leerer ID ergibt 500 und keine Zeile.
6. `PurgeExpired` löscht zwei abgelaufene Mitglieder und schreibt zwei `member.erase`-Einträge (`system/members`, `reason=retention`), bei nichts zu löschen keinen.
7. `audit.ListBySubject(<member id>)` liefert create, update, leave und erase dieses Mitglieds.
8. Datensparsamkeit: Nach einem Durchlauf mit Namen „Erika“ und „Mustermann“ und den Daten `2020-01-01` und `2024-06-30` kommt keiner dieser Werte in einer Spalte von `audit_log` vor, auch nicht in `details`. `TestLogsHoldNoPersonalData` bleibt grün.
9. `members.New(st, nil, 3)` gibt einen Fehler. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Keine Feldwerte im Protokoll**, nur Feldnamen. Namen und Daten sind personenbezogen. Das Protokoll wird ein Jahr aufbewahrt (bis 3 Jahre) und ist append-only, wäre also eine zweite, nicht berichtigbare (Art. 16) und nicht vorzeitig löschbare Kopie der Stammdaten. Nach der Löschung des Mitglieds sollen die Einträge praktisch anonym sein (`audit/doc.go`, `pruefprotokoll.md`). Für den Zweck „wer hat wann was geändert“ genügen Feldnamen.
- Akteur ist die pseudonyme Konto-ID, Ziel die pseudonyme Mitglieds-UUID. Die Personen-ID steht im Ziel, nicht in den Details, damit Auskunftsersuchen (Art. 15) sie finden.
- Löschfrist der Einträge: wie das Prüfprotokoll (`audit.DefaultRetention`), keine neue Datenart.
- Fehler und Logs enthalten weiterhin nur ID und Fehler, keine Werte.
- Fail closed: Ohne funktionierendes Protokoll sind keine Mitgliederänderungen möglich, Lesen geht weiter.

## Vorbild
hitobito protokolliert Personenänderungen (PaperTrail-Versionen) je Person. Wir übernehmen die Zuordnung je betroffener Person (Ziel = Mitglied), speichern aber bewusst **keine** alten und neuen Werte. Im Repo folgen wir dem Muster von `roles` (`by audit.Actor`, `record` per `AppendTx`).

## Später
- Prüfprotokoll lesen (API, Oberfläche, `vos audit`)
- Löschung auf Antrag (`member.erase` mit `reason=request`)
- Bus-Ereignisse
- Schreibzugriffe von Modulen mit Akteur `module/<id>`
