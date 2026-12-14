## Runde 1
Status: FERTIG
Commits: 9040883 imkerei: author names per apiary owner and small fixes
Geändert:
- `modules/imkerei/internal/directory/directory.go`: neue `Snapshot.NameFor(owner, sub)` (Mitglied → Name; Paar Halter–Helfer → Name aus dem Helfereintrag dieses Halters; sonst und bei `nil` `("", false)`), dazu Map `pairNames`.
- `modules/imkerei/internal/directory/directory_test.go`: Tabellentest `TestNameFor` (Mitglied, Mitglied als Helfer, Helfer des Halters, Helfer zweier Halter mit dem Namen des jeweiligen, Helfer nur eines anderen Halters, ohne Halter, `nil`).
- `modules/imkerei/internal/store/{inspections,actions,quickchecks}.go`: nur lesbares Feld `OwnerSub` an `Inspection`, `Action`, `QuickCheck`; `DeleteAction` sperrt `HARVEST` nur noch mit `HarvestID != nil` (Doku-Kommentar angepasst).
- `modules/imkerei/internal/api/inspections.go`: `author.name(owner, by)` ruft `NameFor`; `actions.go`, `quickchecks.go` geben den Halter des Datensatzes mit.
- `modules/imkerei/internal/api/inventory.go`, `medicinerecord.go`: `AdministeredBy` im Bestandsbuch ruft `author.name(sess.Sub, …)`, weil sich die Signatur ändert. Das Bestandsbuch zeigt nur Stände mit Rolle `OWNER`, der Halter ist also die Sitzung (keine Verhaltensänderung für Mitglieder; ein Helfer eines anderen Halters bekäme dort ebenfalls keinen Namen mehr).
- `modules/imkerei/internal/api/helper_view_test.go`: `TestHelperNameByHost` (AK 1, API): Gina hilft Anna und Dieter, erfasst an beiden Ständen Durchsicht mit Aktion und Schnellkontrolle; Clara (Mitglied, Leserin an beiden) sieht den Namen in Liste und Einzelabruf der Durchsicht, eingebetteter Aktion, Aktionsliste und Schnellkontrolle; ohne Paar Dieter–Gina `null` an Dieters Stand, obwohl Gina weiter Annas Helferin ist. Gegenprobe mit `Name` statt `NameFor` schlägt fehl.
- `modules/imkerei/internal/store/harvests_test.go`: `TestOrphanHarvestAction` (AK 3, Store): Ernte abschließen, Volk an anderen Stand, wiedereröffnen, Ernte löschen → `HarvestID == nil`, `DeleteAction` gelingt, `UpdateAction` bleibt `ErrHarvestAction`; mit Ernte bleibt `ErrHarvestAction`.
- `modules/imkerei/internal/api/harvests_test.go`: `TestOrphanHarvestActionDelete` (AK 3, API): `DELETE /api/actions/{id}` der verwaisten Aktion gibt den bisherigen Erfolgsstatus `200`, `PUT` bleibt `409`.
- `modules/imkerei/internal/api/mcptool_test.go`, `modules/imkerei/module.json`: Version `2026.11.9`.
- `packaging/module-images.json`: Eintrag `imkerei` entfernt.
- `web/imkerei/src/components/hive-actions.tsx`, `action-list.tsx`: bei `HARVEST` mit `harvestId === null` nur „Löschen“ (`ActionButtons` kann jetzt ohne `onEdit`).
- `web/imkerei/src/components/apiary-sharing.tsx`, `locales/de.json`, `en.json`: `sharing.nobodyToAdd` ersetzt `sharing.emptyDirectory` (entfernt, sonst ungenutzt), `sharing.guestHint` einmal unter der Liste, solange unter den angezeigten Personen ein Gast ist (`text-body-medium text-on-surface-variant`).
- `web/imkerei/src/pages/inventory/stock-movement-dialog.tsx`: Feld „Charge“ nur bei `TREATMENT`, `lotNumber` nur dann gesendet und geprüft.
- `web/imkerei/src/pages/inventory/stock-item-dialog.tsx`: Name folgt der Futtersorte, solange er leer ist oder dem vorigen Vorschlag entspricht (`useRef`).
- Tests web: `guests.test.tsx` (Gast-Hinweis genau einmal, unter der Liste, verschwindet beim Filtern, ohne Gast gar nicht; „Niemand zum Hinzufügen gefunden.“ statt altem Text), `sharing.test.tsx` (dito), `inventory-material.test.tsx` (keine Charge bei Material/Futter in allen Buchungsarten, kein `lotNumber`; Arzneimittel behält „Charge“; Namensvorschlag X → Y → Hand bleibt), `harvest.test.tsx` (verwaiste HARVEST-Aktion: nur „löschen“, Rückfrage, `DELETE`), `test/fake-server.ts` (DELETE einer HARVEST-Aktion mit Ernte → 409 wie der Server).
- `web/e2e/flows/imkerei/freigaben.spec.ts`, `lager-material.spec.ts`: Gast-Hinweis im Dialog einmal sichtbar und nach Suche „bern“ weg; beim Material-Erwerb kein Feld „Charge“.
- `modules/imkerei/README.md`: Verfasser im Verhältnis zum Stand, verwaiste HARVEST-Aktion, Lager-Buchung ohne Charge bei Material, Namensvorschlag, Gast-Hinweis und Leertext im Dialog.
Prüfungen: ./scripts/check – grün (`# skipped 0`, „all checks passed“). Browserprüfung `--flow freigaben`, `lager`, `lager-material`, `ernte`: je 4/4 grün, Exit 0.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung von der Annahme „per Join“: `OwnerSub` kommt bei Aktionen und Schnellkontrollen über eine Unterabfrage `(SELECT ow.owner_sub FROM apiaries ow WHERE ow.id = h.apiary_id)` bzw. `q.apiary_id` in den Spaltenlisten, nicht über einen weiteren `JOIN`. Grund: Die Spaltenkonstanten werden mit fünf verschiedenen `FROM`-Teilen benutzt (auch `members.go`, Laden der Aktionen von Durchsichten); so reicht eine Stelle je Art. Bei Durchsichten ist `apiaries a` schon verbunden, dort `a.owner_sub`. Keine Migration.
- `Snapshot.Name` bleibt für Halter- und Mitgliedernamen (`apiaries.go`, `members.go`) und für `FindFor`; die Clubexport-Spalte „angewendet von“ (`clubexport.go`, eigene Namensfunktion) ist nicht `createdByUserName` und unverändert.
- Gast-Hinweis: bezogen auf die angezeigten (gefilterten) „Meine Helfer“; filtert die Suche alle Gäste weg, verschwindet er.
- Namensvorschlag: Die Wahl „ohne Futtersorte“ ändert weder Name noch gemerkten Vorschlag.
- Ein Löschen der verwaisten HARVEST-Aktion braucht wie jede Aktion `EDITOR`/`OWNER` (`getAction(…, RoleEditor)` unverändert).
