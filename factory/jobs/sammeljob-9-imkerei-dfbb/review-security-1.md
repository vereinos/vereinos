# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- `directory.NameFor` (`modules/imkerei/internal/directory/directory.go`): liefert nur Mitgliedernamen (`names`) oder den Namen aus dem Paar `(owner, sub)` (`pairNames`), sonst und bei `nil` `("", false)`. Der globale Fallback `helperNames` wird nicht mehr genutzt, der Seitenkanal „Gast ist anderswo Helfer“ ist für `createdByUserName` geschlossen.
- Alle Ausgaben von `createdByUserName` (Durchsicht, Aktion, eingebettete Aktion über `actionsOut`, Schnellkontrolle) übergeben den Halter des Datensatzes. `OwnerSub` kommt serverseitig aus `apiaries.owner_sub` (NOT NULL), per Join bei Durchsichten, per skalarer Unterabfrage mit festem Text bei Aktionen und Schnellkontrollen. Keine Injection, keine Client-Eingabe im Halter.
- Bestandsbuch (`inventory.go`, `medicinerecord.go`): `au.name(sess.Sub, …)` ist korrekt, weil `MedicineRecords` nur Stände mit `x.role = 'OWNER'` und `i.owner_sub = :sub` liefert. Halter ist also die Sitzung, kein Leck.
- Verbleibende `Snapshot.Name`-Aufrufe (`apiaries.go` Halter, `members.go`, `FindFor`) liegen laut Spezifikation außerhalb des Umfangs.
- `DeleteAction` (`store/actions.go`): Die Rollenprüfung `getAction(…, RoleEditor)` steht unverändert vor der gelockerten Sperre. Die Sperre fällt nur bei `Type == HARVEST && HarvestID == nil`. HARVEST-Aktionen lassen sich über die API nicht anlegen (`actions.go:187`), eine Aktion ohne Ernte kann also nur durch `ON DELETE SET NULL` beim Löschen der Ernte entstehen. `UpdateAction` bleibt gesperrt. Andere Sperren (SPLIT-Paar mit `ErrBothApiaries`, Rahmen-Rückbuchung, Statusneuberechnung) sind unberührt. `harvest_actions` geht laut Test mit.
- Tests: `go test ./modules/imkerei/...` grün, inklusive `TestNameFor`, `TestHelperNameByHost`, `TestOrphanHarvestAction`, `TestOrphanHarvestActionDelete`.
- Oberfläche: nur i18n-Texte, Sichtbarkeit des Löschknopfs und Formularfelder. Die Durchsetzung liegt auf dem Server, keine neue Angriffsfläche.
- Modulgrenze: nur `modules/imkerei`, `web/imkerei`, `web/e2e` und `packaging/module-images.json` (Eintrag entfernt, kein Kern-Code). Keine neuen Abhängigkeiten, keine Migration, keine neuen Datenarten, keine Namen in Logs.
Urteil: OK
