# Security-Review Runde 1

## Befunde

Keine.

## Ohne Befund geprüft

- **Eigenes Buch, keine Freigaben:** `MedicineExport` ruft `MedicineRecords` mit `Actor{Sub: actor.Sub}` auf, `Shares` ist also false. Damit liefert der zweite Teil von `accessCTE` nichts (`:shares = 1`). Behandlungen kommen nur über `x.role = 'OWNER'`, also `apiaries.owner_sub = :sub`. Erwerb und Korrektur kommen über `stock_items.owner_sub = :sub`, gesperrte Einträge über `medicine_record_holds.owner_sub = :sub`. Eine Helferin mit Freigabe bekommt also weder das Buch der Halterin noch Behandlungen an geteilten Ständen. Der Store-Test deckt beides ab. Die Imkerei-API nimmt den Subject aus dem geprüften Aufruf-Token (`subject()`), nicht aus der Anfrage.
- **Recht `imkerei.nachweise.drucken`:** Der Kern prüft das Recht beim Download und bei `/check` über `allowed` (alle Rechte der Art) und verlangt eine frisch bestätigte Sitzung (c-i, unverändert). Laut Manifest-Validierung (`core/internal/manifest/manifest.go:441`) muss das Exportrecht in `provides.rights` des Moduls stehen. Ein Modul kann den Assistenten also nicht über ein Kern-Recht oder ein leeres Recht öffnen.
- **Gesperrte Einträge (Art. 108 Abs. 4, Art. 18 DSGVO):** Sie gehen nur an dieselbe Person (Subject = `owner_sub`). Das ist eine Auskunft an die betroffene Person und nicht mehr als `/vos/export`. Nach `/vos/erase` bleiben die Sperrdatensätze unter `owner_sub` wie bisher bestehen. Ein neues Konto bekommt aber einen anderen Subject, kommt also nicht an diese Daten. Es gibt keine neue Speicherung und keine neue Frist, `/vos/records` ist unverändert. Gesperrte Behandlungen haben keinen Verfasser (`administered_by` = `null`).
- **Personenbezogene Spalten:** `supplier` und `administered_by` sind im Manifest als `personal` markiert und nicht vorausgewählt. `administered_by` ist der Anzeigename aus dem Verzeichnis, und nur bei frischem Schnappschuss. Sonst und bei unbekanntem Subject ist das Feld `null`. Eine Kennung verlässt den Store nie, denn `name` ist ein Callback und der Store gibt keine Subs als Zelle aus. Notizen und Betriebsdaten kommen nicht vor. Texte werden auf 4096 Runen gekürzt.
- **Cursor:** Länge höchstens 256, base64url, JSON-Array aus genau drei Strings, Gruppe `0` oder `1`, Zeit lesbar und ID nicht leer. Alles andere ergibt 400 `invalid`. Der Cursor dient nur zum Vergleich im Speicher (Binärsuche) und gelangt nicht in SQL. Ein manipulierter Cursor verschiebt nur die Position innerhalb des eigenen Buchs und legt keine fremden Daten offen. Fehlerpfade loggen weder Subject noch Cursor oder Zellen (`vosFail` nur bei internen Fehlern, Kern-`fail` nur Methode und Muster).
- **Kern `wizardAccess`/`allowedKinds`:** Der Zugang setzt eine Identifizierung voraus und mindestens eine erlaubte Art mit Rechten. Modularten zählen nur mit `upstream`, inaktive Module also nicht. Der Kalender allein öffnet den Zugang nicht. Ein Konto nur mit Modulrecht bekommt in `/kinds` nur die Arten, deren Rechte es vollständig hat. Kern-Arten (`members`, `roles`) bleiben beim Download weiter durch `allowed` geschützt. Der Assistenten-Stand gehört zum Konto (`export_wizard.account_id = p.ID`). Fremde Stände sind weder lesbar noch löschbar. Der Stand speichert nur Schlüssel, ein Artschlüssel ohne Recht darin gibt keine Daten preis. PUT bleibt auf JSON beschränkt (CSRF), mit Größenlimit und `DisallowUnknownFields`. Die Kern-API öffnet sonst nichts für Modulrechte, `access.AdminRights` ist unverändert.
- **`/kinds` mit Feld `wizard`:** gleiche Regel wie der Server-Guard, ohne Sitzung 401 (getestet), keine Daten.
- **Oberfläche:** `ExportAccessProvider`, `RequireExport`, Menü und Kachel steuern nur die Anzeige. Ein Fehler oder eine ungültige Antwort zählt als `false` (fail closed). Alle Aufrufe prüft der Server.
- **Modulgrenzen:** Die Imkerei nutzt nur den eigenen Store, das Verzeichnis und `sdk`/`conformtest`. Es gibt keinen Zugriff auf Kern-Pakete, Docker oder fremde Datenbanken. Kern und Oberfläche kennen keine Bestandsbuch-Spalten fest.
- **Größen und Zeit:** 500 Zeilen je Seite plus Byte-Grenze (`clubExportBytes`). Das Buch wird je Seite ganz gelesen, laut Spec ausdrücklich erlaubt, weil die Aufbewahrungsfrist es begrenzt.
- **Lieferkette:** keine neuen Abhängigkeiten (go.mod und package.json unverändert).
- **Härtung:** Die Fehlerantworten enthalten nur Codes (`invalid`, `forbidden`, `internal`), keine Interna. Container und Header sind unverändert.
- **Tests:** `go test ./core/internal/clubexport/ ./modules/imkerei/...` grün.

Urteil: OK
