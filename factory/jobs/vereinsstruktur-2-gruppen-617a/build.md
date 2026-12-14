## Runde 1
Status: FERTIG
Commits: 78a2e0c core: groups of members, by hand and by rule (structure 2a) · 940b73a docs: groups tables in the club structure concept
Geändert:
- `core/internal/store/migrations/0043_groups.sql` – `groups`, `group_rules` (mit Spalte `position` 0–19 für die Reihenfolge, PK group_id+position), `group_members` (mit `added_at`); Trigger: Art fest, Regelzeilen nur in Regelgruppen, Beitragsart der eigenen Abteilung, Beitragsart nie mit subtree, Einträge nur in Gruppen von Hand (INSERT und UPDATE OF group_id).
- `core/internal/store/groups_test.go` – Migration ab 0042 mit Daten, jede Trigger-Ablehnung, CHECKs, RESTRICT/CASCADE; Meldungstexte gegen die SQL-Datei geprüft (Konstanten nur im Test, weil der Dienst vorher selbst prüft).
- `core/internal/groups/` (neu) – `groups.go` Dienst (Create/Update/Delete/AddMember/RemoveMember, je eine Funktion, alle über `change` mit Guard nach dem Schreiben vor dem Commit, Audit in derselben Tx), `members.go` (`MembersOf`, `GroupsOfMember` als Paketfunktionen mit `q`, `Counts`, `Members` mit Namen, `GroupsOf`), `export.go` (Auskunft), `http.go` (API); Tests `groups_test.go`, `http_test.go`.
- `core/internal/departments` – Helfer exportiert statt kopiert (`CheckName`, `CheckKey`, `ValidID`, `NewID`, `UniqueKey`, `SuggestKeyOr`), neu `PlacementsOf` (Abteilung+Beitragsart eines Mitglieds an einem Tag) und `Ancestors` für `GroupsOfMember`; `Delete`/`DeleteFeeType` melden `in_use` mit Grund `group_rules`.
- `core/internal/access` – `GroupsRead`, `GroupsWrite`, in `CoreRights`, `AdminRights`, `requires` (write→read→members.read); Tests.
- `core/internal/roles/*_test.go` – Katalogumfang 24, `requires` der neuen Rechte in `GET /api/v1/roles/rights`, zwei `missing_requirement`-Fälle.
- `core/internal/records` – Eintrag `group_members` (Zweck, Datenarten mit Art.-9-Hinweis, Frist, Empfänger) + Test.
- `core/internal/dataexport/records.go`, `core/internal/i18n/locales/{de,en}.json` – Abschnitt `groups` der Auskunft mit Texten.
- `core/cmd/vos-core` – `groups_wiring.go` (API-Mounts, Auskunftsabschnitt), `main.go`/`dataexport_wiring.go` verdrahtet; `groups_wiring_test.go` (Routen, Regelgruppe, 409 group_rules, Verzeichnis, Kaskade bei EraseNow und Fristlauf); `dataexport_wiring_test.go` prüft `core/groups.json` und Berichtstexte.
- `web/app/src/lib/roles.ts`, `lib/admin.ts`, Locales de/en (`roles.right.*`, `roles.rightShort.*`), Testdaten `test/render.tsx`, `test/roles.ts`, `pages/role-edit.test.tsx` (18→20 Kern-Rechte).
- Doku: neu `docs/datenschutz/gruppen.md`; `docs/rollen.md` (Rechtetabelle, Voraussetzungen, Abschnitt „Gruppen“ mit API), `docs/datenschutz/pruefprotokoll.md`, `docs/datenschutz/auskunft.md`, `docs/abteilungen.md` (Grund `group_rules`), `docs/konzept-vereinsstruktur.md` (Tabellen).
Prüfungen: ./scripts/check – grün (`# skipped 0`, „✓ all checks passed“). `./scripts/browsercheck --core --flow core/rollen` – grün (4/4, Exit 0).
Review-Punkte: – (Runde 1)
Bestätigte Annahmen:
1. `GET /api/v1/roles/rights` liefert unter `groups` je Recht `requires` (`roles/http.go`, `groupRightJSON`); die Rollenprüfung `missing_requirement` liest `access.Requires` über den Katalog. Die neuen Rechte erscheinen dort mit `requires` (Test in `roles/http_test.go`).
2. Einzige eingebaute Rolle ist `admin` (Migration 0004, `builtin = 1`; keine weitere Migration setzt `builtin`). `admin` hat die neuen Rechte implizit; es gibt keine andere eingebaute Rolle, die etwas bekommen könnte.
Hinweise für Reviewer:
- **Fehlerform 409:** Spec sagt „409 conflict“, aber zugleich „Fehlerformen wie bei departments“. Departments antwortet `409 {"error":"exists","fields":{...}}`; ich habe genau diese Form übernommen (gleiches Fehlerhandling in 2b). Bei Wunsch nach wörtlich `"conflict"` ist es eine Zeile in `groups/http.go`.
- **Rechteprüfung:** Jeder Pfad braucht `groups.read`, schreibende zusätzlich `groups.write` (AC 7 „ohne groups.read 403 auf alle Pfade“), beides vor Pfad und Body.
- **Entscheidungen ohne Vorgabe in der Spec:** `POST …/members` ist idempotent (204, kein zweiter Audit-Eintrag, kein Guard); ausgetretene Mitglieder (`left_on ≤ heute`) lassen sich nicht aufnehmen (`400 member_id=left`); eine Regel braucht 1–20 Zeilen, doppelte Zeilen → `rule.<n> = duplicate`; `rule` ist in der API `null` bei Gruppen von Hand; `kind` im PATCH nur gleich der bisherigen Art (`400 kind=fixed`).
- **Schlüsselvorschlag:** `departments.SuggestKey` fällt auf „department“ zurück; für Gruppen gibt es `SuggestKeyOr(name, "group")` (SuggestKey ruft es auf, Verhalten unverändert).
- **GroupChange:** `Members` = betroffenes Mitglied bei member_add/remove, alle Einträge beim Löschen einer Gruppe von Hand; bei Regeländerungen nur `RuleBefore`/`RuleAfter` – T3 berechnet die Mitglieder per `MembersOf(tx)` (im Test geprüft, dass der Guard die Tx sieht).
- **Auskunft:** `core/groups.json` mit `source: "manual"` + `added_at` bzw. `source: "rule"` („aus Regel“ als maschinenlesbarer Wert; der Bericht zeigt die Zahl „Gruppen (von Hand und heute aus Regel)“). Einträge von Hand erscheinen auch nach Austritt, solange gespeichert.
- Rechtsgrundlage im Verzeichnis: lit. b und lit. f (Organisation) – bitte fachlich prüfen.
- `MembersOf` für Regelgruppen fasst Zeilen ohne Beitragsart zu einer Abfrage zusammen, Zeilen mit Beitragsart je eine; `GroupsOfMember` wertet über `PlacementsOf` + `Ancestors` aus und ist im Tabellentest gegen `MembersOf` je Mitglied abgeglichen.
- `web/node_modules` fehlte im Worktree; `pnpm install --frozen-lockfile` ausgeführt (nicht in Git).
