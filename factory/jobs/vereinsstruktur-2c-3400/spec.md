# Vereinsstruktur Teil 2c: Gruppen exportieren, drucken, `vos groups`

## Ziel
Seit 2b pflegen Vorstände Gruppen in der Oberfläche. Eine Liste für den Übungsabend oder die Datei für den Verband bekommen sie aber nicht: Es gibt keine Druckansicht, keine Exportart und keinen CLI-Befehl. Danach drucken sie eine Gruppe aus, exportieren Gruppen und Gruppenmitglieder wie Abteilungen (Browser und `vos export`) und fragen Gruppen mit `vos groups` ab. Nebenbei werden die niedrigen Befunde aus den Reviews von 2a und 2b erledigt.

## Umfang
- **Exportarten in `core/internal/clubexport`** (Muster: `departments`/`department_memberships` aus 1b):
  - `groups` (Pfad `groups`, `vereinos.groups-export.v1`, Liste `groups`). Spalten `id, key, name, kind, rule, count`; vorausgewählt `name, kind, count`. `rule` ist die Regel als lesbarer Text aus Abteilungspfaden („Fußball (mit Unterabteilungen) / Fußball › Kinder“), `count` die Zahl für heute.
  - `group_members` (Pfad `group-members`, `vereinos.group-members-export.v1`, Liste `members`). Spalten `group_id, group_key, group, source, member_id, given_name, family_name, added_at`; vorausgewählt `group, given_name, family_name, source`. Eine Zeile je Gruppe und Mitglied, Stand heute. Ausgetretene sind ab dem Austrittstag nicht mehr in der Gruppe, deshalb gibt es keinen Statusfilter.
  - Beide Arten verlangen `core.groups.read` und `core.members.read` und werden mit `export.groups` bzw. `export.group_members` protokolliert (nur Feldnamen und Zahl). Formate: XLSX, CSV, JSON.
  - **Spalte `groups` in `members`** (nicht vorausgewählt): Namen der Gruppen des Mitglieds heute, mit „; “ getrennt wie `departments`. Die Spalte verlangt zusätzlich `core.groups.read`. `GET …/kinds` nennt sie nur, wenn das Recht vorliegt, und eine Anfrage ohne das Recht ergibt `403` mit `rights`. Das wird als `Kind.ColumnRights map[string][]access.Right` umgesetzt.
  - Neue `GroupSource` in `Options` (nil: Arten fehlen, Spalte bleibt leer), verdrahtet in `vos-core/main.go`. Gelesen wird über `groups.Service`: `List`, `Counts`, `Members` und eine neue Stapelfunktion `GroupNamesOf(ctx, memberIDs, day)`, die je Seite rechnet und ohne zweite Regelauswertung auskommt.
  - `vos export groups|group-members` kommt ohne eigenen Code aus, weil `vos export` die Arten vom Kern holt. Nur Usage-Text und `docs/export.md` werden ergänzt.
  - Exportseite: Titel, Hinweis und Datenschutz-Hinweis je Art sowie Spaltennamen in `locales` (de, en).
- **CLI `core/cmd/vos/groups.go`** (Muster `vos members`/`vos roles`):
  - `vos groups list` gibt eine Tabelle aus Key, Name, Art und Zahl aus.
  - `vos groups members <key|id>` gibt Name, Vorname und Herkunft aus. Den Key löst die CLI über `GET /api/v1/groups` auf.
  - Kein neuer Endpunkt. Exit-Codes: 0, 1 bei Fehler, 2 bei falscher Verwendung oder unbekanntem Key. Eintrag in `commands`/`withSubcommand` und im Usage-Text.
- **Druckansicht** `pages/admin-group-print.tsx` (`/verwaltung/gruppen/:id/druck`, Menüeintrag „Drucken“ auf der Detailseite):
  - Inhalt: Gruppenname, Stand-Datum und eine Tabelle Name/Vorname, sortiert nach Name, mit leerer Spalte „Unterschrift/Notiz“.
  - Dazu der Knopf „Drucken“ (`window.print()`) und ein Print-Stylesheet, das Navigation und Knöpfe ausblendet. Daten aus `GET …/members`, Recht `core.groups.read`.
