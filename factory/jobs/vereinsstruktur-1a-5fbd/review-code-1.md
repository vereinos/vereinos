# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
1. [niedrig] `core/internal/departments/memberships.go:357,407,444` – `membershipIn(ctx, w.tx, id, memberID, "", "")` übergibt day="" für Status-Berechnung in Update/Remove/ChangeFee; `statusOn("", started, ended, leftOn)` liefert dadurch immer einen (ungenutzten) Status, da der Rückgabewert der Funktionen nur für die Zeile selbst (nicht `Status`) gebraucht wird. Funktional unschädlich (Status wird in `find(after, …)` aus dem frisch geladenen `after` übernommen), aber die leeren Strings als "Tagesdatum" sind nicht selbsterklärend → ein kurzer Kommentar würde reichen, kein Blocker.
2. [niedrig] `core/internal/departments/http.go:108` – Für alle Pfade außer `members/…` und `GET Prefix` wird pauschal `access.DepartmentsWrite` verlangt; das deckt korrekt Abteilungen/Beitragsarten/Wizard ab (Spec Punkt 4), aber die Reihenfolge 401→403 ist nur korrekt, weil `authorize` vor jedem Routing läuft – das ist so beabsichtigt und in Tests abgedeckt (`TestDepartmentsAPIRights`), nur als Hinweis für künftige Routen-Erweiterungen in Teil 1b.
3. [niedrig] Abweichungen aus `build.md` (Code `after_end`, `parent_id unknown` statt `invalid`/`unknown`-Unterscheidung, `fee-change` verlangt `fee_type_id`, Guard nicht bei `PurgeExpired`/Kaskade) sind nachvollziehbar begründet und dokumentiert (`docs/abteilungen.md`, Paketkommentare); keine davon widerspricht einem Akzeptanzkriterium von Teil 1a.

## Prüfung gegen die Akzeptanzkriterien (1a)
1–12 sind je mit einem benannten Test abgedeckt (siehe `build.md`); Stichproben (Migration/Trigger, `changeStructure`/`changeMemberships` als alleinige Schreibwege, Guards mit vorher/nachher inkl. künftigem `started_on` und Rollback, `{mid}` gebunden an `{id}` via `WHERE id = ? AND member_id = ?`, `PurgeExpired` mit korrekter Jahresgrenze (`year(ended_on) + retention < aktuelles Jahr`) und eigenem `purgeJob` unabhängig von `members.PurgeExpired`, Auskunft/ROPA-Eintrag, Prüfprotokoll ohne Namen) wurden im Code nachvollzogen und sind konsistent mit der Spec. `go list -deps ./core/internal/members` enthält `departments` laut Build-Bericht nicht (Filter per `MemberFilter`-Funktionstyp, in `vos-core` verdrahtet).
Rechte, Prüfprotokoll-Zielwahl (`department/<id>` aus der Zeile, nie aus der Anfrage), Limits (200/5/20/50) und Feldcodes entsprechen der Spec; Dokumentation (`docs/abteilungen.md`, `docs/datenschutz/abteilungen.md`, `docs/rollen.md`, ROPA-Eintrag de/en) ist vorhanden.

## Einfachheit/Konventionen
Nur Standardbibliothek in `departments`, Namensgebung klar, Kommentare erklären das Warum (Guards, Zeitgrenzen, Abweichungen von `wizard`/`import_wizard`). Tabellengetriebene Tests liegen neben dem Code. Keine toten Codepfade gefunden.

Urteil: OK
