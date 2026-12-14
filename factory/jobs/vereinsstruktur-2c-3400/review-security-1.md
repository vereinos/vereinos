# Security-Review Runde 1
## Befunde
1. [niedrig] web/app/src/pages/admin-groups.tsx:236 – `start: { key: v.key, kind }` legt den Key in `history.state`. Im Dialog folgt der Key dem Namen (`group-dialogs.tsx:57`, `suggestKey(name)`), daher steht z. B. aus „Reha-Sport Herz“ ein namensgleicher Slug in der Sitzungshistorie. Die Spec erlaubt den Key-Vorschlag ausdrücklich, deshalb nur niedrig. → Den Key wie den Namen über `handOverGroupName` im Speicher übergeben, oder im Assistenten aus dem übergebenen Namen neu vorschlagen. Router-State dann nur `{ kind }`.
2. [niedrig] web/app/src/lib/groups.ts:235 – `startName` bleibt nach dem Lesen im Modulspeicher stehen, bis die Seite neu geladen wird. Das bleibt im Tab, ist aber unnötig lange vorhanden. → Den Wert in `handedOverGroupName()` nach dem Lesen auf `''` zurücksetzen.

## Ohne Befund geprüft
- Exportarten `groups`/`group-members`: `Rights` = `core.groups.read` + `core.members.read` über `fresh()`/`AuthorizeAll`, ohne frische Sitzung `403 reauth_required` (Test vorhanden). `allowedKinds` blendet sie ohne Recht oder ohne `GroupSource` aus (`offered()`), und ohne Quelle wird keine Route registriert.
- Spalte `groups` in `members`: `Kind.ColumnRights` gilt im Download und in `/check` serverseitig über `parse()` (403 mit `rights` über `access.WriteForbidden`). `…/kinds` filtert die Spalte mit `columnsAllowed`, und mit `GroupSource == nil` bleibt sie leer. Es gibt keinen anderen Aufrufer von `ParseRequest`, an dem die Prüfung vorbeiginge.
- Prüfprotokoll: Es enthält nur `format`, `columns` und `count`, keine Gruppen- oder Mitgliedsnamen (Test in `groups_test.go:140`). Die Doku in `pruefprotokoll.md`/`export.md` wurde nachgezogen.
- CSV-Formelschutz: `csvWriter.row` schickt jede nicht numerische Zelle durch `defuse`, also auch `name`, `rule`, `group`, `given_name` und die zusammengefügte Spalte `groups`. XLSX schreibt nur Inline-Strings.
- SQL: `GroupNamesOf`, `PlacementsOfMembers` und `Members` sind parametrisiert (`json_each(?)`), ohne String-Verkettung von Eingaben. `GroupNamesOf` rechnet einmal je Seite, also kein unbeschränkter Aufwand je Mitglied.
- `members/http.go`: Die `group`-Validierung liegt jetzt nur in `groupCond` (invalid/conflict/unknown). `groups.read` wird vorher weiterhin auf dem Server geprüft.
- CLI `vos groups`: keine neuen Endpunkte, die ID wird mit `url.PathEscape` eingesetzt. Bei unbekanntem Key wird der Wert in der Meldung nicht wiederholt (Exit 2), Rechte prüft der Kern.
- Druckansicht: Der Dokumenttitel ist `groups.print.title` ohne Namen, die URL enthält nur die UUID. Die Daten kommen aus `GET …/members` (serverseitig `groups.read`), die Route liegt hinter `RequireRight groups.read`, und es gibt kein localStorage.
- Router-State: `{notice, id}` ohne Namen, „Gruppe gelöscht.“ ohne Namen. Die Detailseite liest den Namen aus der API.
- Rechtsgrundlage: Der Wortlaut in `records.go` und `docs/datenschutz/gruppen.md` ist identisch (de/en mit Art. 21). Es gibt keine neue Datenart und keine neue Löschfrist.
- Modulgrenzen: Modul-Arten bekommen keine `ColumnRights`/`Groups`, und es entstehen keine neuen Modulpfade.
- Lieferkette: keine neue Go- oder npm-Abhängigkeit.
- Fehlerbehandlung: Interne Fehler gehen als `internal` hinaus, ins Log kommen nur `r.Pattern` und der Fehler ohne Namen.
- Tests: `go test` für clubexport, groups, members, records und cmd/vos ist grün.

Urteil: OK
