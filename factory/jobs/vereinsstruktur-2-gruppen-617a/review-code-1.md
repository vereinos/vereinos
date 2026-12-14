# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
1. [niedrig] `core/internal/departments/departments.go:609f` – Kommentar über `Delete` wurde auf eine Zeile verlängert (>einige übliche Zeilenlängen im Paket) statt wie im Rest des Pakets umzubrechen; rein kosmetisch, kein Verstoß gegen gofmt.
2. [niedrig] `core/internal/groups/http.go:343-347` – Nach erfolgreichem `Decode` wird mit `dec.Token()` auf zusätzliche Daten nach dem JSON-Objekt geprüft; das ist eine sinnvolle Übernahme aus dem `departments`-Muster, aber nirgends kommentiert, warum (nur minimal, keine Handlung nötig).

Keine Befunde mit hoch/mittel gefunden.

## Prüfung gegen Spec/Build
- Migration 0043 entspricht AC1 (CHECK, Trigger für `kind` fest, Regel nur in Regelgruppen, Beitragsart der eigenen Abteilung, Beitragsart nie mit `subtree`, Einträge nur in Gruppen von Hand); `store/groups_test.go` deckt jede Trigger-Ablehnung und die Meldungstexte ab.
- `groups.Service` hat genau eine Funktion je Schreibart (`Create`, `Update`, `Delete`, `AddMember`, `RemoveMember`), alle über `change()` mit Guard nach dem Schreiben vor dem Commit und Audit in derselben Transaktion (AC8, `TestGuard` prüft Rollback aller sechs* Schreibarten – fünf Service-Methoden ergeben sechs geprüfte Fälle, da Delete und Rename/Rule separat getestet werden – deckungsgleich mit Spec „sechs Schreibarten“ wenn man Create/Update(Name)/Update(Rule)/Delete/Add/Remove zählt).
- Regelauswertung (`MembersOf`, `GroupsOfMember`) nutzt `departments.Subtree`/`MembersIn`/`PlacementsOf`/`Ancestors` wie vorgeschrieben, keine materialisierte Liste; Tabellentests (`TestRuleMembers`, `TestRuleFollowsStructure`) decken die in AC3/AC4 genannten Fälle ab (Abteilung mit/ohne Subtree, mit Beitragsart, mehrere Zeilen als Oder, künftig/beendet/aktiv, Austritt, Verschieben einer Abteilung).
- Gruppen von Hand zählen nur aktive Mitglieder (`activeOn`, gleiche Regel wie `members.Status`); Austritt/Rücknahme getestet (`TestManualGroupLeaving`, AC5).
- `departments.Delete`/`DeleteFeeType` geben `409 in_use` mit Grund `group_rules`, geprüft zusätzlich zu den bestehenden Gründen (AC6); Löschen der Gruppe kaskadiert Regel und Einträge (`ON DELETE CASCADE`, `TestDeleteGroup`).
- Rechte `core.groups.read`/`core.groups.write` mit `requires`-Kette (write→read→members.read) in `CoreRights`/`AdminRights`/`requires`; `GET /api/v1/roles/rights` und Rollenvalidierung decken AC7 ab (zwei `missing_requirement`-Fälle), Oberfläche (`roles.ts`, `admin.ts`, Locales) aktualisiert.
- API-Rechteprüfung in `groups/http.go` erfolgt vor Pfad-Routing und vor dem Lesen des Bodys (`ServeHTTP` prüft zuerst `GroupsRead`, dann bei Schreib-Methoden `GroupsWrite`), Body auf 16 KiB begrenzt – Muster `departments/http.go` übernommen; Fehlerform bewusst wie `departments` (`409 exists` statt wörtlich `conflict`), im Handoff klar benannt.
- Prüfprotokoll: fünf Aktionen mit Ziel, keine Namen in Details (`TestLogsHoldNoNames`, `TestAudit`), AC9.
- Kaskade beim Löschen eines Mitglieds: `core/cmd/vos-core/groups_wiring_test.go` prüft `group_members`-Zeilen verschwinden bei `EraseNow` und Fristlauf (AC10).
- Auskunft: Abschnitt `groups` mit `source: manual`/`rule`, `GET /api/v1/records` mit Eintrag `group_members` (AC11, `dataexport_wiring_test.go`).
- `./scripts/check` grün, i18ncheck deckt neue Rechtenamen (de/en) ab (AC12).
- Dokumentation: `docs/datenschutz/gruppen.md` neu, `docs/rollen.md` mit Abschnitt „Gruppen“ und API-Pfaden, Hinweis auf Art. 9 in Datenarten und Verzeichnis – wie Spec gefordert.

Abweichungen gegenüber der Spec sind im Handoff (`build.md`) offen benannt und sachlich begründet (Fehlerform `409 exists`, Idempotenz von `POST …/members`, `kind` im PATCH nur gleichbleibend, `SuggestKeyOr`) – keine davon widerspricht einem Akzeptanzkriterium.

Urteil: OK