- **Kleinkram 2a:**
  - Rechtsgrundlage von `group_members` in `records.go` und `docs/datenschutz/gruppen.md` mit gleichem Wortlaut: „lit. b, soweit die Gruppe für die Mitgliedschaft nach der Satzung erforderlich ist; sonst lit. f (berechtigtes Interesse an der Organisation des Vereins, Widerspruch nach Art. 21 möglich)“, en entsprechend.
  - `docs/konzept-vereinsstruktur.md` Abschnitt 6, Pflichten T4 (c): `core.groups.read`/`core.groups.write` nur vereinsweit (Begründung: sonst Namen außerhalb des Bereichs), und die `requires`-Prüfung verlangt die vereinsweite Wirkung der Voraussetzung.
  - Den Kommentar über `Delete` in `departments.go` umbrechen. In `groups/http.go` kurz kommentieren, warum `dec.Token()` nach dem Objekt prüft, und in `members.go` (`groupFilter == nil` → `unknown`) ebenso.
- **Kleinkram 2b:**
  - Router-State nur noch `{notice, id}`, ohne Namen. Die Zielseite liest den Namen aus der API, der Assistentenstart übergibt nur Art und Key-Vorschlag (`admin-groups.tsx`, `admin-group.tsx`, `groups-wizard.tsx`). Bei „gelöscht“ zeigt die Meldung den Namen nicht mehr („Gruppe gelöscht“).
  - Die Prüfung des `group`-Filters lebt nur noch in `members.Service` (`groupCond`). `http.go` prüft weiter `groups.read` und reicht den Wert durch.
  - Das Seitenmenü sagt bei nicht leerer Liste „Weitere Gruppe mit Assistent anlegen“.
  - Der Regel-Editor sagt das Entfernen einer Zeile über `aria-live` an („Zeile N entfernt“).
- **Doku/Hilfe:** `docs/export.md`, `docs/hilfe/{de,en}/gruppen.md` (Drucken, Export, CLI), `docs/datenschutz/gruppen.md` (Export, Druck).
- **Annahmen:** keine Migration. Die Druckansicht protokolliert nichts, weil sie nur zeigt, was die Detailseite ohnehin zeigt; der Ausdruck selbst geschieht im Browser.

## Nicht im Umfang
Gruppenauswahl in „Neues Mitglied“, Mehrfachauswahl beim Hinzufügen, Exportfilter für eine einzelne Gruppe, PDF-Erzeugung im Kern, Rollen über Gruppen (T3), Transport (T3b), `vos-groups.v1` (T5). Nicht angefasst wird alles aus sammeljob-10 (club-wizard, Push-Dialog, `epoch_test`, `/gast/abmelden`, `web/e2e/check.ts`).

