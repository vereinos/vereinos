# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: `GET /api/inventory/medicine-records/{file}`, `GET`/`PUT /api/holding/profile` laufen über `apiRight(RightRecords, …)` (server.go:205–209): Sitzung (401), Recht `imkerei.nachweise.drucken` serverseitig (403), bei `PUT` Same-Origin-Prüfung vor der Rechteprüfung, JSON-Content-Type und `MaxBytesReader`.
- IDOR: Profil wird nur über `store.Owner(sess.Sub)` bzw. `actor.Sub` aus der Sitzung gelesen/geschrieben (`WHERE owner_sub = ?`), es gibt keinen Pfad-/Query-Parameter für eine fremde Kennung. Die Ausgabe nutzt `s.reader` und `MedicineRecords` mit derselben `accessCTE` wie die JSON-Ausgabe aus 1d-i; Helfer-Test (fremde Stände nicht sichtbar) und Test „B sieht nach PUT von A nur null“ grün.
- Pfad-Eingabe: `{file}` gegen `^([0-9]{4})\.(html|csv)$` (sonst 404), Jahr 2000…aktuelles Jahr+1 (sonst 400); keine Pfad- oder Dateisystemnutzung. `Content-Disposition`-Dateiname kommt nur aus festem Text + Jahr, `lang` ist durch `ui.Lang` auf de/en begrenzt – keine Header-Injection.
- Eingaben Profil: `DisallowUnknownFields`, Trim, Länge in Runen passend zu den `CHECK (length(...))` der STRICT-Tabelle, nicht unterstützte Felder nur leer erlaubt (Datensparsamkeit), SQL ausschließlich mit Platzhaltern.
- XSS/CSP: HTML ausschließlich über `html/template`; alle Nutzerwerte (Name, Anschrift, Mittel, Charge, Lieferant, Stand/Volk, Anwender) als `{{.}}` maskiert, `lang` aus fester Liste. Der `<style>`-Block ist konstant im Template-Text, die CSP (`default-src 'none'`, `style-src 'sha256-…'`, `base-uri`, `form-action`, `frame-ancestors 'none'`) enthält dessen Hash; Test rechnet den Hash nach und prüft, dass kein `<script` vorkommt. Dazu `nosniff`, `no-store`, `no-referrer`.
- CSV-Formel-Injection: Alle Textfelder aus Nutzereingaben (Mittel, Einheit, Charge, Lieferant, Bienenstand, Volk, Anwender, Bemerkung) laufen über `text()/optText()` mit `'`-Präfix bei `= + - @ \t \r`; der Präfix wird vor dem Quoting gesetzt, Quotes werden verdoppelt. Selbst formatierte Zahlen/Tage/Labels bleiben ungeschützt (`-5` korrekt). Golden-Test `"'=HYPERLINK(""x"")"` grün.
- Export/Erase/Records: `/vos/export` liefert `holdingProfile` (5 Felder + `updatedAt` oder `null`), `/vos/erase` löscht `holding_profiles` in derselben Transaktion wie die übrigen Daten, `/vos/records` führt `holding_profiles` mit Zweck, Rechtsgrundlage, Kategorien, Löschfrist und Empfängern. Leeres Profil löscht die Zeile.
- Logs: Request-Log nur Methode, Route-Muster, Status, Dauer; Fehlertexte nennen nur Feldnamen; SQLite-Fehler enthalten keine Werte; Log-Test mit Markern in Name, Straße, Ort, Registriernummer, Telefon grün.
- `administeredBy` wird über `au.name(...)` als Anzeigename ausgegeben, keine Kennung.
- Modulgrenzen/Lieferkette: keine Kern-Importe (TestImports grün), kein Netzzugriff, keine neuen Abhängigkeiten (nur Standardbibliothek: `html/template`, `crypto/sha256`).
- Ressourcen: Ausgabe auf ein Kalenderjahr der eigenen/zugänglichen Daten begrenzt; Body-Limit für `PUT` über `MaxBody`.
- Tests: `go test ./modules/imkerei/...` grün.

Urteil: OK
