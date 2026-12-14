## Runde 1
Status: FERTIG
Commits: 3508d3b core: transport club structure with confirmed reach (part 3b-i)
Geändert:
- core/internal/stand/stand.go: Format `vereinos-stand/2` mit `departments`/`groups` (Typen, Sortierung, `checkStructure` mit Schlüssel-, Zyklus-, Tiefen- und Grenzprüfung), `Decode` liest `/1` mit leerer Struktur, `IsKey`, Grenz-Konstanten.
- core/internal/stand/diff.go: neue Pfade `departments.<key>…`, `….fee_types.<key>…`, `groups.<key>.name/kind/rule/roles`.
- core/internal/stand/plan.go: `PlanWith`/`Options{WithDepartments}`, neue Schritte in der Reihenfolge der Spec, sechs neue Hinweise, `Step` mit Struktur-Feldern sowie `Reach`/`Confirm` (setzt nur der Kern), `Step.IsStructure`.
- core/internal/roles/{roles,groups}.go: additiv `ApplyDefinitionsTx`, `Change.ConfirmReach` (bestätigt sensibles Recht an Regelgruppe, sonst wie bisher `ValidationError`), `BindGroupTx` (mit `Origin`), `ReachIn`, `ReachOfMembers`, `Today`; Bestehendes nur in interne Hilfsfunktionen zerlegt.
- core/internal/departments/departments.go: additiv `CreateTx`, `UpdateTx`, `CreateFeeTypeTx`, `UpdateFeeTypeTx` (mit `source`), `ListIn`; `changeStructure` läuft über `changeStructureIn` (Guard unverändert im selben Tx).
- core/internal/groups/groups.go: additiv `CreateTx`, `UpdateTx` (mit `source`), `ListIn`; `change` über `changeIn` (GroupGuard im selben Tx).
- core/internal/transport/structure.go (neu): Struktur lesen (`Structure`, auch für `buildStand`), Reichweite (`addReach`), Anwenden in einer Transaktion (`applyIn`) mit Rechteprüfung, Schlüssel→ID-Auflösung und Nachprüfung der Reichweite nach jedem Schritt.
- core/internal/transport/{transport,http,core_update}.go: Options mit Store/Departments/Groups (Pflicht), Plan im zurückgerollten Tx, Body von plan als Stand oder `{"stand","with_departments"}`, apply mit `with_departments`/`confirm_structure`/`confirm_reach`, `409 confirmation_required` mit `reach`, Neuplanung + Anwendung in einem Schreib-Tx, `applyRefusal` (neu `structure_conflict`, `structure_invalid`), Audit-Zähler; `RefusalConfirmationRequired` ist keine Plan-Ablehnung mehr.
- core/cmd/vos-core/{stand,transport}_wiring.go: Stand enthält Struktur, `GET /api/v1/stand` verlangt zusätzlich `core.groups.read`; Transport bekommt Store und Dienste.
- core/cmd/vos/{stand,stand_apply,core_update,main}.go: `--with-departments`, Zeilen für alle neuen Schritte und Hinweise (Namen nur als `stand.Quote`), Reichweite „affects N people; confirm …“, Prüfung der Kern-Antwort auf Schlüssel/confirm/reach, Texte für die neuen Ablehnungen.
- Tests: stand (Decode-/Diff-/Plan-Tabellen), transport (Reichweite, Bestätigung, Erfolg, alles-oder-nichts, Guards, admin/Trigger, sensible Rolle mit `role:<id>`, with_departments), roles (ConfirmReach, ReachIn), vos-core (Struktur im Stand ohne Personen, 403 ohne groups.read, Grenzen gleich den Diensten), vos (zwei Golden-Dateien mit allen Schritt-Arten und Hinweisen, Apply-Fälle).
- docs/stand.md, docs/rollen.md, docs/konzept-vereinsstruktur.md (E7: 3b-i erledigt), docs/cli.md, docs/architektur.md, docs/datenschutz/pruefprotokoll.md.
Prüfungen: ./scripts/check – grün (`# skipped 0`, web lief mit); ./scripts/browsercheck --core --flow core/transport – grün (4/4).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichung von der Annahme „Probelauf“:** `reach` rechnet der Kern in einer Transaktion, die er zurückrollt, schreibt dabei aber nichts. Begründung: Ein echter Probelauf über die Dienste bräuchte einen Handelnden und liefe in dessen Guards (der Plan wäre personenabhängig). Neue Abteilungen/Beitragsarten haben noch keine Mitglieder, also zählt eine geplante Regel nur mit ihren Zeilen auf bestehende Schlüssel (`groups.MembersReachedByRule` + `roles.ReachOfMembers`). Absicherung fail-closed: Beim Anwenden prüft `sameReach` nach jedem Schritt mit `reach` die echte Zahl im Schreib-Tx gegen den Plan (sonst `plan_changed`), und für sensible Fälle prüfen `BindGroupTx`/`ApplyDefinitionsTx` (`ConfirmReach`) zusätzlich selbst.
- Rollen im Plan kommen weiter aus `Options.Current` (wie bisher, optimistische Prüfung `FromName/FromRights` → `plan_changed`); Abteilungen und Gruppen liest der Kern im jeweiligen Tx neu (`planIn`).
- Web-Terminal/Bestätigung (3b-ii offen): Pläne, die eine Bestätigung brauchen, lehnt der Kern im Terminal-Weg schon bei `apply` mit `409 confirmation_required` (+`reach`) ab, und `RunConfirmed` ebenfalls; `RunConfirmed` plant ohne `with_departments`. Die Oberfläche ist unverändert; ihr Download-Knopf für den eigenen Stand prüft noch nur `core.system.read`+`core.roles.read` – Admins haben `core.groups.read`, in 3b-ii angleichen.
- `group_update` trägt `reach` bei jeder gebundenen Gruppe, auch bei reiner Umbenennung (Spec wörtlich).
- Fehlende Struktur-Rechte und verweigerte Bindungen antworten `403 roles_forbidden` (ein Code für alle Rechte-Fälle).
- Konflikte mit sammeljob-11: in `roles/groups.go` wurde `BindGroup` in `bindIn` zerlegt und Hilfsfunktionen ergänzt; `ConfirmationError`, `rolesWithOrigins` und `*_wiring.go` außer `stand_wiring.go`/`transport_wiring.go` sind unberührt.