## Akzeptanzkriterien
1. `groups`: Ein Tabellentest in `clubexport/groups_test.go` mit einer Gruppe von Hand und einer Regelgruppe prüft Spalten, `rule`-Text und `count` (gleich `len(MembersOf)` heute) in CSV und JSON, außerdem den Protokolleintrag `export.groups` mit Spalten und Zahl ohne Namen.
2. `group-members`: Zeilen und `source` stimmen mit `groups.Service.Members` je Gruppe überein. Ein ausgetretenes Mitglied fehlt ab dem Austrittstag, und `?status=` ergibt `400`.
3. Rechte: Ohne `groups.read` oder ohne `members.read` gibt es für beide Arten `403` mit `rights`, und `GET …/kinds` nennt sie nicht. Ohne frische Sitzung gilt dieselbe Antwort wie bei den anderen Arten.
4. Spalte `groups` in `members`: Sie zeigt die Gruppen heute (von Hand und aus Regel, sortiert). Ohne `groups.read` fehlt sie in `…/kinds`, und `?columns=…,groups` ergibt `403` mit `rights`. Mit `GroupSource == nil` bleibt sie leer. Ein Test mit `PageSize = 2` belegt, dass je Seite einmal gerechnet wird.
5. `vos export groups --format json` und `vos export group-members` liefern dieselben Daten wie der Browser (Test in `core/cmd/vos/export_test.go` mit Testserver).
6. `vos groups list` und `vos groups members <key>`/`<id>` geben die erwartete Tabelle aus. Ein unbekannter Key ergibt Exit 2, `403` ergibt Exit 1 mit verständlicher Meldung (`groups_test.go`).
7. Druckansicht: Sie zeigt Gruppenname, Datum und alle Mitglieder sortiert. Ohne `groups.read` erscheint `Forbidden`, und „Drucken“ ruft `window.print` auf (vitest). Im Print-Medium sind Navigation und Knöpfe ausgeblendet (e2e in `gruppen.spec.ts`).
8. Router-State: Ein vitest-Test belegt, dass nach Anlegen, Assistent und Löschen kein Gruppenname in `history.state` steht und die Detailseite den Namen aus der API zeigt.
9. Filter: `members/http.go` enthält keine eigene `group`-Validierung mehr. Die Fälle `invalid`/`unknown`/`conflict`/`403` aus 2b-AK 5 bleiben grün.
10. Regel-Editor: Beim Entfernen einer Zeile erscheint der Ansagetext in der Live-Region. Das Seitenmenü zeigt bei nicht leerer Liste den neuen Text (vitest).
11. `records.go` und `docs/datenschutz/gruppen.md` tragen den neuen Wortlaut (Test prüft „Art. 21“ in de und en), und das Konzept enthält die T4-Ergänzung. `i18ncheck` und `no-fixed-colors.test.ts` sind grün.
12. `./scripts/check` und `./scripts/browsercheck --core` (`gruppen.spec.ts` mit Druckansicht: 360 px und Desktop, hell und dunkel, CSP, axe) sind grün.

## Sicherheit & Datenschutz
- Exporte von Gruppen sind personenbezogen und können über den Gruppennamen Art. 9 andeuten. Deshalb gelten `groups.read` + `members.read` + frische Sitzung, ein Prüfprotokoll nur mit Feldnamen und Zahl und ein Datenschutz-Hinweis auf der Exportseite wie bei Zugehörigkeiten.
- Keine Gruppen- oder Mitgliedsnamen in Logs, URLs (nur UUID), `history.state`, `localStorage` oder Fehlermeldungen der CLI. Der Dokumenttitel der Druckansicht lautet „Gruppe – Druckansicht“ ohne Namen.
- Die Spalte `groups` verlangt ein eigenes Recht, damit `members.read` allein nicht die Gruppenzugehörigkeit offenlegt.
- Es gibt keine neue Datenart und keine neue Löschfrist. Exportdateien liegen beim Verein; der Hinweis zum Schützen und Löschen steht auf der Exportseite und in `docs/datenschutz/gruppen.md`.
- Modulgrenzen bleiben unverändert: Modul-Arten sehen keine Gruppen (T5).

## Bedienung
- Druckansicht: „Drucken“ und „Zurück“, Knöpfe mit `wrapButtonClass`, ab 360 px bedienbar, Material-3-Tokens. Im Druck schwarz auf weiß über `@media print`, ohne feste Farben im Bildschirmmodus.
- Der Export läuft über den bestehenden Export-Assistenten (mit „Später“/„Jetzt nicht“); die neuen Arten erscheinen dort nur mit den Rechten.
- Alle Texte über i18n (de und en).

## Vorbild
- Teil 1b: `clubexport`-Arten und `vos export` werden 1:1 übernommen.
- OpenJVerein/hitobito: Gruppenliste als Druck oder Export mit wählbaren Spalten; die leere Spalte für Anwesenheit stammt aus der Vereinspraxis.

## Später
- Gruppenauswahl in „Neues Mitglied“, Mehrfachauswahl beim Hinzufügen (2d).
- Exportfilter `group=<id>` für `group-members`, PDF-Druckliste im Kern, gemeinsamer Assistentenzustand aller Admins (Migration).
