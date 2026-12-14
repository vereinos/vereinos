## Runde 1
Status: FERTIG
Commits: 560f546 Export, print and list groups (club structure part 2c)
Geändert:
- core/internal/clubexport/groups.go (neu): GroupSource, Zeilen der Arten `groups`/`group_members`, Regeltext je Sprache, Zahl fürs Protokoll
- core/internal/clubexport/clubexport.go: Arten `groups`/`group_members` (Rechte groups.read + members.read, Actions export.groups/export.group_members), Spalte `groups` in members, `Kind.ColumnRights`, `Kind.Groups`, `Options.Groups`, `offered()`
- core/internal/clubexport/http.go: `columnsAllowed` (…/kinds nennt `groups` nur mit Recht), `parse` (403 mit `rights` bei Spalte ohne Recht, auch in /check)
- core/internal/clubexport/write.go: Spalte `groups` je Seite über `GroupNamesOf`, count/rows der neuen Arten
- core/internal/groups/members.go: `GroupNamesOf(ctx, ids, day)` (Gruppen, Einträge und Platzierungen je Seite einmal lesen, Regeln im Speicher abgleichen), `Member.AddedAt`
- core/internal/departments/memberships.go: `PlacementsOfMembers` (Stapelvariante von PlacementsOf); departments.go: Kommentar über Delete umbrochen
- core/internal/groups/http.go, core/internal/members/members.go: Kommentare (dec.Token, groupFilter==nil)
- core/internal/members/http.go: eigene `group`-Validierung entfernt, nur noch Rechteprüfung + Durchreichen
- core/internal/records/records.go (+Test): neue Rechtsgrundlage group_members mit „Art. 21“ de/en; Test vergleicht mit docs/datenschutz/gruppen.md
- core/cmd/vos/groups.go (neu, +groups_test.go): `vos groups list|members <key|id>` (--json), Exit 2 bei unbekanntem Key ohne Wiederholung des Werts; main.go Usage/commands/withSubcommand; export.go Usage und `--lang` auch für groups
- core/cmd/vos/export_test.go: `TestExportGroupsLikeBrowser` mit echtem clubexport-Handler hinter dem Fake-Kern, CLI-Ausgabe == Browser-Antwort
- core/cmd/vos-core/clubexport_wiring.go: GroupSource verdrahtet
- core/internal/clubexport/groups_test.go (neu), helpers_test.go, calendar_test.go: AK 1–4; core/internal/groups/groups_test.go: GroupNamesOf gegen GroupsOfMember, AddedAt
- core/internal/clubimport/http_test.go: Rundreise exportiert alle Spalten außer `groups` (braucht eigenes Recht, wird nicht importiert)
- web/app/src/pages/admin-group-print.tsx (neu, +Test), app.tsx-Route `/verwaltung/gruppen/:id/druck`, index.css Print-Stylesheet (`[data-print-group]`, Tabellenlinien CanvasText)
- web/app/src/pages/admin-group.tsx: Menü auch nur lesend mit „Drucken“; Notice aus API-Namen; admin-groups.tsx/groups-wizard.tsx: Router-State `{notice, id}` bzw. `start: {kind, key}`, „Gruppe gelöscht.“, Seitenmenü „Weitere Gruppe mit Assistent anlegen“
- web/app/src/lib/groups.ts: `getGroupMembers` (mit `on`), `groupPrintPath`, Namensübergabe an den Assistenten im Speicher
- web/app/src/components/group-rule-editor.tsx: Live-Region „Zeile N entfernt.“
- web/app/src/locales/{de,en}.json: Exportarten, Hinweise, Spaltennamen, Druckansicht, neue Texte
- web/e2e/flows/core/gruppen.spec.ts: Ablauf „Druckansicht“ inkl. Print-Medium; Assistent über neuen Menütext
- docs: export.md, cli.md, hilfe/{de,en}/gruppen.md, datenschutz/{gruppen,export,pruefprotokoll}.md, konzept-vereinsstruktur.md (T4 c)
Prüfungen: ./scripts/check – rot nur durch einen vorbestehenden, fremden Test: `modules/imkerei/internal/api TestManifestHelperRoleHint` („packaging/module-images.json pins imkerei“), ausgelöst durch Commit 9ef6423 (Release-Pins 2026.11.8) auf main, unabhängig von diesem Job (Datei unverändert). Alle übrigen Schritte des Skripts einzeln grün: gofmt, vet, alle anderen Go-Tests, Fuzz, Manifeste, i18ncheck, Web typecheck + vitest (app 2035 Tests) + e2e unit (# skipped 0). ./scripts/browsercheck --core: core/gruppen, core/mitglieder, core/export je 4/4 grün (360 px/Desktop, hell/dunkel, CSP, axe).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Regelzeilen in der Spalte `rule` sind mit „; “ statt „ / “ (Beispiel der Spec) getrennt, weil „ / “ schon die Abteilungen eines Pfads trennt; JSON als Array, `null` bei Gruppen von Hand. Wegen „(mit Unterabteilungen)“ hat die Art `groups` `lang` (de/en) wie der Kalender; der Browser schickt die Oberflächensprache, `vos export --lang` gilt jetzt für calendar und groups.
- Stichtag aller Gruppenexporte ist `groups.Service.Today()` (wie Detailseite), nicht `Options.Now`.
- Der Assistentenstart aus „Neue Gruppe → Nach Regel“ bekommt im Router-State nur `{kind, key}`; den eingegebenen Namen reicht `handOverGroupName` im JS-Speicher weiter (nicht in history.state), damit der Nutzer ihn nicht neu tippen muss. Fehlt er (Neuladen), beginnt der Assistent beim Namensschritt.
- Rechtsgrundlage wörtlich: „Art. 6 Abs. 1 DSGVO: lit. b, soweit … erforderlich ist; sonst lit. f (…, Widerspruch nach Art. 21 möglich).“ – identisch in records.go und docs/datenschutz/gruppen.md (Test).
- Mit nicht leerer Gruppenliste trägt das Seitenmenü „Weitere Gruppe mit Assistent anlegen“; das e2e „Assistent Gruppen einrichten“ wurde darauf umgestellt.
