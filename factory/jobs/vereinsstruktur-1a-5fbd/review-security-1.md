# Security-Review Runde 1
## Befunde
1. [niedrig] core/internal/members/members.go (Import-Pfad, nicht im Diff) – Der neue Trigger `members_joined_before_departments` (0040_departments.sql:127) wird nur in `members.Service.Update` auf `joined_on = after_department_start` abgebildet. Ein Mitglieder-Import, der `joined_on` hinter den Beginn einer Zugehörigkeit legt, bricht mit internem Fehler (500) ab. Die Daten bleiben dabei unverändert (Rollback), die Ursache ist im Log und im Build-Bericht vermerkt. → In 1b `store.IsJoinedAfterDepartmentStart` im Import abfangen und als Zeilenfehler melden, die Vorschau soll das vorher prüfen.

## Ohne Befund geprüft
- Zugriff: `handler.ServeHTTP` prüft das Recht vor dem Lesen von Pfad und Body. Die Reihenfolge ist 401 → 403 (mit `rights`, bei der Liste `ForbiddenAny`) → 404. Zugehörigkeiten brauchen `core.members.read`/`write`, Struktur und Assistent `core.departments.write`. Fehler des Autorisierers führen nie zu einer Freigabe.
- IDOR `{mid}`/`{id}`: `membershipIn` sowie UPDATE und DELETE nutzen immer `WHERE id = ? AND member_id = ?`. Bei `fee-change` wird die Abteilung aus der gelesenen Zeile übernommen, die Beitragsart muss zur Abteilung gehören (Dienst + Trigger). Das Protokollziel von Beitragsarten (`department/<id>`) stammt aus der Zeile.
- Routing: Der Mount `/api/v1/members/{id}/departments` ist spezifischer als `/api/v1/members/`. Der Mitglieder-Handler bleibt unberührt, das Paket `members` importiert `departments` nicht.
- Guards: Alle Schreibwege an Zugehörigkeiten laufen über `changeMemberships`, alle Strukturwege über `changeStructure`. Der Guard läuft nach dem Schreiben und vor dem Commit, ein Fehler führt zum Rollback. Lauf zur Löschfrist und Kaskade laufen ohne Guard (nur Entfernen, dokumentiert). Austritt und „Austritt zurücknehmen“ stehen als Weg 3 in der Wegeliste für Teil 3 im Konzept.
- Nebenläufigkeit: `store.Tx` öffnet mit `BEGIN IMMEDIATE`. Prüfungen auf Zyklus, Tiefe und Grenzen sowie die Schreibvorgänge laufen damit unter einer Schreibsperre, zusätzlich sichern Trigger die Regeln ab.
- Eingaben: Der Body ist auf 16 KiB begrenzt, nur `application/json` wird angenommen (CSRF), unbekannte Felder und nachfolgende Daten werden abgelehnt, Decoder-Meldungen werden nicht weitergegeben. Namen werden wie Rollennamen geprüft (Steuer-/Formatzeichen), Schlüssel per Regex und CHECK. UUID- und Datumsformat werden geprüft. Alle SQL-Abfragen sind parametrisiert, Listen werden über `json_each(?)` übergeben. Grenzen: 200 Abteilungen, Tiefe 5, 20 Beitragsarten, 50 Zugehörigkeiten.
- Geheimnisse/Zufall: UUIDv4 aus `crypto/rand`, keine Schlüssel im Code.
- DSGVO/Logs: Im Prüfprotokoll stehen nur Kennungen und Feldnamen. `fail` und `PurgeExpired` loggen nur Kennungen und Anzahlen. Fehlertexte der Trigger und Constraints enthalten keine Werte. Die Auskunft-ZIP enthält `department_memberships`. Der Eintrag in `records.Core` nennt Zweck, Rechtsgrundlage, Frist und den Hinweis auf Art. 9. Zugehörigkeiten werden per Kaskade gelöscht, beendete Zugehörigkeiten aktiver Mitglieder in einem eigenen Lauf, abgerechnet nach vollen Kalenderjahren. `Cache-Control: no-store` ist gesetzt.
- Liste nur mit `core.departments.write`: Sie liefert Strukturdaten ohne `current_members`, also keine personenbezogenen Daten.
- Module: Es gibt keine neue Modul-Schnittstelle, Module erreichen nichts davon.
- Lieferkette: keine neuen Abhängigkeiten (nur Standardbibliothek).
- Härtung: Fehlerantworten enthalten nur Codes und keine Interna. Die Security-Header setzt weiterhin `server.NewHandler`.
- Tests: `go test` für departments, members, store und vos-core grün.

Urteil: OK
