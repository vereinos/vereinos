## Runde 1
Status: FERTIG
Commits: 8e262fc Import and export departments and memberships · c3ec2e2 Add the departments page, assistant and member UI · ecb12ee Name the department code of the import after its field · 80c70da Document departments in the UI, export and import; add help · 1a7ce45 Cover departments in the CLI, the browser check and the wiring · 7155679 gofmt the import command
Geändert:
- `core/internal/departments/memberships.go` – `changeMemberships` in `changeMembershipsTx` geteilt; neue `AddTx` (Add in fremder Transaktion, optional „nur wenn nie in dieser Abteilung“) läuft durch dieselbe Schreibfunktion (Guard, Grenze, Protokoll); Kommentar zu `day=""` in `membershipIn` (Review 1a, niedrig).
- `core/internal/departments/transfer.go` (+ Test) – `Structure` (Pfade), `MembershipRows`/`CountMemberships` mit `Scope` current/past/all, `CurrentPaths`, `ImportView` (Auflösen per Name oder Pfad, Beitragsart per Name/Schlüssel, `HasAny`, `FirstStart`).
- `core/internal/members/import.go` (+ Test) – `ImportWith` mit Hook `ImportAfter(ctx, tx, ids)` in der Import-Transaktion (members kennt departments weiterhin nicht); Trigger `joined_on` hinter Zugehörigkeitsbeginn → `update.N.joined_on = after_department_start` statt 500.
- `core/internal/clubimport` (+ `departments_test.go`) – Felder `department`, `fee_type` mit Synonymen; Codes `unknown_department`, `ambiguous_department`, `unknown_fee_type`, `department_after_left`, `after_department_start` (Vorschau); Vorschau zählt `departments`; Import ruft `AddTx` im Hook; Ergebnis `departments` (omitempty), Prüfprotokoll `count_departments`.
- `core/internal/clubexport` (+ `departments_test.go`) – Arten `departments`, `department_memberships` (Pfad `department-memberships`, Recht `core.members.read`, Filter über `status`), Spalte `departments` der Mitgliederliste (nicht vorausgewählt); ohne `DepartmentSource` werden die Arten nicht angeboten.
- `core/cmd/vos-core` – Verdrahtung beider Dienste mit `c.departments`, Wiring-Test Import/Export.
- `core/cmd/vos` – `vos import members` kennt die neuen Felder und importiert auch, wenn nur Zugehörigkeiten dazukommen; Hilfe von `vos export` nennt die Arten.
- `web/app` – Seite `/verwaltung/abteilungen` (Baum mit h2–h6, Chips, Mitgliederzahl als Link, Menüs mit deaktivierten Aktionen + Grund, Dialoge), Assistent `/verwaltung/abteilungen/einrichten` (4 Schritte, Später/Jetzt nicht, Teilfehler), Hinweiskarte auf der Verwaltungs-Startseite, Abschnitt „Abteilungen“ auf der Mitgliedsseite, Abteilungsfilter der Mitgliederliste, Abteilung bei „Neues Mitglied“ (zweiter Aufruf), Export-/Import-Texte; neue Bausteine `action-menu.tsx`, `department-dialogs.tsx`, `member-departments.tsx`, `lib/departments.ts`; i18n de/en; Tests.
- `web/e2e` – Einrichtung legt Abteilungen und eine Zugehörigkeit an; neuer Ablauf `core/abteilungen`, `core/mitglieder` erweitert (Filter, Abschnitt, Dialog).
- Doku – `docs/abteilungen.md` (Oberfläche, Assistent), `docs/import.md` (Abschnitt Abteilungen, CLI), `docs/export.md`, `docs/mitglieder.md`, `docs/datenschutz/abteilungen.md`, `docs/rollen.md` (Link auf `abteilungen.md`, Review 1a), Hilfe `docs/hilfe/{de,en}/abteilungen.md`.
Prüfungen: ./scripts/check – grün (`# skipped 0`); ./scripts/browsercheck --core – grün (Exit 0, 72/72, 104 Tests, inkl. core/abteilungen und core/mitglieder in 360 px/Desktop, hell/dunkel).
Review-Punkte: Runde 1 – keine eigenen; aus 1a umgesetzt: Import fängt `joined_on` hinter Zugehörigkeitsbeginn ab (Vorschau + Transaktion), Tx-Variante `AddTx` über `changeMemberships`, `docs/rollen.md` verlinkt `abteilungen.md`, Kommentar zu `day=""`.

Keine Migration nötig.

