# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (mittel, mehrdeutiger Schlüssel) ist behoben. `matchKeys` setzt `ambiguous` bei `count > 1`. `planJoins` vergibt dann keine Zugehörigkeit und meldet im Feld `department` den Fehler `ambiguous_member`. Dieser Fall wird vor `existing` geprüft, deshalb kommt `byKey` nicht mehr zum Zug. `members.ImportWith` gibt dem Hook bei `keys[k] > 1` den Wert `""` statt einer zufälligen id aus der Map. Der Hook in `clubimport.Import` lehnt eine leere id mit `ErrInvalidRows` ab, das ergibt 422 `invalid_rows` mit Rollback der ganzen Transaktion. Vorschau und Transaktion stimmen jetzt überein, auch wenn die Dublette erst nach der Vorschau entsteht. Das zeigt `TestImportDepartmentAmbiguousMember`: Das Register und die Zugehörigkeiten beider Personen bleiben unverändert. Zeilen mit id (`updateJoins`) bleiben eindeutig. Zeilen ohne Abteilung schreiben nichts und bleiben `existing`.
- Befund 2 aus Runde 1 (niedrig, UUID im Log) ist behoben. `Add` und `AddTx` packen Fehler ohne Mitglieds-UUID ein. Auch der Weg `changeMembershipsTx` → Guard, Grenze und Trigger liefert Fehler ohne Kennung. Der Guard-Test prüft, dass das Log die id nicht enthält. Die übrigen Fehler mit Kennung (z. B. `Memberships`, `departments of %s`) liegen nicht auf dem Weg des Imports. Sie waren schon vor diesem Job vorhanden.
- Die neuen Texte für `ambiguous_member` in de/en und in der Oberfläche laufen über i18n. Es gibt keine neuen Rechte, Endpunkte, Abhängigkeiten oder Migrationen.
- Die Tests `clubimport`, `members`, `departments`, `clubexport` und `cmd/vos-core` sind grün.
Urteil: OK
