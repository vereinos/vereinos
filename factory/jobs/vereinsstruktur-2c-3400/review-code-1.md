# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (erneut ausgeführt; der von build.md erwähnte Vorher-Befund `TestManifestHelperRoleHint` ist in main (cf77d00) behoben und im Job-Branch gemergt; das Skript endete mit „✓ all checks passed“, Web-Tests, Manifeste, i18ncheck, Fuzz und Go-Tests inklusive)

## Befunde
Keine.

Stichproben gegen die Spec:
- `clubexport/groups.go`, `clubexport.go`, `write.go`, `http.go`: Exportarten `groups`/`group_members`, Spalte `groups` in `members` mit `ColumnRights`, 403 mit `rights` bei fehlendem Spaltenrecht, `…/kinds` blendet die Spalte/Art ohne Recht aus, `offered()` verhindert das Anbieten ohne `GroupSource` – wie in Spec/AK 1–4 verlangt.
- `groups/members.go`: `GroupNamesOf` liest Gruppen, manuelle Einträge und Platzierungen je Aufruf einmal (Batch über `memberIDs`), gleicht Regeln im Speicher ab; `loadGroups` sortiert nach Name, deshalb sind die Gruppennamen je Mitglied sortiert (AK 4). Test `TestMembersGroupsColumn` belegt mit `PageSize = 2` genau zwei Aufrufe für drei Mitglieder auf zwei Seiten.
- `groups_test.go` (clubexport) deckt AK 1–4 ab: Spalten/`rule`-Text/`count` in CSV/JSON, Protokolleinträge ohne Namen, Austritt ab Austrittstag + `?status=` → 400, Rechteprüfungen für beide Arten einzeln und ohne frische Sitzung, `…/kinds` ohne die Arten, Spalte `groups` mit eigenem Recht und `GroupSource == nil`.
- `core/cmd/vos/groups.go` + `groups_test.go`: `vos groups list`/`members` wie gefordert, unbekannter Key → Exit 2 ohne Wiederholung des Werts, `403` → Exit 1 mit genannter Berechtigung (AK 6).
- `core/cmd/vos/export_test.go`: `TestExportGroupsLikeBrowser` vergleicht CLI- und Browser-Antwort über echten Handler (AK 5).
- `admin-group-print.tsx`: Name, Stand-Datum, sortierte Tabelle, leere Spalte, `window.print()`, `print:hidden`-Klasse, kein Gruppenname im Dokumenttitel (AK 7, Datenschutzvorgabe).
- Router-State (`admin-groups.tsx`, `groups-wizard.tsx`, `lib/groups.ts`): `{notice, id}` ohne Namen, Name kommt für „gelöscht“ aus der API, Namensübergabe an den Assistenten per `handOverGroupName`/`handedOverGroupName` im Speicher statt `history.state` (AK 8).
- `members/http.go`: eigene `group`-Validierung entfernt, nur noch Rechteprüfung und Durchreichen; `groupCond` lebt laut Diff nur noch in `members.Service` (AK 9).
- `group-rule-editor.tsx`: Live-Region mit „Zeile N entfernt“ beim Entfernen; Seitenmenütext wechselt bei nicht leerer Liste (AK 10).
- `records.go`/`docs/datenschutz/gruppen.md`: identischer neuer Wortlaut mit „Art. 21“ in de/en, durch Test (`records_test.go`) gegen die Doku-Datei abgeglichen; `docs/konzept-vereinsstruktur.md` ergänzt T4 (c) wie beschrieben (AK 11).
- Kleinkram 2a (Kommentar-Umbruch in `departments.go`, Kommentare in `groups/http.go`/`members.go`) umgesetzt.

Keine Abweichungen von spec.md/build.md festgestellt; Begründungen für geringe Formulierungsunterschiede (z. B. „; “ statt „ / “ im Regeltext, `lang`-Parameter) sind im build.md nachvollziehbar dokumentiert und technisch sinnvoll (Kollision mit dem bestehenden Pfadtrenner).

Urteil: OK