Akzeptanzkriterien 1b:
13. `departments-wizard.test.tsx` (Karte, Später/Jetzt nicht, Anlegen mit Beitragsarten, Teilfehler, Überspringen), Neustart über das Seitenmenü in `admin-departments.test.tsx` und e2e `abteilungen`.
14. `member-departments.test.tsx` (hinzufügen, wechseln, beenden, korrigieren, löschen mit Fokus auf „Abbrechen“, Fehlercode als Satz).
15. `clubexport/departments_test.go` (CSV/XLSX/JSON beider Arten, Spalte `departments`), `clubimport/departments_test.go` (Abteilung/Beitragsart, Zeilenfehler blockieren mit Zeilenangabe, Guard erreicht und Rollback), „Neues Mitglied“ nutzt `POST …/departments` (= `Add` → `changeMemberships`, Guard aus 1a-Test), `TestDepartmentsTransferWiring`.
16. siehe Prüfungen.

Abweichungen / Entscheidungen:
- Filter „wirksam/alle“ der Zugehörigkeiten nutzt den vorhandenen Parameter `status`: `active` = heute wirksam, `left` = beendet, `all` = alle (auch künftige). So bleiben API, Assistenten-Stand und CLI unverändert; die Oberfläche beschriftet ihn eigens („Nur heute wirksame“ …).
- Zusätzlicher Importcode `department_after_left` (Austritt am Eintrittstag, Zugehörigkeit kann nicht beginnen); `members.CodeAfterLeft` hätte „Eintritt liegt nach dem Austritt“ gezeigt und wäre irreführend.
- Ein vorhandenes Mitglied bekommt eine Zugehörigkeit nur, wenn es nie (auch nicht beendet) in der Abteilung war; eine abweichende Beitragsart ändert der Import nicht („sonst unverändert“). `AddTx(onlyIfNone)` prüft das erneut in der Transaktion.
- Die Mitgliederzahl auf der Seite ist die direkte (`current_members`), der Link filtert daher mit `unter=0`.
- Löschen ist in der Oberfläche nur bei heutigen Mitgliedern deaktiviert; beendete Zugehörigkeiten kennt die Liste nicht, der Kern meldet sie mit `409 in_use`, die Oberfläche zeigt den Grund.
- Assistent legt nur oberste Abteilungen an; Unterabteilungen danach auf der Seite (Spec Schritt 2 nennt keine Hierarchie).

Hinweise für Reviewer:
- `members.ImportWith`: Hook läuft nach Mitgliedern, Änderungen und Austritten, vor der Zusammenfassung; `ids[i]` ist auch für übersprungene (vorhandene) Einträge gefüllt.
- Digest-Version des Imports auf 4 erhöht; er enthält die aufgelösten Kennungen von Abteilung/Beitragsart, nicht die Namen.
- Ohne `Departments`-Option ist eine Zuordnung der neuen Felder `400 unknown`; ohne `DepartmentSource` fehlen die Export-Arten, die Spalte `departments` bleibt leer.
- Bestehende Tests `admin-area.test.tsx` und `TestKinds` an die neue Kachel bzw. Arten angepasst.

