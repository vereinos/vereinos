# Security-Review Runde 1
## Befunde
1. [niedrig] modules/imkerei/internal/store/treatments.go:133 – `TreatmentProducts` mit `apiaryId`/`x-apiary-id` gibt die eigenen Mittel der Halterin jedem mit Zugriff auf den Stand zurück, also auch einer Person mit der Rolle `VIEWER` (TestRoleMatrix erwartet 200). Diese Rolle darf gar nicht behandeln. Laut `/vos/records` (`treatment_products`, Empfänger „zur Auswahl bei der Behandlung“) ist das aber der einzige Zweck. Konkret sieht eine Viewerin auch Mittel, die nie an diesem Stand eingesetzt wurden, mit Dichte und Wartezeit. Die Spec deckt das („Helfer mit gültiger Freigabe“), der Schaden ist gering. → Den `accessCTE`-Join auf `x.role IN ('OWNER','EDITOR')` beschränken und für `VIEWER` nur die eingebauten und eigenen Mittel liefern. Alternativ den Empfängertext in `/vos/records` anpassen.

## Ohne Befund geprüft
- **Authentifizierung und Rechte:** Alle neuen Routen laufen über `apiWith`, also Sitzung, Lesen bei GET, Schreiben plus Same-Origin bei POST/PUT/PATCH/DELETE und `MaxBytesReader`. `GET /api/inventory/medicine-records` verlangt `imkerei.nachweise.drucken` (Test: ohne das Recht 403).
- **Mittel (IDOR):** `ownProduct` filtert auf `owner_sub`. Fremde und unbekannte Mittel ergeben 404, eingebaute 403. Dieselbe Fehlermeldung bei fremd und unbekannt verrät nicht, ob ein Mittel existiert.
- **Mittel der Halterin bei `apiaryId`:** Der Stand wird über `accessCTE` aufgelöst, Freigaben zählen nur bei frischem Verzeichnis (fail closed). Ein Wert, der keine UUID ist, ergibt 404, „all“ nur die eigenen. `userId` ist bei Mitteln der Halterin `null`, die Kennung der Halterin geht also nicht an Helfer.
- **`productId` an Behandlungen:** `resolveTreatment` → `usableProduct` erlaubt nur eingebaute Mittel oder solche der Halterin des Volks. Das gilt beim Anlegen, bei `PUT`, an Durchsichten und in `inspect`. Ein Helfer kann weder eigene noch fremde Mittel einschleusen, und es gibt kein Orakel über Mittel Dritter: Die Antwort ist immer „Unknown treatment product“. Ein Volk kann nur zu Ständen derselben Halterin wechseln (`ownersMatch`), deshalb bleibt die Mittel-Zuordnung stimmig.
- **Lager:** Alle Zugriffe gehen über `ownItem` (`owner_sub`), fremde Posten ergeben auf jedem Weg 404 (TestRoleMatrix, inventory_test). Bei `CreateStockItem` und `UpdateStockItem` prüft `usableProduct` mit dem eigenen `sub`. Die Wartezeit eines Katalog-Mittels wird nur mit `owner_sub = actor` geändert.
- **Verbrauch:** `syncConsumption` bucht ausschließlich auf einen nicht archivierten Posten des Stand-Eigentümers (`a.owner_sub`). Ein Helfer sieht weder Bestand noch Bewegungen der Halterin. Die Buchung geht mit der Aktion (FK-Kaskade auf `action_id`) und wird bei `PUT`/`PATCH` in derselben Transaktion ersetzt.
- **Bestandsbuch:** Behandlungen nur an Ständen mit `x.role = 'OWNER'`, Erwerb nur von eigenen `TREATMENT`-Posten, gesperrte Einträge nur mit `owner_sub = actor.Sub`. Helfer sehen fremde Stände nicht (Test). `administeredBy` kommt als Name aus Sitzung oder Verzeichnis, sonst `null`; ein `sub` wird nie ausgegeben.
- **Sperre `medicine_record_holds`:**
  - **Inhalt:** nur die Spalten nach Spec, ohne Notiz, Verfasser oder Koordinaten.
  - **Ablauf:** `INSERT OR IGNORE … SELECT` läuft in derselben Transaktion vor dem Löschen bei Erase, `DeleteApiary` (Eigentum), `DeleteHive` (`RoleOwner`) und `UndoSplit` mit `force` (Eigentümerin beider Stände). Es gibt keinen weiteren Löschpfad für Völker oder Stände (geprüft per grep über alle `DELETE FROM`; `parent_hive_id` ist `SET NULL`).
  - **Frist:** `held_until` per `strftime(… '+5 years')` hat dasselbe Format wie `FormatTime`, der lexikalische Vergleich stimmt also. Datumswerte sind auf die Jahre 1900–2200 begrenzt.
  - **Schlüssel:** `source_id` sind serverseitige UUIDs. Kollisionen oder fremdes Blockieren über `PRIMARY KEY (kind, source_id)` sind damit nicht möglich.
  - **Ticker:** `PurgeHolds` läuft beim Start und stündlich, unabhängig vom Verzeichnis. Ins Log gehen nur die Anzahl und SQL-Fehler.
- **Nach Erase:** Die Sitzungen enden, Stände, Lager und Mittel sind gelöscht, Verweise auf eigene Mittel werden auf `NULL` gesetzt. Gesperrte Einträge sieht nur dieselbe Person (`held:true`) mit dem Recht `drucken`, sonst niemand. Das entspricht Art. 18 und der Spec.
- **Export und `/vos/records`:**
  - **Export:** `/vos/export` enthält eigene Mittel, Lager mit Bewegungen und `heldMedicineRecords` ohne Notiz und Verfasser.
  - **Records:** Fünf neue Einträge mit Zweck, Rechtsgrundlage, Löschfrist und Empfängern. Der Punkt Art. 17 Abs. 3 lit. b ist wie in der Spec als `needs-human` offen.
- **Eingaben:**
  - **Grenzen:** Alle Grenzen der Spec sind umgesetzt, dazu Mengen und Preise bis 10⁹. Lieferant und Charge werden getrimmt, `ingredients` ist leer oder ergibt 400.
  - **SQL:** Alle SQL-Teile, die als String eingefügt werden (`where` in `holdAdministrations`, `sel` in `deleteProducts`, Filter in `heldRecords`), sind Konstanten. Werte gehen nur über Parameter.
  - **Fehlertexte:** Sie nennen keine Freitextwerte; die Kategorie im Text ist vorher gegen die Enum-Liste geprüft.
- **Logs:** Der Log-Test mit Markern in Mittelname, Charge, Lieferant und Notiz ist grün. `validProduct` gibt Werte nur in Fehlern aus, die über die API nicht erreichbar sind (die API prüft vorher).
- **Lieferkette und Modulgrenzen:** Es gibt keine neue Abhängigkeit (`TestImports` grün) und keinen Kern-Import oder Netzzugriff. Die Katalogdaten stammen aus Stockkarte (MIT, EUPL-kompatibel) und sind in `NOTICE` vermerkt. `module.json` ist unverändert.
- **Tests:** `go test ./modules/imkerei/...` ist grün.

Urteil: OK
