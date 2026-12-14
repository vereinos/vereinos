# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (65 Oberflächentests, nichts übersprungen)

Geprüft: Spec, build.md, Diff `main...HEAD`. Gelesen wurden Migration, `templates.go`, `categories.go` und `costcenters.go` (Store) sowie `api/categories.go`. Der Rest ist nur nach Diffstat und build.md bewertet.

## Bewertung der Abweichungen
- **Gekürzter Rechtename:** vertretbar. `vos module validate` begrenzt auf 64 Zeichen. „Kategorien, Kostenstellen“ steht in de und en, wie die Spec verlangt.
- **Zwei Audit-Zeilen bei PATCH:** eine Abweichung von AC7 („genau eine Zeile“), nur wenn ein PATCH Inhalt und `active` zugleich ändert (siehe Befund 1). Sie folgt dem Vorbild `ACCOUNT_CHANGED`.
- **Grenze 200 bei Vorlagen:** sinnvoll. Die Vorlage legt dann nichts an (`409 too_many_categories`), nicht einen Teil. Die Spec schweigt dazu. Die Prüfung steht in einer Transaktion.

## Spec-Abgleich
- **Vorlagen-Katalog:** Ich habe die 26 Zeilen gegen die R5-Tabelle geprüft. Das betraf Schlüssel, Richtung, Bereich, `taxable_turnover` und `sport_event`. Die Vorlagen-Listen ergeben Sport 20, Kultur 20, Förderverein 12 und Leer 0. Alles stimmt. `TestCatalog` vergleicht zusätzlich mit der Tabelle in der Doku.
- **Schnittstelle für F1b:** Tabellen, Spalten, CHECKs und Trigger stimmen mit der Spec überein. Das gilt auch für `Categories(ctx, all)`, `CostCenters(ctx, all)`, `checkCategory`, `checkCostCenter` und die fünf Fehler. `BOTH` passt in beide Richtungen. Die JSON-Felder von `Category` und `CostCenter` entsprechen den Spalten ohne `created_by_sub`. F1b-i kann dagegen bauen.
- **Fehlerpfade:** Der Kern wird nur bei neuer `department_id` befragt (`null` nie), und nicht innerhalb der Transaktion. `422 unknown_department` und `503 core_unavailable` sind abgedeckt. Die Zeitgrenze `coreCheckLimit` ist gesetzt.
- **Tests:** Je AK gibt es Tests: Migration und Trigger, Katalog, Vorlagen, POST/PATCH-Regeln, Kern-Fälle, Audit, Export, Erase, Records und Logs.

## Befunde
1. [niedrig] modules/finanzen/internal/store/categories.go:265-273 und costcenters.go:234-241 – Ein PATCH, der Inhalt und `active` zugleich ändert, schreibt zwei Audit-Zeilen. AC7 sagt „genau eine Zeile“. → Entweder die Spec nachziehen („je Art der Änderung eine Zeile“), oder bei Änderung von `active` nur `DEACTIVATED`/`REACTIVATED` schreiben. Das ist ein Entscheid des Menschen, kein Blocker.
2. [niedrig] modules/finanzen/internal/store/costcenters.go:144-167 – `checkUnique` lädt alle Kostenstellen und prüft jede. Das ist durch die Grenze 200 beschränkt und erlaubt Unicode-Vergleich. Der DB-Index `lower(name)` deckt nur ASCII ab. → Lassen. Das Ergebnis ist gleich, nur ß ≠ SS bleibt, wie in build.md dokumentiert.
3. [niedrig] modules/finanzen/internal/store/costcenters.go (`CostCenter(id)`) – Die Methode dient nur dem Handler, der sie vor dem Kernaufruf braucht. Das ist ein zusätzlicher Lesezugriff vor der Transaktion. Zwischen Lesen und Schreiben kann sich die Abteilung ändern. Die Folge ist eine unnötige oder fehlende Kernabfrage, aber kein falscher Datenzustand, denn die Eindeutigkeit steht in der Transaktion. → Kein Handlungsbedarf.
4. [niedrig] templates.go – Die englischen Namen sind im Code frei gewählt (laut Spec so vorgesehen). Beim R5-Haken mitprüfen, besonders `equipment` („Sports operations or sheet music, instruments, equipment“) und `forwarding`.

Keine Befunde mit Schwere hoch oder mittel.

Urteil: OK