## Runde 2
Status: FERTIG
Commits: bafecff Refuse department rows matching several members on import
Geändert:
- core/internal/clubimport/clubimport.go – neuer Zeilencode `ambiguous_member`; `matchKeys` markiert Zeilen ohne id, deren Schlüssel mehrere Mitglieder haben, `planJoins` gibt ihnen keine Zugehörigkeit, sondern den Fehler im Feld `department`; der Hook lehnt eine leere id mit `ErrInvalidRows` (422 `invalid_rows`) ab; Kommentar-Umbruch der Konstante.
- core/internal/members/import.go – `ImportWith` gibt dem Hook für einen mehrdeutigen Schlüssel `""` statt einer zufälligen id; Doku von `ImportAfter`.
- core/internal/departments/memberships.go – `Add`/`AddTx` packen Fehler ohne Mitglieds-UUID ein (kein Personenbezug mehr im `default`-Log von clubimport).
- core/internal/clubimport/departments_test.go – `TestImportDepartmentAmbiguousMember`: zwei Register-Dubletten (Vorschau-Fehler, Import 422, nichts geändert; ohne Abteilung bleibt die Zeile `existing`), Dublette erst nach der Vorschau (Transaktion lehnt ab, keine Zugehörigkeit); Guard-Test prüft, dass das Log die id nicht enthält.
- core/internal/members/departments_test.go – `TestImportWithAfterAmbiguous`: Hook bekommt `""`.
- web/app/src/pages/admin-import.tsx, admin-import.test.tsx, locales de/en – Text für `ambiguous_member`; `department_after_left` präziser („Die Abteilung beginnt mit dem Eintritt, aber der Austritt liegt am selben Tag oder davor …“).
- docs/import.md – `ambiguous_member` beschrieben, `department_after_left` „am oder vor dem Eintrittstag“.
- core/cmd/vos-core/clubexport_wiring.go – Kommentar umbrochen.
- web/app/src/components/member-departments.tsx – Einrückung der Buttons „correct“/„remove“.
Prüfungen: ./scripts/check – grün (skipped 0)
Review-Punkte:
- Security 1 [mittel] – behoben (Vorschau und Transaktion konsistent, Test mit zwei Dubletten).
- Security 2 [niedrig] – behoben (UUID aus dem Fehler in `AddTx`/`Add` entfernt, Test).
- Code 1 [niedrig] Kommentarlänge – behoben. Code 2 [niedrig] `_ = enc.Encode` – laut Review konsistent, nichts zu tun. Code 3 [niedrig] Einrückung – behoben.
- UX 1 [niedrig] Beispiel Kommatrennung – war schon vorhanden (`departmentsWizard.feeTypes.hint`: „Mehrere mit Komma trennen, zum Beispiel: Erwachsene, Kinder, Familie“), keine Änderung.
- UX 2 [niedrig] Erklärsatz im Beitragswechsel-Dialog – war schon vorhanden (`departments.member.feeChangeText` erklärt Ende am Vortag und neue Beitragsart ab dem gewählten Tag), keine Änderung.
- UX 3 [niedrig] Text `department_after_left` – umformuliert (de/en, Doku).
Hinweise für Reviewer: Eine Zeile ohne Abteilung mit mehrdeutigem Schlüssel bleibt wie bisher `existing` (übersprungen), weil sie nichts schreibt. Der Hook bricht bei leerer id die ganze Transaktion ab (wie die Vorschau die Zeile als Fehler zeigt); er überspringt sie nicht stillschweigend.

## Merge mit main
Status: FERTIG
Commits: 5440086 Merge branch 'main' into factory/vereinsstruktur-1b-13a8; 8a9a2f5 Expect seven administration destinations in the setup flow
Konflikte (von main kam kleinkram-vm-test: Postfach in ADMIN_DESTINATIONS, BAR_MAX=5/hiddenInBar, Hilfeseite mitteilungen):
- `web/app/src/components/destinations.ts`: Abteilungen aus ADMIN_TILES in ADMIN_DESTINATIONS verschoben, direkt nach „Mitglieder“ (gleiches Leserecht, fachlich zusammen); Postfach von main bleibt danach. Reihenfolge: Übersicht, Mitglieder, Abteilungen, Postfach, Konten, Verein, Rollen = 7 Ziele (M3-Rail-Maximum). Unter 600 px zeigt die Leiste die ersten 5 (bis Konten); Verein und Rollen rücken nur als aktuelle Seite an Platz 5 (hiddenInBar). Abteilungen behält den hint und bleibt Kachel auf der Startseite.
- `web/app/src/lib/help.ts`, `docs/hilfe/hilfe_test.go`: beide Hilfeseiten (abteilungen, mitteilungen) in alphabetischer Reihenfolge.
- `web/app/src/admin-area.test.tsx`: Tests beider Seiten; Zählungen auf 7 Ziele/13 Links angepasst, Leiste unter 600 px erwartet Übersicht, Mitglieder, Abteilungen, Postfach, Konten (bzw. Rollen statt Konten auf /verwaltung/rollen); mit nur core.members.read erscheint jetzt auch „Abteilungen“ in der Navigation.
- `web/e2e/flows/core/einrichtung.spec.ts` (kein Git-Konflikt, aber durch den Merge rot): erwartet auf der Rail 7 statt 6 Links.
- `docs/abteilungen.md`: Seite ist jetzt Ziel der Navigation und Kachel.
Prüfungen: ./scripts/check – grün (# skipped 0); ./scripts/browsercheck --core – grün, 76/76, 108 Tests (erster Lauf vor dem e2e-Fix: 2 rot in core/einrichtung desktop wegen Linkzahl 6).
Hinweise für Reviewer: Auf dem Handy sind „Verein“ und „Rollen“ jetzt nicht mehr in der Leiste (nur über Startseiten-Kacheln bzw. wenn aktuell). Falls Abteilungen dort weniger wichtig sind als Verein, ließe sich das Ziel ans Ende stellen.
