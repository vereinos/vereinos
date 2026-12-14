# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Migration 0016: Neuanlage nach dem 12-Schritte-Verfahren, Spalten 1:1 kopiert (id, owner_sub, name, fill_weight_g, archived, created_at, updated_at), `kind='jar'`. STRICT, `UNIQUE (owner_sub, name)` und die CHECKs (archived, Füllgewicht 10–40000, kind aus fünf Werten) bleiben bzw. kommen dazu. Auf `jar_types` selbst gab es in 0015 keine Indizes, Trigger oder Views, die neu angelegt werden müssten. Die Verweise aus `jar_type_parts`, `honey_fillings` und `stock_items` zeigen nach dem RENAME wieder auf `jar_types`.
- `migrateOne` (store.go): Alles läuft auf einer festen `db.Conn`. `foreign_keys=OFF` wird vor BEGIN gesetzt (`_txlock=immediate`), `foreign_key_check` läuft vor `user_version` und COMMIT. Gibt der Check Zeilen zurück, rollt die Migration zurück. Die Fehlermeldung nennt nur Tabellennamen, keine Zeilenwerte (DSGVO). `foreign_keys=ON` steht im `defer` mit `context.WithoutCancel` und wird danach geprüft. Schlägt das fehl, wird die Verbindung per `driver.ErrBadConn` aus dem Pool genommen, damit keine Verbindung ohne Fremdschlüssel weiterläuft. Neue Verbindungen bekommen `foreign_keys(1)` weiter über die DSN. `migrate` läuft in `Open`, bevor der Store herausgegeben wird.
- AK1/AK2-Tests (`containers_test.go`): Datenerhalt aller betroffenen Tabellen, `kind=jar`, `foreign_key_check` leer, Rücknahme bei FK-Verletzung mit `user_version` 15 und `foreign_keys` 1 auf derselben Verbindung (MaxOpenConns 1). `go test ./modules/imkerei/...` ist grün.
- Eingaben: `kind` wird gegen die Liste `store.Kinds` geprüft, `null` und unbekannte Werte ergeben 400. Den CHECK in der Datenbank gibt es zusätzlich. Füllgewicht 10–40000 wird in der API und per CHECK geprüft. Rechnung g×Anzahl: höchstens 4·10⁸, also kein Überlauf, und die Grenzen von Charge und Stückzahl bleiben. Alle SQL-Befehle sind parametrisiert, nur `user_version` wird mit einer eigenen Ganzzahl formatiert.
- Etiketten: `netQuantity` erzeugt nur Ziffern und Einheit, die Ausgabe läuft über `html/template` (`{{.Quantity}}`, kein `template.HTML`). In der Oberfläche gibt es kein `dangerouslySetInnerHTML` und keine neuen Links.
- Rechte: Routen und Handler bleiben in der Zuordnung gleich. Create, Update und Delete laufen weiter über `actor.Sub`/`owner_sub`, nur für die Halterin. IDOR wird nicht neu eröffnet.
- DSGVO: `kind` ist eine Betriebsangabe. Der Export bekommt nur `jarTypes[].kind`, Erase und Verzeichnistexte decken die Felder ab, und es gibt keine neuen Logs mit Namen oder Werten.
- Lieferkette: keine neuen Abhängigkeiten, nur `slices` und `database/sql/driver` aus der Standardbibliothek.
- Fehlermeldungen: neue Texte ohne Interna.
Urteil: OK
