# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (Namen gelöschter Stände) ist behoben. `store/moves.go` `hideApiaries` blendet `FromName`/`ToName` jetzt auch aus, wenn die Stand-ID NULL ist und der Actor nicht OWNER ist. In `HiveMoves` kommt die Rolle aus `getHive` (Rolle am heutigen Stand), in `MoveHives` aus `s.Role(…, to)` (dort steht das Volk danach). Die Rolle OWNER lässt sich nicht vergeben (`members.go` erlaubt nur EDITOR/VIEWER). Wegen `sameOwner` gehört jeder Stand im Verlauf derselben Halterin. Der Store-Test deckt es ab: Nach dem Löschen von A sieht die Halterin „Garten“, Editor und Fremder bekommen `nil`.
- Weitere Stellen mit den Namenskopien: `/vos/export` (`api/vos.go:558`) und die Jahresbilanz (`store/yearreport.go:353`). Beide gibt es nur für die Halterin über die eigenen Stände, also kein Leck.
- `harvestId` im 409 verrät nichts. `notInOpenHarvest` sucht nur Ernten am Stand `from` (Umsetzen) bzw. am heutigen Stand (Rückgängig). An diesem Stand hat der Aufrufer vorher die Rolle EDITOR nachgewiesen (`writableHive` bzw. die Rolle aus der Schleife in `MoveHives`/`UpdateHive`). Eine Ernte lesen darf schon ein VIEWER des Stands (`getHarvest(…, RoleViewer)` über `accessCTE`). Der Aufrufer bekommt also nur eine ID, die er ohnehin abrufen kann. Ohne Zugriff aufs Volk antwortet der Server vorher mit 404/403. Die ID ist eine UUID und kein Zähler, man kann daraus nichts ableiten.
- `MoveError.Is` vergleicht Meldung und `Conflict`, damit greifen `errors.Is` mit den Sentinels und `errors.As` in `fail` weiter. Der Sentinel `ErrMoveOpenHarvest` wird kopiert und nicht verändert, es gibt also keinen geteilten Zustand zwischen Anfragen. `reason` kommt nur aus Konstanten. Die Meldung nennt keine Werte.
- `writeMoveConflict` nutzt dieselbe Fehlerstruktur wie `writeError`, ohne Interna. Der API-Test prüft `reason`/`harvestId` für `openHarvest` und `notLatest`.
- Oberfläche: `useOpenHarvestHives` liest die offenen Ernten nur über die bestehenden Ernte-Endpunkte, die der Server prüft. Der Hinweis im Dialog ist nur eine Bequemlichkeit, der Server prüft selbst und antwortet mit 409. Das neue Markup nutzt kein `dangerouslySetInnerHTML`. Der Link zur Ernte geht an eine interne Route.
- Umbenennung in „Jahresbilanz“: Nur Texte und der CSV-Dateiname ändern sich, der Name kommt weiter nur aus Konstanten und dem Jahr. Header (`no-store`, CSP, `nosniff`) sind unverändert, der Test ist angepasst.
- Merge mit main: Im Verarbeitungsverzeichnis `docs/datenschutz/imkerei.md` stehen Empfänger (inkl. gelöschter Stände), Auskunft und Löschung für `hive_moves` wieder richtig.
- Lieferkette: keine neuen Abhängigkeiten.
- `go test ./modules/imkerei/...` ist grün.

Urteil: OK