## Runde 2
Status: FERTIG
Commits: 4939091 Merge branch 'main' into factory/vereinsstruktur-3b-transport-8c3b (ohne Konflikte); a2d6c3e transport: honest CLI texts for structure steps, review fixes
Geändert:
- core/cmd/vos/stand_apply.go: `confirmation_required` sagt ehrlich, dass Struktur-Schritte bis 3b-ii nirgends angewendet werden, und nennt den Weg von heute (von Hand unter Administration → Structure/Roles, dann `vos stand apply` für Rollen und Module); `403 roles_forbidden` nennt fehlende Rechte (nur Werte, die wie Rechte aussehen) oder erklärt die Eskalationsregeln; `structure_*` verweisen auf das Log des Kerns; Warnung bei sensibler Rolle an Gruppe; gemeinsamer Hilfetext für `--with-departments`.
- core/cmd/vos/stand.go: Struktur-Schritte statt „confirmed in the browser“ mit „not by vos stand apply yet (docs/stand.md): by hand in …“; Offline-Hinweiszeile zur Reichweite; `warning: everyone in group X gets the sensitive <recht>` (über `roles.Sensitive`); `affects 1 person`/`affects nobody yet`; `key_missing` nennt Abteilung bzw. Beitragsart und empfiehlt das Flag nur ohne `--with-departments`; Handlungsanweisungen bei `binding_*`.
- core/cmd/vos/main.go: Hilfe kürzer gegliedert, eigene Zeile für `--with-departments`, Einschränkung genannt.
- core/internal/stand/plan.go: `key_missing` je fehlendem Schlüssel mit Pfad `groups.<g>.rule.<abteilung>[.<beitragsart>]`.
- core/internal/store/store.go: neu `Store.ReadTx` (`BEGIN DEFERRED` über `TxOptions{ReadOnly}`; modernc nimmt dann nicht `_txlock=immediate`).
- core/internal/transport/http.go: `planned` in `ReadTx` statt Schreib-Tx mit `errRollback`; `plan`/`apply` verlangen `core.groups.read`, sobald der Plan Struktur zeigt (Schritt oder Hinweis auf `departments.`/`groups.`); `roles_forbidden` mit `rights`.
- core/internal/transport/structure.go: Reichweite je Gruppe in `addReach` zwischengespeichert (neue Regel verwirft den Eintrag); `applyIn` meldet fehlende Struktur-Rechte als `access.Forbidden(...)`; Schleife in `applyStep` ausgelagert, Fehler mit `stepSubject` (Art + Schlüssel) eingepackt.
- core/internal/transport/transport.go: `stepSubject` (auch für `stepList`).
- core/internal/roles/groups.go: `ReachOfMembers` zählt verschiedene Konten wie `reachOf`.
- Tests: store (`ReadTx` wartet nicht auf Schreiber, sieht nichts Unbestätigtes), roles (`ReachOfMembers` = `ReachIn`), transport (403 ohne `core.groups.read` bei plan/apply, auch nur durch Hinweis; Rechte in `roles_forbidden`; Log nennt Schritt ohne Namen), stand (neue Pfade), vos (Goldens, Apply-Fälle für neue Texte, `affects`, `missingKey`).
- docs/stand.md: Kasten „Heute nur planen, noch nicht anwenden“ oben in „Vereinsstruktur im Plan“; „Berechtigungslogik“ ersetzt; Zeilen, Hinweise, Lesen-Recht, `roles_forbidden` mit Rechten, Log, Lese-Transaktion beschrieben.
Prüfungen: ./scripts/check – grün (`# skipped 0`); ./scripts/browsercheck --core --flow core/transport – grün (4/4).
Review-Punkte:
- UX 1 (Sackgasse confirmation_required): behoben, Text + Doku oben. Ein `--confirm` in der CLI habe ich nicht gebaut (neuer Umfang, Bestätigung gehört laut Spec auf die Transport-Seite 3b-ii).
- UX 2 („confirmed in the browser“): behoben.
- UX 3 (Offline-Reichweite, sensible Rollen): behoben.
- UX 4 (key_missing): behoben. Hinweis: mit `--with-departments` kann der Hinweis nicht auftreten, weil `Decode` jede Regelzeile auf Schlüssel der Datei prüft; der Text dafür ist trotzdem korrekt.
- UX 5–8, 10: behoben (Plural, Hilfe, Handlungsanweisungen, Log-Verweis + Schlüssel im Log, Begriff).
- UX 9 (403 nennt Recht): behoben für Struktur-Rechte; Eskalationsfälle bleiben bewusst ohne Recht (wie `403 forbidden` im Rest des Kerns).
- Code 1 / Security 2 (Lese-Tx, Cache): behoben. Code 2 (ReachOfMembers): behoben; da `accounts.member_id` je Konto ein Mitglied hat, war die Zahl schon gleich, jetzt aber identisch gerechnet. Code 3: nur zur Kenntnis.
- Security 1 (groups.read beim Plan): behoben, zusätzlich bei `apply` (gleiche `reach`-Antwort), plus Hinweise auf Gruppen.
Hinweise für Reviewer:
- `ReadTx` erzwingt kein Nur-Lesen in SQLite (modernc setzt nur den BEGIN-Modus); `planIn` schreibt nichts, `release` plant weiter im Schreib-Tx neu.
- Die Web-Oberfläche ist unverändert; ein Nutzer ohne `core.groups.read` bekommt dort bei einem Struktur-Plan `403 forbidden` (in 3b-ii mitnehmen).
