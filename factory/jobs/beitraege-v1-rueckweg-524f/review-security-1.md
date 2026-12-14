# Security-Review Runde 1
## Befunde
1. [niedrig] core/internal/structdir/structdir.go:330 – `sub` wird für jedes über `accounts.member_id` verknüpfte Konto geliefert, auch für gesperrte (Abweichung laut build.md). Ein Modul mit `core.register.read` erfährt damit, dass ein Mitglied ein Konto hat, auch wenn es sich nie am Modul anmelden kann. Das ist vertretbar, weil das Modul `sub` für die Zuordnung und die Löschung braucht. In `sdk/kern-erreichen.md` („Mitgliederregister“) steht es aber nicht. → In V1-2 bei der Freigabe in `kern-erreichen.md` und `docs/datenschutz/` ausdrücklich nennen („auch gesperrte Konten“). Kein Code-Änderungsbedarf in V1-1.
2. [niedrig] core/internal/structdir/structdir.go:225, 309 – Jede Seite liest alle Zeilen und berechnet alle Pseudonyme (O(n) je Seite, O(n²) für einen vollständigen Durchlauf). Ein Modul mit der Berechtigung kann so wiederholt Volllasten erzeugen. Bei Vereinsgrößen ist das unkritisch, und in V1-1 ist der Pfad nicht erteilbar. → Bei V1-2 beobachten. Falls nötig, Pseudonyme je Modul im Speicher zwischenhalten oder die Seiten begrenzen.

## Ohne Befund geprüft
- **Pseudonym:** Ein eigener HKDF-Schlüssel (`"vereinos member pseudonym v1"`), getrennt von `pairwiseInfo`, wird einmal in `New` abgeleitet. HMAC-SHA256 läuft über `module_id ‖ 0x00 ‖ member_id`. Modul-IDs enthalten kein 0x00 (`idPattern`). Die Modul-ID kommt aus dem per Secret geprüften Client (`c.ID`), nicht aus der Anfrage. Es gibt keine Zuordnungstabelle und `keys.go` ist unverändert. Die Tests decken Golden-Werte, ≠ Subject, einen anderen `core.key` und das Trennbyte ab.
- **Kein Rückschluss auf IDs:**
  - Beide Listen sind nach Pseudonym sortiert, nicht nach Mitglieds-ID oder Einfügereihenfolge.
  - Der Cursor enthält nur Pseudonym, Abteilungs-UUID und Datum. Er wird streng dekodiert (RawURL strict, Teilzahl, Regex, Datum im Rundlauf).
  - Ein unsignierter oder fremder Cursor verschiebt nur die Startposition in der eigenen Liste des Moduls und gibt nichts preis.
  - Das ETag ist ein Hash des Antwortkörpers, den das Modul ohnehin liest.
  - `accounts.member_id` ist UNIQUE (0008), daher gibt es keine doppelten Register-Zeilen und keine Lücken beim Blättern. Abteilungs-IDs sind UUIDv4 und passen zu `departmentIDRe`.
- **Nicht erteilbar bis V1-2:**
  - `MembershipsRead`/`RegisterRead` stehen nicht in `CorePermissions` und nicht im Schema-Enum. `Validate` lehnt unbekannte `core.*`-Rechte ab (manifest.go:471).
  - Gespeicherte Manifeste werden bei jedem Client-Lesen über `ParseInstalled` → `Validate` neu geprüft (`scanClient`, `ClientManifests`). Ein Manifest mit diesen Rechten macht den Client ungültig, statt ein Recht zu erteilen. Das gilt für Installation, Update, Supervisor und Katalog gleichermaßen.
  - Der Wiring-Test bestätigt 403. Die Oberfläche hat keinen Text für die beiden Rechte.
- **Zugriff:**
  - Nur der Rückweg ist verdrahtet. Der Haupthandler antwortet 404 (Test über Socket und TCP).
  - Die Reihenfolge ist 404 → 405 → 401 → 403 → 400, wie bei `memberdir`.
  - `queryAllowed`: Ohne Liste gilt das alte Verhalten. Mit Liste sind nur die genannten Schlüssel je einmal erlaubt. Ein Parse-Fehler (z. B. `;`) oder ein leerer Schlüssel ergibt 400.
- **Eingaben:** Alle SQL-Abfragen sind parametrisiert. `department` wird nur als Parameter verwendet, eine unbekannte ID ergibt 404. Es gibt keinen Pfad-, Shell- oder Template-Bezug.
- **Datensparsamkeit Register:**
  - Ausgelesen werden nur `id`, Namen, Ein- und Austritt, `member_number` und die Konto-ID (nur für `sub`). E-Mail, Telefon, Anschrift und Geburtsdatum werden nicht gelesen (AK 5 mit Test).
  - `member_number` ist automatisch `NULL`, solange das K4-Feld aus ist, weil das Abschalten die Spalte leert (0045). Eine eigene Prüfung ist darum nicht nötig.
  - Der Vertrag `vos-register.v1` hat `additionalProperties: false`.
- **Wirksames Ende:** `coalesce(min(ended_on, left_on), ended_on, left_on)` ist in SQLite korrekt bei NULL. Gelöschte Mitglieder fallen über den JOIN beziehungsweise die Kaskade weg.
- **Logs:** Sie enthalten nur Modul, Grund, Anzahl und Status. Pseudonym, Name, `sub`, Cursor und IDs fehlen (Log-Test AK 8). `err` aus Scan und SQL enthält keine Feldwerte, weil alle Ziele Strings bzw. NullString sind.
- **Cache-Control:** `private, no-cache` bei 200/304 und `no-store` bei Fehlern (Abweichung laut build.md). Die Antwort geht nur über den Unix-Socket bzw. die Rückweg-Verbindung an das Modul, ohne gemeinsamen Cache. Das Muster ist dasselbe wie bei `memberdir`/`roledir` und ist vertretbar.
- **DSGVO:** Die personenbezogenen Pfade sind erst mit Löschung und Auskunft (V1-2) erteilbar. Die Abteilungsdaten sind Organisationsdaten. Ein Eintrag in `records.go` ist für V1-1 nicht nötig.
- **Lieferkette:** Es gibt keine neue Abhängigkeit, nur Standardbibliothek und vorhandenes `hkdf`.
- **Tests:** `go test` für structdir, moduledir, oidc und manifest ist grün.

Urteil: OK
